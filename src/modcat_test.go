package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"testing"
)

func TestKindOfMod(t *testing.T) {
	for _, c := range []struct {
		tags       []string
		name, want string
	}{
		{[]string{"vanilla-friendly", "multiplayer", "library"}, "Satisfactory Mod Loader", "library"},
		{[]string{"vehicles", "vanilla-friendly"}, "Auto Trains", "trains"},
		{[]string{"vehicles"}, "SpaceShip", "vehicles"}, {[]string{"logistics"}, "Smart Trains", "trains"},
		{[]string{"vanilla-friendly", "qol", "multiplayer", "server", "developer-utility", "api"}, "FicsIt Remote Monitoring", "server"},
		{[]string{"multiplayer", "power", "machines", "fluids", "mam", "expansion"}, "Refined Power", "content"},
		{[]string{"qol"}, "MiniMap", "interface"}, {[]string{"qol"}, "Settings Copier", "comfort"},
		{nil, "Magic Splitter", "logistics"}, {nil, "Linear Motion", "other"},
	} {
		if got := kindOfMod(c.tags, c.name, ""); got != c.want {
			t.Errorf("%s: %s, not %s", c.name, got, c.want)
		}
	}
}

func TestCatalogueSearch(t *testing.T) {
	c := &modCopy{Mods: []*catalogueMod{
		{ID: "A", Name: "Conveyor", Tags: []string{"logistics"}, Server: true, Popularity: 5},
		{ID: "B", Name: "Pipes", Text: "conveyor too", Tags: []string{"logistics"}, Server: true, Popularity: 50},
		{ID: "C", Name: "Lamp", Tags: []string{"decoration"}, Server: true, State: "Broken", Popularity: 90},
		{ID: "D", Name: "Client conveyor", Popularity: 70},
	}}
	c.sortOut()
	names := func(q catalogueQuery) (out string) {
		l, _, _ := q.pick(c.Mods)
		for _, m := range l {
			out += m.ID
		}
		return
	}
	if x := names(catalogueQuery{}); x != "BA" {
		t.Error(x)
	}
	if x := names(catalogueQuery{Words: []string{"conveyor"}}); x != "AB" { // a name goes before a description
		t.Error(x)
	}
	if x := names(catalogueQuery{All: true}); x != "CDBA" {
		t.Error(x)
	}
	if x := names(catalogueQuery{Kind: "known", By: "name"}); x != "AB" {
		t.Error(x)
	}
	if _, kinds, tags := (&catalogueQuery{}).pick(c.Mods); kinds["all"] != 2 || kinds["logistics"] != 2 || tags["logistics"] != 2 {
		t.Error(kinds, tags)
	}
}

func TestCatalogueRefresh(t *testing.T) {
	mark, gets, mods := "1", 0, 130
	var site *httptest.Server
	site = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/query" {
			if r.URL.Path == "/none" {
				w.WriteHeader(404)
				return
			}
			w.Header().Set("X-Bz-File-Id", mark)
			if r.Method == http.MethodGet {
				gets++
				io.WriteString(w, "GIF89a"+mark)
			}
			return
		}
		var in struct {
			Variables struct{ F struct{ Offset, Limit int } }
		}
		json.NewDecoder(r.Body).Decode(&in)
		list := []map[string]any{}
		for i := in.Variables.F.Offset; i < min(mods, in.Variables.F.Offset+in.Variables.F.Limit); i++ {
			m := map[string]any{"name": fmt.Sprint("Mod ", i), "mod_reference": fmt.Sprint("Mod", i), "logo": nil, "created_at": "2026-01-02T03:04:05Z"}
			if i == 0 {
				m["logo"] = site.URL + "/a.webp"
			}
			if i == 1 {
				m["logo"] = site.URL + "/none"
			}
			list = append(list, m)
		}
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"getMods": map[string]any{"count": mods, "mods": list}}})
	}))
	defer site.Close()
	defer func(a, d string, h *regexp.Regexp) { catalogueAPI, modStore, pictureHost = a, d, h }(catalogueAPI, modStore, pictureHost)
	catalogueAPI, modStore, pictureHost = site.URL, t.TempDir(), regexp.MustCompile(`^http://127`)
	s := &server{cfg: &Config{}, hub: newHub()}
	s.mods.srv, s.catalogue.srv = s, s
	c := &s.catalogue
	run := func() *catalogueRun {
		c.run = &catalogueRun{State: "list"}
		if err := c.work(context.Background(), catalogueOptions{true, true}); err != nil {
			t.Fatal(err)
		}
		return c.run
	}
	if r := run(); r.Mods != 130 || r.Made != 1 || r.None != 1 || r.Failed != 0 || r.Done != r.Whole {
		t.Errorf("%+v", r)
	}
	if r := run(); r.Same != 1 || gets != 1 || r.New != 0 {
		t.Errorf("an unchanged picture was downloaded again: %d %+v", gets, r)
	}
	mark, mods = "2", 131
	if r := run(); r.Made != 1 || gets != 2 || r.New != 1 {
		t.Errorf("%d %+v", gets, r)
	}
	if b, _ := os.ReadFile(c.picture(site.URL + "/a.webp")); string(b) != "GIF89a2" {
		t.Error(string(b))
	}
}

func TestTags(t *testing.T) {
	for tag, want := range map[string]bool{"[Admin]": true, "★": true, "«A»": true, "Admin": false, "[a b]": false, "[aaaaaaaaaaaa]": false} {
		if validTag.MatchString(tag) != want {
			t.Error(tag)
		}
	}
	s := &server{}
	s.badges.tags = standardBadges()
	s.roles.keys = map[string]string{"K": roleAdmin}
	if x := s.named("[admin] [VIP] Bob", "K"); x != "[Admin] Bob" {
		t.Error(x)
	}
	if x := s.named("[Admin] Eve", "other"); x != "Eve" { // nobody borrows a role
		t.Error(x)
	}
}
