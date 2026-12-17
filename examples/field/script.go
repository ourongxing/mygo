package main

import (
	"fmt"
	"math"
	"slices"
)

type check struct {
	name   string
	ok     bool
	detail string
}
type script struct {
	phase, t, step, frames int
	enemy                  int
	pair                   [2]int
	marks                  []mark
	checks                 []check
	worst, least, health   float32
	from, hitPos           vec
	hitFrame, woke, wound  int
	hitTime                float32
	held                   bool
}

func testPilot() *script     { return &script{least: math.MaxFloat32} }
func (s *script) done() bool { return s.phase >= 10 }
func (s *script) next()      { s.phase++; s.t, s.step = 0, 0 }
func (s *script) check(name string, ok bool, format string, values ...any) {
	s.checks = append(s.checks, check{name, ok, fmt.Sprintf(format, values...)})
}
func (s *script) mark(what string) { s.marks = append(s.marks, mark{s.frames, what}) }
func (s *script) report(cut bool) bool {
	printMarks(s.marks)
	for _, c := range s.checks {
		fmt.Printf("%s  %s (%s)\n", verdict(c.ok), c.name, c.detail)
	}
	if !s.done() {
		fmt.Printf("stopped in phase %d of 10 after %d frames\n", s.phase+1, s.frames)
	}
	return (s.done() || cut) && !slices.ContainsFunc(s.checks, func(c check) bool { return !c.ok })
}

// press only steers the player. The observations below come from the
// simulation, including the exact frame a blade connects.
func (s *script) press(g *fight, angle float32) input {
	pos, foe := g.actors[0].pos, g.actors[1].pos
	toward := func(to vec) vec { return unit(to.Sub(pos), vec{}).Rotate(angle) }
	var in input
	t := s.t
	switch s.phase {
	case 0:
		d := vec{0, -1}
		if t >= 120 {
			d[0] = 1
		}
		in.move = toward(pos.Add(d))
		in.dash = t == 90
	case 1, 2:
		gap := float32(60)
		if s.phase == 2 {
			gap = 26
		}
		spot := foe.Sub(vec{gap, 0})
		switch {
		case s.step == 0 && spot.Sub(pos).Len() > 1.5:
			in.move = toward(spot)
		case s.step <= 10:
			s.step++
		case s.step <= 12:
			in.move = toward(pos.Add(vec{1, 0}))
			s.step++
		case s.step == 13:
			in.slash = true
			s.step, s.t = 14, 0
		}
	case 3:
		if foe.Sub(pos).Len() > 21 {
			in.move = toward(foe)
		} else {
			in.slash = t%4 == 0
		}
	case 4:
		if t == 0 {
			at := g.walls.PushOut(pos.Sub(vec{70, 0}), bandit.radius, vec{0, 30})
			s.enemy = g.spawn(bandit, at, 1, &brain{aggro: 200, rest: 1})
			s.health, s.least = g.actors[0].health, math.MaxFloat32
		}
	case 6:
		e := &g.actors[s.enemy]
		in.skills[2] = s.step == 0 && e.state == slash && !e.struck && e.kind.hold+e.kind.windup-e.age < .1
		if t == 0 {
			g.spirit = 1
		}
	case 7, 8:
		if t == 0 {
			for i := 1; i < len(g.actors); i++ {
				g.actors[i].state, g.actors[i].health = dead, 0
			}
			pair := [2]vec{{-24, 4}, {24, -4}}
			if s.phase == 8 {
				pair = [2]vec{{60, 0}, {110, 0}}
			}
			for i, d := range pair {
				s.pair[i] = g.spawn(bandit, pos.Add(d), 1, nil)
			}
			g.spirit = 1
		}
		in.skills[s.phase-7] = t == 2
		if s.phase == 8 && t == 2 {
			in.move = toward(pos.Add(vec{1, 0}))
		}
	case 9:
		if t == 0 {
			g.spirit = .5
		}
		in.skills[1] = t == 2
	}
	return in
}

func countEvents(events []event, k eventKind, by, on int) int {
	n := 0
	for _, e := range events {
		if e.kind == k && (by < 0 || by == e.by) && (on < 0 || on == e.on) {
			n++
		}
	}
	return n
}
func (s *script) frame(g *fight, angle, dt float32) {
	if s.done() {
		g.update(input{}, angle, dt)
		return
	}
	step := s.step
	in := s.press(g, angle)
	before, particles, seen := g.actors[1].health, len(g.scene.Effects.Particles), g.ticks
	g.update(in, angle, dt)
	s.frames++
	s.t++
	p, d := &g.actors[0], &g.actors[1]
	news := g.since(seen)
	landed := countEvents(news, hit, 0, -1) > 0
	t := s.t
	switch s.phase {
	case 0:
		gap := g.walls.Walls[0].Distance(p.pos) - p.kind.radius
		s.worst = max(s.worst, g.walls.Depth(p.pos, p.kind.radius, p.z()))
		s.least = min(s.least, gap)
		switch t {
		case 90:
			s.from = vec{gap, 0}
		case 120:
			ok := s.worst < .01 && s.least > -.01 && abs(s.from[0]) < .05 && abs(gap) < .05 && countEvents(g.events, dashed, 0, -1) > 0
			s.check("the player cannot enter a solid object", ok, "gap %.3f px after running, %.3f after dashing, max overlap %.4f", s.from[0], gap, s.worst)
			s.from = p.pos
		case 132:
			along := p.pos[0] - s.from[0]
			s.check("the player slides along what it runs into", along > 8 && s.worst < .01 && abs(gap) < .05, "%.1f px along the wall", along)
		case 165:
			s.next()
		}
	case 1:
		if countEvents(news, swing, 0, -1) > 0 {
			s.mark("the swing that is out of range cuts")
			s.from = vec{d.pos.Sub(p.pos).Len(), 0}
		}
		if step == 14 && t == 45 {
			s.check("a slash out of range does not hurt the enemy", countEvents(g.events, swing, 0, -1) == 1 && d.health == bandit.health && countEvents(g.events, hit, -1, -1) == 0, "distance %.1f, health %g", s.from[0], d.health)
			s.next()
		}
	case 2:
		if landed && s.hitFrame == 0 {
			s.hitFrame, s.hitTime, s.hitPos, s.from = s.frames, g.time, d.pos, p.pos
			s.mark("the swing that hits the enemy cuts (hit-stop starts)")
			s.check("a slash in range damages the enemy", d.health == before-swordsman.damage && d.state == hurt && d.flash > .9, "health %g to %g, flash %.2f", before, d.health, d.flash)
			n := len(g.scene.Effects.Particles) - particles
			s.check("a hit throws effect particles and shakes the camera", n >= 15 && g.scene.Shake.Amount > 1, "%d particles, shake %.1f px", n, g.scene.Shake.Amount)
			s.held, s.step = true, 20
		} else if s.hitFrame > 0 {
			switch s.frames - s.hitFrame {
			case 1, 2, 3:
				s.held = s.held && g.time == s.hitTime && d.pos == s.hitPos && p.pos == s.from && g.stop > 0
			case 8:
				s.check("hit-stop pauses game time", s.held && g.frozen == hitStop && g.time > s.hitTime && d.pos != s.hitPos, "%d ticks frozen", g.frozen)
			case 45:
				thrown := d.pos.Sub(s.hitPos).Dot(unit(s.hitPos.Sub(s.from), vec{1, 0}))
				s.check("and knocks it back", thrown > 8 && g.walls.Depth(d.pos, d.kind.radius, d.z()) < .01, "%.1f px", thrown)
				s.next()
			}
		}
	case 3:
		if landed {
			if d.alive() {
				s.mark("another hit")
			} else {
				s.mark("the killing blow")
			}
		}
		if !d.alive() && s.step == 0 {
			s.step, s.t = 1, 0
		} else if s.step == 1 && t == 40 || t > 1200 {
			n, kills := countEvents(g.events, hit, -1, 1), 0
			for _, e := range g.events {
				if e.on == 1 && e.died {
					kills++
				}
			}
			gone := true
			for _, q := range g.scene.Pushers {
				if q.Pos == d.pos {
					gone = false
				}
			}
			s.check("an enemy dies at zero health", !d.alive() && d.health == 0 && n == int(math.Ceil(float64(bandit.health/swordsman.damage))) && kills == 1 && gone, "%d hits, %d deaths", n, kills)
			s.next()
		}
	default:
		s.checkSkills(g, step, news)
	}
}
func (s *script) checkSkills(g *fight, step int, news []event) {
	p, e := &g.actors[0], &g.actors[s.enemy]
	switch s.phase {
	case 4:
		s.least = min(s.least, e.pos.Sub(p.pos).Len())
		if e.state == slash && s.woke == 0 {
			s.woke = s.frames
			s.mark("the bandit starts its wind-up")
		}
		if p.health < s.health && s.wound == 0 {
			s.wound = s.frames
			s.mark("the bandit's swing hits the player")
		}
		if s.wound != 0 && s.frames == s.wound+30 || s.t > 600 {
			warned := float32(s.wound-s.woke) / 60
			s.check("an enemy approaches, winds up and hurts the player", s.woke > 0 && p.health == s.health-bandit.damage && warned >= bandit.hold+bandit.windup-.02, "%.2f s warning, health %g to %g", warned, s.health, p.health)
			s.check("characters do not stand in each other", s.least >= p.kind.radius+e.kind.radius-.5, "minimum distance %.2f px", s.least)
			s.next()
		}
	case 5:
		q := g.scene.Pushers
		s.check("every living actor is a grass pusher", len(q) == len(g.living) && len(q) > 0 && q[0].Pos == p.pos, "%d pushers for %d actors", len(q), len(g.living))
		s.health = p.health
		s.next()
	case 6:
		if step == 0 && countEvents(news, parry, 0, s.enemy) > 0 {
			s.mark("the guard turns the blow aside")
			s.check("a guard raised in time turns a blow aside", p.health == s.health && e.state == hurt && e.stun == stunSecs && g.spirit > 1.5, "health %g, spirit %.2f", p.health, g.spirit)
			s.step, s.t = 1, 0
		} else if step == 1 && s.t == 60 {
			s.check("and leaves its owner stunned", e.state == hurt && p.health == s.health, "stunned for %.2f s", e.age)
			s.next()
		} else if step == 0 && s.t > 400 {
			s.check("parry", false, "timed out")
			s.next()
		}
	case 7, 8:
		if s.t != 80 {
			return
		}
		name, n, damage := "a whirl cuts on both sides", 2, float32(14)
		if s.phase == 8 {
			name, n, damage = "a gale passes through everyone in its way, hitting each once", 1, 18
		}
		var hits [2]int
		var hp vec
		ok := g.spirit < .2
		for i, j := range s.pair {
			hits[i] = countEvents(g.events, hit, 0, j)
			hp[i] = g.actors[j].health
			ok = ok && hits[i] == n && hp[i] == bandit.health-damage*float32(n)
		}
		s.check(name, ok, "hits %v, health %v, spirit %.2f", hits, hp, g.spirit)
		s.next()
	case 9:
		if s.t == 10 {
			s.check("a gale needs spirit", countEvents(g.events, refused, 0, -1) > 0 && len(g.gales) == 0 && p.state == idle, "spirit %.2f", g.spirit)
			s.next()
		}
	}
}
