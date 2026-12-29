package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Messages to players. The game shows them in its chat, with a sender and a colour of their own.
// Templates give them a look, automatic messages are sent when something happens.

const maxMessageText = 1500

type msgTemplate struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Builtin string `json:"builtin,omitempty"`
	Sender  string `json:"sender"`
	Colour  string `json:"colour"` // #rrggbb
	Text    string `json:"text"`   // with {text}
}

type msgRule struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Event      string   `json:"event"`
	Enabled    bool     `json:"enabled"`
	Template   string   `json:"template"`
	Texts      []string `json:"texts"` // they take turns
	Number     int64    `json:"number"`
	Delay      int      `json:"delay"`      // seconds
	Cooldown   int      `json:"cooldown"`   // minutes
	MinPlayers int      `json:"minPlayers"` // connected players
	Minutes    int      `json:"minutes"`    // for interval
	Time       string   `json:"time"`       // for daily and calendar
	Days       []int    `json:"days"`       // for daily, 0 is Sunday, empty means every day
	Date       string   `json:"date"`       // for calendar, MM-DD
	Words      string   `json:"words"`      // for chat_word, separated by commas
}

type msgEvent struct {
	Key    string   `json:"key"`
	Group  string   `json:"group"`
	Vars   []string `json:"vars,omitempty"`
	Number []int64  `json:"number,omitempty"` // default, minimum, maximum
	Delay  int      `json:"delay"`
	Live   bool     `json:"live"` // the event itself is known only with the mod
}

var (
	msgEvents = []msgEvent{
		{Key: "player_joined", Group: "players", Vars: []string{"player"}, Delay: 15},
		{Key: "player_first", Group: "players", Vars: []string{"player"}, Delay: 15},
		{Key: "player_left", Group: "players", Vars: []string{"player"}},
		{Key: "players_online", Group: "players", Vars: []string{"value"}, Number: []int64{4, 1, 127}},
		{Key: "chat_word", Group: "players", Vars: []string{"player"}, Live: true},
		{Key: "milestone", Group: "factory", Vars: []string{"value"}},
		{Key: "tier_reached", Group: "factory", Vars: []string{"value"}, Number: []int64{5, 1, 9}},
		{Key: "phase_reached", Group: "factory", Vars: []string{"value"}},
		{Key: "coupons_reached", Group: "factory", Vars: []string{"value"}, Number: []int64{100, 1, 1000000}},
		{Key: "power_out", Group: "factory", Vars: []string{"value"}, Live: true},
		{Key: "train_derailed", Group: "factory", Vars: []string{"train"}, Live: true},
		{Key: "contest_start", Group: "events", Vars: []string{"contest", "value"}},
		{Key: "contest_end", Group: "events", Vars: []string{"contest", "value"}},
		{Key: "map_change", Group: "events", Vars: []string{"value"}},
		{Key: "interval", Group: "times"},
		{Key: "daily", Group: "times"},
		{Key: "calendar", Group: "times"},
		{Key: "server_stop", Group: "server", Delay: 15},
		{Key: "restart_soon", Group: "server", Vars: []string{"value"}},
		{Key: "server_slow", Group: "server", Vars: []string{"value"}, Number: []int64{70, 5, 99}},
		{Key: "session_loaded", Group: "server"},
	}
	generalVars = []string{"server", "session", "played", "date", "time", "players", "limit", "tier", "rules"}
	colourForm  = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	placeholder = regexp.MustCompile(`\{(\w+)\}`)
)

func msgEventOf(key string) *msgEvent {
	for i := range msgEvents {
		if msgEvents[i].Key == key {
			return &msgEvents[i]
		}
	}
	return nil
}

// fill puts values in once, so that a name like {server} stays a name.
func fill(s string, vars map[string]string) string {
	return placeholder.ReplaceAllStringFunc(s, func(p string) string {
		if v, found := vars[p[1:len(p)-1]]; found {
			return v
		}
		return p
	})
}

// codeError is an error the web interface translates.
type codeError string

func (e codeError) Error() string { return string(e) }

func cleanMessage(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i := range lines {
		lines[i] = cleanText(lines[i])
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func parseColour(s string) colour {
	n, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	if err != nil || len(s) != 7 {
		return colour{1, 1, 1}
	}
	return colour{float64(n>>16&255) / 255, float64(n>>8&255) / 255, float64(n&255) / 255}
}

func (t *msgTemplate) check() error {
	t.Name, t.Sender, t.Text = cleanText(t.Name), cleanText(t.Sender), cleanMessage(t.Text)
	if utf8.RuneCountInString(t.Name) > 60 || t.Name == "" && t.Builtin == "" {
		return codeError("msg_name")
	}
	if utf8.RuneCountInString(t.Sender) > 32 || !colourForm.MatchString(t.Colour) {
		return codeError("bad_value")
	}
	if utf8.RuneCountInString(t.Text) > maxMessageText {
		return codeError("msg_long")
	}
	if !strings.Contains(t.Text, "{text}") {
		return codeError("msg_no_text")
	}
	return nil
}

func (r *msgRule) check() error {
	e := msgEventOf(r.Event)
	if e == nil {
		return codeError("bad_value")
	}
	r.Name = cleanText(r.Name)
	texts := []string{}
	for _, t := range r.Texts {
		if t = cleanMessage(t); t == "" {
			continue
		}
		if utf8.RuneCountInString(t) > maxMessageText {
			return codeError("msg_long")
		}
		texts = append(texts, t)
	}
	if r.Texts = texts; len(texts) > 50 {
		return codeError("msg_long")
	}
	if r.Enabled && len(texts) == 0 {
		return codeError("msg_empty")
	}
	if utf8.RuneCountInString(r.Name) > 60 {
		return codeError("msg_name")
	}
	if e.Number == nil {
		r.Number = 0
	} else if r.Number < e.Number[1] || r.Number > e.Number[2] {
		return codeError("msg_number")
	}
	if r.Delay < 0 || r.Delay > 600 || r.Event == "server_stop" && r.Delay > 60 || r.Cooldown < 0 || r.Cooldown > 100000 || r.MinPlayers < 0 || r.MinPlayers > 127 {
		return codeError("msg_number")
	}
	switch r.Event {
	case "interval":
		if r.Minutes < 1 || r.Minutes > 100000 {
			return codeError("msg_number")
		}
	case "daily", "calendar":
		if !clockForm.MatchString(r.Time) {
			return codeError("msg_time")
		}
		if _, err := time.Parse("2006-01-02", "2024-"+r.Date); r.Event == "calendar" && err != nil {
			return codeError("msg_time")
		}
		for _, d := range r.Days {
			if d < 0 || d > 6 {
				return codeError("msg_time")
			}
		}
	case "chat_word":
		if r.Words = cleanText(r.Words); r.Words == "" && r.Enabled || len(r.Words) > 300 {
			return codeError("msg_words")
		}
	}
	return nil
}

/* ---- database ---- */

func newID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// msgItems reads templates or rules; table is one of our own names.
func msgItems[T any](s *store, table string) ([]*T, error) {
	rows, err := s.db.Query(`SELECT data FROM ` + table + ` ORDER BY created, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*T{}
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		v := new(T)
		if err := json.Unmarshal([]byte(data), v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *store) saveMsgItem(table, id string, v any) error {
	b, err := json.Marshal(v)
	if err == nil {
		_, err = s.db.Exec(`INSERT INTO `+table+` (id, created, data) VALUES (?,?,?) ON DUPLICATE KEY UPDATE data=VALUES(data)`, id, time.Now().UTC(), string(b))
	}
	return err
}

type msgEntry struct {
	ID    int64     `json:"id"`
	Time  time.Time `json:"time"`
	Admin string    `json:"admin,omitempty"`
	Event string    `json:"event,omitempty"`
	Name  string    `json:"name,omitempty"`
	Text  string    `json:"text"`
	Error string    `json:"error,omitempty"`
}

func (s *store) addMsgLog(e *msgEntry) {
	b, err := json.Marshal(e)
	if err == nil {
		_, err = s.db.Exec(`INSERT INTO message_log (time, data) VALUES (?,?)`, e.Time, string(b))
	}
	if err == nil {
		_, err = s.db.Exec(`DELETE FROM message_log WHERE id <= (SELECT * FROM (SELECT id FROM message_log ORDER BY id DESC LIMIT 1 OFFSET 300) old)`)
	}
	logErr("messages", err)
}

func (s *store) msgLog(limit int) ([]msgEntry, error) {
	rows, err := s.db.Query(`SELECT id, data FROM message_log ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []msgEntry{}
	for rows.Next() {
		var id int64
		var data sql.RawBytes
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		var e msgEntry
		if json.Unmarshal(data, &e) == nil {
			e.ID = id
			out = append(out, e)
		}
	}
	return out, rows.Err()
}

/* ---- sending ---- */

type messages struct {
	srv *server

	mu        sync.RWMutex
	templates []*msgTemplate
	rules     []*msgRule
	turn      map[string]int
	sent      map[string]time.Time

	sending sync.Mutex
}

type happened struct {
	event  string
	vars   map[string]string
	number int64 // reached value
	before int64 // value before it
	text   string
}

func (m *messages) load() error {
	if err := m.reload(); err != nil {
		return err
	}
	if len(m.templates) == 0 {
		return m.seed()
	}
	return nil
}

func (m *messages) reload() error {
	t, err := msgItems[msgTemplate](m.srv.db, "message_templates")
	if err != nil {
		return err
	}
	r, err := msgItems[msgRule](m.srv.db, "message_rules")
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.templates, m.rules = t, r
	m.mu.Unlock()
	return nil
}

func builtinTemplates() []*msgTemplate {
	return []*msgTemplate{
		{Builtin: "plain", Sender: "Server", Colour: "#ffffff", Text: "{text}"},
		{Builtin: "ada", Sender: "ada", Colour: "#fa9549", Text: "{text}"},
		{Builtin: "notice", Sender: "FICSIT", Colour: "#5fd0ff", Text: "[ {text} ]"},
		{Builtin: "warning", Sender: "Server", Colour: "#ff5a4a", Text: "!! {text} !!"},
		{Builtin: "success", Sender: "Server", Colour: "#7ee081", Text: ">> {text}"},
		{Builtin: "frame", Sender: "Server", Colour: "#ffd166", Text: "==============================\n{text}\n=============================="},
	}
}

func (m *messages) seed() error {
	ids := map[string]string{}
	for _, t := range builtinTemplates() {
		t.ID = newID()
		ids[t.Builtin] = t.ID
		if err := m.srv.db.saveMsgItem("message_templates", t.ID, t); err != nil {
			return err
		}
	}
	for _, x := range []struct{ event, template, text string }{
		{"player_joined", "plain", "Welcome back, {player}!"},
		{"player_first", "notice", "Welcome to {server}, {player}!\n{rules}"},
		{"player_left", "plain", "{player} has left the factory."},
		{"milestone", "success", "Milestone reached: {value}"},
		{"phase_reached", "ada", "Project Assembly has reached {value}."},
		{"coupons_reached", "success", "The AWESOME Sink has given us {value} coupons."},
		{"power_out", "warning", "A fuse has blown in circuit {value}!"},
		{"train_derailed", "warning", "The train {train} has derailed!"},
		{"server_stop", "warning", "The server is going down in a moment. The game is being saved."},
		{"restart_soon", "warning", "The server restarts in {value} minutes."},
		{"chat_word", "plain", "{rules}"},
		{"interval", "plain", "Playing on {server}: {players} of {limit} pioneers, tier {tier}."},
	} {
		e := msgEventOf(x.event)
		r := &msgRule{ID: newID(), Event: x.event, Template: ids[x.template], Texts: []string{x.text}, Delay: e.Delay, Minutes: 60, Time: "20:00", Date: "12-24", Days: []int{}}
		if e.Number != nil {
			r.Number = e.Number[0]
		}
		if x.event == "chat_word" {
			r.Words = "!rules, !pravidla"
		}
		if err := m.srv.db.saveMsgItem("message_rules", r.ID, r); err != nil {
			return err
		}
	}
	return m.reload()
}

func (m *messages) template(id string) *msgTemplate {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, t := range m.templates {
		if t.ID == id {
			return t
		}
	}
	return &msgTemplate{Sender: "Server", Colour: "#ffffff", Text: "{text}"}
}

func (m *messages) vars(more map[string]string) map[string]string {
	s, now := m.srv.game.snapshot(), time.Now()
	v := map[string]string{"server": s.Game.Server, "session": s.Game.Session, "played": strconv.Itoa(s.Game.Duration/3600) + " h", "date": now.Format("2. 1. 2006"), "time": now.Format("15:04"),
		"players": strconv.Itoa(max(len(s.Clients), s.Game.Players)), "limit": strconv.Itoa(s.Game.Limit), "tier": strconv.Itoa(s.Game.Tier), "rules": m.srv.rules.text()}
	for k, x := range more {
		v[k] = x
	}
	return v
}

// chatParts splits a long text, because the chat shows only a few hundred letters at once.
func chatParts(text string) (out []string) {
	for _, l := range strings.Split(text, "\n") {
		r := []rune(strings.TrimSpace(l))
		for len(r) > 200 {
			at := 200
			for i := 200; i > 120; i-- {
				if r[i] == ' ' {
					at = i
					break
				}
			}
			out = append(out, string(r[:at]))
			r = []rune(strings.TrimSpace(string(r[at:])))
		}
		if len(r) > 0 {
			out = append(out, string(r))
		}
	}
	return out
}

func (m *messages) deliver(ctx context.Context, t *msgTemplate, text string, vars map[string]string) (string, error) {
	all := m.vars(vars)
	all["text"] = fill(text, all)
	whole := fill(t.Text, all)
	m.sending.Lock()
	defer m.sending.Unlock()
	for _, l := range chatParts(whole) {
		if err := m.srv.game.say(ctx, t.Sender, l, parseColour(t.Colour)); err != nil {
			return whole, err
		}
	}
	m.srv.history.told("notice", whole)
	return whole, nil
}

func (m *messages) record(e *msgEntry, err error) {
	e.Time = time.Now().UTC()
	if err != nil {
		e.Error, _ = codeOf(err)
		var c codeError
		if errors.As(err, &c) {
			e.Error = string(c)
		} else if errors.Is(err, errOffline) {
			e.Error = "offline"
		}
	}
	m.srv.db.addMsgLog(e)
	m.srv.hub.broadcast("messages", nil)
}

// fire sends everything that waits for an event.
func (m *messages) fire(h happened) {
	for _, r := range m.due(h, time.Now()) {
		go func() {
			time.Sleep(time.Duration(r.Delay) * time.Second)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			m.send(ctx, r, h)
		}()
	}
}

func (m *messages) due(h happened, now time.Time) (todo []*msgRule) {
	s := m.srv.game.snapshot()
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rules {
		if !r.Enabled || r.Event != h.event || len(s.Clients) < r.MinPlayers || r.Cooldown > 0 && now.Sub(m.sent[r.ID]) < time.Duration(r.Cooldown)*time.Minute {
			continue
		}
		if e := msgEventOf(r.Event); e.Number != nil && r.Event != "server_slow" && !(h.before < r.Number && h.number >= r.Number) {
			continue
		}
		if r.Event == "server_slow" && h.number >= r.Number {
			continue
		}
		if r.Event == "chat_word" && !hasWord(h.text, r.Words) {
			continue
		}
		m.sent[r.ID] = now
		todo = append(todo, r)
	}
	return todo
}

func (m *messages) send(ctx context.Context, r *msgRule, h happened) {
	m.mu.Lock()
	text := r.Texts[m.turn[r.ID]%len(r.Texts)]
	m.turn[r.ID]++
	m.mu.Unlock()
	whole, err := m.deliver(ctx, m.template(r.Template), text, h.vars)
	m.record(&msgEntry{Event: r.Event, Name: r.Name, Text: whole}, err)
}

// beforeStop tells players that the server goes down and gives them the time that is set.
func (m *messages) beforeStop(ctx context.Context) {
	s := m.srv.game.snapshot()
	if !s.Game.Script || len(s.Clients) == 0 {
		return
	}
	wait := 0
	for _, r := range m.due(happened{event: "server_stop"}, time.Now()) {
		m.send(ctx, r, happened{})
		wait = max(wait, r.Delay)
	}
	time.Sleep(time.Duration(wait) * time.Second)
}

func hasWord(text, words string) bool {
	text = " " + strings.ToLower(withoutAccents.Replace(strings.ToLower(text))) + " "
	for _, w := range strings.Split(words, ",") {
		w = withoutAccents.Replace(strings.ToLower(strings.TrimSpace(w)))
		if w == "" {
			continue
		}
		open := strings.HasSuffix(w, "*")
		w = strings.TrimSuffix(w, "*")
		for at := 0; ; {
			i := strings.Index(text[at:], w)
			if i < 0 || w == "" {
				break
			}
			i += at
			before, _ := utf8.DecodeLastRuneInString(text[:i])
			after, _ := utf8.DecodeRuneInString(text[i+len(w):])
			if !isLetter(before) && (open || !isLetter(after)) {
				return true
			}
			at = i + len(w)
		}
	}
	return false
}

func isLetter(r rune) bool { return r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127 }

func (m *messages) chat(c ChatMessage) {
	switch c.Kind {
	case "chat":
		m.fire(happened{event: "chat_word", text: c.Text, vars: map[string]string{"player": m.srv.speaker(c)}})
	case "leave":
		m.fire(happened{event: "player_left", vars: map[string]string{"player": m.srv.speaker(c)}})
	case "join":
		n := 0
		m.srv.db.db.QueryRow(`SELECT COUNT(*) FROM visits WHERE pubkey=(SELECT pubkey FROM visits WHERE id=?)`, c.visit).Scan(&n)
		event := "player_joined"
		if n == 1 {
			event = "player_first"
		}
		m.fire(happened{event: event, vars: map[string]string{"player": m.srv.speaker(c)}})
	}
}

// watch looks for changes of the game and for the times of messages.
func (m *messages) watch(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	var old Snapshot
	first, coupons, slow := true, int64(-1), 0
	last, next := time.Now(), time.Time{}
	interval := map[string]time.Time{}
	for {
		var now time.Time
		select {
		case <-ctx.Done():
			return
		case now = <-tick.C:
		}
		s := m.srv.game.snapshot()
		one := func(event string, value string) {
			m.fire(happened{event: event, vars: map[string]string{"value": value}})
		}
		if !first && s.Game.Connected && old.Game.Connected {
			m.fire(happened{event: "players_online", before: int64(len(old.Clients)), number: int64(len(s.Clients)), vars: map[string]string{"value": strconv.Itoa(len(s.Clients))}})
			if s.Game.Loads != old.Game.Loads {
				one("session_loaded", s.Game.Session)
				m.srv.recordChat(ChatMessage{Kind: "loaded", Text: s.Game.Session})
				coupons = -1
			} else if s.Game.Running {
				if s.Game.Schematic != old.Game.Schematic && old.Game.Schematic != "" && old.Game.Schematic != "None" && old.Game.Schematic != "." {
					one("milestone", readable(old.Game.Schematic))
					m.srv.recordChat(ChatMessage{Kind: "milestone", Text: readable(old.Game.Schematic)})
				}
				if s.Game.Tier > old.Game.Tier {
					m.fire(happened{event: "tier_reached", before: int64(old.Game.Tier), number: int64(s.Game.Tier), vars: map[string]string{"value": strconv.Itoa(s.Game.Tier)}})
				}
				if s.Game.Phase != old.Game.Phase && old.Game.Phase != "" && old.Game.Phase != "." {
					one("phase_reached", readable(s.Game.Phase))
					m.srv.recordChat(ChatMessage{Kind: "phase", Text: readable(s.Game.Phase)})
				}
			}
		}
		if s.Game.Connected {
			if first || s.Game.Paused != old.Game.Paused && old.Game.Connected {
				if !first {
					kind := "unpaused"
					if s.Game.Paused {
						kind = "paused"
					}
					m.srv.history.told(kind, "")
				}
			}
			first, old = false, s
		} else {
			first = true
		}
		if now.After(next) && s.Game.Running {
			next = now.Add(time.Minute)
			if f := m.srv.factory.figures(ctx); f.Coupons != nil {
				n := int64(*f.Coupons)
				if coupons >= 0 && n > coupons {
					m.fire(happened{event: "coupons_reached", before: coupons, number: n, vars: map[string]string{"value": strconv.FormatInt(n, 10)}})
				}
				coupons = n
			}
		}
		if s.Game.Running && !s.Game.Paused && s.Game.Tick > 0 {
			speed := int64(s.Game.Tick / m.srv.fullSpeed() * 100)
			if speed < 99 {
				slow++
			} else {
				slow = 0
			}
			if slow >= 24 && slow%24 == 0 { // two minutes
				m.fire(happened{event: "server_slow", number: speed, vars: map[string]string{"value": strconv.FormatInt(speed, 10)}})
			}
		}
		m.times(last, now, interval)
		last = now
	}
}

// readable turns a name of a class such as Schematic_5-1_C into words.
func readable(s string) string {
	s = strings.TrimSuffix(s, "_C")
	for _, p := range []string{"Schematic_", "GP_Project_Assembly_", "Research_"} {
		s = strings.TrimPrefix(s, p)
	}
	return strings.ReplaceAll(s, "_", " ")
}

// times fires what is planned between two looks at the clock.
func (m *messages) times(last, now time.Time, interval map[string]time.Time) {
	m.mu.RLock()
	list := slices.Clone(m.rules)
	m.mu.RUnlock()
	go1 := func(r *msgRule) {
		s := m.srv.game.snapshot()
		if len(s.Clients) < max(1, r.MinPlayers) || !s.Game.Script {
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			m.send(ctx, r, happened{})
		}()
	}
	for _, r := range list {
		if !r.Enabled {
			continue
		}
		switch r.Event {
		case "interval":
			if interval[r.ID].IsZero() {
				interval[r.ID] = now
			}
			if now.Sub(interval[r.ID]) >= time.Duration(r.Minutes)*time.Minute {
				interval[r.ID] = now
				go1(r)
			}
		case "daily", "calendar":
			c, err := time.Parse("15:04", r.Time)
			if err != nil {
				continue
			}
			at := time.Date(now.Year(), now.Month(), now.Day(), c.Hour(), c.Minute(), 0, 0, now.Location())
			if !(at.After(last) && !at.After(now)) || r.Event == "calendar" && now.Format("01-02") != r.Date || r.Event == "daily" && len(r.Days) > 0 && !slices.Contains(r.Days, int(now.Weekday())) {
				continue
			}
			go1(r)
		}
	}
}

/* ---- web interface ---- */

func (s *server) getMessages(w http.ResponseWriter, _ *http.Request, _ *Admin) {
	l, err := s.db.msgLog(100)
	if err != nil {
		oops(w, err)
		return
	}
	s.messages.mu.RLock()
	t, r := slices.Clone(s.messages.templates), slices.Clone(s.messages.rules)
	s.messages.mu.RUnlock()
	zone, _ := time.Now().Zone()
	reply(w, map[string]any{"now": time.Now().Format("15:04"), "zone": zone, "templates": t, "rules": r, "events": msgEvents, "vars": generalVars, "log": l, "values": s.messages.vars(nil)})
}

func (s *server) postMessages(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		Action   string
		ID       string
		Text     string
		Template *msgTemplate
		Rule     *msgRule
		Look     string
	}
	if !readJSON(w, r, &in) {
		return
	}
	m := &s.messages
	var err error
	drop := func(table string) error {
		_, err := s.db.db.Exec(`DELETE FROM `+table+` WHERE id=?`, in.ID)
		return err
	}
	switch in.Action {
	case "send":
		text := cleanMessage(in.Text)
		if text == "" || utf8.RuneCountInString(text) > maxMessageText {
			fail(w, http.StatusBadRequest, "bad_text")
			return
		}
		var whole string
		whole, err = m.deliver(r.Context(), m.template(in.Look), text, nil)
		m.record(&msgEntry{Admin: a.Name, Text: whole}, err)
		s.log(a, "message", "%s", whole)
	case "template":
		if in.Template == nil {
			fail(w, http.StatusBadRequest, "bad_request")
			return
		}
		t := in.Template
		if old := m.template(t.ID); old.ID != "" {
			t.Builtin = old.Builtin
		} else {
			t.ID, t.Builtin = newID(), ""
		}
		if err = t.check(); err == nil {
			err = s.db.saveMsgItem("message_templates", t.ID, t)
			s.log(a, "message_template", "%s", t.Name)
		}
	case "template_reset":
		for _, b := range builtinTemplates() {
			if old := m.template(in.ID); old.ID != "" && old.Builtin == b.Builtin {
				b.ID = old.ID
				err = s.db.saveMsgItem("message_templates", b.ID, b)
			}
		}
	case "template_delete":
		if m.template(in.ID).Builtin != "" {
			fail(w, http.StatusBadRequest, "msg_builtin")
			return
		}
		err = drop("message_templates")
		s.log(a, "message_template_delete", "")
	case "rule":
		if in.Rule == nil {
			fail(w, http.StatusBadRequest, "bad_request")
			return
		}
		if err = in.Rule.check(); err == nil {
			m.mu.RLock()
			known := slices.ContainsFunc(m.rules, func(x *msgRule) bool { return x.ID == in.Rule.ID })
			m.mu.RUnlock()
			if !known {
				in.Rule.ID = newID()
			}
			err = s.db.saveMsgItem("message_rules", in.Rule.ID, in.Rule)
			s.log(a, "message_rule", "%s", in.Rule.Event)
		}
	case "test":
		if in.Rule == nil {
			fail(w, http.StatusBadRequest, "bad_request")
			return
		}
		x := in.Rule
		x.Enabled = true
		if err = x.check(); err == nil {
			var whole string
			whole, err = m.deliver(r.Context(), m.template(x.Template), x.Texts[0], map[string]string{"player": a.Name, "value": "5", "train": "Train", "contest": "100000 points"})
			m.record(&msgEntry{Admin: a.Name, Event: x.Event, Name: x.Name, Text: whole}, err)
		}
	case "clear":
		_, err = s.db.db.Exec(`DELETE FROM message_log`)
	case "rule_delete":
		err = drop("message_rules")
		s.log(a, "message_rule_delete", "")
	default:
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if e := m.reload(); err == nil {
		err = e
	}
	if err != nil {
		oops(w, err)
		return
	}
	s.hub.broadcast("messages", nil)
	reply(w, ok)
}
