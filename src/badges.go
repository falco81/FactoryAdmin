package main

import (
	"cmp"
	"encoding/json"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

// A role is shown by a tag in front of the name. Neither the game nor Ficsit Remote Monitoring can
// rename a player, the names come from Steam and Epic. The tag is therefore put where the names are
// written by this program: in everything the server says in the chat, and in the web interface.

const badgesOption = "role_tags"

// validTag begins with a sign, so that a tag is not taken for a part of the name.
var validTag = regexp.MustCompile(`^[\p{P}\p{S}][\p{P}\p{S}\p{L}\p{N}\x{FE0F}\x{200D}]{0,11}$`)

type badges struct {
	mu   sync.RWMutex
	tags map[string]string // by role, empty for none
}

func standardBadges() map[string]string {
	return map[string]string{roleAdmin: "[Admin]", roleModerator: "[Mod]", roleTrusted: "[VIP]"}
}

func (b *badges) tag(role string) string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.tags[role]
}

func (b *badges) all() map[string]string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := map[string]string{}
	for k, v := range b.tags {
		out[k] = v
	}
	return out
}

// bare takes the tags from the beginning of a name, so that nobody pretends to have a role.
func (b *badges) bare(raw string) string {
	name := strings.TrimSpace(raw)
	for again := true; again; {
		again = false
		for _, tag := range b.all() {
			if tag == "" || len(name) < len(tag) || !strings.EqualFold(name[:len(tag)], tag) {
				continue
			}
			if rest := strings.TrimSpace(name[len(tag):]); rest != "" {
				name, again = rest, true
			}
		}
	}
	return name
}

func (s *server) tagOf(key string) string {
	role := ""
	if key != "" {
		role = s.roleOf(key)
	}
	return s.badges.tag(role)
}

// named is the name of a player for the chat of the game.
func (s *server) named(name, key string) string {
	name = s.badges.bare(name)
	if tag := s.tagOf(key); tag != "" {
		return tag + " " + name
	}
	return name
}

// speaker is the name of whom a line of the chat is about.
func (s *server) speaker(m ChatMessage) string { return s.named(m.Author, s.db.visitor(m.visit)) }

// visitor returns the key of the player of a visit.
func (s *store) visitor(visit int64) string {
	key := ""
	if visit != 0 {
		s.db.QueryRow(`SELECT pubkey FROM visits WHERE id=?`, visit).Scan(&key)
	}
	return key
}

func (s *server) loadBadges() error {
	saved := map[string]string{}
	text, err := s.db.option(badgesOption)
	if err != nil {
		return err
	}
	if text != "" {
		if err := json.Unmarshal([]byte(text), &saved); err != nil {
			log.Printf("tags of roles: %v", err)
		}
	}
	tags := standardBadges()
	for _, k := range s.roles.list() {
		if _, standard := tags[k.ID]; !standard {
			tags[k.ID] = ""
		}
	}
	for role := range tags {
		if t, there := saved[role]; there && (t == "" || validTag.MatchString(t)) {
			tags[role] = t
		}
	}
	s.badges.mu.Lock()
	s.badges.tags = tags
	s.badges.mu.Unlock()
	return nil
}

func (s *server) postBadges(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct{ Role, Tag string }
	if !readJSON(w, r, &in) {
		return
	}
	in.Tag = strings.TrimSpace(in.Tag)
	if !slices.ContainsFunc(s.roles.list(), func(k roleKind) bool { return k.ID == in.Role }) {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if in.Tag != "" && (!utf8.ValidString(in.Tag) || !validTag.MatchString(in.Tag)) {
		fail(w, http.StatusBadRequest, "role_tag")
		return
	}
	tags := s.badges.all()
	tags[in.Role] = in.Tag
	if err := s.db.setJSONOption(badgesOption, tags); err != nil {
		oops(w, err)
		return
	}
	if err := s.loadBadges(); err != nil {
		oops(w, err)
		return
	}
	s.log(a, "role_tag", "%s: %s", cmp.Or(s.roles.kind(in.Role).Name, in.Role), in.Tag)
	s.hub.broadcast("history", nil)
	s.hub.markState()
	reply(w, ok)
}
