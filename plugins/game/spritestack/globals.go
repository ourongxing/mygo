package spritestack

import "math"

type vec4 = [4]float32
type globals struct {
	view, cam, shake, light, bg, size, wind, wind2 vec4
	pushers                                        [16]vec4
	blink                                          [128]vec4
	mul, add                                       vec4
	lights, colors                                 [maxLights]vec4
	params                                         GroundParams
	weather                                        vec4
}

type sky struct {
	mul, add [3]float32
	dark     float32
}

var (
	night = sky{[3]float32{.34, .42, .66}, [3]float32{3, 5, 18}, 1}
	dawn  = sky{[3]float32{.92, .80, .82}, [3]float32{12, 5, 12}, .45}
	noon  = sky{[3]float32{1, 1, .97}, [3]float32{}, 0}
	dusk  = sky{[3]float32{1.08, .95, .8}, [3]float32{8, 2, 12}, .35}
)

func (s *Scene) sky() (sky, bool) {
	if s.Day < 0 {
		return sky{mul: [3]float32{1, 1, 1}}, false
	}
	t := mod(s.Day, 1)
	a, start := night, float32(.2)
	for _, k := range [...]struct {
		t float32
		b sky
	}{{.27, dawn}, {.38, noon}, {.62, noon}, {.75, dusk}, {.86, night}} {
		if t < k.t {
			f := smooth(clamp((t - start) / (k.t - start)))
			for i := range 3 {
				a.mul[i] = mix(a.mul[i], k.b.mul[i], f)
				a.add[i] = mix(a.add[i], k.b.add[i], f)
			}
			a.dark = mix(a.dark, k.b.dark, f)
			return a, true
		}
		a, start = k.b, k.t
	}
	return night, true
}

func flag(on bool) float32 {
	if on {
		return 1
	}
	return 0
}
func (g *globals) set(a *Assets, s *Scene, c Camera, opt Options) {
	*g = globals{}
	rot := Axis(c.Angle)
	g.view = vec4{c.Size[0], c.Size[1], c.Squash}
	g.cam = vec4{c.Center[0], c.Center[1], rot[0], rot[1]}
	g.shake = vec4{nearest(c.Shake[0]), nearest(c.Shake[1])}
	sun := Axis(315 * float32(math.Pi/180))
	g.light = vec4{sun[1], -sun[0], flag(!opt.NoOutline), flag(!opt.NoLight)}
	bg := a.Background
	g.bg = vec4{float32(bg[0]), float32(bg[1]), float32(bg[2])}
	if s.Ground != nil && (a.Ground.Pixel != nil || a.Ground.Metal != "") {
		g.bg[3] = 1
		g.params = *s.Ground
	}
	g.size = vec4{s.Size[0], s.Size[1]}
	w := s.Wind
	l := max(1e-6, w.Dir.Len())
	g.wind = vec4{w.Dir[0] / l, w.Dir[1] / l, clamp(w.Strength), s.Time}
	n := min(16, len(s.Pushers))
	g.wind2 = vec4{w.Length, w.Speed, float32(n)}
	for i, p := range s.Pushers[:n] {
		g.pushers[i] = vec4{p.Pos[0], p.Pos[1], max(.001, p.Radius), p.Strength}
	}
	for i, b := range a.blinks {
		g.blink[2*i] = vec4{float32(b.Off[0]), float32(b.Off[1]), float32(b.Off[2]), b.On}
		g.blink[2*i+1] = vec4{b.Period, b.Phase}
	}
	grade, ok := s.sky()
	g.mul = vec4{grade.mul[0], grade.mul[1], grade.mul[2], flag(ok)}
	g.add = vec4{grade.add[0], grade.add[1], grade.add[2]}
	if grade.dark > 0 && !opt.NoLight {
		g.chooseLights(s.Lights, c.Center, grade.dark)
	}
	pattern := float32(0)
	switch s.Pattern {
	case Fine:
		pattern = 4
	case Coarse:
		pattern = 2
	}
	g.weather = vec4{clamp(s.Weather.Rain), clamp(s.Weather.Fog), pattern, max(2, min(16, s.Steps))}
}

func (g *globals) chooseLights(list []Light, center V, dark float32) {
	var indices [maxLights]int
	n := closestLights(list, center, &indices)
	j := 0
	for _, i := range indices[:n] {
		l := list[i]
		// Only lights near a visible ground point can contribute. Allow
		// for rounding at the screen and world pixel boundaries. Keep
		// lights below the view for objects rooted below its lower edge.
		p := g.screen(l.Pos)
		r := max(l.Radius, 1)
		pad := r + 2
		if p[0] < -pad || p[0] > g.view[0]+pad || p[1] < -pad*max(1, g.view[2]) {
			continue
		}
		g.lights[j] = vec4{l.Pos[0], l.Pos[1], r, clamp(l.Strength * dark)}
		g.colors[j] = vec4{l.Color[0], l.Color[1], l.Color[2]}
		j++
	}
	g.add[3] = float32(j)
}

func (g *globals) project(v V) V {
	return V{v[0]*g.cam[2] - v[1]*g.cam[3], (v[0]*g.cam[3] + v[1]*g.cam[2]) * g.view[2]}
}
func (g *globals) screen(p V) V {
	v := g.project(p.Sub(V{g.cam[0], g.cam[1]}))
	return V{round(v[0]+g.view[0]*.5) + g.shake[0], round(v[1]+g.view[1]*.5) + g.shake[1]}
}
