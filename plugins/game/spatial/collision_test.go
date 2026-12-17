package spatial

import (
	"math"
	"testing"
)

func TestSolidHeightsAndAngles(t *testing.T) {
	var c Collision
	c.Add(Wall{Half: V{1, 20}, Rot: Axis(math.Pi / 4), Z: V{0, 4}})
	start := V{-40, 0}
	p, _ := c.Move(start, V{60, 0}, 3, V{0, 8})
	if d := c.Walls[0].Distance(p); abs(d-3) > .002 || p[1] >= 0 {
		t.Fatalf("slide %v, distance %g", p, d)
	}
	if p, _ = c.Move(start, V{60, 0}, 3, V{4, 8}); p != (V{20, 0}) {
		t.Fatalf("high crossing %v", p)
	}
	a := Arc{Dir: V{1, 0}, HalfAngle: math.Pi / 4, Reach: 15}
	if !a.Hits(V{10, 11}, 1) || a.Hits(V{12, 14}, 1) || a.Hits(V{-5, 1}, 1) {
		t.Fatal("sector contact")
	}
}
func TestSweptHeightCollision(t *testing.T) {
	var c Collision
	z := V{0, 4}

	if p, n := c.Move(V{}, V{1000, 0}, 1, z); p != (V{1000, 0}) || n != (V{}) {
		t.Errorf("empty world truncated displacement: %v, %v", p, n)
	}
	c.Add(Wall{Pos: V{.125, 0}, Half: V{.01, 1}, Z: z})
	if p, n := c.Move(V{}, V{.5, 0}, .05, z); abs(p[0]-.065) > .0001 || n != (V{-1, 0}) {
		t.Errorf("thin wall: %v, normal %v", p, n)
	}
	c = Collision{}
	c.Add(Wall{Pos: V{10, 0}, Half: V{1, 1}, Z: V{4, 8}})
	c.Add(Wall{Pos: V{720, 0}, R: 10, Z: z})
	if p, n := c.Move(V{}, V{1000, 0}, 1, z); p != (V{709, 0}) || n != (V{-1, 0}) {
		t.Errorf("swept past the low obstacle: %v, normal %v", p, n)
	}
}
