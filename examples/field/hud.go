package main

import (
	"math"
	"runtime"

	"github.com/egoist/mygo/plugins/game/spritestack"
)

type color = spritestack.Tint
type rect = [4]float32
type screen string

const (
	title    screen = "title"
	playing  screen = "playing"
	paused   screen = "pause"
	options  screen = "options"
	controls screen = "controls"
	won      screen = "won"
	lost     screen = "lost"
)

type request int

const (
	nothing request = iota
	quit
	restart
)

func floor(v float32) float32 { return float32(math.Floor(float64(v))) }
func round(v float32) float32 { return float32(math.Round(float64(v))) }

type hud struct {
	screen, from       screen
	menu               Menu
	settings           settings
	muted, unmute      bool
	ticks, takes       int
	shown, age, time   float32
	used, lit          [5]float32
	refused            float32
	tip                int
	tipAlpha, followed float32
	read               [6]float32
	seen, initial      int
	quiet              float32
}

func newHUD(first screen, s settings, g *fight) *hud {
	h := &hud{screen: first, from: title, settings: s, shown: 1, refused: 9, tip: -1, followed: -1, initial: g.foes()}
	for i := range h.used {
		h.used[i], h.lit[i] = 9, 9
	}
	h.menu = h.newMenu()
	return h
}
func (h *hud) base() screen {
	if h.screen == options || h.screen == controls {
		return h.from
	}
	return h.screen
}
func (h *hud) newMenu() Menu {
	list := func(heading string, names ...string) Menu {
		m := Menu{Heading: heading}
		if runtime.GOOS != "js" {
			names = append(names, "Quit")
		}
		for _, name := range names {
			m.Items = append(m.Items, Item{Name: name})
		}
		return m
	}
	switch h.screen {
	case title:
		return list("THE FIELD", "Play", "Controls", "Options")
	case paused:
		return list("PAUSED", "Resume", "Controls", "Options", "Start again")
	case won:
		return list("THE FIELD IS QUIET", "Play again", "Options")
	case lost:
		return list("YOU FELL", "Try again", "Controls", "Options")
	case options:
		s := h.settings
		return Menu{Heading: "OPTIONS", Items: []Item{
			{Name: "Master volume", Kind: Slider, Value: s.Master},
			{Name: "Music", Kind: Slider, Value: s.Music},
			{Name: "Fight sounds", Kind: Slider, Value: s.Effects},
			{Name: "Wind and rain", Kind: Slider, Value: s.Weather},
			{Name: "Screen shake", Kind: Switch, On: s.Shake},
			{Name: "Tips", Kind: Switch, On: s.Tips},
			{Name: "Back"},
		}}
	}
	return Menu{}
}
func (h *hud) show(next screen) {
	if next == options || next == controls {
		h.from = h.base()
	}
	left := h.screen
	h.screen, h.age = next, 0
	h.menu = h.newMenu()
	if left == options || left == controls {
		h.settings.flush()
		for i, item := range h.menu.Items {
			if left == options && item.Name == "Options" || left == controls && item.Name == "Controls" {
				h.menu.Choose(i)
				break
			}
		}
	}
}
func (h *hud) set(i int) {
	item := h.menu.Items[i]
	s := &h.settings
	switch i {
	case 0:
		s.Master = item.Value
	case 1:
		s.Music = item.Value
	case 2:
		s.Effects = item.Value
	case 3:
		s.Weather = item.Value
	case 4:
		s.Shake = item.On
	case 5:
		s.Tips = item.On
		s.Known = [6]bool{}
		h.read = [6]float32{}
	}
	h.unmute = h.unmute || i < 4
	s.changed()
}

func (h *hud) draw(o *spritestack.Overlay, in MenuInput, g *fight) request {
	dt := in.DT
	h.time += dt
	h.age += dt
	h.settings.tick(dt)
	was := h.screen
	player := &g.actors[0]
	foes := g.foes()
	victory := foes == 0 && h.initial > 0
	events := g.since(h.seen)
	h.seen = g.ticks
	switch was {
	case playing:
		switch {
		case !player.alive() && player.age > 1.4:
			h.show(lost)
		case player.alive() && victory && h.quiet > 1.4:
			h.show(won)
		case in.Back:
			h.show(paused)
		}
	case paused:
		if in.Back {
			h.show(playing)
		}
	case controls, options:
		if in.Back {
			h.takes++
			h.show(h.from)
		}
	}
	if h.base() != title {
		h.state(o, g, foes, dt)
	}
	if h.screen == playing {
		signals := readEvents(events, player.state)
		threat := g.threat(false)
		h.abilities(o, g, signals, threat != nil, dt)
		if !victory && player.alive() && h.settings.Tips {
			h.tips(o, g, signals, threat, dt)
		}
		return nothing
	}
	if h.screen == title {
		o.Dim(.3)
	} else {
		o.Dim(.55)
	}
	w, ht := o.Camera.Size[0], o.Camera.Size[1]
	edge := round(ht * .35)
	o.Fade(rect{0, 0, w, edge}, color{8, 8, 14, 255}, .7, 0, true)
	o.Fade(rect{0, ht - edge, w, edge}, color{8, 8, 14, 255}, 0, .8, true)
	if was != h.screen {
		in = MenuInput{DT: dt}
	}
	if h.screen == controls {
		h.controls(o)
		if in.Accept || in.Click {
			h.takes++
			h.show(h.from)
		}
		return nothing
	}
	did := h.menu.Step(in, o.Camera.Size)
	h.menu.Draw(o)
	h.footer(o)
	n := h.menu.Chosen
	switch did {
	case Moved:
		h.ticks++
	case Changed:
		h.ticks++
		h.set(n)
	case Chosen:
		h.takes++
		switch h.menu.Items[n].Name {
		case "Quit":
			return quit
		case "Options":
			h.show(options)
		case "Controls":
			h.show(controls)
		case "Back":
			h.show(h.from)
		case "Play", "Resume":
			h.show(playing)
		default:
			h.settings.flush()
			return restart
		}
	}
	return nothing
}

type cue struct {
	keys []string
	name string
}

func caps(keys []string) float32 {
	var w float32
	for _, k := range keys {
		w += spritestack.KeyWidth(k) + 1
	}
	return w
}
func (h *hud) footer(o *spritestack.Overlay) {
	size := o.Camera.Size
	y := size[1] - 16
	set := []cue{{[]string{"W", "S"}, "choose"}, {[]string{"Enter"}, "select"}}
	if h.screen == options {
		set = []cue{set[0], {[]string{"A", "D"}, "change"}, {[]string{"Esc"}, "back"}}
	}
	width := float32(len(set)-1) * 12
	for _, c := range set {
		width += caps(c.keys) + 3 + spritestack.TextWidth(c.name, 1)
	}
	x := floor((size[0] - width) * .5)
	for _, c := range set {
		for _, key := range c.keys {
			x += o.Key(x, y, key) + 1
		}
		x += 3 + o.Label(x+3, y+2, 1, spritestack.Dim, c.name) + 12
	}
	if h.muted {
		o.Centered(y-14, 1, spritestack.Gold, "The sound is off: M turns it on")
	}
}

func (h *hud) controls(o *spritestack.Overlay) {
	rows := []struct {
		keys       []string
		name, note string
		spirit     bool
	}{
		{[]string{"W", "A", "S", "D"}, "Run", "", false},
		{[]string{"LMB"}, "Strike", "Landing cuts earns spirit", false},
		{[]string{"RMB"}, "Guard", "As they swing: blocks and stuns", false},
		{[]string{"Q"}, "Whirl", "Cuts everyone around you", true},
		{[]string{"E"}, "Gale", "Wind that hits all ahead", true},
		{[]string{"R", "Space"}, "Dash", "Blades pass through you", false},
		{[]string{"M"}, "Sound on, off", "", false},
		{[]string{"Esc"}, "Pause", "", false},
	}
	before := o.Alpha
	o.Alpha = min(1, h.age/.16)
	w, ht := o.Camera.Size[0], o.Camera.Size[1]
	pitch := max(11, min(14, floor((ht-58)/8)))
	top := floor(max(2, (ht-58-pitch*8)*.5))
	o.Heading(top, 2, "CONTROLS")
	width := float32(172)
	full := w >= 370
	if full {
		width += 186
	}
	left := floor((w - width) * .5)
	for i, row := range rows {
		y := top + 36 + float32(i)*pitch
		x := left + 80 - caps(row.keys)
		for _, k := range row.keys {
			x += o.Key(x, y, k) + 1
		}
		o.Label(left+88, y+2, 1, spritestack.Gold, row.name)
		if row.spirit {
			o.Bar(left+123, y+3, 14, 5, 1, spritestack.Teal, spritestack.Ink)
		}
		if full {
			o.Label(left+172, y+2, 1, spritestack.White, row.note)
		}
	}
	at := floor((w - 218) * .5)
	o.Bar(at, ht-13, 14, 5, 1, spritestack.Teal, spritestack.Ink)
	o.Label(at+19, ht-14, 1, spritestack.Dim, "costs one spirit")
	x := floor((w+218)*.5) - 24 - spritestack.KeyWidth("Esc")
	cap := o.Key(x-4, ht-16, "Esc")
	o.Label(x+cap, ht-14, 1, spritestack.Dim, "back")
	o.Alpha = before
}
