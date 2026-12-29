package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func modPackage(t *testing.T, ref, plugin string) string {
	p := filepath.Join(t.TempDir(), "x.zip")
	f, _ := os.Create(p)
	z := zip.NewWriter(f)
	for name, text := range map[string]string{ref + ".uplugin": plugin, "Content/a.pak": "x"} {
		w, _ := z.Create(name)
		io.WriteString(w, text)
	}
	if z.Close() != nil || f.Close() != nil {
		t.Fatal("zip")
	}
	return p
}

func TestModPlaces(t *testing.T) {
	const feature, plain = `{"SemVersion":"1.5.6","GameFeature":true}`, `{"SemVersion":"3.12.1"}`
	dir := t.TempDir()
	for ref, text := range map[string]string{liveMod: feature, "SML": plain} {
		if err := unpackMod(modPackage(t, ref, text), ref, dir); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"GameFeatures/" + liveMod + "/Content/a.pak", "SML/Content/a.pak"} {
		if !isFile(filepath.Join(dir, p)) {
			t.Error(p)
		}
	}
	if l := installedIn(dir); len(l) != 2 || len(misplaced(l)) != 0 {
		t.Errorf("%+v", l)
	}
	if unpackMod(modPackage(t, "Other", plain), "SML", t.TempDir()) == nil {
		t.Error("a package without its plugin file")
	}
	// as 1.0.2 left it
	os.Rename(filepath.Join(dir, featureMods, liveMod), filepath.Join(dir, liveMod))
	if l := misplaced(installedIn(dir)); len(l) != 1 || l[0].Reference != liveMod {
		t.Fatalf("%+v", l)
	}
	if err := putRight(dir); err != nil || !isFile(filepath.Join(dir, featureMods, liveMod, "Content/a.pak")) || len(misplaced(installedIn(dir))) != 0 || len(installedIn(dir)) != 2 {
		t.Error("not repaired", err)
	}
}

// TestLiveCommands plays both sides of version 1.5.6 of the mod.
func TestLiveCommands(t *testing.T) {
	expected, web, players := "", true, `[]`
	answer := func(w http.ResponseWriter, r *http.Request, key string) {
		h, there := r.Header[http.CanonicalHeaderKey(frmHeader)]
		if !there || h[0] != key {
			w.WriteHeader(http.StatusUnauthorized)
			io.WriteString(w, `{"errorCode":"unauthorized"}`)
			return
		}
		io.WriteString(w, `[{"IsSent":true}]`)
	}
	game := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Data json.RawMessage }
		json.NewDecoder(r.Body).Decode(&in)
		if in.Data == nil {
			if _, there := r.Header[http.CanonicalHeaderKey(frmHeader)]; there {
				t.Error("reading must not send the header")
			}
			io.WriteString(w, players)
			return
		}
		answer(w, r, expected)
	}))
	defer game.Close()
	mod := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !web || r.URL.Path != "/sendChatMessage" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		answer(w, r, "SeCret123")
	}))
	defer mod.Close()
	dir := t.TempDir()
	ini := filepath.Join(dir, "FactoryGame/Saved/Config/LinuxServer/GameUserSettings.ini")
	os.MkdirAll(filepath.Dir(ini), 0755)
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(mod.URL, "http://"))
	os.WriteFile(ini, []byte(`mStringValues=(("FicsitRemoteMonitoring.Server.uWS.AuthenticationToken", "SeCret123"),("FicsitRemoteMonitoring.Server.uWS.Port", "`+port+`"))`), 0600)
	g := newGame(&Config{GameDir: dir, GameAddr: strings.TrimPrefix(game.URL, "https://")}, newHub())
	if !g.probe(context.Background(), GameInfo{}) || g.frmAuth != "SeCret123" {
		t.Fatal("probe", g.frmAuth)
	}
	players = `[{"Name":"","Online":false,"PlayerHP":nan}]` // what the mod writes is not always valid
	if !g.probe(context.Background(), GameInfo{}) {
		t.Error("an answer that cannot be read is an answer")
	}
	players = `{"errorCode":"function_not_found","errorMessage":"x"}`
	if g.probe(context.Background(), GameInfo{Script: true}) || !strings.Contains(g.frmLast, "function_not_found") {
		t.Error("a missing mod", g.frmLast)
	}
	g.info.Script = true
	for _, key := range []string{"SeCret123", "", "unknown"} {
		expected = key
		if err := g.say(context.Background(), "Server", "x", colour{}); err != nil {
			t.Errorf("the game wants %q: %v", key, err)
		}
	}
	mod.Close()
	if err := g.say(context.Background(), "Server", "x", colour{}); err != codeError("live_locked") {
		t.Error(err)
	}
}
