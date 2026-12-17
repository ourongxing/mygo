// Package particles runs bounded, deterministic bursts and emitters.
// T is the image or other visual data supplied by the caller. No renderer
// or window is required. Positions are in world units, time in seconds.
// Adapted from Susuki (c) 2026 Baylel Games, MIT. See LICENSE.
package particles

import (
	"math"

	"github.com/egoist/mygo/plugins/game/spatial"
)

// Seed is a repeatable xorshift generator. Start with a nonzero value.
type Seed uint64

func (s *Seed) next() uint32 {
	*s ^= *s << 13
	*s ^= *s >> 7
	*s ^= *s << 17
	return uint32(*s >> 32)
}
func (s *Seed) Float() float32  { return float32(s.next()>>8) / (1 << 24) }
func (s *Seed) Below(n int) int { return int(s.next() % uint32(n)) }

// Burst describes a particle distribution. Speed, Up, Life and Spin are
// ranges, Size gives scale at birth and death.
type Burst struct {
	Dir                   spatial.V
	Cone                  float32
	Speed, Up             spatial.V
	Gravity, Drag         float32
	Life, Size            spatial.V
	Angle, Spread         float32
	Spin                  spatial.V
	Fade, Bounce, Scatter float32
	Tint                  [4]byte
	Flash                 float32
}

// Emitter emits Rate particles per second for Left seconds.
type Emitter[T any] struct {
	Image              *T
	Pos                spatial.V
	Height, Rate, Left float32
	Shape              Burst
	owed               float32
}

// Particle carries a caller-owned image and its current motion.
type Particle[T any] struct {
	Image                              *T
	Pos, Vel                           spatial.V
	Height, Up, Age, Life, Angle, Spin float32
	gravity, drag, bounce, fade        float32
	Size                               spatial.V
	Tint                               [4]byte
	Flash                              float32
}

// System owns a bounded pool of live particles, in submission order.
// Set Limit before emitting. Image pointers are borrowed for their lifetime.
type System[T any] struct {
	Particles []Particle[T]
	Emitters  []Emitter[T]
	Limit     int
	Seed      Seed
}

// Burst emits the given image. A missing optional effect
// is skipped. The limit is shared by all bursts and continuous emitters.
func (e *System[T]) Burst(image *T, pos spatial.V, height float32, count int, b Burst) {
	if image == nil || count <= 0 {
		return
	}
	if e.Seed == 0 {
		e.Seed = 0x9e3779b97f4a7c15
	}
	toward := b.Dir.Angle()
	sample := func(r spatial.V) float32 { return mix(r[0], r[1], e.Seed.Float()) }
	for range min(count, e.Limit-len(e.Particles)) {
		a := toward + float32((e.Seed.Float()*2-1)*b.Cone)
		speed := sample(b.Speed)
		sa, sr := e.Seed.Float()*2*math.Pi, float32(math.Sqrt(float64(e.Seed.Float())))*b.Scatter
		spin := sample(b.Spin)
		if e.Seed.Float() < .5 {
			spin = -spin
		}
		p := Particle[T]{
			Image: image, Pos: pos.Add(spatial.Axis(sa).Mul(sr)), Height: max(height, 0), Vel: spatial.Axis(a).Mul(speed), Up: sample(b.Up),
			Life: max(sample(b.Life), .001), Angle: b.Angle + float32((e.Seed.Float()*2-1)*b.Spread), Spin: spin,
			gravity: b.Gravity, drag: b.Drag, bounce: b.Bounce, fade: b.Fade, Size: b.Size, Tint: b.Tint, Flash: b.Flash,
		}
		e.Particles = append(e.Particles, p)
	}
}
func (e *System[T]) Update(dt float32) {
	live := e.Emitters[:0]
	for _, v := range e.Emitters {
		v.owed += float32(v.Rate * min(dt, v.Left))
		v.Left -= dt
		n := float32(math.Floor(float64(v.owed)))
		v.owed -= n
		e.Burst(v.Image, v.Pos, v.Height, int(n), v.Shape)
		if v.Left > 0 {
			live = append(live, v)
		}
	}
	clear(e.Emitters[len(live):])
	e.Emitters = live
	out := e.Particles[:0]
	for _, p := range e.Particles {
		p.Age += dt
		if p.Age >= p.Life {
			continue
		}
		keep := float32(math.Exp(float64(-p.drag * dt)))
		p.Up = (p.Up - float32(p.gravity*dt)) * keep
		p.Vel = p.Vel.Mul(keep)
		p.Pos = p.Pos.Add(p.Vel.Mul(dt))
		p.Height += float32(p.Up * dt)
		p.Angle += float32(p.Spin * dt)
		if p.Height < 0 {
			p.Height = 0
			p.Up = -p.Up * p.bounce
			if p.bounce > 0 {
				p.Vel = p.Vel.Mul(.6)
			} else {
				p.Vel, p.Spin, p.gravity = spatial.V{}, 0, 0
			}
		}
		out = append(out, p)
	}
	clear(e.Particles[len(out):])
	e.Particles = out
}

func mix(a, b, t float32) float32 { return a + float32((b-a)*t) }

// Sample returns a copy for presentation and its scale. Lag is the time
// since the presentation instant, at most one fixed step. Newly born
// particles stop at birth, even after the previous list was compacted.
func (p Particle[T]) Sample(lag float32) (Particle[T], float32) {
	if lag > 0 {
		dt := min(lag, p.Age)
		p.Age -= dt
		p.Pos = p.Pos.Sub(p.Vel.Mul(dt))
		p.Height = max(0, p.Height-p.Up*dt)
		p.Angle -= p.Spin * dt
	}
	t := min(1, p.Age/p.Life)
	if p.fade > 0 {
		p.Tint[3] = byte(float32(p.Tint[3])*max(0, min(1, (1-t)/p.fade)) + .5)
	}
	return p, mix(p.Size[0], p.Size[1], t)
}
