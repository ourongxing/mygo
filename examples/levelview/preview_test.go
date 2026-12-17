package main

import (
	"math"
	"os"
	"testing"

	"github.com/egoist/mygo/plugins/game"
	"github.com/egoist/mygo/plugins/render"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A repeatable field walk for visual checks, using the same clock,
// movement, animation and renderer as the interactive view.
func TestWalkPreview(t *testing.T) {
	path := os.Getenv("FIELD_MP4")
	if path == "" {
		t.Skip("set FIELD_MP4 and SUSUKI_ROOT to record a walk")
	}
	v, err := load(os.Getenv("SUSUKI_ROOT"), false)
	if err != nil {
		t.Fatal(err)
	}
	v.walking = true
	const frames = 600
	const step = 110.0 / game.Rate
	frame := 0
	comp := render.Composition{Width: 2 * width, Height: 2 * height, FPS: game.Rate, Frames: frames, View: func(f render.Frame) {
		el := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			i := f.Index()
			// Video traverses the composition once for audio and once for
			// the picture. Start each pass from the same pose.
			if i == 0 {
				frame = 0
				v.night = false
			}
			if i != frame {
				t.Errorf("drew frame %d after %d steps", i, frame)
			}
			frame++
			v.clock = f.Seconds()
			switch {
			case i < 150:
				if i == 0 {
					v.bookmark(3)
					v.focus[0] -= 100
				}
				v.angle = .42 * math.Sin(math.Pi*float64(i)/150)
				v.walk(.96*step, -.28*step)
			case i < 300:
				if i == 150 {
					v.bookmark(4)
					v.focus[0] -= 80
				}
				v.angle = 0
				switch {
				case i < 194 || i >= 246:
					v.walk(step, 0)
				default:
					v.walk(0, 0)
				}
			case i < 510:
				if i == 300 {
					v.bookmark(2)
					v.focus[1] += 72
					v.night = true
				}
				v.walk(0, -step)
			default:
				v.walk(0, 0)
				v.angle = 1.18 * (1 - math.Cos(math.Pi*float64(i-510)/90))
			}
			v.Draw(p, r, 0)
		})
		ui.Watch(f.Index, func(_, _ int) { el.Repaint() })
	}}
	if err := render.Video(t.Context(), comp, path, render.Options{Renderer: render.GPU, Workers: 1, Encoder: render.FFmpeg, Bitrate: 24_000_000, ConstantFrameRate: true}); err != nil {
		t.Fatal(err)
	}
	if frame != frames || v.focus[1] > 800 {
		t.Fatalf("walk ended at %v after %d frames", v.focus, frame)
	}
}
