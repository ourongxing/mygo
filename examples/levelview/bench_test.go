package main

import (
	"bytes"
	"image"
	"math"
	"os"
	"testing"

	"github.com/egoist/mygo/plugins/game"
	"github.com/egoist/mygo/plugins/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Exercise the same placements and camera positions regardless of how fast
// the machine draws. Never reuse the last frame of a retained view.
func BenchmarkField(b *testing.B) {
	root := os.Getenv("SUSUKI_ROOT")
	if root == "" {
		b.Skip("set SUSUKI_ROOT to a local checkout")
	}
	for _, name := range []string{"Meadow", "Yard", "Turn", "Travel", "Raw", "Walk", "Small", "Wide", "Bypass"} {
		b.Run(name, func(b *testing.B) {
			v, err := load(root, name == "Raw")
			if err != nil {
				b.Fatal(err)
			}
			if name == "Bypass" {
				v.raw = true // L in a normally started viewer
			}
			switch name {
			case "Small":
				v.size = image.Pt(320, 180)
			case "Wide":
				v.size = image.Pt(960, 540)
			}
			frame := func(i int) {
				v.clock = float64(i) / game.Rate
				v.angle = 0
				v.walking, v.night = name == "Walk", name == "Walk"
				if v.walking {
					if i%120 == 0 {
						v.bookmark(2)
						v.focus[1] += 74
					}
					v.walk(0, -110.0/game.Rate)
					return
				}
				v.focus = v.level.Focus
				switch name {
				case "Yard":
					v.focus = v.level.Meadow.Yard
				case "Turn":
					v.focus = v.gate()
					v.angle = 2 * math.Pi * float64(i%120) / 120
				case "Travel":
					t := (1 - math.Cos(2*math.Pi*float64(i%120)/120)) / 2
					for j := range v.focus {
						v.focus[j] += t * (v.level.Meadow.Yard[j] - v.focus[j])
					}
				}
			}
			frame(0)
			v.prepare()
			if !v.raw {
				b.Run("Prepare", func(b *testing.B) {
					i := 0
					for b.Loop() {
						frame(i)
						v.prepare()
						i++
					}
				})
			}
			b.Run("GPU", func(b *testing.B) {
				v.last = frameKey{}
				calls, quads := 0, 0
				comp := render.Composition{Width: v.size.X, Height: v.size.Y, FPS: game.Rate, Frames: b.N, View: func(f render.Frame) {
					el := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
						frame(f.Index())
						v.Draw(p, r, 0)
						calls++
						quads += v.quads
					})
					ui.Watch(f.Index, func(_, _ int) { el.Repaint() })
				}}
				var first *image.RGBA
				changed := false
				b.ResetTimer()
				err := render.Frames(b.Context(), comp, render.Options{Renderer: render.GPU, Workers: 1}, func(i int, img *image.RGBA) error {
					if i == 0 {
						first = img
					} else if !changed {
						changed = !bytes.Equal(first.Pix, img.Pix)
					}
					return nil
				})
				b.StopTimer()
				if err != nil {
					b.Fatal(err)
				}
				if calls != b.N || b.N > 2 && !changed {
					b.Fatalf("%d of %d draws, output changed: %v", calls, b.N, changed)
				}
				b.ReportMetric(float64(quads)/float64(calls), "quads/frame")
			})
		})
	}
}
