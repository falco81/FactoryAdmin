package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The factory: what is built, where it is and how it works. The newest saved game shows the whole
// world without any mod. Live figures and changes come from Ficsit Remote Monitoring.

type factory struct {
	srv *server

	reading sync.Mutex
	mu      sync.RWMutex
	world   *world
	from    string // name of the file
	at      time.Time
	fail    string
	stamp   int64

	fuses  map[int]bool
	trains map[string]bool
}

// watch reads the newest save of the running session whenever there is a new one.
func (f *factory) watch(ctx context.Context) {
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		f.refresh()
		f.events(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (f *factory) refresh() {
	f.reading.Lock()
	defer f.reading.Unlock()
	g := f.srv.game.snapshot().Game
	session := g.Session
	if !g.Connected || !g.Running {
		session = g.AutoLoad
	}
	list, err := f.srv.saves()
	if err != nil {
		return
	}
	var newest *saveInfo
	for i := range list {
		if x := &list[i]; !x.Broken && (session == "" || x.Session == session) {
			newest = x
			break
		}
	}
	// The save made for the map is newer than the regular ones.
	slot := filepath.Join(f.srv.cfg.saveDir(), mapSlot+".sav")
	if fi, err := os.Stat(slot); err == nil && (newest == nil || fi.ModTime().After(newest.Time)) {
		if h, err := saveInfoOf(slot); err == nil && (session == "" || h.Session == session) {
			newest = &saveInfo{Name: mapSlot + ".sav", Time: fi.ModTime()}
		}
	}
	if newest == nil {
		f.mu.Lock()
		if f.from != "" || f.world != nil {
			f.world, f.from, f.fail, f.stamp = nil, "", "", f.stamp+1
		}
		f.mu.Unlock()
		return
	}
	f.mu.RLock()
	same := f.from == newest.Name && f.at.Equal(newest.Time)
	f.mu.RUnlock()
	if same || time.Since(newest.Time) < 2*time.Second {
		return
	}
	w, err := readWorld(filepath.Join(f.srv.cfg.saveDir(), newest.Name))
	f.mu.Lock()
	f.from, f.at, f.fail = newest.Name, newest.Time, ""
	f.stamp++
	if err != nil {
		f.fail = err.Error()
		if err == errOldSave {
			f.fail = "old_save"
		}
		w = nil
	}
	f.world = w
	f.mu.Unlock()
	f.srv.hub.broadcast("world", nil)
}

func (f *factory) get() (w *world, from string, at time.Time, fail string, stamp int64) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.world, f.from, f.at, f.fail, f.stamp
}

// kinds sorts classes of objects for the pages and the map.
var kinds = []struct {
	kind string
	part []string
}{
	{"player", []string{"Char_Player"}},
	{"station", []string{"Build_TrainStation", "Build_TruckStation", "Build_DroneStation", "Build_TrainDocking"}},
	{"vehicle", []string{"BP_Truck", "BP_Tractor", "BP_Explorer", "BP_Golfcart", "BP_DroneTransport", "BP_Locomotive", "BP_FreightWagon"}},
	{"power", []string{"Build_Generator", "Build_PowerStorage", "Build_AlienPowerBuilding"}},
	{"switch", []string{"Build_PowerSwitch", "Build_PriorityPowerSwitch"}},
	{"grid", []string{"Build_PowerPole", "Build_PowerTower", "Build_PowerLine"}},
	{"extractor", []string{"Build_Miner", "Build_OilPump", "Build_WaterPump", "Build_Fracking"}},
	{"production", []string{"Build_Smelter", "Build_Foundry", "Build_Constructor", "Build_Assembler", "Build_Manufacturer", "Build_OilRefinery", "Build_Packager", "Build_Blender", "Build_HadronCollider", "Build_Converter", "Build_QuantumEncoder"}},
	{"storage", []string{"Build_Storage", "Build_IndustrialTank", "Build_PipeStorageTank", "Build_CentralStorage"}},
	{"belt", []string{"Build_Conveyor"}},
	{"pipe", []string{"Build_Pipe", "Build_Valve", "Build_HyperPole"}},
	{"rail", []string{"Build_RailroadTrack", "Build_RailroadBlockSignal", "Build_RailroadPathSignal", "Build_RailroadSwitch", "Build_RailroadEnd"}},
	{"hub", []string{"Build_TradingPost", "Build_HubTerminal", "Build_SpaceElevator", "Build_ResourceSink", "Build_Mam", "Build_WorkBench", "Build_Workshop", "Build_BlueprintDesigner", "Build_RadarTower", "Build_Portal"}},
	{"sign", []string{"Build_StandaloneWidgetSign", "MapMarker"}},
	{"crate", []string{"BP_Crate", "BP_DropPod", "Char_SpaceRabbit"}},
}

func kindOf(class string) string {
	for _, k := range kinds {
		for _, p := range k.part {
			if strings.HasPrefix(class, p) {
				return k.kind
			}
		}
	}
	return "other"
}

// partKind sorts the parts without a life of their own.
func partKind(class string) string {
	has := func(l ...string) bool {
		return slices.ContainsFunc(l, func(s string) bool { return strings.Contains(class, s) })
	}
	switch {
	case has("Beam", "Pillar", "Fence", "Railing", "Catwalk", "Stair", "Ladder", "Walkway"):
		return "part"
	case has("Wall", "Gate", "Door", "Window"):
		return "wall"
	case has("Foundation", "Ramp", "Roof", "Floor", "Asphalt", "_FG_", "Quarter", "Frame"):
		return "floor"
	}
	return "part"
}

type item struct {
	Class string  `json:"c"`
	Kind  string  `json:"k"`
	Name  string  `json:"i,omitempty"`
	Text  string  `json:"n,omitempty"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Z     float64 `json:"z"`
	Yaw   float64 `json:"r,omitempty"`
	On    *bool   `json:"on,omitempty"`
	Extra string  `json:"e,omitempty"`
}

func asItem(t *thing) item {
	return item{Class: t.Class, Kind: kindOf(t.Class), Name: t.Name, Text: t.Text, X: math.Round(t.X), Y: math.Round(t.Y), Z: math.Round(t.Z), Yaw: math.Round(t.Yaw), On: t.On, Extra: t.Extra}
}

// getWorld lists objects of one kind.
func (s *server) getWorld(w http.ResponseWriter, r *http.Request, _ *Admin) {
	kind := r.URL.Query().Get("kind")
	world, from, at, failure, stamp := s.factory.get()
	out := map[string]any{"from": from, "at": at, "fail": failure, "stamp": stamp, "rows": []item{}}
	if world != nil {
		rows, count := []item{}, map[string]int{}
		for _, list := range [][]thing{world.Things, world.Markers} {
			for i := range list {
				k := kindOf(list[i].Class)
				count[k]++
				if k == kind {
					rows = append(rows, asItem(&list[i]))
				}
			}
		}
		out["rows"], out["count"], out["parts"] = rows, count, len(world.Light)
	}
	replyPacked(w, r, out)
}

// replyPacked is reply for large answers.
func replyPacked(w http.ResponseWriter, r *http.Request, v any) {
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		reply(w, v)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Set("Cache-Control", "no-store")
	z, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
	json.NewEncoder(z).Encode(v)
	z.Close()
}

// getMap gives all places at once: classes in a list, then numbers, which is much smaller than objects.
func (s *server) getMap(w http.ResponseWriter, r *http.Request, _ *Admin) {
	world, from, at, failure, stamp := s.factory.get()
	out := map[string]any{"from": from, "at": at, "fail": failure, "stamp": stamp, "picture": isFile(mapPicture)}
	if q := r.URL.Query().Get("stamp"); q != "" && q == strconv.FormatInt(stamp, 10) {
		out["same"] = true
		reply(w, out)
		return
	}
	classes, index, points, named := []string{}, map[string]int{}, []int{}, []item{}
	parts, partCount := map[string][]int{}, map[string]int{}
	if world != nil {
		put := func(to []int, t *thing) []int {
			n, known := index[t.Class]
			if !known {
				n = len(classes)
				index[t.Class] = n
				classes = append(classes, t.Class)
			}
			return append(to, n, int(t.X/100), int(t.Y/100))
		}
		for i := range world.Things {
			t := &world.Things[i]
			switch k := kindOf(t.Class); {
			case slices.Contains([]string{"player", "station", "vehicle", "switch", "hub", "crate", "power", "production", "extractor"}, k) || t.Text != "":
				named = append(named, asItem(t))
			default:
				points = put(points, t)
			}
		}
		for i := range world.Markers {
			named = append(named, asItem(&world.Markers[i]))
		}
		type spot struct {
			kind string
			x, y int
		}
		seen := map[spot]bool{}
		for i := range world.Light { // several floors look like one from above
			t := &world.Light[i]
			k := partKind(t.Class)
			partCount[k]++
			at := spot{k, int(t.X / 400), int(t.Y / 400)}
			if !seen[at] {
				seen[at] = true
				parts[k] = append(parts[k], int(t.X/100), int(t.Y/100))
			}
		}
	}
	kindsOf := make([]string, len(classes))
	for i, c := range classes {
		kindsOf[i] = kindOf(c)
	}
	out["classes"], out["kinds"], out["points"], out["named"], out["parts"], out["partCount"] = classes, kindsOf, points, named, parts, partCount
	replyPacked(w, r, out)
}

/* ---- the picture under the map ---- */

const mapPicture = "/var/lib/FactoryAdmin/mods/map-picture"

func (s *server) getMapPicture(w http.ResponseWriter, r *http.Request, _ *Admin) {
	f, err := os.Open(mapPicture)
	if err != nil {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := f.Read(head)
	f.Seek(0, io.SeekStart)
	w.Header().Set("Content-Type", http.DetectContentType(head[:n]))
	w.Header().Set("Cache-Control", "private, no-cache")
	fi, _ := f.Stat()
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

func (s *server) putMapPicture(w http.ResponseWriter, r *http.Request, a *Admin) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 60<<20))
	if err != nil {
		fail(w, http.StatusRequestEntityTooLarge, "too_large")
		return
	}
	if t := http.DetectContentType(b); t != "image/png" && t != "image/jpeg" && t != "image/webp" {
		fail(w, http.StatusBadRequest, "not_a_picture")
		return
	}
	if err := writeFile(mapPicture, strings.NewReader(string(b))); err != nil {
		oops(w, err)
		return
	}
	s.log(a, "map_picture", "")
	reply(w, ok)
}

func (s *server) dropMapPicture(w http.ResponseWriter, r *http.Request, a *Admin) {
	os.Remove(mapPicture)
	reply(w, ok)
}

/* ---- live figures ---- */

type circuit struct {
	ID       int     `json:"CircuitGroupID"`
	Produced float64 `json:"PowerProduction"`
	Consumed float64 `json:"PowerConsumed"`
	Capacity float64 `json:"PowerCapacity"`
	Most     float64 `json:"PowerMaxConsumed"`
	Battery  float64 `json:"BatteryPercent"`
	Stored   float64 `json:"BatteryCapacity"`
	Fuse     bool    `json:"FuseTriggered"`
}

type sink struct {
	Coupons int64   `json:"NumCoupon"`
	Percent float64 `json:"Percent"`
	Next    int64   `json:"PointsToCoupon"`
	Points  int64   `json:"TotalPoints"`
}

// liveKinds are the parts of the page Factory and what they ask the mod for.
var liveKinds = map[string]string{
	"power": "getPower", "production": "getProdStats", "trains": "getTrains", "vehicles": "getVehicles", "drones": "getDrone", "stations": "getTrainStation",
	"switches": "getSwitches", "sink": "getResourceSink", "session": "getSessionInfo", "machines": "getFactory", "generators": "getGenerators", "storage": "getWorldInv", "schematics": "getSchematics", "players": "getPlayer",
}

func (s *server) getLive(w http.ResponseWriter, r *http.Request, _ *Admin) {
	out := map[string]json.RawMessage{}
	for _, k := range strings.Split(r.URL.Query().Get("kinds"), ",") {
		if k == "people" { // from the own mod, it knows places without the other one
			var o struct {
				Players json.RawMessage `json:"players"`
			}
			if s.mods.own(r.Context(), map[string]any{"action": "state"}, &o) == nil && o.Players != nil {
				out[k] = o.Players
			}
			continue
		}
		e := liveKinds[k]
		if e == "" {
			fail(w, http.StatusBadRequest, "bad_request")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		var v json.RawMessage
		err := s.game.live(ctx, e, nil, &v)
		cancel()
		if err != nil {
			oops(w, err)
			return
		}
		out[k] = v
	}
	replyPacked(w, r, out)
}

func (s *server) getFactory(w http.ResponseWriter, _ *http.Request, _ *Admin) {
	world, from, at, failure, _ := s.factory.get()
	out := map[string]any{"from": from, "at": at, "fail": failure}
	if world != nil {
		classes := map[string]int{}
		for i := range world.Things {
			classes[world.Things[i].Class]++
		}
		out["classes"], out["parts"], out["coupons"], out["points"], out["phase"], out["unlocked"], out["head"] = classes, len(world.Light), world.Coupons, world.Points, world.Phase, world.Unlocked, world.Head
	}
	reply(w, out)
}

// postFactory changes something in the running game.
func (s *server) postFactory(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		Action   string
		ID       string
		Name     string
		On       *bool
		Priority *int
		X, Y, Z  float64
	}
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.ID) > 200 || len(in.Name) > 100 {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	var err error
	var out json.RawMessage
	switch in.Action {
	case "refresh": // a save only for the pages
		if _, err = s.saveAs(context.WithoutCancel(r.Context()), mapSlot); err == nil {
			time.Sleep(2 * time.Second)
			s.factory.refresh()
		}
	case "machine":
		if in.On == nil {
			fail(w, http.StatusBadRequest, "bad_request")
			return
		}
		err = s.game.live(r.Context(), "setEnabled", map[string]any{"ID": in.ID, "status": *in.On}, &out)
		s.log(a, "machine", "%s: %v", in.ID, *in.On)
	case "switch":
		d := map[string]any{"ID": in.ID}
		if in.On != nil {
			d["status"] = *in.On
		}
		if n := cleanText(in.Name); n != "" {
			d["name"] = n
		}
		if in.Priority != nil {
			d["priority"] = *in.Priority
		}
		err = s.game.live(r.Context(), "setSwitches", d, &out)
		s.log(a, "switch", "%s %s", in.ID, in.Name)
	case "ping":
		err = s.game.live(r.Context(), "createPing", map[string]any{"x": in.X, "y": in.Y, "z": in.Z}, &out)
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

// figures are the numbers that rules, messages and the charts work with.
type factoryFigures struct {
	Points, Coupons, Buildings   *float64
	Produced, Consumed, Capacity *float64
}

func (f *factory) figures(ctx context.Context) factoryFigures {
	var out factoryFigures
	num := func(v float64) *float64 { return &v }
	if w, _, _, _, _ := f.get(); w != nil {
		n := 0
		for i := range w.Things {
			if strings.HasPrefix(w.Things[i].Class, "Build_") {
				n++
			}
		}
		out.Buildings, out.Points, out.Coupons = num(float64(n+len(w.Light))), num(float64(w.Points)), num(float64(w.Coupons))
	}
	if !f.srv.game.snapshot().Game.Script {
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var sinks []sink
	if f.srv.game.frm(ctx, "getResourceSink", nil, &sinks) == nil && len(sinks) > 0 {
		out.Points, out.Coupons = num(float64(sinks[0].Points)), num(float64(sinks[0].Coupons))
	}
	var list []circuit
	if f.srv.game.frm(ctx, "getPower", nil, &list) == nil {
		out.Produced, out.Consumed, out.Capacity = num(0), num(0), num(0)
		for _, c := range list {
			*out.Produced += c.Produced
			*out.Consumed += c.Consumed
			*out.Capacity += c.Capacity
		}
	}
	return out
}

func (f *factory) sample(ctx context.Context) error {
	g := f.srv.game.snapshot().Game
	if !g.Connected || !g.Running {
		return nil
	}
	n := f.figures(ctx)
	_, err := f.srv.db.db.Exec(`REPLACE INTO factory_stats (time,session,points,coupons,buildings,produced,consumed,capacity,tier,players,duration) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		time.Now().UTC().Truncate(time.Minute), g.Session, n.Points, n.Coupons, n.Buildings, n.Produced, n.Consumed, n.Capacity, g.Tier, g.Players, g.Duration)
	return err
}

// events notices blown fuses and derailed trains.
func (f *factory) events(ctx context.Context) {
	if !f.srv.game.snapshot().Game.Script {
		f.fuses, f.trains = nil, nil
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var list []circuit
	if f.srv.game.frm(ctx, "getPower", nil, &list) == nil {
		now := map[int]bool{}
		for _, c := range list {
			now[c.ID] = c.Fuse
			if before, known := f.fuses[c.ID]; known && c.Fuse && !before {
				f.srv.recordChat(ChatMessage{Kind: "fuse", Text: strconv.Itoa(c.ID)})
				f.srv.messages.fire(happened{event: "power_out", vars: map[string]string{"value": strconv.Itoa(c.ID)}})
			}
		}
		f.fuses = now
	}
	var trains []struct {
		ID, Name string
		Derailed bool
	}
	if f.srv.game.frm(ctx, "getTrains", nil, &trains) == nil {
		now := map[string]bool{}
		for _, t := range trains {
			now[t.ID] = t.Derailed
			if before, known := f.trains[t.ID]; known && t.Derailed && !before {
				f.srv.recordChat(ChatMessage{Kind: "derailed", Text: t.Name})
				f.srv.messages.fire(happened{event: "train_derailed", vars: map[string]string{"train": t.Name}})
			}
		}
		f.trains = now
	}
}
