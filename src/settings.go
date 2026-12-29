package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Settings of the game. There are three kinds:
//
//	server    options of the server, the API changes them at once or with the next restart
//	advanced  Advanced Game Settings of the running session; using them marks the session for good
//	ini       lines in configuration files, written while the game is stopped, because the game
//	          writes these files itself when it ends

type settingMeta struct {
	Name    string      `json:"name"`
	Kind    string      `json:"kind"`
	Type    string      `json:"type"` // bool, int, float, text or enum
	File    string      `json:"file"`
	Section string      `json:"section"`
	Key     string      `json:"key"`
	Min     float64     `json:"min"`
	Max     float64     `json:"max"`
	Default string      `json:"def"`
	Options [][3]string `json:"options"`
}

const pendingOption = "pending_ini"

func (s *server) loadMeta() error {
	b, err := os.ReadFile(filepath.Join(s.cfg.WebDir, "settings.json"))
	if err != nil {
		return err
	}
	var m struct{ Settings []settingMeta }
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	s.meta = map[string]settingMeta{}
	for _, e := range m.Settings {
		s.meta[e.Name] = e
	}
	name, err := s.db.option("server_name")
	if name != "" {
		s.game.setName(name)
	}
	return err
}

func (m *settingMeta) valid(v string) bool {
	switch m.Type {
	case "bool":
		return v == "True" || v == "False"
	case "int":
		n, err := strconv.ParseInt(v, 10, 64)
		return err == nil && float64(n) >= m.Min && float64(n) <= m.Max
	case "float":
		n, err := strconv.ParseFloat(v, 64)
		return err == nil && n >= m.Min && n <= m.Max
	case "enum":
		return slices.ContainsFunc(m.Options, func(o [3]string) bool { return o[0] == v })
	}
	return len(v) <= 200 && !strings.ContainsAny(v, "\r\n\x00")
}

func (s *server) iniPath(m *settingMeta) string {
	return filepath.Join(s.cfg.GameDir, "FactoryGame/Saved/Config/LinuxServer", filepath.Base(m.File))
}

// iniValue finds a value in a file of the engine.
func iniValue(text, section, key string) (string, bool) {
	in := false
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
			in = strings.EqualFold(l[1:len(l)-1], section)
			continue
		}
		if k, v, found := strings.Cut(l, "="); in && found && strings.EqualFold(strings.TrimSpace(k), key) {
			return strings.TrimSpace(v), true
		}
	}
	return "", false
}

// setIni changes one value and leaves everything else as it is. An empty value removes the line.
func setIni(text, section, key, value string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	out, in, done, there := []string{}, false, value == "", false
	end := func() { // the section ends here
		if in && !done {
			at := len(out)
			for at > 0 && strings.TrimSpace(out[at-1]) == "" {
				at--
			}
			out = slices.Insert(out, at, key+"="+value)
			done = true
		}
	}
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			end()
			in = strings.EqualFold(t[1:len(t)-1], section)
			there = there || in
		} else if k, _, found := strings.Cut(t, "="); in && found && strings.EqualFold(strings.TrimSpace(k), key) {
			if !done {
				out, done = append(out, key+"="+value), true
			}
			continue
		}
		out = append(out, l)
	}
	end()
	if !there && value != "" {
		for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
			out = out[:len(out)-1]
		}
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, "["+section+"]", key+"="+value, "")
	}
	return strings.Join(out, "\n")
}

func (s *server) serviceActive() bool {
	b, _ := exec.Command("systemctl", "show", "-p", "ActiveState", "--value", s.cfg.Service).Output()
	st := strings.TrimSpace(string(b))
	return st != "inactive" && st != "failed"
}

// writePending writes waiting values into the files. The game must be stopped.
func (s *server) writePending() error {
	want := map[string]string{}
	s.db.jsonOption(pendingOption, &want)
	if len(want) == 0 || s.serviceActive() {
		return nil
	}
	files := map[string]string{}
	for name, v := range want {
		m, known := s.meta[name]
		if !known || m.Kind != "ini" {
			continue
		}
		p := s.iniPath(&m)
		if _, have := files[p]; !have {
			b, err := os.ReadFile(p)
			if err != nil && !os.IsNotExist(err) {
				return err
			}
			files[p] = string(b)
		}
		files[p] = setIni(files[p], m.Section, m.Key, v)
	}
	for p, text := range files {
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return err
		}
		if err := writeFile(p, strings.NewReader(text)); err != nil {
			return err
		}
		os.Chmod(p, 0644)
	}
	return s.db.setOption(pendingOption, "")
}

type gameOptions struct {
	ServerOptions        map[string]string `json:"serverOptions"`
	PendingServerOptions map[string]string `json:"pendingServerOptions"`
}

type advancedSettings struct {
	CreativeModeEnabled  bool              `json:"creativeModeEnabled"`
	AdvancedGameSettings map[string]string `json:"advancedGameSettings"`
}

func (s *server) getSettings(w http.ResponseWriter, r *http.Request, _ *Admin) {
	values, waiting := map[string]string{}, map[string]string{}
	out := map[string]any{"values": values, "waiting": waiting, "creative": false}
	if s.game.connected() {
		var o gameOptions
		if err := s.game.call(r.Context(), "GetServerOptions", nil, &o); err != nil {
			oops(w, err)
			return
		}
		for k, v := range o.ServerOptions {
			values[k] = v
		}
		for k, v := range o.PendingServerOptions {
			waiting[k] = v
		}
		var a advancedSettings
		if err := s.game.call(r.Context(), "GetAdvancedGameSettings", nil, &a); err == nil {
			for k, v := range a.AdvancedGameSettings {
				values[k] = v
			}
			out["creative"] = a.CreativeModeEnabled
		}
	}
	text := map[string]string{}
	for name, m := range s.meta {
		if m.Kind != "ini" {
			continue
		}
		p := s.iniPath(&m)
		if _, have := text[p]; !have {
			b, _ := os.ReadFile(p)
			text[p] = string(b)
		}
		if v, found := iniValue(text[p], m.Section, m.Key); found {
			values[name] = v
		} else {
			values[name] = ""
		}
	}
	mine := map[string]string{}
	s.db.jsonOption(pendingOption, &mine)
	for k, v := range mine {
		waiting[k] = v
	}
	stored, err := s.db.managed()
	if err != nil {
		oops(w, err)
		return
	}
	names := []string{}
	for k := range stored {
		names = append(names, k)
	}
	out["managed"] = names
	reply(w, out)
}

func (s *server) postSetting(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct{ Name, Value, Action string }
	if !readJSON(w, r, &in) {
		return
	}
	m, known := s.meta[in.Name]
	if !known {
		// A mod or a newer game may have options that this program does not know yet.
		if !regexp.MustCompile(`^FG\.[A-Za-z0-9_.]{1,80}$`).MatchString(in.Name) {
			fail(w, http.StatusBadRequest, "bad_request")
			return
		}
		m = settingMeta{Name: in.Name, Kind: "server", Type: "text"}
		if strings.HasPrefix(in.Name, "FG.GameRules.") || strings.HasPrefix(in.Name, "FG.PlayerRules.") {
			m.Kind = "advanced"
		}
	}
	if in.Action == "release" {
		if err := s.db.dropManaged(in.Name); err != nil {
			oops(w, err)
			return
		}
		reply(w, ok)
		return
	}
	if !(m.Kind == "ini" && in.Value == "") && !m.valid(in.Value) {
		fail(w, http.StatusBadRequest, "bad_value")
		return
	}
	var err error
	switch m.Kind {
	case "server":
		if err = s.game.call(r.Context(), "ApplyServerOptions", map[string]any{"updatedServerOptions": map[string]string{in.Name: in.Value}}, nil); err == nil {
			err = s.db.setManaged(in.Name, in.Value, a.Name)
		}
	case "advanced":
		err = s.game.call(r.Context(), "ApplyAdvancedGameSettings", map[string]any{"appliedAdvancedGameSettings": map[string]string{in.Name: in.Value}}, nil)
	case "ini":
		want := map[string]string{}
		s.db.jsonOption(pendingOption, &want)
		want[in.Name] = in.Value
		if err = s.db.setJSONOption(pendingOption, want); err == nil {
			err = s.writePending()
		}
	}
	if err != nil {
		oops(w, err)
		return
	}
	s.log(a, "setting", "%s = %s", in.Name, in.Value)
	s.hub.broadcast("setting", nil)
	reply(w, ok)
}

// applyManaged puts options back that were chosen here, for example after a new installation.
func (s *server) applyManaged(ctx context.Context) {
	want, err := s.db.managed()
	if err != nil || len(want) == 0 {
		return
	}
	var o gameOptions
	if err := s.game.call(ctx, "GetServerOptions", nil, &o); err != nil {
		return
	}
	change := map[string]string{}
	for k, v := range want {
		have, known := o.ServerOptions[k]
		if _, waits := o.PendingServerOptions[k]; known && have != v && !waits {
			change[k] = v
		}
	}
	if len(change) == 0 {
		return
	}
	if err := s.game.call(ctx, "ApplyServerOptions", map[string]any{"updatedServerOptions": change}, nil); err != nil {
		log.Printf("settings: %v", err)
	}
}

// postSecret changes the name and the passwords of the server. The game never tells the passwords, see secret.go.
func (s *server) postSecret(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		Name, Value, Repeat string
		Known               bool // it is set already, only keep it
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Name != "name" && !in.Known && in.Value != in.Repeat {
		fail(w, http.StatusBadRequest, "passwords_differ")
		return
	}
	if len(in.Value) > 128 || strings.ContainsAny(in.Value, "\r\n\x00") {
		fail(w, http.StatusBadRequest, "bad_value")
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
	defer cancel()
	var err error
	if in.Known {
		if secretLevels[in.Name] == "" || in.Value == "" {
			fail(w, http.StatusBadRequest, "bad_request")
			return
		}
		if err = s.checkSecret(ctx, in.Name, in.Value); err == nil {
			err = s.keepSecret(in.Name, in.Value)
		}
		if err != nil {
			oops(w, err)
			return
		}
		s.log(a, "keep_secret", "%s", in.Name)
		reply(w, ok)
		return
	}
	switch in.Name {
	case "name":
		if in.Value = cleanText(in.Value); in.Value == "" {
			fail(w, http.StatusBadRequest, "bad_name")
			return
		}
		if err = s.game.call(ctx, "RenameServer", map[string]string{"serverName": in.Value}, nil); err == nil {
			err = s.db.setOption("server_name", in.Value)
			s.game.setName(in.Value)
		}
	case "client":
		if err = s.game.call(ctx, "SetClientPassword", map[string]string{"password": in.Value}, nil); err == nil {
			s.remember("client", in.Value)
		}
	case "admin":
		if len(in.Value) < 4 {
			fail(w, http.StatusBadRequest, "game_password_short")
			return
		}
		var l loginAnswer
		// The game wants a token that is to stay valid with the new password.
		if err = s.game.call(ctx, "SetAdminPassword", map[string]string{"password": in.Value, "authenticationToken": s.game.currentToken()}, &l); err == nil {
			s.remember("admin", in.Value)
			err = s.game.signIn(ctx, in.Value)
		}
	default:
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if err != nil {
		oops(w, err)
		return
	}
	s.log(a, "secret_"+in.Name, "")
	reply(w, ok)
}

func (g *Game) currentToken() string { g.mu.RLock(); defer g.mu.RUnlock(); return g.token }
