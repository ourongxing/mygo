package spritestack

import (
	"math"
	"math/bits"
	"slices"
)

// Options selects the passes of a frame. The default is lit, outlined
// and front to back, so depth testing can reject hidden pixels early.
type Options struct {
	NoLight, NoOutline, BottomUp bool

	// CacheStill reuses the visible geometry while the camera moves.
	// Place still objects before movers and call Scene.Regrid after
	// editing any still object. Wind and lighting remain live.
	CacheStill bool

	// To smooth motion between fixed steps, capture Previous just before
	// the last update and set Alpha to the fraction from game.View.Draw.
	// A nil Previous draws the current state.
	Previous *Motion
	Alpha    float32
}

// Stats counts actual visibility and submissions before rasterization.
type Stats struct{ Objects, Slices, Sprites, Particles int }

// GPU layout. A stack sends the pivot and rotation once. Each drawn
// slice costs two indices into shared arrays of poses and geometry.
type pose struct {
	pos, rot, offset V
	time             float32
	flags            uint32
}
type plane struct {
	layer
	height, shadow    int16
	lift, depth, bend float32
	shift             [2]int16
}
type pair struct{ pose, plane uint32 }
type flat struct {
	pos                     V
	lift, scale, spin, bias float32
	rect, cell              [4]uint16
	misc                    [4]int16
	tint, extra             Tint
}

type geometry struct {
	rise     float32
	bottomUp bool
	// Only templates for unmodified sheets live across frames.
	ranges map[*layer]span
	planes []plane
}
type span struct{ base, n uint32 }
type frame struct {
	globals     globals
	poses       []pose
	planes      []plane
	refs        []pair
	solid, fx   []flat
	quads       []Quad
	visible     []uint64
	static      geometry
	still       stillBatch
	revision    uint64
	reuse       bool
	dynamic     []plane
	stats       Stats
	last, moved V
	haveLast    bool
}

func (f *frame) build(a *Assets, s *Scene, c Camera, opt Options) {
	if opt.Previous != nil && (opt.Previous.scene != s || opt.Alpha >= 1) {
		opt.Previous = nil
	}
	f.globals.set(a, s, c, opt)
	g := &f.globals
	var lag float32
	if prev := opt.Previous; prev != nil {
		opt.Alpha = clamp(opt.Alpha)
		lag = max(0, s.Time-prev.time) * (1 - opt.Alpha)
		g.wind[3] -= lag
		if len(prev.pushers) == len(s.Pushers) {
			for i, at := range prev.pushers[:min(len(prev.pushers), len(g.pushers))] {
				pos := between(at, s.Pushers[i].Pos, opt.Alpha)
				g.pushers[i][0], g.pushers[i][1] = pos[0], pos[1]
			}
		}
	}
	if f.haveLast {
		d := c.Center.Sub(f.last)
		f.moved[0] = mod(f.moved[0]+d[0]*g.cam[2]-d[1]*g.cam[3], 1024)
		f.moved[1] = mod(f.moved[1]+(d[0]*g.cam[3]+d[1]*g.cam[2])*c.Squash, 1024)
	}
	f.haveLast, f.last = true, c.Center
	g.shake[2], g.shake[3] = f.moved[0], f.moved[1]
	f.stats = Stats{}
	f.poses, f.refs, f.solid, f.fx = f.poses[:0], f.refs[:0], f.solid[:0], f.fx[:0]
	if f.static.ranges == nil || c.Rise != f.static.rise || opt.BottomUp != f.static.bottomUp {
		f.static = geometry{rise: c.Rise, bottomUp: opt.BottomUp, ranges: make(map[*layer]span)}
	}
	f.dynamic = f.dynamic[:0]
	f.stacks(s, c, opt)
	// Geometry can be reused even when pixels change. Wind and moving
	// cover windows affect the stack pass on each interpolated paint.
	f.reuse = f.still.refs > 0 && len(s.Pushers) == 0 && (!s.grid.sways || g.wind[2] == 0)
	f.stats.Slices = len(f.refs)
	g.view[3] = float32(len(f.static.planes))
	f.planes = append(f.static.planes, f.dynamic...)
	f.static.planes = f.planes[:len(f.static.planes)]
	f.sprites(s, c, opt, lag)
}

// A pan by a few pixels changes neither slice geometry nor stack
// orientation. Keep the still prefix in place and append only movers.
// The bins are rebuilt by Regrid, so their identity also invalidates
// changes to the scene without keeping an old scene alive.
type stillBatch struct {
	bins                                   *[]int
	cam                                    Camera
	bottomUp                               bool
	poses, refs, dynamic, objects, shadows int
}

const panMargin = 8

func (b *stillBatch) covers(bins *[]int, c Camera, bottomUp bool, g *globals) bool {
	if b.bins != bins || b.bottomUp != bottomUp || b.cam.Size != c.Size || b.cam.Angle != c.Angle || b.cam.Rise != c.Rise || b.cam.Squash != c.Squash {
		return false
	}
	d := g.project(c.Center.Sub(b.cam.Center)).Sub(c.Shake.Sub(b.cam.Shake))
	return abs(d[0]) <= panMargin && abs(d[1]) <= panMargin
}

func (f *frame) stacks(s *Scene, c Camera, opt Options) {
	if s.grid.count != len(s.Objects) {
		s.Regrid()
	}
	grid := &s.grid
	if !opt.CacheStill || grid.animated || grid.count == len(grid.movers) || len(grid.movers) > 0 && grid.movers[0] != grid.count-len(grid.movers) {
		f.still = stillBatch{}
		if grid.count > 0 {
			f.collect(s, c, opt, 0)
		}
		return
	}
	b := &f.still
	if b.covers(&grid.bins[0], c, opt.BottomUp, &f.globals) {
		f.poses, f.refs, f.dynamic = f.poses[:b.poses], f.refs[:b.refs], f.dynamic[:b.dynamic]
		f.solid = f.solid[:b.shadows]
		f.stats.Objects = b.objects
	} else {
		f.collect(s, c, opt, panMargin)
		f.revision++
		*b = stillBatch{&grid.bins[0], c, opt.BottomUp, len(f.poses), len(f.refs), len(f.dynamic), f.stats.Objects, len(f.solid)}
	}
	rot := V{f.globals.cam[2], f.globals.cam[3]}
	for _, id := range grid.movers {
		f.addObject(s, id, c, opt, rot, 0)
	}
}

func (f *frame) collect(s *Scene, c Camera, opt Options, pad float32) {
	grid := &s.grid
	words := (len(s.Objects) + 63) / 64
	if cap(f.visible) < words {
		f.visible = make([]uint64, words)
	} else {
		f.visible = f.visible[:words]
		clear(f.visible)
	}
	visible := f.visible
	rot := V{f.globals.cam[2], f.globals.cam[3]}
	reach := grid.reach*max(1, c.Rise) + grid.alt + 16 + pad
	w, h := c.Size[0]*.5+reach, (c.Size[1]*.5+reach)/max(.05, c.Squash)
	dx, dy := w*abs(rot[0])+h*abs(rot[1]), w*abs(rot[1])+h*abs(rot[0])
	left, right := cell(c.Center[0]-dx, grid.cols), cell(c.Center[0]+dx, grid.cols)
	top, bottom := cell(c.Center[1]-dy, grid.rows), cell(c.Center[1]+dy, grid.rows)
	for y := top; y <= bottom; y++ {
		for _, bin := range grid.bins[y*grid.cols+left : y*grid.cols+right+1] {
			for _, id := range bin {
				visible[id>>6] |= 1 << (id & 63)
			}
		}
	}
	if pad == 0 {
		for _, id := range grid.movers {
			visible[id>>6] |= 1 << (id & 63)
		}
	}
	for word, mask := range visible {
		for ; mask != 0; mask &= mask - 1 {
			id := word*64 + bits.TrailingZeros64(mask)
			f.addObject(s, id, c, opt, rot, pad)
		}
	}
}

func (f *frame) addObject(s *Scene, id int, c Camera, opt Options, rot V, pad float32) {
	o := &s.Objects[id]
	if o.Moving && opt.Previous != nil {
		if prev, ok := opt.Previous.movers[id]; ok {
			sample := *o
			sample.Pos = between(prev, o.Pos, opt.Alpha)
			o = &sample
		}
	}
	d := o.Model
	q := o.Pos.Sub(c.Center).RotateBy(rot)
	x, y := q[0]+c.Size[0]*.5+c.Shake[0], q[1]*c.Squash+c.Size[1]*.5+c.Shake[1]
	if o.Shadow > 0 && x+o.Shadow >= -pad && x-o.Shadow <= c.Size[0]+pad && y+o.Shadow >= -pad && y-o.Shadow <= c.Size[1]+pad {
		f.shadow(o.Pos, o.Shadow, o.Shadow*c.Squash, 0)
	}
	if d == nil || o.Paint < 0 || o.Paint >= len(d.Paints) {
		return
	}
	sway := o.Sway
	if sway < 0 {
		sway = d.Sway
	}
	r := d.radius + 4
	if sway > 0 {
		r += float32(d.top) * c.Rise
	}
	r *= max(1, o.Scale)
	if o.Bend != (V{}) {
		r += o.Bend.Len()
	}
	tall := float32(d.top)*c.Rise*max(1, o.Scale) + o.Alt + float32(max(0, o.Z))*c.Rise + 8
	low := 3 + o.Alt*.3
	if x+r+low < -pad || x-r > c.Size[0]+pad || y+r+low < -pad || y-r-tall > c.Size[1]+pad {
		return
	}
	f.stats.Objects++
	f.object(o, clamp(sway), f.globals.wind[3]+o.Phase, c, opt)
}

func frameAt(frames [][]layer, t, fps float32) []layer {
	if len(frames) == 1 {
		return frames[0]
	}
	return frames[int(max(0, t*fps+.0001))%len(frames)]
}

func (f *frame) object(o *Object, sway, t float32, c Camera, opt Options) {
	d := o.Model
	paint := &d.Paints[o.Paint]
	body := frameAt(paint.body, t, d.FPS)
	turn := o.Turn + c.Angle
	rot := Axis(turn)
	// Strips are centered on width/2 and height/2. Packed layers store
	// integer origins, so project the remaining half texel with the stack.
	var pivot V
	if d.slices != nil && (d.W|d.H)&1 != 0 {
		pivot = V{-.5 * float32(d.W&1), -.5 * float32(d.H&1)}.RotateBy(rot).Mul(o.size())
		pivot[1] *= c.Squash
	}
	flags := uint32(paint.base&63) | uint32(clamp(o.Flash)*63+.5)<<9
	index := uint32(len(f.poses))
	if o.size() == 1 && o.Alt == 0 && o.Z == 0 && o.Layers == 0 && o.Bend == (V{}) && len(d.Parts) == 0 && len(d.Bob) == 0 && sway == d.Sway && !o.Solid.valid() {
		flags |= uint32(d.LightScale) << 6
		f.poses = append(f.poses, pose{o.Pos, rot, pivot, t, flags})
		r, ok := f.static.ranges[&body[0]]
		if !ok {
			r.base = uint32(len(f.static.planes))
			b := makeStack(o, sway, t, c.Rise)
			f.static.planes = b.emit(f.static.planes, body, 0, 0, d.Count, opt.BottomUp)
			r.n = uint32(len(f.static.planes)) - r.base
			f.static.ranges[&body[0]] = r
		}
		f.reference(index, r.base, r.n)
		return
	}

	b := makeStack(o, sway, t, c.Rise)
	if o.Bend != (V{}) {
		b.tip = f.globals.project(o.Bend)
	}
	scale := b.scale
	flags |= uint32(max(1, min(3, round(float32(d.LightScale)*scale)))) << 6
	if scale != 1 {
		flags |= 32768
	}
	rot = rot.Mul(scale)
	f.poses = append(f.poses, pose{o.Pos, V{rot[0] / (scale * scale), rot[1] / (scale * scale)}, pivot, t, flags})
	f.extra(index, b, body, 0, 0, o.layers(d.Count), opt.BottomUp)
	for i, p := range d.Parts {
		angle := float64(turn) + float64(d.curve(p.Turn, t, false))
		z := p.Z + int(round(d.curve(p.Lift, t, true)))
		local := V{p.At[0] + d.curve(p.MoveX, t, false) + .5 - float32(d.W/2), p.At[1] + d.curve(p.MoveY, t, false) + .5 - float32(d.H/2)}
		offset := local.RotateBy(rot)
		offset[1] *= c.Squash
		partRot := V{float32(math.Cos(angle)) / scale, float32(math.Sin(angle)) / scale}
		index = uint32(len(f.poses))
		f.poses = append(f.poses, pose{o.Pos, partRot, offset, t, flags})
		f.extra(index, b, frameAt(paint.pieces[i], t, p.FPS), i+1, z, o.layers(z+p.Count), opt.BottomUp)
	}
}

func (f *frame) reference(id, base, count uint32) {
	start := len(f.refs)
	f.refs = slices.Grow(f.refs, int(count))[:start+int(count)]
	for i := range f.refs[start:] {
		f.refs[start+i] = pair{id, base + uint32(i)}
	}
}

// The high bit selects geometry made just for this frame. Its base in
// the final buffer is known only after all new templates have been built.
func (f *frame) extra(id uint32, b stack, body []layer, part, z, end int, bottomUp bool) {
	start := len(f.dynamic)
	f.dynamic = b.emit(f.dynamic, body, part, z, end, bottomUp)
	f.reference(id, 1<<31|uint32(start), uint32(len(f.dynamic)-start))
}

type stack struct {
	tip                                        V
	top                                        int
	d                                          *Model
	scale, rise, alt, raise, span, sway, slide float32
	trodden                                    bool
}

func makeStack(o *Object, sway, t, rise float32) stack {
	scale, d := o.size(), o.Model
	alt := round(o.Alt + float32(max(0, o.Z))*rise)
	top := o.layers(d.top)
	return stack{d: d, scale: scale, rise: rise, alt: alt, top: top,
		raise: alt + round(d.curve(d.Bob, t, false)), span: max(1, float32(top-1)*rise*scale),
		sway: sway, slide: round(3*scale) + round(alt*.3), trodden: sway > 0 && d.Sway > .5 && !o.Solid.valid() && !d.Solid.valid()}
}

// A low camera or a magnified object may need more than one layer per
// slice. Repeating by screen height closes the gaps without stretching
// the texture vertically.
func (b stack) emit(dst []plane, body []layer, part, start, end int, bottomUp bool) []plane {
	// Keep every layer when the projected spacing collapses. A top
	// surface may have holes through which lower slices remain visible.
	spacing := b.rise * b.scale
	stretch := spacing > 1
	layers := end
	if stretch {
		layers = int(math.Ceil(float64(float32(end) * spacing)))
	}
	altSlices := int(round(b.alt / max(b.rise, .25)))
	for n := range layers {
		l := n
		if !bottomUp {
			l = layers - 1 - n
		}
		z, up, height := l, float32(l)*spacing, l+1+altSlices
		if stretch {
			z, up, height = int(float32(l)/spacing), float32(l), l+1+int(b.alt)
		}
		if z < start || z >= end || z-start >= len(body) {
			continue
		}
		sl := body[z-start]
		if sl.w == 0 {
			continue
		}
		lift := round(up) + b.raise
		bend := b.sway * up * up / b.span
		if b.trodden {
			bend = -max(.001, bend)
		}
		depth := (lift+1+float32(z)/256)/1024 + float32(part)/(2048*1024)
		var shift [2]int16
		if b.tip != (V{}) {
			t := float32(z) / float32(max(1, b.top-1))
			shift = [2]int16{int16(round(b.tip[0] * t * t)), int16(round(b.tip[1] * t * t))}
		}
		dst = append(dst, plane{layer: sl, height: int16(height), lift: lift, depth: depth, bend: bend, shift: shift})
	}
	if part == 0 && b.d.slices == nil {
		if sl := body[max(0, min(len(body)-1, b.d.ShadowSlice))]; sl.w > 0 {
			dst = append(dst, plane{layer: sl, shadow: 256, lift: b.slide, depth: .5 / 1024, bend: b.sway * b.span * .25})
		}
	}
	return dst
}
func (f *frame) shadow(pos V, rx, ry, lift float32) {
	f.solid = append(f.solid, flat{pos: pos, lift: lift, scale: 1, misc: [4]int16{int16(max(1, round(rx))), int16(max(1, round(ry))), 0, 4}, tint: Tint{0, 0, 0, 255}})
}

func (f *frame) sprites(s *Scene, c Camera, opt Options, lag float32) {
	rot := V{f.globals.cam[2], f.globals.cam[3]}
	inView := func(sheet *Sheet, p V, h, scale float32) bool {
		if sheet == nil {
			return false
		}
		r := float32(sheet.FrameW+sheet.FrameH)*abs(scale) + 4
		d := p.Sub(c.Center).RotateBy(rot)
		x, y := d[0]+c.Size[0]*.5+c.Shake[0], d[1]*c.Squash+c.Size[1]*.5+c.Shake[1]
		return x+r >= 0 && x-r <= c.Size[0] && y+r >= 0 && y-r-h <= c.Size[1]
	}
	for i := range s.Sprites {
		sp := s.Sprites[i]
		if prev := opt.Previous; prev != nil && i < len(prev.sprites) {
			sp.Pos = between(prev.sprites[i], sp.Pos, opt.Alpha)
			sp.Time -= lag
		}
		sh, a := sp.Sheet, sp.Anim
		if a == nil || !inView(sh, sp.Pos, sp.Alt, sp.Scale) {
			continue
		}
		f.stats.Sprites++
		dir := int(math.Round(float64((sp.Turn+c.Angle)/(2*math.Pi)*float32(a.Dirs)))) % a.Dirs
		if dir < 0 {
			dir += a.Dirs
		}
		alt := round(max(0, sp.Alt))
		item := sh.cell(sp.Pos, alt, sp.Scale, sp.Spin, sp.Flash, a.Row+dir, a.frame(sp.Time), sp.Tint)
		item.misc[2] = int16(sh.Height + alt + 1)
		if sh.Additive || sh.Glow {
			f.fx = append(f.fx, item)
			continue
		}
		item.bias = 0
		item.tint[3] = 255
		f.solid = append(f.solid, item)
		if sh.shadow > 0 {
			rx := max(1, sh.shadow*sp.Scale*max(.5, 1-alt/200))
			f.shadow(sp.Pos, rx, rx*c.Squash*.8, 4+round(alt*.3))
		}
	}
	for i := range s.Effects.Particles {
		p, size := s.Effects.Particles[i].Sample(lag)
		if !inView(p.Image, p.Pos, p.Height, size) {
			continue
		}
		f.stats.Particles++
		a := p.Image.first
		cell := min(int((p.Age/p.Life)*float32(a.Frames)), a.Frames-1)
		if a.Loop {
			cell = a.frame(p.Age)
		}
		f.fx = append(f.fx, p.Image.cell(p.Pos, round(p.Height), size, p.Angle, p.Flash, a.Row, cell, p.Tint))
	}
}
func (s *Sheet) cell(pos V, alt, scale, spin, flash float32, row, col int, tint Tint) flat {
	var flags int16
	if s.Additive {
		flags |= 1
	}
	if s.Glow {
		flags |= 2
	}
	// Hand-built sheets may still refer to an unpacked grid.
	cell := layer{x: uint16(col * s.FrameW), y: uint16(row * s.FrameH), w: uint16(s.FrameW), h: uint16(s.FrameH)}
	if s.columns > 0 {
		if col < 0 || col >= s.columns || row < 0 || row >= len(s.cells)/s.columns {
			return flat{}
		}
		cell = s.cells[row*s.columns+col]
	}
	return flat{
		pos: pos, lift: alt, scale: scale, spin: spin, bias: 6,
		rect: [4]uint16{cell.x, cell.y, cell.w, cell.h},
		cell: [4]uint16{uint16(cell.ox), uint16(cell.oy), uint16(s.FrameW), uint16(s.FrameH)},
		misc: [4]int16{int16(s.Pivot[0]), int16(s.Pivot[1]), 0, flags},
		tint: tint, extra: Tint{byte(clamp(flash)*255 + .5)},
	}
}
