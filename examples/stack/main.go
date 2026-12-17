// Stack draws a rotating island from horizontal slices. Run with go run ./examples/stack.
package main

import (
	_ "embed"
	"log"
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/game"
	"github.com/egoist/mygo/plugins/game/spritestack"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

//go:embed night.kage
var nightSource string
var nightShader = shader.MustCompile(nightSource)

const width, height = 384, 216

type island struct {
	firstTree, endTree int
	scene              *spritestack.Canvas
	quads              int
	keeper             [2]*spritestack.Model
	canvas, lit        *ui.Canvas
	angle, tilt, clock float64
	spin, wind, night  bool
}

func newIsland() *island {
	g := &island{canvas: ui.NewCanvas(width, height), angle: 0.36, tilt: 0.61, spin: true, wind: true}
	g.canvas.Bitmap().Pixelated()
	g.lit = ui.NewCanvas(width, height)
	g.lit.Bitmap().Pixelated()
	g.art()
	return g
}

func (g *island) Update(in *game.Input) {
	if in.Pressed(ui.KeySpace) {
		g.spin = !g.spin
	}
	if in.Pressed(ui.KeyW) {
		g.wind = !g.wind
	}
	if in.Pressed(ui.KeyN) {
		g.night = !g.night
	}
	switch {
	case in.Down(ui.KeyLeft):
		g.spin = false
		g.angle -= 0.028
	case in.Down(ui.KeyRight):
		g.spin = false
		g.angle += 0.028
	case g.spin:
		g.angle += 0.003
	}
	if in.Down(ui.KeyUp) {
		g.tilt += 0.014
	}
	if in.Down(ui.KeyDown) {
		g.tilt -= 0.014
	}
	g.tilt = max(0.34, min(math.Pi/2, g.tilt))
	g.clock += 1.0 / game.Rate
}

func (g *island) camera() spritestack.Camera {
	c := spritestack.NewCamera(width, height, g.tilt)
	c.Angle = float32(g.angle)
	c.Shake[1] = float32(math.Round(14 * math.Cos(g.tilt)))
	return c
}

func (g *island) animate() {
	for i := g.firstTree; i < g.endTree; i++ {
		o := &g.scene.Objects[i]
		o.Bend[0] = 0
		if g.wind {
			o.Bend[0] = 4 * float32(math.Sin(g.clock*2+float64(o.Pos[0])*.056+float64(o.Pos[1])*.02))
		}
	}
	if g.keeper[0] != nil {
		k := &g.scene.Objects[len(g.scene.Objects)-1]
		k.Model = g.keeper[int(g.clock*5)%2]
		y := 64 - 51*math.Cos(g.clock*.55)
		x := 10 * math.Sin(y*.08) * min(1, max(0, (90-y)/15))
		k.Pos = spritestack.V{float32(x), float32(y)}
	}
}

func (g *island) project() int {
	g.animate()
	return g.scene.PrepareView(g.camera())
}

func (g *island) Draw(p *ui.Painter, r ui.Rect, alpha float64) {
	g.quads = g.project()
	g.canvas.Draw(p, g.scene.Draw)
	frame := g.canvas
	if g.night {
		k := g.scene.Objects[len(g.scene.Objects)-1]
		point := func(x, y, z float64) []float32 {
			u, v := g.camera().Project(x, y, z)
			return []float32{float32(u), float32(v)}
		}
		g.lit.Draw(p, func(cp *ui.Painter) {
			nightShader.Draw(cp, ui.Rect{W: width, H: height}, shader.Options{
				Images:   [4]*ui.Bitmap{g.canvas.Bitmap()},
				Uniforms: map[string]any{"Beacon": point(-8, -9, 61), "Cabin": point(40, 10, 8), "Lantern": point(float64(k.Pos[0]), float64(k.Pos[1]), 8), "Pulse": float32(1 + .22*math.Sin(g.clock*3))},
			})
		})
		frame = g.lit
	}
	dst, _ := game.IntegerFit(p, width, height, r)
	p.Image(frame.Bitmap(), dst, ui.FillBox)
}

func (g *island) view() {
	game.View(g).Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#123748")))
}

func main() {
	g := newIsland()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "Beacon Isle   ·   ← → turn    ↑ ↓ tilt    Space auto    W wind    N night", Width: 1152, Height: 648, Content: ui.View(g.view)})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
