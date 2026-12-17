//go:build darwin && !ios

package spritestack

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"testing"

	"github.com/egoist/mygo/internal/gpu/metal"
	"github.com/egoist/mygo/internal/scene"
)

// Pan across a still stack while a moving one passes behind it. Draw
// through the UI's real Metal queue without showing a window. Compare
// with a fresh draw, including after a resize and a switch of presenter.
func TestInterpolatedMetalFrames(t *testing.T) {
	var displays [2]*metal.Frames
	for i := range displays {
		d, err := metal.NewFrames()
		if err != nil {
			if os.Getenv("MYGO_GPU_REQUIRED") != "" {
				t.Fatal(err)
			}
			t.Skip("Metal unavailable", err)
		}
		defer d.Release()
		displays[i] = d
	}
	atlas := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := range 2 {
		for x := range 2 {
			atlas.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
			atlas.SetNRGBA(x+2, y, color.NRGBA{B: 255, A: 255})
		}
	}
	a := &Assets{Atlas: atlas, Sprites: atlas}
	cached, ref := metalRenderer(t, a), metalRenderer(t, a)
	s, cam := blocks()
	s.Objects[0].Model = &Model{Count: 2, top: 2, LightScale: 1, Paints: []paint{{body: [][]layer{{{x: 2, w: 2, h: 2, ox: -1, oy: -1}, {x: 2, w: 2, h: 2, ox: -1, oy: -1}}}}}}
	s.Objects[0].Pos = cam.Center
	s.Objects[1].Pos = V{60, 64}
	var prev Motion
	prev.Capture(s)
	s.Objects[1].Pos[0] = 68
	s.Update(.1)
	for i := range 16 {
		if i == 10 {
			cam.Size = V{69, 57}
		}
		if i == 12 {
			s.Objects[0].Pos[1]++
			s.Regrid()
		}
		cam.Center[0] = 62 + float32(i%5)
		opt := Options{Previous: &prev, Alpha: float32(i%8) / 8, CacheStill: true, NoLight: true}
		cached.Prepare(s, cam, opt)
		if err := cached.DrawForView(nil); err != nil {
			t.Fatal(err)
		}
		d := displays[i/8]
		img := cached.Picture().Frame(nil, nil)
		bounds := scene.Rect{W: float32(img.W), H: float32(img.H)}
		screen := scene.Scene{Width: img.W, Height: img.H, Scale: 1, Clear: scene.Color{A: 255}}
		screen.Ops = []scene.Op{{Kind: scene.OpImage, Rect: bounds, Src: bounds, Image: img, Opacity: 1}}
		if err := d.Draw(&screen); err != nil {
			t.Fatal(err)
		}
		opt.CacheStill = false
		ref.Prepare(s, cam, opt)
		if err := ref.Draw(nil); err != nil {
			t.Fatal(err)
		}
		want, err := ref.Read(nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := cached.Read(nil)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("stale depth or position on frame %d", i)
		}
		if err := d.Wait(); err != nil {
			t.Fatal(err)
		}
		pix := make([]byte, len(got.Pix))
		if err := d.Read(pix); err != nil {
			t.Fatal(err)
		}
		for j := 0; j < len(pix); j += 4 {
			pix[j], pix[j+2] = pix[j+2], pix[j]
		}
		if !bytes.Equal(pix, want.Pix) {
			t.Fatalf("compositor sampled the wrong texture on frame %d", i)
		}
	}
}

// A pusher bends a stationary plant while crossing the scene between
// two fixed steps. Rendering with a warm cache must match a fresh draw.
func TestInterpolatedVegetation(t *testing.T) {
	atlas := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			atlas.SetNRGBA(x, y, color.NRGBA{G: 255, A: 255})
		}
	}
	a := &Assets{Atlas: atlas, Sprites: atlas}
	s, c := blocks()
	s.Objects = s.Objects[:1]
	plant := &s.Objects[0]
	plant.Pos = c.Center
	plant.Model.Sway = 1
	plant.Model.Count, plant.Model.top = 15, 15
	body := make([]layer, 15)
	for i := range body {
		body[i] = layer{w: 4, h: 4, ox: -2, oy: -2}
	}
	plant.Model.Paints[0].body[0] = body
	s.Wind.Strength = 0
	s.Pushers = []Pusher{{Pos: plant.Pos.Sub(V{16, 0}), Radius: 14, Strength: 1}}
	var prev Motion
	prev.Capture(s)
	s.Update(1. / 60)
	s.Pushers[0].Pos = plant.Pos
	r := metalRenderer(t, a)
	draw := func(alpha float32, cache bool) *image.RGBA {
		r.Prepare(s, c, Options{CacheStill: cache, Previous: &prev, Alpha: alpha, NoLight: true})
		if err := r.Draw(nil); err != nil {
			t.Fatal(err)
		}
		pic, err := r.Read(nil)
		if err != nil {
			t.Fatal(err)
		}
		return pic
	}
	before, got, want := draw(0, true), draw(.8, true), draw(.8, false)
	if bytes.Equal(before.Pix, want.Pix) {
		t.Fatal("pusher never bent the plant")
	}
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Fatal("static cache froze moving foliage")
	}
}

// Metal restricts halo reads by 8x8 tile. Compare every channel around
// a lamp crossing tile edges with the software path's per-pixel scatter.
func TestHaloTiles(t *testing.T) {
	atlas := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := 0; i < len(atlas.Pix); i += 4 {
		copy(atlas.Pix[i:], []byte{255, 135, 42, 3})
	}
	a := &Assets{Atlas: atlas, Sprites: atlas}
	c := NewCamera(57, 51, math.Pi/2)
	s := NewScene(V{100, 100})
	c.Center = s.Focus
	d := &Model{Count: 1, top: 1, Paints: []paint{{body: [][]layer{{{w: 8, h: 8, ox: -4, oy: -4}}}}}}
	s.Objects = []Object{Place(d, s.Focus), Place(d, s.Focus.Add(V{6, 6}))}
	hw := metalRenderer(t, a)
	sw, err := NewSoftwareRenderer(a)
	if err != nil {
		t.Fatal(err)
	}
	defer sw.Close()
	draw := func(r *Renderer) *image.RGBA {
		t.Helper()
		r.Prepare(s, c, Options{NoOutline: true})
		if err := r.Draw(nil); err != nil {
			t.Fatal(err)
		}
		pic, err := r.Read(nil)
		if err != nil {
			t.Fatal(err)
		}
		return pic
	}
	for i := range 3 {
		d.LightScale = i + 1
		s.Objects[0].Pos = s.Focus.Add(V{float32(i - 1), 0})
		s.Regrid()
		want, got := draw(sw), draw(hw)
		if want.RGBAAt(22+i, 26).R == 0 {
			t.Fatal("fixture missing a halo")
		}
		for n, v := range want.Pix {
			if diff := int(v) - int(got.Pix[n]); diff < -1 || diff > 1 {
				t.Fatalf("scale %d at %d,%d channel %d got %d want %d", i+1, n/4%got.Rect.Dx(), n/got.Stride, n%4, got.Pix[n], v)
			}
		}
	}
}
