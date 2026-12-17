package spritestack

import (
	"image"
	"image/color"
	"math"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestStripAndOrder(t *testing.T) {
	// The first model has an empty middle layer. The second is one
	// layer high and must sit between the first one's base and top.
	a := image.NewRGBA(image.Rect(10, 20, 26, 24))
	for _, x := range []int{10, 18, 22} {
		a.SetRGBA(x, 20, color.RGBA{A: 255})
	}
	tall := Strip(a, image.Rect(10, 20, 22, 24))
	short := Strip(a, image.Rect(22, 20, 26, 24))
	s := NewCanvas(a)
	s.Objects = []Object{{Model: tall}, {Model: short, Shadow: 2}}
	if n := s.Prepare(NewCamera(0, 0, .5)); n != 4 {
		t.Fatal(n)
	}
	var order []float32
	for i := 0; i < len(s.data); i += stride {
		order = append(order, s.data[i])
	}
	if !slices.Equal(order, []float32{-1, 2, 14, 10}) {
		t.Fatal(order)
	}
	if s.rects[3].Y != s.rects[1].Y-2 {
		t.Fatal("empty layer changed height")
	}
	s.Objects = nil
	if s.Prepare(Camera{}) != 0 {
		t.Fatal("stale objects")
	}
}

func TestProject(t *testing.T) {
	c := NewCamera(18, 20, math.Pi/6)
	c.Angle = math.Pi / 2
	x, y := c.Project(4, 3, 2)
	if math.Abs(x-6) > 1e-6 || math.Abs(y-(12-math.Sqrt(3))) > 1e-6 {
		t.Fatal(x, y)
	}
}

func TestInvalidStrip(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 8, 4))
	for _, r := range []image.Rectangle{{}, image.Rect(0, 0, 7, 4), image.Rect(0, 0, 12, 4)} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("accepted %v", r)
				}
			}()
			Strip(a, r)
		}()
	}
}

func TestRectangularLayers(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 8, 2))
	for _, x := range []int{0, 4} {
		a.SetRGBA(x, 0, color.RGBA{A: 255})
	}
	s := NewCanvas(a)
	s.Objects = []Object{{Model: Frames(a, a.Bounds(), 4), Turn: math.Pi / 2}}
	c := NewCamera(0, 0, math.Pi/3)
	c.Rise *= 2.8
	if got := s.Prepare(c); got != 3 {
		t.Fatal(got)
	}
	if s.data[2] != 2 || s.data[3] != 1 || math.Abs(float64(s.data[4])) > 1e-6 || s.data[5] != 1 {
		t.Fatal(s.data)
	}
	for i := 1; i < len(s.rects); i++ {
		if s.rects[i-1].Y-s.rects[i].Y != 1 {
			t.Fatal("gap between repeated layers")
		}
	}
}

func TestPackRows(t *testing.T) {
	a := NewAtlas(8, 4)
	src := image.NewRGBA(image.Rect(0, 0, 12, 2))
	for x := range 12 {
		src.SetRGBA(x, 0, color.RGBA{R: uint8(x), A: 255})
	}

	m, err := a.Add(src, 4)
	if err != nil || m.Count != 3 || a.Image().RGBAAt(0, 2).R != 8 {
		t.Fatal(m.Count, err)
	}
	if _, err = a.Add(src, 4); err == nil {
		t.Fatal("atlas overflow accepted")
	}
}

func TestLayerGroups(t *testing.T) {
	// Repeated layers, a group boundary, several equal-height ties and
	// a large gap below a floating object. Empty layers still take space.
	a := image.NewRGBA(image.Rect(0, 0, 8, 2))
	for i := range 4 {
		a.SetRGBA(2*i, 0, color.RGBA{A: 255})
	}
	one := Strip(a, image.Rect(0, 0, 2, 2))
	two := Strip(a, image.Rect(2, 0, 6, 2))
	s := NewCanvas(a)
	for i := range 40 {
		s.Objects = append(s.Objects, Object{Model: one, Pos: V{float32(i), 0}})
	}
	s.Objects = append(s.Objects, Object{Model: two, Pos: V{40, 0}, Z: 1_000_000}, Object{Model: two, Pos: V{41, 0}}, Object{Model: one, Pos: V{42, 0}, Z: 1})
	const tilt = .7
	c := NewCamera(0, 0, tilt)
	c.Rise = 2
	var want []int
	for _, z := range []int{0, 1, 1_000_000, 1_000_001} {
		for range 2 {
			for i, o := range s.Objects {
				if z >= o.Z && z < o.Z+o.Model.Count {
					want = append(want, i)
				}
			}
		}
	}
	if n := s.Prepare(c); n != len(want) {
		t.Fatalf("got %d layers, want %d", n, len(want))
	}
	for i, r := range s.rects {
		if got := int(r.X + r.W/2); got != want[i] {
			t.Fatalf("quad %d: object %d, want %d", i, got, want[i])
		}
	}
	if got := s.data[len(s.data)-1]; got != 1 {
		t.Fatalf("height did not saturate at 255: %g", got)
	}
}

func TestReveal(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 20, 16))
	front := tile(a, image.Rect(0, 0, 16, 16), color.RGBA{B: 255, A: 255})
	back := tile(a, image.Rect(16, 0, 20, 4), color.RGBA{G: 255, A: 255})
	s := NewCanvas(a)
	s.Objects = []Object{{Model: back}, {Model: front, Occluder: true}, {Pos: V{900, 0}, Shadow: 10}}
	c := NewCamera(20, 20, math.Pi/2)
	if n := s.PrepareView(c); n != 1 {
		t.Fatal("covered object or offscreen shadow kept", n)
	}
	s.Reveal = ui.Rect{X: 5, Y: 5, W: 10, H: 10}
	if n := s.PrepareView(c); n != 2 {
		t.Fatal("object in cutaway lost", n)
	}
	img := paintCanvas(20, 20, s.Draw)
	if img.RGBAAt(10, 10).G != 255 || img.RGBAAt(3, 3).B != 255 {
		t.Fatal("expected green center and blue corners")
	}
	s.Reveal = ui.Rect{}
	if n := s.PrepareView(c); n != 1 || paintCanvas(20, 20, s.Draw).RGBAAt(10, 10).B != 255 {
		t.Fatal("cutaway persisted")
	}
}

// A half-pixel cutoff clips the fractional edge of a tilted slice. The
// GPU interpolates local coordinates across the whole rectangle, so round
// out even when the last pixel center would fall outside the painted area.
func TestFractionalEdges(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 14, 4))
	m := tile(img, img.Rect, color.RGBA{A: 255})
	s := NewCanvas(img)
	s.Objects = []Object{{Model: m}}
	for _, angle := range []float64{.05, .27, .64, 1.47} {
		c := NewCamera(20, 20, math.Pi/6)
		c.Angle = float32(angle)
		s.PrepareView(c)
		r := s.rects[0]
		for _, x := range []float64{-7, 7} {
			for _, y := range []float64{-2, 2} {
				u, v := c.Project(x, y, 0)
				if u < float64(r.X) || u > float64(r.X+r.W) || v < float64(r.Y) || v > float64(r.Y+r.H) {
					t.Fatalf("corner (%g,%g) at angle %g outside %+v", u, v, angle, r)
				}
			}
		}
	}
}
