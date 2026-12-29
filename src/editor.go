package main

import (
	"context"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The editor changes the running game through the own mod, see livemod.go.

// editSlot is a save made before changes that cannot be taken back.
const (
	editSlot  = "FactoryAdmin-before-edit"
	editEvery = 15 * time.Minute
)

var editName = regexp.MustCompile(`^[A-Za-z0-9_.\-]{1,200}$`)

type editPlayer struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Z      float64 `json:"z"`
	Health float64 `json:"health"`
	Most   float64 `json:"most"` // 0: not on foot
	Dead   bool    `json:"dead"`

	Powers map[string]bool `json:"powers,omitempty"` // since 0.3.0
}

// editReady tells the pages whether the running game can be changed.
func (s *server) editReady(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return s.mods.ownAccess().valid() && s.mods.own(ctx, map[string]any{"action": "state"}, nil) == nil
}

func (s *server) getEditor(w http.ResponseWriter, r *http.Request, _ *Admin) {
	var out struct {
		Players    []editPlayer `json:"players,omitempty"`
		Items      []any        `json:"items,omitempty"`
		Schematics []any        `json:"schematics,omitempty"`
	}
	action := map[string]string{"players": "state", "items": "items", "schematics": "schematics"}[r.URL.Query().Get("what")]
	if action == "" {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if err := s.mods.own(r.Context(), map[string]any{"action": action}, &out); err != nil {
		oops(w, err)
		return
	}
	replyPacked(w, r, out)
}

// find looks up a building by its class and place, which is all that the 3D view knows about most of them.
func (w *world) find(class string, x, y, z float64) string {
	best, name := 5.0, "" // centimetres
	near := func(t *thing, at vec) {
		if d := at.sub(vec{x, y, z}).length(); d < best {
			best, name = d, t.Name
		}
	}
	for i := range w.Things {
		t := &w.Things[i]
		if t.Class != class {
			continue
		}
		at := vec{t.X, t.Y, t.Z}
		near(t, at)
		for n := 0; n+5 < len(t.Line); n += 3 { // the last point is the first one of what follows
			near(t, at.add(rotate(t.Turn, vec{float64(t.Line[n]), float64(t.Line[n+1]), float64(t.Line[n+2])}).times(100)))
		}
	}
	return name
}

// gone takes a building out of what the last save told, so that the map does not show it until the next one.
func (f *factory) gone(name string) {
	f.mu.Lock()
	if f.world == nil {
		f.mu.Unlock()
		return
	}
	n := *f.world // others may be reading the old one
	n.Things = slices.DeleteFunc(slices.Clone(n.Things), func(t thing) bool { return t.Name == name })
	f.world = &n
	f.stamp++
	f.mu.Unlock()
	f.srv.hub.broadcast("world", nil)
}

// saveBeforeEdit keeps a way back. One save is enough for a series of changes.
func (s *server) saveBeforeEdit(ctx context.Context) error {
	s.editMu.Lock()
	defer s.editMu.Unlock()
	if time.Since(s.editSaved) < editEvery {
		return nil
	}
	if _, err := s.saveAs(context.WithoutCancel(ctx), editSlot); err != nil {
		return updateFail("edit_not_saved", err)
	}
	s.editSaved = time.Now()
	return nil
}

func (s *server) postEditor(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct {
		Action, Player, Name string // Name is only for the record
		Building, Class      string
		Item, Schematic      string
		X, Y, Z, Hours       float64
		Count, Slot          int
	}
	if !readJSON(w, r, &in) {
		return
	}
	for _, v := range []string{in.Building, in.Class, in.Item, in.Schematic} {
		if v != "" && !editName.MatchString(v) {
			fail(w, http.StatusBadRequest, "bad_request")
			return
		}
	}
	far := math.Max(math.Abs(in.X), math.Max(math.Abs(in.Y), math.Abs(in.Z)))
	if len(in.Player) > 200 || len(in.Name) > 200 || !(far < 1e6) {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if in.Building == "" && in.Class != "" {
		if world, _, _, _, _ := s.factory.get(); world != nil {
			in.Building = world.find(in.Class, in.X, in.Y, in.Z)
		}
		if in.Building == "" {
			fail(w, http.StatusConflict, "edit_part")
			return
		}
	}
	do := map[string]any{"action": in.Action}
	where := cleanText(in.Name)
	if in.Building != "" {
		do["building"], where = in.Building, in.Building
	}
	if in.Player != "" {
		do["player"] = in.Player
	}
	out := map[string]any{}
	ctx := r.Context()
	var err error
	switch in.Action {
	case "inventory":
		err = s.mods.own(ctx, do, &out)
	case "give":
		do["item"], do["count"] = in.Item, in.Count
		if err = s.mods.own(ctx, do, &out); err == nil {
			s.log(a, "live_give", "%s: %v× %s", where, out["added"], in.Item)
		}
	case "take":
		do["item"], do["count"], do["slot"] = in.Item, in.Count, in.Slot
		if err = s.mods.own(ctx, do, &out); err == nil {
			s.log(a, "live_take", "%s: %v× %s", where, out["taken"], in.Item)
		}
	case "teleport":
		// The place is where something stands. The first height with enough room is taken.
		for _, up := range []float64{150, 400, 800, 1500, 2500, 4000, 7000} {
			err = s.mods.own(ctx, map[string]any{"action": "teleport", "player": in.Player, "x": in.X, "y": in.Y, "z": in.Z + up}, &out)
			if err != codeError("own_no_room") {
				break
			}
		}
		if err == nil {
			s.log(a, "live_teleport", "%s → %.0f, %.0f, %.0f", where, in.X/100, in.Y/100, in.Z/100)
		}
	case "heal":
		if err = s.mods.own(ctx, do, &out); err == nil {
			s.log(a, "live_heal", "%s", where)
		}
	case "dismantle":
		if !strings.HasPrefix(in.Building, "Build_") {
			fail(w, http.StatusBadRequest, "own_no_building")
			return
		}
		if err = s.saveBeforeEdit(ctx); err == nil {
			err = s.mods.own(ctx, do, &out)
		}
		if err == nil {
			s.factory.gone(in.Building)
			s.log(a, "live_dismantle", "%s", in.Building)
		}
	case "unlock":
		if err = s.saveBeforeEdit(ctx); err == nil {
			err = s.mods.own(ctx, map[string]any{"action": "unlock", "schematic": in.Schematic}, &out)
		}
		if err == nil {
			s.log(a, "live_unlock", "%s", in.Schematic)
		}
	case "coupons":
		if err = s.mods.own(ctx, map[string]any{"action": "coupons", "count": in.Count}, &out); err == nil {
			s.log(a, "live_coupons", "%d", in.Count)
		}
	case "time":
		if err = s.mods.own(ctx, map[string]any{"action": "time", "hours": in.Hours}, &out); err == nil {
			s.log(a, "live_time", "%02d:%02d", int(in.Hours), int(in.Hours*60)%60)
		}
	default:
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if err != nil {
		oops(w, err)
		return
	}
	reply(w, out)
}
