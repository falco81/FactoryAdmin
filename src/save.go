package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"strings"
	"time"
	"unicode/utf16"
)

// Reading of saved games. The header says which game it is. The body holds every building with its
// class, name and place, which is what the pages Map, World and Factory show without any mod.
//
// Only what these pages need is decoded, everything else is skipped by its size. A save from a
// newer game with an unknown detail therefore loses that detail and not the whole picture.

const (
	saveCompressed   = 21
	saveSublevels    = 29
	saveUE5          = 37
	saveWorldParts   = 38
	saveLightVersion = 48
	saveObjectFlags  = 49
	saveLevelVersion = 51
	saveVersionData  = 53
	saveNewBuiltBy   = 57
	ue5FullTagTypes  = 1012

	chunkTag     = 0x9E2A83C1
	maxSaveBody  = 3 << 30
	noTicks      = 621355968000000000 // .NET ticks at the start of the Unix time
	maxSaveFiles = 512 << 20
)

// saveHead is the readable beginning of a saved game.
type saveHead struct {
	Header   int       `json:"-"`
	Version  int       `json:"version"`
	Build    int       `json:"build"`
	Name     string    `json:"-"`
	Map      string    `json:"map"`
	Options  string    `json:"-"`
	Session  string    `json:"session"`
	Seconds  int       `json:"seconds"`
	Time     time.Time `json:"saved"`
	Modded   bool      `json:"modded"`
	Creative bool      `json:"creative"`
	ID       string    `json:"-"`
	Mods     []saveMod `json:"mods,omitempty"`
}

type saveMod struct {
	Reference string `json:"Reference"`
	Name      string `json:"Name"`
	Version   string `json:"Version"`
}

var errSave = errors.New("this is not a saved game of Satisfactory")

// bin reads little-endian values. A read past the end sets bad and gives zeros.
type bin struct {
	b   []byte
	at  int
	bad bool
}

func (r *bin) take(n int) []byte {
	if n < 0 || r.at+n > len(r.b) || r.at+n < r.at {
		r.bad = true
		r.at = len(r.b)
		return make([]byte, max(0, min(n, 64)))
	}
	v := r.b[r.at : r.at+n]
	r.at += n
	return v
}
func (r *bin) u8() int    { return int(r.take(1)[0]) }
func (r *bin) i32() int   { return int(int32(binary.LittleEndian.Uint32(r.take(4)))) }
func (r *bin) i64() int64 { return int64(binary.LittleEndian.Uint64(r.take(8))) }
func (r *bin) f32() float64 {
	return float64(math.Float32frombits(binary.LittleEndian.Uint32(r.take(4))))
}
func (r *bin) f64() float64 { return math.Float64frombits(binary.LittleEndian.Uint64(r.take(8))) }

func (r *bin) str() string {
	n := r.i32()
	switch {
	case n == 0 || r.bad:
		return ""
	case n > 0:
		b := r.take(n)
		if r.bad {
			return ""
		}
		return string(b[:n-1])
	}
	if n < -(1 << 24) {
		r.bad = true
		return ""
	}
	b := r.take(-n * 2)
	if r.bad {
		return ""
	}
	u := make([]uint16, -n-1)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[i*2:])
	}
	return string(utf16.Decode(u))
}

// ref reads a reference to an object and returns its path.
func (r *bin) ref() string { r.str(); return r.str() }

func (r *bin) head() (*saveHead, error) {
	h := &saveHead{Header: r.i32(), Version: r.i32(), Build: r.i32()}
	if r.bad || h.Header < 5 || h.Header > 200 || h.Version < 0 || h.Version > 10000 || h.Build < 0 {
		return nil, errSave
	}
	if h.Header >= 14 {
		h.Name = r.str()
	}
	h.Map, h.Options, h.Session, h.Seconds = r.str(), r.str(), r.str(), r.i32()
	h.Time = time.Unix(0, 0).UTC().Add(time.Duration(0))
	if t := r.i64(); t > noTicks {
		h.Time = time.UnixMilli((t - noTicks) / 10000).UTC()
	}
	r.u8()
	if h.Header >= 7 {
		r.i32()
	}
	if h.Header >= 8 {
		var m struct{ Mods []saveMod }
		if json.Unmarshal([]byte(r.str()), &m) == nil {
			h.Mods = m.Mods
		}
		h.Modded = r.i32() != 0
	}
	if h.Header >= 10 {
		h.ID = r.str()
	}
	if h.Header >= 11 {
		r.i32()
	}
	if h.Header >= 12 && r.i32() != 0 {
		r.take(16)
	}
	if h.Header >= 13 {
		h.Creative = r.i32() == 1
	}
	if r.bad || h.Map == "" || h.Session == "" {
		return nil, errSave
	}
	return h, nil
}

// saveInfoOf reads only the header, which is quick for large files too.
func saveInfoOf(p string) (*saveHead, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return nil, err
	}
	return (&bin{b: b}).head()
}

type chunk struct{ from, packed, full int }

func (r *bin) chunks() ([]chunk, error) {
	out, total := []chunk{}, 0
	for r.at < len(r.b) {
		h := r.take(24)
		if r.bad || binary.LittleEndian.Uint32(h) != chunkTag {
			return nil, errors.New("the saved game is damaged")
		}
		if binary.LittleEndian.Uint32(h[4:]) != 0 {
			r.take(1) // the kind of compression
		}
		full := binary.LittleEndian.Uint64(r.take(8))
		packed := binary.LittleEndian.Uint64(r.take(8))
		r.take(8)
		if r.bad || full > 1<<27 || packed > 1<<27 {
			return nil, errors.New("the saved game is damaged")
		}
		c := chunk{r.at, int(packed), int(full)}
		if r.take(c.packed); r.bad {
			return nil, errors.New("the saved game is not complete")
		}
		if total += c.full; total > maxSaveBody {
			return nil, errors.New("the saved game is too large")
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		return nil, errors.New("the saved game is not complete")
	}
	return out, nil
}

func (r *bin) inflate(c chunk) ([]byte, error) {
	z, err := zlib.NewReader(bytes.NewReader(r.b[c.from : c.from+c.packed]))
	if err != nil {
		return nil, err
	}
	out := make([]byte, c.full)
	if _, err := io.ReadFull(z, out); err != nil {
		return nil, err
	}
	return out, nil
}

// checkSave makes sure that a file is a whole saved game.
func checkSave(p string) (*saveHead, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	if fi.Size() > maxSaveFiles {
		return nil, errors.New("the saved game is too large")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	r := &bin{b: b}
	h, err := r.head()
	if err != nil {
		return nil, err
	}
	if h.Version < saveCompressed {
		return h, nil
	}
	list, err := r.chunks()
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		if _, err := r.inflate(c); err != nil {
			return nil, fmt.Errorf("the saved game is damaged: %w", err)
		}
	}
	return h, nil
}

func completeSave(p string) bool { _, err := checkSave(p); return err == nil }

/* ---- the world ---- */

// thing is one object of the world with a place.
type thing struct {
	Class string  // such as Build_ConstructorMk1_C
	Name  string  // the last part of its name, the same that Ficsit Remote Monitoring uses
	X, Y  float64 // centimetres, as in the game
	Z     float64
	Yaw   float64
	Text  string // the name that a player has given it
	On    *bool
	Extra string

	Turn [4]float32 // the whole rotation as a quaternion
	Line []float32  // belts, pipes and rails: points along the way in metres, from X, Y, Z
	Long float64    // height of a lift, length of a beam
	Ends [2]string  // power lines: names of both buildings

	Swatch string     // which of the colours of the factory it is painted with
	Paint  [2]tint    // its own colours, when it is painted with them
	Head   [4]float32 // how the upper end of a lift is turned
}

// tint is red, green and blue as the game counts with them.
type tint [3]float32

// world is what a saved game tells about the factory.
type world struct {
	Colours  [][2]tint // the first and the second colour of each swatch
	Head     *saveHead
	Things   []thing
	Light    []thing // foundations, walls and other parts without a life of their own
	Players  int
	Coupons  int64
	Points   int64
	Phase    string
	Unlocked []string
	Markers  []thing
	Names    map[string]string // names of trains
}

func shortName(p string) string {
	p = strings.Trim(p, "'\"") // a reference may be written as Class'/Game/…'
	if i := strings.LastIndexAny(p, ".:"); i >= 0 {
		p = p[i+1:]
	}
	return path.Base(p)
}

func (r *bin) versionData() (ue5 int) {
	r.i32()
	r.i32()
	ue5 = r.i32()
	r.i32()   // licensee version
	r.take(6) // engine version
	r.take(4) // its changelist
	r.str()   // its branch
	n := r.i32()
	r.take(max(0, n) * 20)
	return ue5
}

// readWorld decodes a saved game. It needs the format of update 8 or newer.
func readWorld(p string) (*world, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	f := &bin{b: b}
	h, err := f.head()
	if err != nil {
		return nil, err
	}
	w := &world{Head: h, Names: map[string]string{}}
	if h.Version < saveSublevels {
		return w, errOldSave
	}
	list, err := f.chunks()
	if err != nil {
		return nil, err
	}
	total := 0
	for _, c := range list {
		total += c.full
	}
	body := make([]byte, 0, total)
	for _, c := range list {
		part, err := f.inflate(c)
		if err != nil {
			return nil, err
		}
		body = append(body, part...)
	}
	r := &worldReader{bin: bin{b: body}, w: w, head: h.Version}
	r.i32()
	if h.Version >= saveUE5 {
		r.i32()
	}
	if h.Version >= saveVersionData {
		r.ue5 = r.versionData()
	}
	if h.Version >= saveWorldParts {
		for n := r.i32(); n > 0 && !r.bad; n-- {
			r.str()
			r.i32()
			r.i32()
			for m := r.i32(); m > 0 && !r.bad; m-- {
				r.str()
				r.i32()
			}
		}
	}
	levels := r.i32()
	for i := 0; i <= levels && !r.bad; i++ {
		last := i == levels
		if !last {
			r.str()
		}
		if err := r.level(last); err != nil {
			return nil, err
		}
	}
	if r.bad {
		return nil, errors.New("the saved game is damaged")
	}
	for i := range w.Things {
		if t := &w.Things[i]; t.Text == "" {
			t.Text = w.Names[t.Name]
		}
	}
	return w, nil
}

var errOldSave = errors.New("the saved game is from an old version, load it and save it again")

type worldReader struct {
	bin
	w        *world
	head     int
	ue5      int
	fullTags bool
}

func (r *worldReader) blob() []byte {
	n := r.i32()
	if r.head >= saveUE5 {
		r.i32()
	}
	return r.take(n)
}

type objectHead struct {
	class, name string
	actor       bool
	x, y, z     float64
	yaw         float64
	turn        [4]float32
	placed      bool
}

func (r *worldReader) level(persistent bool) error {
	toc, data := r.blob(), r.blob()
	version, ue5 := r.head, r.ue5
	if r.bad {
		return errors.New("the saved game is damaged")
	}
	if !persistent && r.head >= saveLevelVersion {
		version = r.i32()
	}
	if persistent {
		for n := r.i32(); n > 0 && !r.bad; n-- {
			r.str()
			r.refs()
		}
	} else {
		r.refs()
		if r.head >= saveVersionData && r.i32() >= 1 {
			ue5 = r.versionData()
		}
	}
	t := &bin{b: toc}
	n := t.i32()
	if n < 0 || n > len(toc) {
		return errors.New("the saved game is damaged")
	}
	list := make([]objectHead, 0, n)
	for i := 0; i < n && !t.bad; i++ {
		kind := t.i32()
		o := objectHead{class: shortName(t.str())}
		t.str()
		o.name = shortName(t.str())
		if version >= saveObjectFlags {
			t.i32()
		}
		if kind == 1 {
			o.actor = true
			t.i32()
			qx, qy, qz, qw := t.f32(), t.f32(), t.f32(), t.f32()
			o.yaw = math.Atan2(2*(qw*qz+qx*qy), 1-2*(qy*qy+qz*qz)) * 180 / math.Pi
			o.turn = [4]float32{float32(qx), float32(qy), float32(qz), float32(qw)}
			o.x, o.y, o.z = t.f32(), t.f32(), t.f32()
			t.take(12)
			o.placed = t.i32() == 1
		} else {
			t.str()
		}
		list = append(list, o)
	}
	if t.bad {
		return errors.New("the saved game is damaged")
	}
	d := &bin{b: data}
	if d.i32() != len(list) {
		return errors.New("the saved game is damaged")
	}
	for i := range list {
		v, u := version, ue5
		if version >= saveWorldParts {
			v = d.i32()
			d.i32()
		}
		raw := d.take(d.i32())
		if v >= saveVersionData && d.i32() == 1 {
			u = d.versionData()
		}
		if d.bad {
			return errors.New("the saved game is damaged")
		}
		r.object(&list[i], raw, v, u)
	}
	return nil
}

func (r *worldReader) refs() {
	for n := r.i32(); n > 0 && !r.bad; n-- {
		r.str()
		r.str()
	}
}

// interesting are classes that are not buildings but belong to the pictures of the world.
func interesting(class string) bool {
	for _, p := range []string{"Build_", "BP_Truck", "BP_Tractor", "BP_Explorer", "BP_Golfcart", "BP_DroneTransport", "BP_Locomotive", "BP_FreightWagon", "BP_Crate", "Char_Player", "BP_Portal", "BP_DropPod", "Char_SpaceRabbit"} {
		if strings.HasPrefix(class, p) {
			return true
		}
	}
	return false
}

func (r *worldReader) object(o *objectHead, raw []byte, version, ue5 int) {
	p := &props{bin: bin{b: raw}, full: version >= saveVersionData && ue5 >= ue5FullTagTypes}
	need := interesting(o.class)
	manager := false
	switch o.class {
	case "FGResourceSinkSubsystem", "BP_GamePhaseManager_C", "BP_SchematicManager_C", "BP_MapManager_C", "FGMapManager", "BP_Train_C", "FGLightweightBuildableSubsystem", "BP_TrainStationIdentifier_C", "FGTrainStationIdentifier", "BP_PlayerState_C", "BP_GameState_C", "BP_BuildableSubsystem_C":
		manager = true
	}
	if !need && !manager {
		return
	}
	if o.actor {
		p.ref()
		for n := p.i32(); n > 0 && !p.bad; n-- {
			p.ref()
		}
	}
	if p.full {
		p.u8()
	}
	v := p.list()
	w := r.w
	text := func(names ...string) string {
		for _, n := range names {
			if s, ok := v[n].(string); ok && s != "" {
				return s
			}
		}
		return ""
	}
	number := func(name string) int64 { n, _ := v[name].(int64); return n }
	switch {
	case o.class == "FGLightweightBuildableSubsystem":
		if p.i32() > 0 {
			p.take(16)
		}
		r.light(p, version)
	case o.class == "FGResourceSinkSubsystem":
		if a, ok := v["mTotalPoints"].([]any); ok && len(a) > 0 {
			w.Points, _ = a[0].(int64)
		}
		w.Coupons = number("mNumResourceSinkCoupons")
	case o.class == "BP_GameState_C", o.class == "BP_BuildableSubsystem_C":
		for _, name := range []string{"mBuildingColorSlots_Data", "mColorSlots_Data"} {
			a, ok := v[name].([]any)
			if !ok || len(a) == 0 || len(w.Colours) > 0 && name == "mColorSlots_Data" {
				continue
			}
			w.Colours = w.Colours[:0]
			for _, x := range a {
				w.Colours = append(w.Colours, bothColours(x))
			}
		}
	case o.class == "BP_GamePhaseManager_C":
		w.Phase = shortName(text("mCurrentGamePhase"))
	case o.class == "BP_SchematicManager_C":
		if a, ok := v["mPurchasedSchematics"].([]any); ok {
			for _, x := range a {
				if s, ok := x.(string); ok {
					w.Unlocked = append(w.Unlocked, shortName(s))
				}
			}
		}
	case o.class == "BP_MapManager_C" || o.class == "FGMapManager":
		if a, ok := v["mMapMarkers"].([]any); ok {
			for _, x := range a {
				if m, ok := x.(map[string]any); ok {
					t := thing{Class: "MapMarker"}
					t.Text, _ = m["Name"].(string)
					if at, ok := m["Location"].([3]float64); ok {
						t.X, t.Y, t.Z = at[0], at[1], at[2]
					} else if at, ok := m["Location"].(map[string]any); ok {
						t.X, _ = at["X"].(float64)
						t.Y, _ = at["Y"].(float64)
						t.Z, _ = at["Z"].(float64)
					}
					t.Extra, _ = m["MapMarkerType"].(string)
					if t.X != 0 || t.Y != 0 {
						w.Markers = append(w.Markers, t)
					}
				}
			}
		}
	case o.class == "BP_Train_C":
		if n := text("mTrainName"); n != "" {
			if e := text("FirstVehicle"); e != "" {
				w.Names[shortName(e)] = n
			}
		}
	case strings.HasSuffix(o.class, "TrainStationIdentifier_C") || o.class == "FGTrainStationIdentifier":
		if n := text("mStationName"); n != "" {
			if e := text("mStation"); e != "" {
				w.Names[shortName(e)] = n
			}
		}
	case need:
		t := thing{Class: o.class, Name: o.name, X: o.x, Y: o.y, Z: o.z, Yaw: o.yaw, Turn: o.turn}
		if a, ok := v["mSplineData"].([]any); ok {
			t.Line = alongSpline(a)
		}
		if m, ok := v["mTopTransform"].(map[string]any); ok {
			if at, ok := m["Translation"].([3]float64); ok {
				t.Long = at[2]
			}
			t.Head = [4]float32{0, 0, 0, 1}
			if turn, ok := m["Rotation"].([4]float32); ok {
				t.Head = turn
			}
		}
		if m, ok := v["mCustomizationData"].(map[string]any); ok {
			swatch, _ := m["SwatchDesc"].(string)
			t.Swatch, t.Paint = shortName(swatch), bothColours(m["OverrideColorData"])
		}
		if strings.HasPrefix(o.class, "Build_PowerLine") {
			if p.i32() > 0 {
				p.take(16)
			}
			if a, b := p.ref(), p.ref(); !p.bad {
				t.Ends = [2]string{ownerName(a), ownerName(b)}
			}
		}
		t.Text = text("mSwitchTag", "mBuildingTag", "mStationName", "mSignText", "mRadarTowerName", "mPlayerName", "mCachedPlayerName")
		if x, ok := v["mIsSwitchOn"].(bool); ok {
			t.On = &x
		} else if x, ok := v["mIsProductionPaused"].(bool); ok {
			x = !x
			t.On = &x
		}
		if a, ok := v["mPrefabTextElementSaveData"].([]any); ok && t.Text == "" {
			for _, x := range a {
				if m, ok := x.(map[string]any); ok {
					if s, _ := m["Text"].(string); strings.TrimSpace(s) != "" {
						t.Text = s
						break
					}
				}
			}
		}
		t.Extra = shortName(text("mCurrentRecipe"))
		if e := text("mExtractableResource"); e != "" {
			t.Extra = shortName(e)
		}
		if t.Extra == "." {
			t.Extra = ""
		}
		if o.class == "Char_Player_C" {
			w.Players++
		}
		w.Things = append(w.Things, t)
	}
}

// light reads the parts that the game keeps in one list, such as foundations and walls. Satisfactory 1.2 writes
// who has built them in another way than the versions before. The form is told by the version of the save, but
// when it does not fit exactly, the others are tried, as thousands of parts would be lost by one wrong byte.
func (r *worldReader) light(p *props, version int) {
	kind := 1
	if version >= saveLightVersion {
		kind = p.i32()
	}
	forms := []int{0}
	if kind >= 3 {
		if forms = []int{5, 2, 0}; version < saveNewBuiltBy {
			forms = []int{2, 5, 0}
		}
	}
	best := []thing{}
	for _, by := range forms {
		q := &props{bin: bin{b: p.b[p.at:]}, full: p.full}
		l := q.lightParts(kind, by)
		if len(l) >= len(best) {
			best = l
		}
		if !q.bad {
			best = l
			break
		}
	}
	r.w.Light = append(r.w.Light, best...)
}

func (p *props) lightParts(kind, builtBy int) (out []thing) {
	for n := p.i32(); n > 0 && !p.bad; n-- {
		class := shortName(p.ref())
		for m := p.i32(); m > 0 && !p.bad; m-- {
			turn := [4]float32{float32(p.f64()), float32(p.f64()), float32(p.f64()), float32(p.f64())}
			t := thing{Class: class, X: p.f64(), Y: p.f64(), Z: p.f64(), Turn: turn}
			p.take(24)
			t.Swatch = shortName(p.ref())
			for i := 0; i < 3; i++ { // pattern, material, skin
				p.ref()
			}
			for i := range t.Paint {
				t.Paint[i] = p.tint()
			}
			p.ref()
			p.u8()
			p.ref()
			p.ref()
			if kind >= 2 && p.i32() != 0 { // data of its own type, such as the length of a beam
				p.ref()
				own := &props{bin: bin{b: p.take(p.i32())}, full: p.full}
				if n, ok := own.list()["BeamLength"].(float64); ok {
					t.Long = n
				}
			}
			p.take(builtBy)
			if !p.bad {
				out = append(out, t)
			}
		}
	}
	return out
}

// bothColours are the first and the second colour of a swatch.
func bothColours(x any) (out [2]tint) {
	m, _ := x.(map[string]any)
	out[0], _ = m["PrimaryColor"].(tint)
	out[1], _ = m["SecondaryColor"].(tint)
	return out
}

func (p *props) tint() tint {
	c := tint{float32(p.f32()), float32(p.f32()), float32(p.f32())}
	p.f32()
	return c
}

/* ---- properties ---- */

type props struct {
	bin
	full  bool // the newer form of tags with complete names of types
	depth int
}

type tagType struct {
	name string
	of   []tagType
}

func (p *props) tagType(depth int) tagType {
	t := tagType{name: p.str()}
	n := p.i32()
	if depth > 8 || n < 0 || n > 8 {
		p.bad = true
		return t
	}
	for ; n > 0 && !p.bad; n-- {
		t.of = append(t.of, p.tagType(depth+1))
	}
	return t
}

// list reads properties up to the end mark. What is not understood is skipped by its size.
func (p *props) list() map[string]any {
	out := map[string]any{}
	if p.depth++; p.depth > 12 {
		p.bad = true
	}
	defer func() { p.depth-- }()
	for !p.bad {
		name := p.str()
		if name == "None" || name == "" {
			break
		}
		var t tagType
		var size int
		var truth bool
		if p.full {
			t = p.tagType(0)
			size = p.i32()
			flags := p.u8()
			if flags&1 != 0 {
				p.i32()
			}
			if flags&2 != 0 {
				p.take(16)
			}
			truth = flags&0x10 != 0
		} else {
			t.name = p.str()
			size = p.i32()
			p.i32()
			switch t.name {
			case "ArrayProperty", "SetProperty", "ByteProperty", "EnumProperty":
				t.of = []tagType{{name: p.str()}}
			case "StructProperty":
				t.of = []tagType{{name: p.str()}}
				p.take(16)
			case "BoolProperty":
				truth = p.u8() != 0
			case "MapProperty":
				p.str()
				p.str()
			}
			if p.u8() != 0 {
				p.take(16)
			}
		}
		if p.bad || size < 0 || p.at+size > len(p.b) {
			p.bad = true
			break
		}
		end := p.at + size
		sub := &props{bin: bin{b: p.b[:end], at: p.at}, full: p.full, depth: p.depth}
		var v any
		if t.name == "BoolProperty" {
			v = truth
		} else {
			v = sub.value(t, size)
		}
		if !sub.bad && v != nil {
			out[name] = v
		}
		p.at = end
	}
	return out
}

func (p *props) value(t tagType, size int) any {
	switch t.name {
	case "IntProperty":
		return int64(p.i32())
	case "Int64Property":
		return p.i64()
	case "UInt32Property":
		return int64(uint32(p.i32()))
	case "FloatProperty":
		return p.f32()
	case "DoubleProperty":
		return p.f64()
	case "StrProperty", "NameProperty", "EnumProperty":
		return p.str()
	case "ByteProperty":
		if size == 1 {
			return int64(p.u8())
		}
		return p.str()
	case "ObjectProperty", "InterfaceProperty":
		return p.ref()
	case "TextProperty":
		return p.text()
	case "StructProperty":
		if len(t.of) == 1 {
			return p.structure(t.of[0].name, size)
		}
	case "ArrayProperty":
		if len(t.of) == 1 {
			return p.array(t.of[0])
		}
	}
	return nil
}

func (p *props) structure(kind string, size int) any {
	switch {
	case strings.HasPrefix(kind, "Vector") && size == 24:
		return [3]float64{p.f64(), p.f64(), p.f64()}
	case strings.HasPrefix(kind, "Vector") && size == 12:
		return [3]float64{p.f32(), p.f32(), p.f32()}
	}
	switch {
	case kind == "LinearColor" && size == 16:
		return p.tint()
	case kind == "Quat" && size == 32:
		return [4]float32{float32(p.f64()), float32(p.f64()), float32(p.f64()), float32(p.f64())}
	case kind == "Quat" && size == 16:
		return [4]float32{float32(p.f32()), float32(p.f32()), float32(p.f32()), float32(p.f32())}
	}
	switch kind {
	case "Guid", "LinearColor", "Color", "Rotator", "Quat", "Box", "IntPoint", "IntVector4", "DateTime", "TimerHandle", "InventoryItem", "FluidBox", "RailroadTrackPosition", "ClientIdentityInfo", "PlayerInfoHandle", "UniqueNetIdRepl":
		return nil
	}
	return p.list()
}

func (p *props) array(t tagType) any {
	n := p.i32()
	if n < 0 || n > 1<<22 {
		return nil
	}
	out := make([]any, 0, min(n, 4096))
	inner := ""
	if t.name == "StructProperty" {
		if len(t.of) == 1 {
			inner = t.of[0].name
		} else if !p.full && n > 0 { // the older form describes the elements once more
			p.str()
			p.str()
			p.i32()
			p.i32()
			inner = p.str()
			p.take(17)
		}
	}
	for i := 0; i < n && !p.bad; i++ {
		var v any
		switch t.name {
		case "IntProperty":
			v = int64(p.i32())
		case "Int64Property":
			v = p.i64()
		case "ObjectProperty", "InterfaceProperty":
			v = p.ref()
		case "StrProperty", "NameProperty", "EnumProperty":
			v = p.str()
		case "StructProperty":
			switch inner {
			case "MapMarker", "PrefabTextElementSaveData", "SplinePointData", "FactoryCustomizationColorSlot":
				v = p.list()
			default:
				return nil
			}
		default:
			return nil
		}
		out = append(out, v)
	}
	return out
}

// text reads the usual forms of a text of the game.
func (p *props) text() any {
	p.i32()
	switch int8(p.u8()) {
	case -1:
		if p.i32() != 0 {
			return p.str()
		}
	case 0:
		p.str()
		p.str()
		return p.str()
	}
	return nil
}
