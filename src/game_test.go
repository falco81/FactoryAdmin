package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIni(t *testing.T) {
	const s = "/Script/Engine.Player"
	text := setIni("[Core]\nA=1\n\n["+s+"]\nx=1\nx=2\n\n[Last]\ny=1\n", s, "x", "5")
	if text != "[Core]\nA=1\n\n["+s+"]\nx=5\n\n[Last]\ny=1\n" {
		t.Errorf("%q", text)
	}
	text = setIni(text, s, "new", "7")
	if v, ok := iniValue(text, s, "NEW"); !ok || v != "7" || !strings.Contains(text, "x=5\nnew=7\n\n[Last]") {
		t.Errorf("%q", text)
	}
	if text = setIni(text, s, "x", ""); strings.Contains(text, "x=5") {
		t.Errorf("%q", text)
	}
	if v, ok := iniValue(setIni("", s, "a", "b"), s, "a"); !ok || v != "b" {
		t.Error("empty file")
	}
}

func TestVDF(t *testing.T) {
	v := parseVDF("\"1690800\"\n{\n\t\"depots\"\n\t{\n\t\t\"branches\"\n\t\t{\n\t\t\t\"public\"\n\t\t\t{\n\t\t\t\t\"buildid\"\t\t\"123\"\n\t\t\t\t\"description\"\t\t\"\"\n\t\t\t}\n\t\t}\n\t}\n}\n")
	if v["1690800/depots/branches/public/buildid"] != "123" {
		t.Error(v)
	}
}

func TestFits(t *testing.T) {
	for _, x := range []struct {
		version, condition string
		want               bool
	}{{"3.12.1", "^3.12.1", true}, {"3.13.0", "^3.12.1", true}, {"4.0.0", "^3.12.1", false}, {"1.5.6", ">=1.5.0", true}, {"1.4.9", ">=1.5.0", false}, {"1.2.9", "~1.2.3", true}, {"1.3.0", "~1.2.3", false}, {"0.2.5", "^0.2.1", true}, {"0.3.0", "^0.2.1", false}, {"588266", ">=491125", true}} {
		if fits(x.version, x.condition) != x.want {
			t.Errorf("%s %s", x.version, x.condition)
		}
	}
}

func TestFirewallScript(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	f := firewallFile{Ports: []int{7777, 8888}}
	add := func(ip string, until time.Time) {
		f.Blocked = append(f.Blocked, struct {
			IP    string    `json:"ip"`
			Until time.Time `json:"until"`
		}{ip, until})
	}
	add("192.0.2.1", time.Time{})
	add("192.0.2.2", now.Add(time.Minute))
	add("192.0.2.3", now.Add(-time.Minute))
	add("2001:db8::1", time.Time{})
	s, err := firewallScript(f, now)
	if err != nil || !strings.Contains(s, "elements = { 192.0.2.1, 192.0.2.2 timeout 60s }") || strings.Contains(s, "192.0.2.3") || !strings.Contains(s, "2001:db8::1") || !strings.Contains(s, "{ 7777, 8888 }") {
		t.Errorf("%v\n%s", err, s)
	}
	for _, bad := range []string{"1.2.3.4 } ; flush ruleset", "127.0.0.1", ""} {
		add(bad, time.Time{})
		if _, err := firewallScript(f, now); err == nil {
			t.Errorf("%q was accepted", bad)
		}
		f.Blocked = f.Blocked[:len(f.Blocked)-1]
	}
}

func TestLogReader(t *testing.T) {
	g := newGame(&Config{}, newHub())
	l := &logReader{g: g}
	kinds := ""
	g.onChat = func(m ChatMessage) { kinds += m.Kind + " " + m.Author + " " + m.Text + ";" }
	for _, s := range []string{
		"[1]LogInit: Build: ++FactoryGame+rel-main-1.2.6-CL-588266",
		"[1]LogNet: NotifyAcceptedConnection: Name: Persistent_Level, TimeStamp: x, [UNetConnection] RemoteAddr: 203.0.113.7:51000, Name: IpConnection_1, Driver: GameNetDriver",
		"[1]LogNet: Login request: ?Name=Falco%20One?EncryptionToken=abc userId: Steam:2 (ForeignId=[Type=6 Handle=1 RepData=[961C6E0601001001]) platform: Steam",
		"[1]LogNet: Join succeeded: Falco One",
	} {
		l.line(s)
	}
	s := g.snapshot()
	if len(s.Clients) != 1 || s.Clients[0].Name != "Falco One" || s.Clients[0].IP != "203.0.113.7" || s.Clients[0].Account != "Steam:76561198068145302" || s.Game.Version != "1.2.6 (588266)" {
		t.Errorf("%+v", s)
	}
	l.line("[1]LogNet: UNetConnection::Close: [UNetConnection] RemoteAddr: 203.0.113.7:51000, Name: IpConnection_1, Driver: GameNetDriver")
	if len(g.snapshot().Clients) != 0 || kinds != "join Falco One ;leave Falco One leaving;" {
		t.Error(kinds)
	}
}

func TestWords(t *testing.T) {
	for text, want := range map[string]bool{"Ty IDIOTE!": true, "idiotský": true, "patriot": false, "pičo": true, "picnic": false, "": false} {
		if hasWord(text, "idiot*, pico") != want {
			t.Error(text)
		}
	}
	if !hasWord("!rules", "!rules, !pravidla") || hasWord("rulesx", "rules") {
		t.Error("commands")
	}
}

func TestMessages(t *testing.T) {
	if fill("{player} {server} {x}", map[string]string{"player": "{server}", "server": "S"}) != "{server} S {x}" {
		t.Error("a name must stay a name")
	}
	for _, p := range chatParts(strings.Repeat("slovo ", 200)) {
		if len([]rune(p)) > 200 || strings.HasPrefix(p, " ") {
			t.Errorf("%q", p)
		}
	}
	if c := parseColour("#ff8000"); c.R != 1 || c.B != 0 {
		t.Error(c)
	}
	r := msgRule{Event: "calendar", Texts: []string{"x"}, Enabled: true, Time: "20:00", Date: "02-30"}
	if r.check() == nil {
		t.Error("30 February")
	}
	for _, x := range builtinTemplates() {
		if err := x.check(); err != nil {
			t.Error(x.Builtin, err)
		}
	}
}

func TestRules(t *testing.T) {
	g, err := parseRules(`{"lang":"cs","rules":{"night":{"on":true,"options":{"from":1380,"to":99999}}}}`)
	if err != nil || g.opt("night", "to") != 360 || g.num("flood") != 6 || g.Rules["bad_words"].Words == "" {
		t.Error(err, g)
	}
	if l := g.list("cs"); len(l) != 1 || l[0] != "1. V noci je server zavřený, 23:00–06:00." {
		t.Error(l)
	}
	for i := range ruleDefs { // no placeholder may stay in a sentence
		d := &ruleDefs[i]
		x := g.Rules[d.Key]
		if d.Key == mapRule {
			x.Options["days"] = 3
		}
		for _, lang := range []string{"en", "cs"} {
			if s := x.sentence(d, lang); s == "" || strings.ContainsAny(s, "{}") {
				t.Errorf("%s: %s", d.Key, s)
			}
		}
	}
	at := func(h int) time.Time { return time.Date(2026, 12, 28, h, 30, 0, 0, time.Local) }
	if !inNight(at(23), 1380, 360) || !inNight(at(3), 1380, 360) || inNight(at(12), 1380, 360) {
		t.Error("night")
	}
	if n := nextPlanned(at(12), "week", 1, 5*60); n.Weekday() != time.Monday || n.Day() != 4 { // the 28th is a Monday
		t.Error(n)
	}
	if needed("vote_kick", 4, 51) != 3 || needed("vote_restart", 5, 60) != 3 {
		t.Error("votes")
	}
}

func TestSecrets(t *testing.T) {
	s := hideSecrets(`?EncryptionToken=abc123?EntryTicket=xyz "Authentication_Token": "topsecret" password=heslo`)
	for _, x := range []string{"abc123", "xyz", "topsecret", "heslo"} {
		if strings.Contains(s, x) {
			t.Errorf("%s in %s", x, s)
		}
	}
}

func TestNames(t *testing.T) {
	if shortName("/Script/FactoryGame.FGGamePhase'/Game/X/GP_Project_Assembly_Phase_2.GP_Project_Assembly_Phase_2'") != "GP_Project_Assembly_Phase_2" {
		t.Error("phase")
	}
	for name, want := range map[string]bool{"Moje továrna 1": true, "Frodo's": true, "../x": false, "a/b": false, "": false, "-x": false} {
		if saveName.MatchString(name) != want {
			t.Error(name)
		}
	}
}

// Real saves are not part of the repository. Point FACTORYADMIN_TEST_SAVES at a directory with some.
func TestSaves(t *testing.T) {
	list, _ := filepath.Glob(filepath.Join(os.Getenv("FACTORYADMIN_TEST_SAVES"), "*.sav"))
	if os.Getenv("FACTORYADMIN_TEST_SAVES") == "" || len(list) == 0 {
		t.Skip("no saves")
	}
	for _, p := range list {
		if _, err := checkSave(p); err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		if w, err := readWorld(p); err != nil && err != errOldSave || err == nil && len(w.Things) == 0 {
			t.Errorf("%s: %v", p, err)
		}
	}
}

func TestLoading(t *testing.T) {
	t0 := time.Now()
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }
	step := func(g *Game, n GameInfo, started, now int) string {
		g.loaded(&n, at(started), at(now))
		g.info = n
		return n.Loading
	}
	up, down := GameInfo{Connected: true, Reachable: true, Running: true}, GameInfo{}
	begin := func() *Game {
		return &Game{info: GameInfo{Loading: "x"}, loading: loading{began: at(0), asked: at(1)}}
	}
	g := begin()
	if step(g, up, 0, 1) != "x" || step(g, up, 2, 2) != "x" || step(g, down, 6, 16) != "x" || step(g, up, 20, 20) != "" {
		t.Error("the state must stay until the game answers after its silence")
	}
	if g = begin(); step(g, up, 2, 9) != "" {
		t.Error("a slow answer is the end of a short silence")
	}
	if g = begin(); step(g, up, 5, 5) != "x" || step(g, up, 17, 17) != "" {
		t.Error("a game that never went silent has finished")
	}
	if g = begin(); step(g, down, 290, 299) != "x" || step(g, down, 300, 310) != "" {
		t.Error("a long silence is an error")
	}
	g = &Game{hub: newHub()}
	if err := g.load("x", func() error { return &apiError{"no", ""} }); err == nil || g.info.Loading != "" {
		t.Error("a refused load is not loading")
	}
}
