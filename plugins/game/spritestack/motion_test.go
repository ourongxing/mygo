package spritestack

import (
	"math"
	"testing"

	"github.com/egoist/mygo/plugins/game/particles"
)

func blocks() (*Scene, Camera) {
	d := &Model{Count: 1, LightScale: 1, top: 1, Paints: []paint{{body: [][]layer{{{w: 2, h: 2, ox: -1, oy: -1}}}}}}
	s := NewScene(V{128, 128})
	s.Objects = []Object{Place(d, V{50, 64}), Place(d, V{62, 64})}
	s.Objects[1].Moving = true
	c := Camera{Size: V{64, 64}, Squash: .75, Rise: 1}
	c.Center = s.Focus
	return s, c
}

func TestMotion(t *testing.T) {
	s, c := blocks()
	anim := &Anim{Frames: 1, Dirs: 1, FPS: 1}
	sheet := &Sheet{FrameW: 2, FrameH: 2, first: anim}
	s.Sprites = []Sprite{NewSprite(sheet, V{62, 64})}
	s.Pushers = []Pusher{{Pos: V{62, 64}}}
	s.Effects.Particles = []particles.Particle[Sheet]{{Image: sheet, Pos: V{62, 64}, Vel: V{8, 0}, Life: 2, Height: 4, Up: 4, Spin: 2, Size: V{1, 1}}}
	var prev Motion
	prev.Capture(s)
	s.Update(.5)
	s.Objects[1].Pos[0], s.Sprites[0].Pos[0], s.Pushers[0].Pos[0] = 66, 66, 66
	current := s.Effects.Particles[0]
	var f frame
	opt := Options{CacheStill: true, Previous: &prev, Alpha: .5}
	f.build(&Assets{}, s, c, opt)
	if f.poses[1].pos[0] != 64 || f.solid[0].pos[0] != 64 || f.globals.pushers[0][0] != 64 || f.globals.wind[3] != .25 {
		t.Fatal("movers, sprites, pushers and environment must share one presentation clock")
	}
	if fx := f.fx[0]; fx.pos[0] != 64 || fx.lift != 5 || fx.spin != .5 {
		t.Fatalf("particle %+v", fx)
	}
	opt.Alpha = .75
	f.build(&Assets{}, s, c, opt)
	if f.poses[1].pos[0] != 65 || f.solid[0].pos[0] != 65 || f.fx[0].pos[0] != 65 {
		t.Fatal("a second paint reused the first pose")
	}
	if s.Objects[1].Pos[0] != 66 || s.Sprites[0].Pos[0] != 66 || s.Pushers[0].Pos[0] != 66 || current != s.Effects.Particles[0] || s.Time != .5 {
		t.Fatal("drawing mutated simulation state")
	}
	// A fresh scene can reuse the same indices after a restart.
	next, _ := blocks()
	next.Objects[1].Pos[0] = 71
	f.build(&Assets{}, next, c, opt)
	if f.poses[1].pos[0] != 71 {
		t.Fatal("interpolated across a restart")
	}
}

func TestStillBatch(t *testing.T) {
	s, c := blocks()
	var f frame
	opt := Options{CacheStill: true}
	draw := func() { f.build(&Assets{}, s, c, opt) }
	draw()
	if f.still.poses != 1 || f.still.refs == 0 {
		t.Fatal("still geometry not cached")
	}
	version := f.revision
	c.Center[0] += 3
	s.Objects[1].Pos[0]++
	draw()
	if f.revision != version || f.poses[1].pos != s.Objects[1].Pos {
		t.Fatal("a small pan should rebuild only movers")
	}
	for _, edit := range []func(){
		func() { c.Center[0] += panMargin },
		func() { c.Size[0]++ },
		func() { c.Angle += .1 },
		func() { c.SetTilt(math.Pi / 6) },
		func() { opt.BottomUp = true },
		func() { s.Objects[0].Pos[0]++; s.Regrid() },
	} {
		before := f.revision
		edit()
		draw()
		if f.revision == before || f.poses[0].pos != s.Objects[0].Pos {
			t.Fatal("stale geometry after a view or grid change")
		}
	}
	s.Objects[0], s.Objects[1] = s.Objects[1], s.Objects[0]
	s.Regrid()
	draw()
	if f.still.refs != 0 || f.poses[0].pos != s.Objects[0].Pos {
		t.Fatal("cache changed paint order")
	}
	s.Objects = s.Objects[1:]
	s.Objects[0].Model.Bob = []float32{1}
	s.Regrid()
	draw()
	if f.still.refs != 0 {
		t.Fatal("cached an animated stack")
	}
}

func TestBurstBound(t *testing.T) {
	s := NewScene(V{})
	s.Effects.Limit = 4
	s.Effects.Burst(&Sheet{}, V{}, 1, 20, particles.Burst{Life: V{.2, .5}})
	if len(s.Effects.Particles) != 4 {
		t.Fatal("limit")
	}
	s.Update(1)
	if len(s.Effects.Particles) != 0 {
		t.Fatal("expiry")
	}
}
