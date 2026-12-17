package main

import (
	"math"
	"strconv"

	"github.com/egoist/mygo/plugins/game/spritestack"
)

// MenuInput contains edge-triggered button presses and continuous pointer
// state. Pointer uses the same internal pixels as the overlay.
type MenuInput struct {
	Up, Down, Left, Right, Accept, Back bool
	Pointer                             *vec
	Moved, Click, Held                  bool
	DT                                  float32
}
type ItemKind uint8

const (
	Button ItemKind = iota
	Slider
	Switch
)

type Item struct {
	Name  string
	Kind  ItemKind
	Value float32
	On    bool
}
type MenuEvent uint8

const (
	NoEvent MenuEvent = iota
	Moved
	Chosen
	Changed
)

type Menu struct {
	Heading   string
	Items     []Item
	Chosen    int
	age, glow float32
	grabbed   bool
}

func (m *Menu) Choose(i int) {
	m.Chosen = max(0, min(i, len(m.Items)-1))
	m.glow = float32(m.Chosen)
}

const rowHeight = 15
const trackWidth = 80

type menuLayout struct{ left, top, width, scale, head, track float32 }

func (m *Menu) layout(size vec) menuLayout {
	scale := float32(2)
	if spritestack.TextWidth(m.Heading, 3) < size[0]-24 && size[1] >= 200 {
		scale = 3
	}
	w := float32(120)
	for _, item := range m.Items {
		if item.Kind != Button {
			w = min(226, size[0]-8)
			break
		}
		w = max(w, spritestack.TextWidth(item.Name, 1)+50)
	}
	head := scale*7 + 22
	height := head + float32(len(m.Items))*rowHeight
	left, top := floor((size[0]-w)/2), floor(max((size[1]-height)/2-4, 4))+head
	return menuLayout{left, top, w, scale, head, left + w - trackWidth - 36}
}
func (m *Menu) Step(in MenuInput, size vec) MenuEvent {
	m.age += in.DT
	m.glow += (float32(m.Chosen) - m.glow) * (1 - float32(math.Exp(float64(-in.DT*22))))
	n := len(m.Items)
	if n == 0 {
		return NoEvent
	}
	r, was := m.layout(size), m.Chosen
	if in.Up {
		m.Chosen = (m.Chosen + n - 1) % n
	}
	if in.Down {
		m.Chosen = (m.Chosen + 1) % n
	}
	if !in.Held && !in.Click {
		m.grabbed = false
	}
	p := in.Pointer
	inside := p != nil && p[0] >= r.left && p[0] < r.left+r.width && p[1] >= r.top && p[1] < r.top+float32(n)*rowHeight
	if inside && (in.Moved || in.Click) && !m.grabbed {
		m.Chosen = int((p[1] - r.top) / rowHeight)
	}
	click := in.Click && inside
	item := &m.Items[m.Chosen]
	aside := axis(in.Right, in.Left)
	switch item.Kind {
	case Button:
		if in.Accept || click {
			return Chosen
		}
	case Switch:
		if in.Accept || click || aside != 0 {
			item.On = !item.On
			return Changed
		}
	case Slider:
		if click && p[0] >= r.track-6 {
			m.grabbed = true
		}
		next := item.Value + aside*.05
		if m.grabbed && p != nil {
			next = (p[0] - r.track) / trackWidth
		}
		next = clamp(round(next*20) / 20)
		if next != item.Value {
			item.Value = next
			return Changed
		}
	}
	if m.Chosen != was {
		return Moved
	}
	return NoEvent
}
func (m *Menu) Draw(o *spritestack.Overlay) {
	if len(m.Items) == 0 {
		return
	}
	r := m.layout(o.Camera.Size)
	alpha := o.Alpha
	t := min(1, m.age/.16)
	o.Alpha *= t
	drop := round((1 - t) * (1 - t) * 6)
	o.Heading(r.top-r.head+drop, r.scale, m.Heading)
	y, half := r.top+round(m.glow*rowHeight)+drop, floor(r.width*.5)
	for i := range 2 {
		from, to := float32(i), float32(1-i)
		x := r.left + from*half
		o.Fade([4]float32{x, y, half, rowHeight - 1}, spritestack.Tint{236, 190, 96, 70}, from, to, false)
		o.Fade([4]float32{x, y, half, 1}, spritestack.Tint{236, 190, 96, 170}, from, to, false)
		o.Fade([4]float32{x, y + rowHeight - 2, half, 1}, spritestack.Tint{236, 190, 96, 170}, from, to, false)
	}
	for i, item := range m.Items {
		c := spritestack.Tint{206, 202, 190, 255}
		if i == m.Chosen {
			c = spritestack.Tint{255, 226, 150, 255}
		}
		y := r.top + float32(i)*rowHeight + 3 + drop
		if item.Kind == Button {
			o.Centered(y, 1, c, item.Name)
			continue
		}
		o.Label(r.left+10, y, 1, c, item.Name)
		if item.Kind == Slider {
			o.Rect(r.track-2, y-1, trackWidth+3, 9, spritestack.Tint{12, 12, 18, 200})
			for k := range 20 {
				col := spritestack.Tint{58, 56, 62, 255}
				if float32(k) < round(item.Value*20) {
					col = spritestack.Tint{176, 150, 98, 255}
					if i == m.Chosen {
						col = spritestack.Gold
					}
				}
				o.Rect(r.track+float32(k)*4, y+1, 3, 5, col)
			}
			part := strconv.Itoa(int(round(item.Value * 100)))
			o.Label(r.left+r.width-10-spritestack.TextWidth(part, 1), y, 1, c, part)
		} else {
			x := r.left + r.width - 32
			word := "Off"
			if item.On {
				word = "On"
				o.Rect(x, y-1, 22, 9, spritestack.Tint{112, 88, 44, 255})
				o.Rect(x+12, y, 9, 7, spritestack.Gold)
			} else {
				o.Rect(x, y-1, 22, 9, spritestack.Tint{40, 38, 44, 255})
				o.Rect(x+1, y, 9, 7, spritestack.Tint{120, 116, 110, 255})
			}
			o.Label(x-6-spritestack.TextWidth(word, 1), y, 1, c, word)
		}
	}
	o.Alpha = alpha
}
