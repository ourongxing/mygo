// Package spatial indexes static 2D scenery and moves circular actors
// against fixed circles and rotated boxes. It has no dependency on a
// renderer. Coordinates and distances are in the game's world units.
package spatial

import (
	"math"
	"math/bits"
)

// Bounds is an axis-aligned, closed rectangle in world space.
type Bounds struct {
	MinX, MinY, MaxX, MaxY float64
}

// Around returns the bounding box of a disc.
func Around(x, y, r float64) Bounds { return Bounds{x - r, y - r, x + r, y + r} }

type cell struct{ x, y int }

// A Grid indexes static bounds. IDs are the order of insertion. Query
// returns them in that same order even as the camera crosses cells, so
// a painter's tie order never changes. Use a Grid from one goroutine.
// The zero value uses cells of 128 world units.
type Grid struct {
	size  float64
	cells map[cell][]int
	large []int
	boxes []Bounds
	seen  []uint64
	hits  []int
}

// NewGrid uses cells of side size. Pick a size larger than most objects
// but small compared with the area a camera sees.
func NewGrid(size float64) *Grid {
	if !(size > 0) || math.IsInf(size, 0) {
		panic("spatial: non-positive cell size")
	}
	return &Grid{size: size}
}

// A world boundary can cover far more cells than the map contains
// objects. Keep such bounds in one list, and scan all bounds just once
// for exceptionally large queries. Check the span before converting to
// machine integers (including on 32-bit targets).
func (g *Grid) span(b Bounds, limit int) (x0, y0, x1, y1 int, ok bool) {
	x, y := math.Floor(b.MinX/g.size), math.Floor(b.MinY/g.size)
	u, v := math.Floor(b.MaxX/g.size), math.Floor(b.MaxY/g.size)
	if x < math.MinInt || y < math.MinInt || u >= math.MaxInt || v >= math.MaxInt || (u-x+1)*(v-y+1) > float64(limit) {
		return 0, 0, 0, 0, false
	}
	return int(x), int(y), int(u), int(v), true
}

func (b Bounds) intersects(a Bounds) bool {
	return a.MinX <= b.MaxX && a.MaxX >= b.MinX && a.MinY <= b.MaxY && a.MaxY >= b.MinY
}

// Add indexes b and returns its zero-based ID. Rebuild the grid if
// these bounds change. Keep moving actors separately.
func (g *Grid) Add(b Bounds) int {
	if !(b.MinX <= b.MaxX && b.MinY <= b.MaxY) {
		panic("spatial: inverted bounds")
	}
	if g.cells == nil {
		if g.size == 0 {
			g.size = 128
		}
		g.cells = make(map[cell][]int)
	}
	id := len(g.boxes)
	g.boxes = append(g.boxes, b)
	if id%64 == 0 {
		g.seen = append(g.seen, 0)
	}
	x0, y0, x1, y1, ok := g.span(b, 4096)
	if !ok {
		g.large = append(g.large, id)
		return id
	}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			k := cell{x, y}
			g.cells[k] = append(g.cells[k], id)
		}
	}
	return id
}

// Query returns each ID intersecting b once, in insertion order. The
// returned slice belongs to g and remains valid until its next Query.
func (g *Grid) Query(b Bounds) []int {
	g.hits = g.hits[:0]
	if len(g.boxes) == 0 || !(b.MinX <= b.MaxX && b.MinY <= b.MaxY) {
		return g.hits
	}
	x0, y0, x1, y1, ok := g.span(b, len(g.boxes))
	if !ok {
		for i, a := range g.boxes {
			if b.intersects(a) {
				g.hits = append(g.hits, i)
			}
		}
		return g.hits
	}
	// Collect overlapping cell lists into bits. Scanning the occupied
	// words in order avoids a map or a sort of the visible set each frame.
	lo, hi := len(g.seen), -1
	for _, id := range g.large {
		if b.intersects(g.boxes[id]) {
			lo = min(lo, id/64)
			hi = max(hi, id/64)
			g.seen[id/64] |= uint64(1) << (id & 63)
		}
	}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			ids := g.cells[cell{x, y}]
			if len(ids) == 0 {
				continue
			}
			lo = min(lo, ids[0]/64)
			hi = max(hi, ids[len(ids)-1]/64)
			for _, id := range ids {
				g.seen[id/64] |= uint64(1) << (id & 63)
			}
		}
	}
	for i := lo; i <= hi; i++ {
		word := g.seen[i]
		g.seen[i] = 0
		for ; word != 0; word &= word - 1 {
			id := 64*i + bits.TrailingZeros64(word)
			if b.intersects(g.boxes[id]) {
				g.hits = append(g.hits, id)
			}
		}
	}
	return g.hits
}
