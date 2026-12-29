package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func writeZip(t *testing.T, file string, files map[string]string) {
	t.Helper()
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for name, text := range files {
		w, _ := z.Create(name)
		io.WriteString(w, text)
	}
	if err := errors.Join(z.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
}

const ownPlugin = `{"SemVersion":"0.1.0","GameVersion":">=520140","FriendlyName":"FactoryAdmin Live","RequiredOnRemote":false,"Plugins":[{"Name":"SML","SemVersion":"^3.12.1"}]}`

func TestOwnPackage(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "x.zip")
	writeZip(t, file, map[string]string{"FactoryAdminLive.uplugin": ownPlugin, `Binaries\Linux\a.so`: "x", "build.json": `{"built":"2026-12-29T10:00:00Z","sml":"3.12.1"}`})
	ref, p, err := readPackage(file)
	if err != nil || ref != ownMod || p.GameVersion != ">=520140" {
		t.Fatal(ref, err)
	}
	if err := unpackMod(file, ref, dir); err != nil {
		t.Fatal(err)
	}
	if b := ownBuildIn(dir); b == nil || b.Version != "0.1.0" || b.SML != "3.12.1" || b.Built == "" {
		t.Error(b)
	}
	writeZip(t, file, map[string]string{"FactoryAdminLive.uplugin": ownPlugin, "Binaries/Win64/a.dll": "x"})
	if _, _, err := readPackage(file); err != codeError("not_a_mod") {
		t.Error("only for Windows", err)
	}
	// Its package decides which loader is taken.
	m := &mods{srv: &server{cfg: &Config{GameDir: dir}}}
	writeZip(t, file, map[string]string{"FactoryAdminLive.uplugin": strings.Replace(ownPlugin, "^3.12.1", "^3.13.0", 1), "Binaries/Linux/a.so": "x"})
	want := m.withNeeds([]wantedMod{{Reference: ownMod, Own: true, file: file}})
	get := func(versions ...string) versionSource {
		return func(_ context.Context, ref string) (out []modVersion, _ error) {
			for _, v := range versions {
				x := modVersion{Version: v}
				json.Unmarshal([]byte(`[{"target_name":"LinuxServer","link":"/x","hash":"00","size":1}]`), &x.Targets)
				out = append(out, x)
			}
			return out, nil
		}
	}
	list, err := resolve(context.Background(), want, 588266, get("3.12.1", "3.13.2"))
	if err != nil || len(list) != 1 || list[0].ref != "SML" || list[0].v.Version != "3.13.2" {
		t.Error(list, err)
	}
	if _, err := resolve(context.Background(), want, 588266, get("3.12.1")); err == nil {
		t.Error("there is no loader for this build")
	}
}

func TestOwnAccess(t *testing.T) {
	free := func(p string) bool { return p != "8190" }
	a, changed := chooseAccess(ownAccess{}, free)
	if !changed || a.Port != 8191 || len(a.Token) != 64 {
		t.Fatal(a, changed)
	}
	if b, changed := chooseAccess(a, free); changed || b != a {
		t.Error("a working one stays")
	}
	if b, changed := chooseAccess(ownAccess{8190, a.Token}, free); !changed || b.Port != 8191 || b.Token != a.Token {
		t.Error("a taken port", b)
	}
	mod := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Action string }
		json.NewDecoder(r.Body).Decode(&in)
		if r.Method != http.MethodPost || r.URL.Path != "/live" || r.Header.Get("X-FactoryAdmin-Token") != a.Token {
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, `{"error":"denied"}`)
		} else if in.Action != "state" {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"error":"bad_action"}`)
		} else {
			io.WriteString(w, `{"players":[{"name":"Falco"}]}`)
		}
	}))
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(mod.URL, "http://"))
	m := &mods{srv: &server{cfg: &Config{GameDir: t.TempDir()}}}
	ctx := context.Background()
	if m.own(ctx, map[string]any{"action": "state"}, nil) == nil {
		t.Error("nothing is prepared")
	}
	os.MkdirAll(filepath.Dir(m.ownFile()), 0755)
	os.WriteFile(m.ownFile(), []byte(`{"port":`+port+`,"token":"`+a.Token+`"}`), 0600)
	if n, _ := strconv.Atoi(port); m.ownAccess().Port != n {
		t.Fatal(m.ownAccess())
	}
	var out struct{ Players []struct{ Name string } }
	if err := m.own(ctx, map[string]any{"action": "state"}, &out); err != nil || len(out.Players) != 1 {
		t.Error(out, err)
	}
	if err := m.own(ctx, map[string]any{"action": "x"}, nil); err != codeError("own_bad_action") {
		t.Error(err)
	}
	plugin := filepath.Join(m.dir(), ownMod, ownMod+".uplugin")
	os.MkdirAll(filepath.Dir(plugin), 0755)
	for v, want := range map[string]error{"0.2.1": codeError("own_old"), "0.2.2": nil, "0.10.0": nil} {
		os.WriteFile(plugin, []byte(`{"SemVersion":"`+v+`"}`), 0644)
		if err := m.own(ctx, map[string]any{"action": "state"}, nil); err != want {
			t.Error(v, err)
		}
	}
	os.Remove(plugin)
	mod.Close()
	if code, _ := codeOf(m.own(ctx, map[string]any{"action": "state"}, nil)); code != "own_silent" {
		t.Error(code)
	}
}
