package main

import (
	"fmt"
	"math"
)

// The trailer directs the same actors and skills as normal play. Timings
// are in output frames so a slow motion shot still records at 60 Hz.
type reel struct {
	name            string
	t, length, fell int
	center          vec
	angle, pace     float32
	marks           []mark
}

func newReel(name string, g *fight) (*reel, error) {
	r := &reel{name: name, length: 300, pace: 1}
	at, face := vec{1070, 1770}, vec{0, -1}
	day, rain, fog, health := float32(.735), float32(0), float32(0), float32(60)
	var foes []vec
	awake := false
	switch name {
	case "open":
	case "gate":
		at = vec{1228, 1235}
		foes = []vec{{1160, 985}, {1240, 985}, {1200, 830}, {1130, 850}, {1272, 850}}
	case "guard":
		at, face = vec{1185, 800}, vec{1, 0}
		foes = []vec{{1250, 800}}
		awake, day, health = true, .74, 20
	case "whirl":
		at = vec{640, 520}
		for i := range 6 {
			angle := float32(float32(i)*math.Pi)/3 + .3
			foes = append(foes, at.Add(vec{1, 0}.Rotate(angle).Mul(74)))
		}
		day, health = .71, 28
	case "gale":
		at, face = vec{836, 1735}, vec{1, 0}
		foes = []vec{{890, 1735}, {922, 1746}, {954, 1727}, {986, 1740}, {1016, 1732}}
		day, health = .75, 18
	case "night":
		at, day = vec{1200, 900}, .96
	case "rain":
		at, face = vec{960, 1340}, vec{1, 0}
		foes = []vec{{1030, 1340}, {900, 1310}, {1000, 1390}}
		awake, day, rain = true, .80, 1
	case "fog":
		at, day, fog = vec{640, 540}, .27, .5
		for _, d := range []vec{{-84, -44}, {-44, -82}, {2, -96}, {48, -80}, {88, -40}} {
			foes = append(foes, at.Add(d))
		}
	case "yard", "gold", "lamps":
		switch name {
		case "yard":
			at, day = vec{1200, 800}, .75
		case "gold":
			at, day = vec{640, 520}, .71
		case "lamps":
			at, day = vec{1200, 1095}, .97
		}
		for _, d := range []vec{{-52, -34}, {52, -34}, {-74, 14}, {76, 10}, {-40, 54}, {44, 50}, {0, -60}} {
			foes = append(foes, at.Add(d))
		}
		awake, r.length, health = true, 900, 40
	case "last":
		at, face = vec{1160, 800}, vec{1, 0}
		foes = []vec{{1232, 800}}
		day, r.length, health = .755, 420, 10
	default:
		return nil, fmt.Errorf("unknown reel %q, choose open, gate, guard, whirl, gale, night, rain, fog, yard, gold, lamps or last", name)
	}
	r.center = at
	g.scene.Day, g.scene.DaySecs = day, 0
	g.scene.Weather.Rain, g.scene.Weather.Fog = rain, fog
	g.spirit = maxSpirit
	radius := g.actors[0].kind.radius
	g.actors[0].pos = g.walls.PushOut(at, radius, vec{0, 24})
	g.actors[0].face = face
	for i := 1; i < len(g.actors); i++ {
		pos := vec{220 + float32(i)*30, 300}
		if i <= len(foes) {
			pos = foes[i-1]
		}
		a := &g.actors[i]
		a.pos = g.walls.PushOut(pos, radius, vec{0, 24})
		a.face = unit(at.Sub(a.pos), vec{0, 1})
		a.health = health
		if i > len(foes) || !awake {
			a.brain = nil
		}
	}
	g.sync()
	return r, nil
}
func (r *reel) done() bool { return r.t >= r.length }
func (r *reel) report(bool) bool {
	printMarks(r.marks)
	return true
}

func ease(t, start, end int) float32 {
	x := clamp(float32(t-start) / float32(end-start))
	return x * x * (3 - 2*x)
}
func between(a, b vec, k float32) vec { return a.Add(b.Sub(a).Mul(k)) }
func march(g *fight, to vec, near, speed, dt float32) {
	for i := range g.actors {
		a := &g.actors[i]
		d := to.Sub(a.pos)
		if a.team == 0 || !a.free() || d.Len() >= 150 {
			continue
		}
		a.face = unit(d, a.face)
		if d.Len() > near {
			if a.state != run {
				a.age += dt
			}
			a.state = run
			a.pos = a.pos.Add(a.face.Mul(speed * dt))
		}
	}
}

func (r *reel) frame(g *fight, _ float32, dt float32) {
	t, pos, seen := r.t, g.actors[0].pos, g.ticks
	to := func(p vec) vec {
		if d := p.Sub(pos); d.Len() > 5 {
			return unit(d, vec{})
		}
		return vec{}
	}
	pan := func(from, to vec, start, stop int) { r.center = between(from, to, ease(t, start, stop)) }
	follow := func(y, rate float32) {
		if t == 0 {
			rate = 1
		}
		r.center = between(r.center, pos.Add(vec{0, y}), rate)
	}
	var in input
	cut := float32(9)
	for i := range g.actors {
		a := &g.actors[i]
		if a.team != 0 && a.state == slash && !a.struck && a.pos.Sub(pos).Len() < 50 {
			cut = min(cut, a.kind.hold+a.kind.windup-a.age)
		}
	}
	switch r.name {
	case "open":
		if pos[1] > 1640 {
			in.move = to(vec{1074, 1630})
		} else {
			in.move = to(vec{1130, 1480})
		}
		pan(vec{880, 1765}, vec{1075, 1600}, 0, 250)
	case "gate":
		if pos[1] > 1170 {
			in.move = to(vec{1218, 1165})
		} else {
			in.move = to(vec{1200, 1075})
		}
		pan(vec{1215, 1190}, vec{1200, 985}, 0, 260)
	case "guard":
		in.skills[2] = cut < .1
		for i := range g.actors {
			a := &g.actors[i]
			if a.team != 0 && a.stun > 0 && a.state == hurt {
				d := a.pos.Sub(pos)
				in.move = unit(d, vec{1, 0})
				if d.Len() <= 22 {
					in.move = in.move.Mul(.05)
				}
				in.slash = a.age > .12 && d.Len() < 30 && t%4 == 0
				break
			}
		}
		pan(vec{1200, 770}, vec{1212, 780}, 0, 200)
	case "whirl":
		march(g, pos, 27, 46, dt)
		in.skills[0] = t == 70
		pan(vec{640, 506}, vec{640, 500}, 0, 200)
	case "gale":
		in.skills[1] = t == 60
		pan(vec{915, 1712}, vec{975, 1712}, 60, 150)
	case "night":
		in.move = to(vec{1200, 790}).Mul(.55)
		r.angle = -.75 + float32(1.5*ease(t, 0, 200))
		r.center = vec{1200, 775}
	case "rain":
		g.spirit = .5
		in = r.brawl(g, cut, false)
		follow(-10, .06)
	case "fog":
		march(g, pos, 36, 30, dt)
		pan(vec{640, 490}, vec{640, 500}, 0, 200)
	case "yard", "gold", "lamps":
		g.spirit = maxSpirit
		in = r.brawl(g, cut, true)
		g.actors[0].health = g.actors[0].kind.health
		follow(-24, .07)
	case "last":
		if t == 66 {
			in.move = vec{1, 0}
		}
		for i := 1; i < len(g.actors); i++ {
			foe := &g.actors[i]
			gap := foe.pos.Sub(pos).Len()
			if gap >= 120 {
				continue
			}
			if t >= 66 && foe.alive() {
				in.move = vec{.05, 0}
				if gap > 24 {
					in.move = to(foe.pos)
				}
				in.slash = gap < 27
			}
			break
		}
		if r.fell > 0 {
			r.pace = .22 + float32(.78*ease(t, r.fell+70, r.fell+130))
		}
		pan(vec{1200, 768}, vec{1208, 780}, 0, 160)
	}
	g.update(in, r.angle, dt)
	r.t++
	for _, e := range g.since(seen) {
		if e.kind == swing || e.kind == clang {
			continue
		}
		if e.kind == hit && e.died && e.by == 0 && r.fell == 0 {
			r.fell = r.t
		}
		name := [...]string{"Swing", "Hit", "Clang", "Dash", "Whirl", "Gale", "Guard", "Parry", "Refused"}[e.kind]
		what := fmt.Sprintf("%s { by: %d }", name, e.by)
		if e.kind == hit {
			what = fmt.Sprintf("Hit { by: %d, on: %d, died: %t }", e.by, e.on, e.died)
		}
		if e.kind == parry {
			what = fmt.Sprintf("Parry { by: %d, on: %d }", e.by, e.on)
		}
		r.marks = append(r.marks, mark{r.t, what})
	}
}
func (r *reel) brawl(g *fight, cut float32, skills bool) input {
	pos := g.actors[0].pos
	far, crowd := float32(260), 0
	var d vec
	for i := range g.actors {
		a := &g.actors[i]
		if a.team == 0 || !a.alive() {
			continue
		}
		v := a.pos.Sub(pos)
		if l := v.Len(); l < far {
			far, d = l, v
		}
		if v.Len() < 34 {
			crowd++
		}
	}
	var in input
	rested := r.t%75 > 45
	switch {
	case far >= 260:
	case cut < .1:
		in.skills[2] = true
	case skills && rested && crowd >= 2:
		in.skills[0] = true
	case skills && rested && far > 55:
		in.move = unit(d, vec{1, 0})
		in.skills[1] = true
	case far > 70:
		in.move = unit(d, vec{1, 0})
		in.dash = r.t%30 == 0
	default:
		in.move = unit(d, vec{1, 0})
		if far <= 22 {
			in.move = in.move.Mul(.05)
		}
		in.slash = far < 30 && r.t%4 == 0
	}
	return in
}
