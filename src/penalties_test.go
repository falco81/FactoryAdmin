package main

import (
	"strings"
	"testing"
	"time"
)

func TestRuleText(t *testing.T) {
	g, err := parseRules(`{"lang":"both","rules":{"flood":{"on":true,"number":6},"fair":{"on":true},"save_often":{"on":true,"number":15},"auto_ban":{"on":true,"number":3,"options":{"within":1,"length":0}}},"own":[{"on":true,"text":"Own one."},{"on":false,"text":"Off."}]}`)
	if err != nil {
		t.Fatal(err)
	}
	cs, en, _ := strings.Cut(g.text(), "\n\n")
	if !strings.HasPrefix(cs, "1. Chovej") || !strings.Contains(cs, "\n2. Own one.\n3. Nezahlcuj") || !strings.HasSuffix(cs, "4. Koho server odpojí za zahlcování chatu 3× za 1 den, dostane ban navždy.") {
		t.Error(cs)
	}
	if !strings.HasSuffix(en, "4. Who gets disconnected for flooding the chat 3× within 1 day is banned for good.") {
		t.Error(en)
	}
	x := g.Rules["flood"]
	x.On = false
	g.Rules["flood"] = x
	if g.useful(banRule) || len(g.list("en")) != 2 { // without an offence the ban means nothing
		t.Error(g.list("en"))
	}
	d, ban := ruleDefOf(banRule), g.Rules[banRule]
	if ban.Counts = []string{"idle", "nonsense", "bad_words"}; checkRule(d, &ban, nil) != nil || strings.Join(ban.Counts, " ") != "bad_words idle" {
		t.Error(ban.Counts)
	}
	if ban.Counts = []string{}; checkRule(d, &ban, nil) == nil {
		t.Error("nothing leads to the ban")
	}
	w := g.Rules["bad_words"]
	if w.Options["forget"] = never; checkRule(ruleDefOf("bad_words"), &w, nil) != nil {
		t.Error("never forgotten")
	}
	if w.Options["forget"] = 0; checkRule(ruleDefOf("bad_words"), &w, nil) == nil {
		t.Error("forgotten at once")
	}
}

func TestWarnings(t *testing.T) {
	w, now := &warnings{}, time.Now()
	if w.add(now, 2, 60) || w.add(now, 2, 60) || !w.add(now, 2, 60) {
		t.Error("the third one is too many")
	}
	if w.add(now.Add(2*time.Hour), 2, 60) || w.Count != 1 || w.over(now.Add(1e6*time.Hour), never) {
		t.Error("forgetting", w.Count)
	}
	if l := recentStrikes([]time.Time{now.AddDate(0, 0, -8), now}, 7, now); len(l) != 1 {
		t.Error(l)
	}
}

func TestTeamNames(t *testing.T) {
	for name, want := range map[string]bool{"Admin": true, "(M0derator) Bob": true, "A.d.m.i.n": true, "[Boss] Eva": true, "Šéf": true, "Radmila": false, "Modrák": false, "Bob": false} {
		if _, bad := decentName(name, commonTeamWords, []string{"[Boss]"}); bad != want {
			t.Error(name, bad)
		}
	}
}

func TestPutRules(t *testing.T) {
	m := &msgRule{Event: "player_joined", Texts: []string{"Hi {player}!"}}
	putRules(m, true, "en")
	if !m.Enabled || m.Texts[0] != "Hi {player}!\n{rules}" {
		t.Error(m)
	}
	putRules(m, false, "en")
	if !m.Enabled || m.Texts[0] != "Hi {player}!" {
		t.Error(m)
	}
	m = &msgRule{Event: "player_first", Texts: []string{"Welcome! {rules}"}}
	if putRules(m, true, "en"); m.Texts[0] != "Welcome!\n{rules}" {
		t.Error(m)
	}
	m = &msgRule{Event: "chat_word", Enabled: true, Texts: []string{"{rules}"}}
	if putRules(m, false, "en"); m.Enabled || len(m.Texts) != 0 {
		t.Error(m)
	}
}
