package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Keeping players out. The server of Satisfactory cannot disconnect or ban anybody from outside,
// so it is done by address: a table of its own in nftables drops packets from blocked addresses to
// the ports of the game. Other rules of the firewall are never touched.
//
// The web service has no rights to the firewall. It writes the list of addresses into a file and
// asks systemd to start factoryadmin-firewall.service, which runs "factoryadmin firewall" as root,
// checks the file again and loads it.

const (
	firewallDir   = "/var/lib/FactoryAdmin/firewall"
	firewallUnit  = "factoryadmin-firewall.service"
	firewallTable = "inet factoryadmin"
	kickLength    = 2 * time.Minute // the game gives up a silent connection sooner
)

type block struct {
	ID      int64      `json:"id"`
	IP      string     `json:"ip"`
	Key     string     `json:"key"`
	Name    string     `json:"name"`
	Reason  string     `json:"reason"`
	Rule    string     `json:"rule"`
	Created time.Time  `json:"created"`
	Until   *time.Time `json:"until"` // nil for good
}

type blocks struct{ srv *server }

type firewallFile struct {
	Ports   []int `json:"ports"`
	Closed  []int `json:"closed"` // only for this computer
	Blocked []struct {
		IP    string    `json:"ip"`
		Until time.Time `json:"until"`
	} `json:"blocked"`
}

// list returns what is blocked now, with short disconnections only when they are asked for.
func (b *blocks) list(short bool) []block {
	out := []block{}
	rows, err := b.srv.db.db.Query(`SELECT id,ip,pubkey,name,reason,rule,created,until FROM blocks WHERE until IS NULL OR until>UTC_TIMESTAMP() ORDER BY id DESC`)
	if err != nil {
		logErr("blocks", err)
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var x block
		if err := rows.Scan(&x.ID, &x.IP, &x.Key, &x.Name, &x.Reason, &x.Rule, &x.Created, &x.Until); err != nil {
			return out
		}
		if !short && x.Until != nil && x.Until.Sub(x.Created) <= kickLength+time.Second {
			continue
		}
		out = append(out, x)
	}
	return out
}

// apply hands the list over to the firewall.
func (b *blocks) apply(ctx context.Context) error {
	var f firewallFile
	f.Ports = gamePorts(b.srv.cfg)
	b.srv.db.jsonOption(closedOption, &f.Closed)
	for _, x := range b.list(true) {
		e := struct {
			IP    string    `json:"ip"`
			Until time.Time `json:"until"`
		}{IP: x.IP}
		if x.Until != nil {
			e.Until = *x.Until
		}
		f.Blocked = append(f.Blocked, e)
	}
	j, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if err := writeFile(filepath.Join(firewallDir, "blocked.json"), strings.NewReader(string(j))); err != nil {
		return codeError("firewall")
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	if o, err := exec.CommandContext(ctx, "systemctl", "--no-ask-password", "restart", firewallUnit).CombinedOutput(); err != nil {
		return updateFail("firewall", errors.New(strings.TrimSpace(string(o))))
	}
	return nil
}

func (b *blocks) add(ctx context.Context, x block, length time.Duration) error {
	ip, err := netip.ParseAddr(x.IP)
	if err != nil || ip.Zone() != "" || ip.IsLoopback() || ip.IsUnspecified() {
		return codeError("ban_address")
	}
	var until any
	if length > 0 {
		until = time.Now().UTC().Add(length)
	}
	if _, err := b.srv.db.db.Exec(`INSERT INTO blocks (ip,pubkey,name,reason,rule,created,until) VALUES (?,?,?,?,?,UTC_TIMESTAMP(),?)`, ip.Unmap().String(), x.Key, x.Name, x.Reason, x.Rule, until); err != nil {
		return err
	}
	return b.apply(ctx)
}

// change gives another reason, rule or length to a ban. The other addresses of the same player follow.
func (b *blocks) change(ctx context.Context, id int64, reason, rule string, days int) (name string, err error) {
	list := b.list(false)
	i := slices.IndexFunc(list, func(x block) bool { return x.ID == id })
	if i < 0 {
		return "", codeError("no_ban")
	}
	key := list[i].Key
	for _, x := range list {
		if x.ID != id && (key == "" || x.Key != key) {
			continue
		}
		if _, err := b.srv.db.db.Exec(`UPDATE blocks SET reason=?,rule=? WHERE id=?`, reason, rule, x.ID); err != nil {
			return "", err
		}
		if days < 0 {
			continue // the length stays
		}
		var until any
		if days > 0 {
			until = time.Now().UTC().Add(time.Duration(days) * 24 * time.Hour)
		}
		if _, err := b.srv.db.db.Exec(`UPDATE blocks SET until=? WHERE id=?`, until, x.ID); err != nil {
			return "", err
		}
	}
	name = strings.TrimSpace(list[i].Name + " " + list[i].IP)
	if days < 0 {
		return name, nil
	}
	return name, b.apply(ctx)
}

func (b *blocks) remove(which func(*block) bool) error {
	n := 0
	for _, x := range b.list(true) {
		if which(&x) {
			if _, err := b.srv.db.db.Exec(`DELETE FROM blocks WHERE id=?`, x.ID); err != nil {
				return err
			}
			n++
		}
	}
	if n == 0 {
		return nil
	}
	return b.apply(context.Background())
}

// keepOut disconnects a player. A length of 0 is a ban for good.
func (s *server) keepOut(ctx context.Context, c Client, kind, reason, rule string, length time.Duration) error {
	if c.IP == "" {
		return codeError("no_address")
	}
	if err := s.blocks.add(ctx, block{IP: c.IP, Key: c.Key, Name: c.Name, Reason: reason, Rule: rule}, length); err != nil {
		return err
	}
	s.history.add(kind, c, reason)
	return nil
}

// comeBack blocks a banned player who returns from another address.
func (s *server) comeBack(ctx context.Context, c Client) {
	if c.Key == "" || c.Account == "" || c.IP == "" {
		return
	}
	var until sql.NullTime
	var reason, rule string
	err := s.db.db.QueryRow(`SELECT until,reason,rule FROM blocks WHERE pubkey=? AND ip<>? AND (until IS NULL OR until>UTC_TIMESTAMP()) AND (until IS NULL OR TIMESTAMPDIFF(SECOND,created,until)>130) ORDER BY until IS NULL DESC, until DESC LIMIT 1`, c.Key, c.IP).Scan(&until, &reason, &rule)
	if err != nil {
		return
	}
	length := time.Duration(0)
	if until.Valid {
		length = time.Until(until.Time)
	}
	logErr("ban", s.keepOut(ctx, c, "banned", reason, rule, length))
}

func gamePorts(c *Config) []int {
	_, p, _ := strings.Cut(c.GameAddr, ":")
	main, _ := strconv.Atoi(p)
	return []int{main, c.ReliablePort}
}

func (s *server) getBans(w http.ResponseWriter, _ *http.Request, _ *Admin) {
	reply(w, map[string]any{"bans": s.blocks.list(false), "firewall": firewallReady()})
}

func firewallReady() bool {
	_, err := os.Stat("/etc/systemd/system/" + firewallUnit)
	return err == nil
}

/* ---- as root ---- */

func firewallScript(f firewallFile, now time.Time) (string, error) {
	ports := []string{}
	for _, p := range f.Ports {
		if p < 1 || p > 65535 {
			return "", fmt.Errorf("port %d", p)
		}
		if t := strconv.Itoa(p); !slices.Contains(ports, t) {
			ports = append(ports, t)
		}
	}
	if len(ports) == 0 {
		return "", errors.New("no ports of the game")
	}
	four, six := map[netip.Addr]time.Time{}, map[netip.Addr]time.Time{}
	for _, x := range f.Blocked {
		ip, err := netip.ParseAddr(x.IP)
		if err != nil || ip.Zone() != "" || ip.IsLoopback() || ip.IsUnspecified() {
			return "", fmt.Errorf("address %q", x.IP)
		}
		if !x.Until.IsZero() && !x.Until.After(now) {
			continue
		}
		set := six
		if ip = ip.Unmap(); ip.Is4() {
			set = four
		}
		if old, ok := set[ip]; !ok || !old.IsZero() && (x.Until.IsZero() || x.Until.After(old)) {
			set[ip] = x.Until
		}
	}
	b := &strings.Builder{}
	fmt.Fprintf(b, "table %s\ndelete table %s\ntable %s {\n", firewallTable, firewallTable, firewallTable)
	for _, k := range []struct {
		name, kind string
		set        map[netip.Addr]time.Time
	}{{"blocked4", "ipv4_addr", four}, {"blocked6", "ipv6_addr", six}} {
		fmt.Fprintf(b, "\tset %s {\n\t\ttype %s\n\t\tflags timeout\n", k.name, k.kind)
		if len(k.set) > 0 {
			list := []string{}
			for ip, until := range k.set {
				e := ip.String()
				if !until.IsZero() {
					e += fmt.Sprintf(" timeout %ds", max(1, int(until.Sub(now).Seconds())))
				}
				list = append(list, e)
			}
			slices.Sort(list)
			fmt.Fprintf(b, "\t\telements = { %s }\n", strings.Join(list, ", "))
		}
		b.WriteString("\t}\n")
	}
	closed := ""
	for _, p := range f.Closed {
		if p < 1024 || p > 65535 || slices.Contains(f.Ports, p) {
			return "", fmt.Errorf("port %d", p)
		}
		closed += fmt.Sprintf("\t\tiifname != \"lo\" tcp dport %d drop\n", p)
	}
	p := strings.Join(ports, ", ")
	fmt.Fprintf(b, "\tchain input {\n\t\ttype filter hook input priority -10; policy accept;\n%s", closed)
	fmt.Fprintf(b, "\t\tmeta l4proto { tcp, udp } th dport { %s } ip saddr @blocked4 drop\n", p)
	fmt.Fprintf(b, "\t\tmeta l4proto { tcp, udp } th dport { %s } ip6 saddr @blocked6 drop\n\t}\n}\n", p)
	return b.String(), nil
}

// runFirewall is the command "firewall". It runs as root and trusts nothing but addresses and ports.
func runFirewall(ctx context.Context) error {
	if os.Getuid() != 0 {
		return errors.New("the firewall needs root")
	}
	f := firewallFile{Ports: []int{7777, 8888}}
	b, err := os.ReadFile(filepath.Join(firewallDir, "blocked.json"))
	if err == nil {
		if len(b) > 4<<20 {
			return errors.New("the list is too long")
		}
		err = json.Unmarshal(b, &f)
	} else if os.IsNotExist(err) {
		err = nil
	}
	if err != nil {
		return err
	}
	script, err := firewallScript(f, time.Now())
	if err != nil {
		return err
	}
	c := exec.CommandContext(ctx, "nft", "-f", "-")
	c.Stdin = strings.NewReader(script)
	if o, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("nft: %w: %s", err, strings.TrimSpace(string(o)))
	}
	return nil
}
