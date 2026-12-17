package main

import (
	"errors"
	"math"

	"github.com/egoist/mygo/plugins/game/particles"
	"github.com/egoist/mygo/plugins/game/spritestack"
)

// Only two bandits close for a cut. The others circle at a distance.
func (g *fight) engage(prey *vec) {
	front := 0
	for i := range g.actors {
		a := &g.actors[i]
		if b := a.brain; b != nil {
			b.engaged = b.engaged && a.alive() && b.awake && prey != nil
			if b.engaged {
				front++
			}
		}
	}
	for prey != nil && front < 2 {
		var next *brain
		best := float32(math.MaxFloat32)
		for i := range g.actors {
			a := &g.actors[i]
			if b := a.brain; b != nil && a.alive() && b.awake && !b.engaged {
				if d := a.pos.Sub(*prey).Len(); d < best {
					best, next = d, b
				}
			}
		}
		if next == nil {
			return
		}
		next.engaged = true
		front++
	}
}
func (g *fight) think(i int, prey *vec, right vec) (vec, bool) {
	a := &g.actors[i]
	b := a.brain
	if b == nil {
		return vec{}, false
	}
	if a.state != slash {
		b.wait -= tick
	}
	if prey == nil {
		return vec{}, false
	}
	d := prey.Sub(a.pos)
	far := d.Len()
	radius := b.aggro
	if b.awake {
		radius *= 3
	}
	b.awake = far <= radius
	if !b.awake || !a.free() {
		return vec{}, false
	}
	toward := unit(d, a.face)
	if !b.engaged {
		side := vec{-toward[1], toward[0]}
		if i%2 != 0 {
			side = side.Mul(-1)
		}
		mv := toward.Mul(max(-1, min(1, (far-62)/12))).Add(side.Mul(.45))
		if far < 92 {
			return mv.Mul(.45 / max(.45, mv.Len())), false
		}
		return unit(mv, toward), false
	}
	side := float32(1)
	if d.Dot(right) > 0 {
		side = -1
	}
	place := prey.Add(right.Mul(side * a.kind.reach * .7)).Sub(a.pos)
	if far <= a.kind.reach*.75 {
		b.near += tick
	} else {
		b.near = 0
	}
	if far > a.kind.reach*.75 || place.Len() > 4 && b.near < .5 {
		return unit(place, toward), false
	}
	a.face = toward
	if b.wait <= 0 && g.swingWait <= 0 {
		b.wait = b.rest
		return toward, true
	}
	return vec{}, false
}

// Keep animation clocks tied to actor time, including during hit stop.
// The first pusher is the one the renderer keeps visible under a canopy.
func (g *fight) sync() {
	s := g.scene
	s.Pushers = s.Pushers[:0]
	for i := range g.actors {
		a := &g.actors[i]
		if a.alive() {
			s.Pushers = append(s.Pushers, spritestack.Pusher{Pos: a.pos, Radius: 30, Strength: 1.5})
		}
		if i == 0 {
			for _, v := range g.gales {
				s.Pushers = append(s.Pushers, spritestack.Pusher{Pos: v.pos, Radius: 39, Strength: 2.1})
			}
		}
		t, flash, look := a.age, a.flash, a.state
		if look >= whirl {
			look = slash
		}
		switch a.state {
		case slash:
			t = max(0, t-a.kind.hold)
			if a.age < a.kind.hold {
				flash = max(flash, .35)
			}
		case whirl:
			t = a.kind.windup
		case guard:
			t = min(t, a.kind.windup*.6)
			if a.age < parrySecs {
				flash = max(flash, .3)
			}
		case hurt:
			if a.stun > 0 {
				flash = max(flash, .15+.15*sin(a.age*16))
			}
		}
		turn := a.direction().Facing()
		if a.body >= 0 {
			o := &s.Objects[a.body]
			d := a.looks[look]
			if !a.free() {
				t = min(t, (float32(len(d.Paints[0].Frames))-.5)/max(.01, d.FPS))
			}
			o.Model, o.Pos, o.Turn, o.Phase, o.Flash = d, a.pos, turn, t-s.Time, flash
		} else {
			sp := &s.Sprites[a.sprite]
			sp.Pos, sp.Turn, sp.Flash, sp.Anim, sp.Time = a.pos, turn, flash, a.anims[look], t
			sp.Tint = spritestack.Tint{255, 255, 255, 255}
			if !a.alive() {
				x := a.face.Rotate(g.angle)[0]
				if abs(x) < .38 {
					if x < 0 {
						sp.Turn += .785
					} else {
						sp.Turn -= .785
					}
				}
				k := clamp((a.age - .45) / .6)
				sp.Tint = spritestack.Tint{byte(255 - 105*k), byte(255 - 115*k), byte(255 - 95*k), 255}
			}
		}
	}
}

func fieldFight(a *spritestack.Assets, l *Level) (*fight, error) {
	s, err := l.makeScene(a)
	if err != nil {
		return nil, err
	}
	if len(l.Marks["player"]) == 0 {
		return nil, errors.New("level has no player mark")
	}
	g, err := newFight(a, s, l.Walls)
	if err != nil {
		return nil, err
	}
	if petal := a.Sheets["petal"]; petal != nil {
		for i := range s.Objects {
			o := &s.Objects[i]
			if o.Model.Of != "maple" || o.Paint > 1 {
				continue
			}
			b := preset("petal")
			b.Dir, b.Cone, b.Speed, b.Up = s.Wind.Dir, .5, vec{26, 60}, vec{-6, 10}
			b.Gravity, b.Drag, b.Life, b.Size = 9, .5, vec{4, 6.5}, vec{1, 1}
			b.Scatter, b.Fade = 15*o.Model.Size, .2
			if o.Paint == 1 {
				b.Tint = spritestack.Tint{255, 196, 96, 255}
			}
			s.Effects.Emitters = append(s.Effects.Emitters, particles.Emitter[spritestack.Sheet]{Image: petal, Pos: o.Pos, Height: 27 * o.Model.Size, Rate: 2.2, Left: float32(math.Inf(1)), Shape: b})
		}
	}
	player := l.Marks["player"][0]
	g.spawn(swordsman, player, 0, nil)
	g.actors[0].face = vec{0, -1}
	for n, at := range l.Marks["bandit"] {
		i := g.spawn(bandit, at, 1, &brain{aggro: 150, rest: .9 + float32(n)*.15})
		g.actors[i].face = unit(player.Sub(at), vec{0, 1})
	}
	g.sync()
	return g, nil
}
