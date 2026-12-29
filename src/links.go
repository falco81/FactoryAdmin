package main

import (
	"log"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

// One person may come with more accounts: who links Steam with Epic is reported by the game under another account than
// before. An administrator can join such accounts into one player. It never happens by itself, as a name and an address
// prove nothing and the role goes with it.

type accountLink struct {
	Key     string `json:"key"`  // the player that the account would be on its own
	Main    string `json:"main"` // the player that it belongs to
	Account string `json:"account"`
}

// keyOf is the player that an account belongs to. mu is held.
func (g *Game) keyOf(account, name string) string {
	key := playerKey(account, name)
	if main := g.links[key]; main != "" {
		return main
	}
	return key
}

func (s *store) accountLinks() ([]accountLink, error) {
	rows, err := s.db.Query(`SELECT pubkey,main,account FROM player_links ORDER BY created,pubkey`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []accountLink{}
	for rows.Next() {
		var l accountLink
		if err := rows.Scan(&l.Key, &l.Main, &l.Account); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *server) loadLinks() error {
	list, err := s.db.accountLinks()
	if err != nil {
		return err
	}
	links := map[string]string{}
	for _, l := range list {
		links[l.Key] = l.Main
	}
	s.game.mu.Lock()
	s.game.links = links
	s.game.mu.Unlock()
	return nil
}

// postLink joins two players into one, or takes an account out again.
func (s *server) postLink(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct{ Action, Key, Other string }
	if !readJSON(w, r, &in) {
		return
	}
	in.Key, in.Other = strings.ToUpper(in.Key), strings.ToUpper(in.Other)
	if in.Key == in.Other || in.Key == noKey || in.Other == noKey || !validKey(in.Key) || !validKey(in.Other) || in.Action != "join" && in.Action != "split" {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	var err error
	name, other := s.db.playerName(in.Key), s.db.playerName(in.Other)
	if in.Action == "join" {
		err = s.joinPlayers(in.Key, in.Other)
	} else {
		err = s.splitPlayer(in.Key, in.Other)
	}
	if err == nil { // may wait for the game, so nothing else is held up meanwhile
		err = s.powers.move(in.Key, in.Other, in.Action == "join")
	}
	if err != nil {
		oops(w, err)
		return
	}
	if in.Action == "join" {
		s.log(a, "player_join", "%s + %s", name, other)
	} else {
		s.log(a, "player_split", "%s", other)
	}
	s.powers.hurry()
	s.hub.markState()
	s.hub.broadcast("history", nil)
	reply(w, ok)
}

type query struct {
	text string
	args []any
}

// atOnce runs all of the queries or none.
func (s *store) atOnce(list []query) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range list {
		if _, err := tx.Exec(q.text, q.args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// joinPlayers gives everything of one player to another. What both of them have stays as the first one has it.
func (s *server) joinPlayers(main, other string) error {
	h := &s.history
	h.mu.Lock()
	defer h.mu.Unlock()
	accounts, err := s.db.accountsOf(other)
	if err != nil {
		return err
	}
	list := []query{
		{`INSERT INTO players (pubkey,name,seen,role,note) SELECT ?,o.name,o.seen,o.role,o.note FROM (SELECT * FROM players WHERE pubkey=?) o
			ON DUPLICATE KEY UPDATE role=IF(players.role='',VALUES(role),players.role),seen=GREATEST(players.seen,VALUES(seen)),
			note=IF(players.note='',VALUES(note),IF(VALUES(note)='',players.note,LEFT(CONCAT(players.note,'\n',VALUES(note)),1000)))`, []any{main, other}},
		{`UPDATE player_links SET main=? WHERE main=?`, []any{main, other}},
		{`DELETE FROM player_links WHERE pubkey=?`, []any{main}},
	}
	for _, account := range accounts {
		if key := playerKey(account, ""); key != main {
			list = append(list, query{`REPLACE INTO player_links (pubkey,main,account,created) VALUES (?,?,?,UTC_TIMESTAMP())`, []any{key, main, account}})
		}
	}
	list = append(list,
		query{`UPDATE visits SET pubkey=? WHERE pubkey=?`, []any{main, other}},
		query{`UPDATE blocks SET pubkey=? WHERE pubkey=?`, []any{main, other}},
		query{`DELETE FROM players WHERE pubkey=?`, []any{other}})
	if err := s.db.atOnce(list); err != nil {
		return err
	}
	for _, v := range h.here {
		if v.key == other {
			v.key = main
		}
	}
	if err := s.loadLinks(); err != nil {
		return err
	}
	s.game.rekey(func(c Client) bool { return c.Key == other }, main)
	if err := s.loadRoles(); err != nil {
		return err
	}
	s.rules.join(main, other, s.roles.kind(s.roleOf(main)).Exempt)
	return nil
}

// splitPlayer makes a player of their own from an account. The visits with that account go with it, the role stays.
func (s *server) splitPlayer(key, main string) error {
	h := &s.history
	h.mu.Lock()
	defer h.mu.Unlock()
	links, err := s.db.accountLinks()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(links, func(l accountLink) bool { return l.Key == key && l.Main == main })
	if i < 0 {
		return nil // somebody else was faster
	}
	account := links[i].Account
	if err := s.db.atOnce([]query{
		{`INSERT INTO players (pubkey,name,seen) SELECT ?,name,seen FROM visits WHERE pubkey=? AND account=? ORDER BY id DESC LIMIT 1 ON DUPLICATE KEY UPDATE seen=VALUES(seen)`, []any{key, main, account}},
		{`UPDATE visits SET pubkey=? WHERE pubkey=? AND account=?`, []any{key, main, account}},
		{`DELETE FROM player_links WHERE pubkey=?`, []any{key}},
	}); err != nil {
		return err
	}
	if err := s.loadLinks(); err != nil {
		return err
	}
	for _, id := range s.game.rekey(func(c Client) bool { return c.Key == main && c.Account == account }, key) {
		if v := h.here[id]; v != nil {
			v.key = key
		}
	}
	return nil
}

// rekey tells who the connected players are now, and returns those whom it changed.
func (g *Game) rekey(which func(Client) bool, key string) []uint32 {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := []uint32{}
	g.clients = slices.Clone(g.clients) // pages may be reading the old list
	for i := range g.clients {
		if which(g.clients[i]) {
			g.clients[i].Key = key
			out = append(out, g.clients[i].ID)
		}
	}
	return out
}

// accountsOf returns the accounts that a player came with, the latest first.
func (s *store) accountsOf(key string) ([]string, error) {
	rows, err := s.db.Query(`SELECT account FROM visits WHERE pubkey=? AND account<>'' GROUP BY account ORDER BY MAX(id) DESC`, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var x string
		if err := rows.Scan(&x); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// join gives the warnings and disconnections of one player to another. Who has a role that rules do not apply to has none.
func (r *rules) join(main, other string, exempt bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, w := range r.warned {
		if w.Who != other && (w.Who != main || !exempt) {
			continue
		}
		delete(r.warned, k)
		to := w.Rule + " " + main
		if have := r.warned[to]; !exempt && (have == nil || have.Count < w.Count) {
			w.Who = main
			r.warned[to] = w
		}
	}
	all := append(slices.Clone(r.strikes[main]), r.strikes[other]...)
	delete(r.strikes, other)
	delete(r.strikes, main)
	if !exempt && len(all) > 0 {
		slices.SortFunc(all, time.Time.Compare)
		r.strikes[main] = all
	}
	r.saveWarnings(time.Now())
}

// move keeps what FactoryAdmin switched on in the game known under the new key, so that it can be switched off again.
func (p *powers) move(to, from string, settings bool) error {
	p.run.Lock()
	defer p.run.Unlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	own, applied := maps.Clone(p.own), maps.Clone(p.applied)
	if len(applied[from]) > 0 {
		x := maps.Clone(applied[from])
		maps.Copy(x, applied[to])
		applied[to] = x
	}
	if settings {
		if len(own[to]) == 0 && len(own[from]) > 0 {
			own[to] = own[from]
		}
		delete(own, from)
		delete(applied, from)
		if err := p.srv.db.setJSONOption(powersOption, own); err != nil {
			return err
		}
	}
	if err := p.srv.db.setJSONOption(appliedOption, applied); err != nil {
		return err
	}
	p.own, p.applied = own, applied
	return nil
}

// forgetLinks drops links of players that were deleted.
func (s *server) forgetLinks() {
	if _, err := s.db.db.Exec(`DELETE FROM player_links WHERE main NOT IN (SELECT pubkey FROM players) AND main NOT IN (SELECT pubkey FROM visits)`); err != nil {
		log.Printf("players: %v", err)
		return
	}
	logErr("players", s.loadLinks())
}
