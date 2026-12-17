package spritestack

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/rand/v2"
	"testing"
	"testing/fstest"
)

func TestPartialRows(t *testing.T) {
	a := NewAtlas(10, 8)
	first := image.NewRGBA(image.Rect(8, -3, 12, 2))
	first.SetRGBA(8, -3, color.RGBA{B: 1, A: 255})
	if _, err := a.Add(first, 4); err != nil {
		t.Fatal(err)
	}
	src := image.NewRGBA(image.Rect(-7, 3, 14, 6))
	for i := range 7 {
		src.SetRGBA(-7+3*i, 3, color.RGBA{B: byte(i + 2), A: 255})
	}
	if _, err := a.Add(src, 3); err == nil {
		t.Fatal("overfull strip accepted")
	}
	if a.Image().Rect.Dy() != 5 || a.Image().RGBAAt(4, 0).A != 0 {
		t.Fatal("failed strip changed atlas")
	}
	m, err := a.Add(src.SubImage(image.Rect(-7, 3, 8, 6)), 3)
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range []image.Point{{4, 0}, {7, 0}, {0, 5}, {3, 5}, {6, 5}} {
		if a.Image().RGBAAt(p.X, p.Y).B != byte(i+2) || m.slices[i].u != float64(p.X)+1.5 || m.slices[i].v != float64(p.Y)+1.5 {
			t.Fatalf("layer %d at %v: %+v", i, p, m.slices[i])
		}
	}
}

func TestPaletteLimits(t *testing.T) {
	img := image.NewRGBA(image.Rect(-1, 8, 256, 264))
	img.SetRGBA(255, 8, color.RGBA{R: 7, A: 128})
	if _, err := NewIndexedCanvas(img); err == nil {
		t.Fatal("accepted translucent art")
	}
	img.SetRGBA(255, 8, color.RGBA{})
	for i := range 1 << 16 {
		img.SetRGBA(i%256-1, i/256+8, color.RGBA{R: byte(i), G: byte(i >> 8), B: 128, A: 255})
	}
	enc, pal, err := indexAtlas(img)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 1 << 16 {
		c := enc.RGBAAt(i%256-1, i/256+8)
		if c.A != 255 || pal.RGBAAt(int(c.R), int(c.G)) != img.RGBAAt(i%256-1, i/256+8) {
			t.Fatal(i, c)
		}
	}
	if enc.RGBAAt(255, 8).A != 0 {
		t.Fatal("transparent pixel became opaque")
	}
	img.SetRGBA(255, 8, color.RGBA{A: 255})
	if _, err := NewIndexedCanvas(img); err == nil {
		t.Fatal("accepted an extra color")
	}
}

func TestBoundsAndInverse(t *testing.T) {
	rng := rand.New(rand.NewPCG(8, 122))
	for range 200 {
		angle := rng.Float64() * 2 * math.Pi
		c := NewCamera(452, 336, rng.Float64()*1.9)
		c.Shake = V{-123, 53}
		c.Center = V{-102, 735}
		c.Angle = float32(angle)
		c.Rise *= float32(.1 + 3*rng.Float64())
		b := c.Bounds(172)
		for _, z := range []float64{0, 77, 172} {
			for _, point := range [][2]float64{{0, 0}, {0, 336}, {452, 0}, {452, 336}, {263, 108}} {
				x, y := c.Unproject(point[0], point[1], z)
				u, v := c.Project(x, y, z)
				if math.Hypot(u-point[0], v-point[1]) > 1e-8 || x < b.MinX-1e-8 || y < b.MinY-1e-8 || x > b.MaxX+1e-8 || y > b.MaxY+1e-8 {
					t.Fatalf("camera %+v lost point %v at height %g", c, point, z)
				}
			}
		}
	}
}

func TestClosestLights(t *testing.T) {
	var l Lighting
	lights := []Light{{Radius: 20}, {Strength: 1}}
	// Insertion order is opposite to distance order.
	for x := 20; x > 0; x-- {
		lights = append(lights, Light{Pos: V{float32(x), 0}, Radius: 50, Strength: 1})
	}
	p := NewCamera(64, 32, 1).projection()
	if n := l.selectLights(lights, p, 64, 32); n != 16 {
		t.Fatal(n)
	}
	for i := range 16 {
		if x := l.positions[4*i]; x != float32(32+16-i) {
			t.Fatal(i, x)
		}
	}
}

func TestCoverage(t *testing.T) {
	rng := rand.New(rand.NewPCG(162, 35))
	var m coverage
	for _, w := range []int{1, 63, 64, 65, 137, 128, 16} {
		const h = 29
		m.reset(w, h)
		// Naive per-pixel coverage, including clipped discs crossing a
		// 64-bit word or an edge of the viewport.
		check := image.NewAlpha(image.Rect(0, 0, w, h))
		for i := range 1000 {
			x, y := rng.IntN(w+52)-26, rng.IntN(h+12)-6
			if i%20 == 0 {
				r, s := rng.Float64()*38+1, rng.Float64()*.93+.07
				m.disc(x, y, r, s)
				for j := range h {
					for k := range w {
						if math.Hypot(float64(k-x)+.5, (float64(j-y)+.5)/s) <= r-.001 {
							check.SetAlpha(k, j, color.Alpha{A: 255})
						}
						if m.hidden(k, j, k+1, j+1) != (check.AlphaAt(k, j).A != 0) {
							t.Fatal(w, i, k, j)
						}
					}
				}
			}
			r := image.Rect(x, y, x+rng.IntN(140), y+rng.IntN(8))
			q := r.Intersect(check.Rect)
			all := true
			for y := q.Min.Y; y < q.Max.Y; y++ {
				for x := q.Min.X; x < q.Max.X; x++ {
					if check.AlphaAt(x, y).A == 0 {
						all = false
					}
				}
			}
			if m.hidden(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y) != all {
				t.Fatal(w, i, r)
			}
		}
	}
}

func TestCompactSpriteAtlas(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 12, 4))
	red := color.NRGBA{R: 255, A: 128}
	img.SetNRGBA(1, 3, red)
	img.SetNRGBA(11, 0, color.NRGBA{B: 255, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	data := fstest.MapFS{
		"objects.json":         {Data: []byte("{}")},
		"sprites/sprites.json": {Data: []byte(`{"sheets":[{"id":"dots","file":"dots.png","frameW":4,"frameH":4,"pivot":[2,3],"anims":{"blink":{"frames":3}}}]}`)},
		"sprites/dots.png":     {Data: encoded.Bytes()},
	}
	a, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Sprites.Pix) != 8 || a.Sprites.NRGBAAt(0, 0) != red {
		t.Fatal("transparent margins or straight alpha changed")
	}
	sh := a.Sheets["dots"]
	cell := func(i int) flat { return sh.cell(V{}, 0, 1, .3, 0, 0, i, Tint{}) }
	if cell(0).cell != [4]uint16{1, 3, 4, 4} || cell(1).rect[2] != 0 || cell(2).cell != [4]uint16{3, 0, 4, 4} || cell(2).misc[0] != 2 {
		t.Fatal("cropping changed the frame grid or pivot")
	}
}
