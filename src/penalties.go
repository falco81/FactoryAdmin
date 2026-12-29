package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Warnings of players who break a rule, their disconnections and automatic bans. All of it is kept
// in the database, so a restart does not wipe the slate.

const (
	banRule         = "auto_ban"
	warningsOption  = "rule_warnings"
	penaltiesOption = "rule_strikes"
	never           = -1 // warnings that are not forgotten
)

var (
	forgetChoices = []int64{5, 15, 30, 60, 180, 720, 1440, 10080, 43200, never}
	withinChoices = []int64{1, 7, 14, 30, 90, 180, 365}
	lengthChoices = []int64{1, 3, 7, 14, 30, 60, 90, 180, 365, 0} // 0 is for good
)

// offences are the rules whose disconnections may lead to a ban.
var offences = []struct{ key, english, czech string }{
	{"bad_words", "rude words", "sprostá slova"},
	{"flood", "flooding the chat", "zahlcování chatu"},
	{teamNames, "names like the server team", "jména podobná správcům"},
	{"idle", "standing idle on a full server", "nečinnost na plném serveru"},
}

func isOffence(key string) bool {
	for _, o := range offences {
		if o.key == key {
			return true
		}
	}
	return false
}

// counted lists the offences that lead to a ban now.
func (g *gameRules) counted() []string {
	return slices.DeleteFunc(slices.Clone(g.Rules[banRule].Counts), func(k string) bool { return !g.on(k) })
}

func offenceNames(keys []string, lang string) string {
	names, or := []string{}, " or "
	if lang == "cs" {
		or = " nebo "
	}
	for _, o := range offences {
		if !slices.Contains(keys, o.key) {
			continue
		} else if lang == "cs" {
			names = append(names, o.czech)
		} else {
			names = append(names, o.english)
		}
	}
	if n := len(names); n > 1 {
		return strings.Join(names[:n-1], ", ") + or + names[n-1]
	}
	return strings.Join(names, "")
}

// warnings of one player for one rule.
type warnings struct {
	Rule  string    `json:"rule"`
	Who   string    `json:"who"`
	Count int       `json:"count"`
	Last  time.Time `json:"last"`
	Visit int64     `json:"visit,omitempty"` // a name is looked at once in a visit
}

// over tells whether the warnings no longer count.
func (w *warnings) over(now time.Time, forget int64) bool {
	return forget > 0 && now.Sub(w.Last) >= time.Duration(forget)*time.Minute
}

// add counts another offence and tells whether it is one too many. Offences that came long after
// the previous one start from the beginning.
func (w *warnings) add(now time.Time, allowed int, forget int64) bool {
	if w.over(now, forget) {
		w.Count = 0
	}
	w.Count, w.Last = w.Count+1, now
	return w.Count > allowed
}

func recentStrikes(list []time.Time, days int64, now time.Time) []time.Time {
	out := []time.Time{}
	for _, t := range list {
		if now.Sub(t) < time.Duration(days)*24*time.Hour {
			out = append(out, t)
		}
	}
	return out
}

// warnsBefore is how many warnings come before the disconnection.
func (g *gameRules) warnsBefore(rule string) int {
	if rule == "flood" {
		return 1
	}
	return int(g.num(rule))
}

func (r *rules) loadWarnings() {
	r.srv.db.jsonOption(warningsOption, &r.warned)
	r.srv.db.jsonOption(penaltiesOption, &r.strikes)
	if r.warned == nil {
		r.warned = map[string]*warnings{}
	}
	if r.strikes == nil {
		r.strikes = map[string][]time.Time{}
	}
	for k, w := range r.warned {
		if w == nil {
			delete(r.warned, k)
		}
	}
}

// saveWarnings drops what is forgotten and keeps the rest over a restart. mu is held.
func (r *rules) saveWarnings(now time.Time) {
	for k, w := range r.warned {
		if w.over(now, r.now.opt(w.Rule, "forget")) {
			delete(r.warned, k)
		}
	}
	for id, l := range r.strikes {
		if l = recentStrikes(l, r.now.opt(banRule, "within"), now); len(l) == 0 {
			delete(r.strikes, id)
		} else {
			r.strikes[id] = l
		}
	}
	logErr("rules", r.srv.db.setJSONOption(warningsOption, r.warned))
	logErr("rules", r.srv.db.setJSONOption(penaltiesOption, r.strikes))
}

// count adds an offence and tells how many there are, or that it is one too many. mu is held.
func (r *rules) count(c Client, rule string, visit int64, now time.Time) (n int, over bool) {
	k := rule + " " + c.Key
	w := r.warned[k]
	if w == nil {
		w = &warnings{Rule: rule, Who: c.Key}
		r.warned[k] = w
	}
	over = w.add(now, r.now.warnsBefore(rule), r.now.opt(rule, "forget"))
	if n, w.Visit = w.Count, visit; over {
		delete(r.warned, k)
	}
	r.saveWarnings(now)
	return n, over
}

// offence warns a player who broke a rule, or disconnects them when they were warned enough.
func (r *rules) offence(ctx context.Context, c Client, rule string, visit int64, en, cs string) {
	r.mu.Lock()
	allowed := r.now.warnsBefore(rule)
	n, over := r.count(c, rule, visit, time.Now())
	r.mu.Unlock()
	if over {
		r.punish(ctx, c, rule, en, cs)
		return
	}
	of := fmt.Sprintf("%d/%d", n, allowed)
	if n == allowed {
		en, cs = en+" Next time the server disconnects you.", cs+" Příště tě server odpojí."
	}
	who := r.srv.named(c.Name, c.Key)
	r.say(ctx, who+": "+en+" Warning "+of+".", who+": "+cs+" Upozornění "+of+".")
	r.srv.db.addAudit(rulesName, "rule_warned", c.Name+": "+rule+" "+of)
	r.srv.history.add("rule_warned", c, rule+" "+of)
	r.srv.hub.broadcast("history", nil)
}

// leaving notes that a player is being disconnected. The game drops the connection only after a
// while, and nobody should be punished twice in the meantime.
func (r *rules) leaving(key string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, t := range r.turned {
		if now.Sub(t) >= kickLength {
			delete(r.turned, k)
		}
	}
	if _, there := r.turned[key]; there {
		return true
	}
	r.turned[key] = now
	return false
}

func (r *rules) isLeaving(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, there := r.turned[key]
	return there && time.Since(t) < kickLength
}

func (r *rules) stays(key string) { r.mu.Lock(); delete(r.turned, key); r.mu.Unlock() }

// strike notes a disconnection and tells whether it was the last straw. mu is held.
func (r *rules) strike(key, rule string, now time.Time) (ban bool) {
	g := r.now
	if !g.on(banRule) || !slices.Contains(g.Rules[banRule].Counts, rule) {
		return false
	}
	list := append(recentStrikes(r.strikes[key], g.opt(banRule, "within"), now), now)
	if ban = int64(len(list)) >= g.num(banRule); ban {
		delete(r.strikes, key)
	} else {
		r.strikes[key] = list
	}
	r.saveWarnings(now)
	return ban
}

// punish disconnects somebody who did not listen, and bans them when it happens too often.
func (r *rules) punish(ctx context.Context, c Client, rule, en, cs string) {
	now := time.Now()
	if r.leaving(c.Key, now) {
		return
	}
	r.mu.Lock()
	days := r.now.opt(banRule, "length")
	ban := r.strike(c.Key, rule, now)
	r.mu.Unlock()
	kind, length := "rule_kick", kickLength
	who := r.srv.named(c.Name, c.Key)
	if ban {
		kind, length = "rule_ban", time.Duration(days)*24*time.Hour
		r.say(ctx, who+": "+en+" The server bans you "+banLength(days, "en")+".", who+": "+cs+" Dostáváš ban "+banLength(days, "cs")+".")
	} else {
		r.say(ctx, who+": "+en+" The server disconnects you for 2 minutes.", who+": "+cs+" Server tě na 2 minuty odpojuje.")
	}
	time.Sleep(3 * time.Second) // to read it
	if err := r.srv.keepOut(ctx, c, kind, rule, rule, length); err != nil {
		r.stays(c.Key)
		logErr("rules", err)
		return
	}
	r.srv.db.addAudit(rulesName, kind, c.Name+": "+rule)
	r.srv.hub.broadcast("history", nil)
}

// pardon forgets the warnings of one player or of everybody.
func (r *rules) pardon(key string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, w := range r.warned {
		if key == "" || w.Who == key {
			delete(r.warned, k)
		}
	}
	for id := range r.strikes {
		if key == "" || id == key {
			delete(r.strikes, id)
		}
	}
	r.saveWarnings(time.Now())
}

type shownWarning struct {
	Rule  string     `json:"rule"`
	Count int        `json:"count"`
	Of    int        `json:"of"`
	Until *time.Time `json:"until"` // nothing when they are never forgotten
}

// warningsNow lists the warnings that count, by the key of the player.
func (r *rules) warningsNow() map[string][]shownWarning {
	r.mu.Lock()
	defer r.mu.Unlock()
	g, now, out := r.now, time.Now(), map[string][]shownWarning{}
	for _, w := range r.warned {
		forget, of := g.opt(w.Rule, "forget"), g.warnsBefore(w.Rule)
		if !g.on(w.Rule) || w.over(now, forget) || of == 0 {
			continue
		}
		x := shownWarning{Rule: w.Rule, Count: min(w.Count, of), Of: of}
		if forget > 0 {
			t := w.Last.Add(time.Duration(forget) * time.Minute).UTC()
			x.Until = &t
		}
		out[w.Who] = append(out[w.Who], x)
	}
	if g.on(banRule) {
		within := g.opt(banRule, "within")
		for id, l := range r.strikes {
			if l = recentStrikes(l, within, now); len(l) > 0 {
				of := int(g.num(banRule))
				t := l[0].AddDate(0, 0, int(within)).UTC()
				out[id] = append(out[id], shownWarning{Rule: banRule, Count: min(len(l), of), Of: of, Until: &t})
			}
		}
	}
	for _, l := range out {
		slices.SortFunc(l, func(a, b shownWarning) int { return strings.Compare(b.Rule, a.Rule) })
	}
	return out
}

// banLength puts the length of a ban into words.
func banLength(days int64, lang string) string {
	if days <= 0 {
		return map[bool]string{true: "navždy", false: "for good"}[lang == "cs"]
	}
	return map[bool]string{true: "na ", false: "for "}[lang == "cs"] + amount(days, "days", lang)
}

/* ---- rules in automatic messages ---- */

// Automatic messages that can take the rules over.
var ruleMessages = []string{"player_first", "player_joined", "chat_word"}

// ruleMessage finds the automatic message of an event. For words in the chat it is the one about rules.
func (m *messages) ruleMessage(event string) *msgRule {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var first *msgRule
	for _, r := range m.rules {
		if r.Event != event {
			continue
		}
		c := *r
		c.Texts = slices.Clone(r.Texts)
		if event == "chat_word" {
			if hasWord("rules pravidla", strings.ReplaceAll(r.Words, "!", "")) {
				return &c
			}
		} else if usesRules(r) && r.Enabled {
			return &c
		} else if first == nil {
			first = &c
		}
	}
	return first
}

func usesRules(r *msgRule) bool {
	return slices.ContainsFunc(r.Texts, func(t string) bool { return strings.Contains(t, "{rules}") })
}

// putRules adds the rules to a message or takes them out. The rest of its text stays.
func putRules(msg *msgRule, on bool, lang string) {
	switch {
	case on && msg.Event == "chat_word":
		if !usesRules(msg) {
			msg.Texts = []string{"{rules}"} // the old text was a list of rules too
		}
	case on:
		if len(msg.Texts) == 0 {
			msg.Texts = []string{map[string]string{"en": "Welcome to {server}, {player}!", "cs": "Vítej na {server}, {player}!", "both": "Vítej / Welcome, {player}!"}[lang]}
		}
		for i, t := range msg.Texts {
			if !strings.Contains(t, "{rules}") {
				t += "\n{rules}"
			}
			msg.Texts[i] = strings.ReplaceAll(t, " {rules}", "\n{rules}") // the first rule begins a line
		}
	default:
		for i, t := range msg.Texts {
			msg.Texts[i] = strings.TrimSpace(strings.ReplaceAll(t, "{rules}", ""))
		}
		if msg.Texts = slices.DeleteFunc(msg.Texts, func(t string) bool { return t == "" }); len(msg.Texts) == 0 {
			msg.Enabled = false
		}
	}
	if on {
		msg.Enabled = true
	}
}

func (r *rules) use(event string, on bool) error {
	m := &r.srv.messages
	msg := m.ruleMessage(event)
	if msg == nil {
		if !on {
			return nil
		}
		msg = &msgRule{ID: newID(), Event: event, Texts: []string{}, Days: []int{}, Delay: msgEventOf(event).Delay, Template: m.anyTemplate(), Minutes: 60, Time: "20:00", Date: "12-24"}
		if event == "chat_word" {
			msg.Words = "!rules, !pravidla"
		}
	}
	putRules(msg, on, r.current().Lang)
	if err := msg.check(); err != nil {
		return err
	}
	if err := r.srv.db.saveMsgItem("message_rules", msg.ID, msg); err != nil {
		return err
	}
	r.srv.hub.broadcast("messages", nil)
	return m.reload()
}

func (m *messages) anyTemplate() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(m.templates) == 0 {
		return ""
	}
	return m.templates[0].ID
}

// uses tells which messages contain the rules now.
func (r *rules) uses() []map[string]any {
	out := []map[string]any{}
	for _, e := range ruleMessages {
		m := r.srv.messages.ruleMessage(e)
		out = append(out, map[string]any{"event": e, "on": m != nil && m.Enabled && usesRules(m)})
	}
	return out
}
