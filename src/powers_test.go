package main

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPowers(t *testing.T) {
	role := []string{"god", "free"}
	want := wantedPowers(role, map[string]bool{"free": false, "fly": true})
	if !maps.Equal(want, map[string]bool{"god": true, "free": false, "fly": true}) {
		t.Fatalf("wanted %v", want)
	}
	change, keep := powerChanges(want, nil, map[string]bool{"free": true, "calm": true})
	if !maps.Equal(change, map[string]bool{"god": true, "fly": true, "free": false}) || !maps.Equal(keep, map[string]bool{"god": true, "fly": true}) {
		t.Fatalf("change %v, keep %v", change, keep)
	}
	// The role is gone. What it gave is taken back, what the game had by itself stays.
	change, keep = powerChanges(nil, keep, map[string]bool{"god": true, "fly": false, "calm": true})
	if !maps.Equal(change, map[string]bool{"god": false}) || len(keep) > 0 {
		t.Fatalf("change %v, keep %v", change, keep)
	}
}

func TestTwins(t *testing.T) {
	clients := []Client{{Name: "A", Key: "1"}, {Name: "A", Key: "1"}, {Name: "B", Key: "2"}, {Name: "B", Key: "3"}, {Name: "C"}, {Name: "D", Key: "4"}}
	got := twins(clients, []editPlayer{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}, {ID: "c", Name: "C"}, {ID: "d1", Name: "D"}, {ID: "d2", Name: "D"}})
	if len(got) != 1 || got["1"].ID != "a" {
		t.Fatalf("%v", got)
	}
}

func TestCheatRequests(t *testing.T) {
	yes := []cheatRequest{
		{Action: "rule", What: "nopower", On: true}, {Action: "rule", What: "slots", Value: 5.0}, {Action: "life", What: "kill"}, {Action: "spawn", Class: spawnable[0], Count: 3},
		{Action: "cheat", What: "Trains_RerailAll"}, {Action: "cheat", What: "SetPlanetMovementEnabled", Value: true}, {Action: "cheat", What: "UnlockScannableResource", Value: "Desc_Coal_C"}, {Action: "hunt", Value: 0.0},
	}
	for _, x := range yes {
		if do, _, record := x.request(); do == nil || record == "" {
			t.Errorf("%+v is refused", x)
		}
	}
	no := []cheatRequest{
		{Action: "power"}, {Action: "rule", What: "x"}, {Action: "rule", What: "slots"}, {Action: "rule", What: "speed", Value: 99.0}, {Action: "spawn", Class: "/Game/X.X_C", Count: 1}, {Action: "spawn", Class: spawnable[0], Count: 51},
		{Action: "cheat", What: "PromoteToServerAdmin"}, {Action: "cheat", What: "SetPlanetMovementEnabled", Value: 1.0}, {Action: "cheat", What: "UnlockScannableResource", Value: "x"}, {Action: "life", What: "most"},
	}
	for _, x := range no {
		if do, _, _ := x.request(); do != nil {
			t.Errorf("%+v is allowed", x)
		}
	}
	if got := knownCheats([]string{"SERVER_trains_rerailall", "Other"}); len(got) != 1 || got[0].Name != "Trains_RerailAll" {
		t.Errorf("known %v", got)
	}
}

func TestIcons(t *testing.T) {
	old := modStore
	modStore = t.TempDir()
	defer func() { modStore = old }()
	picture := image.NewNRGBA(image.Rect(0, 0, 256, 512))
	for i := range picture.Pix {
		picture.Pix[i] = 200
	}
	picture.Set(255, 511, color.White)
	var b bytes.Buffer
	png.Encode(&b, picture)
	pack := func(files map[string]string) string {
		p := filepath.Join(t.TempDir(), "x.zip")
		f, _ := os.Create(p)
		z := zip.NewWriter(f)
		for n, x := range files {
			w, _ := z.Create(n)
			w.Write([]byte(x))
		}
		z.Close()
		f.Close()
		return p
	}
	m := &mods{}
	var white bytes.Buffer
	empty := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for i := range empty.Pix {
		empty.Pix[i] = 255
	}
	png.Encode(&white, empty)
	if n, err := m.takeIcons(pack(map[string]string{"icons/a.png": white.String(), "icons/icons.json": `{"Desc_A":"a.png"}`})); n != 0 || err != nil || isFile(filepath.Join(m.icons(), iconMap)) {
		t.Fatalf("white pictures are taken: %d %v", n, err)
	}
	os.MkdirAll(m.icons(), 0755)
	os.WriteFile(filepath.Join(m.icons(), "a.png"), white.Bytes(), 0644)
	if m.dropBlank(); isFile(filepath.Join(m.icons(), "a.png")) {
		t.Fatal("old white pictures stay")
	}
	n, err := m.takeIcons(pack(map[string]string{"icons/a.png": b.String(), "icons/bad.png": "no", "icons/icons.json": `{"Desc_A":"a.png","Desc_B":"a.png","Desc_C":"bad.png","Desc_D":"../../a.png","Desc_E":"none.png","Desc_F":"bad.png"}`}))
	if err != nil || n != 2 {
		t.Fatalf("%d %v", n, err)
	}
	f, err := os.Open(filepath.Join(m.icons(), "a.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	small, err := png.Decode(f)
	if err != nil || small.Bounds().Dx() != 64 || small.Bounds().Dy() != 128 {
		t.Fatalf("%v %v", small.Bounds(), err)
	}
	if c := color.NRGBAModel.Convert(small.At(5, 5)).(color.NRGBA); c.R < 198 || c.R > 202 || c.A < 198 || c.A > 202 {
		t.Errorf("colour %v", c)
	}
	m.dropBlank()
	if n, err := m.takeIcons(pack(map[string]string{"x": "y"})); n != 0 || err != nil || !isFile(filepath.Join(m.icons(), "a.png")) {
		t.Errorf("a package without pictures: %d %v", n, err)
	}
	// shapes of buildings
	head := `{"low":[0,0,0],"size":[1,1,1],"lods":[{"v":[0,3],"i":[48,3,2],"parts":[[0,0,3]]}]}`
	for len(head)%4 != 0 {
		head += " "
	}
	shape := func(last byte) string {
		return string([]byte{byte(len(head)), 0, 0, 0}) + head + strings.Repeat("\x00", 48) + string([]byte{0, 0, 1, 0, last, 0, 0, 0})
	}
	list := `{"materials":[{"t":"s.png","m":"none.png","k":0,"c":[1,1,1],"r":1}],"classes":{"Build_A":{"f":"Build_A.bin"},"Build_B":{"f":"Build_B.bin","way":true},"Build_C":{"f":"../Build_A.bin"},"Build_D":{"f":"Build_D.bin"}}}`
	pkg := pack(map[string]string{"models/models.json": list, "models/s.png": b.String(), "models/Build_A.bin": shape(2), "models/Build_B.bin": shape(3), "models/Build_D.bin": "short"})
	if n, err := m.takeModels(pkg); n != 1 || err != nil {
		t.Fatalf("shapes: %d %v", n, err)
	}
	if kept, _ := os.ReadFile(filepath.Join(m.models(), modelMap)); !strings.Contains(string(kept), `"m":""`) || strings.Contains(string(kept), "Build_B") || !isFile(filepath.Join(m.models(), "s.png")) {
		t.Errorf("shapes: %s", kept)
	}
	if n, err := m.takeModels(pack(map[string]string{"x": "y"})); n != 0 || err != nil || !isFile(filepath.Join(m.models(), "Build_A.bin")) {
		t.Errorf("a package without shapes: %d %v", n, err)
	}
	// the landscape
	field := func(side int) string { return strings.Repeat("\x00", side*side*2) }
	world := map[string]string{"land/land.json": `{"ground":{"x":-10,"y":0,"step":2,"side":64,"low":-5,"unit":0.01,"means":[[1,1,1]]},"materials":[{"t":"s.png","m":"s.png","k":5,"c":[1,1,1],"r":0,"w":[24,4]}],"shapes":[{"f":"r.bin","r":3,"k":"rock","at":0,"n":2},{"f":"r.bin","r":3,"k":"rock","at":1,"n":2}]}`,
		"land/height.bin": field(64), "land/water.bin": field(landSide), "land/ground.png": b.String(), "land/layers.png": b.String(), "land/things.bin": strings.Repeat("\x00", 56), "land/s.png": b.String(), "land/r.bin": shape(2)}
	if ok, err := m.takeWorld(pack(world)); !ok || err != nil {
		t.Fatalf("landscape: %v", err)
	}
	if kept, _ := os.ReadFile(filepath.Join(m.world(), worldMap)); strings.Count(string(kept), "r.bin") != 1 || strings.Count(string(kept), "s.png") != 2 {
		t.Errorf("landscape: %s", kept)
	}
	world["land/height.bin"] = "short"
	if ok, err := m.takeWorld(pack(world)); ok || err == nil || !isFile(filepath.Join(m.world(), "height.bin")) {
		t.Errorf("a broken landscape: %v %v", ok, err)
	}
	to := filepath.Join(t.TempDir(), "icons")
	if err := restoreFiles(m.icons(), to, iconMap, iconFile); err != nil || !isFile(filepath.Join(to, iconMap)) {
		t.Errorf("restore: %v", err)
	}
}
