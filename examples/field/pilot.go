package main

import (
	"fmt"
	"math"
)

// A pilot supplies button presses through the same fight as a person.
type pilot interface {
	frame(*fight, float32, float32)
	done() bool
	report(bool) bool
}

type mark struct {
	frame int
	what  string
}

func printMarks(marks []mark) {
	for _, m := range marks {
		fmt.Printf("frame %d: %s\n", m.frame, m.what)
	}
}

type routePilot struct {
	route                                     []vec
	next, frames, after, stuck, close, missed int
	nearest                                   float32
	marks                                     []mark
}

func walk(route []vec) *routePilot { return &routePilot{route: route, nearest: math.MaxFloat32} }
func (a *routePilot) done() bool   { return a.after > 240 }
func (a *routePilot) frame(g *fight, angle, dt float32) {
	p := &g.actors[0]
	pos := p.pos
	toward := func(to vec) vec { return unit(to.Sub(pos), vec{}).Rotate(angle) }
	var in input
	far, at, crowd := g.company()
	danger := g.threat(true)
	switch {
	case !p.alive():
		a.after++
	case danger != nil:
		if p.dashWait > 0 && g.guardWait <= 0 {
			in.skills[2] = danger.kind.hold+danger.kind.windup-danger.age < parrySecs*.6
		} else {
			in.move = unit(pos.Sub(danger.pos), vec{1, 0}).Rotate(angle)
			in.dash = true
		}
	case g.spirit >= 1 && crowd >= 2:
		in.skills[0] = true
	case g.spirit >= 2 && far > 60 && far < 120:
		in.move = toward(at)
		in.skills[1] = true
	case far < 80:
		right := vec{1, 0}.Rotate(-angle)
		x := pos.Sub(at).Dot(right)
		side := float32(1)
		if x < 0 {
			side = -1
		}
		place := at.Add(right.Mul(side * 20))
		if far < 24 {
			a.close++
		} else {
			a.close = 0
		}
		in.slash = far < 24 && (abs(x) > .8*far || a.close > 60) && a.frames%5 == 0
		if in.slash || place.Sub(pos).Len() < 2 {
			in.move = toward(at).Mul(.05)
		} else {
			in.move = toward(place)
		}
	case a.next < len(a.route):
		stop := a.route[a.next]
		dist := stop.Sub(pos).Len()
		if dist < a.nearest-1 {
			a.nearest, a.stuck = dist, 0
		} else {
			a.stuck++
		}
		if dist < 6 || a.stuck > 240 {
			status := "reached"
			if dist >= 6 {
				status = fmt.Sprintf("could not get nearer than %.0f px to", a.nearest)
				a.missed++
			}
			a.next++
			a.nearest, a.stuck = math.MaxFloat32, 0
			a.marks = append(a.marks, mark{a.frames, fmt.Sprintf("%s stop %d of the route", status, a.next)})
		} else {
			in.move = toward(stop)
			in.dash = dist > 90 && a.frames%170 == 120
		}
	default:
		a.after++
	}
	seen := g.ticks
	g.update(in, angle, dt)
	a.frames++
	for _, ev := range g.since(seen) {
		var what string
		switch ev.kind {
		case hit:
			switch {
			case ev.by == 0 && ev.died:
				what = "the player's killing blow"
			case ev.by == 0:
				what = "the player's swing hits"
			case ev.on == 0:
				what = fmt.Sprintf("the player is hit: health %g", p.health)
			}
		case dashed:
			what = "the player dashes"
		case spun:
			what = "the player whirls"
		case loosed:
			what = "the player looses a gale"
		case parry:
			what = "the player turns a blow aside"
		}
		if what != "" {
			a.marks = append(a.marks, mark{a.frames, what})
		}
	}
}
func (a *routePilot) report(cut bool) bool {
	printMarks(a.marks)
	if cut {
		return true
	}
	ok := a.done() && a.next == len(a.route) && a.missed == 0
	fmt.Printf("%s  route %d/%d stops reached in %d frames\n", verdict(ok), a.next-a.missed, len(a.route), a.frames)
	return ok
}
func verdict(ok bool) string {
	if ok {
		return "PASS"
	}
	return "FAIL"
}
