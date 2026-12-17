package main

import (
	"math"

	"github.com/egoist/mygo/plugins/game/spritestack"
)

type signals struct {
	used                    [5]bool
	refused, landed, turned bool
}

func readEvents(events []event, state action) signals {
	var out signals
	for _, e := range events {
		if e.by != 0 {
			continue
		}
		switch e.kind {
		case swing:
			out.used[0] = state == slash
		case dashed:
			out.used[1] = true
		case guarded:
			out.used[2] = true
		case spun:
			out.used[3] = true
		case loosed:
			out.used[4] = true
		case parry:
			out.turned = true
		case hit:
			out.landed = state == slash
		case refused:
			out.refused = true
		}
	}
	return out
}
func (h *hud) state(o *spritestack.Overlay, g *fight, foes int, dt float32) {
	for i := range g.actors {
		a := &g.actors[i]
		if a.team != 0 && a.alive() && a.health < a.kind.health {
			p := o.Over(a.pos, 34)
			o.Bar(p[0]-9, p[1], 18, 4, a.health/a.kind.health, spritestack.Red, color{52, 22, 24, 255})
		}
	}
	player := &g.actors[0]
	hp := clamp(player.health / player.kind.health)
	w, ht := o.Camera.Size[0], o.Camera.Size[1]
	if hp > 0 && hp < .3 && h.screen == playing {
		beat := .2 + .14*sin(h.time*6)
		c := color{200, 30, 30, 255}
		o.Fade(rect{0, 0, 36, ht}, c, beat, 0, false)
		o.Fade(rect{w - 36, 0, 36, ht}, c, 0, beat, false)
		o.Fade(rect{0, 0, w, 24}, c, beat, 0, true)
		o.Fade(rect{0, ht - 24, w, 24}, c, 0, beat, true)
	}
	h.shown = max(hp, h.shown-.7*dt)
	o.Rect(5, 5, 99, 20, color{12, 12, 18, 150})
	o.Bar(7, 7, 95, 8, h.shown, color{236, 214, 186, 255}, color{52, 22, 24, 255})
	filled := float32(math.Ceil(float64(93 * hp)))
	o.Rect(8, 8, filled, 6, spritestack.Red)
	o.Rect(8, 8, filled, 1, color{230, 110, 92, 255})
	back := color{22, 34, 44, 255}
	if h.refused < .35 {
		back = color{150, 40, 40, 255}
	}
	for i := range maxSpirit {
		part := clamp(g.spirit - float32(i))
		fill := spritestack.Teal
		if part < 1 {
			fill = color{70, 112, 122, 255}
		}
		o.Bar(7+float32(i)*32, 17, 31, 6, part, fill, back)
	}
	total := max(h.initial, foes)
	right := w - 7
	o.Rect(right-float32(total)*7-2, 5, float32(total)*7+3, 11, color{12, 12, 18, 150})
	for i := range total {
		x := right - float32(total-i)*7
		fill := spritestack.Gold
		if i >= foes {
			fill = color{44, 40, 40, 255}
		}
		o.Rect(x, 7, 6, 7, spritestack.Ink)
		o.Rect(x+1, 8, 4, 5, fill)
	}
	if h.muted {
		o.Label(right-spritestack.TextWidth("sound off (M)", 1), 19, 1, spritestack.Dim, "sound off (M)")
	}
}

// Slots follow combat event order. column places related actions together.
var slots = []struct {
	name, key string
	column    float32
	spirit    bool
	icon      []string
}{
	{"strike", "LMB", 0, false, []string{
		"..........##", ".........###", "........###.", ".......###..", "......###...", ".#...###....", ".##.###.....", "..####......", "...##.......", "..####......", ".##..#......", "##..........",
	}},
	{"dash", "R", 4, false, []string{
		"............", "....##..##..", ".....##..##.", "###...##..##", "............", "......##..##", "####..##..##", "............", "###...##..##", ".....##..##.", "....##..##..", "............",
	}},
	{"guard", "RMB", 1, false, []string{
		"....####....", ".##########.", ".#...##...#.", ".#...##...#.", ".#...##...#.", ".##########.", ".#...##...#.", ".#...##...#.", "..#..##..#..", "...#.##.#...", "....####....", ".....##.....",
	}},
	{"whirl", "Q", 2, true, []string{
		"....#####...", "..##.....##.", ".#.........#", ".#..####...#", "#..#....#..#", "#..#..#.#..#", "#..#.##.#.#.", "#..#....#...", ".#..####....", "..#.......#.", "...##...##..", ".....###....",
	}},
	{"gale", "E", 3, true, []string{
		"......###...", ".....#...#..", ".........#..", "#########...", "............", "##########..", "..........#.", "......#...#.", ".......###..", "######......", "......#.....", "....##......",
	}},
}

func (h *hud) abilities(o *spritestack.Overlay, g *fight, s signals, threat bool, dt float32) {
	h.refused += dt
	if s.refused {
		h.refused = 0
	}
	w, ht := o.Camera.Size[0], o.Camera.Size[1]
	left, top := floor((w-182)*.5), ht-38
	o.Fade(rect{0, top - 10, w, 48}, color{8, 8, 14, 255}, 0, .45, true)
	ready := g.ready()
	for i, slot := range slots {
		on := ready[i] >= 1
		h.used[i] += dt
		if s.used[i] {
			h.used[i] = 0
		}
		h.lit[i] += dt
		if !on {
			h.lit[i] = 0
		}
		x := left + slot.column*40
		accent := spritestack.Gold
		if slot.spirit {
			accent = spritestack.Teal
		}
		call := i == 2 && threat
		o.Rect(x, top, 22, 22, color{12, 12, 18, 220})
		up := floor(20 * ready[i])
		fill, edge, icon, text := color{50, 46, 46, 235}, accent, spritestack.White, spritestack.White
		if !on {
			fill, edge, icon, text = color{36, 40, 48, 235}, color{74, 72, 76, 255}, color{112, 110, 112, 255}, spritestack.Dim
			if slot.spirit && h.refused < .35 {
				edge = spritestack.Red
			}
		}
		if call {
			edge = spritestack.White
		}
		o.Rect(x+1, top+21-up, 20, up, fill)
		o.Border(x, top, 22, 22, edge)
		flash := 1 - h.used[i]/.2
		if h.lit[i] > 0 {
			flash = max(flash, (1-h.lit[i]/.25)*.6)
		}
		if flash > 0 || call {
			much := clamp(flash) * .7
			if call {
				much = .35 + .25*sin(h.time*24)
			}
			accent[3] = byte(much * 255)
			o.Rect(x+1, top+1, 20, 20, accent)
		}
		o.Icon(x+5, top+5, icon, slot.icon)
		o.Key(floor(x+(22-spritestack.KeyWidth(slot.key))*.5), top-7, slot.key)
		o.Label(floor(x+(22-spritestack.TextWidth(slot.name, 1))*.5), top+25, 1, text, slot.name)
	}
}

var tips = []cue{
	{[]string{"W", "A", "S", "D"}, "Follow the path to the shrine"},
	{[]string{"E"}, "Gale: send wind at those ahead"},
	{[]string{"LMB"}, "Strike"},
	{[]string{"Q"}, "Whirl: cut everyone around you"},
	{[]string{"RMB"}, "Guard, as a bandit swings"},
	{[]string{"R"}, "Dash: slip through a blade"},
}

func (h *hud) tips(o *spritestack.Overlay, g *fight, s signals, threat *actor, dt float32) {
	if threat != nil {
		p := o.Over(threat.pos, 44)
		o.Key(p[0]-floor(spritestack.KeyWidth("RMB")*.5), p[1]+round(sin(h.time*18)*1.5), "RMB")
	}
	learn := func(i int) bool {
		if h.settings.Known[i] {
			return false
		}
		h.settings.Known[i] = true
		h.settings.changed()
		return true
	}
	for i, done := range [...]bool{g.actors[0].state == run && h.time > 1.5, s.used[4], s.landed, s.used[3], s.turned, s.used[1]} {
		if done && learn(i) && h.tip == i {
			h.followed = 0
		}
	}
	if i := h.tip; i >= 0 {
		h.read[i] += dt
		if h.read[i] > 14 && learn(i) {
			h.followed = 1
		}
	}
	near, _, crowd := g.company()
	able := g.spirit >= 1
	helps := [6]bool{true, able && near > 45 && near < 170, near < 70, able && crowd >= 1, near < 70, near < 70}
	if h.followed >= 0 {
		h.followed += dt
	}
	stay := false
	if i := h.tip; i >= 0 {
		stay = helps[i]
		if h.settings.Known[i] {
			stay = h.followed >= 0 && h.followed < .7
		}
	}
	if stay {
		h.tipAlpha = clamp(h.tipAlpha + dt*6)
	} else {
		h.tipAlpha = clamp(h.tipAlpha - dt*4)
	}
	if !stay && h.tipAlpha <= 0 {
		h.followed, h.tip = -1, -1
		for i, help := range helps {
			if help && !h.settings.Known[i] {
				h.tip = i
				break
			}
		}
	}
	if h.tip < 0 {
		return
	}
	tip := tips[h.tip]
	w := caps(tip.keys) + 5 + spritestack.TextWidth(tip.name, 1) + 14
	x, y := floor((o.Camera.Size[0]-w)*.5), o.Camera.Size[1]-70
	before := o.Alpha
	o.Alpha = h.tipAlpha
	o.Rect(x, y, w, 17, color{12, 12, 18, 225})
	border, text := color{150, 122, 66, 255}, spritestack.White
	if h.followed >= 0 && h.followed < .7 {
		border, text = spritestack.Teal, spritestack.Teal
	}
	o.Border(x, y, w, 17, border)
	at := x + 7
	for _, k := range tip.keys {
		at += o.Key(at, y+3, k) + 1
	}
	o.Text(at+4, y+5, 1, text, tip.name)
	o.Alpha = before
}
