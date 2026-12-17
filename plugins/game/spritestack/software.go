package spritestack

import (
	"errors"
	"math"
	"runtime"
	"sync"

	"github.com/egoist/mygo/internal/scene"
)

func softwareDevice(a *Assets) (device, error) {
	if a.Ground.Metal != "" && a.Ground.Pixel == nil {
		return nil, errors.New("spritestack: missing CPU ground shader")
	}
	return &software{assets: a}, nil
}

const (
	lampFlag   = 4
	shadowFlag = 8
	objectFlag = 16
)

type surface struct {
	color         Tint
	height, flags uint16
}
type rgb [3]float32

type software struct {
	cache        stampCache
	assets       *Assets
	w, h         int
	g            *globals
	pixels       []byte
	info         []surface
	depth, cover []float32
	fx, glow     []Tint
	halo         []rgb
	objects      []rasterObject
}

func (*software) name() string            { return "software" }
func (d *software) close()                { *d = software{} }
func (d *software) read(dst []byte) error { copy(dst, d.pixels); return nil }

func (d *software) draw(f *frame, w, h int, _ bool) (scene.GPUSource, error) {
	n := w * h
	if n > 1<<25 {
		return nil, errors.New("spritestack: software render target too large")
	}
	if d.w != w || d.h != h {
		d.w, d.h = w, h
		d.pixels = make([]byte, n*4)
		d.info = make([]surface, n)
		d.depth = make([]float32, n)
		d.cover = make([]float32, n)
		d.fx, d.glow = make([]Tint, n), make([]Tint, n)
		d.halo = make([]rgb, n)
	} else {
		clear(d.info)
		clear(d.depth)
		clear(d.cover)
		clear(d.fx)
		clear(d.glow)
		clear(d.halo)
	}
	d.g = &f.globals
	d.coverWindows()
	d.batches(f)
	d.prepareStamps(f)
	d.rows(func(top, bottom int) {
		for i := range d.objects {
			o := &d.objects[i]
			if o.bottom <= top || o.top >= bottom {
				continue
			}
			for i := o.start; i < o.end; i++ {
				d.layer(o, &f.planes[i], i-o.start, top, bottom)
			}
		}
		for i := range f.solid {
			d.sprite(&f.solid[i], top, bottom, false)
		}
		for i := range f.fx {
			d.sprite(&f.fx[i], top, bottom, true)
		}
	})
	d.spreadLight()
	d.rows(d.shade)
	for i := range f.quads {
		d.quad(&f.quads[i])
	}
	return nil, nil
}

// Split the output by rows. No pixel has two writers, including equal
// depth samples and partially transparent sprites. Lighting needs the
// neighbouring rows, so it runs only after all depth writes finish.
func (d *software) rows(fn func(top, bottom int)) {
	workers := min(runtime.GOMAXPROCS(0), max(1, d.h/24))
	if workers == 1 {
		fn(0, d.h)
		return
	}
	var wg sync.WaitGroup
	for i := 1; i < workers; i++ {
		wg.Go(func() { fn(i*d.h/workers, (i+1)*d.h/workers) })
	}
	fn(0, d.h/workers)
	wg.Wait()
}

func (d *software) coverWindows() {
	for _, a := range d.g.pushers[:int(d.g.wind2[2])] {
		foot := d.g.screen(V{a[0], a[1]})
		x0, y0 := int(foot[0]), int(foot[1])-15
		for y := max(0, y0-20); y < min(d.h, y0+20); y++ {
			for x := max(0, x0-11); x < min(d.w, x0+11); x++ {
				q := V{(float32(x-x0) + .5) / 11, (float32(y-y0) + .5) / 20}
				r := q.Dot(q)
				if r >= 1 || (x+y)%2 == 0 && (r > .55 || y%2 == 0) {
					continue
				}
				px := &d.cover[y*d.w+x]
				threshold := max(3, foot[1]-float32(y)-.5+3)
				if *px == 0 || threshold < *px {
					*px = threshold
				}
			}
		}
	}
}

type rasterObject struct {
	stamp                   *stamp
	center, rot, quad, lean V
	press, tread, time      float32
	flags                   uint32
	start, end, top, bottom int
	self                    bool
}

func (d *software) batches(f *frame) {
	g := d.g
	// Objects outside the next view should release their sampled pixels.
	old := d.objects
	d.objects = d.objects[:0]
	for i := 0; i < len(f.refs); {
		ref := f.refs[i]
		from := i
		for i < len(f.refs) && f.refs[i].pose == ref.pose {
			i++
		}
		start := int(ref.plane & 0x7fffffff)
		if ref.plane>>31 != 0 {
			start += len(f.static.planes)
		}
		p := &f.poses[ref.pose]
		o := rasterObject{center: g.screen(p.pos).Add(p.offset), rot: p.rot, quad: p.rot, flags: p.flags, time: p.time, start: start, end: start + i - from}
		if p.flags&32768 != 0 {
			o.quad = p.rot.Mul(1 / p.rot.Dot(p.rot))
		}
		var span, up, down float32
		for j := o.start; j < o.end; j++ {
			l := &f.planes[j]
			x := max(-int(l.ox), int(l.ox)+int(l.w))
			y := max(-int(l.oy), int(l.oy)+int(l.h))
			span = max(span, float32(x)*abs(o.quad[1])+float32(y)*abs(o.quad[0])+abs(l.bend))
			if l.shadow != 0 {
				down = max(down, l.lift)
			} else {
				lift := l.lift - float32(l.shift[1])
				up = max(up, lift)
				down = max(down, -lift+abs(l.bend)*.5)
			}
		}
		o.top = int(o.center[1]-up-span*g.view[2]) - 2
		o.bottom = int(o.center[1]+down+span*g.view[2]) + 3
		if o.bottom <= 0 || o.top >= d.h {
			continue
		}
		o.wind(p.pos, g)
		d.objects = append(d.objects, o)
	}
	clear(old[min(len(old), len(d.objects)):])
}

func (o *rasterObject) wind(at V, g *globals) {
	dir := V{g.wind[0], g.wind[1]}
	t := g.wind[3]
	u := (at.Dot(dir) - t*g.wind2[1]) / max(g.wind2[0], 1)
	v := at.Dot(V{-dir[1], dir[0]}) / max(g.wind2[0], 1)
	gust := .5 + .3*sin(6.2832*(u+.12*sin(3.7*v))) + .2*sin(6.2832*(2.3*u+.6*v)+1.7)
	flutter := .1 * sin(t*5.3+at.Dot(V{.37, .61}))
	lean := dir.Mul(g.wind[2]).Mul(gust + flutter)
	for _, a := range g.pushers[:int(g.wind2[2])] {
		delta := at.Sub(V{a[0], a[1]})
		dist := delta.Len()
		if dist < 2 {
			o.self = true
		}
		if dist < a[2] {
			near := 1 - dist/a[2]
			press := near * near * a[3]
			lean = lean.Add(delta.Mul(press / max(dist, .001)))
			o.press += press
			o.tread = max(o.tread, min(near*2, 1)*min(a[3], 1))
		}
	}
	o.lean = g.project(lean.Mul(1 / max(1, lean.Len())))
	o.press = min(1, o.press)
}

// Trim the transformed cell to the worker's band. The inverse sampling
// below rejects the empty corners of a rotated bounding box.
func (d *software) bounds(c, rotation V, ox, oy, w, h, squash float32, top, bottom int) (x0, y0, x1, y1 int) {
	hw, hh := w*.5, h*.5
	x := c[0] + (ox+hw)*rotation[0] - (oy+hh)*rotation[1]
	y := c[1] + ((ox+hw)*rotation[1]+(oy+hh)*rotation[0])*squash
	dx, dy := abs(rotation[0]), abs(rotation[1])
	rx, ry := hw*dx+hh*dy, (hw*dy+hh*dx)*squash
	return max(0, int(x-rx)), max(top, int(y-ry)), min(d.w, int(x+rx)+1), min(bottom, int(y+ry)+1)
}
func unorm(v float32) byte { return byte(math.RoundToEven(float64(max(0, min(255, v))))) }

// texel applies the inverse rotation about a slice's pivot. Both raster
// paths sample at pixel centers and use the same half-open bounds.
func (l *plane) texel(dx, dy, cs, sn float32) (int, int, bool) {
	u := int(floor(dx*cs+dy*sn)) - int(l.ox)
	v := int(floor(-dx*sn+dy*cs)) - int(l.oy)
	return u, v, uint(u) < uint(l.w) && uint(v) < uint(l.h)
}

func (d *software) layer(o *rasterObject, l *plane, n int, top, bottom int) {
	if l.depth < 0 || l.depth > 1 || l.bend < 0 && l.lift*o.tread > 3 {
		return
	}
	c := o.center.Add(V{float32(l.shift[0]), float32(l.shift[1])})
	if l.shadow != 0 {
		c[0] += l.lift
		c[1] += l.lift
	} else {
		c[1] -= l.lift
	}
	if l.bend != 0 {
		bend := abs(l.bend)
		c[0] += round(o.lean[0] * bend)
		c[1] += round(o.lean[1] * bend)
		if l.bend > 0 && l.shadow == 0 {
			c[1] += round(o.press * bend * .5)
		}
	}
	testCover := !o.self && l.lift > 3 && l.shadow == 0 && l.bend >= 0
	flags := uint16(objectFlag | ((o.flags >> 6) & 3) | (((o.flags>>9)&63)*255/63)<<8)
	if o.stamp != nil && o.stamp.ends != nil {
		d.stampLayer(o, l, n, c, top, bottom, testCover, flags)
		return
	}
	g := d.g
	squash := g.view[2]
	x0, y0, x1, y1 := d.bounds(c, o.quad, float32(l.ox), float32(l.oy), float32(l.w), float32(l.h), squash, top, bottom)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	atlas := d.assets.Atlas
	origin := int(l.y)*atlas.Stride + int(l.x)*4
	cs, sn := o.rot[0], o.rot[1]
	for y := y0; y < y1; y++ {
		dy := (float32(y) + .5 - c[1]) / squash
		row := y * d.w
		for x := x0; x < x1; x++ {
			i := row + x
			if d.depth[i] > l.depth {
				continue
			}
			dx := float32(x) + .5 - c[0]
			u, v, ok := l.texel(dx, dy, cs, sn)
			if !ok {
				continue
			}
			j := origin + v*atlas.Stride + u*4
			tex := Tint(atlas.Pix[j : j+4])
			code := tex[3]
			if code == 0 || testCover && d.cover[i] > 0 && l.lift > d.cover[i] {
				continue
			}
			info := flags
			if code != 255 && l.shadow == 0 {
				on := (code - 2) & 1
				if n := (code - 2) >> 1; n != 0 {
					j := 2 * int((o.flags&63)+uint32(n)-1)
					blink, clock := g.blink[j], g.blink[j+1]
					t := o.time/clock[0] + clock[1]
					if t-floor(t) >= blink[3] {
						for k := range 3 {
							tex[k] = byte(blink[k])
						}
						on = 0
					}
				}
				info |= uint16(on) * lampFlag
			}
			d.writeSurface(i, l, o, info, tex)
		}
	}
}

// Keep the cached and uncached paths consistent for shadows and crushed grass.
func (d *software) writeSurface(i int, l *plane, o *rasterObject, flags uint16, tex Tint) {
	d.depth[i] = l.depth
	if l.shadow != 0 {
		d.info[i] = surface{flags: shadowFlag}
		return
	}
	if l.bend < 0 && o.tread > 0 {
		for k := range 3 {
			tex[k] = unorm(float32(tex[k]) * (1 - .55*o.tread))
		}
	}
	d.info[i] = surface{tex, uint16(l.height), flags}
}

func (d *software) sprite(a *flat, top, bottom int, effect bool) {
	c := d.g.screen(a.pos)
	ox, oy := float32(a.misc[0]), float32(a.misc[1])
	if a.misc[3]&4 != 0 {
		c[0] += a.lift
		c[1] += a.lift * .5
		x0, y0, x1, y1 := d.bounds(c, V{1, 0}, -ox, -oy, 2*ox, 2*oy, 1, top, bottom)
		for y := y0; y < y1; y++ {
			dy := (float32(y) + .5 - c[1]) / oy
			for x := x0; x < x1; x++ {
				dx := (float32(x) + .5 - c[0]) / ox
				i := y*d.w + x
				if dx*dx+dy*dy <= 1 && d.depth[i] <= .5/1024 {
					d.depth[i] = .5 / 1024
					d.info[i] = surface{flags: shadowFlag}
				}
			}
		}
		return
	}
	ox -= float32(a.cell[0])
	oy -= float32(a.cell[1])
	if a.scale == 0 || a.rect[2] == 0 || a.rect[3] == 0 {
		return
	}
	c[1] -= round(a.lift)
	rot := Axis(a.spin)
	x0, y0, x1, y1 := d.bounds(c, rot.Mul(a.scale), -ox, -oy, float32(a.rect[2]), float32(a.rect[3]), 1, top, bottom)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	atlas := d.assets.Sprites
	src := int(a.rect[1])*atlas.Stride + int(a.rect[0])*4
	inv := rot.Mul(1 / a.scale)
	for y := y0; y < y1; y++ {
		dy := float32(y) + .5 - c[1]
		z := (max(0, a.lift-dy) + 1 + a.bias) / 1024
		for x := x0; x < x1; x++ {
			i := y*d.w + x
			if d.depth[i] > z {
				continue
			}
			dx := float32(x) + .5 - c[0]
			u := int(floor(ox + dx*inv[0] + dy*inv[1]))
			v := int(floor(oy - dx*inv[1] + dy*inv[0]))
			if uint(u) >= uint(a.rect[2]) || uint(v) >= uint(a.rect[3]) {
				continue
			}
			j := src + v*atlas.Stride + u*4
			p := Tint(atlas.Pix[j : j+4])
			if !effect {
				if p[3] < 128 {
					continue
				}
				for k := range 3 {
					p[k] = unorm(float32(p[k]) * float32(a.tint[k]) / 255)
				}
				d.depth[i] = z
				d.info[i] = surface{p, uint16(a.misc[2]), objectFlag | 1 | uint16(a.extra[0])<<8}
				continue
			}
			alpha := float32(p[3]) * float32(a.tint[3]) / (255 * 255)
			if alpha == 0 {
				continue
			}
			over := alpha
			if a.misc[3]&1 != 0 {
				over = 0
			}
			for k := range 3 {
				value := mix(float32(p[k])*float32(a.tint[k])/255, 255, float32(a.extra[0])/255) * alpha
				d.fx[i][k] = unorm(value + float32(d.fx[i][k])*(1-over))
				if a.misc[3]&2 != 0 {
					d.glow[i][k] = unorm(value + float32(d.glow[i][k]))
				}
			}
			d.fx[i][3] = unorm(255*over + float32(d.fx[i][3])*(1-over))
		}
	}
}

func (d *software) quad(q *Quad) {
	x0, y0, w, h := int(q.Rect[0]), int(q.Rect[1]), int(q.Rect[2]), int(q.Rect[3])
	if w <= 0 || h <= 0 || q.Glyph != 0 && (q.Glyph < 32 || q.Glyph > 126) {
		return
	}
	a := int(q.Color[3])
	for y := max(0, y0); y < min(d.h, y0+h); y++ {
		for x := max(0, x0); x < min(d.w, x0+w); x++ {
			if q.Glyph != 0 && font[int(q.Glyph-32)*5+(x-x0)*5/w]&(1<<((y-y0)*7/h)) == 0 {
				continue
			}
			j := (y*d.w + x) * 4
			for k := range 3 {
				d.pixels[j+k] = byte((int(q.Color[k])*a + int(d.pixels[j+k])*(255-a) + 127) / 255)
			}
		}
	}
}
