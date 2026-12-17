package main

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/plugins/game/spritestack"
)

func compare(c config, r *spritestack.Renderer, a *spritestack.Assets) error {
	if len(a.Refs) == 0 || len(a.Objects) == 0 {
		return errors.New("no object references")
	}
	var picture *image.RGBA
	var anyDiff, farDiff, total int
	for _, d := range a.Objects {
		if d.View <= 0 || d.View > 16384 || filepath.Base(d.ID) != d.ID {
			return fmt.Errorf("invalid reference %q", d.ID)
		}
		cam := newFieldCamera(d.View, d.View, defaultTiltDegrees)
		half := float32(d.View) * .5
		pos := vec{d.Pos[0] - half, (d.Pos[1] - half) / .75}
		for i, ref := range a.Refs {
			scene := spritestack.NewScene(vec{})
			obj := spritestack.Place(d, pos)
			obj.Turn, obj.Sway = ref.Turn*float32(math.Pi/180), 0
			scene.Objects = []spritestack.Object{obj}
			scene.Time = ref.T
			r.Prepare(scene, cam, spritestack.Options{BottomUp: c.draw.BottomUp})
			if err := r.Draw(nil); err != nil {
				return err
			}
			var err error
			picture, err = r.Read(picture)
			if err != nil {
				return err
			}
			name := fmt.Sprintf("%s-%d.png", d.ID, i)
			if c.out != "" {
				if err = savePNG(filepath.Join(c.out, name), picture, 1); err != nil {
					return err
				}
			}
			n, far, err := comparePNG(filepath.Join(c.assets, "ref", name), picture)
			if err != nil {
				return err
			}
			if n > 0 {
				fmt.Printf("%s: %d pixels differ, %d off by more than 2 levels\n", name, n, far)
			}
			anyDiff += n
			farDiff += far
			total += d.View * d.View
		}
	}
	fmt.Printf("%s  %d pictures, %d pixels, %d different, %d off by more than 2 levels\n", verdict(farDiff == 0), len(a.Objects)*len(a.Refs), total, anyDiff, farDiff)
	if farDiff > 0 {
		return errors.New("object comparison failed")
	}
	return nil
}

func comparePNG(path string, got *image.RGBA) (different, far int, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	want, err := png.Decode(f)
	if err != nil {
		return 0, 0, err
	}
	if want.Bounds() != got.Rect {
		return 0, 0, fmt.Errorf("%s: reference size %v, got %v", path, want.Bounds(), got.Rect)
	}
	ref := image.NewNRGBA(got.Rect)
	draw.Draw(ref, ref.Rect, want, want.Bounds().Min, draw.Src)
	for i := 0; i < len(got.Pix); i += 4 {
		d := 0
		for k := range 3 {
			v := int(got.Pix[i+k]) - int(ref.Pix[i+k])
			d = max(d, v, -v)
		}
		if d > 0 {
			different++
		}
		if d > 2 {
			far++
		}
	}
	return different, far, nil
}
