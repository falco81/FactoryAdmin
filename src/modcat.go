package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A copy of the whole catalogue on the disk: information about all mods and their pictures. It makes
// categories, counts and searching possible and keeps working while ficsit.app does not. It is
// refreshed by hand or by a plan.

const (
	catalogueOption = "catalogue_options"
	catalogueResume = "catalogue_running"
	catalogueLast   = "catalogue_last"
	catalogueOld    = 24 * time.Hour // then it is read again when somebody looks at it
	cataloguePage   = 100
	catalogueAtOnce = 4
	picturesGiveUp  = 15 // failures in a row
	popularMods     = 60
	pictureLargest  = 8 << 20
	noPicture       = ".none"
	pictureMark     = ".mark"
)

// catalogueMod is one mod in the copy.
type catalogueMod struct {
	ID         string    `json:"id"` // the reference
	Name       string    `json:"name"`
	Text       string    `json:"text"`
	Logo       string    `json:"logo"`
	Authors    []string  `json:"authors"`
	Tags       []string  `json:"tags"`
	Kind       string    `json:"kind"`
	Version    string    `json:"version"`
	Server     bool      `json:"server"` // has a version for a Linux server
	Both       bool      `json:"both"`   // players need it too
	State      string    `json:"works"`  // Works, Damaged, Broken or empty
	Downloads  int64     `json:"downloads"`
	Popularity int64     `json:"popularity"`
	Hotness    int64     `json:"hotness"`
	Created    time.Time `json:"created"`
	Updated    time.Time `json:"updated"`
	rank       int
}

type modCopy struct {
	Time time.Time       `json:"time"`
	Mods []*catalogueMod `json:"mods"`
}

type catalogueOptions struct {
	Pictures bool `json:"pictures"` // not only information
	Again    bool `json:"again"`    // also look whether pictures that are here have changed
}

// catalogueRun is the state of one refresh. The page shows it as a progress bar.
type catalogueRun struct {
	State   string    `json:"state"` // list, pictures, done, stopped or failed
	Auto    bool      `json:"auto"`
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	Mods    int       `json:"mods"`
	New     int       `json:"new"`     // mods that were not here
	Changed int       `json:"changed"` // mods with another version or description
	Done    int       `json:"done"`
	Whole   int       `json:"whole"`
	Bytes   int64     `json:"bytes"`
	Made    int       `json:"made"`
	Same    int       `json:"same"`
	None    int       `json:"none"`
	Failed  int       `json:"failed"`
	Name    string    `json:"name"`
	Error   string    `json:"error,omitempty"`
	Detail  string    `json:"detail,omitempty"`
}

func (r *catalogueRun) active() bool { return r != nil && (r.State == "list" || r.State == "pictures") }

type modCatalogue struct {
	srv *server

	reading sync.Mutex // one download of the list at a time

	mu     sync.Mutex
	copy   *modCopy
	run    *catalogueRun
	stop   context.CancelFunc
	sent   time.Time
	behind bool // a quiet refresh is running
}

/* ---- categories ---- */

// kindTags are tags of ficsit.app in the order in which they decide. Tags such as multiplayer or
// vanilla-friendly say nothing about a category.
var kindTags = []struct{ kind, tags string }{
	{"library", "library"}, {"content", "overhaul"}, {"cheats", "cheats"}, {"vehicles", "vehicles"}, {"power", "power"},
	{"logistics", "logistics belts pipes storage"}, {"decoration", "decoration"}, {"building", "architecture buildgun blueprints"},
	{"production", "machines recipes alternates fluids sink"}, {"equipment", "equipment weapons inventory mobility player customizer"},
	{"world", "creatures nature level exploration resources weather seasonal"}, {"server", "server"}, {"interface", "stats camera icons"},
	{"content", "expansion mam items"}, {"library", "api developer-utility"},
}

// modKinds are looked for in the name, and in the description of mods without tags.
var modKinds = []struct {
	kind  string
	words *regexp.Regexp
}{
	{"library", regexp.MustCompile(`\b(librar(y|ies)|api|framework|dependency|modding tools?)\b`)},
	{"cheats", regexp.MustCompile(`\b(cheat\w*|creative|infinite|unlimited|god ?mode|free build\w*|no cost)\b`)},
	{"trains", regexp.MustCompile(`\b(trains?|railways?|rails?|locomotives?|wagons?)\b`)},
	{"vehicles", regexp.MustCompile(`\b(vehicles?|trucks?|cars?|tractors?|explorer|drones?|aircraft|planes?|helicopters?|transportation|hover ?pack|jet ?pack)\b`)},
	{"power", regexp.MustCompile(`\b(power|energy|electric\w*|generators?|batter(y|ies)|nuclear|reactors?|solar|wind ?turbines?|turbines?)\b`)},
	{"logistics", regexp.MustCompile(`\b(logistics?|conveyors?|belts?|splitters?|mergers?|pipes?|pipelines?|storage|containers?|lifts?|sorting|teleport\w*)\b`)},
	{"production", regexp.MustCompile(`\b(production|machines?|miners?|mining|smelt\w*|assembl\w*|constructors?|manufactur\w*|factor(y|ies)|automation|recipes?|refiner(y|ies)|crafting|extractors?)\b`)},
	{"decoration", regexp.MustCompile(`\b(decorat\w*|cosmetics?|aesthetics?|lights?|lighting|signs?|paint\w*|colou?rs?|skins?|furniture|textures?)\b`)},
	{"building", regexp.MustCompile(`\b(build\w*|architecture|foundations?|walls?|structures?|beams?|blueprints?|construction|doors?|roofs?)\b`)},
	{"equipment", regexp.MustCompile(`\b(equipment|weapons?|tools?|armou?r|guns?|suit|combat|inventory|items?)\b`)},
	{"world", regexp.MustCompile(`\b(world|maps?|terrain|creatures?|animals?|enem(y|ies)|wildlife|weather|environment|resource nodes?|biomes?|exploration)\b`)},
	{"interface", regexp.MustCompile(`\b(ui|gui|hud|interface|menus?|widgets?|overlays?|minimap|sounds?|audio|music|chat)\b`)},
	{"server", regexp.MustCompile(`\b(servers?|admin\w*|performance|optimi[sz]\w*|monitoring|discord)\b`)},
	{"comfort", regexp.MustCompile(`\b(qol|quality[ -]of[ -]life|convenien\w*|utilit(y|ies)|tweaks?|gameplay|balanc\w*)\b`)},
	{"content", regexp.MustCompile(`\b(content|progression|tiers?|milestones?|overhaul|expansion)\b`)},
}

var trainWords = modKinds[2].words

func kindOfMod(tags []string, name, text string) string {
	plain := func(s string) string { return strings.ToLower(strings.NewReplacer("-", " ", "_", " ").Replace(s)) }
	has := func(list string) bool {
		return slices.ContainsFunc(strings.Fields(list), func(t string) bool { return slices.Contains(tags, t) })
	}
	if len(tags) > 5 && has("expansion") { // a bit of everything
		return "content"
	}
	for _, k := range kindTags {
		if !has(k.tags) {
			continue
		}
		if k.kind == "vehicles" && trainWords.MatchString(plain(name+" "+text)) || k.kind == "logistics" && trainWords.MatchString(plain(name)) {
			return "trains"
		}
		return k.kind
	}
	in := []string{name, text}
	if has("qol rebalance accessibility") {
		in = in[:1]
	}
	for _, x := range in {
		for _, k := range modKinds {
			if k.words.MatchString(plain(x)) {
				return k.kind
			}
		}
	}
	if len(in) == 1 {
		return "comfort"
	}
	return "other"
}

// sortOut fills in what is not stored.
func (c *modCopy) sortOut() {
	slices.SortStableFunc(c.Mods, func(a, b *catalogueMod) int { return cmp.Compare(b.Popularity, a.Popularity) })
	n := 0
	for _, m := range c.Mods {
		m.Kind = kindOfMod(m.Tags, m.Name, m.Text)
		m.rank = popularMods
		if n < popularMods && m.fits() {
			m.rank = n
			n++
		}
	}
}

// fits tells whether a mod is worth offering for this server.
func (m *catalogueMod) fits() bool { return m.Server && m.State != "Broken" }

/* ---- the copy ---- */

func (c *modCatalogue) dir() string  { return filepath.Join(c.srv.mods.store(), "pictures") }
func (c *modCatalogue) file() string { return filepath.Join(c.srv.mods.store(), "catalogue.json") }

// known returns the copy without asking ficsit.app, or nil.
func (c *modCatalogue) known() *modCopy {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.copy == nil {
		b, err := os.ReadFile(c.file())
		x := &modCopy{}
		if err != nil || json.Unmarshal(b, x) != nil || len(x.Mods) == 0 {
			return nil
		}
		x.sortOut()
		c.copy = x
	}
	return c.copy
}

const catalogueAll = `query($f: ModFilter){ getMods(filter:$f){ count mods { name mod_reference short_description logo downloads popularity hotness created_at last_version_date tags { name } compatibility { EA { state } } authors { role user { username } } latestVersions { release { version required_on_remote targets { targetName } } } } } }`

// catalogueItem is a mod as the catalogue tells it.
type catalogueItem struct {
	Name             string
	ModReference     string  `json:"mod_reference"`
	ShortDescription string  `json:"short_description"`
	Logo             *string `json:"logo"`
	Downloads        int64
	Popularity       int64
	Hotness          int64
	CreatedAt        time.Time  `json:"created_at"`
	LastVersionDate  *time.Time `json:"last_version_date"`
	Tags             []struct{ Name string }
	Compatibility    *struct{ EA *struct{ State string } }
	Authors          []struct {
		Role string
		User *struct{ Username string }
	}
	LatestVersions *struct {
		Release *struct {
			Version          string
			RequiredOnRemote bool `json:"required_on_remote"`
			Targets          []struct{ TargetName string }
		}
	}
}

func (x *catalogueItem) mod() *catalogueMod {
	m := &catalogueMod{ID: x.ModReference, Name: cleanText(x.Name), Text: cleanText(x.ShortDescription), Authors: []string{}, Tags: []string{}, Downloads: x.Downloads, Popularity: x.Popularity, Hotness: x.Hotness, Created: x.CreatedAt}
	if x.Logo != nil {
		m.Logo = *x.Logo
	}
	if x.LastVersionDate != nil {
		m.Updated = *x.LastVersionDate
	}
	for _, t := range x.Tags {
		if g := strings.TrimSpace(t.Name); g != "" {
			m.Tags = append(m.Tags, g)
		}
	}
	for _, a := range x.Authors {
		if a.User == nil {
			continue
		}
		if a.Role == "creator" {
			m.Authors = append([]string{a.User.Username}, m.Authors...)
		} else {
			m.Authors = append(m.Authors, a.User.Username)
		}
	}
	if x.Compatibility != nil && x.Compatibility.EA != nil {
		m.State = x.Compatibility.EA.State
	}
	if x.LatestVersions != nil && x.LatestVersions.Release != nil {
		v := x.LatestVersions.Release
		m.Version, m.Both = v.Version, v.RequiredOnRemote
		for _, t := range v.Targets {
			m.Server = m.Server || t.TargetName == modTarget
		}
	}
	return m
}

// read downloads the list of all mods and keeps it. A list that is not whole is thrown away.
func (c *modCatalogue) read(ctx context.Context, step func(done, whole int)) (*modCopy, error) {
	out, seen := &modCopy{Time: time.Now().UTC()}, map[string]bool{}
	for offset, whole := 0, 1; offset < whole; offset += cataloguePage {
		var a struct {
			GetMods struct {
				Count int
				Mods  []*catalogueItem
			}
		}
		var err error
		for try := 1; try <= 3; try++ {
			if err = graph(ctx, catalogueAll, map[string]any{"f": map[string]any{"limit": cataloguePage, "offset": offset, "order_by": "created_at", "order": "asc"}}, &a); err == nil || ctx.Err() != nil {
				break
			}
			select {
			case <-ctx.Done():
			case <-time.After(time.Duration(try) * time.Second):
			}
		}
		if err != nil {
			return nil, err
		}
		whole = a.GetMods.Count
		if len(a.GetMods.Mods) == 0 && offset < whole {
			return nil, catalogueFail(errors.New("the list of mods is not complete"))
		}
		for _, x := range a.GetMods.Mods {
			if modReference.MatchString(x.ModReference) && !seen[x.ModReference] {
				seen[x.ModReference] = true
				out.Mods = append(out.Mods, x.mod())
			}
		}
		step(min(offset+cataloguePage, whole), whole)
	}
	if len(out.Mods) == 0 {
		return nil, catalogueFail(errors.New("the list of mods is empty"))
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(c.srv.mods.store(), 0700); err != nil {
		return nil, err
	}
	if err := writeFile(c.file(), bytes.NewReader(b)); err != nil {
		return nil, err
	}
	out.sortOut()
	c.mu.Lock()
	c.copy = out
	c.mu.Unlock()
	return out, nil
}

// list returns the copy. The first time it is downloaded, an old one is refreshed behind the scenes.
func (c *modCatalogue) list(ctx context.Context) (*modCopy, error) {
	if l := c.known(); l != nil {
		if time.Since(l.Time) > catalogueOld {
			c.refresh()
		}
		return l, nil
	}
	c.reading.Lock()
	defer c.reading.Unlock()
	if l := c.known(); l != nil {
		return l, nil
	}
	return c.read(ctx, func(int, int) {})
}

// refresh reads the information again without bothering anybody.
func (c *modCatalogue) refresh() {
	c.mu.Lock()
	busy := c.behind || c.run.active()
	c.behind = true
	c.mu.Unlock()
	if busy {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		c.reading.Lock()
		_, err := c.read(ctx, func(int, int) {})
		c.reading.Unlock()
		if err != nil {
			log.Printf("catalogue of mods: %v", err)
			time.Sleep(time.Minute) // do not ask again with every look
		} else {
			c.srv.hub.broadcast("mods", nil)
		}
		c.mu.Lock()
		c.behind = false
		c.mu.Unlock()
	}()
}

// about returns what the copy knows about some mods.
func (c *modCatalogue) about(refs []string) map[string]*catalogueMod {
	out := map[string]*catalogueMod{}
	if len(refs) == 0 {
		return out
	}
	l := c.known()
	if l == nil {
		c.refresh()
		return out
	}
	for _, m := range l.Mods {
		if slices.Contains(refs, m.ID) {
			out[m.ID] = m
		}
	}
	return out
}

/* ---- searching ---- */

type catalogueQuery struct {
	Words         []string
	Kind, Tag, By string
	All           bool // also what cannot run on this server
}

func (q *catalogueQuery) matches(m *catalogueMod) bool {
	text := strings.ToLower(m.Name + " " + m.ID + " " + m.Text + " " + strings.Join(m.Tags, " ") + " " + strings.Join(m.Authors, " "))
	return (q.All || m.fits()) && !slices.ContainsFunc(q.Words, func(w string) bool { return !strings.Contains(text, w) })
}

func plainName(s string) string { return strings.TrimLeft(strings.ToLower(s), " .,-_!?*([{<'\"#~+") }

// pick returns matching mods in their order, with numbers of mods in categories and tags.
func (q *catalogueQuery) pick(list []*catalogueMod) (out []*catalogueMod, kinds, tags map[string]int) {
	out, kinds, tags = []*catalogueMod{}, map[string]int{}, map[string]int{}
	for _, m := range list {
		if !q.matches(m) {
			continue
		}
		known, in := m.rank < popularMods, q.Tag == "" || slices.Contains(m.Tags, q.Tag)
		if in {
			kinds[m.Kind]++
			kinds["all"]++
			if known {
				kinds["known"]++
			}
		}
		if q.Kind == "" || q.Kind == m.Kind || q.Kind == "known" && known {
			for _, t := range m.Tags {
				tags[t]++
			}
			if in {
				out = append(out, m)
			}
		}
	}
	first := func(m *catalogueMod) int { // names before descriptions
		n := strings.ToLower(m.Name + " " + m.ID)
		if slices.ContainsFunc(q.Words, func(w string) bool { return !strings.Contains(n, w) }) {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(out, func(a, b *catalogueMod) int {
		switch q.By {
		case "downloads":
			return cmp.Compare(b.Downloads, a.Downloads)
		case "hot":
			return cmp.Compare(b.Hotness, a.Hotness)
		case "new":
			return b.Created.Compare(a.Created)
		case "updated":
			return b.Updated.Compare(a.Updated)
		case "name":
			return cmp.Compare(plainName(a.Name), plainName(b.Name))
		}
		return cmp.Or(cmp.Compare(first(a), first(b)), cmp.Compare(b.Popularity, a.Popularity))
	})
	return out, kinds, tags
}

func (s *server) getModCatalogue(w http.ResponseWriter, r *http.Request, _ *Admin) {
	q := r.URL.Query()
	cq := catalogueQuery{Words: strings.Fields(strings.ToLower(q.Get("q"))), Kind: q.Get("kind"), Tag: q.Get("tag"), By: q.Get("by"), All: q.Get("all") == "1"}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	l, err := s.catalogue.list(ctx)
	if err != nil {
		oops(w, err)
		return
	}
	items, kinds, tags := cq.pick(l.Mods)
	from, _ := strconv.Atoi(q.Get("from"))
	from = max(0, min(from, len(items)))
	replyPacked(w, r, map[string]any{"total": len(items), "all": len(l.Mods), "kinds": kinds, "tags": tags, "items": items[from:min(len(items), from+24)], "time": l.Time})
}

/* ---- pictures ---- */

var pictureHost = regexp.MustCompile(`^https://([a-z0-9-]+\.)*ficsit\.(app|dev)/`)

func (c *modCatalogue) picture(addr string) string {
	sum := sha256.Sum256([]byte(addr))
	return filepath.Join(c.dir(), hex.EncodeToString(sum[:16]))
}

func there(p string) bool { _, err := os.Stat(p); return err == nil }

// markOf is what changes with every new upload of a picture.
func markOf(r *http.Response) string {
	return cmp.Or(r.Header.Get("X-Bz-File-Id"), r.Header.Get("ETag"))
}

// fetchPicture downloads a picture, or only asks whether the one that is here is still the same.
// The result is made, same or none.
func (c *modCatalogue) fetchPicture(ctx context.Context, addr string) (string, int64, error) {
	if !pictureHost.MatchString(addr) || len(addr) > 500 {
		return "none", 0, nil
	}
	p := c.picture(addr)
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return "none", 0, nil
	}
	r.Header.Set("User-Agent", "FactoryAdmin/"+version)
	if mark, err := os.ReadFile(p + pictureMark); err == nil && there(p) {
		// The store of pictures does not answer conditional requests, but it names every upload.
		q := r.Clone(ctx)
		q.Method = http.MethodHead
		if res, err := catalogueClient.Do(q); err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK && markOf(res) == string(mark) {
				return "same", 0, nil
			}
		}
	}
	res, err := catalogueClient.Do(r)
	if err != nil {
		return "", 0, catalogueFail(err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		if there(p) { // better an old one than none
			return "same", 0, nil
		}
		return "none", 0, c.without(p)
	case res.StatusCode != http.StatusOK:
		return "", 0, catalogueFail(errors.New(res.Status))
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, pictureLargest+1))
	if err != nil {
		return "", 0, catalogueFail(err)
	}
	if len(b) > pictureLargest || !strings.HasPrefix(http.DetectContentType(b), "image/") {
		return "none", int64(len(b)), c.without(p)
	}
	if err := os.MkdirAll(c.dir(), 0700); err != nil {
		return "", 0, err
	}
	state := "made"
	if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, b) {
		state = "same"
	} else if err := writeFile(p, bytes.NewReader(b)); err != nil {
		return "", 0, err
	}
	os.Remove(p + noPicture)
	if mark := markOf(res); mark != "" {
		err = writeFile(p+pictureMark, strings.NewReader(mark))
	} else {
		os.Remove(p + pictureMark)
	}
	return state, int64(len(b)), err
}

func (c *modCatalogue) without(p string) error {
	if err := os.MkdirAll(c.dir(), 0700); err != nil {
		return err
	}
	return writeFile(p+noPicture, bytes.NewReader(nil))
}

// getModPicture passes on a picture of the catalogue, so that the browser talks only to this server.
func (s *server) getModPicture(w http.ResponseWriter, r *http.Request, _ *Admin) {
	addr := r.URL.Query().Get("url")
	if !pictureHost.MatchString(addr) || len(addr) > 500 {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	p := s.catalogue.picture(addr)
	if !there(p) && !there(p+noPicture) {
		if _, _, err := s.catalogue.fetchPicture(r.Context(), addr); err != nil {
			fail(w, http.StatusBadGateway, "mods_unreachable")
			return
		}
	}
	b, err := os.ReadFile(p)
	if err != nil {
		fail(w, http.StatusNotFound, "not_a_picture")
		return
	}
	changed := time.Time{}
	if i, err := os.Stat(p); err == nil {
		changed = i.ModTime()
	}
	w.Header().Set("Content-Type", http.DetectContentType(b))
	w.Header().Set("Cache-Control", "private, no-cache") // the picture of a mod may change
	http.ServeContent(w, r, "", changed, bytes.NewReader(b))
}

// missing are pictures to download, those of the most popular mods first.
func (c *modCatalogue) missing(l *modCopy, again bool) (out []*catalogueMod) {
	for _, m := range l.Mods {
		if p := c.picture(m.Logo); m.Logo != "" && (again || !there(p) && !there(p+noPicture)) {
			out = append(out, m)
		}
	}
	return out
}

// clean removes pictures that no mod uses any more.
func (c *modCatalogue) clean(l *modCopy) {
	keep := map[string]bool{}
	for _, m := range l.Mods {
		keep[filepath.Base(c.picture(m.Logo))] = true
	}
	files, _ := os.ReadDir(c.dir())
	for _, f := range files {
		name := strings.TrimSuffix(strings.TrimSuffix(f.Name(), noPicture), pictureMark)
		if len(name) == 32 && !keep[name] {
			os.Remove(filepath.Join(c.dir(), f.Name()))
		}
	}
}

/* ---- the refresh ---- */

func (c *modCatalogue) options() catalogueOptions {
	o := catalogueOptions{Pictures: true, Again: true}
	c.srv.db.jsonOption(catalogueOption, &o)
	return o
}

func (c *modCatalogue) progress() *catalogueRun {
	c.mu.Lock()
	run := c.run
	c.mu.Unlock()
	if run != nil {
		return run
	}
	last := &catalogueRun{}
	if c.srv.db.jsonOption(catalogueLast, last); last.State == "" {
		return nil
	}
	return last
}

// change replaces the state of the run and tells the pages about it, at most four times a second.
func (c *modCatalogue) change(f func(*catalogueRun)) {
	c.mu.Lock()
	run := *c.run
	f(&run)
	tell := run.State != c.run.State || time.Since(c.sent) > 250*time.Millisecond
	c.run = &run
	if tell {
		c.sent = time.Now()
	}
	c.mu.Unlock()
	if tell {
		c.srv.hub.broadcast("catalogue", run)
	}
}

// start begins a refresh. It goes on after a restart of the service.
func (c *modCatalogue) start(o catalogueOptions, auto bool) bool {
	c.mu.Lock()
	if c.run.active() {
		c.mu.Unlock()
		return false
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &catalogueRun{State: "list", Auto: auto, Start: time.Now().UTC()}
	c.run, c.stop = run, cancel
	c.mu.Unlock()
	logErr("catalogue of mods", c.srv.db.setJSONOption(catalogueResume, map[string]bool{"on": true, "auto": auto, "pictures": o.Pictures, "again": o.Again}))
	c.srv.hub.broadcast("catalogue", run)
	go func() {
		defer cancel()
		err := c.work(ctx, o)
		c.finish(ctx, err)
	}()
	return true
}

func (c *modCatalogue) finish(ctx context.Context, err error) {
	c.change(func(r *catalogueRun) {
		r.State, r.End, r.Name = "done", time.Now().UTC(), ""
		if ctx.Err() != nil {
			r.State = "stopped"
		} else if err != nil {
			r.State = "failed"
			r.Error, r.Detail = codeOf(err)
		}
	})
	r := c.progress()
	logErr("catalogue of mods", errors.Join(c.srv.db.setJSONOption(catalogueLast, r), c.srv.db.setOption(catalogueResume, "")))
	log.Printf("catalogue of mods: %s, %d mods, %d new, %d changed, %d pictures downloaded, %d failed %s", r.State, r.Mods, r.New, r.Changed, r.Made, r.Failed, r.Detail)
	c.srv.hub.broadcast("mods", nil)
}

func (c *modCatalogue) work(ctx context.Context, o catalogueOptions) error {
	old := map[string]*catalogueMod{}
	if l := c.known(); l != nil {
		for _, m := range l.Mods {
			old[m.ID] = m
		}
	}
	c.reading.Lock()
	l, err := c.read(ctx, func(done, whole int) { c.change(func(r *catalogueRun) { r.Done, r.Whole = done, whole }) })
	c.reading.Unlock()
	if err != nil {
		return err
	}
	todo := []*catalogueMod{}
	if o.Pictures {
		todo = c.missing(l, o.Again)
	}
	c.change(func(r *catalogueRun) {
		r.State, r.Done, r.Whole, r.Mods = "pictures", 0, len(todo), len(l.Mods)
		for _, m := range l.Mods {
			if was := old[m.ID]; was == nil && len(old) > 0 {
				r.New++
			} else if was != nil && (was.Version != m.Version || was.Text != m.Text || was.Name != m.Name || was.Logo != m.Logo) {
				r.Changed++
			}
		}
	})
	if len(todo) == 0 {
		return nil
	}
	if err := os.MkdirAll(c.dir(), 0700); err != nil {
		return err
	}
	inner, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	work, bad := make(chan *catalogueMod), 0
	var all sync.WaitGroup
	for range catalogueAtOnce {
		all.Go(func() {
			for m := range work {
				c.change(func(r *catalogueRun) { r.Name = m.Name })
				state, n, err := "", int64(0), error(nil)
				if freeSpace(c.dir()) < spareSpace {
					cancel(updateFail("bak_space", nil))
				} else {
					state, n, err = c.fetchPicture(inner, m.Logo)
				}
				if inner.Err() != nil {
					continue
				}
				giveUp := false
				c.change(func(r *catalogueRun) { // under the lock, so bad is safe too
					r.Done++
					r.Bytes += n
					if err != nil {
						r.Failed++
						bad++
						giveUp = bad >= picturesGiveUp
						return
					}
					bad = 0
					switch state {
					case "made":
						r.Made++
					case "same":
						r.Same++
					default:
						r.None++
					}
				})
				if err != nil {
					log.Printf("picture of mod %s: %v", m.ID, err)
				}
				if giveUp {
					cancel(err)
				}
			}
		})
	}
	for _, m := range todo {
		select {
		case work <- m:
		case <-inner.Done():
		}
		if inner.Err() != nil {
			break
		}
	}
	close(work)
	all.Wait()
	if inner.Err() != nil {
		return context.Cause(inner)
	}
	c.clean(l)
	return nil
}

// planned starts a refresh by the plan, or one that a restart of the service interrupted.
func (c *modCatalogue) planned(now time.Time) {
	r := c.progress()
	if r.active() {
		return
	}
	var on struct {
		On, Auto bool
		catalogueOptions
	}
	if c.srv.db.jsonOption(catalogueResume, &on); on.On {
		c.start(on.catalogueOptions, on.Auto)
		return
	}
	var last *found
	if r != nil {
		last = &found{Time: r.Start, Error: r.Error}
	}
	if c.srv.db.plan("catalogue").due(now, last) {
		c.start(c.options(), true)
	}
}

func (s *server) getCatalogueState(w http.ResponseWriter, _ *http.Request, _ *Admin) {
	out := map[string]any{"options": s.catalogue.options(), "run": s.catalogue.progress(), "mods": 0, "pictures": 0, "have": 0, "none": 0}
	if l := s.catalogue.known(); l != nil {
		pictures, have, none := 0, 0, 0
		for _, m := range l.Mods {
			if m.Logo == "" {
				continue
			}
			pictures++
			if p := s.catalogue.picture(m.Logo); there(p) {
				have++
			} else if there(p + noPicture) {
				none++
			}
		}
		out["mods"], out["time"], out["pictures"], out["have"], out["none"] = len(l.Mods), l.Time, pictures, have, none
	}
	reply(w, out)
}

func (s *server) postCatalogueState(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		Action string
		catalogueOptions
	}
	if !readJSON(w, r, &in) {
		return
	}
	switch in.Action {
	case "options", "start":
		if err := s.db.setJSONOption(catalogueOption, in.catalogueOptions); err != nil {
			oops(w, err)
			return
		}
		if in.Action == "options" {
			break
		}
		if !s.catalogue.start(in.catalogueOptions, false) {
			fail(w, http.StatusConflict, "catalogue_busy")
			return
		}
		s.log(a, "mods_catalogue", "")
	case "stop":
		s.catalogue.mu.Lock()
		stop := s.catalogue.stop
		s.catalogue.mu.Unlock()
		if stop != nil {
			stop()
		}
	default:
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	reply(w, ok)
}
