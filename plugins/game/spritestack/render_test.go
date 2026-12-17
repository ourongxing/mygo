package spritestack

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Render at 1:1 using the software shader interpreter. This also exercises
// the layer order, canvas passes and texture reads without requiring a GPU.
func paintCanvas(w, h int, fn func(*ui.Painter)) *image.RGBA {
	return ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			fn(p)
		})
	}, float32(w), float32(h)).Image()
}

func samePixels(t *testing.T, a, b *image.RGBA) {
	t.Helper()
	if !bytes.Equal(a.Pix, b.Pix) {
		for y := range a.Rect.Dy() {
			for x := range a.Rect.Dx() {
				if u, v := a.RGBAAt(x, y), b.RGBAAt(x, y); u != v {
					t.Fatalf("pixel at (%d, %d) changed from %v to %v", x, y, u, v)
				}
			}
		}
		t.Fatal("different image lengths")
	}
}

func tile(img *image.RGBA, rect image.Rectangle, c color.RGBA) *Model {
	draw.Draw(img, rect, image.NewUniform(c), image.Point{}, draw.Src)
	return Frames(img, rect, rect.Dx())
}

func TestViewMatchesAllLayers(t *testing.T) {
	const w, h = 41, 32
	img := image.NewRGBA(image.Rect(0, 0, 46, 16))
	big := tile(img, image.Rect(0, 0, 16, 16), color.RGBA{R: 237, A: 255})
	small := tile(img, image.Rect(16, 0, 20, 4), color.RGBA{G: 210, A: 255})
	// A hole through a translucent stripe must show the layer behind it.
	for y := range 13 {
		for x := range 13 {
			c := color.RGBA{B: 220, A: 255}
			if x == 6 {
				c = color.RGBA{B: 104, A: 128}
			}
			if x == 7 && y == 5 {
				c = color.RGBA{}
			}
			img.SetRGBA(x+20, y, c)
		}
	}
	veil := Strip(img, image.Rect(20, 0, 33, 13))
	s := NewCanvas(img)
	s.Objects = []Object{
		{Model: small, Shadow: 8},
		{Model: big},
		{Model: small, Pos: V{-8, 0}, Z: 1},
		{Model: veil, Pos: V{-8, 0}, Z: 1, Turn: .53},
		{Model: fromSlices([]sliceInfo{big.slices[0], big.slices[0]}, big.W, big.H), Pos: V{4, 3}, Bend: V{3, 2}, Z: 3, Occluder: true},
		{Model: big, Pos: V{22, -2}, Turn: .8},
		{Model: big, Pos: V{0, 1200}},
	}
	s.Reveal = ui.Rect{X: 16, Y: 9, W: 11, H: 11}
	for _, angle := range []float64{0, .21, math.Pi / 4, math.Pi / 2, 2.74} {
		for _, tilt := range []float64{.19, .67, math.Pi / 2} {
			c := NewCamera(w, h, tilt)
			c.Shake[0] = -.2
			c.Angle = float32(angle)
			c.Rise *= 1.7
			full := s.Prepare(c)
			a, z := paintCanvas(w, h, s.Draw), paintCanvas(w, h, s.DrawHeights)
			if n := s.PrepareView(c); n >= full || n == 0 {
				t.Fatalf("at %g, %g: kept %d of %d", angle, tilt, n, full)
			}
			samePixels(t, a, paintCanvas(w, h, s.Draw))
			samePixels(t, z, paintCanvas(w, h, s.DrawHeights))
		}
	}
}

func TestIndexedAndLighting(t *testing.T) {
	const w, h = 28, 24
	img := image.NewRGBA(image.Rect(0, 0, 32, 24))
	floor := tile(img, image.Rect(0, 0, 20, 20), color.RGBA{R: 54, G: 112, B: 36, A: 255})
	top := tile(img, image.Rect(20, 0, 30, 8), color.RGBA{R: 223, G: 59, B: 64, A: 255})
	s, err := NewIndexedCanvas(img)
	if err != nil {
		t.Fatal(err)
	}
	rgba := NewCanvas(img)
	for _, a := range []*Canvas{s, rgba} {
		a.Floor = floor
		a.Objects = []Object{{Model: top, Z: 4, Pos: V{-1, 0}, Shadow: 7}, {Model: top, Z: 10, Pos: V{6, 0}, Turn: .15}}
		a.PrepareView(NewCamera(w, h, .83))
	}
	base := paintCanvas(w, h, rgba.Draw)
	if got := base.RGBAAt(13, 9); got.R != 223 || got.G != 59 {
		t.Fatalf("expected a red block at (13,9), got %v", got)
	}
	samePixels(t, base, paintCanvas(w, h, s.Draw))
	samePixels(t, paintCanvas(w, h, rgba.DrawHeights), paintCanvas(w, h, s.DrawHeights))
	if got := paintCanvas(w, h, s.DrawIndexed).RGBAAt(13, 9); got.B != 5 || got.A != 255 {
		t.Fatalf("expected object at height 5, got %v", got)
	}
	l := Lighting{Ambient: [3]float32{.3, .4, .5}}
	s.Lights = []Light{{Pos: V{4, 5}, Radius: 16, Strength: .25, Color: [3]float32{1, .8, .5}}}
	rgba.Lights = s.Lights
	lit := func(a *Canvas) *image.RGBA {
		dst := ui.NewCanvas(w, h)
		return paintCanvas(w, h, func(p *ui.Painter) {
			l.Draw(p, dst, a, nil)
			p.Image(dst.Bitmap(), ui.Rect{W: w, H: h}, ui.FillBox)
		})
	}
	normal := lit(rgba)
	if bytes.Equal(normal.Pix, base.Pix) || normal.RGBAAt(13, 9).R < 30 {
		t.Fatal("lighting did not shade the red block")
	}
	samePixels(t, normal, lit(s))
}

func TestBatchOrder(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 2))
	a := tile(img, image.Rect(0, 0, 2, 2), color.RGBA{R: 255, A: 255})
	b := tile(img, image.Rect(2, 0, 4, 2), color.RGBA{G: 255, A: 255})
	s := NewCanvas(img)
	s.Objects = make([]Object, shader.MaxInstances+1)
	for i := range s.Objects {
		s.Objects[i] = Object{Pos: V{-10, 0}, Model: a}
	}
	s.Objects[shader.MaxInstances-1] = Object{Pos: V{1, 0}, Model: a}
	s.Objects[shader.MaxInstances] = Object{Pos: V{2, 0}, Model: b}
	if n := s.Prepare(NewCamera(0, 2, math.Pi/2)); n != len(s.Objects) {
		t.Fatal(n)
	}
	got := paintCanvas(3, 2, s.Draw)
	if got.RGBAAt(0, 0).R != 255 || got.RGBAAt(1, 0).G != 255 {
		t.Fatalf("batch boundary: %v", got.Pix)
	}
}
