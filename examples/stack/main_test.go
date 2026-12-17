package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/game/spritestack"
	"github.com/egoist/mygo/plugins/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestControls(t *testing.T) {
	g := newIsland()
	tt := ui.NewTester(g.view, width, height)
	angle, tilt := g.angle, g.tilt
	tt.Key(0, ui.KeySpace)
	tt.Key(0, ui.KeyW)
	tt.Key(0, ui.KeyN)
	tt.Advance(50 * time.Millisecond)
	if g.spin || g.wind || !g.night {
		t.Fatal("space and W should stop rotation and wind")
	}
	tt.KeyPress(0, ui.KeyLeft)
	tt.KeyPress(0, ui.KeyUp)
	tt.Advance(50 * time.Millisecond)
	if g.angle >= angle || g.tilt <= tilt {
		t.Fatal("arrow keys did not turn and tilt the camera")
	}
}

func TestWind(t *testing.T) {
	g := newIsland()
	g.animate()
	tree := &g.scene.Objects[g.firstTree]
	first := tree.Bend
	g.clock = 1
	g.animate()
	if first == tree.Bend {
		t.Fatal("tree did not bend")
	}
	g.wind = false
	g.animate()
	if tree.Bend != (spritestack.V{}) {
		t.Fatal("wind disabled")
	}
}

func frames(t testing.TB, g *island, n int, fn func(int, *image.RGBA) error) {
	t.Helper()
	draws := 0
	comp := render.Composition{Width: width * 2, Height: height * 2, Frames: n, FPS: 60, View: func(f render.Frame) {
		el := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			draws++
			g.angle = .36 + float64(f.Index())*.011
			g.clock = f.Seconds()
			g.Draw(p, r, 0)
		})
		ui.Watch(f.Index, func(_, _ int) { el.Repaint() })
	}}
	if err := render.Frames(t.Context(), comp, render.Options{Renderer: render.GPU, Workers: 1}, fn); err != nil {
		t.Fatal(err)
	}
	if draws != n {
		t.Fatalf("expected %d draws, got %d", n, draws)
	}
}

func TestPreview(t *testing.T) {
	path := os.Getenv("STACK_PNG")
	if path == "" {
		t.Skip("set STACK_PNG to render a Metal, Vulkan or D3D11 preview")
	}
	g := newIsland()
	g.night = os.Getenv("STACK_NIGHT") != ""
	var first []byte
	frames(t, g, 2, func(i int, img *image.RGBA) error {
		if i == 1 {
			if bytes.Equal(first, img.Pix) {
				return fmt.Errorf("camera turned but output did not change")
			}
			return nil
		}
		first = bytes.Clone(img.Pix)
		out, err := os.Create(path)
		if err != nil {
			return err
		}
		defer out.Close()
		return png.Encode(out, img)
	})
}

// Dense, overlapping trees deliberately stress fill rate. Include the sea
// in the exact quad count and shorten the last tree to fit.
func forest(n int) *island {
	g := newIsland()
	pine := g.scene.Objects[g.firstTree]
	pine.Shadow = 0
	g.keeper = [2]*spritestack.Model{}
	g.scene.Objects = nil
	for left := n - 1; left > 0; {
		o := pine
		o.Pos[0] = float32(left*37%280 - 140)
		o.Pos[1] = float32(left*71%180 - 90)
		o.Layers = min(left, o.Model.Count)
		g.scene.Objects = append(g.scene.Objects, o)
		left -= o.Layers
	}
	g.firstTree, g.endTree = 0, len(g.scene.Objects)
	return g
}

func BenchmarkStack(b *testing.B) {
	for _, n := range []int{10000, 100000, 200000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			g := forest(n)
			g.animate()
			if got := g.scene.Prepare(g.camera()); got != n {
				b.Fatal(got)
			}
			g.project() // warm the viewport's coverage mask
			b.Run("Project", func(b *testing.B) {
				for b.Loop() {
					g.project()
				}
			})
			b.Run("GPU", func(b *testing.B) {
				b.ResetTimer()
				total := 0
				frames(b, g, b.N, func(i int, img *image.RGBA) error {
					total += g.quads
					return nil
				})
				b.ReportMetric(float64(total)/float64(b.N), "quads/frame")
			})
		})
	}
}
