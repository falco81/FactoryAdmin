package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Pictures of items, buildings and unlocks come with the package of the own mod, which the administrator builds.
// They are kept on the server only. FactoryAdmin itself brings no pictures of the game.

const (
	iconDir  = "icons"
	iconMap  = "icons.json"
	iconSide = 128
)

var (
	iconFile  = regexp.MustCompile(`^[A-Za-z0-9_\-]{1,150}\.png$`)
	iconClass = regexp.MustCompile(`^[A-Za-z0-9_\-]{1,150}$`)
)

func (m *mods) icons() string { return filepath.Join(m.store(), iconDir) }

// smaller averages the points of a picture, so that small ones stay clean.
func smaller(src image.Image, side int) image.Image {
	b := src.Bounds()
	if b.Dx() <= side && b.Dy() <= side {
		return src
	}
	most := max(b.Dx(), b.Dy())
	w, h := max(1, b.Dx()*side/most), max(1, b.Dy()*side/most)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			var r, g, bl, a, n uint64
			for sy := y * b.Dy() / h; sy < max((y+1)*b.Dy()/h, y*b.Dy()/h+1); sy++ {
				for sx := x * b.Dx() / w; sx < max((x+1)*b.Dx()/w, x*b.Dx()/w+1); sx++ {
					cr, cg, cb, ca := src.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					r, g, bl, a, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), a+uint64(ca), n+1
				}
			}
			out.Set(x, y, color.RGBA64{uint16(r / n), uint16(g / n), uint16(bl / n), uint16(a / n)})
		}
	}
	return out
}

// blank finds pictures with nothing in them. The modding project of the game has only white ones.
func blank(p image.Image) bool {
	b := p.Bounds()
	r, g, bl, a := p.At(b.Min.X, b.Min.Y).RGBA()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if r2, g2, b2, a2 := p.At(x, y).RGBA(); r2 != r || g2 != g || b2 != bl || a2 != a {
				return false
			}
		}
	}
	return true
}

// dropBlank removes pictures that an older version took although there was nothing in them.
func (m *mods) dropBlank() {
	list, _ := filepath.Glob(filepath.Join(m.icons(), "*.png"))
	for _, name := range list {
		f, err := os.Open(name)
		if err != nil {
			return
		}
		p, err := png.Decode(f)
		f.Close()
		if err == nil && !blank(p) {
			return // the package had real pictures
		}
	}
	if len(list) > 0 {
		log.Printf("icons: %d pictures of the game are empty and were removed", len(list))
		os.RemoveAll(m.icons())
	}
}

func readIcon(f *zip.File) ([]byte, error) {
	in, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer in.Close()
	b, err := io.ReadAll(io.LimitReader(in, 32<<20))
	if err != nil {
		return nil, err
	}
	size, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if size.Width < 1 || size.Height < 1 || size.Width > 4096 || size.Height > 4096 {
		return nil, errors.New("the picture is too large")
	}
	p, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if blank(p) {
		return nil, errors.New("the picture is empty")
	}
	var out bytes.Buffer
	err = png.Encode(&out, smaller(p, iconSide))
	return out.Bytes(), err
}

// takeIcons replaces the pictures by those in a package. Without any in it the older ones stay.
func (m *mods) takeIcons(pkg string) (int, error) {
	z, err := zip.OpenReader(pkg)
	if err != nil {
		return 0, err
	}
	defer z.Close()
	files, known := map[string]*zip.File{}, map[string]string{}
	for _, f := range z.File {
		if name, found := strings.CutPrefix(strings.ReplaceAll(f.Name, `\`, "/"), iconDir+"/"); found {
			files[name] = f
		}
	}
	if files[iconMap] == nil {
		return 0, nil
	}
	in, err := files[iconMap].Open()
	if err != nil {
		return 0, err
	}
	err = json.NewDecoder(io.LimitReader(in, 4<<20)).Decode(&known)
	in.Close()
	if err != nil {
		return 0, err
	}
	tmp := m.icons() + ".new"
	os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0755); err != nil {
		return 0, err
	}
	written, out := map[string]bool{}, map[string]string{}
	for class, name := range known {
		if !iconClass.MatchString(class) || !iconFile.MatchString(name) || files[name] == nil || len(written) > 5000 {
			continue
		}
		if done, tried := written[name]; !tried {
			b, err := readIcon(files[name])
			if err != nil {
				log.Printf("icons: %s: %v", name, err)
			} else if err := os.WriteFile(filepath.Join(tmp, name), b, 0644); err != nil {
				return 0, err
			}
			written[name] = err == nil
			done = err == nil
			if !done {
				continue
			}
		} else if !done {
			continue
		}
		out[class] = name
	}
	if len(out) == 0 {
		return 0, nil
	}
	j, _ := json.Marshal(out)
	if err := os.WriteFile(filepath.Join(tmp, iconMap), j, 0644); err != nil {
		return 0, err
	}
	return len(out), replaceDir(tmp, m.icons())
}

// replaceDir puts a directory in the place of another one.
func replaceDir(from, to string) error {
	old := to + ".old"
	os.RemoveAll(old)
	if err := os.Rename(to, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Rename(from, to); err != nil {
		os.Rename(old, to)
		return err
	}
	return os.RemoveAll(old)
}

func (s *server) getIcons(w http.ResponseWriter, r *http.Request, _ *Admin) {
	known := map[string]string{}
	if b, err := os.ReadFile(filepath.Join(s.mods.icons(), iconMap)); err == nil {
		json.Unmarshal(b, &known)
	}
	replyPacked(w, r, map[string]any{"icons": known})
}

func (s *server) getIcon(w http.ResponseWriter, r *http.Request, _ *Admin) {
	name := r.URL.Query().Get("name")
	if !iconFile.MatchString(name) || !isFile(filepath.Join(s.mods.icons(), name)) {
		fail(w, http.StatusNotFound, "not_a_picture")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, r, filepath.Join(s.mods.icons(), name))
}

// restoreFiles copies pictures or shapes from a backup.
func restoreFiles(from, to, list string, good *regexp.Regexp) error {
	found, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	tmp := to + ".new"
	os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0755); err != nil {
		return err
	}
	for _, f := range found {
		if f.Name() != list && !good.MatchString(f.Name()) || !f.Type().IsRegular() {
			continue
		}
		if err := copyFile(filepath.Join(from, f.Name()), filepath.Join(tmp, f.Name())); err != nil {
			return err
		}
	}
	return replaceDir(tmp, to)
}
