package spritestack

import (
	_ "embed"
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

//go:embed light.kage
var lightSource string

var canvasLightShader canvasShader

// Lighting shades a prepared scene, using height differences for edges,
// highlights and contact shadows. Ambient is RGB gain (1 leaves a channel
// unchanged). Only the 16 nearest enabled lights contribute. Use one
// Lighting per view, as it retains the intermediate canvases.
type Lighting struct {
	Ambient [3]float32
	// DepthScale stretches the pool along the view's depth axis. Zero is 1.
	DepthScale float64

	base, surface     *ui.Canvas
	positions, colors [maxLights * 4]float32
}

const maxLights = 16

// Use a stable order for light accumulation. Crossing a bisector must
// not change a pixel just because two distances swapped.
func closestLights(list []Light, center V, chosen *[maxLights]int) int {
	var dist [maxLights]float32
	n := 0
	for i, l := range list {
		if l.Radius <= 0 || l.Strength <= 0 {
			continue
		}
		j := n
		if len(list) > maxLights {
			d := l.Pos.Sub(center)
			r := d.Dot(d)
			if n == maxLights && r >= dist[n-1] {
				continue
			}
			j = min(j, maxLights-1)
			for j > 0 && r < dist[j-1] {
				chosen[j], dist[j] = chosen[j-1], dist[j-1]
				j--
			}
			dist[j] = r
		}
		chosen[j] = i
		n = min(n+1, maxLights)
	}
	if len(list) > maxLights {
		slices.Sort(chosen[:n])
	}
	return n
}

func (l *Lighting) selectLights(list []Light, p projection, w, h int) int {
	cx, cy := p.unproject(float64(w)/2, float64(h)/2, 0)
	var chosen [maxLights]int
	n := closestLights(list, V{float32(cx), float32(cy)}, &chosen)
	for i, id := range chosen[:n] {
		a := list[id]
		x, y := p.point(float64(a.Pos[0]), float64(a.Pos[1]), 0)
		l.positions[4*i], l.positions[4*i+1] = float32(x), float32(y)
		l.positions[4*i+2], l.positions[4*i+3] = a.Radius, a.Strength
		copy(l.colors[i*4:], a.Color[:])
	}
	return n
}

// Draw replaces dst with the lit scene. The optional background paints
// under the ground. Indexed scenes submit their object geometry once;
// a full RGBA scene draws a separate height pass to preserve translucency.
func (l *Lighting) Draw(p *ui.Painter, dst *ui.Canvas, s *Canvas, background func(*ui.Painter)) {
	w, h := dst.Size()
	if l.base == nil || !sameSize(l.base, w, h) {
		l.base = ui.NewCanvas(w, h)
		l.surface = ui.NewCanvas(w, h)
	}
	var indexed int32
	if s.palette != nil {
		indexed = 1
	}
	l.base.Draw(p, func(cp *ui.Painter) {
		if background != nil {
			background(cp)
		}
		if indexed != 0 {
			s.DrawBase(cp)
		} else {
			s.Draw(cp)
		}
	})
	if indexed != 0 {
		l.surface.Draw(p, s.DrawIndexed)
	} else {
		l.surface.Draw(p, s.DrawHeights)
	}
	proj := s.camera
	count := l.selectLights(s.Lights, proj, w, h)
	depth := l.DepthScale
	if depth <= 0 {
		depth = 1
	}
	dst.Draw(p, func(cp *ui.Painter) {
		canvasLightShader.load(lightSource).Draw(cp, ui.Rect{W: float32(w), H: float32(h)}, shader.Options{
			Images: [4]*ui.Bitmap{l.base.Bitmap(), l.surface.Bitmap(), s.Palette()},
			Uniforms: map[string]any{
				"Indexed": indexed, "Lights": l.positions[:], "Colors": l.colors[:], "Count": int32(count),
				"Rise": float32(proj.lift), "Ambient": l.Ambient[:], "Depth": float32(1 / (proj.squash * depth)),
			},
		})
	})
}

func sameSize(c *ui.Canvas, w, h int) bool { cw, ch := c.Size(); return w == cw && h == ch }
