// FactoryAdmin is a web administration interface for a Satisfactory dedicated server.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

var version = "dev"

// DBConfig holds the database connection.
type DBConfig struct {
	Address  string `json:"address"` // host:port or an absolute socket path
	Name     string `json:"name"`
	User     string `json:"user"`
	Password string `json:"password"`
}

// Config is read from /etc/FactoryAdmin/config.json.
type Config struct {
	Listen       string   `json:"listen"`
	GameAddr     string   `json:"game_address"`  // the HTTPS API of the server, on this computer
	ReliablePort int      `json:"reliable_port"` // the second port of the game
	GameDir      string   `json:"game_dir"`      // where FactoryServer.sh is
	SavedDir     string   `json:"saved_dir"`     // .config/Epic/FactoryGame/Saved of the user of the game
	SteamCMD     string   `json:"steamcmd"`
	Service      string   `json:"game_service"`
	WebDir       string   `json:"web_dir"`
	DB           DBConfig `json:"database"`

	path string
}

func loadConfig(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c := &Config{Listen: "127.0.0.1:8091", GameAddr: "127.0.0.1:7777", ReliablePort: 8888, GameDir: "/home/steam/satisfactory",
		SavedDir: "/home/steam/.config/Epic/FactoryGame/Saved", SteamCMD: "/usr/games/steamcmd", Service: "satisfactory.service", WebDir: "/opt/FactoryAdmin/web"}
	c.path = path
	if err := json.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	// The certificate of the game cannot be checked, so the connection must stay on this computer.
	host, port, err := net.SplitHostPort(c.GameAddr)
	if ip := net.ParseIP(host); err != nil || port == "" || ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("%s: game_address must be a loopback address with a port", path)
	}
	if !filepath.IsAbs(c.GameDir) || !filepath.IsAbs(c.SavedDir) {
		return nil, fmt.Errorf("%s: directories must be absolute", path)
	}
	return c, nil
}

func (c *Config) saveDir() string { return filepath.Join(c.SavedDir, "SaveGames/server") }

func main() {
	log.SetFlags(0)
	cfgPath := flag.String("config", "/etc/FactoryAdmin/config.json", "configuration file")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `FactoryAdmin %s

Usage: factoryadmin [--config FILE] COMMAND

Commands:
  serve              run the web service
  set-password NAME  create an administrator or reset a password (read from standard input)
  update VERSION     download, verify and install a release (as root, used by the web interface)
  game-update BRANCH
                     back up the game server and update it from Steam, or install it if there is
                     none yet; BRANCH is public or experimental
                     (as the user of the game server, used by the web interface)
  firewall           load the list of blocked players into the firewall (as root)
  restore FILE [--yes] [--only app|game] [--password-file FILE]
                     show what is in a backup, with --yes put it back (as root)
  save-info FILE     describe a saved game
  migrate            create or update the database tables
  version            print the version
`, version)
	}
	flag.Parse()
	if flag.Arg(0) == "version" {
		fmt.Println(version)
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	var err error
	switch flag.Arg(0) {
	case "firewall":
		err = runFirewall(ctx)
	case "save-info":
		err = describeSave(flag.Arg(1))
	case "game-update":
		var cfg *Config
		if cfg, err = loadConfig(*cfgPath); err == nil {
			var db *store
			if db, err = openStore(ctx, cfg.DB); err == nil {
				err = runGameUpdate(ctx, cfg, db, flag.Arg(1))
			}
		}
	case "restore":
		var cfg *Config
		if cfg, err = loadConfig(*cfgPath); err == nil {
			err = runRestore(ctx, cfg, flag.Args()[1:])
		}
	case "serve", "migrate", "set-password", "update":
		var cfg *Config
		var db *store
		if cfg, err = loadConfig(*cfgPath); err != nil {
			break
		}
		if db, err = openStore(ctx, cfg.DB); err != nil {
			break
		}
		switch flag.Arg(0) {
		case "serve":
			err = serve(ctx, cfg, db)
		case "set-password":
			err = setPassword(db, flag.Arg(1))
		case "update":
			err = runUpdate(ctx, db, flag.Arg(1))
		}
	default:
		flag.Usage()
		os.Exit(2)
	}
	if err != nil {
		log.Fatal("error: ", err)
	}
}

func setPassword(db *store, name string) error {
	if !adminName.MatchString(name) {
		return errors.New("the name must have 2-32 letters, digits, dots, dashes or underscores")
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	pw := strings.TrimRight(line, "\r\n")
	if pw == "" && err != nil {
		return errors.New("no password on standard input")
	}
	if validPassword(pw) != nil {
		return errors.New("the password must have at least 10 characters")
	}
	_, err = db.db.Exec(`INSERT INTO admins (name,password,created) VALUES (?,?,?) ON DUPLICATE KEY UPDATE password=VALUES(password)`, name, hashPassword(pw), time.Now().UTC())
	if err != nil {
		return err
	}
	_, err = db.db.Exec(`DELETE s FROM sessions s JOIN admins a ON a.id=s.admin_id WHERE a.name=?`, name)
	return err
}

func describeSave(p string) error {
	h, err := checkSave(p)
	if err != nil {
		return err
	}
	fmt.Printf("Session:  %s\nPlayed:   %s\nSaved:    %s\nVersion:  %d, build %d\nModded:   %v\n", h.Session, time.Duration(h.Seconds)*time.Second, h.Time.Local().Format("2006-01-02 15:04"), h.Version, h.Build, h.Modded)
	if w, err := readWorld(p); err == nil {
		fmt.Printf("Objects:  %d, and %d foundations, walls and other parts\n", len(w.Things), len(w.Light))
	}
	return nil
}

func newServer(cfg *Config, db *store) *server {
	hub := newHub()
	s := &server{cfg: cfg, db: db, hub: hub, limit: newThrottle(), gameUpdates: updates{game: true}}
	s.backups = backups{srv: s, dir: backupState}
	s.mods.srv, s.catalogue.srv, s.factory.srv, s.blocks.srv, s.land.srv = s, s, s, s, s
	s.messages = messages{srv: s, turn: map[string]int{}, sent: map[string]time.Time{}}
	s.rules = rules{srv: s, spoke: map[string][]time.Time{}, still: map[uint32]*idle{}}
	s.history = history{srv: s, here: map[uint32]*visit{}}
	s.powers.srv = s
	s.game = newGame(cfg, hub)
	return s
}

func serve(ctx context.Context, cfg *Config, db *store) error {
	ctx, quit := context.WithCancel(ctx)
	defer quit()
	s := newServer(cfg, db)
	s.quit = quit
	if err := errors.Join(s.messages.load(), s.rules.load(), s.loadKinds(), s.loadRoles(), s.loadLinks(), s.loadBadges(), s.powers.load(), s.loadMeta()); err != nil {
		return err
	}
	s.game.onChat = s.recordChat
	s.game.tagOf = s.tagOf
	s.game.onClient = func(c Client) { s.arrived(ctx, c) }
	s.game.liveMod = s.mods.liveState
	s.game.editor = s.editReady
	s.game.onReady = func() { s.applyManaged(ctx) }
	go s.game.run(ctx)
	go s.hub.stateLoop(ctx, s.game.snapshot)
	go s.background(ctx)
	go s.watchStatus(ctx)
	go s.watchUpdates(ctx)
	go s.backups.watch(ctx)
	go s.land.watch(ctx)
	go s.mods.dropBlank()
	go s.messages.watch(ctx)
	go s.rules.watch(ctx)
	go s.history.watch(ctx)
	go s.powers.watch(ctx)
	go s.factory.watch(ctx)

	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		srv.Shutdown(c)
		srv.Close()
	}()
	log.Printf("FactoryAdmin %s listening on %s", version, cfg.Listen)
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// arrived is called for everybody who connects.
func (s *server) arrived(ctx context.Context, c Client) {
	if _, err := s.db.db.Exec(`INSERT INTO players (pubkey,name,seen) VALUES (?,?,UTC_TIMESTAMP()) ON DUPLICATE KEY UPDATE name=VALUES(name),seen=VALUES(seen)`, c.Key, c.Name); err != nil {
		log.Printf("players: %v", err)
	}
	s.history.identify(c)
	go s.comeBack(ctx, c)
	go s.rules.arrived(ctx, c)
	s.powers.hurry()
}

func (s *server) background(ctx context.Context) {
	sample, clean := time.NewTicker(5*time.Minute), time.NewTicker(time.Hour)
	defer sample.Stop()
	defer clean.Stop()
	first := time.After(30 * time.Second)
	for {
		select {
		case <-ctx.Done():
			return
		case <-first:
			logErr("statistics", s.factory.sample(ctx))
		case <-sample.C:
			logErr("statistics", s.factory.sample(ctx))
		case <-clean.C:
			s.db.cleanup()
			s.db.db.Exec(`DELETE FROM blocks WHERE until<UTC_TIMESTAMP() - INTERVAL 30 DAY`)
		}
	}
}
