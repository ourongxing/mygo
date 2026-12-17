package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"math"
	"os"
	"strings"

	"github.com/egoist/mygo/plugins/game/spatial"
	"github.com/egoist/mygo/plugins/game/spritestack"
)

type level struct {
	World, Focus [2]float64
	Walls        []struct {
		Pos, Half, Rot [2]float64
		R              float64
	}
	IDs     []string
	Objects [][]float64
	Marks   map[string][][2]float64
	Wind    struct{ Strength float64 }
	Meadow  struct {
		Yard        [2]float64
		Radius      float64 `json:"yard_r"`
		Swing, Half float64
		Length      float64 `json:"swing_len"`
		Stream      struct {
			Y, Swing, Half float64
			Length         float64 `json:"swing_len"`
		}
	}
	Lights []spritestack.Light
}

type definition struct {
	ID          string
	W, H, Count int
	Sway        float64
	Solid       spritestack.Solid
	Paints      []struct{ Frames []string }
}

type placement struct {
	spritestack.Object
	wind, reach float64
	grass       bool
}

func (v *viewer) add(item placement) {
	v.items = append(v.items, item)
	v.top = max(v.top, item.Model.Count)
	v.grid.Add(spatial.Around(float64(item.Pos[0]), float64(item.Pos[1]), item.reach))
}

func readJSON(files fs.FS, path string, out any) error {
	data, err := fs.ReadFile(files, path)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func load(root string, raw bool) (*viewer, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	files := dir.FS()
	var manifest struct{ Objects []definition }
	v := &viewer{size: image.Pt(width, height), raw: raw}
	if err := readJSON(files, "levels/field.json", &v.level); err != nil {
		return nil, err
	}
	if err := readJSON(files, "assets/objects.json", &manifest); err != nil {
		return nil, err
	}
	defs := map[string]definition{}
	for _, d := range manifest.Objects {
		defs[d.ID] = d
	}
	atlas := spritestack.NewAtlas(4096, 2048)
	for _, w := range v.level.Walls {
		if w.R > 0 {
			v.space.AddCircle(w.Pos[0], w.Pos[1], w.R)
		} else if w.Half[0] > 0 && w.Half[1] > 0 {
			v.space.AddBox(w.Pos[0], w.Pos[1], w.Half[0], w.Half[1], math.Atan2(w.Rot[1], w.Rot[0]))
		}
	}
	models := map[string]*spritestack.Model{}
	for i, a := range v.level.Objects {
		if len(a) < 5 || len(a) > 6 || a[0] != math.Trunc(a[0]) || a[0] < 0 || a[0] >= float64(len(v.level.IDs)) {
			return nil, fmt.Errorf("unsupported placement %d", i)
		}
		id := v.level.IDs[int(a[0])]
		d := defs[id]
		if a[4] != math.Trunc(a[4]) || a[4] < 0 || a[4] >= float64(len(d.Paints)) || len(d.Paints[int(a[4])].Frames) == 0 {
			return nil, fmt.Errorf("missing model or paint for %s", id)
		}
		path := "assets/" + d.Paints[int(a[4])].Frames[0]
		m := models[path]
		if m == nil {
			f, err := files.Open(path)
			if err != nil {
				return nil, err
			}
			img, err := png.Decode(f)
			f.Close()
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			if d.W <= 0 || d.Count <= 0 || img.Bounds().Dx() != d.W*d.Count || img.Bounds().Dy() != d.H {
				return nil, fmt.Errorf("invalid slice sheet for %s", id)
			}
			m, err = atlas.Add(img, d.W)
			if err != nil {
				return nil, err
			}
			models[path] = m
		}
		sway := d.Sway
		if len(a) > 5 && a[5] >= 0 {
			sway = a[5]
		}
		o := spritestack.Object{Model: m, Pos: spritestack.V{float32(a[1]), float32(a[2])}, Turn: float32(a[3])}
		if sway < 1 && d.W <= 2*d.H {
			o.Shadow = float32(min(d.W, d.H)) * .28
		}
		if d.Solid.R > 0 {
			v.space.AddCircle(a[1], a[2], float64(d.Solid.R))
		} else if d.Solid.Half[0] > 0 && d.Solid.Half[1] > 0 {
			v.space.AddBox(a[1], a[2], float64(d.Solid.Half[0]), float64(d.Solid.Half[1]), a[3])
		}
		grass := strings.HasPrefix(id, "grass") || strings.HasPrefix(id, "pampas")
		wind := float64(m.Count) * sway * v.level.Wind.Strength
		reach := math.Hypot(float64(d.W), float64(d.H))/2 + 2 + wind
		if grass {
			reach += 12
		}
		v.add(placement{Object: o, wind: wind, reach: reach, grass: grass})
	}
	v.level.Objects = nil
	v.poses, err = hiker(atlas)
	if err != nil {
		return nil, err
	}
	v.scene = newScene(atlas.Image(), raw)
	v.focus = v.level.Focus
	v.tilt = math.Pi / 6
	v.paints = len(models)
	return v, nil
}

// A viewer starting without lighting needs only the original colors.
// Use the same RGBA path for edited sheets with translucency or too many
// colors. Either scene also supports toggling lighting while running.
func newScene(img *image.RGBA, raw bool) *spritestack.Canvas {
	if !raw {
		if indexed, err := spritestack.NewIndexedCanvas(img); err == nil {
			return indexed
		}
	}
	return spritestack.NewCanvas(img)
}
