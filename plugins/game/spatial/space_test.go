package spatial

import (
	"math"
	"math/rand/v2"
	"testing"
)

func check(t *testing.T, x, y, u, v float64) {
	t.Helper()
	if !(math.Hypot(x-u, y-v) < 1e-4) {
		t.Fatalf("got (%g, %g), want (%g, %g)", x, y, u, v)
	}
}

func TestSlide(t *testing.T) {
	var s Space
	s.AddBox(200, 0, .1, 500, 0)
	x, y := s.MoveCircle(-300, 0, 3, 1200, 250)
	check(t, x, y, 196.9, 250)
	// Next step along a wall must be free.
	x, y = s.MoveCircle(x, y, 3, 0, 25)
	check(t, x, y, 196.9, 275)
	s.AddBox(0, 350, 500, 1, 0)
	x, y = s.MoveCircle(0, 0, 3, 500, 500)
	check(t, x, y, 196.9, 346)
}

func TestCorner(t *testing.T) {
	var s Space
	s.AddBox(0, 0, 10, 10, 0)
	x, y := s.MoveCircle(30, 30, 4, -40, -40)
	check(t, x, y, 10+4/math.Sqrt2, 10+4/math.Sqrt2)
	// Cross the bounding square without touching the circular corner.
	x, y = s.MoveCircle(14, 12, 4, -2, 2)
	check(t, x, y, 12, 14)
}

func TestRotate(t *testing.T) {
	var s Space
	s.AddBox(-30, 10, 2, 100, math.Pi/4)
	x, y := s.MoveCircle(-50, -10, 3, 30, 30)
	check(t, x, y, -30-5/math.Sqrt2, 10-5/math.Sqrt2)
	x, y = s.MoveCircle(-30, 10, 3, 0, 0)
	check(t, x, y, -30+5/math.Sqrt2, 10+5/math.Sqrt2)
}

func TestDisc(t *testing.T) {
	var s Space
	s.AddCircle(0, 0, 6)
	x, y := s.MoveCircle(-100, 0, 4, 200, 0)
	check(t, x, y, -10, 0)
	x, y = s.MoveCircle(-100, 10, 4, 200, 0)
	check(t, x, y, 100, 10)
	x, y = s.MoveCircle(1, 0, 4, 2, 0)
	check(t, x, y, 12, 0)
	x, y = s.MoveCircle(0, 0, 4, 0, 0)
	check(t, x, y, 0, 10)
}

func TestNoPenetration(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 9))
	for range 10000 {
		var s Space
		if rng.IntN(2) == 0 {
			s.AddBox(-4, 7, 20, 2, rng.Float64()*math.Pi)
		} else {
			s.AddCircle(-4, 7, 10)
		}
		x, y := rng.Float64()*100-50, rng.Float64()*100-50
		dx, dy := rng.Float64()*900-450, rng.Float64()*900-450
		r := 1 + rng.Float64()*10
		u, v := s.MoveCircle(x, y, r, dx, dy)
		px, py := s.shapes[0].push(u, v, r)
		if math.Hypot(px, py) > 1e-6 || math.IsNaN(u+v) {
			t.Fatalf("from (%g, %g) by (%g, %g) at radius %g moved to (%g, %g), still overlapping %+v", x, y, dx, dy, r, u, v, s.shapes[0])
		}
	}
}

func TestFilteredSweep(t *testing.T) {
	var s Space
	s.AddCircle(0, 0, 10)
	s.AddBox(50, 0, .1, 100, 0)
	s.AddBox(100, 0, 1, 100, 0)
	x, y, nx, ny := s.MoveCircleIf(0, 0, 3, 1000, 30, func(id int) bool { return id == 2 })
	check(t, x, y, 96, 30)
	check(t, nx, ny, -1, 0)
	x, y, nx, ny = s.MoveCircleIf(0, 0, 1, 1500, 0, func(int) bool { return false })
	check(t, x, y, 1500, 0)
	check(t, nx, ny, 0, 0)
	if got := s.Query(Around(49, 0, 2)); len(got) != 1 || got[0] != 1 {
		t.Fatalf("unexpected filtered query %v", got)
	}
}
