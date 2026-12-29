package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Rules of the server. Some are only words, others are watched and carried out by the server.
// All that are switched on make up the text {rules} for messages to players.

type ruleOption struct {
	Key     string   `json:"key"`
	Kind    string   `json:"kind"` // number, choice, clock (minutes of the day), weekday (0 is Sunday) or pick
	Unit    string   `json:"unit,omitempty"`
	Limits  [3]int64 `json:"limits"` // default, minimum, maximum
	Choices []string `json:"choices,omitempty"`
	Picks   []int64  `json:"picks,omitempty"` // usual values of a pick
}

type ruleDef struct {
	Key     string       `json:"key"`
	Group   string       `json:"group"`
	Number  []int64      `json:"limits,omitempty"` // default, minimum, maximum
	Unit    string       `json:"unit,omitempty"`
	Words   bool         `json:"takes_words,omitempty"`
	Danger  bool         `json:"danger,omitempty"` // it ends the running game
	Live    bool         `json:"live,omitempty"`   // it needs the mod
	Quiet   bool         `json:"quiet,omitempty"`  // players are not told about it
	Warns   bool         `json:"warns,omitempty"`  // warnings come before the disconnection
	Bans    bool         `json:"bans,omitempty"`   // disconnections by chosen rules lead to a ban
	Options []ruleOption `json:"optionDefs,omitempty"`
	english string
	czech   string
}

func number(key, unit string, standard, least, most int64) ruleOption {
	return ruleOption{Key: key, Kind: "number", Unit: unit, Limits: [3]int64{standard, least, most}}
}

func choice(key string, list ...string) ruleOption {
	return ruleOption{Key: key, Kind: "choice", Limits: [3]int64{0, 0, int64(len(list) - 1)}, Choices: list}
}

// pickOf offers the usual values. The limits are those of the list.
func pickOf(key string, standard int64, picks []int64) ruleOption {
	return ruleOption{Key: key, Kind: "pick", Limits: [3]int64{standard, slices.Min(picks), slices.Max(picks)}, Picks: picks}
}

func clockOf(key string, standard int64) ruleOption {
	return ruleOption{Key: key, Kind: "clock", Limits: [3]int64{standard, 0, 24*60 - 1}}
}

const (
	contestRule = "contest"
	mapRule     = "new_map"
	restartRule = "restart_daily"
	leastToKick = 3
)

var contestKinds = []string{"points", "coupons", "buildings", "tier"}

var ruleDefs = []ruleDef{
	{Key: "fair", Group: "words", english: "Be polite and help one another.", czech: "Chovej se slušně a pomáhej ostatním."},
	{Key: "no_dismantle", Group: "words", english: "Do not dismantle what others have built.", czech: "Nebourej, co postavil někdo jiný."},
	{Key: "no_stealing", Group: "words", english: "Do not take items from the storage of others without asking.", czech: "Neber bez dovolení předměty z cizích skladů."},
	{Key: "power_care", Group: "words", english: "Check the power before you connect new machines, so that no fuse blows.", czech: "Než připojíš nové stroje, zkontroluj elektřinu, ať nevypadnou pojistky."},
	{Key: "tidy", Group: "words", english: "Clean up after yourself: crates, unused belts and temporary buildings.", czech: "Uklízej po sobě: bedny, nepoužívané pásy a dočasné stavby."},
	{Key: "ask_plans", Group: "words", english: "Agree on large changes with the others first.", czech: "Na velkých změnách se nejdřív domluv s ostatními."},
	{Key: "trains", Group: "words", english: "Do not block railways and roads.", czech: "Neblokuj koleje ani cesty."},
	{Key: "nuclear", Group: "words", english: "No nuclear waste near the places of others.", czech: "Žádný jaderný odpad v blízkosti ostatních."},
	{Key: "nodes", Group: "words", english: "Do not take resource nodes that somebody else is already using.", czech: "Nezabírej ložiska, která už někdo používá."},
	{Key: "newcomers", Group: "words", english: "Welcome new players and show them around.", czech: "Přivítej nové hráče a proveď je továrnou."},

	{Key: restartRule, Group: "care", Danger: false, Quiet: false, Options: []ruleOption{choice("every", "day", "week"), {Key: "day", Kind: "weekday", Limits: [3]int64{1, 0, 6}}, clockOf("clock", 5*60), number("notice", "minutes", 10, 1, 60), choice("when", "always", "empty")},
		english: "The server restarts {when}. The game is saved first.", czech: "Server se restartuje {when}. Hra se předtím uloží."},
	{Key: "restart_memory", Group: "care", Quiet: true, Number: []int64{85, 50, 98}, Unit: "percent", english: "The server restarts when nobody plays and the game takes more than {n} of the memory.",
		czech: "Když nikdo nehraje a hra zabírá víc než {n} paměti, server se restartuje."},
	{Key: "save_often", Group: "care", Quiet: true, Number: []int64{15, 1, 1440}, Unit: "minutes", Options: []ruleOption{number("keep", "count", 10, 1, 200)},
		english: "While somebody plays, a save of its own is made every {n}.", czech: "Když někdo hraje, ukládá se navíc každých {n}."},

	{Key: "reserved", Group: "players", Number: []int64{1, 1, 20}, Unit: "count", Options: []ruleOption{number("hours", "hours", 10, 1, 1000)},
		english: "Places kept for regular players: {n}. Regular is who has played here for {hours}.", czech: "Míst vyhrazených pro stálé hráče: {n}. Stálý je ten, kdo tu odehrál {hours}."},
	{Key: "idle", Group: "players", Live: true, Number: []int64{60, 5, 1440}, Unit: "minutes", english: "Who does not move for {n} is disconnected when the server is full.",
		czech: "Kdo se {n} nepohne, toho server odpojí, když je plno."},
	{Key: teamNames, Group: "players", Live: true, Warns: true, Number: []int64{2, 0, 10}, Unit: "count", Words: true, Options: []ruleOption{pickOf("forget", never, forgetChoices)},
		english: "Do not pretend to be an administrator of the server. The server disconnects who comes again with such a name.", czech: "Nevydávej se za správce serveru. Kdo s takovým jménem přijde znovu, toho server odpojí."},
	{Key: "night", Group: "players", Options: []ruleOption{clockOf("from", 23*60), clockOf("to", 6*60)}, english: "The server is closed at night, {from}–{to}.", czech: "V noci je server zavřený, {from}–{to}."},

	{Key: "bad_words", Group: "chat", Live: true, Warns: true, Number: []int64{2, 0, 10}, Unit: "count", Words: true, Options: []ruleOption{pickOf("forget", 60, forgetChoices)}, english: "No rude words in the chat. The server disconnects who does not stop.",
		czech: "V chatu žádná sprostá slova. Kdo nepřestane, toho server odpojí."},
	{Key: "flood", Group: "chat", Live: true, Warns: true, Number: []int64{6, 3, 50}, Unit: "count", Options: []ruleOption{pickOf("forget", 60, forgetChoices)}, english: "Do not flood the chat. The server disconnects who does not stop.",
		czech: "Nezahlcuj chat. Kdo nepřestane, toho server odpojí."},
	{Key: banRule, Group: "chat", Bans: true, Number: []int64{3, 1, 20}, Unit: "count", Options: []ruleOption{pickOf("within", 30, withinChoices), pickOf("length", 30, lengthChoices)}, english: "Who gets disconnected for {for} {n}× within {within} is banned {length}.",
		czech: "Koho server odpojí za {for} {n}× za {within}, dostane ban {length}."},

	{Key: "vote_kick", Group: "votes", Live: true, Number: []int64{60, 51, 100}, Unit: "percent", Options: []ruleOption{number("voters", "count", 3, leastToKick, 50), number("stay", "minutes", 10, 0, 1440), number("time", "seconds", 60, 20, 300), number("away", "minutes", 15, 1, 1440), number("wait", "minutes", 15, 1, 1440), number("spare", "minutes", 60, 0, 1440)},
		english: "Players can vote somebody out: !votekick NAME, then !yes or !no. It takes {n} of the players and at least 3 voices.", czech: "Hráči můžou někoho vyhodit hlasováním: !votekick JMÉNO, pak !ano nebo !ne. Je potřeba {n} hráčů a nejméně 3 hlasy."},
	{Key: "vote_restart", Group: "votes", Live: true, Number: []int64{60, 50, 100}, Unit: "percent", Options: []ruleOption{number("voters", "count", 2, 1, 50), number("time", "seconds", 60, 20, 300), number("wait", "minutes", 60, 5, 1440)},
		english: "Players can vote for a restart of the server: !voterestart, then !yes or !no. It takes {n} of the players.", czech: "Hráči můžou hlasovat o restartu serveru: !voterestart, pak !ano nebo !ne. Je potřeba {n} hráčů."},
	{Key: "vote_save", Group: "votes", Live: true, english: "Anybody can save the game with !save, once in 5 minutes.", czech: "Kdokoli může hru uložit příkazem !save, jednou za 5 minut."},

	{Key: contestRule, Group: "events", Options: []ruleOption{choice("what", contestKinds...), choice("every", "week", "day", "month"), {Key: "day", Kind: "weekday", Limits: [3]int64{0, 0, 6}}, clockOf("clock", 20*60), number("goal", "count", 100000, 1, 1e15)},
		english: "Goal of the factory {every}: {goal} {what} more than at the start.", czech: "Cíl továrny {every}: o {goal} {what} víc než na začátku."},
	{Key: mapRule, Group: "events", Danger: true, Options: []ruleOption{number("days", "days", 0, 0, 3650), number("hours", "hours", 0, 0, 100000), number("tier", "count", 0, 0, 9), number("notice", "minutes", 30, 1, 1440)},
		english: "A new game starts {goal}. The current one is saved first.", czech: "Nová hra začne {goal}. Současná se předtím uloží."},
}

const commonRudeWords = "kurva, kurvo, kurvy, kurvu, zkurv*, vykurv*, pica, pico, pici, picus*, curak*, kokot*, zmrd*, mrdk*, mrdat, " +
	"debil*, idiot*, kreten*, hajzl*, buzerant*, buzna, buzny, kunda, kundo, kundy, jebat*, zjeb*, vyjeb*, srack*, chcipni*, negr, negri, cigos*, " +
	"fuck*, motherfuck*, fck, shit*, bullshit*, bitch*, cunt*, asshole*, bastard*, dickhead*, whore*, slut*, faggot*, nigger*, nigga*, retard, retards, retarded, wanker*, twat*, stfu, kys, " +
	"kurw*, chuj*, pierdol*, spierdal*, jebac*, arschloch*, hurensohn*, scheiss*, fotze*"

var withoutAccents = strings.NewReplacer("á", "a", "ä", "a", "č", "c", "ć", "c", "ď", "d", "é", "e", "ě", "e", "ę", "e", "ą", "a", "í", "i", "ĺ", "l", "ľ", "l", "ł", "l", "ň", "n", "ń", "n",
	"ó", "o", "ô", "o", "ö", "o", "ř", "r", "ŕ", "r", "š", "s", "ś", "s", "ß", "ss", "ť", "t", "ú", "u", "ů", "u", "ü", "u", "ý", "y", "ž", "z", "ź", "z", "ż", "z")

func (d *ruleDef) words() string {
	if d.Key == teamNames {
		return commonTeamWords
	}
	return commonRudeWords
}

func ruleDefOf(key string) *ruleDef {
	for i := range ruleDefs {
		if ruleDefs[i].Key == key {
			return &ruleDefs[i]
		}
	}
	return nil
}

type ruleState struct {
	On      bool             `json:"on"`
	Number  int64            `json:"number"`
	Words   string           `json:"words,omitempty"`
	Text    string           `json:"text,omitempty"` // instead of the standard sentence
	Options map[string]int64 `json:"options,omitempty"`
	Counts  []string         `json:"counts,omitempty"` // rules whose disconnections lead to a ban
	Save    string           `json:"save,omitempty"`   // for a new game: name of the last save
	From    string           `json:"from,omitempty"`   // the save it starts from, a new world when empty
	Game    *newGameInput    `json:"game,omitempty"`   // the new world
}

type ownRule struct {
	On   bool   `json:"on"`
	Text string `json:"text"`
}

type gameRules struct {
	Lang  string               `json:"lang"` // en, cs or both
	Rules map[string]ruleState `json:"rules"`
	Own   []ownRule            `json:"own"`
}

func parseRules(text string) (*gameRules, error) {
	g := &gameRules{Lang: "en"}
	if text != "" {
		if err := json.Unmarshal([]byte(text), g); err != nil {
			return nil, err
		}
	}
	all := map[string]ruleState{}
	for _, d := range ruleDefs {
		r, had := g.Rules[d.Key]
		if !had && d.Number != nil {
			r.Number = d.Number[0]
		}
		if d.Words && strings.Trim(r.Words, " ,*") == "" {
			r.Words = d.words()
		}
		o := map[string]int64{}
		for _, x := range d.Options {
			if v, there := r.Options[x.Key]; there && x.allows(v) {
				o[x.Key] = v
			} else {
				o[x.Key] = x.Limits[0]
			}
		}
		if r.Options = o; d.Key == mapRule && r.Game == nil {
			r.Game = &newGameInput{Session: "Factory {n}", Settings: map[string]string{}}
		}
		if d.Bans && r.Counts == nil {
			r.Counts = []string{"bad_words", "flood"}
		}
		all[d.Key] = r
	}
	g.Rules = all
	if g.Own == nil {
		g.Own = []ownRule{}
	}
	return g, nil
}

func (g *gameRules) on(key string) bool           { return g.Rules[key].On }
func (g *gameRules) num(key string) int64         { return g.Rules[key].Number }
func (g *gameRules) opt(key, option string) int64 { return g.Rules[key].Options[option] }

func (o *ruleOption) allows(v int64) bool {
	return v >= o.Limits[1] && v <= o.Limits[2] && (v != 0 || o.Kind != "pick" || slices.Contains(o.Picks, 0))
}

func checkRule(d *ruleDef, r *ruleState, meta map[string]settingMeta) error {
	if d.Number == nil {
		r.Number = 0
	} else if r.Number < d.Number[1] || r.Number > d.Number[2] {
		return codeError("msg_number")
	}
	for _, x := range d.Options {
		if v, there := r.Options[x.Key]; !there || !x.allows(v) {
			return codeError("msg_number")
		}
	}
	r.Text = cleanText(r.Text)
	if utf8.RuneCountInString(r.Text) > 300 || len(r.Words) > 3000 {
		return codeError("msg_long")
	}
	if !d.Bans {
		r.Counts = nil
	} else {
		counts := []string{}
		for _, o := range offences { // in this order
			if slices.Contains(r.Counts, o.key) {
				counts = append(counts, o.key)
			}
		}
		if r.Counts = counts; len(counts) == 0 {
			return codeError("rules_counts")
		}
	}
	if d.Key != mapRule {
		r.Save, r.From, r.Game = "", "", nil
		return nil
	}
	if r.Save != "" && !saveName.MatchString(r.Save) || r.From != "" && !saveName.MatchString(r.From) {
		return codeError("bad_name")
	}
	if r.Game == nil {
		return codeError("bad_value")
	}
	if n := strings.ReplaceAll(r.Game.Session, "{n}", "1"); !saveName.MatchString(n) || !slices.Contains(startPlaces, r.Game.Start) {
		return codeError("bad_name")
	}
	for k, v := range r.Game.Settings {
		if m, known := meta[k]; !known || m.Kind != "advanced" || !m.valid(v) {
			return codeError("bad_value")
		}
	}
	if r.On && r.Options["days"]+r.Options["hours"]+r.Options["tier"] == 0 {
		return codeError("rules_goal")
	}
	return nil
}

/* ---- sentences ---- */

func plural(n int64, one, few, many string) string {
	switch {
	case n == 1:
		return "1 " + one
	case n >= 2 && n <= 4:
		return fmt.Sprintf("%d %s", n, few)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func amount(n int64, unit, lang string) string {
	if lang == "cs" {
		switch unit {
		case "days":
			return plural(n, "den", "dny", "dní")
		case "hours":
			return plural(n, "hodinu", "hodiny", "hodin")
		case "minutes":
			return plural(n, "minutu", "minuty", "minut")
		case "seconds":
			return plural(n, "sekundu", "sekundy", "sekund")
		case "percent":
			return strconv.FormatInt(n, 10) + " %"
		}
		return strconv.FormatInt(n, 10)
	}
	switch unit {
	case "days", "hours", "minutes", "seconds":
		if n == 1 {
			unit = strings.TrimSuffix(unit, "s")
		}
		return fmt.Sprintf("%d %s", n, unit)
	case "percent":
		return strconv.FormatInt(n, 10) + "%"
	}
	return strconv.FormatInt(n, 10)
}

var weekdays = map[string][]string{"en": {"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}, "cs": {"neděli", "pondělí", "úterý", "středu", "čtvrtek", "pátek", "sobotu"}}

func clockText(n int64) string { return fmt.Sprintf("%02d:%02d", n/60, n%60) }

func (r ruleState) sentence(d *ruleDef, lang string) string {
	if r.Text != "" {
		return r.Text
	}
	s := d.english
	if lang == "cs" {
		s = d.czech
	}
	vars := map[string]string{"n": amount(r.Number, d.Unit, lang)}
	for _, o := range d.Options {
		v := r.Options[o.Key]
		switch o.Kind {
		case "clock":
			vars[o.Key] = clockText(v)
		default:
			vars[o.Key] = amount(v, o.Unit, lang)
		}
	}
	day := weekdays[lang][r.Options["day"]%7]
	cs := lang == "cs"
	pick := func(en, cz string) string {
		if cs {
			return cz
		}
		return en
	}
	switch d.Key {
	case restartRule:
		vars["when"] = pick("every day at ", "každý den v ") + clockText(r.Options["clock"])
		if r.Options["every"] == 1 {
			vars["when"] = pick("on "+day+" at ", "v "+day+" v ") + clockText(r.Options["clock"])
		}
	case "auto_ban":
		vars["length"], vars["within"], vars["for"] = banLength(r.Options["length"], lang), amount(r.Options["within"], "days", lang), offenceNames(r.Counts, lang)
	case contestRule:
		vars["every"] = [][2]string{{"this week", "na tento týden"}, {"today", "na dnešek"}, {"this month", "na tento měsíc"}}[r.Options["every"]][map[bool]int{false: 0, true: 1}[cs]]
		vars["what"] = [][2]string{{"points of the AWESOME Sink", "bodů AWESOME Sinku"}, {"coupons", "kuponů"}, {"buildings", "staveb"}, {"tiers", "tierů"}}[r.Options["what"]][map[bool]int{false: 0, true: 1}[cs]]
	case mapRule:
		list := []string{}
		if n := r.Options["days"]; n > 0 {
			list = append(list, pick("after "+amount(n, "days", lang), "po "+strconv.FormatInt(n, 10)+" dnech"))
		}
		if n := r.Options["hours"]; n > 0 {
			list = append(list, pick("after "+amount(n, "hours", lang)+" of playing", "po "+strconv.FormatInt(n, 10)+" hodinách hraní"))
		}
		if n := r.Options["tier"]; n > 0 {
			list = append(list, pick("with tier "+strconv.FormatInt(n, 10), "s tierem "+strconv.FormatInt(n, 10)))
		}
		vars["goal"] = strings.Join(list, pick(" or ", " nebo "))
	}
	return fill(s, vars)
}

// useful tells rules that only mean something together with another one.
func (g *gameRules) useful(key string) bool {
	switch key {
	case banRule:
		return len(g.counted()) > 0
	case mapRule:
		return g.opt(mapRule, "days")+g.opt(mapRule, "hours")+g.opt(mapRule, "tier") > 0
	}
	return true
}

// list numbers the rules: first how to behave, then the rules of the administrator, then what the server keeps.
func (g *gameRules) list(lang string) []string {
	out := []string{}
	add := func(s string) {
		if s != "" {
			out = append(out, fmt.Sprintf("%d. %s", len(out)+1, s))
		}
	}
	for _, words := range []bool{true, false} {
		for i := range ruleDefs {
			d := &ruleDefs[i]
			if r := g.Rules[d.Key]; r.On && !d.Quiet && (d.Group == "words") == words && g.useful(d.Key) {
				if d.Bans {
					r.Counts = g.counted()
				}
				add(r.sentence(d, lang))
			}
		}
		if words {
			for _, o := range g.Own {
				if o.On {
					add(o.Text)
				}
			}
		}
	}
	return out
}

// text is the value {rules}.
func (g *gameRules) text() string {
	if g.Lang != "both" {
		return strings.Join(g.list(g.Lang), "\n")
	}
	cs, en := g.list("cs"), g.list("en")
	if len(cs) == 0 {
		return ""
	}
	return strings.Join(cs, "\n") + "\n\n" + strings.Join(en, "\n")
}

/* ---- keeping them ---- */

type idle struct {
	x, y, z float64
	since   time.Time
}

type ballot struct {
	rule   string
	target Client
	ends   time.Time
	who    map[string]bool
	need   int
	voices map[string]bool
}

type contestState struct {
	Session string        `json:"session"`
	What    int64         `json:"what"`
	Goal    int64         `json:"goal"`
	Start   time.Time     `json:"start"`
	End     time.Time     `json:"end"`
	From    float64       `json:"from"`
	Now     float64       `json:"now"`
	Told    bool          `json:"told"` // the goal was reached and players know it
	Past    []contestPast `json:"past"`
}

type contestPast struct {
	What  int64     `json:"what"`
	Goal  int64     `json:"goal"`
	Made  float64   `json:"made"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type gameLife struct {
	Session string    `json:"session"`
	Since   time.Time `json:"since"`
}

type rules struct {
	srv *server

	mu      sync.Mutex
	now     *gameRules
	warned  map[string]*warnings
	turned  map[string]time.Time // players who are being disconnected
	spared  map[string]time.Time // players whom a vote has kept, and until when nobody can try again
	spoke   map[string][]time.Time
	strikes map[string][]time.Time
	still   map[uint32]*idle
	vote    *ballot
	voted   map[string]time.Time
	saved   time.Time
	restart time.Time // when a planned restart comes
	change  time.Time // when a new game comes
	contest contestState
}

const rulesName = "[rules]"

func (r *rules) load() error {
	text, err := r.srv.db.option("game_rules")
	if err != nil {
		return err
	}
	g, err := parseRules(text)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.now, r.voted, r.turned, r.spared = g, map[string]time.Time{}, map[string]time.Time{}, map[string]time.Time{}
	r.loadWarnings()
	r.mu.Unlock()
	r.srv.db.jsonOption("contest", &r.contest)
	return nil
}

func (r *rules) current() *gameRules { r.mu.Lock(); defer r.mu.Unlock(); return r.now }

func (r *rules) text() string {
	g := r.current()
	if g == nil {
		return ""
	}
	return g.text()
}

// say writes to players in the language of the rules.
func (r *rules) say(ctx context.Context, en, cs string) {
	text := en
	switch r.current().Lang {
	case "cs":
		text = cs
	case "both":
		text = en + "\n" + cs
	}
	for _, l := range chatParts(text) {
		if r.srv.game.say(ctx, "Server", l, colour{1, 0.82, 0.4}) != nil {
			return
		}
	}
	r.srv.history.told("answer", text)
}

func (r *rules) exempt(c Client) bool { return r.srv.roles.kind(r.srv.roleOf(c.Key)).Exempt }

// chat looks after the words of players. Joining and leaving do not matter here.
func (r *rules) chat(m ChatMessage) {
	if m.Kind != "chat" || m.client == 0 {
		return
	}
	var who Client
	for _, c := range r.srv.game.snapshot().Clients {
		if c.ID == m.client {
			who = c
		}
	}
	if who.ID == 0 || r.exempt(who) || r.isLeaving(who.Key) {
		return
	}
	g, now := r.current(), time.Now()
	ctx := context.Background()
	if g.on("bad_words") && hasWord(m.Text, g.Rules["bad_words"].Words) {
		go r.offence(ctx, who, "bad_words", 0, "Please no rude words.", "Prosím bez sprostých slov.")
		return
	}
	if g.on("flood") {
		r.mu.Lock()
		list := append(slices.DeleteFunc(r.spoke[who.Key], func(t time.Time) bool { return now.Sub(t) > 15*time.Second }), now)
		r.spoke[who.Key] = list
		over := int64(len(list)) > g.num("flood")
		if over {
			r.spoke[who.Key] = nil
		}
		r.mu.Unlock()
		if over {
			go r.offence(ctx, who, "flood", 0, "Please do not flood the chat.", "Prosím nezahlcuj chat.")
		}
	}
}

// playedHours is how long somebody has been here in all visits.
func (r *rules) playedHours(key string) float64 {
	var n float64
	r.srv.db.db.QueryRow(`SELECT IFNULL(SUM(TIMESTAMPDIFF(SECOND,started,IFNULL(ended,seen))),0)/3600 FROM visits WHERE pubkey=?`, key).Scan(&n)
	return n
}

func (r *rules) arrived(ctx context.Context, c Client) {
	g := r.current()
	if r.exempt(c) {
		return
	}
	if g.on("night") && inNight(time.Now(), g.opt("night", "from"), g.opt("night", "to")) {
		r.closeDoor(ctx, c, "night")
		return
	}
	go r.lookName(ctx, c)
	if !g.on("reserved") {
		return
	}
	s := r.srv.game.snapshot()
	if s.Game.Limit == 0 || int64(len(s.Clients)) <= int64(s.Game.Limit)-g.num("reserved") {
		return
	}
	if r.playedHours(c.Key) >= float64(g.opt("reserved", "hours")) {
		return
	}
	if !r.pause(ctx, 10) {
		return
	}
	r.say(ctx, c.Name+", the last places are kept for regular players. Try it later, please.", c.Name+", poslední místa jsou pro stálé hráče. Zkus to prosím později.")
	if !r.pause(ctx, 10) {
		return
	}
	r.closeDoor(ctx, c, "reserved")
}

func (r *rules) pause(ctx context.Context, seconds int) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(time.Duration(seconds) * time.Second):
		return true
	}
}

func (r *rules) closeDoor(ctx context.Context, c Client, rule string) {
	if r.leaving(c.Key, time.Now()) {
		return
	}
	if err := r.srv.keepOut(ctx, c, "rule_kick", rule, rule, kickLength); err != nil {
		r.stays(c.Key)
		logErr("rules", err)
		return
	}
	r.srv.db.addAudit(rulesName, "rule_kick", c.Name+": "+rule)
}

func inNight(t time.Time, from, to int64) bool {
	n := int64(t.Hour()*60 + t.Minute())
	if from <= to {
		return n >= from && n < to
	}
	return n >= from || n < to
}

// lastPlanned is the latest moment of a plan that is not after now.
func lastPlanned(now time.Time, every string, weekday, clock int64) time.Time {
	for back := 0; back < 40; back++ {
		t := time.Date(now.Year(), now.Month(), now.Day()-back, int(clock/60), int(clock%60), 0, 0, now.Location())
		if t.After(now) || every == "week" && int64(t.Weekday()) != weekday || every == "month" && t.Day() != 1 {
			continue
		}
		return t
	}
	return time.Time{}
}

func nextPlanned(now time.Time, every string, weekday, clock int64) time.Time {
	for on := 0; on < 40; on++ {
		t := time.Date(now.Year(), now.Month(), now.Day()+on, int(clock/60), int(clock%60), 0, 0, now.Location())
		if !t.After(now) || every == "week" && int64(t.Weekday()) != weekday || every == "month" && t.Day() != 1 {
			continue
		}
		return t
	}
	return time.Time{}
}

func (r *rules) watch(ctx context.Context) {
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			r.look(ctx, last, now)
			last = now
		}
	}
}

func (r *rules) look(ctx context.Context, last, now time.Time) {
	s, g := r.srv.game.snapshot(), r.current()
	r.endVote(ctx, now)
	if r.srv.gameUpdates.status("").running() {
		return
	}
	r.lookRestart(ctx, s, g, now)
	if !s.Game.Connected || !s.Game.Running {
		return
	}
	if g.on("night") && inNight(now, g.opt("night", "from"), g.opt("night", "to")) {
		for _, c := range s.Clients {
			if !r.exempt(c) {
				r.closeDoor(ctx, c, "night")
			}
		}
	}
	if g.on("idle") && s.Game.Script {
		r.lookIdle(ctx, s, g, now)
	}
	if g.on("save_often") && len(s.Clients) > 0 {
		r.mu.Lock()
		due := now.Sub(r.saved) >= time.Duration(g.num("save_often"))*time.Minute
		if due && r.saved.IsZero() {
			r.saved, due = now, false
		} else if due {
			r.saved = now
		}
		r.mu.Unlock()
		if due {
			go r.extraSave(ctx, g.opt("save_often", "keep"))
		}
	}
	r.lookContest(ctx, s, g, now)
	r.lookMap(ctx, s, g, now)
}

const extraName = "extra-"

func (r *rules) extraSave(ctx context.Context, keep int64) {
	if _, err := r.srv.saveAs(ctx, extraName+time.Now().Format("20060102-150405")); err != nil {
		logErr("extra save", err)
		return
	}
	list, _ := r.srv.saves()
	n := int64(0)
	for _, x := range list { // newest first
		if strings.HasPrefix(x.Name, extraName) {
			if n++; n > keep {
				os.Remove(filepath.Join(r.srv.cfg.saveDir(), x.Name))
			}
		}
	}
}

func (r *rules) lookIdle(ctx context.Context, s Snapshot, g *gameRules, now time.Time) {
	for _, c := range s.Clients {
		r.mu.Lock()
		o := r.still[c.ID]
		if o == nil || math.Hypot(c.X-o.x, c.Y-o.y) > 50 || math.Abs(c.Z-o.z) > 50 {
			o = &idle{c.X, c.Y, c.Z, now}
			r.still[c.ID] = o
		}
		since := o.since
		r.mu.Unlock()
		if c.Placed && !r.exempt(c) && s.Game.Limit > 0 && len(s.Clients) >= s.Game.Limit && now.Sub(since) >= time.Duration(g.num("idle"))*time.Minute {
			if !r.isLeaving(c.Key) {
				go r.punish(ctx, c, "idle", "You have not moved for a long time and the server is full.", "Dlouho se nehýbeš a server je plný.")
			}
			return
		}
	}
}

func (r *rules) lookRestart(ctx context.Context, s Snapshot, g *gameRules, now time.Time) {
	r.mu.Lock()
	at := r.restart
	r.mu.Unlock()
	if !g.on(restartRule) {
		at = time.Time{}
	} else if at.IsZero() {
		at = nextPlanned(now, []string{"day", "week"}[g.opt(restartRule, "every")], g.opt(restartRule, "day"), g.opt(restartRule, "clock"))
	}
	r.mu.Lock()
	r.restart = at
	r.mu.Unlock()
	if !at.IsZero() && s.Game.Reachable {
		left := at.Sub(now)
		people := len(s.Clients) > 0
		if people && g.opt(restartRule, "when") == 1 { // it waits until everybody has left
			if left <= 0 && now.Sub(at) > 12*time.Hour {
				r.setRestart(time.Time{})
			}
			return
		}
		notice := time.Duration(g.opt(restartRule, "notice")) * time.Minute
		for _, before := range []time.Duration{notice, 5 * time.Minute, time.Minute} {
			if people && before <= notice && left <= before && left > before-10*time.Second && left > 0 {
				r.srv.messages.fire(happened{event: "restart_soon", vars: map[string]string{"value": strconv.Itoa(int(math.Ceil(before.Minutes())))}})
			}
		}
		if left <= 0 {
			r.setRestart(time.Time{})
			if left < -10*time.Minute && !(g.opt(restartRule, "when") == 1) {
				return // the program was not running at that time
			}
			go func() {
				logErr("planned restart", r.srv.restartGame(context.WithoutCancel(ctx), "restart"))
				r.srv.db.addAudit(rulesName, "service", "restart")
			}()
			return
		}
	}
	if g.on("restart_memory") && len(s.Clients) == 0 && s.Game.Running {
		r.srv.status.mu.RLock()
		n := r.srv.status.now
		r.srv.status.mu.RUnlock()
		if n != nil && n.MemTotal > 0 && n.Values["game_mem"]/n.MemTotal*100 > float64(g.num("restart_memory")) && now.Unix()-n.GameSince > 3600 {
			go func() {
				logErr("restart for memory", r.srv.restartGame(context.WithoutCancel(ctx), "restart"))
				r.srv.db.addAudit(rulesName, "service", "restart, memory")
			}()
		}
	}
}

func (r *rules) setRestart(t time.Time) { r.mu.Lock(); r.restart = t; r.mu.Unlock() }

/* ---- goals ---- */

func (r *rules) measure(ctx context.Context, s Snapshot, what int64) (float64, bool) {
	if what == 3 {
		return float64(s.Game.Tier), true
	}
	f := r.srv.factory.figures(ctx)
	v := []*float64{f.Points, f.Coupons, f.Buildings}[what]
	if v == nil {
		return 0, false
	}
	return *v, true
}

func (r *rules) lookContest(ctx context.Context, s Snapshot, g *gameRules, now time.Time) {
	r.mu.Lock()
	c := r.contest
	r.mu.Unlock()
	if !g.on(contestRule) {
		if !c.End.IsZero() {
			c.End, c.Start = time.Time{}, time.Time{}
			r.keepContest(c)
		}
		return
	}
	what, goal := g.opt(contestRule, "what"), g.opt(contestRule, "goal")
	names := []string{"points", "coupons", "buildings", "tiers"}
	vars := func(v float64) map[string]string {
		return map[string]string{"contest": fmt.Sprintf("%d %s", c.Goal, names[c.What]), "value": strconv.FormatInt(int64(v), 10)}
	}
	if c.End.IsZero() || c.Session != s.Game.Session || c.What != what || c.Goal != goal {
		v, known := r.measure(ctx, s, what)
		if !known {
			return
		}
		every := []string{"week", "day", "month"}[g.opt(contestRule, "every")]
		c = contestState{Session: s.Game.Session, What: what, Goal: goal, Start: now, End: nextPlanned(now, every, g.opt(contestRule, "day"), g.opt(contestRule, "clock")), From: v, Now: v, Past: c.Past}
		r.keepContest(c)
		r.srv.messages.fire(happened{event: "contest_start", vars: vars(float64(goal))})
		return
	}
	if now.Second() >= 10 && now.Before(c.End) {
		return // once a minute is enough
	}
	v, known := r.measure(ctx, s, c.What)
	if known {
		c.Now = v
	}
	made := c.Now - c.From
	if made >= float64(c.Goal) && !c.Told {
		c.Told = true
		r.srv.messages.fire(happened{event: "contest_end", vars: vars(made)})
	}
	if !now.Before(c.End) {
		if !c.Told {
			r.srv.messages.fire(happened{event: "contest_end", vars: vars(made)})
		}
		c.Past = append([]contestPast{{c.What, c.Goal, made, c.Start, c.End}}, c.Past[:min(len(c.Past), 19)]...)
		c.End = time.Time{}
	}
	r.keepContest(c)
}

func (r *rules) keepContest(c contestState) {
	r.mu.Lock()
	r.contest = c
	r.mu.Unlock()
	logErr("contest", r.srv.db.setJSONOption("contest", c))
}

/* ---- a new game by itself ---- */

func (r *rules) life(s Snapshot) gameLife {
	var l gameLife
	r.srv.db.jsonOption("game_life", &l)
	if s.Game.Running && l.Session != s.Game.Session {
		l = gameLife{s.Game.Session, time.Now().UTC()}
		logErr("rules", r.srv.db.setJSONOption("game_life", l))
	}
	return l
}

func (r *rules) lookMap(ctx context.Context, s Snapshot, g *gameRules, now time.Time) {
	r.mu.Lock()
	at := r.change
	r.mu.Unlock()
	if !g.on(mapRule) {
		r.setChange(time.Time{})
		return
	}
	l := r.life(s)
	if at.IsZero() {
		days, hours, tier := g.opt(mapRule, "days"), g.opt(mapRule, "hours"), g.opt(mapRule, "tier")
		if !(days > 0 && now.Sub(l.Since) >= time.Duration(days)*24*time.Hour || hours > 0 && int64(s.Game.Duration) >= hours*3600 || tier > 0 && int64(s.Game.Tier) >= tier) {
			return
		}
		notice := g.opt(mapRule, "notice")
		if len(s.Clients) == 0 {
			notice = 1
		}
		r.setChange(now.Add(time.Duration(notice) * time.Minute))
		r.srv.messages.fire(happened{event: "map_change", vars: map[string]string{"value": strconv.FormatInt(notice, 10)}})
		return
	}
	if now.Before(at) {
		return
	}
	r.setChange(now.Add(15 * time.Minute)) // when it fails it is tried again later
	go func() {
		if err := r.changeMap(context.WithoutCancel(ctx), s, g.Rules[mapRule]); err != nil {
			logErr("new game", err)
			return
		}
		r.setChange(time.Time{})
	}()
}

func (r *rules) setChange(t time.Time) { r.mu.Lock(); r.change = t; r.mu.Unlock() }

func (r *rules) changeMap(ctx context.Context, s Snapshot, x ruleState) error {
	name := x.Save
	if name == "" {
		name = "before-new-game-" + time.Now().Format("20060102-1504")
	}
	if _, err := r.srv.saveAs(ctx, name); err != nil {
		return err
	}
	if x.From != "" {
		p, valid := r.srv.savePath(x.From)
		if !valid || !completeSave(p) {
			return fmt.Errorf("the save %s is missing", x.From)
		}
		r.srv.db.addAudit(rulesName, "load_game", x.From)
		return r.srv.loadSave(ctx, x.From, false)
	}
	var n int
	r.srv.db.jsonOption("game_number", &n)
	n++
	in := *x.Game
	in.Session = strings.ReplaceAll(in.Session, "{n}", strconv.Itoa(n))
	list, _ := r.srv.saves()
	for slices.ContainsFunc(list, func(y saveInfo) bool { return y.saveHead != nil && y.Session == in.Session }) {
		n++
		if !strings.Contains(x.Game.Session, "{n}") {
			in.Session = x.Game.Session + " " + strconv.Itoa(n)
		} else {
			in.Session = strings.ReplaceAll(x.Game.Session, "{n}", strconv.Itoa(n))
		}
	}
	if err := r.srv.createGame(ctx, in); err != nil {
		return err
	}
	r.srv.db.setJSONOption("game_number", n)
	r.srv.db.addAudit(rulesName, "new_game", in.Session)
	return nil
}

/* ---- commands and votes ---- */

// chatCommand carries out what begins with an exclamation mark. It tells whether it was a command.
func (s *server) chatCommand(m ChatMessage) bool {
	cmd, rest, _ := strings.Cut(strings.TrimSpace(m.Text), " ")
	cmd = strings.ToLower(cmd)
	if len(cmd) < 2 || cmd[0] != '!' {
		return false
	}
	var who Client
	for _, c := range s.game.snapshot().Clients {
		if c.ID == m.client {
			who = c
		}
	}
	if who.ID == 0 {
		return false
	}
	r, g := &s.rules, s.rules.current()
	ctx := context.Background()
	known := true
	run := func() {}
	answer := func(en, cs string) func() { return func() { r.say(ctx, en, cs) } }
	role := s.staffOf(who.Key)
	switch {
	case slices.Contains(staffCommands, cmd) && (role == roleAdmin || role == roleModerator):
		run = func() { t := strings.Join(s.runStaffCommand(ctx, who, cmd, rest), " "); r.say(ctx, t, t) }
	case cmd == "!help" || cmd == "!pomoc":
		list := []string{"!online", "!info", "!rules"}
		for _, x := range [][2]string{{"vote_kick", "!votekick NAME"}, {"vote_restart", "!voterestart"}, {"vote_save", "!save"}} {
			if g.on(x[0]) {
				list = append(list, x[1])
			}
		}
		t := strings.Join(list, ", ")
		if role == roleAdmin || role == roleModerator {
			t += "\n" + staffHelp[0]
		}
		run = answer("Commands: "+t, "Příkazy: "+t)
	case cmd == "!rules" || cmd == "!pravidla":
		run = func() {
			if t := r.text(); t != "" && !s.messages.wants("chat_word", cmd) {
				r.say(ctx, t, t)
			}
		}
		if s.messages.wants("chat_word", cmd) {
			return false // an automatic message answers
		}
	case cmd == "!online" || cmd == "!hraci":
		names := []string{}
		for _, c := range s.game.snapshot().Clients {
			names = append(names, s.named(c.Name, c.Key))
		}
		t := strings.Join(names, ", ")
		run = answer("Here now: "+t, "Teď tu jsou: "+t)
	case cmd == "!info":
		x := s.game.snapshot().Game
		run = answer(fmt.Sprintf("%s: tier %d, played %d h, speed %.0f of %.0f", x.Session, x.Tier, x.Duration/3600, x.Tick, s.fullSpeed()), fmt.Sprintf("%s: tier %d, odehráno %d h, rychlost %.0f z %.0f", x.Session, x.Tier, x.Duration/3600, x.Tick, s.fullSpeed()))
	case cmd == "!save" && g.on("vote_save"):
		run = func() {
			r.mu.Lock()
			wait := time.Since(r.saved) < 5*time.Minute
			if !wait {
				r.saved = time.Now()
			}
			r.mu.Unlock()
			if wait {
				r.say(ctx, "The game was saved a moment ago.", "Hra se uložila před chvílí.")
			} else if _, err := s.saveAs(ctx, "chat-"+time.Now().Format("0102-1504")); err != nil {
				r.say(ctx, "The game could not be saved.", "Hru se nepodařilo uložit.")
			} else {
				r.say(ctx, "The game is saved.", "Hra je uložená.")
			}
		}
	case cmd == "!votekick" && g.on("vote_kick"):
		run = func() { r.startVote(ctx, "vote_kick", who, rest) }
	case cmd == "!voterestart" && g.on("vote_restart"):
		run = func() { r.startVote(ctx, "vote_restart", who, "") }
	case slices.Contains([]string{"!yes", "!no", "!ano", "!ne"}, cmd):
		run = func() { r.voice(ctx, who, cmd == "!yes" || cmd == "!ano") }
	default:
		known = false
	}
	if !known {
		return false
	}
	c := m
	c.Kind = "command"
	s.history.line(&c)
	s.history.store(c)
	go run()
	return true
}

func (m *messages) wants(event, text string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return slices.ContainsFunc(m.rules, func(r *msgRule) bool {
		return r.Enabled && r.Event == event && hasWord(text, strings.ReplaceAll(r.Words, "!", ""))
	})
}

// voiceOf is the same for everybody at one address, so that nobody has two voices.
func voiceOf(c Client) string {
	ip, err := netip.ParseAddr(c.IP)
	if err != nil {
		return c.Key
	}
	if ip = ip.Unmap(); ip.Is6() {
		if p, err := ip.Prefix(64); err == nil {
			return p.String()
		}
	}
	return ip.String()
}

func needed(rule string, all int, percent int64) int {
	need := max(1, (all*int(percent)+99)/100)
	if rule == "vote_kick" {
		need = max(leastToKick, all/2+1, need)
	}
	return need
}

func (r *rules) startVote(ctx context.Context, rule string, who Client, name string) {
	g, s, now := r.current(), r.srv.game.snapshot(), time.Now()
	b := &ballot{rule: rule, ends: now.Add(time.Duration(g.opt(rule, "time")) * time.Second), who: map[string]bool{}, voices: map[string]bool{voiceOf(who): true}}
	if rule == "vote_kick" {
		c, _, found := findPlayer(name, s.Clients)
		if !found {
			r.say(ctx, "There is no such player. Write !votekick and the whole name.", "Takový hráč tu není. Napiš !votekick a celé jméno.")
			return
		}
		if c.ID == who.ID || r.exempt(c) || voiceOf(c) == voiceOf(who) {
			r.say(ctx, "You cannot vote about "+r.srv.named(c.Name, c.Key)+".", "O hráči "+r.srv.named(c.Name, c.Key)+" hlasovat nejde.")
			return
		}
		b.target = c
	}
	stay := time.Duration(g.opt(rule, "stay")) * time.Minute
	for _, c := range s.Clients {
		if (b.target.ID == 0 || voiceOf(c) != voiceOf(b.target)) && (stay == 0 || time.Since(c.Since) >= stay || r.stayed(c) >= stay) {
			b.who[voiceOf(c)] = true
		}
	}
	if !b.who[voiceOf(who)] {
		r.say(ctx, who.Name+", you have to be here for "+amount(g.opt(rule, "stay"), "minutes", "en")+" before you can vote.", who.Name+", hlasovat můžeš, až tu budeš "+amount(g.opt(rule, "stay"), "minutes", "cs")+".")
		return
	}
	if int64(len(b.who)) < g.opt(rule, "voters") {
		r.say(ctx, fmt.Sprintf("There are not enough players for a vote, it takes %d.", g.opt(rule, "voters")), fmt.Sprintf("Na hlasování je tu málo hráčů, je jich potřeba %d.", g.opt(rule, "voters")))
		return
	}
	b.need = needed(rule, len(b.who), g.num(rule))
	r.mu.Lock()
	busy := r.vote != nil
	soon := now.Sub(r.voted[voiceOf(who)]) < time.Duration(g.opt(rule, "wait"))*time.Minute
	spared := rule == "vote_kick" && now.Before(r.spared[b.target.Key])
	if !busy && !soon && !spared {
		r.vote = b
		r.voted[voiceOf(who)] = now
	}
	r.mu.Unlock()
	switch {
	case busy:
		r.say(ctx, "Another vote is running. Write !yes or !no.", "Už se hlasuje. Napiš !ano nebo !ne.")
	case spared:
		r.say(ctx, "There was a vote about "+b.target.Name+" a while ago. Try it later or tell an administrator.", "O hráči "+b.target.Name+" se nedávno hlasovalo. Zkus to později nebo to řekni správci.")
	case soon:
		r.say(ctx, "Wait a while before your next vote.", "Před dalším hlasováním chvíli počkej.")
	default:
		en, cs := "Restart the server?", "Restartovat server?"
		if rule == "vote_kick" {
			en, cs = "Disconnect "+b.target.Name+"?", "Odpojit hráče "+b.target.Name+"?"
		}
		r.srv.db.addAudit(rulesName, "rule_vote", who.Name+" → "+b.about())
		tail := fmt.Sprintf(" (%d/%d)", 1, b.need)
		r.say(ctx, en+" Write !yes or !no."+tail, cs+" Napiš !ano nebo !ne."+tail)
		r.endVote(ctx, now)
	}
}

// stayed says how long a player has been on the server, also before a restart of FactoryAdmin.
func (r *rules) stayed(c Client) time.Duration {
	var seconds int64
	if r.srv.db.db.QueryRow(`SELECT TIMESTAMPDIFF(SECOND,started,UTC_TIMESTAMP()) FROM visits WHERE id=?`, r.srv.history.visitOf(c)).Scan(&seconds) != nil {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

// about is the short form for the record, the same in every language.
func (b *ballot) about() string {
	if b.rule == "vote_kick" {
		return b.target.Name
	}
	return "restart"
}

// count says how many are for it and whether the vote is decided. Who has left has no voice any more.
func (b *ballot) count(here []Client) (yes int, passed, failed bool) {
	left := map[string]bool{}
	for _, c := range here {
		if v := voiceOf(c); b.who[v] {
			left[v] = true
		}
	}
	no := 0
	for v, said := range b.voices {
		if left[v] && said {
			yes++
		} else if left[v] {
			no++
		}
	}
	return yes, yes >= b.need, len(left)-no < b.need
}

func (r *rules) voice(ctx context.Context, who Client, yes bool) {
	r.mu.Lock()
	b := r.vote
	allowed := b != nil && b.who[voiceOf(who)]
	if allowed {
		b.voices[voiceOf(who)] = yes
	}
	r.mu.Unlock()
	if b == nil {
		r.say(ctx, "There is no vote now.", "Teď se o ničem nehlasuje.")
		return
	}
	if !allowed {
		r.say(ctx, who.Name+", you have no voice in this vote. Only players who were here before it have one.", who.Name+", v tomhle hlasování hlas nemáš. Mají ho jen hráči, kteří tu byli už dřív.")
		return
	}
	r.endVote(ctx, time.Now())
}

// endVote decides a vote when enough voices are in or the time is over.
func (r *rules) endVote(ctx context.Context, now time.Time) {
	g, here := r.current(), r.srv.game.snapshot().Clients
	r.mu.Lock()
	b := r.vote
	if b == nil {
		r.mu.Unlock()
		return
	}
	yes, passed, failed := b.count(here)
	failed = failed || now.After(b.ends)
	gone := b.rule == "vote_kick" && !slices.ContainsFunc(here, func(c Client) bool { return c.ID == b.target.ID })
	off := !g.on(b.rule)
	if passed || failed || gone || off {
		r.vote = nil
	}
	if b.rule == "vote_kick" && !gone && !off {
		if passed { // the same players cannot go on with the next one at once
			for v, said := range b.voices {
				if said {
					r.voted[v] = now
				}
			}
		} else if failed {
			r.spared[b.target.Key] = now.Add(time.Duration(g.opt(b.rule, "spare")) * time.Minute)
		}
	}
	r.mu.Unlock()
	if off {
		return
	}
	if gone {
		r.say(ctx, b.target.Name+" has left, the vote is over.", b.target.Name+" už tu není, hlasování končí.")
		return
	}
	if !passed && !failed {
		return
	}
	if !passed {
		r.say(ctx, fmt.Sprintf("The vote has failed (%d/%d).", yes, b.need), fmt.Sprintf("Hlasování neprošlo (%d/%d).", yes, b.need))
		r.srv.db.addAudit(rulesName, "rule_vote", fmt.Sprintf("%s ✗ %d/%d", b.about(), yes, b.need))
		return
	}
	r.say(ctx, fmt.Sprintf("The vote has passed (%d/%d).", yes, b.need), fmt.Sprintf("Hlasování prošlo (%d/%d).", yes, b.need))
	r.srv.db.addAudit(rulesName, "rule_vote", fmt.Sprintf("%s ✓ %d/%d", b.about(), yes, b.need))
	if b.rule == "vote_restart" {
		r.srv.db.addAudit(rulesName, "vote_restart", "")
		go func() { logErr("vote", r.srv.restartGame(context.WithoutCancel(ctx), "restart")) }()
		return
	}
	logErr("vote", r.srv.keepOut(ctx, b.target, "rule_kick", "vote_kick", "vote_kick", time.Duration(g.opt("vote_kick", "away"))*time.Minute))
	r.srv.db.addAudit(rulesName, "rule_kick", b.target.Name+": vote_kick")
}

/* ---- web interface ---- */

func (s *server) getRules(w http.ResponseWriter, _ *http.Request, _ *Admin) {
	r := &s.rules
	g := r.current()
	type shown struct {
		*ruleDef
		ruleState
		Useful   bool              `json:"useful"`
		Sentence map[string]string `json:"sentence"`
		Standard map[string]string `json:"standard"`
	}
	list := []shown{}
	for i := range ruleDefs {
		d, x := &ruleDefs[i], g.Rules[ruleDefs[i].Key]
		plain := x
		plain.Text = ""
		list = append(list, shown{d, x, g.useful(d.Key), map[string]string{"en": x.sentence(d, "en"), "cs": x.sentence(d, "cs")}, map[string]string{"en": plain.sentence(d, "en"), "cs": plain.sentence(d, "cs")}})
	}
	l, err := s.db.auditOf(rulesName, 50)
	if err != nil {
		oops(w, err)
		return
	}
	snap := s.game.snapshot()
	r.mu.Lock()
	contest, restart, change := r.contest, r.restart, r.change
	r.mu.Unlock()
	opt := func(t time.Time) *time.Time {
		if t.IsZero() {
			return nil
		}
		return &t
	}
	reply(w, map[string]any{"rules": list, "own": g.Own, "lang": g.Lang, "text": r.text(), "log": l, "uses": r.uses(), "contest": contest, "contestKinds": contestKinds, "restart": opt(restart), "change": opt(change), "life": r.life(snap), "starts": startPlaces})
}

func (s *server) postRules(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		Action, Key, Lang, Event string
		Rule                     ruleState
		Own                      []ownRule
		On                       bool
	}
	if !readJSON(w, r, &in) {
		return
	}
	old := s.rules.current()
	g := &gameRules{Lang: old.Lang, Own: old.Own, Rules: map[string]ruleState{}}
	for k, v := range old.Rules {
		g.Rules[k] = v
	}
	var err error
	switch in.Action {
	case "rule":
		d := ruleDefOf(in.Key)
		if d == nil {
			fail(w, http.StatusBadRequest, "bad_request")
			return
		}
		if err = checkRule(d, &in.Rule, s.meta); err == nil {
			g.Rules[in.Key] = in.Rule
			s.rules.setRestart(time.Time{})
			s.rules.setChange(time.Time{})
		}
	case "use":
		if !slices.Contains(ruleMessages, in.Event) {
			fail(w, http.StatusBadRequest, "bad_request")
			return
		}
		if err := s.rules.use(in.Event, in.On); err != nil {
			oops(w, err)
			return
		}
		s.log(a, "message_rule", "%s: {rules} %v", in.Event, in.On)
		reply(w, ok)
		return
	case "own":
		if len(in.Own) > 30 {
			fail(w, http.StatusBadRequest, "bad_value")
			return
		}
		for i := range in.Own {
			if in.Own[i].Text = cleanText(in.Own[i].Text); in.Own[i].Text == "" || utf8.RuneCountInString(in.Own[i].Text) > 300 {
				fail(w, http.StatusBadRequest, "bad_text")
				return
			}
		}
		g.Own = append([]ownRule{}, in.Own...)
	case "lang":
		if !slices.Contains([]string{"en", "cs", "both"}, in.Lang) {
			fail(w, http.StatusBadRequest, "bad_value")
			return
		}
		g.Lang = in.Lang
	default:
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if err == nil {
		err = s.db.setJSONOption("game_rules", g)
	}
	if err != nil {
		oops(w, err)
		return
	}
	s.rules.mu.Lock()
	s.rules.now = g
	s.rules.mu.Unlock()
	what := in.Action
	if in.Action == "rule" {
		what = in.Key + map[bool]string{true: ": on", false: ": off"}[in.Rule.On]
	}
	s.log(a, "rules", "%s", what)
	s.hub.broadcast("rules", nil)
	reply(w, ok)
}
