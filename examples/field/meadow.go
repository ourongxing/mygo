// Procedural terrain adapted from Susuki (c) 2026 Baylel Games, MIT. See LICENSE.
package main

import (
	_ "embed"
	"math"

	"github.com/egoist/mygo/plugins/game/spritestack"
)

//go:embed meadow.metal
var meadowMetal string

var meadowShader = spritestack.GroundShader{Metal: meadowMetal, Pixel: meadowPixel}

// A Meadow defines the ground, the path to its clearing and an optional stream.
type Meadow struct {
	Yard   vec     `json:"yard"`
	Radius float32 `json:"yard_r"`
	Swing  float32 `json:"swing"`
	Period float32 `json:"swing_len"`
	Half   float32 `json:"half"`
	Stream *Stream `json:"stream,omitempty"`
}
type Stream struct {
	Y      float32 `json:"y"`
	Swing  float32 `json:"swing"`
	Period float32 `json:"swing_len"`
	Half   float32 `json:"half"`
}

func (s Stream) Off(p vec) float32 {
	return abs(p[1]-(s.Y+s.Swing*sin(p[0]*2*math.Pi/s.Period))) - s.Half
}
func (m Meadow) PathX(y float32) float32 {
	dy := y - m.Yard[1]
	return m.Yard[0] + m.Swing*sin(dy*6.2832/m.Period)*clamp((dy-340)/300)
}
func (m Meadow) OffPath(p vec) float32 {
	d := p.Sub(m.Yard).Len() - m.Radius
	if p[1] > m.Yard[1] {
		d = min(d, abs(p[0]-m.PathX(p[1]))-m.Half)
	}
	return d
}
func Bare(p vec) float32 {
	q := vec{floor(p[0]), floor(p[1])}
	return spritestack.Noise(q, 190)*.65 + spritestack.Noise(q.Add(vec{311, 97}), 53)*.35
}

// The same three vectors drive both renderers and the level generator.
func (m Meadow) apply(s *spritestack.Scene) {
	params := &spritestack.GroundParams{
		{m.Swing, m.Period, m.Half},
		{m.Yard[0], m.Yard[1], m.Radius},
	}
	if st := m.Stream; st != nil {
		params[2] = [4]float32{st.Y, st.Swing, max(1, st.Period), st.Half}
	}
	s.Ground = params
	if s.Day < 0 {
		s.Day = .75
	}
}

type rgb = [3]float32

func meadowPixel(p, size vec, t float32, params *spritestack.GroundParams) rgb {
	past := max(-p[0], p[0]-size[0], -p[1], p[1]-size[1])
	if past > -12 && past > (spritestack.Noise(p, 23)-.5)*24 {
		if spritestack.Hash(int32(p[0]), int32(p[1])) > .6 {
			return rgb{30, 36, 25}
		}
		return rgb{24, 30, 22}
	}
	path, yard, water := params[0], params[1], params[2]
	speck := spritestack.Hash(int32(p[0]), int32(p[1]))
	m := Meadow{Yard: vec{yard[0], yard[1]}, Radius: yard[2], Swing: path[0], Period: path[1], Half: path[2]}
	d := m.OffPath(p)
	if abs(d) < 7 {
		d += (spritestack.Noise(p, 11) - .5) * 7
	}
	if water[3] > 0 && abs(p[1]-water[0]) < abs(water[1])+water[3]+5 {
		stream := Stream{water[0], water[1], water[2], water[3]}
		edge := stream.Off(p) + (spritestack.Noise(p, 9)-.5)*5
		if edge < 0 {
			q := vec{p[0] - floor(t*41), p[1] * 3.4}
			ripples := spritestack.Noise(q, 6)
			if edge > -2 && ripples > .42 {
				return rgb{150, 184, 182}
			}
			glint := ripples > .55 && spritestack.Hash(int32(q[0])/3, int32(p[1])) > .93
			n := spritestack.Noise(vec{p[0] - floor(t*24), p[1] * 2.6}, 13)
			if d < 0 {
				if speck > .9 {
					return rgb{150, 140, 112}
				}
				if glint {
					return rgb{196, 222, 214}
				}
				if n > .5 {
					return rgb{112, 148, 140}
				}
				return rgb{96, 132, 128}
			}
			if glint {
				return rgb{186, 220, 218}
			}
			if n > .62 {
				return rgb{78, 128, 140}
			}
			if n > .4 {
				return rgb{54, 98, 116}
			}
			return rgb{40, 76, 96}
		}
		if edge < 2.5 && d >= 0 {
			return rgb{60, 58, 40}
		}
	}
	if d < 0 {
		if speck > .95 {
			return rgb{178, 150, 110}
		}
		if speck < .08 {
			return rgb{126, 98, 68}
		}
		if d > -2.5 {
			return rgb{128, 100, 68}
		}
		return rgb{152, 122, 84}
	}
	if d < 2 {
		return rgb{66, 66, 36}
	}
	patch := spritestack.Noise(p.Add(vec{311, 97}), 53)
	grain := (speck - .5) * .09
	bare := spritestack.Noise(p, 190)*.65 + patch*.35 + grain
	if bare > .63 {
		if speck > .93 {
			return rgb{132, 106, 72}
		}
		if speck < .05 {
			return rgb{96, 78, 54}
		}
		if spritestack.Noise(p.Add(vec{57, 911}), 19)+grain*3 > .66 {
			return rgb{102, 90, 56}
		}
		if bare > .69 {
			return rgb{120, 96, 64}
		}
		return rgb{110, 88, 60}
	}
	if bare > .6 {
		return rgb{88, 82, 46}
	}
	tone := patch + (speck-.5)*.25
	if tone > .62 {
		return rgb{96, 100, 48}
	}
	if tone > .38 {
		return rgb{82, 90, 44}
	}
	return rgb{70, 80, 42}
}
