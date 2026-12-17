package spritestack

import (
	_ "embed"
	"image"
	"math"
	"slices"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

//go:embed slices.kage
var source string

// Keep shader compilation reachable only from Canvas.Draw. A global
// initializer holding a compiler closure pulls the Kage parser into games
// that only use the depth renderer.
type canvasShader struct {
	once     sync.Once
	compiled *shader.Shader
}

func (s *canvasShader) load(source string) *shader.Shader {
	s.once.Do(func() { s.compiled = shader.MustCompile(source) })
	return s.compiled
}

var sliceShader canvasShader

const stride = 7

type projected struct {
	model                      []sliceInfo
	x, y, bendX, bendY, sn, cs float64
	cut                        bool
}

// Group neighboring objects with a common base so we can skip whole
// patches of low grass while projecting the tops of trees.
type group struct {
	first, base, top int
}

// Canvas renders models created with Strip, Frames and Atlas.Add.
// It draws Floor (an optional single square slice centered at the
// origin), shadows, then Objects in increasing height order. For ties,
// later objects cover earlier ones.
type Canvas struct {
	*Scene
	Floor *Model
	// Reveal is a canvas-space ellipse inside this rectangle. Occluders
	// leave a dithered window here, e.g. around a player behind a tree.
	Reveal         ui.Rect
	reveal         [4]float32
	atlas, palette *ui.Bitmap
	base           int
	mask           coverage
	projected      []projected
	groups         []group
	rects          []ui.Rect
	data           []float32
	camera         projection
}

// NewCanvas creates a canvas renderer and an empty Scene. Assign
// Canvas.Scene to render an existing scene or share it between views.
func NewCanvas(atlas *image.RGBA) *Canvas {
	return &Canvas{Scene: NewScene(V{}), atlas: ui.NewBitmap(atlas).Pixelated()}
}

// Bound each turn by both the circle and the rotated box of painted
// texels. Round outwards so that interpolation along a rotated edge
// cannot lose a texel at a fractional boundary.
func (s *Canvas) add(x, y, squash, sn, cs float64, z int, l sliceInfo) {
	rx, ry := l.extent, l.extent
	if l.u >= 0 {
		ax, ay := math.Abs(cs), math.Abs(sn)
		rx = min(rx, ax*l.xLimit+ay*l.yLimit)
		ry = min(ry, ay*l.xLimit+ax*l.yLimit)
	}
	w, h := math.Ceil(rx), math.Ceil(ry*squash)
	if w == 0 || h == 0 {
		return
	}
	x, y = math.Round(x), math.Round(y)
	if s.mask.width != 0 {
		cx, cy := int(x), int(y)
		if s.mask.hidden(cx-int(w), cy-int(h), cx+int(w), cy+int(h)) {
			return
		}
		if l.core > 0 && z > 0 {
			s.mask.disc(cx, cy, l.core, squash)
		}
	}
	s.rects = append(s.rects, ui.Rect{X: float32(x - w), Y: float32(y - h), W: float32(2 * w), H: float32(2 * h)})
	s.data = append(s.data, float32(l.u), float32(l.v), float32(l.radius), float32(l.halfHeight), float32(cs), float32(sn), float32(max(-255, min(z, 255)))/255)
}

// Prepare projects the current scene and returns the number of quads.
// Call before Draw each frame. A prepared scene can be drawn repeatedly.
func (s *Canvas) Prepare(c Camera) int { return s.prepare(c, 0, 0) }

// PrepareView uses the camera size as the viewport. It omits slices
// outside the canvas or fully hidden by nearer opaque pixels. Draw on
// that canvas at 1:1 without transforms.
func (s *Canvas) PrepareView(c Camera) int {
	w, h := int(c.Size[0]), int(c.Size[1])
	if w <= 0 || h <= 0 {
		panic("spritestack: invalid viewport")
	}
	return s.prepare(c, w, h)
}

func (s *Canvas) prepare(c Camera, w, h int) int {
	s.mask.reset(w, h)
	p := c.projection()
	s.camera = p
	s.rects = s.rects[:0]
	s.data = s.data[:0]
	prev := s.projected
	s.projected = s.projected[:0]
	s.groups = s.groups[:0]
	cut := s.Reveal.W > 0 && s.Reveal.H > 0
	if cut {
		r := s.Reveal
		s.reveal = [4]float32{r.X + r.W/2, r.Y + r.H/2, 2 / r.W, 2 / r.H}
	}
	if s.Floor != nil && len(s.Floor.slices) > 0 {
		x, y := p.point(0, 0, 0)
		s.add(x, y, p.squash, p.sn, p.cs, 0, s.Floor.slices[0])
	}
	layers := 0
	for _, o := range s.Objects {
		x, y := p.point(float64(o.Pos[0]), float64(o.Pos[1]), 0)
		if o.Shadow > 0 {
			s.add(x, y, p.squash, p.sn, p.cs, 0, sliceInfo{u: -1, radius: float64(o.Shadow), extent: float64(o.Shadow)})
		}
		sn, cs := p.sn, p.cs
		if o.Turn != 0 {
			sn, cs = math.Sincos(float64(o.Turn + c.Angle))
		}
		if o.Model == nil || len(o.Model.slices) == 0 {
			continue
		}
		layersOf := o.Model.slices[:o.layers(len(o.Model.slices))]
		base := max(o.Z, 0)
		n := len(s.groups)
		if n == 0 || s.groups[n-1].base != base || len(s.projected)-s.groups[n-1].first == 32 {
			s.groups = append(s.groups, group{first: len(s.projected), base: base})
		}
		g := &s.groups[len(s.groups)-1]
		g.top = max(g.top, base+len(layersOf))
		layers = max(layers, g.top)
		s.projected = append(s.projected, projected{
			model: layersOf, x: x, y: y - float64(o.Alt), sn: sn, cs: cs, cut: cut && o.Occluder,
			bendX: p.cs*float64(o.Bend[0]) - p.sn*float64(o.Bend[1]),
			bendY: (p.sn*float64(o.Bend[0]) + p.cs*float64(o.Bend[1])) * p.squash,
		})
	}
	clear(prev[min(len(s.projected), len(prev)):])
	// At low camera angles repeat layers to avoid horizontal gaps.
	s.base = len(s.rects)
	step, repeats := min(1.0, p.lift), max(1.0, p.lift)
	top := int(math.Ceil(float64(layers) * repeats))
	for i := top - 1; i >= 0; i-- {
		z := i
		if p.lift > 1 {
			z = int(float64(i) / p.lift)
		}
		next, end := 0, len(s.projected)
		for j := len(s.groups) - 1; j >= 0; j-- {
			g := s.groups[j]
			batch := s.projected[g.first:end]
			end = g.first
			if z < g.base {
				continue
			}
			if z >= g.top {
				next = max(next, g.top)
				continue
			}
			next = z + 1
			k := z - g.base
			for a := len(batch) - 1; a >= 0; a-- {
				o := &batch[a]
				if k >= len(o.model) || o.model[k].extent == 0 {
					continue
				}
				t := float64(k) / float64(max(1, len(o.model)-1))
				level := z + 1
				if o.cut {
					level = -level
				}
				s.add(o.x+o.bendX*(t*t), o.y+o.bendY*(t*t)-float64(i)*step, p.squash, o.sn, o.cs, level, o.model[k])
			}
		}
		// Objects high above ground need no work for the empty gap.
		if next <= z {
			i = min(i, int(math.Ceil(float64(next)*repeats)))
		}
	}
	// Coverage needs the nearest layers first. Restore painter's order
	// for both color blending and ties at the same height.
	slices.Reverse(s.rects[s.base:])
	for i, j := s.base*stride, len(s.data)-stride; i < j; i, j = i+stride, j-stride {
		a, b := (*[stride]float32)(s.data[i:]), (*[stride]float32)(s.data[j:])
		*a, *b = *b, *a
	}
	return len(s.rects)
}

const (
	colorPass int32 = iota
	heightPass
	indexPass
)

// Draw paints the most recently prepared frame, preserving height order
// even when the scene exceeds the per-draw instance limit.
func (s *Canvas) Draw(p *ui.Painter) { s.draw(p, colorPass, 0, len(s.rects)) }

// DrawHeights draws visible layer numbers (1–255) in red. Use a
// transparent canvas, whose unpainted pixels have ground height zero.
func (s *Canvas) DrawHeights(p *ui.Painter) { s.draw(p, heightPass, s.base, len(s.rects)) }

func (s *Canvas) draw(p *ui.Painter, pass int32, first, limit int) {
	if first == limit {
		return
	}
	var indexed int32
	if s.palette != nil && pass == colorPass {
		indexed = 1
	}
	opt := shader.Options{Images: [4]*ui.Bitmap{s.atlas, s.palette}, Uniforms: map[string]any{
		"InverseSquash": float32(1 / s.camera.squash), "Pass": pass, "Indexed": indexed, "Reveal": s.reveal[:],
	}}
	for i := first; i < limit; i += shader.MaxInstances {
		end := min(i+shader.MaxInstances, limit)
		sliceShader.load(source).DrawInstances(p, shader.Instances{Rects: s.rects[i:end], Data: s.data[i*stride : end*stride], Stride: stride}, opt)
	}
}
