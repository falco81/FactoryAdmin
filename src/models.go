package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Shapes and surfaces of buildings for the 3D map come with the package of the own mod, like the pictures of items.
// They are kept on the server only. What is in the files is described in mod/pictures/Models.cs.

const (
	modelDir = "models"
	modelMap = "models.json"
)

var modelFile = regexp.MustCompile(`^[A-Za-z0-9_\-]{1,150}\.(png|bin)$`)

type modelSurface struct {
	Texture string     `json:"t"`
	Mask    string     `json:"m"`
	Kind    int        `json:"k"`
	Colour  [3]float64 `json:"c"`
	Mirror  int        `json:"r"`
	Wide    []float64  `json:"w,omitempty"`
}

type modelClass struct {
	File string `json:"f"`
	Way  bool   `json:"way,omitempty"`
}

type modelList struct {
	Materials []modelSurface        `json:"materials"`
	Classes   map[string]modelClass `json:"classes"`
}

func (m *mods) models() string { return filepath.Join(m.store(), modelDir) }

func readZipped(f *zip.File, most int64) ([]byte, error) {
	in, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer in.Close()
	b, err := io.ReadAll(io.LimitReader(in, most+1))
	if err == nil && int64(len(b)) > most {
		err = errors.New("the file is too large")
	}
	return b, err
}

// checkShape makes sure that the graphics card of a browser is never asked for something outside of the file.
func checkShape(b []byte, surfaces int) error {
	if len(b) < 8 {
		return errors.New("the file is too short")
	}
	size := int64(binary.LittleEndian.Uint32(b))
	if size > int64(len(b)-4) || size%4 != 0 {
		return errors.New("the head is broken")
	}
	var head struct {
		Low, Size []float64
		Lods      []struct {
			V, I  []int64
			Parts [][]int64
		}
	}
	if err := json.Unmarshal(b[4:4+size], &head); err != nil {
		return err
	}
	if len(head.Low) != 3 || len(head.Size) != 3 || len(head.Lods) < 1 || len(head.Lods) > 2 {
		return errors.New("the head is not complete")
	}
	data := b[4+size:]
	inside := func(at, count, each int64) bool {
		return at >= 0 && at%4 == 0 && count > 0 && count < 1<<24 && at+count*each <= int64(len(data))
	}
	for _, l := range head.Lods {
		if len(l.V) != 2 || len(l.I) != 3 || l.I[2] != 2 && l.I[2] != 4 || !inside(l.V[0], l.V[1], 16) || !inside(l.I[0], l.I[1], l.I[2]) || len(l.Parts) > 1000 {
			return errors.New("the numbers are outside of the file")
		}
		for _, p := range l.Parts {
			if len(p) != 3 || p[0] < 0 || p[0] >= int64(surfaces) || p[1] < 0 || p[2] < 0 || p[1]+p[2] > l.I[1] {
				return errors.New("a part is outside of the shape")
			}
		}
		for i := range l.I[1] {
			var n int64
			if l.I[2] == 2 {
				n = int64(binary.LittleEndian.Uint16(data[l.I[0]+i*2:]))
			} else {
				n = int64(binary.LittleEndian.Uint32(data[l.I[0]+i*4:]))
			}
			if n >= l.V[1] {
				return errors.New("a corner is missing")
			}
		}
	}
	return nil
}

func inFolder(z *zip.ReadCloser, dir string) map[string]*zip.File {
	files := map[string]*zip.File{}
	for _, f := range z.File {
		if name, found := strings.CutPrefix(strings.ReplaceAll(f.Name, `\`, "/"), dir+"/"); found {
			files[name] = f
		}
	}
	return files
}

// checked copies files of a package that are what they should be.
type checked struct {
	files map[string]*zip.File
	to    string
	total int
}

// take copies a file. A broken one is left out, only a full disk ends it all.
func (c *checked) take(name, end string, most int64, check func([]byte) error) (bool, error) {
	if c.files[name] == nil || !modelFile.MatchString(name) || !strings.HasSuffix(name, end) || c.total > 1<<30 {
		return false, nil
	}
	b, err := readZipped(c.files[name], most)
	if err == nil {
		err = check(b)
	}
	if err != nil {
		log.Printf("models: %s: %v", name, err)
		return false, nil
	}
	c.total += len(b)
	return true, os.WriteFile(filepath.Join(c.to, name), b, 0644)
}

func checkPicture(b []byte) error {
	p, err := png.DecodeConfig(bytes.NewReader(b))
	if err == nil && (p.Width < 1 || p.Height < 1 || p.Width > 4096 || p.Height > 4096) {
		err = errors.New("the picture is too large")
	}
	return err
}

// surfaces copies the pictures of surfaces and forgets the names of those that are not there.
func (c *checked) surfaces(list []modelSurface) error {
	for i := range list {
		for _, name := range []*string{&list[i].Texture, &list[i].Mask} {
			if *name == "" || c.done(*name) {
				continue
			}
			good, err := c.take(*name, ".png", 32<<20, checkPicture)
			if err != nil {
				return err
			}
			if !good {
				*name = ""
			}
		}
	}
	return nil
}

func (c *checked) done(name string) bool {
	return modelFile.MatchString(name) && isFile(filepath.Join(c.to, name))
}

// takeModels replaces the shapes by those in a package. Without any in it the older ones stay.
func (m *mods) takeModels(pkg string) (int, error) {
	z, err := zip.OpenReader(pkg)
	if err != nil {
		return 0, err
	}
	defer z.Close()
	files := inFolder(z, modelDir)
	if files[modelMap] == nil {
		return 0, nil
	}
	var list modelList
	b, err := readZipped(files[modelMap], 8<<20)
	if err == nil {
		err = json.Unmarshal(b, &list)
	}
	if err != nil {
		return 0, err
	}
	if len(list.Materials) > 5000 || len(list.Classes) > 5000 {
		return 0, errors.New("there are too many shapes")
	}
	tmp := m.models() + ".new"
	os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0755); err != nil {
		return 0, err
	}
	c := &checked{files: files, to: tmp}
	if err := c.surfaces(list.Materials); err != nil {
		return 0, err
	}
	for class, x := range list.Classes {
		good := iconClass.MatchString(class)
		if good {
			if good, err = c.take(x.File, ".bin", 32<<20, func(b []byte) error { return checkShape(b, len(list.Materials)) }); err != nil {
				return 0, err
			}
		}
		if !good {
			delete(list.Classes, class)
		}
	}
	if len(list.Classes) == 0 {
		return 0, nil
	}
	j, _ := json.Marshal(list)
	if err := os.WriteFile(filepath.Join(tmp, modelMap), j, 0644); err != nil {
		return 0, err
	}
	return len(list.Classes), replaceDir(tmp, m.models())
}

func fileVersion(name string) string {
	f, err := os.Stat(name)
	if err != nil {
		return ""
	}
	return strconv.FormatInt(f.ModTime().UnixNano(), 36)
}

func (s *server) getModels(w http.ResponseWriter, r *http.Request, _ *Admin) {
	list, version := modelList{Materials: []modelSurface{}, Classes: map[string]modelClass{}}, ""
	name := filepath.Join(s.mods.models(), modelMap)
	if b, err := os.ReadFile(name); err == nil && json.Unmarshal(b, &list) == nil {
		version = fileVersion(name)
	}
	replyPacked(w, r, map[string]any{"materials": list.Materials, "classes": list.Classes, "version": version})
}

func (s *server) getModel(w http.ResponseWriter, r *http.Request, _ *Admin) {
	sendModel(w, r, s.mods.models())
}

func sendModel(w http.ResponseWriter, r *http.Request, dir string) {
	name := r.URL.Query().Get("name")
	path := filepath.Join(dir, name)
	if !modelFile.MatchString(name) || !isFile(path) {
		fail(w, http.StatusNotFound, "not_a_picture")
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable") // the address has the version in it
	if strings.HasSuffix(name, ".png") {
		w.Header().Set("Content-Type", "image/png")
		http.ServeFile(w, r, path)
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		oops(w, fmt.Errorf("models: %w", err))
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Write(b)
		return
	}
	w.Header().Set("Content-Encoding", "gzip")
	z, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
	z.Write(b)
	z.Close()
}
