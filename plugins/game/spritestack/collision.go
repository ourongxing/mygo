package spritestack

import (
	"encoding/json"

	"github.com/egoist/mygo/plugins/game/spatial"
)

// Solid is an object's footprint. It is either a radius or two half-extents.
type Solid struct {
	R    float32
	Half V
}

func (s *Solid) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '[' {
		return json.Unmarshal(b, &s.Half)
	}
	return json.Unmarshal(b, &s.R)
}
func (s Solid) valid() bool { return s.R > 0 || s.Half[0] > 0 && s.Half[1] > 0 }

// Collision indexes the scene's static solids and any extra level walls.
// As with Regrid, rebuild it after changing static geometry.
func (s *Scene) Collision(extra []spatial.Wall) *spatial.Collision {
	c := &spatial.Collision{}
	for i := range s.Objects {
		o := &s.Objects[i]
		if o.Moving || o.Model == nil {
			continue
		}
		f := o.Solid
		if !f.valid() {
			f = o.Model.Solid
		}
		if !f.valid() {
			continue
		}
		base, scale := o.Alt+float32(max(o.Z, 0)), o.size()
		w := spatial.Wall{Pos: o.Pos, R: f.R * scale, Half: f.Half.Mul(scale), Rot: Axis(o.Turn), Z: V{base, base + float32(o.layers(o.Model.top))*scale}, Tag: i}
		c.Add(w)
	}
	for _, w := range extra {
		w.Tag = -1
		c.Add(w)
	}
	return c
}
