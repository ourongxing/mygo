package spatial

import "math"

// Space holds immovable obstacles. The zero value is an empty world.
// Use a Space from one goroutine.
type Space struct {
	grid   Grid
	shapes []obstacle
}

type obstacle struct {
	x, y float64
	// Half extents in local coordinates. A disc has zero extents.
	hx, hy, r float64
	sn, cs    float64
}

// AddCircle adds a solid disc centered at x,y.
func (s *Space) AddCircle(x, y, radius float64) {
	if !(radius > 0) {
		panic("spatial: non-positive radius")
	}
	s.shapes = append(s.shapes, obstacle{x: x, y: y, r: radius, cs: 1})
	s.grid.Add(Around(x, y, radius))
}

// AddBox adds a solid box with the given center and half extents.
// Angle is clockwise in radians in a world whose Y axis points down.
func (s *Space) AddBox(x, y, halfWidth, halfHeight, angle float64) {
	if !(halfWidth > 0 && halfHeight > 0) {
		panic("spatial: non-positive half extent")
	}
	sn, cs := math.Sincos(angle)
	s.shapes = append(s.shapes, obstacle{x: x, y: y, hx: halfWidth, hy: halfHeight, sn: sn, cs: cs})
	w := math.Abs(cs)*halfWidth + math.Abs(sn)*halfHeight
	h := math.Abs(sn)*halfWidth + math.Abs(cs)*halfHeight
	s.grid.Add(Bounds{x - w, y - h, x + w, y + h})
}

func (o obstacle) local(dx, dy float64) (float64, float64) {
	return o.cs*dx + o.sn*dy, o.cs*dy - o.sn*dx
}

func (o obstacle) world(dx, dy float64) (float64, float64) {
	return o.cs*dx - o.sn*dy, o.cs*dy + o.sn*dx
}

// Push the center outside the box expanded by the mover's radius. If
// already inside the original box, leave through its nearest face.
func (o obstacle) push(x, y, r float64) (float64, float64) {
	x, y = o.local(x-o.x, y-o.y)
	r += o.r
	ex, ey := math.Abs(x)-o.hx, math.Abs(y)-o.hy
	if ex <= 0 && ey <= 0 {
		if ex > ey {
			return o.world(math.Copysign(r-ex, x), 0)
		}
		return o.world(0, math.Copysign(r-ey, y))
	}
	dx := math.Copysign(max(0, ex), x)
	dy := math.Copysign(max(0, ey), y)
	d2 := dx*dx + dy*dy
	if d2 >= r*r {
		return 0, 0
	}
	scale := r/math.Sqrt(d2) - 1
	return o.world(dx*scale, dy*scale)
}

// A hit is the earliest time along the displacement and the outward
// unit normal of the obstacle there, in the obstacle's local frame.
type hit struct{ t, nx, ny float64 }

// A disc swept against a box is a point swept against a rounded box.
// Test the four finite sides and the corner circles, not the sharp
// corners of a larger rectangle.
func (o obstacle) sweep(x, y, dx, dy, r, t float64) hit {
	x, y = o.local(x-o.x, y-o.y)
	dx, dy = o.local(dx, dy)
	best := hit{t: t}
	if o.r > 0 {
		best.disc(x, y, dx, dy, r+o.r)
	} else {
		if dx != 0 {
			nx := math.Copysign(1, -dx)
			at := (nx*(o.hx+r) - x) / dx
			if at >= 0 && at < best.t && math.Abs(y+at*dy) <= o.hy {
				best = hit{at, nx, 0}
			}
		}
		if dy != 0 {
			ny := math.Copysign(1, -dy)
			at := (ny*(o.hy+r) - y) / dy
			if at >= 0 && at < best.t && math.Abs(x+at*dx) <= o.hx {
				best = hit{at, 0, ny}
			}
		}
		for _, cx := range [2]float64{-o.hx, o.hx} {
			for _, cy := range [2]float64{-o.hy, o.hy} {
				best.disc(x-cx, y-cy, dx, dy, r)
			}
		}
	}
	best.nx, best.ny = o.world(best.nx, best.ny)
	return best
}

func (h *hit) disc(x, y, dx, dy, r float64) {
	dot := x*dx + y*dy
	if dot >= 0 {
		return
	}
	a := dx*dx + dy*dy
	c := x*x + y*y - r*r
	d := dot*dot - a*c
	if d <= 0 {
		return
	}
	// Use the smaller root without subtracting nearly equal numbers.
	t := max(0, c/(-dot+math.Sqrt(d)))
	if t < h.t {
		*h = hit{t, (x + t*dx) / r, (y + t*dy) / r}
	}
}

// MoveCircle returns the center reached after moving the disc by dx,dy.
// It resolves initial overlaps, sweeps the whole displacement (including
// high-speed motion across thin walls), and slides along contacts. In a
// tight corner it stops after four contacts instead of tunneling through.
func (s *Space) MoveCircle(x, y, radius, dx, dy float64) (float64, float64) {
	x, y, _, _ = s.MoveCircleIf(x, y, radius, dx, dy, nil)
	return x, y
}

// Query returns the indices of obstacles whose bounds intersect b, in
// insertion order. The slice is valid until the next query or move.
func (s *Space) Query(b Bounds) []int { return s.grid.Query(b) }

// MoveCircleIf is MoveCircle with a per-obstacle filter. An obstacle's
// index is its insertion order, starting at zero. A nil filter accepts
// everything. The last two results are the outward normal on the last
// contact, or zero for an unobstructed move. Do not query s in accept.
func (s *Space) MoveCircleIf(x, y, radius, dx, dy float64, accept func(int) bool) (toX, toY, nx, ny float64) {
	if !(radius > 0) {
		panic("spatial: non-positive mover radius")
	}
	const gap = 1e-6
	for range 4 {
		moved := false
		for _, id := range s.grid.Query(Around(x, y, radius)) {
			if accept != nil && !accept(id) {
				continue
			}
			u, v := s.shapes[id].push(x, y, radius+gap)
			if u*u+v*v > gap*gap*.01 {
				l := math.Hypot(u, v)
				nx, ny = u/l, v/l
				x += u
				y += v
				moved = true
			}
		}
		if !moved {
			break
		}
	}
	for range 4 {
		if dx*dx+dy*dy < gap*gap {
			break
		}
		path := Bounds{min(x, x+dx) - radius, min(y, y+dy) - radius, max(x, x+dx) + radius, max(y, y+dy) + radius}
		contact := hit{t: 1}
		for _, id := range s.grid.Query(path) {
			if accept != nil && !accept(id) {
				continue
			}
			h := s.shapes[id].sweep(x, y, dx, dy, radius, contact.t)
			if h.t < contact.t {
				contact = h
			}
		}
		x += dx * contact.t
		y += dy * contact.t
		if contact.t == 1 {
			break
		}
		nx, ny = contact.nx, contact.ny
		x += gap * contact.nx
		y += gap * contact.ny
		into := dx*contact.nx + dy*contact.ny
		dx = (dx - into*contact.nx) * (1 - contact.t)
		dy = (dy - into*contact.ny) * (1 - contact.t)
	}
	return x, y, nx, ny
}
