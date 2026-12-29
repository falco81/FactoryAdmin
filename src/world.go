package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
)

// The landscape as it is in the files of the game: ground, rocks, trees and water. It comes with the package of the own mod,
// like the shapes of buildings, and is kept on the server only. What is in the files is described in mod/pictures/Land.cs.

const (
	worldDir   = "land"
	worldMap   = "land.json"
	worldThing = 28 // bytes of one thing
	worldMost  = 128 << 20
)

type worldGround struct {
	X     float64      `json:"x"`
	Y     float64      `json:"y"`
	Step  float64      `json:"step"`
	Side  int          `json:"side"`
	Low   float64      `json:"low"`
	Unit  float64      `json:"unit"`
	Means [][3]float64 `json:"means"`
}

type worldShape struct {
	File   string  `json:"f"`
	Radius float64 `json:"r"`
	Kind   string  `json:"k"`
	At     int     `json:"at"`
	Count  int     `json:"n"`
}

type worldList struct {
	Ground    worldGround    `json:"ground"`
	Materials []modelSurface `json:"materials"`
	Shapes    []worldShape   `json:"shapes"`
}

func (m *mods) world() string { return filepath.Join(m.store(), worldDir) }

// takeWorld replaces the landscape by the one in a package. Without any in it the older one stays.
func (m *mods) takeWorld(pkg string) (bool, error) {
	z, err := zip.OpenReader(pkg)
	if err != nil {
		return false, err
	}
	defer z.Close()
	files := inFolder(z, worldDir)
	if files[worldMap] == nil {
		return false, nil
	}
	var list worldList
	b, err := readZipped(files[worldMap], 8<<20)
	if err == nil {
		err = json.Unmarshal(b, &list)
	}
	if err != nil {
		return false, err
	}
	g := list.Ground
	if g.Side < 64 || g.Side > 4096 || g.Side%64 != 0 || g.Step < 0.5 || g.Step > 64 || g.Unit <= 0 || len(g.Means) < 1 || len(g.Means) > 64 || len(list.Materials) > 5000 || len(list.Shapes) > 5000 {
		return false, errors.New("the numbers of the landscape are wrong")
	}
	tmp := m.world() + ".new"
	os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0755); err != nil {
		return false, err
	}
	c := &checked{files: files, to: tmp}
	size := func(want int) func([]byte) error {
		return func(b []byte) error {
			if len(b) != want {
				return errors.New("the file has another size")
			}
			return nil
		}
	}
	things := 0
	for _, x := range []struct {
		name, end string
		check     func([]byte) error
	}{
		{"height.bin", ".bin", size(g.Side * g.Side * 2)}, {"water.bin", ".bin", size(landSide * landSide * 2)},
		{"ground.png", ".png", checkPicture}, {"layers.png", ".png", checkPicture},
		{"things.bin", ".bin", func(b []byte) error { things = len(b) / worldThing; return nil }},
	} {
		good, err := c.take(x.name, x.end, worldMost, x.check)
		if err == nil && !good {
			err = errors.New("the landscape is not complete: " + x.name)
		}
		if err != nil {
			return false, err
		}
	}
	if err := c.surfaces(list.Materials); err != nil {
		return false, err
	}
	shapes := []worldShape{}
	for _, x := range list.Shapes {
		if x.At < 0 || x.Count < 1 || x.Count > things || x.At > things-x.Count {
			continue
		}
		good, err := c.take(x.File, ".bin", 32<<20, func(b []byte) error { return checkShape(b, len(list.Materials)) })
		if err != nil {
			return false, err
		}
		if good {
			shapes = append(shapes, x)
		}
	}
	list.Shapes = shapes
	j, _ := json.Marshal(list)
	if err := os.WriteFile(filepath.Join(tmp, worldMap), j, 0644); err != nil {
		return false, err
	}
	return true, replaceDir(tmp, m.world())
}

func (s *server) getLand(w http.ResponseWriter, r *http.Request, _ *Admin) {
	name := filepath.Join(s.mods.world(), worldMap)
	var list worldList
	b, err := os.ReadFile(name)
	if err != nil || json.Unmarshal(b, &list) != nil {
		replyPacked(w, r, map[string]any{"version": ""})
		return
	}
	replyPacked(w, r, map[string]any{"version": fileVersion(name), "ground": list.Ground, "materials": list.Materials, "shapes": list.Shapes})
}

func (s *server) getLandFile(w http.ResponseWriter, r *http.Request, _ *Admin) {
	sendModel(w, r, s.mods.world())
}
