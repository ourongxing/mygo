package main

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"

	"github.com/egoist/mygo/plugins/game/spritestack"
)

const sea = 896
const (
	ink   = 0x203347
	red   = 0xe65136
	wine  = 0x973445
	ivory = 0xffedc4
	gold  = 0xffbd42
)

func rgb(c int) color.RGBA { return color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 255} }

// The top of the atlas is the ocean floor. Each strip below it is one
// model, from its foot on the left to its highest slice on the right.
func (g *island) art() {
	a := image.NewRGBA(image.Rect(0, 0, 2048, sea+160))
	rng := rand.New(rand.NewPCG(17, 23))
	for y := -sea / 2; y < sea/2; y++ {
		for x := -sea / 2; x < sea/2; x++ {
			u, v := float64(x), float64(y)
			d := math.Hypot(u, v*1.24) + 5*math.Sin(v*.13) + 4*math.Sin(u*.16+v*.08) + 2*math.Cos(u*.31-v*.14)
			c := 0x196580
			switch {
			case d < 101:
				c = 0x85b951
				if math.Sin(u*.13)+math.Sin(v*.17) > 0.6 {
					c = 0x9cca58
				}
				if rng.IntN(14) == 0 {
					c = 0xbad960
				}
				if rng.IntN(100) == 0 {
					c = ivory
				}
				if (y >= 0 && math.Abs(u-10*math.Sin(v*.08)) < 6) || (x > 0 && x < 48 && math.Abs(v-5) < 6) {
					c = 0xe9bb70
				}
			case d < 105:
				c = 0x598e46
			case d < 116:
				c = 0xffdf96
			case d < 119:
				c = 0xfff4d0
			case d < 131:
				c = 0x61d4c6
			case d < 134:
				c = 0xc4fff0
			case d < 150:
				c = 0x31b7b5
			case d < 177:
				c = 0x208fa5
			}
			if d > 120 && rng.IntN(230) == 0 {
				for j := range 2 + rng.IntN(7) {
					a.SetRGBA(sea/2+x-j, sea/2+y, rgb(0x91ede0))
				}
			}
			if y >= 80 && y < 139 && abs(x) < 9 {
				c = 0xb66a42
				if y%5 == 0 || abs(x) == 8 {
					c = 0x633940
				} else if y%5 == 1 {
					c = 0xf6b960
				}
			}
			a.SetRGBA(sea/2+x, sea/2+y, rgb(c))
		}
	}
	var objects []spritestack.Object
	row := sea
	model := func(r, n int, paint func(x, y, z int) int) *spritestack.Model {
		start := row
		for z := range n {
			for y := -r; y < r; y++ {
				for x := -r; x < r; x++ {
					if c := paint(x, y, z); c != 0 {
						a.SetRGBA((2*z+1)*r+x, start+r+y, rgb(c))
					}
				}
			}
		}
		row += 2 * r
		return spritestack.Strip(a, image.Rect(0, start, 2*r*n, row))
	}
	place := func(strip *spritestack.Model, r float64) func(int, int) {
		return func(x, y int) {
			objects = append(objects, spritestack.Object{Model: strip, Pos: spritestack.V{float32(x), float32(y)}, Shadow: float32(r)})
		}
	}
	tower := place(model(13, 78, func(x, y, z int) int {
		r := 10 - z/16
		c, shade := ivory, 0xabacaa
		switch {
		case z >= 73:
			r = 1
			c = ink
			shade = ink
		case z >= 65:
			r = 9 - (z - 65)
			c = red
			shade = wine
		case z >= 56:
			r = 6
			c = 0xfffa92
			shade = gold
			if abs(x) < 1 || abs(y) < 1 {
				c = ink
				shade = ink
			}
		case z >= 53:
			r = 12
			c = ink
			shade = ink
		case z < 4:
			r = 12
			c = 0x596377
			shade = ink
		case z/12%2 == 1:
			c = red
			shade = wine
		}
		if x*x+y*y > r*r {
			return 0
		}
		if z < 53 && abs(x) < 2 && y > 0 && z%13 < 5 {
			return ink
		}
		if x-y/2 > 2 {
			return shade
		}
		return c
	}), 13)
	tower(-8, -9)
	house := place(model(17, 29, func(x, y, z int) int {
		if z >= 15 {
			if abs(x) > 16 || abs(y) > 28-z {
				return 0
			}
			if y < 0 || z%4 == 0 {
				return wine
			}
			return red
		}
		if abs(x) > 14 || abs(y) > 10 {
			return 0
		}
		if z < 2 || abs(x) == 14 || abs(x) < 3 && z < 12 {
			return ink
		}
		if abs(x) > 6 && abs(x) < 11 && z > 5 && z < 11 {
			return gold
		}
		return ivory
	}), 17)
	house(40, 0)
	g.firstTree = len(objects)
	for k := range 2 {
		pine := place(model(10, 33+k*10, func(x, y, z int) int {
			if z < 6 {
				if abs(x) < 2 && abs(y) < 2 {
					return 0x633940
				}
				return 0
			}
			h := 33 + k*10 - z
			r := min(h, 2+h/11+h%10/2)
			if x*x+y*y > r*r+rng.IntN(8) {
				return 0
			}
			if h%10 >= 8 {
				return 0x194742
			}
			if x+y/2 > 2 {
				return 0x1d604a
			}
			if k == 0 {
				return 0x409756
			}
			return 0x28785a
		}), 10)
		for i := range 28 {
			t := float64(i)*2.4 + float64(k)*0.47
			r := float64(59 + rng.IntN(32))
			x, y := int(r*math.Cos(t)), int(r*.78*math.Sin(t))
			if y > 0 && x > -33 && x < 65 || abs(x-40) < 26 && abs(y) < 20 {
				continue
			}
			pine(x, y)
		}
	}
	g.endTree = len(objects)
	rock := place(model(6, 6, func(x, y, z int) int {
		if x*x+2*y*y+z*z > 29 {
			return 0
		}
		if z > 3 {
			return 0xb0b4ad
		}
		if x > 0 {
			return 0x495665
		}
		return 0x728995
	}), 6)
	for _, p := range [][2]int{{-63, 42}, {-53, 48}, {19, 58}, {79, -4}, {-74, -23}, {14, -62}} {
		rock(p[0], p[1])
	}
	post := place(model(2, 7, func(x, y, z int) int {
		if z == 6 {
			return ivory
		}
		return ink
	}), 2)
	for y := 91; y < 140; y += 15 {
		post(-8, y)
		post(8, y)
	}
	// Two walking poses share the same coat and cap.
	for frame := range g.keeper {
		g.keeper[frame] = model(5, 16, func(x, y, z int) int {
			switch {
			case z < 5:
				if abs(x) == 1 && abs(y-(1-frame*2)*x) <= 1 {
					return ink
				}
			case z < 10:
				if x == 3 && abs(y) < 2 {
					return gold
				}
				if abs(x) < 3 && abs(y) < 2 {
					return 0x214476
				}
			case z < 13:
				if abs(x) < 3 && abs(y) < 3 {
					return ivory
				}
			case x*x+y*y <= 9:
				return red
			}
			return 0
		})

	}
	ground := spritestack.Strip(a, image.Rect(0, 0, sea, sea))
	g.scene = spritestack.NewCanvas(a)
	g.scene.Floor = ground
	g.scene.Objects = append(objects, spritestack.Object{Model: g.keeper[0], Shadow: 4})
}

func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}
