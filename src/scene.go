package main

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// The factory for the 3D view. The browser gets one block of numbers that goes into the memory of
// its graphics card as it is, so everything else, shapes, light and movement, is done over there.
//
// The answer: length of the head (uint32), the head as JSON, spaces up to a multiple of 4, then
// sceneSize bytes for each piece: x, y, z and length in metres (float32), rotation (4 × int16).

const sceneSize = 24

// sceneGroup are pieces of one class in a row.
type sceneGroup struct {
	Class string `json:"c"`
	Kind  string `json:"k"`
	Count int    `json:"n"`
	Line  bool   `json:"l,omitempty"` // pieces of belts, pipes, rails and wires, from the place along X
}

type sceneHead struct {
	Stamp  int64        `json:"stamp"`
	Groups []sceneGroup `json:"groups"`
	Phase  string       `json:"phase"` // of the Space Elevator, the station over it grows with them
}

type sceneCache struct {
	mu    sync.Mutex
	stamp int64
	data  []byte
}

type vec [3]float64

func (a vec) add(b vec) vec       { return vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a vec) sub(b vec) vec       { return vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a vec) times(n float64) vec { return vec{a[0] * n, a[1] * n, a[2] * n} }
func (a vec) length() float64     { return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2]) }
func (a vec) finite() bool        { n := a.length(); return !math.IsNaN(n) && !math.IsInf(n, 0) }
func cross(a, b vec) vec {
	return vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func rotate(q [4]float32, v vec) vec {
	u, w := vec{float64(q[0]), float64(q[1]), float64(q[2])}, float64(q[3])
	t := cross(u, v).times(2)
	return v.add(t.times(w)).add(cross(u, t))
}

// towards is the rotation that turns X into the direction, without leaning to a side.
func towards(d vec) [4]float32 {
	yaw, pitch := math.Atan2(d[1], d[0])/2, -math.Atan2(d[2], math.Hypot(d[0], d[1]))/2
	sy, cy, sp, cp := math.Sin(yaw), math.Cos(yaw), math.Sin(pitch), math.Cos(pitch)
	return [4]float32{float32(-sy * sp), float32(cy * sp), float32(sy * cp), float32(cy * cp)}
}

// alongSpline makes a few straight pieces from the curve that the game keeps as points with directions.
func alongSpline(list []any) []float32 {
	type point struct{ at, in, out vec }
	points := []point{}
	for _, x := range list {
		m, _ := x.(map[string]any)
		var p point
		get := func(name string) vec { v, _ := m[name].([3]float64); return vec(v).times(0.01) }
		p.at, p.in, p.out = get("Location"), get("ArriveTangent"), get("LeaveTangent")
		if !p.at.finite() || !p.in.finite() || !p.out.finite() {
			return nil
		}
		points = append(points, p)
	}
	if len(points) < 2 {
		return nil
	}
	out := []float32{}
	put := func(v vec) { out = append(out, float32(v[0]), float32(v[1]), float32(v[2])) }
	put(points[0].at)
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		way := b.at.sub(a.at)
		steps := 1
		if far := way.length(); far > 0.01 {
			// how much the directions differ from the straight way says how finely to cut
			bend := cross(way, a.out).length()/(far*math.Max(a.out.length(), 0.01)) + cross(way, b.in).length()/(far*math.Max(b.in.length(), 0.01))
			if bend > 0.02 {
				steps = min(12, max(2, int(math.Ceil(far/4)), int(math.Ceil(bend*5))))
			}
		}
		for s := 1; s <= steps; s++ {
			t := float64(s) / float64(steps)
			t2, t3 := t*t, t*t*t
			put(a.at.times(2*t3 - 3*t2 + 1).add(a.out.times(t3 - 2*t2 + t)).add(b.at.times(3*t2 - 2*t3)).add(b.in.times(t3 - t2)))
		}
	}
	return out
}

// ownerName is the building in a reference to one of its connections.
func ownerName(ref string) string {
	if i := strings.LastIndexByte(ref, '.'); i > 0 {
		ref = ref[:i]
	}
	return shortName(ref)
}

// wireHeights tell how high above the place of a building a wire ends, in metres.
var wireHeights = []struct {
	class  string
	height float64
}{
	{"Build_PowerPoleWall", 0}, {"Build_PowerPoleMk1", 7}, {"Build_PowerPoleMk2", 8.5}, {"Build_PowerPoleMk3", 10}, {"Build_PowerTowerPlatform", 32}, {"Build_PowerTower", 28},
	{"Build_PowerSwitch", 2.5}, {"Build_PriorityPowerSwitch", 2.5}, {"Build_TrainStation", 12}, {"Build_RailroadTrack", 0}, {"Build_FloodlightPole", 1},
}

func wireHeight(class string) float64 {
	for _, h := range wireHeights {
		if strings.HasPrefix(class, h.class) {
			return h.height
		}
	}
	return 4
}

type piece struct {
	at   vec
	long float64
	turn [4]float32
}

func packScene(w *world, stamp int64) []byte {
	type key struct {
		class string
		line  bool
		light bool // foundations, walls and other parts
	}
	groups := map[key][]piece{}
	put := func(class string, line, light bool, p piece) {
		if p.at.finite() {
			k := key{class, line, light}
			groups[k] = append(groups[k], p)
		}
	}
	between := func(class string, a, b vec) {
		if d := b.sub(a); d.finite() && d.length() > 0.01 && d.length() < 2000 {
			put(class, true, false, piece{a, d.length(), towards(d)})
		}
	}
	if w != nil {
		where := map[string]*thing{}
		for i := range w.Things {
			where[w.Things[i].Name] = &w.Things[i]
		}
		place := func(t *thing) vec { return vec{t.X / 100, t.Y / 100, t.Z / 100} }
		for i := range w.Things {
			t := &w.Things[i]
			switch {
			case strings.HasPrefix(t.Class, "Build_PowerLine"):
				a, b := where[t.Ends[0]], where[t.Ends[1]]
				if a != nil && b != nil {
					between(t.Class, place(a).add(vec{0, 0, wireHeight(a.Class)}), place(b).add(vec{0, 0, wireHeight(b.Class)}))
				}
			case len(t.Line) >= 6:
				var last vec
				for n := 0; n+2 < len(t.Line); n += 3 {
					p := place(t).add(rotate(t.Turn, vec{float64(t.Line[n]), float64(t.Line[n+1]), float64(t.Line[n+2])}))
					if n > 0 {
						between(t.Class, last, p)
					}
					last = p
				}
			default:
				put(t.Class, false, false, piece{place(t), t.Long / 100, t.Turn})
			}
		}
		for i := range w.Light {
			t := &w.Light[i]
			put(t.Class, false, true, piece{place(t), t.Long / 100, t.Turn})
		}
	}
	keys := make([]key, 0, len(groups))
	total := 0
	for k, l := range groups {
		keys = append(keys, k)
		total += len(l)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].class != keys[j].class {
			return keys[i].class < keys[j].class
		}
		if keys[i].line != keys[j].line {
			return keys[j].line
		}
		return !keys[i].light && keys[j].light
	})
	head := sceneHead{Stamp: stamp, Groups: []sceneGroup{}}
	if w != nil {
		head.Phase = w.Phase
	}
	for _, k := range keys {
		kind := kindOf(k.class)
		if k.light {
			kind = partKind(k.class)
		}
		head.Groups = append(head.Groups, sceneGroup{k.class, kind, len(groups[k]), k.line})
	}
	j, _ := json.Marshal(head)
	for len(j)%4 != 0 {
		j = append(j, ' ')
	}
	out := make([]byte, 0, 4+len(j)+total*sceneSize)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(j)))
	out = append(out, j...)
	for _, k := range keys {
		for _, p := range groups[k] {
			for _, n := range []float64{p.at[0], p.at[1], p.at[2], p.long} {
				out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(n)))
			}
			for _, n := range p.turn {
				out = binary.LittleEndian.AppendUint16(out, uint16(int16(math.Round(max(-1, min(1, float64(n)))*32767))))
			}
		}
	}
	return out
}

// getScene sends the block, or 204 when the browser has it already.
func (s *server) getScene(w http.ResponseWriter, r *http.Request, _ *Admin) {
	world, _, _, _, stamp := s.factory.get()
	if r.URL.Query().Get("stamp") == strconv.FormatInt(stamp, 10) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	c := &s.scene
	c.mu.Lock()
	if c.data == nil || c.stamp != stamp {
		var b bytes.Buffer
		z, _ := gzip.NewWriterLevel(&b, gzip.BestSpeed)
		z.Write(packScene(world, stamp))
		z.Close()
		c.data, c.stamp = b.Bytes(), stamp
	}
	data := c.data
	c.mu.Unlock()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Write(data)
		return
	}
	z, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		oops(w, err)
		return
	}
	io.Copy(w, z)
}
