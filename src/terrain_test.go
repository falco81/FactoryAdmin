package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
)

func TestLand(t *testing.T) {
	l := &land{}
	l.empty()
	h, w := make([]int16, landTile*landTile), make([]int16, landTile*landTile)
	for i := range h {
		h[i], w[i] = int16(i), landNone
	}
	h[5] = landNone
	at := tileAt(landX*100+landTile*landStep*250, landY*100+landTile*landStep*150)
	if at != landTiles+2 {
		t.Fatalf("tile %d", at)
	}
	if tileAt(landX*100-1, 0) != -1 || tileAt(0, 1e9) != -1 {
		t.Fatal("outside of the map")
	}
	if !l.merge(at, h, w, false, false) || l.tiles[at] != tilePart || l.merge(at, h, w, false, false) {
		t.Fatal("first piece")
	}
	place := func(i int) int { return (landTile+i/landTile)*landSide + 2*landTile + i%landTile }
	if l.height[place(40)] != 40 || l.height[place(5)] != landNone {
		t.Fatal("wrong place")
	}
	h[5], h[6] = 77, landNone // the land is loaded elsewhere now
	if !l.merge(at, h, w, false, false) || l.tiles[at] != tileDone || l.height[place(5)] != 77 || l.height[place(6)] != 6 {
		t.Fatal("what was known is lost")
	}
	b := l.bytes(true)
	n := &land{}
	n.empty()
	if err := n.read(bytes.NewReader(b)); err != nil || n.height[place(40)] != 40 || n.tiles[at] != tileDone {
		t.Fatal(err)
	}
	if n.read(bytes.NewReader(b[:len(b)/2])) == nil || n.read(bytes.NewReader(nil)) == nil {
		t.Fatal("a damaged file is accepted")
	}
	h[6] = 6
	if l.merge(at, h, w, true, false); !l.merge(at+1, h, w, false, true) || l.tiles[at+1] != tilePart {
		t.Fatal("a piece that was not loaded completely is taken for a good one")
	}
	if blockOf(at) != 0 || blockOf(landTiles*9+13) != landTiles*8+12 {
		t.Fatal("block")
	}
	if n.join(l); n.height[place(40)+landTile] != 40 || n.tiles[at+1] != tilePart {
		t.Fatal("join")
	}
	dir := t.TempDir()
	os.WriteFile(dir+"/a", l.bytes(true), 0600)
	os.WriteFile(dir+"/b", b, 0600)
	if err := restoreLand(dir+"/a", dir+"/b"); err != nil || restoreLand(dir+"/a", dir+"/new") != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/b", "/new"} {
		x := &land{}
		x.empty()
		f, _ := os.ReadFile(dir + p)
		if err := x.read(bytes.NewReader(f)); err != nil || x.tiles[at] != tileDone || x.tiles[at+1] != tilePart {
			t.Fatal(p, err)
		}
	}
	l.loadQueue([]byte(`[-1, 999999, 5, ` + strconv.Itoa(at) + `, 7]`))
	if len(l.queue) != 2 || l.total != 2 {
		t.Fatalf("restored queue %v", l.queue)
	}
	l.tiles[at+1] = tileNew
	l.start(map[int]bool{at: true}, true, false)
	if want := len(around(at, 2)) - 1; len(l.queue) != want || l.total != want {
		t.Fatalf("queue %d", len(l.queue))
	}
	all := map[int]bool{}
	for i := range l.tiles {
		all[i], l.tiles[i] = true, tileDone
	}
	if l.start(all, false, false); len(l.queue) != 0 {
		t.Fatal("complete pieces are measured without being asked for")
	}
	if l.start(all, false, true); len(l.queue) != len(l.tiles) {
		t.Fatal("the whole map cannot be measured again")
	}
	sea := &land{}
	sea.empty()
	none := slices.Repeat([]int16{landNone}, landTile*landTile)
	if !sea.merge(at, none, h, true, false) || sea.water[place(40)] != 40 || sea.height[place(40)] != landNone || sea.tiles[at] != tileDone {
		t.Fatal("water without a bottom is lost")
	}
	clear(l.tiles)
	c := []Client{{Placed: true, X: landX*100 + 1, Y: landY*100 + 1}}
	first := l.next(c)
	if first != 0 {
		t.Fatalf("next %d", first)
	}
	l.tried[0] = time.Now()
	if l.next(c) == 0 {
		t.Fatal("asked again at once")
	}
}

// Satisfactory 1.2 writes the builder as a byte and an int32, older versions as two bytes.
func TestLightOfNewSaves(t *testing.T) {
	for _, c := range []struct{ version, kind, size int }{{60, 4, 5}, {58, 3, 5}, {56, 3, 2}, {53, 2, 0}, {60, 3, 2}} {
		var b bytes.Buffer
		num := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
		str := func(s string) {
			if s == "" {
				num(int32(0))
				return
			}
			num(int32(len(s) + 1))
			b.WriteString(s + "\x00")
		}
		ref := func(s string) { str(""); str(s) }
		num(int32(c.kind))
		num(int32(2))
		for _, class := range []string{"Build_Foundation_8x1_01_C", "Build_Wall_8x4_01_C"} {
			ref("/Game/" + class + "." + class)
			num(int32(3))
			for i := 0; i < 3; i++ {
				for _, v := range []float64{0, 0, 0, 1, float64(i) * 800, 100, 200, 1, 1, 1} {
					num(v)
				}
				for k := 0; k < 4; k++ {
					ref("")
				}
				b.Write(make([]byte, 32))
				ref("")
				b.WriteByte(0)
				ref("")
				ref("")
				num(int32(0))
				b.Write(bytes.Repeat([]byte{255}, c.size))
			}
		}
		r := &worldReader{w: &world{}}
		r.light(&props{bin: bin{b: b.Bytes()}, full: true}, c.version)
		if len(r.w.Light) != 6 || r.w.Light[5].Class != "Build_Wall_8x4_01_C" || math.Abs(r.w.Light[5].X-1600) > 0.1 {
			t.Fatalf("%+v: %d parts", c, len(r.w.Light))
		}
	}
}
