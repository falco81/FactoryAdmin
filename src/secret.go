package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
)

// The game never tells its passwords. Those that are set or entered here are kept encrypted, with the key
// that also protects the targets of backups, so that administrators can look at them later.

var secretLevels = map[string]string{"client": "Client", "admin": "Administrator"}

func (s *server) keepSecret(name, value string) error {
	if value != "" {
		sl, _, err := loadSealer(s.backups.dir)
		if err != nil {
			return err
		}
		value = sl.seal(value)
	}
	return s.db.setOption("secret_"+name, value)
}

// remember is keepSecret after a change in the game, which must not fail because of it.
func (s *server) remember(name, value string) {
	if err := s.keepSecret(name, value); err != nil {
		log.Printf("the password is not kept: %v", err)
	}
}

func (s *server) keptSecret(name string) (string, error) {
	v, err := s.db.option("secret_" + name)
	if err != nil || v == "" {
		return "", err
	}
	sl, _, err := loadSealer(s.backups.dir)
	if err != nil {
		return "", err
	}
	return sl.open(v)
}

// tokenLevel reads the rights from a token of the game.
func tokenLevel(token string) string {
	first, _, _ := strings.Cut(token, ".")
	b, err := base64.StdEncoding.DecodeString(first)
	if err != nil {
		b, _ = base64.RawURLEncoding.DecodeString(strings.TrimRight(first, "="))
	}
	var t struct{ PL string }
	json.Unmarshal(b, &t)
	return t.PL
}

// checkSecret asks the game whether a password is the right one.
func (s *server) checkSecret(ctx context.Context, name, value string) error {
	var a loginAnswer
	if err := s.game.call(ctx, "PasswordLogin", map[string]string{"minimumPrivilegeLevel": secretLevels[name], "password": value}, &a); err != nil {
		return err
	}
	if l := tokenLevel(a.Token); name == "client" && l != "" && l != "Client" {
		return &apiError{"wrong_password", ""} // the one of administrators lets players in too
	}
	return nil
}

// clientSecretSet tells whether players need a password. known is false when the game does not say it.
func (s *server) clientSecretSet(ctx context.Context) (set, known bool) {
	var a loginAnswer
	err := s.game.call(ctx, "PasswordlessLogin", map[string]string{"minimumPrivilegeLevel": "Client"}, &a)
	var e *apiError
	if errors.As(err, &e) {
		return true, e.code == "passwordless_login_not_possible"
	}
	l := tokenLevel(a.Token)
	return false, err == nil && a.Token != "" && (l == "" || l == "Client") // programs on this computer may be let in as administrators
}

// getSecret without a name tells what is known, with a name it gives one password.
func (s *server) getSecret(w http.ResponseWriter, r *http.Request, a *Admin) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	name := r.URL.Query().Get("name")
	if name == "" {
		out := map[string]string{} // none, known, unknown, or empty when nobody can say
		for n := range secretLevels {
			if v, err := s.keptSecret(n); err == nil && v != "" {
				out[n] = "known"
			} else if n == "admin" {
				out[n] = "unknown"
			}
		}
		if set, known := s.clientSecretSet(ctx); known && !set {
			if out["client"] == "known" {
				s.remember("client", "") // taken away in the game
			}
			out["client"] = "none"
		} else if known && out["client"] == "" {
			out["client"] = "unknown"
		}
		reply(w, out)
		return
	}
	if secretLevels[name] == "" {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	v, err := s.keptSecret(name)
	if err != nil {
		oops(w, err)
		return
	}
	var e *apiError
	if v != "" && errors.As(s.checkSecret(ctx, name, v), &e) && e.code == "wrong_password" {
		s.remember(name, "")
		fail(w, http.StatusConflict, "secret_changed")
		return
	}
	s.log(a, "show_secret", "%s", name)
	reply(w, map[string]string{"value": v})
}
