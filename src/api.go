package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type server struct {
	cfg   *Config
	db    *store
	game  *Game
	hub   *Hub
	limit *throttle
	meta  map[string]settingMeta

	updates     updates
	gameUpdates updates
	factory     factory
	scene       sceneCache
	editMu      sync.Mutex
	land        land
	editSaved   time.Time
	status      status
	backups     backups
	messages    messages
	rules       rules
	history     history
	roles       roles
	powers      powers
	blocks      blocks
	mods        mods
	catalogue   modCatalogue
	badges      badges
	quit        func() // ends the service, systemd starts it again
}

// oops answers with an error. Refusals of the game keep their own code.
func oops(w http.ResponseWriter, err error) {
	var a *apiError
	var c codeError
	var u *updateError
	switch {
	case errors.Is(err, errOffline):
		fail(w, http.StatusServiceUnavailable, "offline")
	case errors.As(err, &a):
		failDetail(w, http.StatusConflict, "game_"+a.code, a.message)
	case errors.As(err, &c):
		fail(w, http.StatusBadRequest, string(c))
	case errors.As(err, &u):
		failDetail(w, http.StatusConflict, u.code, u.detail)
	default:
		log.Printf("request failed: %v", err)
		failDetail(w, http.StatusInternalServerError, "internal", err.Error())
	}
}

var ok = map[string]bool{"ok": true}

func urlUnescape(s string) string {
	if v, err := url.QueryUnescape(s); err == nil {
		return v
	}
	return s
}

// cleanText removes everything that is not visible.
func cleanText(s string) string {
	return strings.TrimSpace(strings.Map(func(c rune) rune {
		if c < 32 || c == 127 || c >= 0xE000 && c <= 0xF8FF || c == 0x200E || c == 0x200F || c >= 0x2028 && c <= 0x202E || c == utf8.RuneError {
			return -1
		}
		return c
	}, s))
}

func (s *server) routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("POST /api/login", s.login)
	m.HandleFunc("POST /api/logout", s.logout)
	for route, h := range map[string]handler{
		"GET /api/me": s.me, "GET /ws/events": s.events, "GET /api/chat": s.getChat, "POST /api/chat": s.postChat,
		"GET /api/status": s.getStatus, "GET /api/status/history": s.getStatusHistory, "GET /api/status/export": s.getStatusExport,
		"GET /api/history": s.getHistory, "GET /api/audit": s.getAudit, "GET /api/log": s.getLog,
		"GET /api/service": s.getService, "POST /api/service": s.postService, "POST /api/console": s.postConsole,
		"POST /api/action": s.postAction, "GET /api/bans": s.getBans, "POST /api/connect": s.postConnect,
		"GET /api/settings": s.getSettings, "POST /api/settings": s.postSetting, "GET /api/secret": s.getSecret, "GET /api/terrain": s.getTerrain, "GET /api/terrain/state": s.getTerrainState, "POST /api/terrain": s.postTerrain, "POST /api/secret": s.postSecret,
		"GET /api/saves": s.getSaves, "POST /api/saves": s.postSave, "GET /api/saves/file": s.downloadSave, "PUT /api/saves/file": s.uploadSave,
		"GET /api/editor": s.getEditor, "POST /api/editor": s.postEditor, "GET /api/cheats": s.getCheats, "POST /api/cheats": s.postCheat, "GET /api/factory": s.getFactory, "POST /api/factory": s.postFactory, "GET /api/world": s.getWorld, "GET /api/map": s.getMap, "GET /api/scene": s.getScene,
		"GET /api/live": s.getLive, "GET /api/map/picture": s.getMapPicture, "PUT /api/map/picture": s.putMapPicture, "POST /api/map/picture": s.dropMapPicture,
		"GET /api/blueprints": s.getBlueprints, "POST /api/blueprints": s.postBlueprint, "GET /api/blueprints/file": s.downloadBlueprint, "PUT /api/blueprints/file": s.uploadBlueprint,
		"GET /api/mods": s.getMods, "POST /api/mods": s.postMods, "GET /api/mods/catalogue": s.getModCatalogue, "GET /api/mods/one": s.getMod, "GET /api/mods/live": s.getLiveReason, "GET /api/mods/information": s.getCatalogueState, "POST /api/mods/information": s.postCatalogueState,
		"PUT /api/mods/file": s.uploadMod, "GET /api/mods/picture": s.getModPicture, "GET /api/icons": s.getIcons, "GET /api/icons/file": s.getIcon, "GET /api/models": s.getModels, "GET /api/models/file": s.getModel, "GET /api/land": s.getLand, "GET /api/land/file": s.getLandFile, "GET /api/mods/settings": s.getModSettings, "GET /api/mods/list": s.getModList,
		"GET /api/messages": s.getMessages, "POST /api/messages": s.postMessages, "GET /api/rules": s.getRules, "POST /api/rules": s.postRules,
		"GET /api/players": s.getHistoryPlayers, "GET /api/players/one": s.getHistoryPlayer, "GET /api/players/search": s.getHistorySearch,
		"GET /api/players/record": s.getHistoryRecord, "GET /api/players/around": s.getHistoryAround, "GET /api/players/file": s.getHistoryFile,
		"POST /api/players": s.postHistory, "POST /api/players/role": s.postRole, "POST /api/players/kind": s.postRoleKind, "POST /api/players/powers": s.postPowers, "POST /api/players/link": s.postLink, "POST /api/players/tag": s.postBadges,
		"GET /api/admins": s.getAdmins, "POST /api/admins": s.postAdmin, "POST /api/profile": s.postProfile,
		"GET /api/update": s.getUpdate, "POST /api/update": s.postUpdate,
		"GET /api/backups": s.getBackups, "POST /api/backups": s.postBackups, "POST /api/backups/upload": s.uploadBackup, "GET /api/backups/file": s.downloadBackup,
	} {
		m.HandleFunc(route, s.auth(h))
	}
	files := http.FileServer(http.Dir(s.cfg.WebDir))
	m.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		m.ServeHTTP(w, r)
	})
}

/* ---- chat ---- */

func (s *server) recordChat(m ChatMessage) {
	if m.client != 0 && m.Kind == "chat" && s.chatCommand(m) {
		return
	}
	if m.Kind == "leave" { // the game sees only a lost connection
		for _, c := range s.blocks.list(true) {
			if c.Name == m.Author && time.Since(c.Created) < 3*time.Minute {
				m.Text = "kicked"
			}
		}
	}
	s.history.line(&m)
	if err := s.db.addChat(&m); err != nil {
		log.Printf("chat history: %v", err)
	}
	m.Tag = s.tagOf(s.db.visitor(m.visit))
	s.hub.broadcast("chat", m)
	s.messages.chat(m)
	s.rules.chat(m)
}

func (s *server) postChat(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct{ Text string }
	if !readJSON(w, r, &in) {
		return
	}
	in.Text = cleanText(in.Text)
	if in.Text == "" || len(in.Text) > 800 {
		fail(w, http.StatusBadRequest, "bad_text")
		return
	}
	if err := s.game.say(r.Context(), a.Name, in.Text, colour{1, 0.6, 0.2}); err != nil {
		oops(w, err)
		return
	}
	s.recordChat(ChatMessage{Kind: "admin", Author: a.Name, Text: in.Text})
	reply(w, ok)
}

/* ---- the game server ---- */

// postConnect gives this program the rights of an administrator of the game.
func (s *server) postConnect(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct{ Action, Name, Password, Repeat, Token string }
	if !readJSON(w, r, &in) {
		return
	}
	var err error
	switch in.Action {
	case "claim":
		in.Name = cleanText(in.Name)
		if in.Name == "" || len(in.Name) > 64 {
			fail(w, http.StatusBadRequest, "bad_name")
			return
		}
		if in.Password != in.Repeat {
			fail(w, http.StatusBadRequest, "passwords_differ")
			return
		}
		if len(in.Password) < 4 {
			fail(w, http.StatusBadRequest, "game_password_short")
			return
		}
		if err = s.game.claim(r.Context(), in.Name, in.Password); err == nil {
			s.db.setOption("server_name", in.Name)
			s.game.setName(in.Name)
			s.remember("admin", in.Password)
		}
	case "password":
		if err = s.game.signIn(r.Context(), in.Password); err == nil {
			s.remember("admin", in.Password)
		}
	case "token":
		err = s.game.useToken(r.Context(), strings.TrimSpace(in.Token))
	default:
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if err != nil {
		oops(w, err)
		return
	}
	s.log(a, "connect", "%s", in.Action)
	reply(w, ok)
}

func (g *Game) setName(n string) { g.mu.Lock(); g.info.Server = n; g.mu.Unlock(); g.hub.markState() }

func (s *server) getLog(w http.ResponseWriter, r *http.Request, _ *Admin) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "journalctl", "-u", s.cfg.Service, "-n", "600", "--no-pager", "-o", "short-iso").Output()
	if err != nil {
		oops(w, fmt.Errorf("journalctl: %w", err))
		return
	}
	reply(w, map[string]string{"text": hideSecrets(string(b))})
}

var secretArg = regexp.MustCompile(`(?i)((?:password|secret|\bpass|EntryTicket|EncryptionToken|ClientIdentity|authentication_?token|APIToken)\w*["' =:]+)[^\s&?"]+`)

func hideSecrets(s string) string {
	return tokenForm.ReplaceAllString(secretArg.ReplaceAllString(s, "${1}…"), "…")
}

func (s *server) systemctl(ctx context.Context, verb string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Minute)
	defer cancel()
	b, err := exec.CommandContext(ctx, "systemctl", "--no-ask-password", verb, s.cfg.Service).CombinedOutput()
	if err != nil {
		return updateFail("service_failed", errors.New(strings.TrimSpace(string(b))))
	}
	return nil
}

// restartGame stops, starts or restarts the game. The running game is saved first, because the
// server does not save by itself when it ends. Waiting changes of files are written in between.
func (s *server) restartGame(ctx context.Context, verb string) error {
	if verb != "start" {
		s.messages.beforeStop(ctx)
		if g := s.game.snapshot().Game; g.Connected && g.Running {
			if _, err := s.saveAs(ctx, beforeStop); err != nil {
				return fmt.Errorf("%w: %w", codeError("stop_unsaved"), err)
			}
		}
		if err := s.systemctl(ctx, "stop"); err != nil {
			return err
		}
	}
	logErr("settings", s.writePending())
	logErr("mods", s.mods.writePending())
	if verb == "stop" {
		return nil
	}
	return s.systemctl(ctx, "start")
}

func (s *server) postService(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		Action string
		Force  bool
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Action != "start" && in.Action != "stop" && in.Action != "restart" {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if s.gameUpdates.status("").running() {
		fail(w, http.StatusConflict, "update_busy")
		return
	}
	s.log(a, "service", "%s", in.Action)
	var err error
	if in.Force && in.Action != "start" {
		err = s.systemctl(r.Context(), in.Action)
	} else {
		err = s.restartGame(r.Context(), in.Action)
	}
	if err != nil {
		if errors.Is(err, codeError("stop_unsaved")) {
			fail(w, http.StatusConflict, "stop_unsaved")
			return
		}
		oops(w, err)
		return
	}
	reply(w, ok)
}

func (s *server) postConsole(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct{ Command string }
	if !readJSON(w, r, &in) {
		return
	}
	in.Command = cleanText(in.Command)
	if in.Command == "" || len(in.Command) > 450 {
		fail(w, http.StatusBadRequest, "bad_text")
		return
	}
	s.log(a, "console", "%s", hideSecrets(in.Command))
	out, err := s.game.command(r.Context(), in.Command)
	if err != nil {
		oops(w, err)
		return
	}
	reply(w, map[string]any{"lines": out})
}

func (s *server) postAction(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		Action string
		Client uint32
		Key    string
		Text   string
		Value  string
		Rule   string
		Days   int
	}
	if !readJSON(w, r, &in) {
		return
	}
	reason := cleanText(in.Text)
	if len(reason) > 200 || in.Days < 0 && !(in.Days == -1 && in.Action == "ban_change") || in.Days > 3650 || in.Rule != "" && ruleDefOf(in.Rule) == nil {
		fail(w, http.StatusBadRequest, "bad_text")
		return
	}
	var who Client
	for _, c := range s.game.snapshot().Clients {
		if c.ID == in.Client {
			who = c
		}
	}
	length := time.Duration(in.Days) * 24 * time.Hour
	var err error
	switch in.Action {
	case "kick", "ban":
		if who.ID == 0 {
			fail(w, http.StatusNotFound, "no_player")
			return
		}
		kind := "banned"
		if in.Action == "kick" {
			kind, length = "kicked", kickLength
		}
		if in.Action == "kick" {
			in.Rule = ""
		}
		err = s.keepOut(r.Context(), who, kind, reason, in.Rule, length)
		s.log(a, in.Action, "%s %s", who.Name, reason)
	case "ban_address": // somebody who is not here now
		ip, e := netip.ParseAddr(strings.TrimSpace(in.Value))
		if e != nil {
			fail(w, http.StatusBadRequest, "ban_address")
			return
		}
		b := block{IP: ip.String(), Reason: reason, Rule: in.Rule}
		if in.Key != "" && in.Key != noKey && validKey(in.Key) {
			b.Key, b.Name = in.Key, s.db.playerName(in.Key)
		}
		err = s.blocks.add(r.Context(), b, length)
		s.log(a, "ban_address", "%s %s", ip, reason)
	case "ban_change":
		id, _ := strconv.ParseInt(in.Value, 10, 64)
		var name string
		name, err = s.blocks.change(r.Context(), id, reason, in.Rule, in.Days)
		if err == nil {
			s.log(a, "ban_change", "%s", strings.TrimSpace(name+" "+in.Rule+" "+reason))
			s.hub.broadcast("history", nil)
		}
	case "unban":
		id, _ := strconv.ParseInt(in.Value, 10, 64)
		name, key := "", ""
		for _, b := range s.blocks.list(true) {
			if b.ID == id { // with one address free the player would only be blocked again
				key = b.Key
			}
		}
		err = s.blocks.remove(func(b *block) bool {
			if b.ID == id {
				name = b.Name + " " + b.IP
			}
			return b.ID == id || key != "" && b.Key == key
		})
		s.log(a, "unban", "%s", strings.TrimSpace(name))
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

func (s *server) getHistory(w http.ResponseWriter, r *http.Request, _ *Admin) {
	h, _ := strconv.Atoi(r.URL.Query().Get("hours"))
	if h < 1 || h > 24*90 {
		h = 24
	}
	v, err := s.db.history(s.game.snapshot().Game.Session, h)
	if err != nil {
		oops(w, err)
		return
	}
	reply(w, v)
}

/* ---- common ---- */

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, code string) { failDetail(w, status, code, "") }

func failDetail(w http.ResponseWriter, status int, code, detail string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": code, "detail": detail})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if !sameOrigin(r) {
		fail(w, http.StatusForbidden, "bad_origin")
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "bad_request")
		return false
	}
	return true
}

func (s *server) me(w http.ResponseWriter, r *http.Request, a *Admin) {
	reply(w, map[string]any{"name": a.Name, "lang": a.Lang, "version": version})
}

func (s *server) log(a *Admin, action, format string, v ...any) {
	if err := s.db.addAudit(a.Name, action, fmt.Sprintf(format, v...)); err != nil {
		log.Printf("audit: %v", err)
	}
}

func (s *server) getChat(w http.ResponseWriter, r *http.Request, _ *Admin) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	v, err := s.db.chat(before, 100)
	if err != nil {
		oops(w, err)
		return
	}
	tags := map[int64]string{0: ""}
	for i := range v {
		tag, known := tags[v[i].visit]
		if !known {
			tag = s.tagOf(s.db.visitor(v[i].visit))
			tags[v[i].visit] = tag
		}
		v[i].Tag = tag
	}
	reply(w, v)
}

func (s *server) getAudit(w http.ResponseWriter, r *http.Request, _ *Admin) {
	v, err := s.db.audit(300)
	if err != nil {
		oops(w, err)
		return
	}
	reply(w, v)
}

func (s *server) getService(w http.ResponseWriter, r *http.Request, _ *Admin) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "systemctl", "show", s.cfg.Service, "--timestamp=unix",
		"-p", "ActiveState,SubState,ActiveEnterTimestamp,MemoryCurrent,CPUUsageNSec").Output()
	if err != nil {
		oops(w, fmt.Errorf("systemctl: %w", err))
		return
	}
	out := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			out[k] = strings.TrimPrefix(v, "@")
		}
	}
	reply(w, out)
}

func writeFile(to string, in io.Reader) error {
	f, err := os.CreateTemp(filepath.Dir(to), ".factoryadmin-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := io.Copy(f, in); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), to)
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	return writeFile(to, in)
}

func (s *server) getAdmins(w http.ResponseWriter, r *http.Request, _ *Admin) {
	v, err := s.db.admins()
	if err != nil {
		oops(w, err)
		return
	}
	reply(w, v)
}

func (s *server) postAdmin(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		Action, Name, Password, Repeat string
		ID                             int64
	}
	if !readJSON(w, r, &in) {
		return
	}
	switch in.Action {
	case "create":
		if !adminName.MatchString(in.Name) {
			fail(w, http.StatusBadRequest, "bad_admin_name")
			return
		}
		if in.Password != in.Repeat {
			fail(w, http.StatusBadRequest, "passwords_differ")
			return
		}
		if err := validPassword(in.Password); err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		if _, err := s.db.db.Exec(`INSERT INTO admins (name,password,created) VALUES (?,?,?)`, in.Name, hashPassword(in.Password), time.Now().UTC()); err != nil {
			fail(w, http.StatusConflict, "admin_exists")
			return
		}
		s.log(a, "create_admin", "%s", in.Name)
	case "delete":
		if in.ID == a.ID {
			fail(w, http.StatusBadRequest, "delete_self")
			return
		}
		var name string
		s.db.db.QueryRow(`SELECT name FROM admins WHERE id=?`, in.ID).Scan(&name)
		if _, err := s.db.db.Exec(`DELETE FROM admins WHERE id=?`, in.ID); err != nil {
			oops(w, err)
			return
		}
		s.log(a, "delete_admin", "%s", name)
	default:
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	reply(w, map[string]bool{"ok": true})
}

func (s *server) postProfile(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct{ Lang, Old, New, Repeat string }
	if !readJSON(w, r, &in) {
		return
	}
	if in.Lang == "en" || in.Lang == "cs" {
		if _, err := s.db.db.Exec(`UPDATE admins SET lang=? WHERE id=?`, in.Lang, a.ID); err != nil {
			oops(w, err)
			return
		}
	}
	if in.New != "" {
		if in.New != in.Repeat {
			fail(w, http.StatusBadRequest, "passwords_differ")
			return
		}
		key := "pw:" + strconv.FormatInt(a.ID, 10)
		if s.limit.blocked(key) {
			fail(w, http.StatusTooManyRequests, "too_many_attempts")
			return
		}
		var hash string
		if err := s.db.db.QueryRow(`SELECT password FROM admins WHERE id=?`, a.ID).Scan(&hash); err != nil {
			oops(w, err)
			return
		}
		if !checkPassword(hash, in.Old) {
			s.limit.fail(key)
			fail(w, http.StatusBadRequest, "bad_old_password")
			return
		}
		if err := validPassword(in.New); err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		if _, err := s.db.db.Exec(`UPDATE admins SET password=? WHERE id=?`, hashPassword(in.New), a.ID); err != nil {
			oops(w, err)
			return
		}
		s.db.db.Exec(`DELETE FROM sessions WHERE admin_id=? AND token<>?`, a.ID, sessionToken(r))
		s.log(a, "change_password", "")
	}
	reply(w, map[string]bool{"ok": true})
}
