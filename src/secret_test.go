package main

import (
	"encoding/base64"
	"testing"
)

func TestTokenLevel(t *testing.T) {
	for in, want := range map[string]string{
		base64.StdEncoding.EncodeToString([]byte(`{"pl":"Client"}`)) + ".AB":           "Client",
		base64.RawURLEncoding.EncodeToString([]byte(`{"pl":"Administrator"}`)) + ".AB": "Administrator",
		"nonsense": "", "": "",
	} {
		if got := tokenLevel(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
