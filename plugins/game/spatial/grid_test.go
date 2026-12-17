package spatial

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestQueries(t *testing.T) {
	rng := rand.New(rand.NewPCG(24, 71))
	grid := NewGrid(32)
	bounds := []Bounds{Around(0, 0, 0), Around(-64, -32, 32), Around(64, 32, 64)}
	for range 500 {
		bounds = append(bounds, Around(rng.Float64()*1000-500, rng.Float64()*1000-500, rng.Float64()*65))
	}
	for i, b := range bounds {
		if grid.Add(b) != i {
			t.Fatal("unstable ID")
		}
	}
	for _, q := range bounds {
		var want []int
		for id, b := range bounds {
			if q.MinX <= b.MaxX && q.MaxX >= b.MinX && q.MinY <= b.MaxY && q.MaxY >= b.MinY {
				want = append(want, id)
			}
		}
		if got := grid.Query(q); !slices.Equal(want, got) {
			t.Fatalf("query %+v: got %v, want %v", q, got, want)
		}
	}
}

func BenchmarkLocalQuery(b *testing.B) {
	for _, n := range []struct {
		name string
		side int
	}{{"10k", 100}, {"1M", 1000}} {
		b.Run(n.name, func(b *testing.B) {
			var grid Grid
			for y := range n.side {
				for x := range n.side {
					grid.Add(Around(float64(x*12), float64(y*12), 7))
				}
			}
			center := float64(n.side * 6)
			area := Around(center, center, 240)
			if count := len(grid.Query(area)); count != 41*41 {
				b.Fatal(count)
			}
			for b.Loop() {
				grid.Query(area)
			}
		})
	}
}

func TestWorldSpanningBounds(t *testing.T) {
	g := NewGrid(1)
	g.Add(Around(100, 0, 3))
	g.Add(Bounds{0, -2, 1e12, 2})
	g.Add(Around(100, 0, 1))
	g.Add(Around(-1e24, -1e24, 0))
	for _, tc := range []struct {
		q    Bounds
		want []int
	}{
		{Around(100, 0, 0), []int{0, 1, 2}},
		{Around(1e10, 0, 0), []int{1}},
		{Around(1e10, 3, 0), nil},
		{Bounds{math.NaN(), 0, 0, 0}, nil},
		{Around(-1e24, -1e24, 0), []int{3}},
		{Around(0, 0, 1e25), []int{0, 1, 2, 3}},
	} {
		if got := g.Query(tc.q); !slices.Equal(got, tc.want) {
			t.Fatal(tc.q, got)
		}
	}
}
