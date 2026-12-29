package main

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Mods from ficsit.app, the catalogue of the modding community. A mod for the server is a ZIP file
// for the target LinuxServer, unpacked into FactoryGame/Mods/REFERENCE. The game reads mods only
// when it starts. Mods marked as GameFeature belong into FactoryGame/Mods/GameFeatures/REFERENCE.
// Therefore changes are prepared aside and put in place while the game is stopped.

const (
	catalogueAPI  = "https://api.ficsit.app"
	modTarget     = "LinuxServer"
	liveMod       = "FicsitRemoteMonitoring"
	loaderMod     = "SML"
	featureMods   = "GameFeatures" // the game starts mods with GameFeature only from this directory in Mods
	maxModPackage = 2 << 30
	modsOption    = "mods_wanted"
)

// wanted is what the administrator has chosen. Needed libraries are found again with every change.
type wantedMod struct {
	Reference string `json:"reference"`
	Name      string `json:"name"`
	Version   string `json:"version"` // a fixed version, empty for the newest
	Off       bool   `json:"off"`
	Own       bool   `json:"own"` // uploaded, not from the catalogue
}

type installedMod struct {
	Reference string `json:"reference"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Text      string `json:"text"`
	Author    string `json:"author"`
	Both      bool   `json:"both"` // players need it too
	Needs     []need `json:"needs"`
	Size      int64  `json:"size"`
	place     string // where in the directory of mods it belongs
	at        string // and where it is
}

type need struct {
	Mod       string `json:"mod"`
	Condition string `json:"condition"`
	Optional  bool   `json:"optional"`
}

type modUpdate struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Have    string `json:"have"`
	Version string `json:"version"`
}

type modJob struct {
	Running bool   `json:"running"`
	Step    string `json:"step"`
	What    string `json:"what"`
	Done    int64  `json:"done"`
	Whole   int64  `json:"whole"`
	Error   string `json:"error,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

type mods struct {
	srv *server

	mu  sync.Mutex
	job modJob
}

var modReference = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{1,63}$`)

func (m *mods) dir() string    { return filepath.Join(m.srv.cfg.GameDir, "FactoryGame/Mods") }
func (m *mods) next() string   { return filepath.Join(m.srv.cfg.GameDir, ".FactoryAdmin/mods-next") }
func (m *mods) old() string    { return filepath.Join(m.srv.cfg.GameDir, ".FactoryAdmin/mods-before") }
func (m *mods) store() string  { return "/var/lib/FactoryAdmin/mods" }
func (m *mods) config() string { return filepath.Join(m.srv.cfg.GameDir, "FactoryGame/Configs") }

func (m *mods) wanted() []wantedMod {
	out := []wantedMod{}
	if text, err := m.srv.db.option(modsOption); err != nil || text != "" {
		m.srv.db.jsonOption(modsOption, &out)
		return out
	}
	// Nothing was changed here yet: mods installed by other means are kept, libraries find themselves.
	have := installedIn(m.dir())
	for _, x := range have {
		if !slices.ContainsFunc(have, func(y installedMod) bool {
			return slices.ContainsFunc(y.Needs, func(n need) bool { return n.Mod == x.Reference && !n.Optional })
		}) {
			out = append(out, wantedMod{Reference: x.Reference, Name: x.Name})
		}
	}
	return out
}

/* ---- installed ---- */

type uplugin struct {
	SemVersion              string
	VersionName             string
	FriendlyName            string
	Description             string
	CreatedBy               string
	GameVersion             string
	RequiredOnRemote        *bool
	AcceptsAnyRemoteVersion bool
	GameFeature             bool
	Plugins                 []struct {
		Name          string
		SemVersion    string
		Enabled       *bool
		Optional      bool
		BasePlugin    bool
		BIsBasePlugin bool `json:"bIsBasePlugin"`
		BIsOptional   bool `json:"bIsOptional"`
	}
}

func readPlugin(b []byte) (*uplugin, error) {
	p := &uplugin{}
	err := json.Unmarshal(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), p)
	return p, err
}

// modPlace is the place of a mod in the directory of mods.
func modPlace(ref string, p *uplugin) string {
	if p.GameFeature {
		return filepath.Join(featureMods, ref)
	}
	return ref
}

func describe(ref string, p *uplugin) installedMod {
	x := installedMod{Reference: ref, Name: cmp.Or(p.FriendlyName, ref), Version: cmp.Or(p.SemVersion, p.VersionName), Text: p.Description, Author: p.CreatedBy, Both: p.RequiredOnRemote == nil || *p.RequiredOnRemote, Needs: []need{}}
	for _, d := range p.Plugins {
		if d.SemVersion != "" && d.Name != ref && !d.BIsBasePlugin {
			x.Needs = append(x.Needs, need{d.Name, d.SemVersion, d.Optional || d.BIsOptional})
		}
	}
	return x
}

func installedIn(dir string) []installedMod {
	out := []installedMod{}
	places := []string{}
	for _, sub := range []string{"", featureMods} {
		es, _ := os.ReadDir(filepath.Join(dir, sub))
		for _, e := range es {
			if e.IsDir() && modReference.MatchString(e.Name()) {
				places = append(places, filepath.Join(sub, e.Name()))
			}
		}
	}
	for _, at := range places {
		ref := filepath.Base(at)
		b, err := os.ReadFile(filepath.Join(dir, at, ref+".uplugin"))
		if err != nil {
			continue
		}
		p, err := readPlugin(b)
		if err != nil {
			continue
		}
		x := describe(ref, p)
		x.place, x.at = modPlace(ref, p), at
		filepath.WalkDir(filepath.Join(dir, at), func(_ string, d os.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				if i, err := d.Info(); err == nil {
					x.Size += i.Size()
				}
			}
			return nil
		})
		out = append(out, x)
	}
	slices.SortFunc(out, func(a, b installedMod) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

func (m *mods) waiting() bool { _, err := os.Stat(filepath.Join(m.next(), "ready")); return err == nil }

// misplaced are mods that the game does not start, because they are in a wrong directory. Up to 1.0.2
// all mods were put right into Mods.
func misplaced(list []installedMod) (out []installedMod) {
	for _, x := range list {
		if x.at != x.place {
			out = append(out, x)
		}
	}
	return out
}

func putRight(dir string) error {
	for _, x := range misplaced(installedIn(dir)) {
		from, to := filepath.Join(dir, x.at), filepath.Join(dir, x.place)
		if _, err := os.Stat(to); err == nil { // the right one is there as well
			if err := os.RemoveAll(from); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(to), 0755); err != nil {
			return err
		}
		if err := os.Rename(from, to); err != nil {
			return err
		}
	}
	return nil
}

// writePending puts prepared mods in place. The game must be stopped.
func (m *mods) writePending() error {
	if m.srv.serviceActive() {
		return nil
	}
	return errors.Join(m.usePrepared(), putRight(m.dir()))
}

func (m *mods) usePrepared() error {
	if !m.waiting() {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(m.dir()), 0755); err != nil {
		return err
	}
	os.RemoveAll(m.old())
	if err := os.Rename(m.dir(), m.old()); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(filepath.Join(m.next(), "Mods"), m.dir()); err != nil {
		os.Rename(m.old(), m.dir())
		return err
	}
	return os.RemoveAll(m.next())
}

/* ---- versions ---- */

type semver struct {
	n   [3]int
	pre string
}

var semverForm = regexp.MustCompile(`^v?(\d+)(?:\.(\d+))?(?:\.(\d+))?(?:-([0-9A-Za-z.-]+))?(?:\+.*)?$`)

func parseSemver(s string) (v semver, parts int, good bool) {
	m := semverForm.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return v, 0, false
	}
	for i := 1; i <= 3; i++ {
		if m[i] != "" {
			v.n[i-1], _ = strconv.Atoi(m[i])
			parts = i
		}
	}
	v.pre = m[4]
	return v, parts, true
}

func (a semver) cmp(b semver) int {
	for i := range a.n {
		if c := cmp.Compare(a.n[i], b.n[i]); c != 0 {
			return c
		}
	}
	switch {
	case a.pre == b.pre:
		return 0
	case a.pre == "":
		return 1
	case b.pre == "":
		return -1
	}
	x, y := strings.Split(a.pre, "."), strings.Split(b.pre, ".")
	for i := 0; i < len(x) && i < len(y); i++ {
		n, e1 := strconv.Atoi(x[i])
		m, e2 := strconv.Atoi(y[i])
		c := strings.Compare(x[i], y[i])
		if e1 == nil && e2 == nil {
			c = cmp.Compare(n, m)
		}
		if c != 0 {
			return c
		}
	}
	return cmp.Compare(len(x), len(y))
}

var condition = regexp.MustCompile(`(>=|<=|>|<|=|\^|~)?\s*(v?\d[0-9A-Za-z.+-]*|\*|x)`)

// fits tells whether a version meets a condition such as "^3.12.1" or ">=1.0.0 <2.0.0 || 3.0.0".
func fits(version, want string) bool {
	v, _, good := parseSemver(version)
	if !good {
		return false
	}
	if want = strings.TrimSpace(want); want == "" || want == "*" {
		return true
	}
	for _, or := range strings.Split(want, "||") {
		all := condition.FindAllStringSubmatch(or, -1)
		met := len(all) > 0
		for _, c := range all {
			if c[2] == "*" || c[2] == "x" {
				continue
			}
			x, parts, good := parseSemver(strings.TrimRight(strings.NewReplacer(".x", "", ".*", "").Replace(c[2]), "."))
			if !good {
				met = false
				break
			}
			d := v.cmp(x)
			top := x
			top.pre = ""
			up := func(i int) semver {
				top.n[i]++
				for j := i + 1; j < 3; j++ {
					top.n[j] = 0
				}
				return top
			}
			switch c[1] {
			case ">=":
				met = met && d >= 0
			case "<=":
				met = met && d <= 0
			case ">":
				met = met && d > 0
			case "<":
				met = met && d < 0
			case "^":
				i := 0
				for i < 2 && x.n[i] == 0 && i < parts-1 {
					i++
				}
				met = met && d >= 0 && v.cmp(up(i)) < 0
			case "~":
				met = met && d >= 0 && v.cmp(up(min(1, parts-1))) < 0
			default:
				if parts < 3 {
					met = met && d >= 0 && v.cmp(up(parts-1)) < 0
				} else {
					met = met && d == 0
				}
			}
		}
		if met {
			return true
		}
	}
	return false
}

/* ---- the catalogue ---- */

type modVersion struct {
	Version      string `json:"version"`
	GameVersion  string `json:"game_version"`
	Dependencies []struct {
		ModID     string `json:"mod_id"`
		Condition string `json:"condition"`
		Optional  bool   `json:"optional"`
	} `json:"dependencies"`
	Targets []struct {
		TargetName string `json:"target_name"`
		Link       string `json:"link"`
		Hash       string `json:"hash"`
		Size       int64  `json:"size"`
	} `json:"targets"`
	RequiredOnRemote bool `json:"required_on_remote"`
}

func (v *modVersion) server() (link, hash string, size int64, found bool) {
	for _, t := range v.Targets {
		if t.TargetName == modTarget {
			return t.Link, t.Hash, t.Size, true
		}
	}
	return "", "", 0, false
}

var catalogueClient = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if r.URL.Scheme != "https" || len(via) > 5 {
		return errors.New("refused redirect")
	}
	return nil
}}

func catalogueFail(err error) error { return updateFail("mods_unreachable", err) }

func catalogue(ctx context.Context, method, path string, body any, out any) error {
	var in io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		in = bytes.NewReader(b)
	}
	r, err := http.NewRequestWithContext(ctx, method, catalogueAPI+path, in)
	if err != nil {
		return catalogueFail(err)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("User-Agent", "FactoryAdmin/"+version)
	res, err := catalogueClient.Do(r)
	if err != nil {
		return catalogueFail(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return catalogueFail(errors.New(res.Status))
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(out); err != nil {
		return catalogueFail(err)
	}
	return nil
}

func graph(ctx context.Context, query string, vars map[string]any, out any) error {
	var a struct {
		Data   json.RawMessage
		Errors []struct{ Message string }
	}
	if err := catalogue(ctx, http.MethodPost, "/v2/query", map[string]any{"query": query, "variables": vars}, &a); err != nil {
		return err
	}
	if len(a.Errors) > 0 {
		return catalogueFail(errors.New(a.Errors[0].Message))
	}
	return json.Unmarshal(a.Data, out)
}

type versionSource func(ctx context.Context, ref string) ([]modVersion, error)

func modVersions(ctx context.Context, ref string) ([]modVersion, error) {
	var a struct {
		Data  []modVersion
		Error *struct{ Message string }
	}
	if err := catalogue(ctx, http.MethodGet, "/v1/mod/"+url.PathEscape(ref)+"/versions/all", nil, &a); err != nil {
		return nil, err
	}
	if a.Error != nil {
		return nil, updateFail("mod_unknown", errors.New(ref))
	}
	return a.Data, nil
}

type chosen struct {
	ref string
	v   *modVersion
}

// resolve finds versions of all mods and of what they need that fit together and to the game.
// Newer versions are tried first; when one does not work out, the next older one is tried.
func resolve(ctx context.Context, want []wantedMod, build int, get versionSource) ([]chosen, error) {
	cache := map[string][]modVersion{}
	load := func(ref string) ([]modVersion, error) {
		if v, have := cache[ref]; have {
			return v, nil
		}
		v, err := get(ctx, ref)
		if err != nil {
			return nil, err
		}
		slices.SortFunc(v, func(a, b modVersion) int {
			x, _, _ := parseSemver(a.Version)
			y, _, _ := parseSemver(b.Version)
			return y.cmp(x)
		})
		cache[ref] = v
		return v, nil
	}
	type demand struct{ ref, condition, by string }
	var why error
	steps := 0
	var try func(have map[string]*modVersion, open []demand, rules map[string][]demand) (map[string]*modVersion, error)
	try = func(have map[string]*modVersion, open []demand, rules map[string][]demand) (map[string]*modVersion, error) {
		if steps++; steps > 20000 {
			return nil, updateFail("mods_complex", nil)
		}
		if len(open) == 0 {
			return have, nil
		}
		d, rest := open[0], open[1:]
		if v := have[d.ref]; v != nil {
			if !fits(v.Version, d.condition) {
				why = updateFail("mods_conflict", fmt.Errorf("%s %s: %s %s", d.by, d.condition, d.ref, v.Version))
				return nil, nil
			}
			return try(have, rest, rules)
		}
		list, err := load(d.ref)
		if err != nil {
			return nil, err
		}
		any := false
		for i := range list {
			v := &list[i]
			if !fits(v.Version, d.condition) || slices.ContainsFunc(rules[d.ref], func(r demand) bool { return !fits(v.Version, r.condition) }) {
				continue
			}
			if x, _, _ := parseSemver(v.Version); x.pre != "" && !strings.Contains(d.condition, "-") {
				continue
			}
			if build > 0 && v.GameVersion != "" && !fits(strconv.Itoa(build), v.GameVersion) {
				continue
			}
			if _, _, _, there := v.server(); !there && v.RequiredOnRemote {
				continue
			}
			any = true
			h := map[string]*modVersion{d.ref: v}
			for k, x := range have {
				h[k] = x
			}
			next, more := slices.Clone(rest), map[string][]demand{}
			for k, x := range rules {
				more[k] = x
			}
			for _, n := range v.Dependencies {
				x := demand{n.ModID, n.Condition, d.ref}
				if n.Optional {
					more[n.ModID] = append(slices.Clone(more[n.ModID]), x)
				} else {
					next = append(next, x)
				}
			}
			out, err := try(h, next, more)
			if err != nil || out != nil {
				return out, err
			}
		}
		if !any && why == nil {
			why = updateFail("mod_no_version", fmt.Errorf("%s %s", d.ref, d.condition))
		}
		return nil, nil
	}
	open := []demand{}
	for _, w := range want {
		if !w.Off && !w.Own {
			c := ""
			if w.Version != "" {
				c = "=" + w.Version
			}
			open = append(open, demand{w.Reference, c, "–"})
		}
	}
	found, err := try(map[string]*modVersion{}, open, map[string][]demand{})
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, cmp.Or(why, updateFail("mods_conflict", nil))
	}
	out := []chosen{}
	for ref, v := range found {
		if _, _, _, there := v.server(); there {
			out = append(out, chosen{ref, v})
		}
	}
	slices.SortFunc(out, func(a, b chosen) int { return strings.Compare(a.ref, b.ref) })
	return out, nil
}

// gameBuild is the number of the build of the installed game.
func gameBuild(c *Config) int {
	b, err := os.ReadFile(filepath.Join(c.GameDir, "Engine/Binaries/Linux/FactoryServer-Linux-Shipping.version"))
	var v struct{ Changelist int }
	if err == nil && json.Unmarshal(b, &v) == nil && v.Changelist > 0 {
		return v.Changelist
	}
	f, err := os.Open(c.logFile())
	if err != nil {
		return 0
	}
	defer f.Close()
	head := make([]byte, 256<<10)
	n, _ := io.ReadFull(f, head)
	if m := logBuild.FindSubmatch(head[:n]); m != nil {
		k, _ := strconv.Atoi(string(m[2]))
		return k
	}
	return 0
}

/* ---- installing ---- */

func (m *mods) status() modJob { m.mu.Lock(); defer m.mu.Unlock(); return m.job }

func (m *mods) step(step, what string, done, whole int64) {
	m.mu.Lock()
	m.job.Step, m.job.What, m.job.Done, m.job.Whole = step, what, done, whole
	m.mu.Unlock()
	m.srv.hub.broadcast("mods", nil)
}

// start prepares a new set of mods in the background. With restart it is used at once.
func (m *mods) start(want []wantedMod, restart bool, saved func()) error {
	m.mu.Lock()
	if m.job.Running {
		m.mu.Unlock()
		return codeError("mods_busy")
	}
	m.job = modJob{Running: true, Step: "resolve"}
	m.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
		defer cancel()
		err := m.prepare(ctx, want)
		if err == nil {
			err = m.srv.db.setJSONOption(modsOption, want)
		}
		if err == nil && saved != nil {
			saved()
		}
		if err == nil {
			if !m.srv.serviceActive() {
				err = m.writePending()
			} else if restart {
				m.step("restart", "", 0, 0)
				err = m.srv.restartGame(ctx, "restart")
			}
		}
		m.mu.Lock()
		m.job = modJob{Step: "done"}
		if err != nil {
			log.Printf("mods: %v", err)
			m.job.Error, m.job.Detail = codeOf(err)
		}
		m.mu.Unlock()
		m.srv.hub.broadcast("mods", nil)
	}()
	return nil
}

func (m *mods) prepare(ctx context.Context, want []wantedMod) error {
	m.step("resolve", "", 0, 0)
	list, err := resolve(ctx, want, gameBuild(m.srv.cfg), modVersions)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(m.next()); err != nil {
		return err
	}
	to := filepath.Join(m.next(), "Mods")
	if err := os.MkdirAll(to, 0755); err != nil {
		return err
	}
	good := false
	defer func() {
		if !good {
			os.RemoveAll(m.next())
		}
	}()
	for _, c := range list {
		link, hash, size, _ := c.v.server()
		pkg, err := m.fetch(ctx, c.ref, c.v.Version, link, hash, size)
		if err != nil {
			return err
		}
		m.step("unpack", c.ref+" "+c.v.Version, 0, 0)
		if err := unpackMod(pkg, c.ref, to); err != nil {
			return updateFail("mod_damaged", fmt.Errorf("%s: %w", c.ref, err))
		}
	}
	for _, w := range want { // uploaded ones are kept in the store
		if w.Own && !w.Off {
			if err := unpackMod(filepath.Join(m.store(), "own", w.Reference+".zip"), w.Reference, to); err != nil {
				return updateFail("mod_damaged", fmt.Errorf("%s: %w", w.Reference, err))
			}
		}
	}
	if err := os.WriteFile(filepath.Join(m.next(), "ready"), nil, 0644); err != nil {
		return err
	}
	good = true
	return nil
}

type progress struct {
	m     *mods
	what  string
	done  int64
	whole int64
	last  time.Time
}

func (p *progress) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	if time.Since(p.last) > time.Second {
		p.last = time.Now()
		p.m.step("download", p.what, p.done, p.whole)
	}
	return len(b), nil
}

// fetch downloads a mod and checks it with the checksum of the catalogue. Packages stay in the store.
func (m *mods) fetch(ctx context.Context, ref, v, link, hash string, size int64) (string, error) {
	if !modReference.MatchString(ref) || !regexp.MustCompile(`^[0-9A-Fa-f]{64}$`).MatchString(hash) || size > maxModPackage {
		return "", updateFail("mod_damaged", errors.New(ref))
	}
	p := filepath.Join(m.store(), "packages", ref+"-"+strings.ToLower(hash[:16])+".zip")
	if s, err := sumFile(p); err == nil && strings.EqualFold(s, hash) {
		return p, nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return "", err
	}
	if freeSpace(filepath.Dir(p)) < size*3+spareSpace || freeSpace(m.srv.cfg.GameDir) < size*4 {
		return "", updateFail("bak_space", nil)
	}
	addr := link
	if strings.HasPrefix(link, "/") {
		addr = catalogueAPI + link
	}
	u, err := url.Parse(addr)
	if err != nil || u.Scheme != "https" {
		return "", updateFail("mod_damaged", errors.New(ref))
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return "", catalogueFail(err)
	}
	r.Header.Set("User-Agent", "FactoryAdmin/"+version)
	long := *catalogueClient
	long.Timeout = 0
	res, err := long.Do(r)
	if err != nil {
		return "", catalogueFail(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", catalogueFail(errors.New(res.Status))
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".download-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, sum, &progress{m: m, what: ref + " " + v, whole: size}), io.LimitReader(res.Body, maxModPackage+1))
	if err != nil {
		return "", catalogueFail(err)
	}
	if n > maxModPackage || !strings.EqualFold(hex.EncodeToString(sum.Sum(nil)), hash) {
		return "", updateFail("mod_checksum", errors.New(ref))
	}
	if err := errors.Join(f.Close(), os.Rename(f.Name(), p)); err != nil {
		return "", err
	}
	return p, nil
}

// unpackMod unpacks a package to its place in a directory of mods. It must hold REFERENCE.uplugin at its top.
func unpackMod(pkg, ref, dir string) error {
	z, err := zip.OpenReader(pkg)
	if err != nil {
		return err
	}
	defer z.Close()
	f, err := z.Open(ref + ".uplugin")
	if err != nil {
		return fmt.Errorf("%s.uplugin is missing", ref)
	}
	b, err := io.ReadAll(io.LimitReader(f, 1<<20))
	f.Close()
	if err != nil {
		return err
	}
	p, err := readPlugin(b)
	if err != nil {
		return fmt.Errorf("%s.uplugin: %w", ref, err)
	}
	to := filepath.Join(dir, modPlace(ref, p))
	if err := os.MkdirAll(to, 0755); err != nil {
		return err
	}
	root, err := os.OpenRoot(to)
	if err != nil {
		return err
	}
	defer root.Close()
	total := int64(0)
	for _, f := range z.File {
		name := strings.ReplaceAll(f.Name, `\`, "/")
		if strings.HasSuffix(name, "/") {
			continue
		}
		if !filepath.IsLocal(name) || !f.Mode().IsRegular() {
			return fmt.Errorf("unexpected file %q", f.Name)
		}
		if d := filepath.Dir(name); d != "." {
			if err := root.MkdirAll(d, 0755); err != nil {
				return err
			}
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		out, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
		if err != nil {
			in.Close()
			return err
		}
		n, err := io.Copy(out, io.LimitReader(in, 8<<30))
		in.Close()
		if err = errors.Join(err, out.Close()); err != nil {
			return err
		}
		if total += n; total > 16<<30 {
			return errors.New("the package is too large")
		}
	}
	return nil
}

// liveState tells why the mod with live data does not answer: it is not here (empty), it waits for a
// restart, or it is silent.
func (m *mods) liveState() string {
	at := func(p string) bool { return isFile(filepath.Join(m.dir(), p, liveMod, liveMod+".uplugin")) }
	switch {
	case at(featureMods):
		return "silent"
	case at(""):
		if x := misplaced(installedIn(m.dir())); slices.ContainsFunc(x, func(y installedMod) bool { return y.Reference == liveMod }) {
			return "restart"
		}
		return "silent"
	case isFile(filepath.Join(m.next(), "ready")) && slices.ContainsFunc(m.wanted(), func(w wantedMod) bool { return w.Reference == liveMod && !w.Off }):
		return "restart"
	}
	return ""
}

/* ---- updates ---- */

func (m *mods) checkMods(ctx context.Context) ([]modUpdate, error) {
	want := m.wanted()
	free := slices.Clone(want)
	list, err := resolve(ctx, free, gameBuild(m.srv.cfg), modVersions)
	if err != nil {
		return nil, err
	}
	out, have := []modUpdate{}, installedIn(m.dir())
	for _, c := range list {
		for _, h := range have {
			if h.Reference == c.ref && h.Version != c.v.Version {
				out = append(out, modUpdate{c.ref, h.Name, h.Version, c.v.Version})
			}
		}
	}
	return out, nil
}

/* ---- web interface ---- */

func (s *server) getMods(w http.ResponseWriter, r *http.Request, _ *Admin) {
	settings := []string{}
	files, _ := filepath.Glob(filepath.Join(s.mods.config(), "*.cfg"))
	more, _ := filepath.Glob(filepath.Join(s.mods.config(), "*", "*.cfg"))
	for _, f := range append(files, more...) {
		rel, _ := filepath.Rel(s.mods.config(), f)
		settings = append(settings, rel)
	}
	next := []installedMod{}
	if s.mods.waiting() {
		next = installedIn(filepath.Join(s.mods.next(), "Mods"))
	}
	reply(w, map[string]any{"installed": installedIn(s.mods.dir()), "next": next, "waiting": s.mods.waiting(), "wanted": s.mods.wanted(), "job": s.mods.status(),
		"build": gameBuild(s.cfg), "found": s.lastCheck(r.Context(), "mods"), "settings": settings, "live": liveMod, "script": s.game.snapshot().Game.Script})
}

func (s *server) postMods(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		Action, Reference, Name, Version, File string
		Restart                                bool
		Values                                 json.RawMessage
	}
	if !readJSON(w, r, &in) {
		return
	}
	want := s.mods.wanted()
	i := slices.IndexFunc(want, func(x wantedMod) bool { return x.Reference == in.Reference })
	switch in.Action {
	case "live":
		in.Reference, in.Name, in.Restart = liveMod, "Ficsit Remote Monitoring", true
		i = slices.IndexFunc(want, func(x wantedMod) bool { return x.Reference == liveMod })
		fallthrough
	case "install":
		if !modReference.MatchString(in.Reference) || in.Version != "" && !semverForm.MatchString(in.Version) {
			fail(w, http.StatusBadRequest, "bad_request")
			return
		}
		x := wantedMod{Reference: in.Reference, Name: cmp.Or(cleanText(in.Name), in.Reference), Version: in.Version}
		if i >= 0 {
			want[i] = x
		} else {
			want = append(want, x)
		}
	case "remove", "on", "off":
		if i < 0 {
			fail(w, http.StatusNotFound, "mod_unknown")
			return
		}
		if in.Action == "remove" {
			if want[i].Own {
				defer os.Remove(filepath.Join(s.mods.store(), "own", want[i].Reference+".zip"))
			}
			want = slices.Delete(want, i, i+1)
		} else {
			want[i].Off = in.Action == "off"
		}
	case "update": // the same mods in their newest versions
	case "cancel":
		if s.mods.status().Running {
			fail(w, http.StatusConflict, "mods_busy")
			return
		}
		os.RemoveAll(s.mods.next())
		// What is installed now is wanted again, libraries are found by themselves.
		have, back := installedIn(s.mods.dir()), []wantedMod{}
		for _, x := range want {
			if x.Off || slices.ContainsFunc(have, func(h installedMod) bool { return h.Reference == x.Reference }) {
				back = append(back, x)
			}
		}
		if err := s.db.setJSONOption(modsOption, back); err != nil {
			oops(w, err)
			return
		}
		s.log(a, "mods_cancel", "")
		s.hub.broadcast("mods", nil)
		reply(w, ok)
		return
	case "settings":
		p, valid := s.modSettingsPath(in.File)
		if !valid || !json.Valid(in.Values) {
			fail(w, http.StatusBadRequest, "bad_request")
			return
		}
		b := &bytes.Buffer{}
		json.Indent(b, in.Values, "", "\t")
		if err := writeFile(p, b); err != nil {
			oops(w, err)
			return
		}
		os.Chmod(p, 0644)
		s.log(a, "mod_settings", "%s", in.File)
		reply(w, ok)
		return
	default:
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if err := s.mods.start(want, in.Restart, nil); err != nil {
		oops(w, err)
		return
	}
	s.log(a, "mod_"+in.Action, "%s %s", in.Reference, in.Version)
	reply(w, ok)
}

const catalogueList = `query($f: ModFilter){ getMods(filter:$f){ count mods { id name mod_reference short_description logo downloads views last_version_date tags { name } compatibility { EA { state note } } authors { role user { username } } latestVersions { release { version } } } } }`

func (s *server) getModCatalogue(w http.ResponseWriter, r *http.Request, _ *Admin) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	order := map[string]string{"downloads": "downloads", "new": "created_at", "updated": "last_version_date", "hot": "hotness", "name": "name"}[q.Get("order")]
	f := map[string]any{"limit": 40, "offset": max(0, offset), "order_by": cmp.Or(order, "popularity"), "order": "desc"}
	if order == "name" {
		f["order"] = "asc"
	}
	if t := cleanText(q.Get("q")); len([]rune(t)) >= 3 {
		f["search"] = t
		if order == "" {
			f["order_by"] = "search"
		}
	}
	var a struct{ GetMods json.RawMessage }
	if err := graph(r.Context(), catalogueList, map[string]any{"f": f}, &a); err != nil {
		oops(w, err)
		return
	}
	replyPacked(w, r, a.GetMods)
}

const catalogueOne = `query($id: String!){ mod: getModByIdOrReference(modIdOrReference:$id){ id name mod_reference short_description full_description logo source_url downloads views created_at last_version_date tags { name } compatibility { EA { state note } } authors { role user { username } } } }`

func (s *server) getMod(w http.ResponseWriter, r *http.Request, _ *Admin) {
	ref := r.URL.Query().Get("id")
	if !modReference.MatchString(ref) {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	var a struct{ Mod json.RawMessage }
	if err := graph(r.Context(), catalogueOne, map[string]any{"id": ref}, &a); err != nil {
		oops(w, err)
		return
	}
	list, err := modVersions(r.Context(), ref)
	if err != nil {
		oops(w, err)
		return
	}
	build := gameBuild(s.cfg)
	type shown struct {
		Version string `json:"version"`
		Fits    bool   `json:"fits"`
		Server  bool   `json:"server"`
		Both    bool   `json:"both"`
		Size    int64  `json:"size"`
		Needs   []need `json:"needs"`
	}
	out := []shown{}
	for i := range list[:min(len(list), 40)] {
		v := &list[i]
		_, _, size, there := v.server()
		x := shown{v.Version, build == 0 || v.GameVersion == "" || fits(strconv.Itoa(build), v.GameVersion), there, v.RequiredOnRemote, size, []need{}}
		for _, d := range v.Dependencies {
			x.Needs = append(x.Needs, need{d.ModID, d.Condition, d.Optional})
		}
		out = append(out, x)
	}
	replyPacked(w, r, map[string]any{"mod": a.Mod, "versions": out})
}

var pictureHost = regexp.MustCompile(`^https://([a-z0-9-]+\.)*ficsit\.app/`)

// getModPicture passes on a picture of the catalogue, so that the browser talks only to this server.
func (s *server) getModPicture(w http.ResponseWriter, r *http.Request, _ *Admin) {
	addr := r.URL.Query().Get("url")
	if !pictureHost.MatchString(addr) || len(addr) > 500 {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	sum := sha256.Sum256([]byte(addr))
	p := filepath.Join(s.mods.store(), "pictures", hex.EncodeToString(sum[:16]))
	b, err := os.ReadFile(p)
	if err != nil {
		q, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, addr, nil)
		res, e := catalogueClient.Do(q)
		if e != nil {
			fail(w, http.StatusBadGateway, "mods_unreachable")
			return
		}
		defer res.Body.Close()
		b, err = io.ReadAll(io.LimitReader(res.Body, 4<<20))
		if err != nil || res.StatusCode != http.StatusOK {
			fail(w, http.StatusBadGateway, "mods_unreachable")
			return
		}
		os.MkdirAll(filepath.Dir(p), 0700)
		writeFile(p, bytes.NewReader(b))
	}
	kind := http.DetectContentType(b)
	if !strings.HasPrefix(kind, "image/") {
		fail(w, http.StatusBadGateway, "not_a_picture")
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "private, max-age=604800")
	w.Write(b)
}

func (s *server) modSettingsPath(f string) (string, bool) {
	if !filepath.IsLocal(f) || !strings.HasSuffix(f, ".cfg") || strings.Count(f, "/") > 1 {
		return "", false
	}
	p := filepath.Join(s.mods.config(), f)
	real, err := filepath.EvalSymlinks(p)
	base, e := filepath.EvalSymlinks(s.mods.config())
	return p, err == nil && e == nil && strings.HasPrefix(real, base+"/")
}

func (s *server) getModSettings(w http.ResponseWriter, r *http.Request, _ *Admin) {
	p, valid := s.modSettingsPath(r.URL.Query().Get("file"))
	if !valid {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	b, err := os.ReadFile(p)
	if err != nil || !json.Valid(b) {
		fail(w, http.StatusConflict, "mod_settings_form")
		return
	}
	reply(w, map[string]any{"values": json.RawMessage(b)})
}

// getModList is a text for players: what they have to install.
func (s *server) getModList(w http.ResponseWriter, r *http.Request, _ *Admin) {
	b := &strings.Builder{}
	b.WriteString("Mods needed for this server. Install them with the Satisfactory Mod Manager (https://smm.ficsit.app).\r\n\r\n")
	for _, m := range installedIn(s.mods.dir()) {
		if m.Both {
			fmt.Fprintf(b, "%s %s  https://ficsit.app/mod/%s\r\n", m.Name, m.Version, m.Reference)
		}
	}
	w.Header().Set("Content-Disposition", `attachment; filename="mods.txt"`)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	io.WriteString(w, b.String())
}

func (s *server) uploadMod(w http.ResponseWriter, r *http.Request, a *Admin) {
	dir := filepath.Join(s.mods.store(), "own")
	if err := os.MkdirAll(dir, 0700); err != nil {
		oops(w, err)
		return
	}
	tmp := filepath.Join(dir, ".upload-"+newID())
	defer os.Remove(tmp)
	if err := writeFile(tmp, http.MaxBytesReader(w, r.Body, 1<<30)); err != nil {
		oops(w, err)
		return
	}
	z, err := zip.OpenReader(tmp)
	if err != nil {
		fail(w, http.StatusBadRequest, "not_a_mod")
		return
	}
	defer z.Close()
	ref := ""
	var plugin *uplugin
	for _, f := range z.File {
		n, found := strings.CutSuffix(f.Name, ".uplugin")
		if !found || !modReference.MatchString(n) {
			continue
		}
		if in, err := f.Open(); err == nil {
			b, _ := io.ReadAll(io.LimitReader(in, 1<<20))
			in.Close()
			if p, err := readPlugin(b); err == nil {
				ref, plugin = n, p
			}
		}
	}
	if ref == "" || !slices.ContainsFunc(z.File, func(f *zip.File) bool {
		return strings.HasPrefix(f.Name, "Binaries/Linux/") || strings.HasPrefix(f.Name, "Content/Paks/LinuxServer/")
	}) {
		fail(w, http.StatusBadRequest, "not_a_mod")
		return
	}
	if err := os.Rename(tmp, filepath.Join(dir, ref+".zip")); err != nil {
		oops(w, err)
		return
	}
	want := slices.DeleteFunc(s.mods.wanted(), func(x wantedMod) bool { return x.Reference == ref })
	want = append(want, wantedMod{Reference: ref, Name: cmp.Or(plugin.FriendlyName, ref), Own: true})
	for _, d := range describe(ref, plugin).Needs { // libraries come from the catalogue
		if !d.Optional && !slices.ContainsFunc(want, func(x wantedMod) bool { return x.Reference == d.Mod }) {
			want = append(want, wantedMod{Reference: d.Mod, Name: d.Mod})
		}
	}
	if err := s.mods.start(want, false, nil); err != nil {
		oops(w, err)
		return
	}
	s.log(a, "mod_upload", "%s", ref)
	reply(w, ok)
}
