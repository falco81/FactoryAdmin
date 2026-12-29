package main

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// FactoryAdmin Live is the own mod of FactoryAdmin, its source is in the directory mod. Administrators build
// it with mod/build.ps1 and upload the package. It listens on this computer only and reads its port and its
// secret from a file when the game starts.

const ownMod = "FactoryAdminLive"

type ownAccess struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

func (a ownAccess) valid() bool { return a.Port >= 1024 && a.Port <= 65535 && len(a.Token) >= 32 }

func (m *mods) ownFile() string {
	return filepath.Join(m.srv.cfg.GameDir, "FactoryGame/Saved/FactoryAdmin/live.json")
}

func (m *mods) ownAccess() (a ownAccess) {
	if b, err := os.ReadFile(m.ownFile()); err == nil {
		json.Unmarshal(b, &a)
	}
	return a
}

// closePort lets only this computer use a port. It replaces an older one of the same mod.
func (m *mods) closePort(port, before int) {
	closed := []int{}
	m.srv.db.jsonOption(closedOption, &closed)
	if slices.Contains(closed, port) {
		return
	}
	closed = append(slices.DeleteFunc(closed, func(p int) bool { return p == before }), port)
	err := m.srv.db.setJSONOption(closedOption, closed)
	if err == nil {
		err = m.srv.blocks.apply(context.Background())
	}
	if err != nil {
		log.Printf("port %d of the mod is not closed from outside: %v", port, err)
	}
}

// chooseAccess keeps a working port and secret and makes new ones when they are missing or the port is taken.
func chooseAccess(a ownAccess, free func(string) bool) (ownAccess, bool) {
	changed := false
	if len(a.Token) < 32 {
		b := make([]byte, 32)
		rand.Read(b)
		a.Token, changed = hex.EncodeToString(b), true
	}
	if !a.valid() || !free(strconv.Itoa(a.Port)) {
		for n := 8190; n < 8290; n++ {
			if free(strconv.Itoa(n)) {
				a.Port, changed = n, true
				break
			}
		}
	}
	return a, changed
}

// connectOwn prepares the port and the secret for the mod. The game must be stopped.
func (m *mods) connectOwn() error {
	if !isFile(filepath.Join(m.dir(), ownMod, ownMod+".uplugin")) {
		return nil
	}
	before := m.ownAccess()
	a, changed := chooseAccess(before, portQuiet)
	if !a.valid() {
		return errors.New("no port is free for the mod")
	}
	m.closePort(a.Port, before.Port)
	if !changed {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(m.ownFile()), 0755); err != nil {
		return err
	}
	j, _ := json.Marshal(a)
	return writeFile(m.ownFile(), bytes.NewReader(j)) // readable by the user of the game only
}

var ownClient = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}} // never through a proxy

// ownLeast is the oldest version of the mod that is asked for anything. Older ones bring the game down when a player is connected.
const ownLeast = "0.2.2"

// ownPowers is the version since which the mod knows the powers of players and everything else for cheating.
const ownPowers = "0.3.0"

func (m *mods) ownAtLeast(version string) bool {
	b := ownBuildIn(m.dir())
	return b != nil && fits(b.Version, ">="+version)
}

func (m *mods) ownOld() bool {
	b := ownBuildIn(m.dir())
	return b != nil && !fits(b.Version, ">="+ownLeast)
}

// own asks the mod for an action. Errors of the mod come back as codeError with their code.
func (m *mods) own(ctx context.Context, in map[string]any, out any) error {
	a := m.ownAccess()
	if !a.valid() {
		return codeError("own_silent")
	}
	if m.ownOld() {
		return codeError("own_old")
	}
	j, err := json.Marshal(in)
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/live", a.Port), bytes.NewReader(j))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-FactoryAdmin-Token", a.Token)
	res, err := ownClient.Do(r)
	if err != nil {
		return updateFail("own_silent", err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return updateFail("own_silent", err)
	}
	var e struct{ Error string }
	if json.Unmarshal(b, &e) != nil || res.StatusCode != http.StatusOK && e.Error == "" {
		return updateFail("own_silent", errors.New(res.Status))
	}
	if e.Error != "" {
		return codeError("own_" + e.Error)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(b, out)
}

// ownBuild tells when and for what a package was built.
type ownBuild struct {
	Version string `json:"version"`
	Built   string `json:"built"`
	SML     string `json:"sml"`
}

func ownBuildIn(dir string) *ownBuild {
	b, err := os.ReadFile(filepath.Join(dir, ownMod, ownMod+".uplugin"))
	if err != nil {
		return nil
	}
	x := &ownBuild{}
	if note, err := os.ReadFile(filepath.Join(dir, ownMod, "build.json")); err == nil {
		json.Unmarshal(note, x)
	}
	if p, err := readPlugin(b); err == nil {
		x.Version = cmp.Or(p.SemVersion, p.VersionName)
		for _, n := range describe(ownMod, p).Needs {
			if n.Mod == "SML" {
				x.SML = cmp.Or(x.SML, strings.TrimLeft(n.Condition, "^~>=v"))
			}
		}
	}
	return x
}

type ownState struct {
	Installed *ownBuild `json:"installed"`
	Next      *ownBuild `json:"next"`  // prepared, waits for a restart
	State     string    `json:"state"` // none, off, old, stopped, restart, starting, ready, silent
	Detail    string    `json:"detail"`
	Job       modJob    `json:"job"`
}

// justStarted is true in the first minute, when the last known state of the game can still be from before the restart.
func (s *server) justStarted(ctx context.Context) bool {
	b, _ := exec.CommandContext(ctx, "systemctl", "show", s.cfg.Service, "--timestamp=unix", "-p", "ActiveEnterTimestamp", "--value").Output()
	at, err := strconv.ParseInt(strings.TrimPrefix(strings.TrimSpace(string(b)), "@"), 10, 64)
	return err == nil && time.Since(time.Unix(at, 0)) < time.Minute
}

func (m *mods) ownState(ctx context.Context) ownState {
	s := ownState{Installed: ownBuildIn(m.dir()), State: "none", Job: m.status()}
	if m.waiting() {
		s.Next = ownBuildIn(filepath.Join(m.next(), "Mods"))
	}
	if s.Installed == nil {
		if s.Next != nil {
			s.State = "restart"
		} else if slices.ContainsFunc(m.wanted(), func(w wantedMod) bool { return w.Reference == ownMod && w.Off }) {
			s.State = "off"
		}
		return s
	}
	if m.ownOld() {
		s.State = "old"
		return s
	}
	if !m.srv.serviceActive() {
		s.State = "stopped"
		return s
	}
	if !m.ownAccess().valid() { // installed by hand, the game has not been stopped by FactoryAdmin since
		s.State = "restart"
		return s
	}
	err := m.own(ctx, map[string]any{"action": "state"}, nil)
	g := m.srv.game.snapshot().Game
	switch {
	case err == nil:
		s.State = "ready"
	case errors.Is(err, codeError("own_not_ready")), !g.Connected, !g.Running, g.Loading != "", m.srv.justStarted(ctx):
		s.State = "starting"
	default:
		s.State = "silent"
		if _, s.Detail = codeOf(err); s.Detail == "" {
			s.Detail = err.Error()
		}
	}
	return s
}

/* ---- packages that were uploaded ---- */

// readPackage finds the description of a mod in a package that has files for a Linux server.
func readPackage(file string) (ref string, p *uplugin, err error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return "", nil, codeError("not_a_mod")
	}
	defer z.Close()
	linux := false
	for _, f := range z.File {
		name := strings.ReplaceAll(f.Name, `\`, "/")
		linux = linux || strings.HasPrefix(name, "Binaries/Linux/") || strings.HasPrefix(name, "Content/Paks/LinuxServer/")
		n, found := strings.CutSuffix(name, ".uplugin")
		if !found || !modReference.MatchString(n) {
			continue
		}
		if in, err := f.Open(); err == nil {
			b, _ := io.ReadAll(io.LimitReader(in, 1<<20))
			in.Close()
			if x, err := readPlugin(b); err == nil {
				ref, p = n, x
			}
		}
	}
	if ref == "" || !linux {
		return "", nil, codeError("not_a_mod")
	}
	return ref, p, nil
}

func (m *mods) packageOf(w wantedMod) string {
	return cmp.Or(w.file, filepath.Join(m.store(), "own", w.Reference+".zip"))
}

// withNeeds adds what uploaded mods need, so that the catalogue finds versions that suit them.
func (m *mods) withNeeds(want []wantedMod) []wantedMod {
	out := slices.Clone(want)
	for i := range out {
		if out[i].Own && !out[i].Off {
			if ref, p, err := readPackage(m.packageOf(out[i])); err == nil && ref == out[i].Reference {
				out[i].needs = describe(ref, p).Needs
			}
		}
	}
	return out
}

// uploadMod installs a package from the administrator. With only it must be that mod, with restart it is used at once.
func (s *server) uploadMod(w http.ResponseWriter, r *http.Request, a *Admin) {
	if s.mods.status().Running {
		fail(w, http.StatusConflict, "mods_busy")
		return
	}
	if s.gameUpdates.status("").running() {
		fail(w, http.StatusConflict, "update_busy")
		return
	}
	dir := filepath.Join(s.mods.store(), "own")
	if err := os.MkdirAll(dir, 0700); err != nil {
		oops(w, err)
		return
	}
	tmp, started := filepath.Join(dir, ".upload-"+newID()), false
	defer func() {
		if !started {
			os.Remove(tmp)
		}
	}()
	if err := writeFile(tmp, http.MaxBytesReader(w, r.Body, 1<<30)); err != nil {
		oops(w, err)
		return
	}
	ref, p, err := readPackage(tmp)
	if err != nil {
		oops(w, err)
		return
	}
	if only := r.URL.Query().Get("only"); only != "" && only != ref {
		failDetail(w, http.StatusBadRequest, "mod_other", ref)
		return
	}
	// The mod loader does not start the server at all with a mod for a newer game.
	if build := gameBuild(s.cfg); build > 0 && p.GameVersion != "" && !fits(strconv.Itoa(build), p.GameVersion) {
		failDetail(w, http.StatusBadRequest, "mod_newer_game", fmt.Sprintf("%s, %d", p.GameVersion, build))
		return
	}
	want := slices.DeleteFunc(s.mods.wanted(), func(x wantedMod) bool { return x.Reference == ref })
	want = append(want, wantedMod{Reference: ref, Name: cmp.Or(p.FriendlyName, ref), Own: true, file: tmp})
	// The package replaces the older one only after everything it needs has been found.
	finish := func(err error) {
		if err == nil {
			err = os.Rename(tmp, filepath.Join(dir, ref+".zip"))
			logErr("mods", err)
			if err == nil && ref == ownMod {
				n, err := s.mods.takeIcons(filepath.Join(dir, ref+".zip"))
				logErr("icons", err)
				if n > 0 {
					log.Printf("icons: pictures for %d things", n)
					s.hub.broadcast("icons", nil)
				}
				n, err = s.mods.takeModels(filepath.Join(dir, ref+".zip"))
				logErr("models", err)
				if n > 0 {
					log.Printf("models: shapes of %d buildings", n)
					s.hub.broadcast("models", nil)
				}
				found, err := s.mods.takeWorld(filepath.Join(dir, ref+".zip"))
				logErr("land", err)
				if found {
					s.hub.broadcast("land", nil)
				}
			}
		}
		os.Remove(tmp)
	}
	if err := s.mods.start(want, r.URL.Query().Get("restart") == "1", finish); err != nil {
		oops(w, err)
		return
	}
	started = true
	s.log(a, "mod_upload", "%s %s", ref, cmp.Or(p.SemVersion, p.VersionName))
	reply(w, ok)
}
