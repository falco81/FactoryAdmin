package main

import (
	"strings"
	"testing"
)

func TestLogFilter(t *testing.T) {
	get := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	where, args, err := logFilter(get(map[string]string{"q": "50%", "from": "2026-01-02T03:04:05Z", "who": strings.Repeat("A", 64), "groups": "commands,trouble", "before": "7"}))
	if err != nil || strings.Count(where, "?") != len(args) || args[0] != `%50\%%` || !strings.Contains(where, "c.kind IN (?,?,?,?,?,?)") {
		t.Error(where, args, err)
	}
	for _, bad := range []map[string]string{{"from": "yesterday"}, {"who": "x' OR 1"}, {"groups": "nonsense"}, {"before": "x"}} {
		if _, _, err := logFilter(get(bad)); err == nil {
			t.Error(bad)
		}
	}
}

func TestPlainLine(t *testing.T) {
	for want, m := range map[string]ChatMessage{
		"Bob > !vote":           {Kind: "command", Author: "Bob", Text: "!vote"},
		"Server -> Bob: a / b":  {Kind: "answer", Author: "Bob", Text: "a\nb"},
		"Server -> everyone: x": {Kind: "notice", Text: "x"},
		"* Bob leave timeout":   {Kind: "leave", Author: "Bob", Text: "timeout"},
		"* paused":              {Kind: "paused"},
	} {
		if got := plainLine(m); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
