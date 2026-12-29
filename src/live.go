package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

// Ficsit Remote Monitoring answers on the port of the game only when the game accepts its function, which
// Satisfactory 1.2.6 does not. Its own web server always works, but it is off at first and listens on all
// addresses. FactoryAdmin turns it on while the game is stopped and closes its port from outside.

const closedOption = "live_closed" // ports that only this computer may use

const userSection = "/Script/FactoryGame.FGGameUserSettings"

var (
	frmStarts = regexp.MustCompile(`(?i)"FicsitRemoteMonitoring\.Server\.uWS\.Autostart"\s*,\s*"?(1|true)\b`)
	mapEntry  = `\(\s*"%s"\s*,\s*("[^"]*"|[^()"]*)\)`
)

func userSettings(c *Config) string {
	return filepath.Join(c.GameDir, "FactoryGame/Saved/Config/LinuxServer/GameUserSettings.ini")
}

// setMapValue changes one value in a map such as mIntValues=(("a", 1),("b", 2)). Other values stay.
func setMapValue(text, field, name, value string) string {
	entry := fmt.Sprintf(`("%s", %s)`, name, value)
	line := regexp.MustCompile(`(?m)^` + field + `=\((.*)\)[ \t]*\r?$`)
	m := line.FindStringSubmatch(text)
	if m == nil || strings.TrimSpace(m[1]) == "" {
		return setIni(text, userSection, field, "("+entry+")")
	}
	old := regexp.MustCompile(fmt.Sprintf(mapEntry, regexp.QuoteMeta(name)))
	inside := m[1] + "," + entry
	if old.MatchString(m[1]) {
		inside = old.ReplaceAllLiteralString(m[1], entry)
	}
	return setIni(text, userSection, field, "("+inside+")")
}

func portFree(port string) bool {
	l, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return false
	}
	l.Close()
	return true
}

// portQuiet is stricter than portFree: a port with connections of the last run, which the system keeps for a
// minute, is not free. Programs that do not ask to share it, such as the engine of the game, cannot open it.
func portQuiet(port string) bool {
	c := net.ListenConfig{Control: func(_, _ string, raw syscall.RawConn) (err error) {
		if e := raw.Control(func(fd uintptr) { err = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 0) }); e != nil {
			return e
		}
		return err
	}}
	l, err := c.Listen(context.Background(), "tcp", ":"+port)
	if err != nil {
		return false
	}
	l.Close()
	return true
}

// wakeLive turns on the web server of the mod. The game must be stopped.
func (m *mods) wakeLive() error {
	if !isFile(filepath.Join(m.dir(), featureMods, liveMod, liveMod+".uplugin")) {
		return nil
	}
	p := userSettings(m.srv.cfg)
	b, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	text := string(b)
	if frmStarts.MatchString(text) { // somebody wants it, or it was done before
		return nil
	}
	port := "8080"
	if x := frmNewPort.FindStringSubmatch(text); x != nil {
		port = x[1]
	}
	if !portFree(port) {
		for n := 8081; n < 8180; n++ {
			if portFree(strconv.Itoa(n)) {
				port = strconv.Itoa(n)
				break
			}
		}
		text = setMapValue(text, "mStringValues", "FicsitRemoteMonitoring.Server.uWS.Port", `"`+port+`"`)
	}
	text = setMapValue(text, "mIntValues", "FicsitRemoteMonitoring.Server.uWS.Autostart", "1")
	if n, _ := strconv.Atoi(port); n >= 1024 {
		m.closePort(n, 0)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return err
	}
	if err := writeFile(p, strings.NewReader(text)); err != nil {
		return err
	}
	return os.Chmod(p, 0644)
}
