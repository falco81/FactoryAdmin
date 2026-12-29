package main

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func readScene(t *testing.T, b []byte) (sceneHead, [][4]float32) {
	t.Helper()
	var h sceneHead
	n := int(binary.LittleEndian.Uint32(b))
	if n%4 != 0 {
		t.Fatal("numbers do not begin at a multiple of 4")
	}
	if err := json.Unmarshal(b[4:4+n], &h); err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, g := range h.Groups {
		total += g.Count
	}
	if b = b[4+n:]; len(b) != total*(sceneSize+1) {
		t.Fatalf("%d bytes for %d pieces", len(b), total)
	}
	rows := make([][4]float32, total)
	for i := range rows {
		for j := range rows[i] {
			rows[i][j] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*sceneSize+j*4:]))
		}
	}
	return h, rows
}

func TestScene(t *testing.T) {
	half := float32(math.Sqrt2 / 2)
	point := func(x, y, in, out float64) any {
		return map[string]any{"Location": [3]float64{x, y, 0}, "ArriveTangent": [3]float64{in, 0, 0}, "LeaveTangent": [3]float64{out, 0, 0}}
	}
	w := &world{Things: []thing{
		{Class: "Build_ConveyorBeltMk1_C", Name: "b", X: 1000, Turn: [4]float32{0, 0, half, half}, Line: alongSpline([]any{point(0, 0, 100, 100), point(800, 0, 100, 100)})},
		{Class: "Build_PowerPoleMk1_C", Name: "p1", Turn: [4]float32{0, 0, 0, 1}},
		{Class: "Build_PowerPoleMk1_C", Name: "p2", X: 3000, Turn: [4]float32{0, 0, 0, 1}},
		{Class: "Build_PowerLine_C", Name: "l", Ends: [2]string{"p1", "p2"}},
		{Class: "Build_PowerLine_C", Name: "lost", Ends: [2]string{"p1", "nothing"}},
	}, Light: []thing{{Class: "Build_Foundation_8x1_01_C", Z: 200, Turn: [4]float32{0, 0, 0, 1}}}}
	h, rows := readScene(t, packScene(w, 7))
	if h.Stamp != 7 || len(h.Groups) != 4 {
		t.Fatalf("%+v", h)
	}
	want := map[string][]float32{"Build_ConveyorBeltMk1_C": {10, 0, 0, 8}, "Build_Foundation_8x1_01_C": {0, 0, 2, 0}, "Build_PowerLine_C": {0, 0, 7, 30}, "Build_PowerPoleMk1_C": {0, 0, 0, 0}}
	at := 0
	for _, g := range h.Groups {
		for i, n := range want[g.Class] {
			if math.Abs(float64(rows[at][i]-n)) > 0.001 {
				t.Errorf("%s: %v", g.Class, rows[at])
				break
			}
		}
		at += g.Count
	}
	for _, d := range []vec{{1, 0, 0}, {0, 2, 0}, {-1, 1, 1}, {0, 0, 3}, {0, 0, -1}, {-2, -1, -1}} {
		if got := rotate(towards(d), vec{d.length(), 0, 0}); got.sub(d).length() > 0.001 {
			t.Errorf("%v became %v", d, got)
		}
	}
	if n := len(alongSpline([]any{point(0, 0, 0, 1200), point(800, 800, 1200, 0)})); n < 9 {
		t.Errorf("a curve has %d numbers", n)
	}
	if readScene(t, packScene(nil, 1)); ownerName("Persistent_Level:PersistentLevel.Build_PowerPoleMk1_C_12.PowerConnection") != "Build_PowerPoleMk1_C_12" {
		t.Error("owner of a connection")
	}
}

func TestPaints(t *testing.T) {
	flat := [4]float32{0, 0, 0, 1}
	half := float32(math.Sqrt2 / 2)
	green, blue := tint{0, 1, 0}, tint{0, 0, 1}
	w := &world{Colours: make([][2]tint, 20), Things: []thing{
		{Class: "Build_ConveyorLiftMk1_C", Name: "up", Turn: flat, Head: [4]float32{0, 0, half, half}, Long: 800, Swatch: "SwatchDesc_Slot2_C"},
		{Class: "Build_ConveyorLiftMk1_C", Name: "down", X: 1000, Turn: flat, Head: flat, Long: -600},
	}, Light: []thing{
		{Class: "Build_Foundation_8x4_01_C", Turn: flat, Swatch: "SwatchDesc_FoundationOverride_C"},
		{Class: "Build_Wall_8x4_01_C", Turn: flat, Swatch: "SwatchDesc_Custom_C", Paint: [2]tint{blue, green}},
	}}
	w.Colours[2] = [2]tint{green, blue}
	b := packScene(w, 1)
	h, rows := readScene(t, b)
	paints := b[len(b)-len(rows):]
	want := map[string][6]float64{
		"Build_ConveyorLiftMk1_Bottom": {0, 1, 0, 0, 0, 1}, "Build_ConveyorLiftMk1_Top": {0, 1, 0, 0, 0, 1}, "Build_ConveyorLiftMk1_TopStart": h.Paints[0], "Build_ConveyorLiftMk1_BottomEnd": h.Paints[0],
		"Build_Foundation_8x4_01_C": {0.373, 0.373, 0.373, 0.977, 0.579, 0.293}, "Build_Wall_8x4_01_C": {0, 0, 1, 0, 1, 0},
	}
	high := map[string]float32{"Build_ConveyorLiftMk1_Top": 8, "Build_ConveyorLiftMk1_BottomEnd": -6}
	at := 0
	for _, g := range h.Groups {
		if c, ok := want[g.Class]; ok {
			if got := h.Paints[paints[at]]; got != c {
				t.Errorf("%s has the colours %v", g.Class, got)
			}
			if rows[at][2] != high[g.Class] {
				t.Errorf("%s is at %v", g.Class, rows[at])
			}
			delete(want, g.Class)
		}
		at += g.Count
	}
	if len(want) > 0 {
		t.Errorf("missing: %v", want)
	}
}

// Real saves are not part of the repository, see TestSaves.
func TestSceneOfSaves(t *testing.T) {
	dir := os.Getenv("FACTORYADMIN_TEST_SAVES")
	if dir == "" {
		t.Skip("no saves")
	}
	list, _ := filepath.Glob(filepath.Join(dir, "*.sav"))
	for _, p := range list {
		w, err := readWorld(p)
		if err != nil {
			t.Logf("%s: %v", filepath.Base(p), err)
			continue
		}
		wires, joined, lines, lifts, high, beams := 0, 0, 0, 0, 0, 0
		for i := range w.Things {
			x := &w.Things[i]
			switch {
			case x.Class == "Build_PowerLine_C":
				wires++
				if x.Ends[0] != "" && x.Ends[1] != "" {
					joined++
				}
			case len(x.Line) > 0:
				lines++
			case len(x.Class) > 18 && x.Class[:18] == "Build_ConveyorLift":
				lifts++
				if x.Long != 0 {
					high++
				}
			}
		}
		for i := range w.Light {
			if w.Light[i].Long > 0 {
				beams++
			}
		}
		b := packScene(w, 1)
		h, rows := readScene(t, b)
		t.Logf("%s v%d: %d things, %d light, %d groups, %d pieces, wires %d/%d, lines %d, lifts %d/%d, long %d, %d kB", filepath.Base(p), w.Head.Version, len(w.Things), len(w.Light), len(h.Groups), len(rows), joined, wires, lines, high, lifts, beams, len(b)/1024)
	}
}
