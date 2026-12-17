package spritestack

// Small rooted stacks (e.g. grass) often have far more empty texels than
// painted ones. Their rotations and texels stay fixed while wind and actors
// translate individual layers by whole pixels. Save the covered samples
// relative to each layer's center, leaving depth, light and motion live.
// Limit both the retained pixel data and how much work a sudden change
// of view can add to one frame. Large stacks use the regular rasterizer.
const (
	stampBudget    = 16 << 20
	stampsPerFrame = 512
	maxStampPixels = 1024
)

type stampKey struct {
	start, end int
	rot        V
}
type stampPixel struct {
	x, y  int16
	color Tint
}
type stamp struct {
	ends   []uint16
	pixels []stampPixel
	used   uint64
}
type stampCache struct {
	shapes       map[stampKey]*stamp
	angle        V
	squash, rise float32
	bottomUp     bool
	frame        uint64
	bytes        int
	todo         []stampKey
}

func (d *software) prepareStamps(f *frame) {
	s := &d.cache
	angle := V{d.g.cam[2], d.g.cam[3]}
	squash := d.g.view[2]
	if s.angle != angle || s.squash != squash || s.rise != f.static.rise || s.bottomUp != f.static.bottomUp {
		*s = stampCache{angle: angle, squash: squash, rise: f.static.rise, bottomUp: f.static.bottomUp}
		return // Don't build a cache while the camera is turning.
	}
	s.frame++
	if s.shapes == nil {
		s.shapes = make(map[stampKey]*stamp)
	}
	s.todo = s.todo[:0]
	for i := range d.objects {
		o := &d.objects[i]
		if o.end > len(f.static.planes) || o.end-o.start > 64 || o.center[0] != floor(o.center[0]) || o.center[1] != floor(o.center[1]) {
			continue
		}
		key := stampKey{o.start, o.end, o.rot}
		item := s.shapes[key]
		if item == nil {
			if s.bytes >= stampBudget || len(s.todo) >= stampsPerFrame || o.bottom-o.top > 96 {
				continue
			}
			item = &stamp{}
			s.shapes[key] = item
			s.todo = append(s.todo, key)
		}
		item.used = s.frame
		o.stamp = item
	}
	if len(s.todo) > 0 {
		d.rows(func(top, bottom int) {
			for _, k := range s.todo[top*len(s.todo)/d.h : bottom*len(s.todo)/d.h] {
				s.shapes[k].build(d, k, f.static.planes[k.start:k.end])
			}
		})
		for _, k := range s.todo {
			item := s.shapes[k]
			if item.size()+s.bytes > stampBudget {
				// The current batch still owns its pixels until the next draw.
				delete(s.shapes, k)
				continue
			}
			s.bytes += item.size()
		}
	}
	if s.frame%16 == 0 {
		for k, e := range s.shapes {
			if e.used+8 < s.frame {
				delete(s.shapes, k)
				s.bytes -= e.size()
			}
		}
	}
}

// Include an allowance for the map key, slice headers and allocation.
func (s *stamp) size() int { return 128 + 2*cap(s.ends) + 8*cap(s.pixels) }

func (s *stamp) build(d *software, k stampKey, layers []plane) {
	atlas := d.assets.Atlas
	squash := d.g.view[2]
	cs, sn := k.rot[0], k.rot[1]
	var ends [65]uint16
	var pixels [maxStampPixels]stampPixel
	count := 0
	for i, l := range layers {
		ox, oy, w, h := float32(l.ox), float32(l.oy), float32(l.w), float32(l.h)
		ex, ey := max(abs(ox), abs(ox+w)), max(abs(oy), abs(oy+h))
		rx, ry := int(abs(cs)*ex+abs(sn)*ey)+1, int((abs(sn)*ex+abs(cs)*ey)*squash)+1
		if rx > 48 || ry > 48 {
			return
		}
		for y := -ry; y < ry; y++ {
			dy := (float32(y) + .5) / squash
			for x := -rx; x < rx; x++ {
				dx := float32(x) + .5
				u, v, ok := l.texel(dx, dy, cs, sn)
				if !ok {
					continue
				}
				j := (int(l.y)+v)*atlas.Stride + (int(l.x)+u)*4
				tex := Tint(atlas.Pix[j : j+4])
				if tex[3] == 0 {
					continue
				}
				if count >= maxStampPixels || tex[3] != 255 {
					return
				}
				pixels[count] = stampPixel{int16(x), int16(y), tex}
				count++
			}
		}
		ends[i+1] = uint16(count)
	}
	s.ends = append([]uint16(nil), ends[:len(layers)+1]...)
	s.pixels = append([]stampPixel(nil), pixels[:count]...)
}

func (d *software) stampLayer(o *rasterObject, l *plane, n int, c V, top, bottom int, cover bool, flags uint16) {
	s := o.stamp
	cx, cy := int(c[0]), int(c[1])
	for _, px := range s.pixels[s.ends[n]:s.ends[n+1]] {
		x, y := cx+int(px.x), cy+int(px.y)
		if uint(x) >= uint(d.w) || y < top || y >= bottom {
			continue
		}
		i := y*d.w + x
		if d.depth[i] > l.depth || cover && d.cover[i] > 0 && l.lift > d.cover[i] {
			continue
		}
		d.writeSurface(i, l, o, flags, px.color)
	}
}
