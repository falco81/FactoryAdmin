package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Saved games. The server saves and loads through its API. Files are listed, downloaded and
// checked directly in the directory of the game.

var saveName = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._()'-]{0,99}$`)

const (
	beforeLoad = "before-load"
	beforeStop = "before-stop"
	backupSlot = "FactoryAdmin-backup"
	mapSlot    = "FactoryAdmin-map"
)

type saveInfo struct {
	Name string    `json:"name"`
	Auto bool      `json:"auto"`
	Size int64     `json:"size"`
	Time time.Time `json:"time"`
	*saveHead
	Broken bool `json:"broken,omitempty"`
}

func isAutosave(name string) bool { return strings.Contains(strings.ToLower(name), "_autosave_") }

func (s *server) savePath(name string) (string, bool) {
	if !saveName.MatchString(name) || !strings.HasSuffix(strings.ToLower(name), ".sav") || strings.Contains(name, "..") {
		return "", false
	}
	return filepath.Join(s.cfg.saveDir(), name), true
}

type headKey struct {
	name string
	size int64
	at   time.Time
}

var heads = struct {
	sync.Mutex
	m map[headKey]*saveHead
}{m: map[headKey]*saveHead{}}

func (s *server) saves() ([]saveInfo, error) {
	out := []saveInfo{}
	es, err := os.ReadDir(s.cfg.saveDir())
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	heads.Lock()
	defer heads.Unlock()
	keep := map[headKey]*saveHead{}
	for _, e := range es {
		fi, err := e.Info()
		if err != nil || !fi.Mode().IsRegular() || !strings.HasSuffix(strings.ToLower(e.Name()), ".sav") || slices.Contains([]string{backupSlot + ".sav", mapSlot + ".sav"}, e.Name()) {
			continue
		}
		k := headKey{e.Name(), fi.Size(), fi.ModTime()}
		h, known := heads.m[k]
		if !known {
			h, _ = saveInfoOf(filepath.Join(s.cfg.saveDir(), e.Name()))
		}
		keep[k] = h
		out = append(out, saveInfo{Name: e.Name(), Auto: isAutosave(e.Name()), Size: fi.Size(), Time: fi.ModTime().UTC(), saveHead: h, Broken: h == nil})
	}
	heads.m = keep
	slices.SortFunc(out, func(a, b saveInfo) int { return b.Time.Compare(a.Time) })
	return out, nil
}

func (s *server) getSaves(w http.ResponseWriter, _ *http.Request, _ *Admin) {
	list, err := s.saves()
	if err != nil {
		oops(w, err)
		return
	}
	reply(w, map[string]any{"saves": list, "autoLoad": s.game.snapshot().Game.AutoLoad})
}

// saveAs saves the running game and waits until the file is complete.
func (s *server) saveAs(ctx context.Context, name string) (string, error) {
	p := filepath.Join(s.cfg.saveDir(), name+".sav")
	before := time.Time{}
	if fi, err := os.Stat(p); err == nil {
		before = fi.ModTime()
	}
	c, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if err := s.game.call(c, "SaveGame", map[string]string{"saveName": name}, nil); err != nil {
		return "", err
	}
	last := int64(-1)
	for end := time.Now().Add(60 * time.Second); time.Now().Before(end); {
		if fi, err := os.Stat(p); err == nil && fi.ModTime().After(before) {
			if fi.Size() == last && completeSave(p) {
				return p, nil
			}
			last = fi.Size()
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(400 * time.Millisecond):
		}
	}
	return "", errBackup
}

var errBackup = codeError("backup_failed")

func (s *server) loadSave(ctx context.Context, name string, advanced bool) error {
	c, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	name = strings.TrimSuffix(name, ".sav")
	return s.game.load(name, func() error {
		return s.game.call(c, "LoadGame", map[string]any{"saveName": name, "enableAdvancedGameSettings": advanced}, nil)
	})
}

// newGameInput is a new game with everything that can be chosen for it.
type newGameInput struct {
	Session  string            `json:"session"`
	Start    string            `json:"start"`
	Skip     bool              `json:"skip"`
	Settings map[string]string `json:"settings"`
}

var startPlaces = []string{"", "Grass Fields", "Rocky Desert", "Northern Forest", "Dune Desert"}

func (s *server) createGame(ctx context.Context, n newGameInput) error {
	n.Session = strings.TrimSpace(n.Session)
	if !saveName.MatchString(n.Session) || len(n.Session) > 64 || !slices.Contains(startPlaces, n.Start) {
		return codeError("bad_name")
	}
	for k, v := range n.Settings {
		if m, known := s.meta[k]; !known || m.Kind != "advanced" || !m.valid(v) {
			return codeError("bad_value")
		}
	}
	if n.Settings == nil {
		n.Settings = map[string]string{}
	}
	c, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	return s.game.load(n.Session, func() error {
		return s.game.call(c, "CreateNewGame", map[string]any{"newGameData": map[string]any{
			"sessionName": n.Session, "mapName": "", "startingLocation": n.Start, "bSkipOnboarding": n.Skip,
			"advancedGameSettings": n.Settings, "customOptionsOnlyForModding": map[string]string{}}}, nil)
	})
}

func (s *server) keepRunning(ctx context.Context) error {
	if g := s.game.snapshot().Game; g.Connected && g.Running {
		if _, err := s.saveAs(ctx, beforeLoad); err != nil {
			return errBackup
		}
	}
	return nil
}

func (s *server) postSave(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		Action, Name, Session string
		Advanced              bool
		Game                  newGameInput
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Action == "save" && !strings.HasSuffix(strings.ToLower(in.Name), ".sav") {
		in.Name += ".sav"
	}
	p, valid := s.savePath(in.Name)
	if !valid && slices.Contains([]string{"save", "delete", "load"}, in.Action) {
		fail(w, http.StatusBadRequest, "bad_name")
		return
	}
	var err error
	ctx := context.WithoutCancel(r.Context())
	switch in.Action {
	case "save":
		s.log(a, "save_game", "%s", in.Name)
		_, err = s.saveAs(ctx, strings.TrimSuffix(in.Name, ".sav"))
	case "delete":
		if s.game.connected() {
			err = s.game.call(ctx, "DeleteSaveFile", map[string]string{"saveName": strings.TrimSuffix(in.Name, ".sav")}, nil)
		}
		if _, e := os.Stat(p); e == nil && (err == nil || !s.game.connected()) {
			err = os.Remove(p)
		}
		s.log(a, "delete_save", "%s", in.Name)
	case "load":
		if _, e := checkSave(p); e != nil {
			failDetail(w, http.StatusConflict, "save_incomplete", e.Error())
			return
		}
		if in.Name != beforeLoad+".sav" {
			err = s.keepRunning(ctx)
		}
		if err == nil {
			s.log(a, "load_game", "%s", in.Name)
			err = s.loadSave(ctx, in.Name, in.Advanced)
		}
	case "new":
		if err = s.keepRunning(ctx); err == nil {
			s.log(a, "new_game", "%s", in.Game.Session)
			err = s.createGame(ctx, in.Game)
		}
	case "autoload":
		s.log(a, "autoload", "%s", in.Session)
		if err = s.game.call(ctx, "SetAutoLoadSessionName", map[string]string{"sessionName": in.Session}, nil); err == nil {
			s.game.poll(ctx)
		}
	case "delete_session":
		s.log(a, "delete_session", "%s", in.Session)
		err = s.game.call(ctx, "DeleteSaveSession", map[string]string{"sessionName": in.Session}, nil)
	default:
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if err != nil {
		oops(w, err)
		return
	}
	reply(w, ok)
}

func attachment(w http.ResponseWriter, plain, name string) {
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+plain+`"; filename*=UTF-8''`+strings.ReplaceAll(url.QueryEscape(name), "+", "%20"))
}

func (s *server) downloadSave(w http.ResponseWriter, r *http.Request, _ *Admin) {
	name := r.URL.Query().Get("name")
	p, valid := s.savePath(name)
	if !valid {
		fail(w, http.StatusBadRequest, "bad_name")
		return
	}
	f, err := os.Open(p)
	if err != nil {
		fail(w, http.StatusNotFound, "no_such_save")
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		oops(w, err)
		return
	}
	attachment(w, "save.sav", name)
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

func (s *server) uploadSave(w http.ResponseWriter, r *http.Request, a *Admin) {
	name := r.URL.Query().Get("name")
	p, valid := s.savePath(name)
	if !valid {
		fail(w, http.StatusBadRequest, "bad_name")
		return
	}
	if _, err := os.Stat(p); err == nil {
		fail(w, http.StatusConflict, "save_exists")
		return
	}
	if err := os.MkdirAll(s.cfg.saveDir(), 0755); err != nil {
		oops(w, err)
		return
	}
	tmp := filepath.Join(s.cfg.saveDir(), ".upload-"+newID())
	defer os.Remove(tmp)
	if err := writeFile(tmp, http.MaxBytesReader(w, r.Body, maxSaveFiles)); err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			fail(w, http.StatusRequestEntityTooLarge, "too_large")
			return
		}
		oops(w, err)
		return
	}
	if _, err := checkSave(tmp); err != nil {
		failDetail(w, http.StatusBadRequest, "not_a_save", err.Error())
		return
	}
	if err := errors.Join(os.Chmod(tmp, 0644), os.Rename(tmp, p)); err != nil {
		oops(w, err)
		return
	}
	s.log(a, "upload_save", "%s", name)
	reply(w, ok)
}

/* ---- blueprints ---- */

// Blueprints belong to a session: SaveGames/blueprints/SESSION/NAME.sbp with a description NAME.sbpcfg.

type blueprint struct {
	Session string         `json:"session"`
	Name    string         `json:"name"`
	Size    int64          `json:"size"`
	Time    time.Time      `json:"time"`
	Dims    [3]int         `json:"dims"`
	Items   map[string]int `json:"items"`
	Text    string         `json:"text"`
	Broken  bool           `json:"broken,omitempty"`
}

func (c *Config) blueprintDir() string { return filepath.Join(c.SavedDir, "SaveGames/blueprints") }

func readBlueprint(p string) (*blueprint, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 4<<20))
	if err != nil {
		return nil, err
	}
	r := &bin{b: b}
	if v := r.i32(); v < 1 || v > 50 {
		return nil, errors.New("this is not a blueprint")
	}
	r.i32()
	r.i32()
	x := &blueprint{Items: map[string]int{}}
	x.Dims = [3]int{r.i32(), r.i32(), r.i32()}
	n := r.i32()
	if n < 0 || n > 10000 {
		return nil, errors.New("this is not a blueprint")
	}
	for ; n > 0 && !r.bad; n-- {
		item := shortName(r.ref())
		x.Items[item] = r.i32()
	}
	if n = r.i32(); r.bad || n < 0 || n > 100000 || x.Dims[0] < 0 || x.Dims[0] > 1000 {
		return nil, errors.New("this is not a blueprint")
	}
	return x, nil
}

func (s *server) getBlueprints(w http.ResponseWriter, _ *http.Request, _ *Admin) {
	out, sessions := []*blueprint{}, []string{}
	dirs, _ := os.ReadDir(s.cfg.blueprintDir())
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		sessions = append(sessions, d.Name())
		files, _ := filepath.Glob(filepath.Join(s.cfg.blueprintDir(), globSafe(d.Name()), "*.sbp"))
		for _, p := range files {
			fi, err := os.Stat(p)
			if err != nil {
				continue
			}
			b, err := readBlueprint(p)
			if err != nil {
				b = &blueprint{Broken: true, Items: map[string]int{}}
			}
			if c, err := os.ReadFile(p + "cfg"); err == nil && len(c) < 1<<20 {
				r := &bin{b: c}
				r.i32()
				b.Text = cleanText(r.str())
			}
			b.Session, b.Name, b.Size, b.Time = d.Name(), strings.TrimSuffix(filepath.Base(p), ".sbp"), fi.Size(), fi.ModTime().UTC()
			out = append(out, b)
		}
	}
	list, _ := s.saves()
	for _, x := range list {
		if x.saveHead != nil && !slices.Contains(sessions, x.Session) {
			sessions = append(sessions, x.Session)
		}
	}
	reply(w, map[string]any{"blueprints": out, "sessions": sessions})
}

func globSafe(s string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(s)
}

func (s *server) blueprintPath(session, name string) (string, bool) {
	if !saveName.MatchString(session) || !saveName.MatchString(name) || strings.Contains(session+name, "..") {
		return "", false
	}
	return filepath.Join(s.cfg.blueprintDir(), session, name), true
}

func (s *server) postBlueprint(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct{ Action, Session, Name, To, NewName string }
	if !readJSON(w, r, &in) {
		return
	}
	from, valid := s.blueprintPath(in.Session, in.Name)
	if !valid || !isFile(from+".sbp") {
		fail(w, http.StatusNotFound, "no_blueprint")
		return
	}
	var err error
	switch in.Action {
	case "delete":
		err = os.Remove(from + ".sbp")
		os.Remove(from + ".sbpcfg")
	case "copy", "rename":
		if in.NewName == "" {
			in.NewName = in.Name
		}
		if in.Action == "rename" {
			in.To = in.Session
		}
		to, valid := s.blueprintPath(in.To, strings.TrimSpace(in.NewName))
		if !valid {
			fail(w, http.StatusBadRequest, "bad_name")
			return
		}
		if _, e := os.Stat(to + ".sbp"); e == nil {
			fail(w, http.StatusConflict, "blueprint_exists")
			return
		}
		if err = os.MkdirAll(filepath.Dir(to), 0755); err != nil {
			break
		}
		for _, ext := range []string{".sbpcfg", ".sbp"} {
			if !isFile(from + ext) {
				continue
			}
			if in.Action == "rename" {
				err = errors.Join(err, os.Rename(from+ext, to+ext))
			} else {
				err = errors.Join(err, copyFile(from+ext, to+ext), os.Chmod(to+ext, 0644))
			}
		}
	default:
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if err != nil {
		oops(w, err)
		return
	}
	s.log(a, "blueprint_"+in.Action, "%s / %s", in.Session, in.Name)
	reply(w, ok)
}

func (s *server) downloadBlueprint(w http.ResponseWriter, r *http.Request, _ *Admin) {
	q := r.URL.Query()
	p, valid := s.blueprintPath(q.Get("session"), q.Get("name"))
	if !valid || !isFile(p+".sbp") {
		fail(w, http.StatusNotFound, "no_blueprint")
		return
	}
	attachment(w, "blueprint.zip", q.Get("name")+".zip")
	z := zip.NewWriter(w)
	defer z.Close()
	for _, ext := range []string{".sbp", ".sbpcfg"} {
		b, err := os.ReadFile(p + ext)
		if err != nil {
			continue
		}
		if f, err := z.Create(q.Get("name") + ext); err == nil {
			f.Write(b)
		}
	}
}

// uploadBlueprint takes one file of a blueprint, or a ZIP with more of them.
func (s *server) uploadBlueprint(w http.ResponseWriter, r *http.Request, a *Admin) {
	q := r.URL.Query()
	session, name := q.Get("session"), q.Get("name")
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<20))
	if err != nil {
		fail(w, http.StatusRequestEntityTooLarge, "too_large")
		return
	}
	files := map[string][]byte{name: b}
	if strings.HasSuffix(strings.ToLower(name), ".zip") {
		files = map[string][]byte{}
		z, err := zip.NewReader(strings.NewReader(string(b)), int64(len(b)))
		if err != nil || len(z.File) > 2000 {
			fail(w, http.StatusBadRequest, "not_a_blueprint")
			return
		}
		total := int64(0)
		for _, f := range z.File {
			n := filepath.Base(strings.ReplaceAll(f.Name, `\`, "/"))
			if e := filepath.Ext(n); e != ".sbp" && e != ".sbpcfg" {
				continue
			}
			in, err := f.Open()
			if err != nil {
				continue
			}
			c, err := io.ReadAll(io.LimitReader(in, 32<<20))
			in.Close()
			if total += int64(len(c)); err != nil || total > 256<<20 {
				fail(w, http.StatusBadRequest, "too_large")
				return
			}
			files[n] = c
		}
	}
	n := 0
	for f, c := range files {
		ext := filepath.Ext(f)
		p, valid := s.blueprintPath(session, strings.TrimSuffix(f, ext))
		if !valid || ext != ".sbp" && ext != ".sbpcfg" {
			fail(w, http.StatusBadRequest, "not_a_blueprint")
			return
		}
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			oops(w, err)
			return
		}
		tmp := filepath.Join(filepath.Dir(p), ".upload-"+newID())
		err := os.WriteFile(tmp, c, 0644)
		if err == nil && ext == ".sbp" {
			if _, e := readBlueprint(tmp); e != nil {
				os.Remove(tmp)
				fail(w, http.StatusBadRequest, "not_a_blueprint")
				return
			}
			n++
		}
		if err == nil {
			err = os.Rename(tmp, p+ext)
		}
		if err != nil {
			os.Remove(tmp)
			oops(w, err)
			return
		}
	}
	if len(files) == 0 {
		fail(w, http.StatusBadRequest, "not_a_blueprint")
		return
	}
	s.log(a, "blueprint_upload", "%s / %s", session, name)
	reply(w, map[string]any{"ok": true, "count": n})
}

func (s *server) newestSave(session string) string {
	list, _ := s.saves()
	for _, x := range list {
		if !x.Broken && (session == "" || x.Session == session) {
			if p := filepath.Join(s.cfg.saveDir(), x.Name); completeSave(p) {
				return p
			}
		}
	}
	return ""
}

var _ = fmt.Sprint
