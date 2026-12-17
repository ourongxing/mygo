package spritestack

import "sync"

// Instead of searching hundreds of neighbouring texels for every output
// pixel, scatter the contribution of just the visible light sources.
type tap struct {
	x, y   int
	weight float32
}

var kernels [4][]tap
var kernelOnce sync.Once

func initKernels() {
	for k := 1; k <= 3; k++ {
		r := k * 4
		for y := -r; y <= r; y++ {
			for x := -r; x <= r; x++ {
				w := 1 - sqrt(float32(x*x+y*y))/(float32(r)+.3)
				if w > 0 && w < 1 {
					kernels[k] = append(kernels[k], tap{x, y, w * w * .085 / float32(k*k)})
				}
			}
		}
	}
}

func (d *software) spreadLight() {
	g := d.g
	if g.light[3] == 0 {
		return
	}
	kernelOnce.Do(initKernels)
	for i, info := range d.info {
		k := info.flags & 3
		c, scale := info.color, float32(1)
		if info.flags&lampFlag == 0 {
			c = d.glow[i]
			if c[0]|c[1]|c[2] == 0 {
				continue
			}
			k, scale = 2, .4
		}
		x, y := i%d.w, i/d.w
		for _, t := range kernels[k] {
			u, v := x+t.x, y+t.y
			if uint(u) >= uint(d.w) || uint(v) >= uint(d.h) {
				continue
			}
			h := &d.halo[v*d.w+u]
			for j := range 3 {
				h[j] += float32(c[j]) * scale * t.weight
			}
		}
	}
}

func (d *software) at(x, y int) surface {
	if uint(x) >= uint(d.w) || uint(y) >= uint(d.h) {
		return surface{}
	}
	return d.info[y*d.w+x]
}
func (d *software) lightObject(x, y int, m surface) rgb {
	f := float32(1)
	if d.g.light[3] != 0 && m.flags&lampFlag == 0 {
		k, h := int(m.flags&3), int(m.height)
		lx, ly := d.g.light[0], d.g.light[1]
		if d.at(x, y-1).height > m.height {
			f = .82 + .3*ly
		}
		if abs(lx) > .2 {
			dx := 2 * k
			if lx < 0 {
				dx = -dx
			}
			near, far := int(d.at(x+dx, y).height), int(d.at(x-dx, y).height)
			if near >= h+2*k {
				f *= 1 - .38*abs(lx)
			} else if near < h-k {
				f *= 1 + .28*abs(lx)
			}
			if far < h-k && near >= h-k {
				f *= 1 - .16*abs(lx)
			}
		}
		if ly < -.2 && int(d.at(x, y-3*k).height) > h+4*k {
			f *= 1 + .3*ly
		}
		if ly > .2 && int(d.at(x, y+3*k).height) > h+k {
			f *= 1 - .3*ly
		}
		f *= .92
		return rgb{min(255, round(float32(m.color[0])*f*.95)), min(255, round(float32(m.color[1])*f)), min(255, round(float32(m.color[2])*f*1.06))}
	}
	return rgb{float32(m.color[0]), float32(m.color[1]), float32(m.color[2])}
}

func (g *globals) worldAt(p V) V {
	dx, dy := p[0]-.5*g.view[0]-g.shake[0], (p[1]-.5*g.view[1]-g.shake[1])/g.view[2]
	return V{floor(g.cam[0] + (dx*g.cam[2] + dy*g.cam[3])), floor(g.cam[1] + (dy*g.cam[2] - dx*g.cam[3]))}
}
func (g *globals) grain(x, y int, ordered bool) float32 {
	if !ordered {
		return Hash(int32(x), int32(y))
	}
	x += int(round(g.shake[2]) - g.shake[0])
	y += int(round(g.shake[3]) - g.shake[1])
	one := ((x^y)&1)*2 + y&1
	if g.weather[2] < 3 {
		return (float32(one) + .5) / 4
	}
	two := (x^y)&2 + (y>>1)&1
	return (float32(one*4+two) + .5) / 16
}
func (c rgb) blend(to rgb, a float32) rgb {
	for j := range c {
		c[j] = mix(c[j], to[j], a)
	}
	return c
}
func (g *globals) grade(c rgb) rgb {
	if g.mul[3] != 0 {
		for j := range c {
			c[j] = c[j]*g.mul[j] + g.add[j]
		}
	}
	return c
}
func (d *software) illuminate(c rgb, p V, speck float32, ordered bool) rgb {
	g := d.g
	var sum rgb
	var share float32
	factor := float32(.6)
	if ordered {
		factor = .8
	}
	for j, l := range g.lights[:int(g.add[3])] {
		dx, dy := p[0]-l[0], p[1]-l[1]
		dd := dx*dx + dy*dy
		if dd >= l[2]*l[2] {
			continue
		}
		t := 1 - sqrt(dd)/l[2]
		v := floor(t*t*l[3]*g.weather[3]+.5+(speck-.5)*factor) / g.weather[3]
		for k := range 3 {
			sum[k] += g.colors[j][k] * v
		}
		share += v
	}
	if share <= 0 {
		return g.grade(c)
	}
	for k := range sum {
		sum[k] = c[k] * (sum[k] / share) * 1.12
	}
	return g.grade(c).blend(sum, min(share, 1))
}

func (g *globals) mist(c rgb, p V, speck float32, lamp bool) rgb {
	t := g.wind[3]
	q := p.Sub(V{g.wind[0], g.wind[1]}.Mul(t * 16))
	n := Noise(q, 110)*.6 + Noise(q.Add(V{t * 9, 0}), 41)*.4
	a := floor(min(g.weather[1]*(.2+1.1*n), .85)*7+speck*.9) / 7
	if lamp {
		a *= .45
	}
	return c.blend(g.grade(rgb{172, 180, 188}), a)
}

func (g *globals) rainAt(c rgb, screen, ground V, object bool) rgb {
	rain, t := g.weather[0], g.wind[3]
	c[0] *= 1 - .18*rain
	c[1] *= 1 - .13*rain
	c[2] *= 1 - .05*rain
	col := int32(floor(screen[0] + screen[1]*.3))
	h := Hash(col, 11)
	fall := (screen[1]-t*(250+150*h))/96 + h*7
	if fall-floor(fall) < (6+6*h)/96 && Hash(col, int32(floor(fall))) < .05+.22*rain {
		return c.blend(rgb{196, 212, 232}, .42)
	}
	if !object {
		beat := int32(floor(t * 9))
		if Hash(int32(floor(ground[0]/3))+beat*131, int32(floor(ground[1]/3))+beat*57) > 1-.012*rain {
			return c.blend(rgb{190, 206, 226}, .5)
		}
	}
	return c
}

func (d *software) shade(top, bottom int) {
	g := d.g
	offset := g.project(V{g.cam[0], g.cam[1]})
	offset = V{floor(offset[0]), floor(offset[1])}
	for y := top; y < bottom; y++ {
		for x := 0; x < d.w; x++ {
			i := y*d.w + x
			m := d.info[i]
			obj, lamp := m.flags&objectFlag != 0, m.flags&lampFlag != 0
			p := V{float32(x) + .5, float32(y) + .5}
			w := g.worldAt(p)
			ordered := g.weather[2] != 0 && !obj
			speck := g.grain(x, y, ordered)
			acc := d.halo[i]
			peak := max(acc[0], acc[1], acc[2])
			var c rgb
			outline := !obj && g.light[2] != 0 && (d.at(x-1, y).flags|d.at(x+1, y).flags|d.at(x, y-1).flags|d.at(x, y+1).flags)&objectFlag != 0
			if obj || outline {
				c = rgb{6, 8, 14}
				if obj {
					c = d.lightObject(x, y, m)
				}
				if !lamp && peak >= 3 {
					for k := range c {
						c[k] = min(255, round(c[k]+acc[k]))
					}
				}
			} else {
				c = rgb{g.bg[0], g.bg[1], g.bg[2]}
				if g.bg[3] != 0 {
					c = d.assets.Ground.Pixel(w, V{g.size[0], g.size[1]}, g.wind[3], &g.params)
				}
				if peak >= 3 {
					a := round(min(170, peak*1.5)) / 255
					if ordered {
						a = floor(a*8+speck) / 8
					}
					for j := range c {
						c[j] = mix(c[j], round(acc[j]/peak*255), a)
					}
				} else if m.flags&shadowFlag != 0 {
					for j := range c {
						c[j] *= 135.0 / 255
					}
				}
			}
			if !lamp && g.mul[3] != 0 {
				if g.add[3] > 0 {
					at := w
					if obj {
						at = g.worldAt(V{p[0], p[1] + float32(m.height)})
					}
					c = d.illuminate(c, at, speck, ordered)
				} else {
					c = g.grade(c)
				}
			}
			if g.weather[1] > 0 {
				c = g.mist(c, w, speck, lamp)
			}
			if g.weather[0] > 0 {
				c = g.rainAt(c, p.Add(offset), w, obj)
			}
			if m.flags>>8 != 0 {
				c = c.blend(rgb{255, 255, 255}, float32(m.flags>>8)/255)
			}
			f := d.fx[i]
			for k := range 3 {
				d.pixels[4*i+k] = unorm(c[k]*(1-float32(f[3])/255) + float32(f[k]))
			}
			d.pixels[4*i+3] = 255
		}
	}
}
