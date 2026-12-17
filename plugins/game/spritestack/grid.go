package spritestack

import "math"

// Index still objects by their centre. Bit groups recover the original
// paint order in linear time even when the camera crosses a cell boundary.
type objectGrid struct {
	count, cols, rows int
	bins              [][]int
	movers            []int
	reach, alt        float32
	animated, sways   bool
}

const cellSize = 96

func cell(x float32, n int) int { return max(0, min(n-1, int(x/cellSize))) }

// Regrid updates the index after moving or resizing a still object.
// Adding or removing objects triggers this automatically.
func (s *Scene) Regrid() {
	dim := func(x float32) int { return max(1, min(1024, int(math.Ceil(float64(x/cellSize))))) }
	g := objectGrid{count: len(s.Objects), cols: dim(s.Size[0]), rows: dim(s.Size[1])}
	g.bins = make([][]int, g.cols*g.rows)
	for i := range s.Objects {
		o := &s.Objects[i]
		if o.Moving || o.Model == nil {
			g.movers = append(g.movers, i)
			continue
		}
		if d := o.Model; len(d.Parts) > 0 || len(d.Bob) > 0 || o.Paint < 0 || o.Paint >= len(d.Paints) || len(d.Paints[o.Paint].body) != 1 || len(d.Paints[o.Paint].Blink) > 0 {
			g.animated = true
		}
		if o.Sway > 0 || o.Sway < 0 && o.Model.Sway > 0 {
			g.sways = true
		}
		extent := max(o.Shadow, (o.Model.radius+4+2*float32(o.Model.top))*max(1, o.Scale))
		g.reach = max(g.reach, extent+o.Bend.Len()+float32(max(0, o.Z)))
		g.alt = max(g.alt, o.Alt)
		c := cell(o.Pos[0], g.cols) + cell(o.Pos[1], g.rows)*g.cols
		g.bins[c] = append(g.bins[c], i)
	}
	s.grid = g
}
