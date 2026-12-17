package main

import (
	"fmt"
	"math"
	"slices"

	"github.com/egoist/mygo/plugins/game/particles"
	"github.com/egoist/mygo/plugins/game/spatial"
	"github.com/egoist/mygo/plugins/game/spritestack"
)

// The path and stream below are also used by the ground shader. Keep the
// order of the random draws stable so seed 7 reproduces levels/field.json.
const (
	fieldSize          = 2400
	border             = 96
	bareGround float32 = .63
	patch              = 16
	patches            = fieldSize / patch
)

type fieldPlan struct {
	meadow               *Meadow
	scene                *spritestack.Scene
	art                  *spritestack.Assets
	rng                  particles.Seed
	gate                 vec
	trees, rocks, plumes []vec
	tufts                [patches * patches]byte
}

func plant(a *spritestack.Assets, seed particles.Seed) (*Level, error) {
	for _, name := range []string{"grass", "pampas", "maple", "pine", "rock", "lantern", "torii", "shrine", "fence", "banner"} {
		if a.Model(name) == nil {
			return nil, fmt.Errorf("planting the field requires %q in the exported objects", name)
		}
	}
	s := spritestack.NewScene(vec{fieldSize, fieldSize})
	s.Wind = spritestack.Wind{Dir: vec{1, .3}, Strength: .55, Length: 340, Speed: 130}
	s.Day, s.DaySecs = .74, 360
	meadow := &Meadow{Yard: vec{1200, 760}, Radius: 160, Swing: 150, Period: 1250, Half: 13,
		Stream: &Stream{Y: 1452, Swing: 34, Period: 760, Half: 13}}
	b := fieldPlan{scene: s, meadow: meadow, art: a, rng: max(1, seed), gate: meadow.Yard.Add(vec{0, meadow.Radius + 120})}
	s.Objects = make([]spritestack.Object, 0, 35000)
	b.shrine()
	b.grove()
	b.wood()
	b.stones()
	b.pampas()
	b.grass()
	// Remove anything in the water after planting, without changing
	// subsequent draws from the generator.
	s.Objects = slices.DeleteFunc(s.Objects, func(o spritestack.Object) bool {
		switch o.Model.Of {
		case "pine", "maple":
			return meadow.Stream.Off(o.Pos) <= 12
		case "rock", "pampas":
			return meadow.Stream.Off(o.Pos) <= 5
		}
		return false
	})
	for _, o := range s.Objects {
		switch o.Model.Of {
		case "lantern":
			colour := [3]float32{1, .8, .5}
			if o.Paint == 1 {
				colour = [3]float32{1, .95, .72}
			}
			s.Lights = append(s.Lights, spritestack.Light{Pos: o.Pos, Radius: 74, Strength: .95, Color: colour})
		case "shrine":
			s.Lights = append(s.Lights, spritestack.Light{Pos: o.Pos.Add(vec{0, 44}), Radius: 96, Strength: .9, Color: [3]float32{1, .82, .55}})
		}
	}
	return b.level(), nil
}

func (b *fieldPlan) add(name string, paint int, pos vec, turn, size float32) *spritestack.Object {
	d := b.art.Sized(b.art.Model(name), size)
	o := spritestack.Place(d, pos)
	o.Turn, o.Paint = turn, paint%len(d.Paints)
	b.scene.Objects = append(b.scene.Objects, o)
	return &b.scene.Objects[len(b.scene.Objects)-1]
}
func (b *fieldPlan) rand(span float32) float32 { return float32(b.rng.Float() * span) }
func (b *fieldPlan) angle() float32            { return b.rand(2) * math.Pi }
func (b *fieldPlan) point(margin float32) vec {
	span := fieldSize - margin*2
	return vec{margin + b.rand(span), margin + b.rand(span)}
}
func nearby(points []vec, at vec, r float32) bool {
	for _, p := range points {
		if p.Sub(at).Len() < r {
			return true
		}
	}
	return false
}

func (b *fieldPlan) shrine() {
	m := b.meadow
	y := m.Yard
	b.add("shrine", 0, y.Add(vec{0, -84}), 0, 2)
	b.add("torii", 0, b.gate, 0, 2)
	for _, d := range []vec{{-52, -30}, {52, -30}, {-64, 142}, {64, 142}} {
		b.add("lantern", 0, y.Add(d), 0, 1.5)
	}
	for _, x := range []float32{-34, 34} {
		b.add("lantern", 1, b.gate.Add(vec{x, 70}), 0, 1.5)
	}
	for _, x := range []float32{-62, 62} {
		b.add("banner", 0, b.gate.Add(vec{x, 8}), 0, 1.5).Sway = .3
	}
	for _, x := range []float32{-84, 84} {
		b.add("banner", 1, y.Add(vec{x, -96}), 0, 1.5).Sway = .3
	}
	ring := m.Radius + 9
	arc := float32(2*float32(math.Pi) - .9)
	n := int(arc * ring / 48)
	for i := range n {
		a := .45 + (float32(i)+.5)*arc/float32(n)
		u := spritestack.Axis(a)
		pos := y.Add(vec{-u[1], u[0]}.Mul(ring))
		b.add("fence", 0, pos, float32(math.Atan2(float64(-u[1]), float64(-u[0]))), 1.5)
	}
}

func (b *fieldPlan) tree(id string, paint int, p vec) {
	b.trees = append(b.trees, p)
	size := 1.7 + b.rand(.6)
	sway := .07 + b.rand(.04)
	b.add(id, paint, p, b.angle(), size).Sway = sway
}
func (b *fieldPlan) grove() {
	m := b.meadow
	for k := range 7 {
		a := float32(math.Pi*(.46+float32(float32(k)*.18))) + b.rand(.1)
		axis := spritestack.Axis(a)
		r := m.Radius + 61
		d := vec{-float32(axis[1] * (r + b.rand(30))), float32(axis[0] * (r + b.rand(30)))}
		b.tree("maple", [...]int{0, 1, 0}[k%3], m.Yard.Add(d))
	}
	for tries := 0; len(b.trees) < 64 && tries < 4000; tries++ {
		p := b.point(60)
		k := spritestack.Noise(p, 420)
		if m.OffPath(p) < 60 || p.Sub(b.gate).Len() < 150 || nearby(b.trees, p, 84) || k > .42 && k < .52 {
			continue
		}
		if k >= .52 {
			b.tree("maple", [...]int{0, 0, 1, 0, 1, 2}[b.rng.Below(6)], p)
		} else {
			b.tree("pine", [...]int{0, 0, 1}[b.rng.Below(3)], p)
		}
	}
}
func (b *fieldPlan) wood() {
	south := float32(fieldSize - border)
	exit := b.meadow.PathX(south)
	for side := range 4 {
		for row := range 2 {
			for i := range (fieldSize - 40) / 34 {
				along := 20 + float32((float32(i)+float32(row)*.5+b.rand(.5))*34)
				depth := float32(20+row*38) + b.rand(24)
				at := [...]vec{{along, depth}, {along, fieldSize - depth}, {depth, along}, {fieldSize - depth, along}}[side]
				kind, paint := b.rng.Float(), b.rng.Below(3)
				if side == 1 && abs(at[0]-exit) < 56 || nearby(b.trees, at, 26) {
					continue
				}
				if kind < .75 {
					b.tree("pine", [...]int{0, 0, 1}[paint], at)
				} else {
					b.tree("maple", 2, at)
				}
			}
		}
	}
	for i := -1; i <= 1; i++ {
		b.add("fence", 0, vec{exit + float32(i*48), south + 10}, 0, 1.5)
	}
}
func (b *fieldPlan) stones() {
	for tries := 0; len(b.rocks) < 70 && tries < 4000; tries++ {
		at := b.point(30)
		if b.meadow.OffPath(at) < 16 || nearby(b.trees, at, 20) || Bare(at) < bareGround-.04 && b.rng.Float() < .75 {
			continue
		}
		b.rocks = append(b.rocks, at)
		var scale float32
		if b.rng.Float() < .2 {
			scale = 1.8 + b.rand(.7)
		} else {
			scale = .9 + b.rand(.6)
		}
		b.add("rock", [...]int{0, 0, 1, 2}[b.rng.Below(4)], at, b.angle(), scale)
	}
}
func (b *fieldPlan) pampas() {
	m := b.meadow
	for tries := 0; len(b.plumes) < 70 && tries < 4000; tries++ {
		p := b.point(40)
		if len(b.plumes)%4 == 0 && p[1] > m.Yard[1]+200 {
			off := 28 + b.rand(22)
			if b.rng.Float() < .5 {
				off = -off
			}
			p[0] = m.PathX(p[1]) + off
		}
		if m.OffPath(p) < 22 || Bare(p) > bareGround-.02 {
			continue
		}
		b.plumes = append(b.plumes, p)
		paint := [...]int{0, 0, 0, 1, 2}[b.rng.Below(5)]
		for range 4 + b.rng.Below(7) {
			u := spritestack.Axis(b.angle())
			r := float32(math.Sqrt(float64(b.rng.Float()))) * 17
			at := p.Add(u.Mul(r))
			if m.OffPath(at) > 8 {
				b.add("pampas", paint, at, b.angle(), 1.25+b.rand(.55)).Sway = .6
			}
		}
	}
}
func slope(lo, hi, value float32) float32 {
	t := clamp((value - lo) / (hi - lo))
	return t * t * (3 - 2*t)
}

func (b *fieldPlan) grass() {
	const spacing = 8
	m := b.meadow
	for j := range fieldSize / spacing {
		for i := range fieldSize / spacing {
			at := vec{(float32(i) + .1 + b.rand(.8)) * spacing, (float32(j) + .1 + b.rand(.8)) * spacing}
			luck, pick, turn, size := b.rng.Float(), b.rng.Float(), b.rng.Float(), b.rng.Float()
			bare, off := Bare(at), m.OffPath(at)
			if off < 5+luck*5 || bare > bareGround-.025+luck*.03 || m.Stream.Off(at) < 3+luck*4 {
				continue
			}
			drift := spritestack.Noise(at.Add(vec{777, 131}), 130)*.7 + spritestack.Noise(at.Add(vec{39, 555}), 37)*.3
			density := (.06 + .86*slope(.36, .60, drift)) * slope(bareGround, bareGround-.10, bare) * (.55 + .45*slope(5, 30, off))
			if luck > density {
				continue
			}
			tone := spritestack.Noise(at.Add(vec{1234, 4321}), 230) + (pick-.5)*.22
			if size > .9 {
				tone += (turn - .5) * .9
			}
			paint := 0
			if tone > .63 {
				paint = 1
			} else if tone < .27 {
				paint = 2
			}
			scale := .9 + .75*slope(.40, .72, drift)*(.5+size*.5) + size*.15
			b.add("grass", paint, at, turn*2*math.Pi, scale)
			b.tufts[int(at[1]/patch)*patches+int(at[0]/patch)]++
		}
	}
}

// Score a 112px square by density and its sparsest corner. The first
// two route markers take the pilot through tall grass, away from trees.
func (b *fieldPlan) deepGrass(player vec) vec {
	deep, best := player.Add(vec{110, -60}), 0
	for j := -16; j <= 0; j++ {
		for i := -16; i <= 16; i++ {
			p := player.Add(vec{float32(i * patch), float32(j*patch - 60)})
			if b.meadow.OffPath(p) <= 70 || nearby(b.trees, p, 120) || nearby(b.rocks, p, 64) || nearby(b.plumes, p, 72) {
				continue
			}
			x, y := int(p[0]/patch), int(p[1]/patch)
			sum, least := 0, 255
			for dy := -3; dy <= 3; dy++ {
				for dx := -3; dx <= 3; dx++ {
					count := int(b.tufts[(y+dy)*patches+x+dx])
					sum += count
					least = min(least, count)
				}
			}
			if score := sum + least*40; score > best {
				best, deep = score, p
			}
		}
	}
	return deep
}

func (b *fieldPlan) level() *Level {
	m, g := b.meadow, b.gate
	y := m.Yard
	path := func(py float32) vec { return vec{m.PathX(py), py} }
	p := path(1560)
	b.scene.Focus = p
	level := extractLevel(b.scene, b.meadow)
	level.Marks["player"] = []vec{p}
	level.Marks["bandit"] = []vec{g.Add(vec{44, 130}), g.Add(vec{-38, 150}), y.Add(vec{-70, 70}), y.Add(vec{76, 40}), y.Add(vec{8, -10}), y.Add(vec{-96, -30}), y.Add(vec{100, -50})}
	deep := b.deepGrass(p)
	toward := deep.Sub(p)
	far := max(1, toward.Len())
	step := vec{toward[0] / far * 24, toward[1] / far * 24}
	level.Marks["route"] = []vec{deep.Sub(step), deep.Add(step), path(1280), path(1160), path(g[1] + 150), g.Add(vec{0, 30}), g.Add(vec{0, -40}), y.Add(vec{0, 60}), y.Add(vec{0, -20})}

	for _, dx := range []float32{-28, 28} {
		level.Walls = append(level.Walls, spatial.Wall{Pos: g.Add(vec{dx, 0}), R: 5, Z: vec{0, 80}})
	}
	const half, thick = fieldSize / 2, 100
	for _, pos := range []float32{border - thick, fieldSize - border + thick} {
		level.Walls = append(level.Walls, spatial.Wall{Pos: vec{half, pos}, Half: vec{half + 2*thick, thick}, Z: vec{0, 1000}})
	}
	for _, pos := range []float32{border - thick, fieldSize - border + thick} {
		level.Walls = append(level.Walls, spatial.Wall{Pos: vec{pos, half}, Half: vec{thick, half}, Z: vec{0, 1000}})
	}
	return level
}
