// Package spritestack draws layered pixel art. A Canvas draws simple
// strips through ui.Painter. A Renderer adds depth, animated objects,
// directional sprites and particles, including offscreen rendering.
// Both use the same scene, camera, models and lights. Units are pixels,
// radians and seconds.
//
// Adapted from Susuki (c) 2026 Baylel Games, MIT. See LICENSE.
package spritestack

import (
	"math"

	"github.com/egoist/mygo/plugins/game/particles"
	"github.com/egoist/mygo/plugins/game/spatial"
)

// V is a world-space point or direction in pixels.
type V = spatial.V

func Axis(angle float32) V        { return spatial.Axis(angle) }
func sqrt(x float32) float32      { return float32(math.Sqrt(float64(x))) }
func sin(x float32) float32       { return float32(math.Sin(float64(x))) }
func floor(x float32) float32     { return float32(math.Floor(float64(x))) }
func round(x float32) float32     { return floor(x + .5) }
func abs(x float32) float32       { return float32(math.Abs(float64(x))) }
func clamp(x float32) float32     { return max(0, min(1, x)) }
func mix(a, b, t float32) float32 { return a + float32((b-a)*t) }
func smooth(t float32) float32    { return t * t * (3 - 2*t) }
func mod(a, b float32) float32 {
	n := float32(math.Mod(float64(a), float64(b)))
	if n < 0 {
		n += b
	}
	return n
}

// Hash returns a reproducible value from 0 to 1 for a pixel, matching hash2 on Metal.
func Hash(x, y int32) float32 {
	h := uint32(x)*0x9e3779b1 ^ uint32(y)*0x85ebca77
	h ^= h >> 15
	h *= 0x2c1b3c6d
	h ^= h >> 12
	h *= 0x297a2d39
	h ^= h >> 15
	return float32(h&65535) / 65535
}

// Noise returns the value noise used for terrain on the GPU.
func Noise(p V, cell float32) float32 {
	a, b := p[0]/cell, p[1]/cell
	x, y := int32(floor(a)), int32(floor(b))
	u, v := smooth(a-float32(x)), smooth(b-float32(y))
	return mix(mix(Hash(x, y), Hash(x+1, y), u), mix(Hash(x, y+1), Hash(x+1, y+1), u), v)
}

type Wind struct {
	Dir      V       `json:"dir"`
	Strength float32 `json:"strength"`
	Length   float32 `json:"gust_len"`
	Speed    float32 `json:"gust_speed"`
}

func DefaultWind() Wind { return Wind{V{1, .35}, .4, 260, 110} }

type Weather struct {
	Rain float32 `json:"rain"`
	Fog  float32 `json:"fog"`
}
type Light struct {
	Pos      V          `json:"pos"`
	Radius   float32    `json:"radius"`
	Color    [3]float32 `json:"colour"`
	Strength float32    `json:"strength"`
}
type Pusher struct {
	Pos              V
	Radius, Strength float32
}
type Pattern uint8

const (
	Speckle Pattern = iota
	Fine
	Coarse
)

// Object is a stack in a scene. Use Place for default scale and sway.
// Both paths support strip position, turn, altitude, layer range, bend
// and a ground shadow. Occluder controls the Canvas reveal mask.
// Renderer also uses Scale, Sway, Phase, Paint and Flash. Moving objects
// bypass the static render and collision indexes. Solid overrides the
// model's footprint for Scene.Collision.
type Object struct {
	Model                                *Model
	Pos                                  V
	Turn, Alt, Phase, Scale, Sway, Flash float32
	Paint                                int
	Moving                               bool
	Solid                                Solid
	// Z is the base layer. Layers limits the number of layers shown
	// (zero draws the whole model). Bend displaces the tip in the XY plane.
	Z, Layers int
	Bend      V
	Shadow    float32
	Occluder  bool
}

func (o *Object) size() float32 {
	if o.Scale > 0 {
		return o.Scale
	}
	return 1
}

func (o *Object) layers(top int) int {
	if o.Layers > 0 {
		return min(o.Layers, top)
	}
	return top
}

func Place(d *Model, p V) Object { return Object{Model: d, Pos: p, Scale: 1, Sway: -1} }

type Shake struct {
	Amount, Decay float32
	Offset        V
	time          float32
}

func (s *Shake) Kick(px float32) {
	if px > s.Amount {
		s.Amount = px
		s.wobble()
	}
}
func (s *Shake) wobble() {
	s.Offset = V{round(s.Amount * sin(s.time*83)), round(s.Amount * sin(s.time*97+1.3))}
}

// Scene owns simulation state. The art can be shared across scenes.
type Scene struct {
	Objects            []Object
	Size, Focus        V
	Wind               Wind
	Ground             *GroundParams
	Time, Day, DaySecs float32 // Day < 0 leaves the scene ungraded.
	Lights             []Light
	Weather            Weather
	Pattern            Pattern
	Steps              float32
	Pushers            []Pusher
	Sprites            []Sprite
	Effects            particles.System[Sheet]
	Shake              Shake
	grid               objectGrid
}

func NewScene(size V) *Scene {
	return &Scene{Size: size, Focus: size.Mul(.5), Wind: DefaultWind(), Day: -1, Steps: 6, Shake: Shake{Decay: 9},
		Effects: particles.System[Sheet]{Limit: 8192}}
}

// Update advances the environment independently from any combat clock.
func (s *Scene) Update(dt float32) {
	if s.grid.count != len(s.Objects) {
		s.Regrid()
	}
	s.Time += dt
	if s.Day >= 0 && s.DaySecs > 0 {
		s.Day = mod(s.Day+dt/s.DaySecs, 1)
	}
	for i := range s.Sprites {
		s.Sprites[i].Time += dt
	}
	s.Effects.Update(dt)
	k := &s.Shake
	k.Amount *= float32(math.Exp(float64(-k.Decay * dt)))
	if k.Amount < .5 {
		k.Amount = 0
	}
	k.time = s.Time
	k.wobble()
}

// Gust gives the wind at p before applying its strength.
func (s *Scene) Gust(p V) float32 {
	w := s.Wind
	d := w.Dir.Mul(1 / max(w.Dir.Len(), 1e-6))
	u := (p.Dot(d) - s.Time*w.Speed) / max(w.Length, 1)
	v := (p[1]*d[0] - p[0]*d[1]) / max(w.Length, 1)
	return clamp(.5 + .3*sin(2*math.Pi*(u+.12*sin(3.7*v))) + .2*sin(2*math.Pi*(2.3*u+.6*v)+1.7))
}
