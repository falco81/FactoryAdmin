package main

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Roles of players. They belong to the key of a player, so nobody gets them by using the same name.
//
//	admin      all commands in the chat, no rules
//	moderator  commands in the chat, no rules
//	trusted    the rules about players and the chat do not apply
const (
	roleAdmin     = "admin"
	roleModerator = "moderator"
	roleTrusted   = "trusted"
)

type roles struct {
	mu   sync.RWMutex
	keys map[string]string
}

func (s *server) loadRoles() error {
	rows, err := s.db.db.Query(`SELECT pubkey,role FROM players WHERE role<>''`)
	if err != nil {
		return err
	}
	defer rows.Close()
	keys := map[string]string{}
	for rows.Next() {
		var k, r string
		if err := rows.Scan(&k, &r); err != nil {
			return err
		}
		keys[k] = r
	}
	s.roles.mu.Lock()
	s.roles.keys = keys
	s.roles.mu.Unlock()
	return rows.Err()
}

func (s *server) roleOf(key string) string {
	s.roles.mu.RLock()
	defer s.roles.mu.RUnlock()
	return s.roles.keys[key]
}

func (s *server) postRole(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct{ Key, Role string }
	if !readJSON(w, r, &in) {
		return
	}
	in.Key = strings.ToUpper(in.Key)
	if in.Key == noKey || !validKey(in.Key) || !slices.Contains([]string{"", roleAdmin, roleModerator, roleTrusted}, in.Role) {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	name := s.db.playerName(in.Key)
	if _, err := s.db.db.Exec(`INSERT INTO players (pubkey,name,seen,role) VALUES (?,?,?,?) ON DUPLICATE KEY UPDATE role=VALUES(role)`, in.Key, name, time.Now().UTC(), in.Role); err != nil {
		oops(w, err)
		return
	}
	if err := s.loadRoles(); err != nil {
		oops(w, err)
		return
	}
	s.log(a, "player_role", "%s: %s", name, map[bool]string{true: "–", false: in.Role}[in.Role == ""])
	s.hub.broadcast("history", nil)
	reply(w, map[string]bool{"ok": true})
}

/* ---- commands in the chat ---- */

var staffCommands = []string{"!kick", "!ban", "!save", "!restart"}

var staffHelp = []string{"For the team: !kick NAME REASON, !ban NAME REASON, !save, !restart"}

// findPlayer splits "name reason", where the name may contain spaces. A number is the number of a client.
func findPlayer(text string, list []Client) (who Client, reason string, ok bool) {
	text = strings.TrimSpace(text)
	low := strings.ToLower(text)
	for _, c := range list {
		n := strings.ToLower(c.Name)
		if len(n) > len(strings.ToLower(who.Name)) && (low == n || strings.HasPrefix(low, n+" ")) {
			who, ok = c, true
		}
	}
	if ok {
		// Counted in letters, small and capital ones may differ in size.
		r := []rune(text)
		return who, strings.TrimSpace(string(r[min(len(r), utf8.RuneCountInString(who.Name)):])), true
	}
	number, rest, _ := strings.Cut(strings.TrimPrefix(text, "#"), " ")
	if id, err := strconv.Atoi(number); err == nil {
		for _, c := range list {
			if int(c.ID) == id {
				return c, strings.TrimSpace(rest), true
			}
		}
	}
	return Client{}, "", false
}

func (s *server) runStaffCommand(ctx context.Context, who Client, cmd, rest string) []string {
	role := s.roleOf(who.Key)
	if role != roleAdmin && role != roleModerator {
		return []string{"You may not do this."}
	}
	const broken = "This does not work right now."
	switch cmd {
	case "!save":
		if _, err := s.saveAs(ctx, "chat-"+time.Now().Format("0102-1504")); err != nil {
			return []string{broken}
		}
	case "!restart":
		if role != roleAdmin {
			return []string{"Only an administrator may restart the server."}
		}
		go func() { logErr("restart from the chat", s.restartGame(context.WithoutCancel(ctx), "restart")) }()
	default:
		c, reason, ok := findPlayer(rest, s.game.snapshot().Clients)
		if !ok {
			return []string{"There is no such player. Write the whole name or # and the number of the player."}
		}
		other := s.roleOf(c.Key)
		if c.ID == who.ID || other == roleAdmin || other == roleModerator && role != roleAdmin {
			return []string{"You may not do this to " + s.named(c.Name, c.Key) + "."}
		}
		kind, length := "kicked", kickLength
		if cmd == "!ban" {
			kind, length = "banned", 0
		}
		if err := s.keepOut(ctx, c, kind, reason, "", length); err != nil {
			return []string{broken}
		}
	}
	s.db.addAudit(who.Name, "staff_command", strings.TrimSpace(cmd+" "+rest))
	return []string{"Done."}
}
