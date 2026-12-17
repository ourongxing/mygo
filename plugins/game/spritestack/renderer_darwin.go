package spritestack

import (
	_ "embed"
	"errors"
	"unsafe"

	"github.com/egoist/mygo/internal/gpu/metal"
	"github.com/egoist/mygo/internal/scene"
)

//go:embed stack.metal
var stackShader string

//go:embed light.metal
var lightShader string

const (
	stacks = iota
	billboards
	effectPass
	lamps
	spread
	shade
	overlay
	backdrop
)

func newDevice(a *Assets) (device, error) {
	gbuffer := [2]metal.Format{metal.RGBA8, metal.RG16Uint}
	mask := [2]metal.Format{metal.R8Uint}
	color := [2]metal.Format{metal.RGBA8}
	terrain := a.Ground.Metal
	if terrain == "" {
		if a.Ground.Pixel != nil {
			return nil, errors.New("spritestack: missing Metal ground shader")
		}
		terrain = "inline float3 terrain(float2, float2, float, constant float4 *) {return float3(0);}"
	}
	light := lightShader + "\n" + terrain
	p, err := metal.NewProgram(stackShader+"\n"+light, []metal.Pipeline{
		{Vertex: "stackVS", Fragment: "stackFS", Formats: gbuffer, Depth: metal.WriteDepth},
		{Vertex: "spriteVS", Fragment: "spriteFS", Formats: gbuffer, Depth: metal.WriteDepth},
		{Vertex: "spriteVS", Fragment: "effectFS", Formats: [2]metal.Format{metal.RGBA8, metal.RGBA8}, Blend: [2]metal.Blend{metal.Over, metal.Add}, Depth: metal.TestDepth},
		{Vertex: "screenVS", Fragment: "lampFS", Formats: mask},
		{Vertex: "screenVS", Fragment: "spreadFS", Formats: mask},
		{Vertex: "screenVS", Fragment: "lightFS", Formats: color},
		{Vertex: "overlayVS", Fragment: "overlayFS", Formats: color, Blend: [2]metal.Blend{metal.Alpha}},
		{Vertex: "screenVS", Fragment: "backdropFS", Formats: gbuffer, Depth: metal.WriteDepth},
	})
	if err != nil {
		return nil, err
	}
	m := &metalDevice{p: p}
	m.atlas, err = p.Texture(a.Atlas.Rect.Dx(), a.Atlas.Rect.Dy(), metal.RGBA8, a.Atlas.Pix, false)
	if err == nil {
		m.sprites, err = p.Texture(a.Sprites.Rect.Dx(), a.Sprites.Rect.Dy(), metal.RGBA8, a.Sprites.Pix, false)
	}
	if err == nil {
		m.font, err = p.Texture(fontWidth, 8, metal.R8, fontPixels(), false)
	}
	if err != nil {
		m.close()
		return nil, err
	}
	return m, nil
}

type metalDevice struct {
	p                                           *metal.Program
	atlas, sprites, font                        *metal.Target
	w, h, slot                                  int
	color, info, depth, fx, glow, lamps, spread *metal.Target
	// Keep the last two presented pictures alive while painting the next.
	pictures   [3]*metal.Target
	background scenery
}

func (*metalDevice) name() string { return "Metal" }
func (m *metalDevice) releaseTargets() {
	for _, t := range []*metal.Target{m.color, m.info, m.depth, m.fx, m.glow, m.lamps, m.spread, m.pictures[0], m.pictures[1], m.pictures[2]} {
		if t != nil {
			t.Close()
		}
	}
	m.background.close()
	m.w, m.h = 0, 0
}
func (m *metalDevice) close() {
	m.releaseTargets()
	for _, t := range []*metal.Target{m.atlas, m.sprites, m.font} {
		if t != nil {
			t.Close()
		}
	}
	m.p.Close()
}
func (m *metalDevice) resize(w, h int) error {
	m.releaseTargets()
	var err error
	makeTarget := func(format metal.Format, readable bool) *metal.Target {
		if err != nil {
			return nil
		}
		x, y := w, h
		if format == metal.R8Uint {
			x, y = (w+7)/8, (h+7)/8
		}
		var t *metal.Target
		t, err = m.p.Texture(x, y, format, nil, readable)
		return t
	}
	m.color = makeTarget(metal.RGBA8, false)
	m.info = makeTarget(metal.RG16Uint, false)
	m.depth = makeTarget(metal.Depth32, false)
	m.fx = makeTarget(metal.RGBA8, false)
	m.glow = makeTarget(metal.RGBA8, false)
	m.lamps = makeTarget(metal.R8Uint, false)
	m.spread = makeTarget(metal.R8Uint, false)
	for i := range m.pictures {
		m.pictures[i] = makeTarget(metal.RGBA8, true)
	}
	if err != nil {
		m.releaseTargets()
		return err
	}
	m.w, m.h = w, h
	return nil
}

// gpuBytes borrows a slice of plain vertex data only for the synchronous
// upload. All layouts are checked against their Metal strides by tests.
func gpuBytes[T any](v []T) []byte {
	var x T
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(v))), len(v)*int(unsafe.Sizeof(x)))
}
func (m *metalDevice) draw(f *frame, w, h int, forView bool) (scene.GPUSource, error) {
	if m.w != w || m.h != h {
		if err := m.resize(w, h); err != nil {
			return nil, err
		}
	}
	m.slot = (m.slot + 1) % len(m.pictures)
	target := m.pictures[m.slot]
	buffers := []metal.Buffer{
		{Data: gpuBytes(unsafe.Slice(&f.globals, 1))}, {Data: gpuBytes(f.refs)}, {Data: gpuBytes(f.poses)}, {Data: gpuBytes(f.planes)},
		{Data: gpuBytes(f.solid)}, {Data: gpuBytes(f.fx)}, {Data: gpuBytes(f.quads)},
	}
	if b := &f.still; b.bins != nil {
		buffers[1].Prefix = len(gpuBytes(f.refs[:b.refs]))
		buffers[2].Prefix = len(gpuBytes(f.poses[:b.poses]))
		buffers[3].Prefix = len(gpuBytes(f.planes[:len(f.static.planes)+b.dynamic]))
		for i := 1; i <= 3; i++ {
			buffers[i].Revision = f.revision
		}
	}
	var passes []metal.Pass
	terrain := metal.Strip{Pipeline: stacks, Vertices: 4, Instances: len(f.refs), Buffers: [3]int{1, 2, 3}, Textures: textures{m.atlas}}
	objects := metal.Pass{Colors: targets{m.color, m.info}, Depth: m.depth, Mode: metal.WriteDepth}
	if f.reuse && w <= 16384-2*panMargin && h <= 16384-2*panMargin {
		b := &m.background
		if err := b.init(m); err != nil {
			return nil, err
		}
		offset, refresh := b.sample(f)
		if refresh {
			b.globals = f.globals
			b.globals.view[0] += 2 * panMargin
			b.globals.view[1] += 2 * panMargin
			terrain.Instances = f.still.refs
			passes = append(passes, metal.Pass{Uniform: len(buffers), Colors: targets{b.color, b.info}, Depth: b.depth, Mode: metal.WriteDepth, Strips: []metal.Strip{terrain}})
			buffers = append(buffers, metal.Buffer{Data: gpuBytes(unsafe.Slice(&b.globals, 1))})
		}
		f.globals.size[2], f.globals.size[3] = offset[0], offset[1]
		objects.Strips = append(objects.Strips, metal.Strip{Pipeline: backdrop, Vertices: 3, Instances: 1, Textures: textures{b.color, b.info, b.depth}})
		terrain.Instances = len(f.refs) - f.still.refs
		terrain.FirstInstance = f.still.refs
	}
	objects.Strips = append(objects.Strips, terrain, metal.Strip{Pipeline: billboards, Vertices: 4, Instances: len(f.solid), Buffers: [3]int{4}, Textures: textures{m.sprites}})
	passes = append(passes, objects,
		metal.Pass{Colors: targets{m.fx, m.glow}, Depth: m.depth, Mode: metal.TestDepth, Strips: []metal.Strip{
			{Pipeline: effectPass, Vertices: 4, Instances: len(f.fx), Buffers: [3]int{5}, Textures: textures{m.sprites}},
		}},
		metal.Pass{Colors: targets{m.lamps}, Strips: []metal.Strip{{Pipeline: lamps, Vertices: 3, Instances: 1, Textures: textures{m.info, m.glow}}}},
		metal.Pass{Colors: targets{m.spread}, Strips: []metal.Strip{{Pipeline: spread, Vertices: 3, Instances: 1, Textures: textures{m.lamps}}}},
		metal.Pass{Colors: targets{target}, Strips: []metal.Strip{
			{Pipeline: shade, Vertices: 3, Instances: 1, Textures: textures{m.color, m.info, m.spread, m.fx, m.glow}},
			{Pipeline: overlay, Vertices: 4, Instances: len(f.quads), Buffers: [3]int{6}, Textures: textures{m.font}},
		}},
	)
	if forView {
		return target, m.p.Submit(buffers, passes)
	}
	return target, m.p.Render(buffers, passes)
}
func (m *metalDevice) read(dst []byte) error { return m.pictures[m.slot].ReadRGBA(dst) }

type textures = [5]*metal.Target
type targets = [2]*metal.Target

// Keep the G-buffer only for stacks whose pixels are independent of
// the presentation clock. Leave a small margin for integer pans.
type scenery struct {
	color, info, depth *metal.Target
	globals            globals
	revision           uint64
}

func (b *scenery) init(m *metalDevice) error {
	if b.color != nil {
		return nil
	}
	w, h := m.w+2*panMargin, m.h+2*panMargin
	var err error
	b.color, err = m.p.Texture(w, h, metal.RGBA8, nil, false)
	if err == nil {
		b.info, err = m.p.Texture(w, h, metal.RG16Uint, nil, false)
	}
	if err == nil {
		b.depth, err = m.p.Texture(w, h, metal.Depth32, nil, false)
	}
	if err != nil {
		b.close()
	}
	return err
}

func (b *scenery) close() {
	for _, t := range []*metal.Target{b.color, b.info, b.depth} {
		if t != nil {
			t.Close()
		}
	}
	*b = scenery{}
}

func (b *scenery) sample(f *frame) (V, bool) {
	pad := V{panMargin, panMargin}
	if b.revision == f.revision {
		g := &f.globals
		delta := g.project(V{g.cam[0] - b.globals.cam[0], g.cam[1] - b.globals.cam[1]})
		for i := range 2 {
			delta[i] += b.globals.shake[i] - g.shake[i]
		}
		shift := V{round(delta[0]), round(delta[1])}
		if abs(shift[0]) <= panMargin && abs(shift[1]) <= panMargin && abs(shift[0]-delta[0]) < .001 && abs(shift[1]-delta[1]) < .001 {
			return pad.Add(shift), false
		}
	}
	b.revision = f.revision
	return pad, true
}
