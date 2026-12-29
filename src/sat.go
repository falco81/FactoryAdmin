package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// The connection to the game server. It has three sources:
//
//	the HTTPS API of the dedicated server: state, saves, options, console commands
//	the log of the game: who connects and leaves, with addresses and accounts
//	the mod Ficsit Remote Monitoring, when it is installed: chat, places of players, live figures
//
// The certificate of the API is made by the game itself and the connection never leaves this computer.

// GameInfo is the state of the server for the browser.
type GameInfo struct {
	Connected bool    `json:"connected"`
	Missing   bool    `json:"missing"`   // no game is installed yet
	Reachable bool    `json:"reachable"` // the API answers, but the token may be missing
	Claimed   bool    `json:"claimed"`
	Token     bool    `json:"token"`
	Error     string  `json:"error,omitempty"`
	Server    string  `json:"server"`
	Version   string  `json:"version"`
	Running   bool    `json:"running"` // a session is loaded
	Session   string  `json:"session"`
	AutoLoad  string  `json:"autoLoad"`
	Paused    bool    `json:"paused"`
	Players   int     `json:"players"`
	Limit     int     `json:"limit"`
	Tier      int     `json:"tier"`
	Schematic string  `json:"schematic"`
	Phase     string  `json:"phase"`
	Duration  int     `json:"duration"` // seconds played in this session
	Tick      float64 `json:"tick"`
	Script    bool    `json:"script"`  // live data and chat work
	LiveMod   string  `json:"liveMod"` // if they do not: restart or silent when the mod is installed
	Editor    bool    `json:"editor"`  // the own mod answers
	Loads     int     `json:"loads"`
	Loading   string  `json:"loading"` // the save or new game being loaded, the API is silent meanwhile
}

// Client is a connected player.
type Client struct {
	ID      uint32    `json:"id"`
	Name    string    `json:"name"`
	IP      string    `json:"ip"`
	Key     string    `json:"key"`
	Account string    `json:"account"`
	Since   time.Time `json:"since"`
	Placed  bool      `json:"placed"`
	X       float64   `json:"x"`
	Y       float64   `json:"y"`
	Z       float64   `json:"z"`
	HP      float64   `json:"hp"`
	Dead    bool      `json:"dead"`
	Speed   float64   `json:"speed"`
	Tag     string    `json:"tag"` // of the role
}

// Snapshot is everything the browser gets with every change.
type Snapshot struct {
	Game    GameInfo `json:"game"`
	Clients []Client `json:"clients"`
}

var errOffline = errors.New("the game server is not connected")

// apiError is a refusal of the game with its own code.
type apiError struct{ code, message string }

func (e *apiError) Error() string { return strings.TrimSpace(e.code + " " + e.message) }

type Game struct {
	cfg *Config
	hub *Hub
	web *http.Client

	mu       sync.RWMutex
	info     GameInfo
	clients  []Client
	links    map[string]string // accounts that belong to another player
	nextID   uint32
	token    string
	frmAuth  string
	frmPort  string
	frmByWeb bool   // the port of the game does not know the mod, its web server does
	frmLast  string // why live data do not work
	liveMod  func() string
	editor   func(context.Context) bool
	tagOf    func(key string) string
	loading  loading
	sent     []string // own messages that come back in the chat of the game
	lastMsg  float64

	onChat   func(ChatMessage)
	onClient func(Client)
	onReady  func()
	onLeave  func(Client, string)
}

func newGame(cfg *Config, hub *Hub) *Game {
	return &Game{cfg: cfg, hub: hub, nextID: 1, clients: []Client{}, web: &http.Client{
		Timeout: 60 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // loopback only, see loadConfig
			DialContext:     (&net.Dialer{Timeout: 3 * time.Second}).DialContext, MaxIdleConns: 4, IdleConnTimeout: 30 * time.Second,
		}}}
}

func (g *Game) snapshot() Snapshot {
	g.mu.RLock()
	s := Snapshot{g.info, slices.Clone(g.clients)}
	g.mu.RUnlock()
	if g.tagOf != nil {
		for i := range s.Clients {
			s.Clients[i].Tag = g.tagOf(s.Clients[i].Key)
		}
	}
	return s
}

func (g *Game) connected() bool { g.mu.RLock(); defer g.mu.RUnlock(); return g.info.Connected }

/* ---- the token ---- */

func (g *Game) tokenFile() string { return filepath.Join(backupState, "api.token") }

func (g *Game) loadToken() {
	b, _ := os.ReadFile(g.tokenFile())
	g.mu.Lock()
	g.token = strings.TrimSpace(string(b))
	g.mu.Unlock()
}

func (g *Game) setToken(t string) error {
	if err := writeFile(g.tokenFile(), strings.NewReader(t+"\n")); err != nil {
		return err
	}
	g.mu.Lock()
	g.token = t
	g.mu.Unlock()
	return nil
}

/* ---- calls ---- */

func (g *Game) request(ctx context.Context, contentType string, body io.Reader, auth bool, frm ...string) (*http.Response, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+g.cfg.GameAddr+"/api/v1", body)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", contentType)
	g.mu.RLock()
	token := g.token
	g.mu.RUnlock()
	if auth && token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if len(frm) > 0 {
		r.Header[frmHeader] = frm[:1]
	}
	res, err := g.web.Do(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errOffline, err)
	}
	return res, nil
}

func decodeAnswer(res *http.Response, out any) error {
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return fmt.Errorf("%w: %v", errOffline, err)
	}
	var e struct {
		ErrorCode    string `json:"errorCode"`
		ErrorMessage string `json:"errorMessage"`
	}
	if len(b) > 0 && b[0] == '{' {
		json.Unmarshal(b, &e)
	}
	if e.ErrorCode != "" {
		return &apiError{e.ErrorCode, e.ErrorMessage}
	}
	if res.StatusCode >= 400 {
		return &apiError{"http_" + fmt.Sprint(res.StatusCode), ""}
	}
	if out == nil || len(b) == 0 {
		return nil
	}
	return json.Unmarshal(b, out)
}

// call runs a function of the server API.
func (g *Game) call(ctx context.Context, function string, data, out any) error {
	in := map[string]any{"function": function}
	if data != nil {
		in["data"] = data
	}
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	login := function == "PasswordLogin" || function == "PasswordlessLogin" || function == "HealthCheck"
	res, err := g.request(ctx, "application/json", bytes.NewReader(b), !login)
	if err != nil {
		return err
	}
	wrap := struct {
		Data json.RawMessage `json:"data"`
	}{}
	if err := decodeAnswer(res, &wrap); err != nil || out == nil || len(wrap.Data) == 0 {
		return err
	}
	return json.Unmarshal(wrap.Data, out)
}

// frm asks Ficsit Remote Monitoring through the same address.
func (g *Game) frm(ctx context.Context, endpoint string, data, out any) error {
	in := map[string]any{"function": "frm", "endpoint": endpoint}
	if data != nil {
		in["data"] = data
	}
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	g.mu.RLock()
	key := g.frmAuth
	g.mu.RUnlock()
	ask := func(header ...string) error {
		res, err := g.request(ctx, "application/json", bytes.NewReader(b), true, header...)
		if err != nil {
			return err
		}
		return decodeAnswer(res, out)
	}
	g.mu.RLock()
	web := g.frmByWeb
	g.mu.RUnlock()
	if web {
		if err = g.frmWeb(ctx, endpoint, key, data, out); !errors.Is(err, errNoWeb) {
			return webRefusal(err)
		}
		g.useWeb(false)
	}
	if data == nil || key == "" { // reading is open to everybody
		err = ask()
	} else {
		err = ask(key)
	}
	if refused(err) && data != nil {
		// Changes need the token. Version 1.5.6 of the mod never tells it to the part behind the port of
		// the game, which then compares the header with an empty text.
		if err = ask(""); err == nil {
			return nil
		}
	}
	if !refused(err) && !unknownFunction(err) {
		return err
	}
	second := g.frmWeb(ctx, endpoint, key, data, out)
	if !errors.Is(second, errNoWeb) {
		if unknownFunction(err) { // the game does not know the mod, so do not ask it every time
			g.useWeb(true)
		}
		return webRefusal(second)
	}
	if data != nil {
		return codeError("live_locked")
	}
	return fmt.Errorf("%w; %w", err, second)
}

func (g *Game) useWeb(on bool) {
	g.mu.Lock()
	g.frmByWeb = on
	g.mu.Unlock()
}

// unknownFunction tells that the mod has not added its function to the port of the game.
func unknownFunction(err error) bool {
	var a *apiError
	return errors.As(err, &a) && (a.code == "bad_function" || strings.Contains(a.code, "function_not_found") || a.code == "unknown_function")
}

func webRefusal(err error) error {
	if refused(err) {
		return codeError("live_locked")
	}
	return err
}

var errNoWeb = errors.New("the web server of the mod does not run")

const frmHeader = "X-FRM-Authorization"

func refused(err error) bool {
	var a *apiError
	return errors.As(err, &a) && (a.code == "unauthorized" || a.code == "http_401")
}

// frmWeb asks the web server of the mod, which is there only when it is switched on in its settings.
func (g *Game) frmWeb(ctx context.Context, endpoint, key string, data, out any) error {
	method, body := http.MethodGet, io.Reader(nil)
	if data != nil {
		b, err := json.Marshal(data)
		if err != nil {
			return err
		}
		method, body = http.MethodPost, bytes.NewReader(b)
	}
	g.mu.RLock()
	port := cmp.Or(g.frmPort, "8080")
	g.mu.RUnlock()
	host, _, err := net.SplitHostPort(g.cfg.GameAddr)
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, method, "http://"+net.JoinHostPort(host, port)+"/"+endpoint, body)
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	if key != "" {
		r.Header[frmHeader] = []string{key}
	}
	res, err := g.web.Do(r)
	if err != nil {
		var dial *net.OpError
		if errors.As(err, &dial) && dial.Op == "dial" {
			return fmt.Errorf("%w (port %s)", errNoWeb, port)
		}
		return fmt.Errorf("%w: %w", errOffline, err)
	}
	return decodeAnswer(res, out)
}

var errNoLive = codeError("live_off")

// live is frm for pages that need the mod.
func (g *Game) live(ctx context.Context, endpoint string, data, out any) error {
	if !g.snapshot().Game.Script {
		return errNoLive
	}
	return g.frm(ctx, endpoint, data, out)
}

// command runs a console command and returns its lines.
func (g *Game) command(ctx context.Context, line string) ([]string, error) {
	var out struct {
		CommandResult string `json:"commandResult"`
		ReturnValue   *bool  `json:"returnValue"`
	}
	if err := g.call(ctx, "RunCommand", map[string]string{"command": line}, &out); err != nil {
		return nil, err
	}
	t := strings.TrimRight(out.CommandResult, "\r\n")
	if t == "" {
		return []string{}, nil
	}
	return strings.Split(strings.ReplaceAll(t, "\r", ""), "\n"), nil
}

// upload sends a saved game to the server through its API.
func (g *Game) upload(ctx context.Context, name string, file []byte, load bool) error {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part := func(field, file, kind string, b []byte) error {
		h := textproto.MIMEHeader{}
		d := fmt.Sprintf(`form-data; name="%s"`, field)
		if file != "" {
			d += `; filename="save.sav"`
		}
		h.Set("Content-Disposition", d)
		h.Set("Content-Type", kind)
		p, err := w.CreatePart(h)
		if err == nil {
			_, err = p.Write(b)
		}
		return err
	}
	j, _ := json.Marshal(map[string]any{"function": "UploadSaveGame", "data": map[string]any{"saveName": name, "loadSaveGame": load, "enableAdvancedGameSettings": false}})
	if err := errors.Join(part("_charset_", "", "text/plain", []byte("utf-8")), part("data", "", "application/json", j), part("saveGameFile", name, "application/octet-stream", file), w.Close()); err != nil {
		return err
	}
	res, err := g.request(ctx, w.FormDataContentType(), &body, true)
	if err != nil {
		return err
	}
	return decodeAnswer(res, nil)
}

/* ---- signing in to the game ---- */

type loginAnswer struct {
	Token string `json:"authenticationToken"` // the letter case differs between versions, Go does not mind
}

// claim takes over a new server which has no administrator yet.
func (g *Game) claim(ctx context.Context, name, password string) error {
	var a loginAnswer
	if err := g.call(ctx, "PasswordlessLogin", map[string]string{"minimumPrivilegeLevel": "InitialAdmin"}, &a); err != nil {
		return err
	}
	g.mu.Lock()
	g.token = a.Token
	g.mu.Unlock()
	var b loginAnswer
	if err := g.call(ctx, "ClaimServer", map[string]string{"serverName": name, "adminPassword": password}, &b); err != nil {
		g.loadToken()
		return err
	}
	return g.permanent(ctx, b.Token)
}

// signIn changes the administrator password into a token that does not end.
func (g *Game) signIn(ctx context.Context, password string) error {
	var a loginAnswer
	if err := g.call(ctx, "PasswordLogin", map[string]string{"minimumPrivilegeLevel": "Administrator", "password": password}, &a); err != nil {
		return err
	}
	return g.permanent(ctx, a.Token)
}

var tokenForm = regexp.MustCompile(`[A-Za-z0-9+/=_-]{16,}\.[A-Fa-f0-9]{32,}`)

func (g *Game) permanent(ctx context.Context, token string) error {
	if token == "" {
		return &apiError{"no_token", ""}
	}
	g.mu.Lock()
	g.token = token
	g.mu.Unlock()
	lines, err := g.command(ctx, "server.GenerateAPIToken")
	if err != nil {
		g.loadToken()
		return err
	}
	if t := tokenForm.FindString(strings.Join(lines, " ")); t != "" {
		token = t
	}
	if err := g.setToken(token); err != nil {
		return err
	}
	g.poll(ctx)
	return nil
}

// useToken takes a token that was made in the console of the game.
func (g *Game) useToken(ctx context.Context, token string) error {
	g.mu.Lock()
	g.token = token
	g.mu.Unlock()
	if err := g.call(ctx, "VerifyAuthenticationToken", nil, nil); err != nil {
		g.loadToken()
		return err
	}
	if err := g.setToken(token); err != nil {
		return err
	}
	g.poll(ctx)
	return nil
}

/* ---- state ---- */

type serverState struct {
	ServerGameState struct {
		ActiveSessionName   string  `json:"activeSessionName"`
		NumConnectedPlayers int     `json:"numConnectedPlayers"`
		PlayerLimit         int     `json:"playerLimit"`
		TechTier            int     `json:"techTier"`
		ActiveSchematic     string  `json:"activeSchematic"`
		GamePhase           string  `json:"gamePhase"`
		IsGameRunning       bool    `json:"isGameRunning"`
		TotalGameDuration   int     `json:"totalGameDuration"`
		IsGamePaused        bool    `json:"isGamePaused"`
		AverageTickRate     float64 `json:"averageTickRate"`
		AutoLoadSessionName string  `json:"autoLoadSessionName"`
	} `json:"serverGameState"`
}

func gameMissing(c *Config) bool { return !isFile(filepath.Join(c.GameDir, "FactoryServer.sh")) }

func isFile(p string) bool { fi, err := os.Stat(p); return err == nil && fi.Mode().IsRegular() }

// loading follows a load that was started here. The game answers nothing while it loads, which is
// not a lost connection.
type loading struct {
	began, asked time.Time // asked is when the game accepted the load, zero until then
	silent       bool      // the game has stopped answering since
}

const (
	loadingMax   = 5 * time.Minute  // afterwards the silence is reported as an error
	loadingQuick = 15 * time.Second // a game that still answers after this time has finished
)

// load runs a call that makes the game load something and shows it until the game answers again.
func (g *Game) load(name string, call func() error) error {
	g.mu.Lock()
	g.loading, g.info.Loading = loading{began: time.Now()}, name
	g.mu.Unlock()
	g.hub.markState()
	err := call()
	g.mu.Lock()
	if err == nil || errors.Is(err, context.DeadlineExceeded) {
		g.loading.asked = time.Now()
	} else {
		g.info.Loading = ""
	}
	g.mu.Unlock()
	g.hub.markState()
	return err
}

// loaded updates the state of a load with the result of a poll. The caller holds the lock.
func (g *Game) loaded(n *GameInfo, started, now time.Time) {
	n.Loading = g.info.Loading
	if n.Loading == "" {
		return
	}
	l := &g.loading
	if !n.Reachable || started.After(l.began) && now.Sub(started) > 2*time.Second {
		l.silent = true
	}
	switch {
	case now.Sub(l.began) > loadingMax:
		n.Loading = ""
	case !n.Connected || l.asked.IsZero() || started.Before(l.asked):
	case l.silent && n.Running || now.Sub(l.asked) > loadingQuick:
		n.Loading = ""
	}
}

func (g *Game) poll(ctx context.Context) {
	started := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	g.mu.RLock()
	old, token := g.info, g.token
	g.mu.RUnlock()
	n := old
	n.Missing, n.Error, n.Connected, n.Reachable, n.Token = gameMissing(g.cfg), "", false, false, token != ""
	if err := g.call(ctx, "HealthCheck", map[string]string{"clientCustomData": ""}, nil); err != nil {
		if !n.Missing {
			n.Error = strings.TrimPrefix(err.Error(), errOffline.Error()+": ")
		}
	} else {
		n.Reachable = true
		var st serverState
		err := g.call(ctx, "QueryServerState", nil, &st)
		if err == nil && token != "" {
			s := st.ServerGameState
			n.Connected, n.Claimed = true, true
			n.Running, n.Session, n.AutoLoad, n.Paused = s.IsGameRunning, s.ActiveSessionName, s.AutoLoadSessionName, s.IsGamePaused
			n.Players, n.Limit, n.Tier, n.Schematic, n.Phase = s.NumConnectedPlayers, s.PlayerLimit, s.TechTier, shortName(s.ActiveSchematic), shortName(s.GamePhase)
			n.Tick = math.Round(s.AverageTickRate*100) / 100
			if n.Running && (n.Session != old.Session || !old.Running || s.TotalGameDuration+30 < old.Duration) {
				n.Loads++
			}
			n.Duration = s.TotalGameDuration
		} else {
			// Without a token only an unclaimed server lets anybody in as the first administrator.
			var a loginAnswer
			e := g.call(ctx, "PasswordlessLogin", map[string]string{"minimumPrivilegeLevel": "InitialAdmin"}, &a)
			n.Claimed = !(e == nil && a.Token != "")
			if token != "" && err != nil {
				n.Error = err.Error()
			}
		}
	}
	if n.Connected {
		n.Script, n.LiveMod = g.probe(ctx, old), ""
		n.Editor = n.Running && g.editor != nil && g.editor(ctx)
		if !n.Script && g.liveMod != nil {
			n.LiveMod = g.liveMod()
		}
	} else {
		n.Script, n.Editor, n.Paused, n.Players = false, false, false, 0
	}
	g.mu.Lock()
	n.Server, n.Version = g.info.Server, g.info.Version
	g.loaded(&n, started, time.Now())
	g.info = n
	g.mu.Unlock()
	if n != old {
		g.hub.markState()
	}
	if n.Connected && !old.Connected && g.onReady != nil {
		g.onReady()
	}
}

var (
	frmToken    = regexp.MustCompile(`(?i)"authentication_token"\s*:\s*"([^"]+)"`) // up to 1.4
	frmNewToken = regexp.MustCompile(`FicsitRemoteMonitoring\.Server\.uWS\.AuthenticationToken"?\s*,\s*"?([^",)\s]+)`)
	frmNewPort  = regexp.MustCompile(`FicsitRemoteMonitoring\.Server\.uWS\.Port"?\s*,\s*"?(\d{1,5})`)
)

// frmSettings reads the token and the port of the web server of the mod.
func (g *Game) frmSettings() {
	key, port := "", ""
	if b, err := os.ReadFile(filepath.Join(g.cfg.GameDir, "FactoryGame/Configs/FicsitRemoteMonitoring/WebServer.cfg")); err == nil {
		if m := frmToken.FindSubmatch(b); m != nil {
			key = string(m[1])
		}
	}
	if b, err := os.ReadFile(userSettings(g.cfg)); err == nil {
		if m := frmNewToken.FindSubmatch(b); m != nil {
			key = string(m[1])
		}
		if m := frmNewPort.FindSubmatch(b); m != nil {
			port = string(m[1])
		}
	}
	g.mu.Lock()
	g.frmAuth, g.frmPort = key, port
	g.mu.Unlock()
}

// frmTold keeps the last answer that was not usable. It tells whether it is a new one.
func (g *Game) frmTold(err error) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	was := g.frmLast
	g.frmLast = err.Error()
	return was != g.frmLast
}

// probe finds out whether Ficsit Remote Monitoring answers.
func (g *Game) probe(ctx context.Context, old GameInfo) bool {
	g.frmSettings()
	var players []struct {
		Name     string
		Online   bool
		Dead     bool
		PlayerHP float64
		Speed    float64
		Location struct{ X, Y, Z float64 } `json:"location"`
	}
	if err := g.frm(ctx, "getPlayer", nil, &players); err != nil {
		var no *apiError
		var syntax *json.SyntaxError
		var kind *json.UnmarshalTypeError
		switch {
		case errors.As(err, &syntax), errors.As(err, &kind): // it answers, only not as expected
			if g.frmTold(err) {
				log.Printf("live data: places of players cannot be read: %v", err)
			}
			return true
		case errors.As(err, &no), !old.Script:
			g.frmTold(err)
			return false
		}
		return true // a slow answer is not a missing mod
	}
	g.mu.Lock()
	changed := false
	for _, p := range players {
		if !p.Online || p.Name == "" {
			continue
		}
		i := slices.IndexFunc(g.clients, func(c Client) bool { return c.Name == p.Name })
		if i < 0 {
			continue
		}
		c := &g.clients[i]
		if c.X != p.Location.X || c.Y != p.Location.Y || c.HP != p.PlayerHP {
			changed = true
		}
		c.Placed, c.X, c.Y, c.Z, c.HP, c.Dead, c.Speed = true, p.Location.X, p.Location.Y, p.Location.Z, p.PlayerHP, p.Dead, p.Speed
	}
	g.mu.Unlock()
	if changed {
		g.hub.markState()
	}
	return true
}

func (g *Game) run(ctx context.Context) {
	g.loadToken()
	go g.followLog(ctx)
	go g.followChat(ctx)
	tick := time.NewTicker(4 * time.Second)
	defer tick.Stop()
	for {
		g.poll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

/* ---- chat ---- */

type frmChat struct {
	ServerTimeStamp float64
	Sender          string
	Type            string
	Message         string
}

func (g *Game) followChat(ctx context.Context) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	loads, first := -1, true
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		s := g.snapshot()
		if !s.Game.Script {
			first = true
			continue
		}
		if s.Game.Loads != loads {
			loads, first = s.Game.Loads, true
		}
		var list []frmChat
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := g.frm(c, "getChatMessages", nil, &list)
		cancel()
		if err != nil {
			continue
		}
		slices.SortStableFunc(list, func(a, b frmChat) int {
			if a.ServerTimeStamp < b.ServerTimeStamp {
				return -1
			}
			if a.ServerTimeStamp > b.ServerTimeStamp {
				return 1
			}
			return 0
		})
		g.chatSeen(list, first)
		first = false
	}
}

// chatSeen passes on what is new. After a start the old messages are only remembered.
func (g *Game) chatSeen(list []frmChat, first bool) {
	news := []ChatMessage{}
	g.mu.Lock()
	if first {
		g.lastMsg = -1
	}
	last := g.lastMsg
	for _, m := range list {
		if m.ServerTimeStamp <= last {
			continue
		}
		g.lastMsg = max(g.lastMsg, m.ServerTimeStamp)
		if first || m.Message == "" {
			continue
		}
		if i := slices.Index(g.sent, m.Message); i >= 0 {
			g.sent = slices.Delete(g.sent, i, i+1)
			continue
		}
		c := ChatMessage{Kind: "chat", Author: m.Sender, Text: m.Message}
		if m.Type != "Player" {
			continue // the game itself writes about joining and leaving, which the log already tells
		}
		for _, x := range g.clients {
			if x.Name == m.Sender {
				c.client = x.ID
			}
		}
		news = append(news, c)
	}
	g.mu.Unlock()
	for _, c := range news {
		if g.onChat != nil {
			g.onChat(c)
		}
	}
}

type colour struct{ R, G, B float64 }

// say writes into the chat of the game.
func (g *Game) say(ctx context.Context, sender, text string, c colour) error {
	if r := []rune(sender); len(r) > 32 {
		sender = string(r[:32])
	}
	g.mu.Lock()
	if g.sent = append(g.sent, text); len(g.sent) > 100 {
		g.sent = g.sent[len(g.sent)-100:]
	}
	g.mu.Unlock()
	var out json.RawMessage
	if err := g.live(ctx, "sendChatMessage", map[string]any{"message": text, "sender": sender, "color": map[string]float64{"r": c.R, "g": c.G, "b": c.B, "a": 1}}, &out); err != nil {
		return err
	}
	if bytes.Contains(bytes.ReplaceAll(out, []byte(" "), nil), []byte(`"IsSent":false`)) {
		return &apiError{"not_sent", ""}
	}
	return nil
}

/* ---- the log of the game ---- */

func (c *Config) logFile() string {
	return filepath.Join(c.GameDir, "FactoryGame/Saved/Logs/FactoryGame.log")
}

type joining struct {
	addr, account, name string
	client              uint32
	timeout             bool
}

// logReader follows connections of players in the log.
type logReader struct {
	g       *Game
	list    []*joining
	replay  bool
	version string
}

var (
	logAccepted = regexp.MustCompile(`LogNet: NotifyAcceptedConnection: .*RemoteAddr: ([^,\s]+),`)
	logLogin    = regexp.MustCompile(`LogNet: Login request: (.*?)\s*userId: (.*?) platform: (\S+)`)
	logJoinReq  = regexp.MustCompile(`LogNet: Join request: (\S.*)`)
	logJoined   = regexp.MustCompile(`LogNet: Join succeeded: (.+?)\s*$`)
	logClosed   = regexp.MustCompile(`LogNet: UNetConnection::Close: .*RemoteAddr: ([^,\s]+),`)
	logTimeout  = regexp.MustCompile(`(?i)timed out.*RemoteAddr: ([^,\s]+),`)
	logBuild    = regexp.MustCompile(`LogInit: Build: \S*?rel-main-([\d.]+)-CL-(\d+)`)
	logServer   = regexp.MustCompile(`(?i)LogServer: .*server name (?:is|set to|changed to)[: ]+'?([^']+)'?`)
	optionName  = regexp.MustCompile(`[?&]Name=([^?&]*)`)
	repData     = regexp.MustCompile(`RepData=\[([0-9A-Fa-f]+)\]`)
	plainID     = regexp.MustCompile(`^(Steam|Epic|EOS|NULL):([0-9A-Za-z|]{6,})`)
	logNoise    = regexp.MustCompile(`LogPluginManager|LogStringTable|LogCSLocTools|LogConfig|LogStreaming|LogUObjectHash|LogPakFile|LogIoDispatcher|LogAudio|LogRHI`)
)

// accountOf makes one steady name of an account from what the log tells about it.
func accountOf(id string) string {
	if m := repData.FindStringSubmatch(id); m != nil {
		b, err := hex.DecodeString(m[1])
		if err == nil && len(b) == 8 {
			n := uint64(0)
			for i := 7; i >= 0; i-- {
				n = n<<8 | uint64(b[i])
			}
			return fmt.Sprintf("Steam:%d", n)
		}
		if err == nil && len(b) >= 16 {
			return "Epic:" + strings.ToLower(m[1])
		}
	}
	if m := plainID.FindStringSubmatch(id); m != nil {
		return m[1] + ":" + m[2]
	}
	return ""
}

// playerKey is the mark under which a player is remembered.
func playerKey(account, name string) string {
	if account == "" {
		account = "name:" + strings.ToLower(name)
	}
	s := sha256.Sum256([]byte(account))
	return strings.ToUpper(hex.EncodeToString(s[:]))
}

func hostOnly(addr string) string {
	if h, _, err := net.SplitHostPort(addr); err == nil {
		addr = h
	}
	if ip := net.ParseIP(strings.Trim(addr, "[]")); ip != nil {
		return ip.String()
	}
	return addr
}

func (l *logReader) line(s string) {
	if !strings.Contains(s, "Log") {
		return
	}
	switch {
	case strings.Contains(s, "NotifyAcceptedConnection"):
		if m := logAccepted.FindStringSubmatch(s); m != nil {
			l.list = append(l.list, &joining{addr: m[1]})
		}
	case strings.Contains(s, "Login request:"):
		if m := logLogin.FindStringSubmatch(s); m != nil {
			for i := len(l.list) - 1; i >= 0; i-- {
				if j := l.list[i]; j.client == 0 && j.account == "" && j.name == "" {
					j.account, j.name = accountOf(m[2]), nameIn(m[1])
					if j.account == "" && j.name == "" {
						j.name = "?"
					}
					break
				}
			}
		}
	case strings.Contains(s, "Join request:"):
		if m := logJoinReq.FindStringSubmatch(s); m != nil {
			if n := nameIn(m[1]); n != "" {
				for i := len(l.list) - 1; i >= 0; i-- {
					if j := l.list[i]; j.client == 0 && (j.name == "" || j.name == "?") {
						j.name = n
						break
					}
				}
			}
		}
	case strings.Contains(s, "Join succeeded:"):
		if m := logJoined.FindStringSubmatch(s); m != nil {
			l.joined(m[1])
		}
	case strings.Contains(s, "UNetConnection::Close:"):
		if m := logClosed.FindStringSubmatch(s); m != nil {
			for i, j := range l.list {
				if j.addr == m[1] {
					l.list = slices.Delete(l.list, i, i+1)
					l.left(j)
					break
				}
			}
		}
	case strings.Contains(strings.ToLower(s), "timed out"):
		if m := logTimeout.FindStringSubmatch(s); m != nil {
			for _, j := range l.list {
				if j.addr == m[1] {
					j.timeout = true
				}
			}
		}
	case strings.Contains(s, "LogInit: Build:"):
		if m := logBuild.FindStringSubmatch(s); m != nil {
			l.g.mu.Lock()
			l.g.info.Version = m[1] + " (" + m[2] + ")"
			l.g.mu.Unlock()
		}
	}
	if !l.replay && !logNoise.MatchString(s) {
		l.g.hub.broadcast("console", map[string]string{"origin": "", "text": hideSecrets(s)})
	}
}

func nameIn(options string) string {
	m := optionName.FindStringSubmatch(options)
	if m == nil {
		return ""
	}
	return urlUnescape(m[1])
}

func (l *logReader) joined(name string) {
	var j *joining
	for _, x := range l.list {
		if x.client == 0 && (x.name == name || j == nil) {
			if j = x; x.name == name {
				break
			}
		}
	}
	if j == nil {
		j = &joining{}
		l.list = append(l.list, j)
	}
	j.name = name
	g := l.g
	g.mu.Lock()
	j.client = g.nextID
	g.nextID++
	c := Client{ID: j.client, Name: name, IP: hostOnly(j.addr), Account: j.account, Key: g.keyOf(j.account, name), Since: time.Now().UTC()}
	g.clients = append(g.clients, c)
	g.mu.Unlock()
	g.hub.markState()
	if !l.replay && g.onClient != nil {
		g.onClient(c)
	}
	if !l.replay && g.onChat != nil {
		g.onChat(ChatMessage{Kind: "join", Author: name, client: c.ID})
	}
}

func (l *logReader) left(j *joining) {
	if j.client == 0 {
		return
	}
	g, reason := l.g, "leaving"
	if j.timeout {
		reason = "timeout"
	}
	var c Client
	g.mu.Lock()
	for i, x := range g.clients {
		if x.ID == j.client {
			c = x
			g.clients = slices.Delete(g.clients, i, i+1)
			break
		}
	}
	g.mu.Unlock()
	g.hub.markState()
	if c.ID != 0 && !l.replay && g.onChat != nil {
		g.onChat(ChatMessage{Kind: "leave", Author: c.Name, Text: reason, client: c.ID})
	}
}

// followLog reads the log like tail -F. The game starts a new file with every start.
func (g *Game) followLog(ctx context.Context) {
	var f *os.File
	var l *logReader
	var rest []byte
	var read int64
	defer func() {
		if f != nil {
			f.Close()
		}
	}()
	buf := make([]byte, 256<<10)
	first := true
	for {
		p := g.cfg.logFile()
		fi, err := os.Stat(p)
		same := false
		if f != nil && err == nil {
			if have, e := f.Stat(); e == nil {
				same = os.SameFile(have, fi) && fi.Size() >= read
			}
		}
		if err == nil && !same {
			if f != nil {
				f.Close()
			}
			if f, err = os.Open(p); err == nil {
				if l != nil {
					for _, j := range l.list { // nobody survives a restart of the game
						l.left(j)
					}
				}
				g.mu.Lock()
				g.clients = []Client{}
				g.mu.Unlock()
				l, rest, read = &logReader{g: g, replay: first}, nil, 0
				first = false
			} else {
				f = nil
			}
		}
		for f != nil {
			n, err := f.Read(buf)
			read += int64(n)
			rest = append(rest, buf[:n]...)
			for {
				i := bytes.IndexByte(rest, '\n')
				if i < 0 {
					break
				}
				l.line(strings.TrimRight(string(rest[:i]), "\r"))
				rest = rest[i+1:]
			}
			if len(rest) > 1<<20 {
				rest = nil
			}
			if err != nil || n == 0 {
				break
			}
		}
		if l != nil && l.replay { // of those in the old part of the log only who is still here matters
			l.replay = false
			for _, c := range g.snapshot().Clients {
				if g.onClient != nil {
					g.onClient(c)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func logErr(what string, err error) {
	if err != nil {
		log.Printf("%s: %v", what, err)
	}
}
