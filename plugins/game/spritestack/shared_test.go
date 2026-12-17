package spritestack

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"runtime"
	"testing"
)

func testDepthRenderers(t *testing.T, a *Assets, check func(*testing.T, *Renderer)) {
	t.Helper()
	t.Run("software", func(t *testing.T) {
		r, err := NewSoftwareRenderer(a)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		check(t, r)
	})
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		t.Run("Metal", func(t *testing.T) {
			check(t, metalRenderer(t, a))
		})
	}
}

func metalRenderer(t *testing.T, a *Assets) *Renderer {
	t.Helper()
	r, err := NewRenderer(a)
	if err != nil {
		if os.Getenv("MYGO_GPU_REQUIRED") != "" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
	t.Cleanup(r.Close)
	return r
}

// A cropped, non-zero-origin atlas works on both paths. No exporter,
// sprites, files or game code are required to create a depth scene.
func TestStripScene(t *testing.T) {
	src := image.NewRGBA(image.Rect(-4, -6, 16, 7))
	raw := src.SubImage(image.Rect(1, 2, 13, 6)).(*image.RGBA)
	for i, c := range []color.RGBA{{R: 255, A: 255}, {G: 255, A: 255}, {B: 255, A: 255}} {
		draw.Draw(raw, image.Rect(1+i*4, 2, 5+i*4, 6), image.NewUniform(c), image.Point{}, draw.Src)
	}
	raw.SetRGBA(12, 5, color.RGBA{B: 100, A: 128})
	if _, err := NewAssets(raw); err == nil {
		t.Fatal("interpreted alpha as material flags")
	}
	raw.SetRGBA(12, 5, color.RGBA{B: 255, A: 255})
	stack := Strip(raw, raw.Rect)
	a, err := NewAssets(raw)
	if err != nil {
		t.Fatal(err)
	}
	a.Background = [3]byte{255, 255, 255} // Match the test painter.
	view := NewCanvas(raw)
	view.Objects = []Object{
		{Model: stack, Z: 3, Layers: 2, Bend: V{5, 0}, Shadow: 3, Solid: Solid{R: 2}},
		{Pos: V{-8, 0}, Shadow: 2},
	}
	c := NewCamera(32, 32, math.Pi/2)
	c.Rise = 1
	view.PrepareView(c)
	want := paintCanvas(32, 32, view.Draw)
	if want.RGBAAt(16, 13).R != 255 || want.RGBAAt(21, 12).G != 255 {
		t.Fatal("unexpected strip projection")
	}
	walls := view.Collision(nil).Walls
	if len(walls) != 1 || walls[0].R != 2 || walls[0].Z != (V{3, 5}) {
		t.Fatalf("strip collision %+v", walls)
	}
	testDepthRenderers(t, a, func(t *testing.T, r *Renderer) {
		for i := range 3 {
			r.Prepare(view.Scene, c, Options{CacheStill: i != 0, NoLight: true, NoOutline: true})
			if err := r.Draw(nil); err != nil {
				t.Fatal(err)
			}
			pic, err := r.Read(nil)
			if err != nil {
				t.Fatal(err)
			}
			for y := range 14 {
				for x := range 32 {
					got, ref := pic.RGBAAt(x, y), want.RGBAAt(x, y)
					if got.R != ref.R || got.G != ref.G || got.B != ref.B {
						t.Fatalf("%s, frame %d at %d,%d got %v want %v", r.Backend(), i, x, y, got, ref)
					}
				}
			}
		}
	})
}

func TestGroundShader(t *testing.T) {
	a, err := NewAssets(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	a.Background = [3]byte{20, 30, 40}
	a.Ground = GroundShader{
		Pixel: func(p, size V, seconds float32, params *GroundParams) [3]float32 {
			return [3]float32{p[0] + size[0], seconds + params[1][2], params[2][3]}
		},
		Metal: "inline float3 terrain(float2 p, float2 size, float t, constant float4 *params) { return float3(p.x+size.x, t+params[1].z, params[2].w); }",
	}
	s := NewScene(V{16, 16})
	s.Time = 22
	c := NewCamera(16, 16, math.Pi/2)
	c.Center = s.Focus
	testDepthRenderers(t, a, func(t *testing.T, r *Renderer) {
		for i, want := range []color.RGBA{{R: 21, G: 56, B: 100, A: 255}, {R: 20, G: 30, B: 40, A: 255}} {
			s.Ground = &GroundParams{{}, {0, 0, 34}, {0, 0, 0, 100}}
			if i > 0 {
				s.Ground = nil
			}
			r.Prepare(s, c, Options{})
			if err := r.Draw(nil); err != nil {
				t.Fatal(err)
			}
			pic, err := r.Read(nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := pic.RGBAAt(5, 5); got != want {
				t.Fatalf("%s: ground got %v want %v", r.Backend(), got, want)
			}
		}
	})
}

// Odd-width or odd-height strips have a half-pixel pivot. Test a rotated
// non-square case too, since snapping the pivot before rotation shifts it.
func TestStripPivots(t *testing.T) {
	for _, size := range []image.Point{{3, 3}, {4, 5}, {7, 4}} {
		raw := image.NewRGBA(image.Rectangle{Max: size})
		for y := range size.Y {
			for x := range size.X {
				raw.SetRGBA(x, y, color.RGBA{R: byte(20 + 15*x), G: byte(30 * y), A: 255})
			}
		}
		a, err := NewAssets(raw)
		if err != nil {
			t.Fatal(err)
		}
		a.Background = [3]byte{255, 255, 255}
		view := NewCanvas(raw)
		view.Objects = []Object{{Model: Frames(raw, raw.Rect, size.X)}}
		c := NewCamera(32, 32, math.Pi/2)
		testDepthRenderers(t, a, func(t *testing.T, r *Renderer) {
			for _, angle := range []float32{0, 0, .38, .38} {
				c.Angle = angle
				view.PrepareView(c)
				want := paintCanvas(32, 32, view.Draw)
				r.Prepare(view.Scene, c, Options{NoOutline: true, NoLight: true})
				if err := r.Draw(nil); err != nil {
					t.Fatal(err)
				}
				got, err := r.Read(nil)
				if err != nil {
					t.Fatal(err)
				}
				samePixels(t, want, got)
			}
		})
	}
}

// The nearest-light budget is applied before culling. Roots below the
// window may still light the top of a tall stack inside it.
func TestProjectedLights(t *testing.T) {
	s := NewScene(V{200, 200})
	s.Day = 0
	c := NewCamera(64, 48, math.Pi/2)
	c.Center = s.Focus
	var g globals
	for i, delta := range []V{{-60, 0}, {-35, 0}, {0, -40}, {0, 60}, {60, 0}} {
		s.Lights = append(s.Lights, Light{Pos: s.Focus.Add(delta), Radius: 4, Strength: 1, Color: [3]float32{float32(i)}})
	}
	g.set(&Assets{}, s, c, Options{})
	if g.add[3] != 2 || g.colors[0][0] != 1 || g.colors[1][0] != 3 {
		t.Fatal("lost a light at the left edge or below a visible stack")
	}
	s.Lights = make([]Light, maxLights)
	for i := range s.Lights {
		s.Lights[i] = Light{Pos: s.Focus.Add(V{42, 0}), Radius: 2, Strength: 1}
	}
	s.Lights = append(s.Lights, Light{Pos: s.Focus.Add(V{54, 0}), Radius: 80, Strength: 1})
	g.set(&Assets{}, s, c, Options{})
	if g.add[3] != 0 {
		t.Fatal("a seventeenth light took a culled light's place")
	}
}
