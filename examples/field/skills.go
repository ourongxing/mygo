package main

import (
	"math"
	"slices"

	"github.com/egoist/mygo/plugins/game/particles"
	"github.com/egoist/mygo/plugins/game/spatial"
	"github.com/egoist/mygo/plugins/game/spritestack"
)

type blow struct {
	reach, halfAngle, damage, knockback, spirit float32
	breaks                                      bool
}
type projectile struct {
	by, ticks int
	pos, dir  vec
	gone      float32
	hits      []int
}

func (g *fight) startSkill() {
	p := &g.actors[0]
	if !p.free() && !(p.state == slash && p.struck) {
		return
	}
	for i, skill := range [...]action{whirl, gale, guard} {
		if g.buffer[i+2] < 0 {
			continue
		}
		if skill == guard {
			if g.guardWait > 0 {
				continue
			}
			g.guardWait = guardWait
		} else if g.spirit < 1 {
			g.buffer[i+2] = -1
			g.note(refused, 0, 0)
			continue
		} else {
			g.spirit--
		}
		g.clearInput()
		p.face = unit(g.wish, p.face)
		p.age, p.struck, p.arced, p.cuts = 0, false, false, 0
		p.state = skill
		switch skill {
		case whirl:
			p.poise = whirlSecs
			g.note(spun, 0, 0)
		case gale:
			g.aim(galeRange*.8, .8)
		case guard:
			best := float32(math.MaxFloat32)
			for j := range g.actors {
				a := &g.actors[j]
				d := a.pos.Sub(p.pos)
				key := d.Len()
				if !a.alive() || a.team == p.team || key >= 70 {
					continue
				}
				if a.state != slash || a.struck {
					key += 100
				}
				if key < best {
					best = key
					p.face = unit(d, p.face)
				}
			}
			g.note(guarded, 0, 0)
		}
		return
	}
}

// Aim assist only snaps to a foe in the intended direction.
func (g *fight) aim(reach, cos float32) {
	p := &g.actors[0]
	face := p.face
	for i := range g.actors {
		a := &g.actors[i]
		if a.alive() && a.team != p.team {
			d := a.pos.Sub(p.pos)
			if l := d.Len(); l > .001 && l < reach && d.Dot(face) > l*cos {
				reach, p.face = l, d.Mul(1/l)
			}
		}
	}
}

func (g *fight) runGales() {
	out := g.gales[:0]
	for _, v := range g.gales {
		var normal vec
		v.pos, normal = g.walls.Move(v.pos, v.dir.Mul(300*tick), 5, vec{0, 24})
		v.gone += 300 * tick
		v.ticks++
		for i := range g.actors {
			a := &g.actors[i]
			if a.team == g.actors[v.by].team || !a.alive() || a.mercy > 0 || slices.Contains(v.hits, i) || a.pos.Sub(v.pos).Len() > 13+a.kind.radius {
				continue
			}
			v.hits = append(v.hits, i)
			g.damage(v.by, i, blow{damage: 18, knockback: 260, breaks: true}, v.pos.Sub(v.dir.Mul(20)))
		}
		if v.ticks%6 == 1 {
			g.arc(v.pos, v.dir, .16, 1+.5*v.gone/galeRange)
		}
		for k, id := range [...]string{"dust", "petal"} {
			if v.ticks%(5+2*k) == 0 {
				b := preset(id)
				b.Dir, b.Cone, b.Speed, b.Scatter = v.dir, .9, vec{30, 130}, 13
				g.burst(id, v.pos, 4, 2, b)
			}
		}
		if normal != (vec{}) {
			g.burst("dust", v.pos, 6, 10, preset("dust"))
		} else if v.gone < galeRange {
			out = append(out, v)
		}
	}
	g.gales = out
}
func (g *fight) burst(id string, p vec, h float32, count int, b particles.Burst) {
	g.scene.Effects.Burst(g.assets.Sheets[id], p, h, count, b)
}
func (g *fight) arc(pos, face vec, secs, size float32) {
	sheet := g.assets.Sheets["slash"]
	if sheet == nil {
		return
	}
	spin := face.Rotate(g.angle).Facing()
	rise := sheet.Height * size
	aside := vec{-rise * sin(spin), 0}.Rotate(-g.angle)
	b := preset("slash")
	b.Angle, b.Life, b.Size = spin, vec{secs, secs}, vec{size, size}
	g.burst("slash", pos.Add(aside), chest-rise*spritestack.Axis(spin)[0], 1, b)
}

func (g *fight) strike(i int, b blow) {
	a := &g.actors[i]
	arc := spatial.Arc{Origin: a.pos, Dir: a.face, Reach: b.reach, HalfAngle: b.halfAngle}
	g.note(swing, i, 0)
	landed := false
	for j := range g.actors {
		other := &g.actors[j]
		if other.team == a.team || !other.alive() || other.state == dash || other.mercy > 0 {
			continue
		}
		if arc.Hits(other.pos, other.kind.radius) {
			if other.state == guard && other.age <= parrySecs {
				g.parry(j, i)
			} else {
				g.damage(i, j, b, a.pos)
			}
			landed = true
		}
	}
	if landed || b.halfAngle >= math.Pi {
		return
	}
	if wall := g.walls.FirstWall(arc, a.z()); wall >= 0 {
		at := a.pos.Add(a.face.Mul(min(arc.Reach, max(0, g.walls.Walls[wall].Distance(a.pos))+1)))
		spark := preset("spark")
		spark.Dir, spark.Cone = a.face.Mul(-1), 1
		g.burst("spark", at, chest, 5, spark)
		g.scene.Shake.Kick(1.5)
		g.note(clang, i, wall)
	}
}

func (g *fight) parry(by, on int) {
	p, v := &g.actors[by], &g.actors[on]
	away := unit(v.pos.Sub(p.pos), p.face)
	v.vel = away.Mul(90)
	v.state, v.age, v.stun, v.poise, v.flash = hurt, 0, stunSecs, 0, .8
	v.struck = true
	at := p.pos.Add(away.Mul(10))
	p.enter(idle)
	p.mercy = max(p.mercy, .35)
	if by == 0 {
		g.spirit = min(maxSpirit, g.spirit+1)
		g.guardWait = 0
	}
	g.stop = max(g.stop, 10)
	g.scene.Shake.Kick(2.5)
	spark := preset("spark")
	spark.Dir, spark.Cone, spark.Speed = away, 2.2, vec{50, 150}
	g.burst("spark", at, chest+2, 16, spark)
	g.burst("hit", at, chest+2, 1, preset("hit"))
	g.note(parry, by, on)
}

func (g *fight) damage(by, on int, b blow, from vec) {
	if by == 0 {
		g.spirit = min(maxSpirit, g.spirit+b.spirit)
	}
	v := &g.actors[on]
	died := v.health <= b.damage
	stagger := died || v.poise <= 0 || b.breaks
	if stagger && v.state == slash && v.arced && !v.struck {
		fx := &g.scene.Effects
		fx.Particles = slices.DeleteFunc(fx.Particles, func(p particles.Particle[spritestack.Sheet]) bool {
			return p.Image == g.assets.Sheets["slash"] && p.Age <= arcLead+2*tick && p.Pos.Sub(v.pos).Len() < 48
		})
	}
	away := unit(v.pos.Sub(from), g.actors[by].face)
	v.health = max(0, v.health-b.damage)
	v.flash, v.mercy = 1, v.kind.mercy
	if stagger {
		v.vel = away.Mul(b.knockback)
		v.struck, v.age, v.stun, v.poise = true, 0, 0, v.kind.poise
		v.state = hurt
		if died {
			v.state = dead
		}
	} else {
		v.vel = v.vel.Add(away.Mul(b.knockback * .3))
	}
	if ai := v.brain; ai != nil {
		ai.awake = true
		ai.wait = min(.2, ai.wait)
	}
	count := 6
	if died {
		count = 12
		g.stop = max(g.stop, 16)
		g.scene.Shake.Kick(4)
	} else {
		g.stop = max(g.stop, hitStop)
		g.scene.Shake.Kick(2)
	}
	spark, blood := preset("spark"), preset("blood")
	spark.Dir, spark.Cone = away, .8
	blood.Dir, blood.Cone = away, 1
	g.burst("spark", v.pos, chest, 8, spark)
	g.burst("blood", v.pos, chest, count, blood)
	g.burst("hit", v.pos, chest, 1, preset("hit"))
	g.note(hit, by, on)
}
