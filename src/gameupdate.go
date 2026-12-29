package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Updates of the game from Steam. "factoryadmin game-update BRANCH" runs as the user of the game in
// a unit of its own: it saves the game, makes a backup, keeps a copy of the program, stops the
// game, lets SteamCMD update it and starts it again. When the new version does not answer, the
// copy comes back.

const (
	gameApp         = "1690800"
	gameUpdateState = "/var/lib/FactoryAdmin/game/update.json"
)

var branchForm = regexp.MustCompile(`^(public|experimental)$`)

// GameRelease is what Steam offers in one branch.
type GameRelease struct {
	Version string    `json:"version"` // the branch
	Build   int64     `json:"build"`
	Date    time.Time `json:"date"`
}

type installedGame struct {
	Build  int64  `json:"build"`
	Branch string `json:"branch"`
}

var vdfLine = regexp.MustCompile(`^\s*"([^"]*)"(?:\s+"([^"]*)")?\s*$`)

// parseVDF reads the text form of Steam into paths such as depots/branches/public/buildid.
func parseVDF(text string) map[string]string {
	out, path, last := map[string]string{}, []string{}, ""
	for _, l := range strings.Split(text, "\n") {
		switch t := strings.TrimSpace(l); t {
		case "{":
			path = append(path, last)
		case "}":
			if len(path) > 0 {
				path = path[:len(path)-1]
			}
		default:
			if m := vdfLine.FindStringSubmatch(l); m != nil {
				if m[2] == "" && !strings.HasSuffix(t, `""`) {
					last = m[1]
				} else {
					out[strings.Join(append(append([]string{}, path...), m[1]), "/")] = m[2]
				}
			}
		}
	}
	return out
}

func haveGame(c *Config) installedGame {
	b, err := os.ReadFile(filepath.Join(c.GameDir, "steamapps/appmanifest_"+gameApp+".acf"))
	if err != nil {
		return installedGame{Branch: "public"}
	}
	v := parseVDF(string(b))
	n, _ := strconv.ParseInt(v["AppState/buildid"], 10, 64)
	g := installedGame{Build: n, Branch: "public"}
	if k := v["AppState/UserConfig/BetaKey"]; k != "" {
		g.Branch = k
	}
	return g
}

func steamHome() string {
	h, _ := os.UserHomeDir()
	return h
}

func (c *Config) steam(ctx context.Context, args ...string) *exec.Cmd {
	x := exec.CommandContext(ctx, c.SteamCMD, args...)
	x.Dir, x.WaitDelay = steamHome(), 10*time.Second
	return x
}

// latestGames asks Steam for the newest builds.
func latestGames(ctx context.Context, c *Config) ([]GameRelease, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	o, err := c.steam(ctx, "+login", "anonymous", "+app_info_update", "1", "+app_info_print", gameApp, "+quit").Output()
	text := string(o)
	if i := strings.Index(text, `"`+gameApp+`"`); i >= 0 {
		text = text[i:]
	}
	v := parseVDF(text)
	out := []GameRelease{}
	for _, b := range []string{"public", "experimental"} {
		n, _ := strconv.ParseInt(v[gameApp+"/depots/branches/"+b+"/buildid"], 10, 64)
		at, _ := strconv.ParseInt(v[gameApp+"/depots/branches/"+b+"/timeupdated"], 10, 64)
		if n > 0 {
			out = append(out, GameRelease{b, n, time.Unix(at, 0).UTC()})
		}
	}
	if len(out) == 0 {
		if err == nil {
			err = errors.New("no answer from Steam")
		}
		return nil, updateFail("gup_steam", err)
	}
	return out, nil
}

// updatesItself tells whether the service of the game runs SteamCMD before every start.
func updatesItself(ctx context.Context, c *Config) bool {
	b, _ := exec.CommandContext(ctx, "systemctl", "show", "-p", "ExecStartPre", "--value", c.Service).Output()
	return strings.Contains(string(b), "app_update")
}

func lockGame(c *Config) (func(), bool) {
	f, err := os.OpenFile(filepath.Join(filepath.Dir(gameUpdateState), "lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, false
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return nil, false
	}
	return func() { f.Close() }, true
}

func gameService(ctx context.Context, cfg *Config, verb string) error {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Minute)
	defer cancel()
	if o, err := exec.CommandContext(ctx, "systemctl", "--no-ask-password", verb, cfg.Service).CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl %s: %w: %s", verb, err, strings.TrimSpace(string(o)))
	}
	return nil
}

func runGameUpdate(ctx context.Context, cfg *Config, db *store, branch string) error {
	if !branchForm.MatchString(branch) {
		return errors.New("usage: factoryadmin game-update public|experimental")
	}
	if os.Getuid() == 0 {
		return errors.New("run this as the user of the game server")
	}
	free, got := lockGame(cfg)
	if !got {
		return errors.New("another update of the game is running")
	}
	defer free()
	from := haveGame(cfg)
	j := &updateJob{Version: branch, From: strconv.FormatInt(from.Build, 10), path: gameUpdateState}
	if err := doGameUpdate(ctx, cfg, db, j, branch); err != nil {
		j.Error, j.Detail = codeOf(err)
		j.set("failed")
		return err
	}
	j.set("done")
	return nil
}

func doGameUpdate(ctx context.Context, cfg *Config, db *store, j *updateJob, branch string) error {
	fresh := gameMissing(cfg)
	if fresh {
		if err := os.MkdirAll(cfg.GameDir, 0755); err != nil {
			return updateFail("gup_rights", err)
		}
		j.set("install")
		if err := steamUpdate(ctx, cfg, j, branch); err != nil {
			return err
		}
		if gameMissing(cfg) {
			return updateFail("gup_steam", errors.New("FactoryServer.sh is missing"))
		}
		j.set("start_game")
		return waitAnswer(ctx, cfg, db)
	}
	if branch != "public" && updatesItself(ctx, cfg) {
		return updateFail("gup_service", nil)
	}
	s := newServer(cfg, db)
	s.game.loadToken()
	s.game.poll(ctx)
	g := s.game.snapshot().Game
	j.set("backup")
	if g.Connected && g.Running {
		if err := s.messages.load(); err == nil {
			s.messages.beforeStop(ctx)
		}
		if _, err := s.saveAs(ctx, "before-update"); err != nil {
			return updateFail("gup_save", err)
		}
	}
	if err := s.backups.everywhere(ctx); err != nil {
		return updateFail("gup_backup", err)
	}
	// Nothing may stop the work in the middle from here on.
	ctx = context.WithoutCancel(ctx)
	j.set("stop")
	if err := gameService(ctx, cfg, "stop"); err != nil {
		gameService(ctx, cfg, "start")
		return updateFail("gup_stop", err)
	}
	logErr("settings", s.writePending())
	logErr("mods", s.mods.writePending())
	copyDir := cfg.GameDir + ".before-update"
	os.RemoveAll(copyDir)
	kept := false
	if size := dirSize(cfg.GameDir); freeSpace(filepath.Dir(cfg.GameDir)) > 2*size+spareSpace {
		j.set("keep")
		if o, err := exec.CommandContext(ctx, "cp", "-a", cfg.GameDir, copyDir).CombinedOutput(); err == nil {
			kept = true
		} else {
			log.Printf("the previous version could not be kept: %v %s", err, o)
			os.RemoveAll(copyDir)
		}
	}
	back := func(cause error) error {
		if !kept {
			gameService(ctx, cfg, "start")
			return cause
		}
		j.set("back")
		gameService(ctx, cfg, "stop")
		bad := cfg.GameDir + ".failed-update"
		os.RemoveAll(bad)
		if err := os.Rename(cfg.GameDir, bad); err != nil {
			return errors.Join(cause, err)
		}
		if err := os.Rename(copyDir, cfg.GameDir); err != nil {
			return errors.Join(cause, err, os.Rename(bad, cfg.GameDir))
		}
		os.RemoveAll(bad)
		gameService(ctx, cfg, "start")
		_, detail := codeOf(cause)
		return updateFail("gup_back", errors.New(detail))
	}
	j.set("install")
	if err := steamUpdate(ctx, cfg, j, branch); err != nil {
		return back(err)
	}
	j.set("start_game")
	if err := waitAnswer(ctx, cfg, db); err != nil {
		return back(err)
	}
	os.RemoveAll(copyDir)
	return nil
}

func dirSize(dir string) (n int64) {
	filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if i, err := d.Info(); err == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return n
}

var steamProgress = regexp.MustCompile(`progress: ([\d.]+)`)

// steamUpdate lets SteamCMD install the newest build. The first run often only updates SteamCMD itself.
func steamUpdate(ctx context.Context, cfg *Config, j *updateJob, branch string) error {
	args := []string{"+force_install_dir", cfg.GameDir, "+login", "anonymous", "+app_update", gameApp}
	if branch != "public" {
		args = append(args, "-beta", branch)
	} else if haveGame(cfg).Branch != "public" {
		args = append(args, "-beta", "public")
	}
	args = append(args, "validate", "+quit")
	last := ""
	for try := 0; try < 3; try++ {
		c := cfg.steam(ctx, args...)
		out, err := c.StdoutPipe()
		if err != nil {
			return updateFail("gup_steam", err)
		}
		c.Stderr = os.Stderr
		if err := c.Start(); err != nil {
			return updateFail("gup_steam", err)
		}
		done := false
		sc := bufio.NewScanner(out)
		shown := time.Time{}
		for sc.Scan() {
			l := strings.TrimSpace(terminalCodes.ReplaceAllString(sc.Text(), ""))
			if l == "" {
				continue
			}
			fmt.Println(l)
			last = l
			done = done || strings.Contains(l, "Success! App '"+gameApp+"'")
			if m := steamProgress.FindStringSubmatch(l); m != nil && time.Since(shown) > 2*time.Second {
				shown = time.Now()
				j.Detail = m[1]
				j.set("install")
			}
		}
		io.Copy(io.Discard, out)
		c.Wait()
		j.Detail = ""
		if done {
			return nil
		}
		time.Sleep(3 * time.Second)
	}
	return updateFail("gup_steam", errors.New(last))
}

// waitAnswer starts the game and waits until its API answers.
func waitAnswer(ctx context.Context, cfg *Config, db *store) error {
	if err := gameService(ctx, cfg, "start"); err != nil {
		return updateFail("gup_start", err)
	}
	g := newGame(cfg, newHub())
	for end := time.Now().Add(6 * time.Minute); time.Now().Before(end); time.Sleep(3 * time.Second) {
		c, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := g.call(c, "HealthCheck", map[string]string{"clientCustomData": ""}, nil)
		cancel()
		if err == nil {
			return nil
		}
	}
	return updateFail("gup_start", errors.New("no answer"))
}
