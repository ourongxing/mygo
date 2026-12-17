// Field is a Go port of the Susuki example (c) 2026 Baylel Games, MIT.
// See LICENSE. The game uses the same exported art, music and level.
package main

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/plugins/game/spatial"
	"github.com/egoist/mygo/plugins/game/spritestack"
)

type vec = spritestack.V

func clamp(x float32) float32 { return min(1, max(0, x)) }
func abs(x float32) float32   { return float32(math.Abs(float64(x))) }
func sin(x float32) float32   { return float32(math.Sin(float64(x))) }
func unit(d, or vec) vec {
	if l := d.Len(); l > 1e-4 {
		return d.Mul(1 / l)
	}
	return or
}

const (
	tick      float32 = 1.0 / 120
	frameTime float32 = 1.0 / 60
	dashWait          = .45
	hurtSecs          = .28
	hitStop           = 8
	arcLead           = .09
	chest             = 14
	maxSpirit         = 3
	whirlSecs         = .5
	galeRange         = 210
	parrySecs         = .24
	guardWait         = .6
	stunSecs          = 1.1
)

type action uint8

const (
	idle action = iota
	run
	slash
	dash
	hurt
	dead
	whirl
	gale
	guard
)

type input struct {
	move        vec
	slash, dash bool
	skills      [3]bool // whirl, gale, guard
}
type fighter struct {
	sheet                                         string
	run, radius, health, damage, reach, halfAngle float32
	hold, windup, lunge, knockback, poise, mercy  float32
}

var (
	swordsman = fighter{"swordsman", 85, 7, 100, 12, 26, 1.1, 0, .16, 40, 150, 0, .55}
	bandit    = fighter{"bandit", 58, 7, 60, 12, 24, .9, .25, .25, 55, 110, 1.3, 0}
)

type brain struct {
	aggro, rest, wait, near float32
	awake, engaged          bool
}
type actor struct {
	kind                         fighter
	brain                        *brain
	pos, vel, face               vec
	state                        action
	age, health, flash           float32
	team                         int
	body, sprite                 int
	looks                        [6]*spritestack.Model
	anims                        [6]*spritestack.Anim
	slashSecs, height            float32
	struck, arced                bool
	dashWait, poise, mercy, stun float32
	cuts                         int
}

func (a *actor) alive() bool { return a.state != dead }
func (a *actor) free() bool  { return a.state == idle || a.state == run }
func (a *actor) z() vec      { return vec{0, a.height} }
func (a *actor) enter(s action) {
	if a.state != s {
		a.age, a.state = 0, s
	}
}
func (a *actor) direction() vec {
	if a.state == whirl {
		return a.face.Rotate(a.age / whirlSecs * 2 * 2 * math.Pi)
	}
	return a.face
}

type eventKind uint8

const (
	swing eventKind = iota
	hit
	clang
	dashed
	spun
	loosed
	guarded
	parry
	refused
)

type event struct {
	tick   int
	kind   eventKind
	by, on int
	died   bool
}

type fight struct {
	assets                       *spritestack.Assets
	scene                        *spritestack.Scene
	walls                        *spatial.Collision
	actors                       []actor
	ticks, frozen, stop          int
	time, owed, angle            float32
	events                       []event
	swingWait, guardWait, spirit float32
	wish                         vec
	buffer                       [5]float32 // strike, dash, whirl, gale, guard
	gales                        []projectile
	// Reuse scratch storage across ticks. Resolve cuts after all actors move.
	living, strikes, arcs, whirls, loose []int
	circles                              []spatial.Circle
}

func newFight(a *spritestack.Assets, s *spritestack.Scene, extra []spatial.Wall) (*fight, error) {
	for _, id := range []string{"swordsman", "bandit"} {
		sheet := a.Sheets[id]
		if sheet == nil || sheet.Anims["idle"] == nil {
			return nil, fmt.Errorf("missing %s sprite or idle animation", id)
		}
	}
	g := &fight{assets: a, scene: s, walls: s.Collision(extra), spirit: 2}
	g.clearInput()
	return g, nil
}
func (g *fight) clearInput() {
	for i := range g.buffer {
		g.buffer[i] = -1
	}
}
func (g *fight) spawn(k fighter, p vec, team int, b *brain) int {
	sheet := g.assets.Sheets[k.sheet]
	a := actor{kind: k, team: team, health: k.health, brain: b, face: vec{0, 1}, height: max(8, sheet.Height), body: -1, sprite: -1}
	a.pos = g.walls.PushOut(p, k.radius, a.z())
	for n, name := range [...]string{"idle", "run", "slash", "dash", "hurt", "die"} {
		fallback := idle
		if n == int(dash) {
			fallback = run
		} else if n == int(dead) {
			fallback = hurt
		}
		a.anims[n] = sheet.Anims[name]
		if a.anims[n] == nil {
			a.anims[n] = a.anims[fallback]
		}
		a.looks[n] = g.assets.Model(k.sheet + "-" + name)
		if a.looks[n] == nil {
			a.looks[n] = a.looks[fallback]
		}
	}
	a.slashSecs = max(k.windup+.1, min(.8, a.anims[slash].Seconds()))
	if d := a.looks[idle]; d != nil {
		o := spritestack.Place(d, a.pos)
		o.Moving = true
		a.body = len(g.scene.Objects)
		g.scene.Objects = append(g.scene.Objects, o)
	} else {
		a.sprite = len(g.scene.Sprites)
		g.scene.Sprites = append(g.scene.Sprites, spritestack.NewSprite(sheet, a.pos))
	}
	i := len(g.actors)
	g.actors = append(g.actors, a)
	return i
}

func (g *fight) focus() vec { p := &g.actors[0]; return p.pos.Add(p.face.Mul(10)) }
func (g *fight) foes() int {
	count := 0
	for i := range g.actors {
		a := &g.actors[i]
		if a.team != 0 && a.alive() {
			count++
		}
	}
	return count
}
func (g *fight) ready() [5]float32 {
	s := clamp(g.spirit)
	return [5]float32{1, clamp(1 - g.actors[0].dashWait/dashWait), clamp(1 - g.guardWait/guardWait), s, s}
}
func (g *fight) threat(pilot bool) *actor {
	p := &g.actors[0]
	if !p.alive() {
		return nil
	}
	var found *actor
	for i := range g.actors {
		a := &g.actors[i]
		if a.team == p.team || a.state != slash || a.struck || a.pos.Sub(p.pos).Len() >= a.kind.reach+p.kind.radius+14 {
			continue
		}
		if pilot {
			if a.age > a.kind.hold*.5 {
				return a
			}
		} else if found == nil || a.age > found.age {
			found = a
		}
	}
	return found
}
func (g *fight) company() (float32, vec, int) {
	p := &g.actors[0]
	near, crowd := float32(math.MaxFloat32), 0
	var at vec
	for i := range g.actors {
		a := &g.actors[i]
		if !a.alive() || a.team == p.team {
			continue
		}
		d := a.pos.Sub(p.pos).Len()
		if d < near {
			near, at = d, a.pos
		}
		if d < 36 {
			crowd++
		}
	}
	return near, at, crowd
}
func (g *fight) note(k eventKind, by, on int) {
	if len(g.events) >= 512 {
		g.events = g.events[:copy(g.events, g.events[256:])]
	}
	g.events = append(g.events, event{g.ticks, k, by, on, k == hit && !g.actors[on].alive()})
}
func (g *fight) since(tick int) []event {
	i := len(g.events)
	for i > 0 && g.events[i-1].tick > tick {
		i--
	}
	return g.events[i:]
}

// Simulation runs at 120 Hz. Hit stop freezes actors and cooldowns, but
// button presses survive and the scene's wind and particles keep moving.
func (g *fight) update(in input, angle, dt float32) {
	mv := in.move
	if mv.Len() > 1 {
		mv = unit(mv, vec{})
	}
	g.wish, g.angle = mv.Rotate(-angle), angle
	for i, pressed := range [...]bool{in.slash, in.dash, in.skills[0], in.skills[1], in.skills[2]} {
		if pressed {
			g.buffer[i] = 0
		}
	}
	g.owed += dt
	for g.owed >= tick-1e-5 {
		g.owed -= tick
		if g.stop > 0 {
			g.stop--
			g.frozen++
			continue
		}
		g.step()
	}
	g.sync()
}

func (g *fight) step() {
	g.ticks++
	g.time += tick
	g.spirit = min(maxSpirit, g.spirit+.04*tick)
	g.guardWait -= tick
	for i, v := range g.buffer {
		if v >= 0 {
			v += tick
			if v > .15 {
				v = -1
			}
			g.buffer[i] = v
		}
	}
	p := &g.actors[0]
	var prey *vec
	if p.alive() {
		at := p.pos
		prey = &at
	}
	right := spritestack.Axis(-g.angle)
	g.swingWait -= tick
	g.engage(prey)
	g.arcs, g.strikes, g.whirls, g.loose = g.arcs[:0], g.strikes[:0], g.whirls[:0], g.loose[:0]
	g.startSkill()
	for i := range g.actors {
		wish, cut, dodge := g.wish, g.buffer[0] >= 0, g.buffer[1] >= 0
		if i != 0 {
			wish, cut = g.think(i, prey, right)
			dodge = false
			if cut {
				g.swingWait = .55
			}
		}
		g.move(i, wish, cut, dodge, prey)
	}
	g.separate()
	for _, i := range g.arcs {
		a := &g.actors[i]
		g.arc(a.pos, a.direction(), .24, 1)
	}
	for _, i := range g.whirls {
		if a := &g.actors[i]; a.state == whirl {
			speed := float32(45)
			if a.cuts == 2 {
				speed = 190
			}
			g.strike(i, blow{36, math.Pi, 14, speed, 0, true})
		}
	}
	for _, i := range g.loose {
		a := &g.actors[i]
		g.gales = append(g.gales, projectile{by: i, pos: a.pos.Add(a.face.Mul(8)), dir: a.face})
		g.scene.Shake.Kick(1.5)
		g.note(loosed, i, 0)
	}
	g.runGales()
	for _, i := range g.strikes {
		if a := &g.actors[i]; a.state == slash {
			k := a.kind
			g.strike(i, blow{k.reach, k.halfAngle, k.damage, k.knockback, .25, false})
		}
	}
}

func (g *fight) move(i int, wish vec, cut, dodge bool, prey *vec) {
	a := &g.actors[i]
	a.age += tick
	a.dashWait -= tick
	a.poise -= tick
	a.mercy -= tick
	a.flash = max(0, a.flash-4*tick)
	dust := false
	if dodge && a.dashWait <= 0 && (a.free() || a.state == slash && a.struck) {
		a.face = unit(wish, a.face)
		a.enter(dash)
		a.dashWait = dashWait
		dust = true
	} else if a.free() && cut {
		a.face = unit(wish, a.face)
		a.struck, a.arced = false, false
		a.enter(slash)
	}
	if i == 0 && a.age == 0 {
		switch a.state {
		case dash:
			g.buffer[1] = -1
			g.note(dashed, i, 0)
		case slash:
			g.buffer[0] = -1
			g.aim(a.kind.reach*1.5, .34)
		}
	}
	ease := func(target vec, rate float32) { a.vel = a.vel.Add(target.Sub(a.vel).Mul(rate * tick)) }
	switch a.state {
	case idle, run:
		ease(wish.Mul(a.kind.run), 18)
		if wish.Len() > .1 {
			if b := a.brain; b != nil && b.awake && !b.engaged && prey != nil {
				a.face = unit(prey.Sub(a.pos), a.face)
			} else {
				a.face = unit(wish, a.face)
			}
			a.enter(run)
		} else {
			a.enter(idle)
		}
	case slash:
		t := a.age - a.kind.hold
		var speed float32
		if t >= 0 && t < a.kind.windup {
			speed = a.kind.lunge
		}
		ease(a.face.Mul(speed), 20)
		if t >= a.kind.windup-arcLead && !a.arced {
			a.arced = true
			g.arcs = append(g.arcs, i)
		}
		if t >= a.kind.windup && !a.struck {
			a.struck = true
			g.strikes = append(g.strikes, i)
		}
		if t >= a.slashSecs {
			a.enter(idle)
		}
	case dash:
		a.vel = a.face.Mul(380)
		if a.age >= .16 {
			a.vel = a.vel.Mul(.2)
			a.enter(idle)
			dust = true
		}
	case hurt, dead:
		a.vel = a.vel.Mul(float32(math.Exp(float64(-8 * tick))))
		if a.state == hurt && a.age >= hurtSecs+a.stun {
			a.stun = 0
			a.enter(idle)
		}
	case whirl:
		ease(wish.Mul(a.kind.run*.6), 14)
		if a.cuts < 2 && a.age >= [2]float32{.12, .34}[a.cuts] {
			a.cuts++
			g.whirls = append(g.whirls, i)
		}
		if g.ticks%7 == 0 {
			g.arcs = append(g.arcs, i)
		}
		dust = a.cuts == 1 && a.age-tick < .12
		if a.age >= whirlSecs {
			a.enter(idle)
		}
	case gale, guard:
		a.vel = a.vel.Mul(float32(math.Exp(float64(-16 * tick))))
		if a.state == gale {
			if a.age >= .16 && !a.struck {
				a.struck = true
				a.vel = a.face.Mul(-60)
				g.loose = append(g.loose, i)
				g.arcs = append(g.arcs, i)
				dust = true
			}
			if a.age >= .36 {
				a.enter(idle)
			}
		} else if a.age >= .4 {
			a.enter(idle)
		}
	}
	pos, n := g.walls.Move(a.pos, a.vel.Mul(tick), a.kind.radius, a.z())
	a.pos = pos
	if into := a.vel.Dot(n); into < 0 {
		a.vel = a.vel.Sub(n.Mul(into))
	}
	if dust {
		g.burst("dust", a.pos, 0, 5, preset("dust"))
	}
}

func (g *fight) separate() {
	g.living, g.circles = g.living[:0], g.circles[:0]
	for i := range g.actors {
		a := &g.actors[i]
		if a.alive() {
			g.living = append(g.living, i)
			g.circles = append(g.circles, spatial.Circle{Pos: a.pos, Radius: a.kind.radius, Z: a.z()})
		}
	}
	spatial.Separate(g.circles)
	for j, c := range g.circles {
		a := &g.actors[g.living[j]]
		if a.pos != c.Pos {
			a.pos, _ = g.walls.Move(a.pos, c.Pos.Sub(a.pos), c.Radius, c.Z)
		}
	}
}
