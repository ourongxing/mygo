package main

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/egoist/mygo/plugins/game/spritestack"
)

const (
	actorRadius = 5.0
	actorHeight = 29
	cycle       = 8
)

// Draw the hiker in slice coordinates, facing south. The arm opposite
// each foot swings forward. The pack, hat and face follow the torso.
func hiker(atlas *spritestack.Atlas) ([cycle]*spritestack.Model, error) {
	var poses [cycle]*spritestack.Model
	const size = 20
	for frame := range poses {
		sheet := image.NewRGBA(image.Rect(0, 0, size*actorHeight, size))
		phase := float64(frame) * 2 * math.Pi / cycle
		for z := range actorHeight {
			for y := -size / 2; y < size/2; y++ {
				for x := -size / 2; x < size/2; x++ {
					c := hikerPixel(x, y, z, phase)
					if c != 0 {
						sheet.SetRGBA(z*size+size/2+x, size/2+y, color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 255})
					}
				}
			}
		}
		var err error
		poses[frame], err = atlas.Add(sheet, size)
		if err != nil {
			return poses, fmt.Errorf("hiker frame %d: %w", frame, err)
		}
	}
	return poses, nil
}

func hikerPixel(x, y, z int, phase float64) int {
	const (
		boot  = 0x281f32
		hair  = 0x412938
		brass = 0xffcb53
		skin  = 0xffca92
		scarf = 0x35ded2
		hat   = 0xf74a31
	)
	side := 1
	if x < 0 {
		side = -1
	}
	u := x
	if x < 0 {
		u = -x - 1
	}
	step := math.Sin(phase) * float64(side)
	// Boots, flexed knees and dark trousers.
	if z < 9 && u >= 1 && u <= 3 {
		forward := int(math.Round(step * float64(9-z) * .42))
		lift := 0
		if step > 0 && math.Cos(phase) < 0 {
			lift = 1
		}
		if z >= lift && z < lift+3 && y >= forward-1 && y <= forward+2 {
			return boot
		}
		if z >= lift+3 && y >= forward-2 && y <= forward+1 {
			return 0x38496d
		}
	}
	if math.Abs(step) > .85 {
		z--
	}
	if z < 8 {
		return 0
	}
	if z < 18 {
		if y >= -6 && y < -2 && u <= 3 && z >= 10 {
			if z >= 16 {
				return 0x65a7a8
			}
			if z == 14 && u == 0 {
				return brass
			}
			if z == 13 || u == 3 {
				return hair
			}
			return 0x9c4e28
		}
		if u >= 4 && u <= 5 && z >= 9 && z < 17 {
			arm := int(math.Round(-step * float64(17-z) * .4))
			if y >= arm-2 && y <= arm+1 {
				if z < 11 {
					return boot
				}
				return 0xeb7220
			}
		}
		if u <= 3 && y >= -3 && y <= 2 {
			if y >= 0 && u == 2 && z >= 12 && z < 16 {
				return 0x744233
			}
			if y >= 1 && u == 0 && z%3 == 0 {
				return brass
			}
			if z <= 9 || y >= 1 && u == 0 {
				return 0xce521e
			}
			if z == 16 || z == 17 {
				return scarf
			}
			return 0xffa82c
		}
		return 0
	}
	if z < 23 && u < 4 && y >= -4 && y <= 3 {
		if z == 18 {
			return scarf
		}
		if y < 0 || u >= 3 || z >= 22 {
			return hair
		}
		if u == 1 && z == 21 && y == 3 {
			return boot
		}
		return skin
	}
	r2 := x*x + y*y
	if z == 23 && u <= 4 && y >= 1 && y < 6 {
		return 0xa12629
	}
	if z >= 22 && z <= 26 && r2 <= 26-(z-23)*(z-23) {
		if z == 22 {
			return 0xc22630
		}
		if z >= 26 {
			return 0xff8256
		}
		return hat
	}
	if z == 27 && r2 <= 2 {
		return brass
	}
	return 0
}

// The camera follows the actor's feet in walk mode. The chosen pose
// advances with actual distance, so pushing against a wall stops the feet.
func (v *viewer) walk(dx, dy float64) {
	x, y := v.focus[0], v.focus[1]
	u, w := v.space.MoveCircle(x, y, actorRadius, dx, dy)
	// Free pan reaches the edge of the map. Also constrain the actor
	// when a level has no wall there.
	if v.level.World[0] >= 2*actorRadius {
		u = max(actorRadius, min(u, v.level.World[0]-actorRadius))
	}
	if v.level.World[1] >= 2*actorRadius {
		w = max(actorRadius, min(w, v.level.World[1]-actorRadius))
	}
	v.focus = [2]float64{u, w}
	if dx != 0 || dy != 0 {
		v.facing = math.Atan2(-dx, dy)
	}
	moved := math.Hypot(u-x, w-y)
	if moved > 1e-4 && (dx != 0 || dy != 0) {
		v.distance += moved
	} else {
		v.distance = 0
	}
}

// Brush grass aside near the feet. Shortening a view of the model is
// temporary. The original placement keeps every layer.
func (v *viewer) brush(o *spritestack.Object, grass bool, depth float64) {
	if !grass {
		o.Occluder = depth > 0
		return
	}
	dx, dy := float64(o.Pos[0])-v.focus[0], float64(o.Pos[1])-v.focus[1]
	const radius = 26
	dd := dx*dx + dy*dy
	if dd >= radius*radius {
		return
	}
	d := math.Sqrt(dd)
	amount := 1 - d/radius
	lean := amount * amount * 12 / max(d, 1)
	o.Bend[0] += float32(dx * lean)
	o.Bend[1] += float32(dy * lean)
	remaining := int(math.Round(float64(o.Model.Count) * max(0, 1-amount*1.65)))
	o.Layers = min(o.Model.Count, max(2, remaining))
}
