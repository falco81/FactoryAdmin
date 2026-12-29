package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The land under the factory. A saved game does not have it, so the own mod measures it in the running game, where
// it is loaded only around players. What was measured stays in a file. On request the mod loads the land around the
// factory, or the whole map, piece by piece. The heights are of the world of this server, nothing of it is in FactoryAdmin.

const (
	landSide  = 1920                      // samples along each side of the map
	landStep  = 4                         // metres between them
	landTile  = 32                        // samples along each side of what is asked for at once
	landTiles = landSide / landTile       //
	landX     = -26 * landTile * landStep // metres
	landY     = -30 * landTile * landStep
	landNone  = math.MinInt16 // not measured; other values are tenths of a metre
	landFile  = "/var/lib/FactoryAdmin/mods/terrain.gz"
	landMark  = "FALAND1\n"
)

const (
	tileNew = iota
	tilePart
	tileDone
)

type land struct {
	srv    *server
	mu     sync.Mutex
	height []int16
	water  []int16
	tiles  []byte
	stamp  int64
	saved  int64
	old    bool // the mod is from before it could do this
	queue  []int
	total  int
	tried  map[int]time.Time
	pack   []byte
	packed int64
}

func (l *land) empty() {
	l.height, l.water, l.tiles = make([]int16, landSide*landSide), make([]int16, landSide*landSide), make([]byte, landTiles*landTiles)
	for i := range l.height {
		l.height[i], l.water[i] = landNone, landNone
	}
	l.tried = map[int]time.Time{}
}

func (l *land) read(in io.Reader) error {
	z, err := gzip.NewReader(in)
	if err != nil {
		return err
	}
	mark := make([]byte, len(landMark))
	if _, err := io.ReadFull(z, mark); err != nil || string(mark) != landMark {
		return errors.New("the measured land is damaged")
	}
	for _, v := range []any{l.height, l.water, l.tiles} {
		if err := binary.Read(z, binary.LittleEndian, v); err != nil {
			return err
		}
	}
	return nil
}

// bytes is what the file and the browser get: heights, then water, as int16. The file has more around it.
func (l *land) bytes(file bool) []byte {
	var b bytes.Buffer
	z, _ := gzip.NewWriterLevel(&b, gzip.BestSpeed)
	if file {
		io.WriteString(z, landMark)
	}
	binary.Write(z, binary.LittleEndian, l.height)
	binary.Write(z, binary.LittleEndian, l.water)
	if file {
		z.Write(l.tiles)
	}
	z.Close()
	return b.Bytes()
}

// merge puts a measured piece in its place. What is known is not forgotten when the land is not loaded any more.
func (l *land) merge(tile int, height, water []int16, whole bool) (changed bool) {
	missing := false
	for i := range height {
		at := (tile/landTiles*landTile+i/landTile)*landSide + tile%landTiles*landTile + i%landTile
		if height[i] == landNone {
			missing = missing || l.height[at] == landNone
			continue
		}
		if l.height[at] != height[i] || water[i] != landNone && l.water[at] != water[i] {
			l.height[at], changed = height[i], true
			if water[i] != landNone {
				l.water[at] = water[i]
			}
		}
	}
	state := byte(tileDone)
	if missing && !whole {
		state = tilePart
	}
	if state > l.tiles[tile] {
		l.tiles[tile], changed = state, true
	}
	if changed {
		l.stamp++
	}
	return changed
}

func landSamples(s string) ([]int16, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) != landTile*landTile*2 {
		return nil, errors.New("the mod sent an unknown piece of land")
	}
	out := make([]int16, landTile*landTile)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(b[i*2:]))
	}
	return out, nil
}

// tileAt is the piece with a place given in centimetres, or -1.
func tileAt(x, y float64) int {
	tx, ty := int(math.Floor((x/100-landX)/(landTile*landStep))), int(math.Floor((y/100-landY)/(landTile*landStep)))
	if tx < 0 || ty < 0 || tx >= landTiles || ty >= landTiles {
		return -1
	}
	return ty*landTiles + tx
}

// around are the pieces up to a distance from one.
func around(tile, far int) (out []int) {
	for y := max(0, tile/landTiles-far); y <= min(landTiles-1, tile/landTiles+far); y++ {
		for x := max(0, tile%landTiles-far); x <= min(landTiles-1, tile%landTiles+far); x++ {
			out = append(out, y*landTiles+x)
		}
	}
	return out
}

// walkOrder orders pieces so that neighbours follow each other, in squares of 4 × 4.
func walkOrder(tiles []int) {
	key := func(t int) int {
		x, y := t%landTiles, t/landTiles
		if y/4%2 == 1 {
			x = landTiles - 1 - x
		}
		return (y/4*landTiles+x/4)*16 + y%4*4 + x%4
	}
	slices.SortFunc(tiles, func(a, b int) int { return key(a) - key(b) })
}

// measure asks the mod for one piece. ready is false while the land is being loaded.
func (l *land) measure(ctx context.Context, tile int, load, now bool) (ready bool, err error) {
	var out struct {
		Ready         bool
		Height, Water string
	}
	x, y := (landX+tile%landTiles*landTile*landStep)*100, (landY+tile/landTiles*landTile*landStep)*100
	err = l.srv.mods.own(ctx, map[string]any{"action": "terrain", "x": x, "y": y, "size": landTile, "step": landStep * 100, "load": load, "now": now}, &out)
	if err != nil || !out.Ready {
		return false, err
	}
	h, err := landSamples(out.Height)
	if err != nil {
		return false, err
	}
	w, err := landSamples(out.Water)
	if err != nil {
		return false, err
	}
	l.mu.Lock()
	l.merge(tile, h, w, load && !now)
	l.tried[tile] = time.Now()
	l.mu.Unlock()
	return true, nil
}

// next is a piece near a player that is not complete yet, or -1.
func (l *land) next(clients []Client) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	for far := 0; far <= 2; far++ {
		for _, c := range clients {
			if t := tileAt(c.X, c.Y); c.Placed && t >= 0 {
				for _, n := range around(t, far) {
					if l.tiles[n] != tileDone && time.Since(l.tried[n]) > 3*time.Minute {
						return n
					}
				}
			}
		}
	}
	return -1
}

func (l *land) save() {
	l.mu.Lock()
	if l.saved == l.stamp {
		l.mu.Unlock()
		return
	}
	b, stamp := l.bytes(true), l.stamp
	l.mu.Unlock()
	if err := writeFile(landFile, bytes.NewReader(b)); err != nil {
		log.Printf("the land is not saved: %v", err)
	}
	l.mu.Lock()
	l.saved = stamp
	l.mu.Unlock()
}

func (l *land) watch(ctx context.Context) {
	l.mu.Lock()
	l.empty()
	if f, err := os.Open(landFile); err == nil {
		if err := l.read(f); err != nil {
			log.Print(err)
			l.empty()
		}
		f.Close()
	}
	l.stamp = time.Now().Unix() // browsers must not take the state of an earlier run for this one
	l.saved = l.stamp
	l.mu.Unlock()
	wait, stored, since, loading := time.Second, time.Now(), time.Time{}, -1
	for {
		select {
		case <-ctx.Done():
			l.save()
			return
		case <-time.After(wait):
		}
		wait = 2 * time.Second
		if time.Since(stored) > time.Minute {
			stored = time.Now()
			l.save()
		}
		g := l.srv.game.snapshot()
		if !g.Game.Editor {
			wait = 5 * time.Second
			continue
		}
		l.mu.Lock()
		tile := -1
		if len(l.queue) > 0 {
			tile = l.queue[0]
		}
		l.mu.Unlock()
		var err error
		if tile >= 0 {
			if tile != loading {
				loading, since = tile, time.Now()
			}
			var ready bool
			ready, err = l.measure(ctx, tile, true, time.Since(since) > 20*time.Second)
			if wait = 300 * time.Millisecond; ready || err != nil && time.Since(since) > 60*time.Second {
				l.mu.Lock()
				if len(l.queue) > 0 && l.queue[0] == tile {
					l.queue = l.queue[1:]
				}
				done := len(l.queue) == 0
				l.mu.Unlock()
				loading = -1
				wait = 50 * time.Millisecond
				if done {
					l.release(ctx)
				}
			}
		} else if tile = l.next(g.Clients); tile >= 0 {
			_, err = l.measure(ctx, tile, false, true)
			if err != nil {
				l.mu.Lock()
				l.tried[tile] = time.Now()
				l.mu.Unlock()
			}
		}
		if tile >= 0 {
			var code codeError
			old := errors.As(err, &code) && code == "own_bad_action"
			l.mu.Lock()
			l.old = old
			if old {
				l.queue = nil
			}
			l.mu.Unlock()
			if err != nil {
				wait = 5 * time.Second
			}
			if old {
				wait = time.Minute
			}
		}
	}
}

// release lets the game forget the land that was loaded for measuring.
func (l *land) release(ctx context.Context) {
	l.srv.mods.own(ctx, map[string]any{"action": "terrain", "stop": true}, nil)
	l.save()
}

// start makes the queue. Pieces that are complete are left out.
func (l *land) start(want map[int]bool, wider bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	all := map[int]bool{}
	for t := range want {
		far := 0
		if wider {
			far = 2
		}
		for _, n := range around(t, far) {
			all[n] = true
		}
	}
	l.queue = l.queue[:0]
	for t := range all {
		if l.tiles[t] != tileDone {
			l.queue = append(l.queue, t)
		}
	}
	walkOrder(l.queue)
	l.total = len(l.queue)
}

func (s *server) getTerrainState(w http.ResponseWriter, _ *http.Request, _ *Admin) {
	l := &s.land
	l.mu.Lock()
	defer l.mu.Unlock()
	known := 0
	for _, t := range l.tiles {
		if t != tileNew {
			known++
		}
	}
	reply(w, map[string]any{"stamp": l.stamp, "known": known, "of": landTiles * landTiles, "old": l.old, "left": len(l.queue), "total": l.total})
}

func (s *server) getTerrain(w http.ResponseWriter, r *http.Request, _ *Admin) {
	l := &s.land
	l.mu.Lock()
	if r.URL.Query().Get("stamp") == strconv.FormatInt(l.stamp, 10) || l.height == nil {
		l.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if l.pack == nil || l.packed != l.stamp {
		l.pack, l.packed = l.bytes(false), l.stamp
	}
	b, stamp := l.pack, l.packed
	l.mu.Unlock()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Encoding", "gzip") // every browser that can show it understands this
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Stamp", strconv.FormatInt(stamp, 10))
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.Write(b)
}

func (s *server) postTerrain(w http.ResponseWriter, r *http.Request, a *Admin) {
	var in struct{ Action, What string }
	if !readJSON(w, r, &in) {
		return
	}
	l := &s.land
	switch in.Action {
	case "scan":
		if !s.game.snapshot().Game.Editor {
			fail(w, http.StatusConflict, "own_silent")
			return
		}
		want := map[int]bool{}
		if in.What == "all" {
			for i := 0; i < landTiles*landTiles; i++ {
				want[i] = true
			}
		} else if world, _, _, _, _ := s.factory.get(); world != nil {
			for _, list := range [][]thing{world.Things, world.Light} {
				for i := range list {
					if t := tileAt(list[i].X, list[i].Y); t >= 0 && strings.HasPrefix(list[i].Class, "Build_") {
						want[t] = true
					}
				}
			}
		}
		l.start(want, in.What != "all")
		s.log(a, "land_scan", "%s", in.What)
	case "stop":
		l.mu.Lock()
		l.queue = nil
		l.mu.Unlock()
		l.release(r.Context())
	default:
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	reply(w, ok)
}
