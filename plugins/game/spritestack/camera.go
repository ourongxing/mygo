package spritestack

import (
	"math"

	"github.com/egoist/mygo/plugins/game/spatial"
)

// Camera looks at Center in world pixels. Size is the canvas resolution.
// Angle rotates the world clockwise in radians. Shake shifts the image in
// screen pixels. Squash sets the foreshortening along the screen's Y axis,
// and Rise is the number of screen pixels between consecutive stack layers.
type Camera struct {
	Center, Size, Shake V
	Angle, Squash, Rise float32
}

// NewCamera sets up an orthographic view with a tilt in radians above the horizon.
func NewCamera(width, height int, tilt float64) Camera {
	c := Camera{Size: V{float32(width), float32(height)}}
	c.SetTilt(tilt)
	return c
}

// SetTilt resets Squash and Rise for unit-height layers. Scale Rise afterwards
// for art with a different layer spacing.
func (c *Camera) SetTilt(radians float64) {
	if radians >= math.Pi/2 {
		c.Squash, c.Rise = 1, 0
		return
	}
	sn, cs := math.Sincos(max(.05, radians))
	c.Squash, c.Rise = float32(sn), float32(cs)
}

type projection struct {
	X, Y, OriginX, OriginY float64
	sn, cs, squash, lift   float64
}

func (c Camera) projection() projection {
	sn, cs := math.Sincos(float64(c.Angle))
	return projection{float64(c.Center[0]), float64(c.Center[1]),
		float64(c.Size[0])*.5 + float64(c.Shake[0]), float64(c.Size[1])*.5 + float64(c.Shake[1]),
		sn, cs, float64(c.Squash), float64(c.Rise)}
}

func (p projection) point(x, y, z float64) (float64, float64) {
	x -= p.X
	y -= p.Y
	return p.OriginX + p.cs*x - p.sn*y, p.OriginY + (p.sn*x+p.cs*y)*p.squash - p.lift*z
}

// Project maps a world point at height z to canvas pixels.
func (c Camera) Project(x, y, z float64) (float64, float64) { return c.projection().point(x, y, z) }

// Unproject maps a canvas pixel back to the world plane at height z.
func (c Camera) Unproject(x, y, z float64) (float64, float64) {
	return c.projection().unproject(x, y, z)
}

func (p projection) unproject(x, y, z float64) (float64, float64) {
	u, v := x-p.OriginX, (y-p.OriginY+p.lift*z)/p.squash
	return p.X + p.cs*u + p.sn*v, p.Y + p.cs*v - p.sn*u
}

// Bounds returns the world area that can project onto the canvas
// between the ground and top layers. Query a spatial.Grid containing
// each object's footprint, including any bend, against this rectangle.
func (c Camera) Bounds(top float64) spatial.Bounds {
	p := c.projection()
	right, bottom := float64(c.Size[0]), float64(c.Size[1])+max(top, 0)*p.lift
	x, y := p.unproject(right/2, bottom/2, 0)
	dx := (right*math.Abs(p.cs) + bottom*math.Abs(p.sn)/p.squash) / 2
	dy := (right*math.Abs(p.sn) + bottom*math.Abs(p.cs)/p.squash) / 2
	return spatial.Bounds{MinX: x - dx, MinY: y - dy, MaxX: x + dx, MaxY: y + dy}
}

// Follow keeps the continuous position separate from whole-pixel rendering.
func (c *Camera) Follow(pos V, dt float32) {
	k := 1 - float32(math.Exp(float64(-9*dt)))
	c.Center = c.Center.Add(pos.Sub(c.Center).Mul(k))
}
func (c *Camera) KeepIn(size V) {
	a := Axis(c.Angle)
	x, y := c.Size[0]*.5, c.Size[1]*.5/c.Squash
	h := V{x*abs(a[0]) + y*abs(a[1]), x*abs(a[1]) + y*abs(a[0])}
	for k := range 2 {
		if size[k] > 2*h[k] {
			c.Center[k] = max(h[k], min(size[k]-h[k], c.Center[k]))
		} else {
			c.Center[k] = size[k] * .5
		}
	}
}

// Snap rounds the camera target and returns the discarded fraction in
// screen pixels for smooth presentation.
func (c *Camera) Snap() V {
	before := c.Center
	c.Center = V{nearest(before[0]), nearest(before[1])}
	beside := before.Sub(c.Center).Rotate(c.Angle)
	beside[1] *= c.Squash
	return beside
}

// SnapScreen aligns a pan to whole pixels after rotation and tilt.
// All stationary objects then scroll by the same number of pixels,
// including on a camera that projects two world units onto one pixel.
func (c *Camera) SnapScreen() {
	p := c.Center.Rotate(c.Angle)
	p[0], p[1] = nearest(p[0]), nearest(p[1]*c.Squash)/c.Squash
	c.Center = p.Rotate(-c.Angle)
}
