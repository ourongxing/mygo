package main

import (
	"math"

	"github.com/egoist/mygo/plugins/game/particles"
)

func preset(name string) particles.Burst {
	b := particles.Burst{Dir: vec{0, 1}, Cone: math.Pi, Speed: vec{10, 40}, Up: vec{10, 40}, Gravity: 120, Drag: 1, Life: vec{.4, .8}, Size: vec{1, 1}, Fade: .3, Tint: [4]byte{255, 255, 255, 255}}
	switch name {
	case "slash":
		b.Speed, b.Up, b.Gravity, b.Life, b.Fade = vec{}, vec{}, 0, vec{.3, .3}, .4
	case "hit":
		b.Speed, b.Up, b.Gravity, b.Life, b.Spread = vec{}, vec{}, 0, vec{.25, .25}, math.Pi
	case "spark":
		b.Speed, b.Up, b.Gravity, b.Drag, b.Life = vec{30, 110}, vec{20, 90}, 260, 1.5, vec{.25, .6}
		b.Bounce, b.Fade = .4, .5
	case "dust":
		b.Speed, b.Up, b.Gravity, b.Drag = vec{4, 22}, vec{3, 14}, 0, 3
		b.Size, b.Scatter, b.Fade = vec{.8, 1.5}, 3, .6
	case "petal":
		b.Speed, b.Gravity, b.Drag, b.Life = vec{6, 26}, 45, 1.2, vec{1.5, 3}
		b.Spread, b.Spin, b.Scatter, b.Fade = math.Pi, vec{1, 4}, 6, .25
	case "blood":
		b.Speed, b.Up, b.Gravity, b.Drag, b.Life = vec{15, 70}, vec{30, 90}, 300, .5, vec{.5, 1}
	}
	return b
}
