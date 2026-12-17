package spritestack

import (
	"image"
	"image/color"
	"math"
	"testing"
	"unsafe"
)

// The Metal vertex and constant buffers borrow these Go slices directly.
func TestShaderLayout(t *testing.T) {
	for _, layout := range []struct {
		name      string
		got, want uintptr
	}{
		{"pose", unsafe.Sizeof(pose{}), 32},
		{"plane", unsafe.Sizeof(plane{}), 32},
		{"pair", unsafe.Sizeof(pair{}), 8},
		{"flat", unsafe.Sizeof(flat{}), 56},
		{"Quad", unsafe.Sizeof(Quad{}), 24},
		{"globals", unsafe.Sizeof(globals{}), 190 * 16},
	} {
		if layout.got != layout.want {
			t.Errorf("%s stride is %d bytes, want %d", layout.name, layout.got, layout.want)
		}
	}
}

func TestSoftwareComposition(t *testing.T) {
	atlas := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := range 2 {
		for x := range 2 {
			atlas.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
			atlas.SetNRGBA(x+2, y, color.NRGBA{B: 255, A: 255})
		}
	}
	a := &Assets{Atlas: atlas, Sprites: atlas, Background: [3]byte{10, 20, 30}}
	r, err := NewSoftwareRenderer(a)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.Draw(nil); err == nil {
		t.Fatal("drew an unprepared frame")
	}
	d := &Model{ID: "block", Count: 2, LightScale: 1, top: 2, Paints: []paint{{body: [][]layer{{
		{w: 2, h: 2, ox: -1, oy: -1}, {x: 2, w: 2, h: 2, ox: -1, oy: -1},
	}}}}}
	s := NewScene(V{500, 500})
	s.Objects = []Object{Place(d, s.Focus)}
	c := Camera{Size: V{64, 64}, Squash: .75, Rise: 1}
	c.Center = s.Focus
	var o Overlay
	o.Clear(c)
	o.Rect(3, 3, 6, 6, White)
	for _, reverse := range []bool{true, false} {
		stats := r.Prepare(s, c, Options{NoLight: true, BottomUp: reverse})
		if stats.Objects != 1 || stats.Slices != 3 {
			t.Fatal(stats)
		}
		if err := r.Draw(&o); err != nil {
			t.Fatal(err)
		}
		pic, err := r.Read(nil)
		if err != nil {
			t.Fatal(err)
		}
		if pic.RGBAAt(31, 31).B != 255 || pic.RGBAAt(31, 32).R != 255 || pic.RGBAAt(4, 4) != (color.RGBA{White[0], White[1], White[2], White[3]}) || pic.RGBAAt(1, 1) != (color.RGBA{10, 20, 30, 255}) {
			t.Fatal("incorrect depth, overlay or background")
		}
	}
	s.Objects[0].Pos = V{0, 0}
	s.Regrid()
	c.Size = V{35, 25}
	if stats := r.Prepare(s, c, Options{}); stats.Objects != 0 {
		t.Fatalf("offscreen object still submitted %+v", stats)
	}
	if err := r.Draw(nil); err != nil {
		t.Fatal(err)
	}
	if w, h := r.Picture().Size(); w != 35 || h != 25 {
		t.Fatal("stale size")
	}
}

// A new renderer always takes the uncached path on its first frame.
// Compare against it while wind, coverage, the camera and the visible
// set change. A repeated pose shares one set of sampled texels.
func TestSoftwareStampCache(t *testing.T) {
	art := image.NewRGBA(image.Rect(0, 0, 10*9, 10))
	for y := range art.Rect.Dy() {
		for x := range art.Rect.Dx() {
			if (x+3*y)%4 == 0 {
				art.SetRGBA(x, y, color.RGBA{R: uint8(x + 12), G: 182, B: uint8(8 * y), A: 255})
			}
		}
	}
	model := Strip(art, art.Rect)
	model.Sway = .85
	assets, err := NewAssets(art)
	if err != nil {
		t.Fatal(err)
	}
	s := NewScene(V{600, 600})
	for i := range 20 {
		a := Place(model, s.Focus.Add(V{float32(i%5)*12 - 24, float32(i/5)*20 - 30}))
		a.Turn = float32(i%4) * .34
		s.Objects = append(s.Objects, a)
	}
	// Add a half-texel pivot among whole-pixel poses. It follows the
	// uncached path even when it shares a view with reusable stamps.
	s.Objects = append(s.Objects, Object{Pos: s.Focus, Model: Strip(art, image.Rect(0, 0, 9*9, 9)), Turn: .35})
	s.Pushers = []Pusher{{Pos: s.Focus, Radius: 18, Strength: 1.1}}
	r, err := NewSoftwareRenderer(assets)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	cam := NewCamera(86, 77, math.Pi/6)
	cam.Center = s.Focus
	for i := range 15 {
		switch i {
		case 3:
			cam.Angle = .27
		case 6:
			cam.SetTilt(math.Pi / 2)
		case 9:
			cam.SetTilt(.73)
			cam.Rise = 1.5
		case 12:
			s.Objects[0].Turn += 1
			s.Regrid()
		}
		cam.Center[0] += .3
		s.Update(.15)
		s.Pushers[0].Pos[0] += 2
		opt := Options{BottomUp: i >= 11, CacheStill: true}
		r.Prepare(s, cam, opt)
		if err := r.Draw(nil); err != nil {
			t.Fatal(err)
		}
		if i == 2 {
			sw := r.device.(*software)
			if len(sw.cache.shapes) != 4 || sw.objects[0].stamp == nil || len(sw.objects[0].stamp.pixels) == 0 {
				t.Fatal("sparse layers were not reused")
			}
			if len(sw.objects) != len(s.Objects) || sw.objects[len(sw.objects)-1].stamp != nil {
				t.Fatal("half-texel pivot must use the rasterizer")
			}
		}
		pic, err := r.Read(nil)
		if err != nil {
			t.Fatal(err)
		}
		ref, err := NewSoftwareRenderer(assets)
		if err != nil {
			t.Fatal(err)
		}
		opt.CacheStill = false
		ref.Prepare(s, cam, opt)
		if err := ref.Draw(nil); err != nil {
			t.Fatal(err)
		}
		want, err := ref.Read(nil)
		ref.Close()
		if err != nil {
			t.Fatal(err)
		}
		samePixels(t, want, pic)
	}
	s.Objects = nil
	for range 32 {
		r.Prepare(s, cam, Options{BottomUp: true})
		if err := r.Draw(nil); err != nil {
			t.Fatal(err)
		}
	}
	if c := &r.device.(*software).cache; len(c.shapes) != 0 || c.bytes != 0 {
		t.Fatal("unused samples retained")
	}
}

func TestOverheadScale(t *testing.T) {
	s, c := blocks()
	s.Objects = s.Objects[:1]
	s.Objects[0].Model.Count = 2
	s.Objects[0].Model.top = 2
	s.Objects[0].Model.Paints[0].body[0] = append(s.Objects[0].Model.Paints[0].body[0], layer{x: 2, w: 2, h: 2, ox: -1, oy: -1})
	for _, tilt := range []float32{89.9, 90} {
		c.SetTilt(float64(tilt) * math.Pi / 180)
		for _, scale := range []float32{.75, 1, 1.5} {
			s.Objects[0].Scale = scale
			s.Regrid()
			var f frame
			f.build(&Assets{}, s, c, Options{})
			if len(f.planes) < 2 || f.planes[0].shadow != 0 || f.planes[0].x != 2 {
				t.Errorf("tilt %g scale %g: missing top, %+v", tilt, scale, f.planes)
			}
		}
	}
}
