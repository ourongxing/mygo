package main

import (
	"github.com/egoist/mygo/plugins/game"
	"github.com/egoist/mygo/plugins/game/gamepad"
	"github.com/egoist/mygo/plugins/game/spritestack"
	"github.com/egoist/mygo/ui"
)

type buttons struct {
	pads   map[*gamepad.Pad]gamepad.State
	stick  [2]int
	cursor vec
	inside bool
	repeat [2]int
}

func axis(pos, neg bool) float32 {
	if pos == neg {
		return 0
	}
	if pos {
		return 1
	}
	return -1
}
func analog(x float32) float32 {
	if x < -.2 {
		return (x + .2) / .8
	}
	if x > .2 {
		return (x - .2) / .8
	}
	return 0
}

// The stick must return to its dead zone before it can choose the next
// menu row. Face buttons and triggers count on the rising edge.
func (b *buttons) pad(p, prev gamepad.State, a *input, m *MenuInput) {
	pressed := func(k gamepad.Button) bool { return p.JustPressed(prev, k) }
	a.move[0] += analog(p.Axis(gamepad.LeftX)) + axis(p.Pressed(gamepad.Right), p.Pressed(gamepad.Left))
	a.move[1] += analog(p.Axis(gamepad.LeftY)) + axis(p.Pressed(gamepad.Down), p.Pressed(gamepad.Up))
	primary := pressed(gamepad.South) || pressed(gamepad.West) || pressed(gamepad.RightTrigger)
	a.slash = a.slash || primary
	a.dash = a.dash || pressed(gamepad.East) || pressed(gamepad.RightShoulder) || pressed(gamepad.LeftShoulder)
	a.skills[0] = a.skills[0] || pressed(gamepad.North)
	a.skills[1] = a.skills[1] || pressed(gamepad.RightStickButton)
	a.skills[2] = a.skills[2] || pressed(gamepad.LeftTrigger)
	m.Up = m.Up || pressed(gamepad.Up)
	m.Down = m.Down || pressed(gamepad.Down)
	m.Accept = m.Accept || primary
	m.Back = m.Back || pressed(gamepad.Start)
}
func (b *buttons) stickMenu(move vec, m *MenuInput) {
	for i, v := range move {
		old := b.stick[i]
		switch {
		case v < -.6:
			b.stick[i] = -1
		case v > .6:
			b.stick[i] = 1
		case abs(v) < .3:
			b.stick[i] = 0
		}
		if b.stick[i] == old {
			continue
		}
		if i == 0 {
			m.Left = m.Left || b.stick[i] < 0
			m.Right = m.Right || b.stick[i] > 0
		} else {
			m.Up = m.Up || b.stick[i] < 0
			m.Down = m.Down || b.stick[i] > 0
		}
	}
}
func (b *buttons) read(in *game.Input, dst ui.Rect, size vec) (input, MenuInput) {
	var a input
	var m MenuInput
	if b.pads != nil {
		for id := range b.pads {
			if !id.Connected() {
				delete(b.pads, id)
			}
		}
		for _, p := range gamepad.Pads() {
			now := p.State()
			if in.Focused() {
				b.pad(now, b.pads[p], &a, &m)
			}
			b.pads[p] = now
		}
		b.stickMenu(a.move, &m)
	}
	held := func(k1, k2 ui.Key) bool { return in.Down(k1) || in.Down(k2) }
	pressed := func(k1, k2 ui.Key) bool { return in.Pressed(k1) || in.Pressed(k2) }
	a.move[0] += axis(held(ui.KeyD, ui.KeyRight), held(ui.KeyA, ui.KeyLeft))
	a.move[1] += axis(held(ui.KeyS, ui.KeyDown), held(ui.KeyW, ui.KeyUp))
	for i := range a.move {
		a.move[i] = max(-1, min(1, a.move[i]))
	}
	a.slash = a.slash || in.Pressed(ui.KeyJ) || in.PointerPressed(0)
	a.dash = a.dash || pressed(ui.KeyR, ui.KeySpace) || in.PressedModifiers()&ui.Shift != 0
	a.skills[0] = a.skills[0] || in.Pressed(ui.KeyQ)
	a.skills[1] = a.skills[1] || in.Pressed(ui.KeyE)
	a.skills[2] = a.skills[2] || in.Pressed(ui.KeyF) || in.PointerPressed(1)
	m.Accept = m.Accept || pressed(ui.KeyJ, ui.KeyEnter) || in.Pressed(ui.KeySpace)
	m.Back = m.Back || in.Pressed(ui.KeyEscape)
	m.Up = m.Up || pressed(ui.KeyUp, ui.KeyW)
	m.Down = m.Down || pressed(ui.KeyDown, ui.KeyS)
	adjust := func(i int, k1, k2 ui.Key) bool {
		if held(k1, k2) {
			b.repeat[i]++
		} else {
			b.repeat[i] = 0
		}
		return pressed(k1, k2) || b.repeat[i] >= 20 && b.repeat[i]%3 == 0
	}
	m.Left = m.Left || adjust(0, ui.KeyLeft, ui.KeyA)
	m.Right = m.Right || adjust(1, ui.KeyRight, ui.KeyD)
	m.Click, m.Held = in.PointerPressed(0), in.PointerDown(0)
	x, y, inside := in.Pointer()
	if (inside || m.Click || m.Held) && dst.W > 0 && dst.H > 0 {
		p := vec{(x - dst.X) * size[0] / dst.W, (y - dst.Y) * size[1] / dst.H}
		if p[0] >= 0 && p[1] >= 0 && p[0] < size[0] && p[1] < size[1] {
			m.Moved = !b.inside || p != b.cursor
			b.cursor = p
			m.Pointer = &b.cursor
		}
	}
	b.inside = m.Pointer != nil
	return a, m
}

func (v *view) shortcuts(in *game.Input) {
	s := v.s
	scene := s.game.scene
	if in.Down(ui.KeyN) {
		if scene.Day < 0 {
			scene.Day = .75
		}
		scene.Day += frameTime / 10
		scene.Day -= floor(scene.Day)
	}
	if in.Pressed(ui.KeyB) {
		w := &scene.Weather
		switch {
		case w.Rain > 0 && w.Fog > 0:
			*w = spritestack.Weather{}
		case w.Rain > 0:
			*w = spritestack.Weather{Fog: .6}
		case w.Fog > 0:
			*w = spritestack.Weather{Rain: .7, Fog: .6}
		default:
			*w = spritestack.Weather{Rain: .7}
		}
	}
	if in.Pressed(ui.KeyP) {
		scene.Pattern = (scene.Pattern + 1) % 3
	}
	if in.Pressed(ui.KeyM) {
		s.hud.muted = !s.hud.muted
	}
	if in.Pressed(ui.KeyL) {
		s.cfg.draw.NoLight = !s.cfg.draw.NoLight
	}
	if in.Pressed(ui.KeyO) {
		s.cfg.draw.NoOutline = !s.cfg.draw.NoOutline
	}
	for i, k := range [...]ui.Key{ui.Key0, ui.Key1, ui.Key2, ui.Key3, ui.Key4} {
		if in.Pressed(k) {
			v.scale = max(.5, float32(i))
		}
	}
}
