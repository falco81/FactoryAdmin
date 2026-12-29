package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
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
//
// Administrators can add roles of their own. Every role can also give powers in the game, see powers.go.
const (
	roleAdmin     = "admin"
	roleModerator = "moderator"
	roleTrusted   = "trusted"
)

const (
	rolesOption = "role_kinds"
	mostRoles   = 30
)

var ownRoleID = regexp.MustCompile(`^own-[0-9a-f]{8}$`) // fits into the column of players

type roleKind struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`  // empty for the built-in ones, pages know theirs
	Staff  string   `json:"staff"` // whose commands in the chat it has: roleAdmin, roleModerator or none
	Exempt bool     `json:"exempt"`
	Powers []string `json:"powers"`
}

type roles struct {
	mu    sync.RWMutex
	keys  map[string]string
	kinds []roleKind
}

func builtinRoles() []roleKind {
	return []roleKind{{roleAdmin, "", roleAdmin, true, []string{}}, {roleModerator, "", roleModerator, true, []string{}}, {roleTrusted, "", "", true, []string{}}}
}

func (r *roles) list() []roleKind {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.Clone(r.kinds)
}

// kind returns what a role means, nothing for a role that does not exist any more.
func (r *roles) kind(id string) roleKind {
	for _, k := range r.list() {
		if k.ID == id {
			return k
		}
	}
	for _, k := range builtinRoles() {
		if k.ID == id {
			return k
		}
	}
	return roleKind{}
}

// staffOf tells whose commands a player may use in the chat.
func (s *server) staffOf(key string) string { return s.roles.kind(s.roleOf(key)).Staff }

func (s *server) loadKinds() error {
	text, err := s.db.option(rolesOption)
	if err != nil {
		return err
	}
	saved := []roleKind{}
	if text != "" {
		if err := json.Unmarshal([]byte(text), &saved); err != nil {
			log.Printf("roles: %v", err)
		}
	}
	kinds := builtinRoles()
	for _, k := range saved {
		if k.Powers == nil || !validPowers(k.Powers) {
			k.Powers = []string{}
		}
		if i := slices.IndexFunc(kinds, func(x roleKind) bool { return x.ID == k.ID }); i >= 0 {
			kinds[i].Powers = k.Powers
		} else if ownRoleID.MatchString(k.ID) {
			kinds = append(kinds, k)
		}
	}
	s.roles.mu.Lock()
	s.roles.kinds = kinds
	s.roles.mu.Unlock()
	return nil
}

// postRoleKind adds, changes and deletes roles. Of the built-in ones only the powers can be changed.
func (s *server) postRoleKind(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		Action, Tag string
		Role        roleKind
	}
	if !readJSON(w, r, &in) {
		return
	}
	k, kinds := in.Role, s.roles.list()
	at := slices.IndexFunc(kinds, func(x roleKind) bool { return x.ID == k.ID })
	own := ownRoleID.MatchString(k.ID)
	k.Name, in.Tag = cleanText(k.Name), strings.TrimSpace(in.Tag)
	if !validPowers(k.Powers) || !slices.Contains([]string{"", roleAdmin, roleModerator}, k.Staff) || !slices.Contains([]string{"save", "delete"}, in.Action) {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	k.Powers = slices.DeleteFunc(slices.Clone(powerNames), func(x string) bool { return !slices.Contains(in.Role.Powers, x) })
	tags := s.badges.all()
	switch {
	case in.Action == "delete" && own && at >= 0:
		k = kinds[at]
		if _, err := s.db.db.Exec(`UPDATE players SET role='' WHERE role=?`, k.ID); err != nil {
			oops(w, err)
			return
		}
		kinds = slices.Delete(kinds, at, at+1)
		delete(tags, k.ID)
	case in.Action == "save" && at >= 0 && !own:
		kinds[at].Powers = k.Powers
	case in.Action == "save" && (own && at >= 0 || k.ID == ""):
		if n := utf8.RuneCountInString(k.Name); n < 1 || n > 40 {
			fail(w, http.StatusBadRequest, "role_name")
			return
		}
		if slices.ContainsFunc(kinds, func(x roleKind) bool { return x.ID != k.ID && strings.EqualFold(x.Name, k.Name) }) {
			fail(w, http.StatusConflict, "role_same")
			return
		}
		if in.Tag != "" && !validTag.MatchString(in.Tag) {
			fail(w, http.StatusBadRequest, "role_tag")
			return
		}
		if k.ID == "" {
			if len(kinds) >= mostRoles {
				fail(w, http.StatusConflict, "role_many")
				return
			}
			b := make([]byte, 4)
			rand.Read(b)
			k.ID = "own-" + hex.EncodeToString(b)
			kinds = append(kinds, k)
		} else {
			kinds[at] = k
		}
		tags[k.ID] = in.Tag
	default:
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if err := errors.Join(s.db.setJSONOption(rolesOption, kinds), s.db.setJSONOption(badgesOption, tags)); err != nil {
		oops(w, err)
		return
	}
	if err := errors.Join(s.loadKinds(), s.loadRoles(), s.loadBadges()); err != nil {
		oops(w, err)
		return
	}
	s.powers.hurry()
	s.log(a, "role_"+in.Action, "%s", strings.TrimSpace(cmp.Or(k.Name, k.ID)+" "+strings.Join(k.Powers, " ")))
	s.hub.broadcast("history", nil)
	s.hub.markState()
	reply(w, map[string]string{"id": k.ID})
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
	if in.Key == noKey || !validKey(in.Key) || in.Role != "" && !slices.ContainsFunc(s.roles.list(), func(k roleKind) bool { return k.ID == in.Role }) {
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
	s.log(a, "player_role", "%s: %s", name, cmp.Or(s.roles.kind(in.Role).Name, in.Role, "–"))
	s.powers.hurry()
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
	role := s.staffOf(who.Key)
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
		other := s.staffOf(c.Key)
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
