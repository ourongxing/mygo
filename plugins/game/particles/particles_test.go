package particles

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/plugins/game/spatial"
)

func TestEmitter(t *testing.T) {
	image := 1
	shape := Burst{Life: spatial.V{1, 1}, Speed: spatial.V{10, 15}, Cone: .75, Scatter: 4}
	run := func() System[int] {
		s := System[int]{Limit: 4, Seed: 18}
		s.Emitters = append(s.Emitters, Emitter[int]{Image: &image, Rate: 6, Left: .75, Shape: shape})
		s.Update(.125)
		if len(s.Particles) != 0 {
			t.Fatal("lost fractional emission time")
		}
		s.Update(.125)
		if len(s.Particles) != 1 {
			t.Fatal("owed particles were lost")
		}
		s.Update(.5)
		if len(s.Particles) != 4 || len(s.Emitters) != 0 || s.Emitters[:1][0].Image != nil {
			t.Fatal("expired emitter retained a resource")
		}
		s.Burst(&image, spatial.V{}, 0, 10, shape)
		if len(s.Particles) != s.Limit {
			t.Fatal("burst exceeded shared limit")
		}
		return s
	}
	a, b := run(), run()
	if !slices.Equal(a.Particles, b.Particles) || a.Seed != b.Seed {
		t.Fatal("same seed produced different particles")
	}
	a.Update(1)
	if len(a.Particles) != 0 {
		t.Fatal("particles did not expire")
	}
	for _, p := range a.Particles[:4] {
		if p.Image != nil {
			t.Fatal("expired particle retained its image")
		}
	}
}

func TestSample(t *testing.T) {
	p := Particle[struct{}]{Age: .75, Life: 1, Pos: spatial.V{5, 6}, Vel: spatial.V{4, 8}, Angle: 2, Spin: 2, Height: 7, Up: 4, Size: spatial.V{4, 8}, Tint: [4]byte{1, 2, 3, 200}, fade: .5}
	a, size := p.Sample(0)
	if a.Tint[3] != 100 || size != 7 {
		t.Fatal(a, size)
	}
	b, size := p.Sample(.25)
	if b.Pos != (spatial.V{4, 4}) || b.Age != .5 || b.Height != 6 || b.Angle != 1.5 || b.Tint[3] != 200 || size != 6 {
		t.Fatal(b, size)
	}
	c, size := p.Sample(1)
	if c.Age != 0 || c.Pos != (spatial.V{2, 0}) || size != 4 || p.Tint[3] != 200 {
		t.Fatal(c, size)
	}
}
