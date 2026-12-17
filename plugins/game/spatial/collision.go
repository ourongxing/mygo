// Adapted from Susuki (c) 2026 Baylel Games, MIT. See LICENSE.
package spatial

import "math"

func abs(x float32) float32   { return float32(math.Abs(float64(x))) }
func clamp(x float32) float32 { return min(1, max(0, x)) }

// A Wall is a circle or rotated box occupying the half-open height
// interval Z. Rot is (cos, sin) of the angle and defaults to the X axis.
type Wall struct {
	Pos  V       `json:"pos"`
	R    float32 `json:"r,omitempty"`
	Half V       `json:"half,omitzero"`
	Rot  V       `json:"rot,omitzero"`
	Z    V       `json:"z"`
	Tag  int     `json:"-"`
}

func overlaps(a, b V) bool { return a[0] < b[1] && b[0] < a[1] }
func (w Wall) axis() V {
	if w.Rot == (V{}) {
		return V{1, 0}
	}
	return w.Rot
}

// Nearest returns the unit outward normal and signed distance to a wall.
func (w Wall) Nearest(p V) (V, float32) {
	d := p.Sub(w.Pos)
	if w.R > 0 {
		return d.Unit(V{1, 0}), d.Len() - w.R
	}
	a := w.axis()
	q := d.RotateBy(V{a[0], -a[1]})
	h := w.Half
	n := q.Sub(V{max(-h[0], min(h[0], q[0])), max(-h[1], min(h[1], q[1]))})
	l := n.Len()
	if l > 1e-6 {
		return n.Mul(1 / l).RotateBy(a), l
	}
	ex, ey := h[0]-abs(q[0]), h[1]-abs(q[1])
	sign := func(x float32) float32 { return float32(math.Copysign(1, float64(x))) }
	if ex < ey {
		return a.Mul(sign(q[0])), -ex
	}
	return V{-a[1], a[0]}.Mul(sign(q[1])), -ey
}
func (w Wall) Distance(p V) float32 { _, d := w.Nearest(p); return d }

// Collision is a height-aware static index. Queries reuse its scratch space.
type Collision struct {
	Walls []Wall
	space Space
}

// Add registers a wall and returns its index. Keep Walls read-only
// after insertion so the spatial index stays in sync.
func (c *Collision) Add(w Wall) int {
	x, y := float64(w.Pos[0]), float64(w.Pos[1])
	if w.R > 0 {
		c.space.AddCircle(x, y, float64(w.R))
	} else {
		a := w.axis()
		c.space.AddBox(x, y, float64(w.Half[0]), float64(w.Half[1]), math.Atan2(float64(a[1]), float64(a[0])))
	}
	c.Walls = append(c.Walls, w)
	return len(c.Walls) - 1
}

func (c *Collision) near(p V, r float32) []int {
	return c.space.Query(Around(float64(p[0]), float64(p[1]), float64(r)))
}
func (c *Collision) Depth(p V, r float32, z V) float32 {
	var deepest float32
	for _, i := range c.near(p, r) {
		if w := &c.Walls[i]; overlaps(z, w.Z) {
			deepest = max(deepest, r-w.Distance(p))
		}
	}
	return deepest
}

func (c *Collision) settle(p V, r float32, z V, normal *V) (V, bool) {
	for range 8 {
		var worst float32
		for _, i := range c.near(p, r) {
			w := &c.Walls[i]
			if !overlaps(z, w.Z) {
				continue
			}
			n, d := w.Nearest(p)
			if d < r {
				*normal = n
				p = p.Add(n.Mul(r - d))
				worst = max(worst, r-d)
			}
		}
		if worst <= .001 {
			return p, true
		}
	}
	return p, c.Depth(p, r, z) <= .004
}
func (c *Collision) PushOut(p V, r float32, z V) V {
	var normal V
	if q, ok := c.settle(p, r, z, &normal); ok {
		return q
	}
	return p
}

// Move slides a circle against walls at the given height.
// The second result is the last contact normal, or zero when clear.
func (c *Collision) Move(p, delta V, r float32, z V) (V, V) {
	// A few short contacts in the scene's native precision preserve
	// deterministic separation, sliding and knockback at fixed steps.
	if r <= 0 {
		panic("spatial: non-positive mover radius")
	}
	if length := delta.Len(); length <= 2*r {
		n := max(1, int(math.Ceil(float64(length/(r*.5)))))
		step := delta.Mul(1 / float32(n))
		var normal V
		p, _ = c.settle(p, r, z, &normal)
		for range n {
			q, ok := c.settle(p.Add(step), r, z, &normal)
			if !ok {
				break
			}
			p = q
		}
		return p, normal
	}
	// Sweep long displacements, including tiny discs and thin walls.
	x, y, nx, ny := c.space.MoveCircleIf(float64(p[0]), float64(p[1]), float64(r), float64(delta[0]), float64(delta[1]), func(i int) bool { return overlaps(z, c.Walls[i].Z) })
	return V{float32(x), float32(y)}, V{float32(nx), float32(ny)}
}

type Circle struct {
	Pos    V
	Radius float32
	Z      V
}

// Separate pushes each touching pair apart evenly. One relaxation pass
// suits small crowds where the caller resolves static contacts next.
func Separate(bodies []Circle) {
	for i := range bodies {
		a := &bodies[i]
		for j := i + 1; j < len(bodies); j++ {
			b := &bodies[j]
			if !overlaps(a.Z, b.Z) {
				continue
			}
			d := b.Pos.Sub(a.Pos)
			l, r := d.Len(), a.Radius+b.Radius
			if l >= r {
				continue
			}
			if l > 1e-4 {
				d = d.Mul(1 / l)
			} else {
				d = Axis(float32(i) * 2.4)
			}
			step := d.Mul((r - l) * .5)
			a.Pos = a.Pos.Sub(step)
			b.Pos = b.Pos.Add(step)
		}
	}
}

// Arc is a circular sector with a unit forward vector.
type Arc struct {
	Origin, Dir      V
	Reach, HalfAngle float32
}

// Hits accounts for a circle extending across either edge of the sector.
func (a Arc) Hits(p V, r float32) bool {
	d := p.Sub(a.Origin)
	cs := Axis(a.HalfAngle)
	l := d.Len()
	if d.Dot(a.Dir) >= l*cs[0]-1e-6 {
		return l <= a.Reach+r
	}
	for range 2 {
		ab := a.Dir.RotateBy(cs).Mul(a.Reach)
		if d.Sub(ab.Mul(clamp(d.Dot(ab)/max(ab.Dot(ab), 1e-12)))).Len() <= r {
			return true
		}
		cs[1] = -cs[1]
	}
	return false
}

// FirstWall finds a static contact, including the sector edges intersecting
// a rotated box. The half angle for a box must not exceed a right angle.
func (c *Collision) FirstWall(a Arc, z V) int {
	for _, i := range c.near(a.Origin, a.Reach) {
		w := c.Walls[i]
		if !overlaps(w.Z, z) {
			continue
		}
		if w.R > 0 {
			if a.Hits(w.Pos, w.R) {
				return i
			}
			continue
		}
		rot := w.axis()
		rot[1] = -rot[1]
		local := a
		local.Origin = a.Origin.Sub(w.Pos).RotateBy(rot)
		local.Dir = a.Dir.RotateBy(rot)
		if local.hitsBox(w.Half) {
			return i
		}
	}
	return -1
}
func (a Arc) hitsBox(h V) bool {
	o := a.Origin
	if abs(o[0]) <= h[0] && abs(o[1]) <= h[1] {
		return true
	}
	corners := [4]V{{-h[0], -h[1]}, {h[0], -h[1]}, h, {-h[0], h[1]}}
	for i, p := range corners {
		d := corners[(i+1)%4].Sub(p)
		near := p.Add(d.Mul(clamp(o.Sub(p).Dot(d) / max(d.Dot(d), 1e-12))))
		if a.Hits(p, 0) || a.Hits(near, 0) {
			return true
		}
	}
	for _, angle := range [...]float32{a.HalfAngle, -a.HalfAngle} {
		d := a.Dir.Rotate(angle).Mul(a.Reach)
		lo, hi := float32(0), float32(1)
		for k := range 2 {
			if abs(d[k]) < 1e-9 {
				if abs(o[k]) > h[k] {
					hi = -1
				}
				continue
			}
			x, y := (-h[k]-o[k])/d[k], (h[k]-o[k])/d[k]
			lo, hi = max(lo, min(x, y)), min(hi, max(x, y))
		}
		if lo <= hi {
			return true
		}
	}
	return false
}
