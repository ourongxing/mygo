// Levelview inspects sprite stacks from a local Susuki checkout.
package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/game"
	"github.com/egoist/mygo/plugins/game/spatial"
	"github.com/egoist/mygo/plugins/game/spritestack"
	"github.com/egoist/mygo/plugins/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

//go:embed ground.kage
var groundSource string
var ground = shader.MustCompile(groundSource)

const width, height = 640, 360

func parseSize(spec string) (image.Point, error) {
	a, b, ok := strings.Cut(spec, "x")
	w, errW := strconv.Atoi(a)
	h, errH := strconv.Atoi(b)
	if !ok || errW != nil || errH != nil || w <= 0 || h <= 0 {
		return image.Point{}, fmt.Errorf("invalid canvas size %q, expected e.g. 640x360", spec)
	}
	return image.Pt(w, h), nil
}

type viewer struct {
	size               image.Point
	grid               spatial.Grid
	space              spatial.Space
	top                int
	poses              [cycle]*spritestack.Model
	walking            bool
	facing, distance   float64
	level              level
	items              []placement
	scene              *spritestack.Canvas
	canvas             *ui.Canvas
	lighting           spritestack.Lighting
	last               frameKey
	night              bool
	raw                bool
	paints, quads      int
	focus              [2]float64
	angle, tilt, clock float64
	paused             bool
}

func (v *viewer) Update(in *game.Input) {
	axis := func(a, b ui.Key) float64 {
		var n float64
		if in.Down(a) {
			n++
		}
		if in.Down(b) {
			n--
		}
		return n
	}
	v.angle += axis(ui.KeyE, ui.KeyQ) * .028
	v.tilt = max(.28, min(math.Pi/2, v.tilt+axis(ui.KeyUp, ui.KeyDown)*.014))
	sn, cs := math.Sincos(v.angle)
	x, y := axis(ui.KeyD, ui.KeyA), axis(ui.KeyS, ui.KeyW)
	if in.Pressed(ui.KeyF) {
		v.walking = !v.walking
		v.distance = 0
	}
	for i, key := range []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5} {
		if in.Pressed(key) {
			v.bookmark(i)
		}
	}
	dx, dy := cs*x+sn*y, cs*y-sn*x
	if v.walking {
		speed := 110.0 / game.Rate / max(1, math.Hypot(dx, dy))
		v.walk(dx*speed, dy*speed)
	} else {
		v.focus[0] = max(0, min(v.level.World[0], v.focus[0]+dx*4))
		v.focus[1] = max(0, min(v.level.World[1], v.focus[1]+dy*4))
	}
	if in.Pressed(ui.KeyN) {
		v.night = !v.night
	}
	if in.Pressed(ui.KeyL) {
		v.raw = !v.raw
	}
	if in.Pressed(ui.KeySpace) {
		v.paused = !v.paused
	}
	if !v.paused {
		v.clock += 1.0 / game.Rate
	}
}

func (v *viewer) gate() [2]float64 {
	route := v.level.Marks["route"]
	if len(route) > 5 {
		return route[5]
	}
	return v.level.Focus
}

var views = []string{"start", "yard", "gate", "grass", "tree"}

func (v *viewer) bookmark(i int) {
	v.distance = 0
	switch i {
	case 0:
		v.focus = v.level.Focus
	case 1:
		v.focus = v.level.Meadow.Yard
	case 2:
		v.focus = v.gate()
	case 3:
		v.focus = [2]float64{v.level.Focus[0] - 103, v.level.Focus[1] + 151}
	case 4:
		// Look through the canopy of a maple on the west bank.
		v.focus = [2]float64{845, 1250}
	}
}

func (v *viewer) camera() spritestack.Camera {
	c := spritestack.NewCamera(v.size.X, v.size.Y, v.tilt)
	c.Center = spritestack.V{float32(v.focus[0]), float32(v.focus[1])}
	c.Angle = float32(v.angle)
	c.Rise /= float32(math.Sqrt(1 - .75*.75))
	return c
}

func (v *viewer) prepare() {
	sn, cs := math.Sincos(v.angle)
	squash := math.Sin(v.tilt)
	cam := v.camera()
	ox, oy := float64(cam.Size[0])/2, float64(cam.Size[1])/2
	objects := v.scene.Objects[:0]
	for _, id := range v.grid.Query(cam.Bounds(float64(v.top))) {
		item := &v.items[id]
		x, y := float64(item.Pos[0])-v.focus[0], float64(item.Pos[1])-v.focus[1]
		h := float64(item.Model.Count)
		sy := (sn*x + cs*y) * squash
		r := item.reach
		if math.Abs(cs*x-sn*y) > ox+r || sy < -oy-r*squash || sy > oy+r*squash+h*float64(cam.Rise) {
			continue
		}
		o := item.Object
		if wind := item.wind; wind != 0 {
			o.Bend[0] = float32(wind * (.53 + .34*math.Sin(.023*float64(item.Pos[0])+.009*float64(item.Pos[1])-2*v.clock) + .13*math.Sin(float64(item.Pos[1])+5*v.clock)))
		}
		if v.walking && math.Abs(cs*x-sn*y) < r+16 && sy > -36 {
			v.brush(&o, item.grass, sy)
		}
		objects = append(objects, o)
	}
	v.scene.Reveal = ui.Rect{}
	if v.walking {
		frame := int(v.distance/3) % cycle
		objects = append(objects, spritestack.Object{Pos: cam.Center, Turn: float32(v.facing), Model: v.poses[frame], Shadow: 6})
		_, hat := cam.Project(v.focus[0], v.focus[1], actorHeight)
		v.scene.Reveal = ui.Rect{X: float32(ox) - 15, Y: float32(hat) - 10, W: 30, H: float32(oy-hat) + 18}
	}
	v.scene.Objects = objects
	v.quads = v.scene.PrepareView(cam)
}

func (v *viewer) drawGround(cp *ui.Painter) {
	m := v.level.Meadow
	stream := m.Stream
	sn, cs := math.Sincos(v.angle)
	ground.Draw(cp, ui.Rect{W: float32(v.size.X), H: float32(v.size.Y)}, shader.Options{Uniforms: map[string]any{
		"Focus": []float32{float32(v.focus[0]), float32(v.focus[1])}, "Rotation": []float32{float32(cs), float32(sn)}, "Squash": float32(math.Sin(v.tilt)),
		"Yard":   []float32{float32(m.Yard[0]), float32(m.Yard[1]), float32(m.Radius)},
		"Trail":  []float32{float32(m.Swing), float32(m.Length), float32(m.Half)},
		"Stream": []float32{float32(stream.Y), float32(stream.Swing), float32(stream.Length), float32(stream.Half)},
		"Time":   float32(v.clock),
	}})
}

func (v *viewer) lights() {
	l := &v.lighting
	l.DepthScale = 4.0 / 3
	l.Ambient = [3]float32{.84, .74, .69}
	v.scene.Lights = append(v.scene.Lights[:0], v.level.Lights...)
	if v.night {
		l.Ambient = [3]float32{.23, .29, .47}
		if v.walking {
			v.scene.Lights = append(v.scene.Lights, spritestack.Light{Pos: spritestack.V{float32(v.focus[0]), float32(v.focus[1])}, Radius: 74, Strength: .89 + .045*float32(math.Sin(v.clock*5)), Color: [3]float32{1, .78, .47}})
		}
	}
}

// game.View can paint more often than it steps. If no visual input
// changed, only present the existing canvas (also after a resize).
type frameKey struct {
	size                                 image.Point
	focus                                [2]float64
	angle, tilt, clock, facing, distance float64
	raw, walking, night                  bool
}

func (v *viewer) Draw(p *ui.Painter, r ui.Rect, alpha float64) {
	key := frameKey{v.size, v.focus, v.angle, v.tilt, v.clock, v.facing, v.distance, v.raw, v.walking, v.night}
	if v.canvas == nil || key != v.last {
		if v.canvas == nil || key.size != v.last.size {
			v.canvas = ui.NewCanvas(v.size.X, v.size.Y)
			v.canvas.Bitmap().Pixelated()
		}
		v.prepare()
		if v.raw {
			v.canvas.Draw(p, func(cp *ui.Painter) { v.drawGround(cp); v.scene.Draw(cp) })
		} else {
			v.lights()
			v.lighting.Draw(p, v.canvas, v.scene, v.drawGround)
		}
		v.last = key
	}
	dst, _ := game.IntegerFit(p, v.size.X, v.size.Y, r)
	p.Image(v.canvas.Bitmap(), dst, ui.FillBox)
}

func (v *viewer) shot(path string) error {
	comp := render.Composition{Width: v.size.X, Height: v.size.Y, Frames: 1, View: func(f render.Frame) {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) { v.Draw(p, r, 0) })
	}}
	return render.Frames(context.Background(), comp, render.Options{Renderer: render.GPU, Workers: 1}, func(_ int, img *image.RGBA) error {
		out, err := os.Create(path)
		if err != nil {
			return err
		}
		defer out.Close()
		return png.Encode(out, img)
	})
}

func main() {
	root := flag.String("root", "../susuki", "Susuki checkout")
	size := flag.String("size", fmt.Sprintf("%dx%d", width, height), "logical canvas size in world pixels")
	shot := flag.String("shot", "", "write one GPU frame to PNG and exit")
	view := flag.String("view", "start", "start, yard, gate, grass or tree")
	night := flag.Bool("night", false, "start after dark")
	walk := flag.Bool("walk", false, "walk instead of panning")
	raw := flag.Bool("raw", false, "skip lighting")
	turn := flag.Float64("turn", 0, "clockwise degrees")
	flag.Parse()
	dims, err := parseSize(*size)
	if err != nil {
		log.Fatal(err)
	}
	v, err := load(*root, *raw)
	if err != nil {
		log.Fatal(err)
	}
	v.size = dims
	i := slices.Index(views, *view)
	if i < 0 {
		log.Fatal("unknown view")
	}
	v.bookmark(i)
	v.walking = *walk
	v.night = *night
	if v.walking {
		v.walk(0, 0)
	}
	v.angle = *turn * math.Pi / 180
	if *shot != "" {
		if err = v.shot(*shot); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%d placements, %d sheets, %d visible objects, %d quads\n", len(v.items), v.paints, len(v.scene.Objects), v.quads)
		return
	}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "Level viewer   ·   F walk/pan    WASD move    Q/E turn    ↑ ↓ tilt    1–5 views    Space freeze    L light    N night", Width: 1280, Height: 720, Content: ui.View(func() { game.View(v).Style(s.Width(s.Fill), s.Height(s.Fill)) })})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
