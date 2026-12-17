package spritestack

import (
	"math"
	"slices"
)

// During front-to-back projection a bit means that a nearer, fully
// opaque texel is guaranteed to cover this canvas pixel. A false negative
// costs an extra quad. A false positive would leave a hole.
type coverage struct {
	width, height, pitch int
	bits                 []uint64
}

func (m *coverage) reset(w, h int) {
	m.width, m.height, m.pitch = w, h, (w+63)/64
	size := m.pitch * h
	m.bits = slices.Grow(m.bits[:0], size)[:size]
	clear(m.bits)
}

func (m *coverage) hidden(x0, y0, x1, y1 int) bool {
	x0, y0 = max(x0, 0), max(y0, 0)
	x1, y1 = min(x1, m.width), min(y1, m.height)
	if x0 >= x1 || y0 >= y1 {
		return true
	}
	for x := x0; x < x1; {
		end := min(x1, (x|63)+1)
		mask := (^uint64(0) << (x & 63)) & (^uint64(0) >> ((-end) & 63))
		for p, last := y0*m.pitch+x/64, y1*m.pitch; p < last; p += m.pitch {
			if m.bits[p]&mask != mask {
				return false
			}
		}
		x = end
	}
	return true
}

// Mark only pixel centers strictly inside the layer's opaque disc.
func (m *coverage) disc(cx, cy int, r, squash float64) {
	// Leave a margin for the GPU's float32 inverse rotation.
	r -= .001
	n := int(r*squash + .5)
	for j := range n {
		y := (float64(j) + .5) / squash
		rx := int(math.Sqrt(max(0, r*r-y*y)) + .5)
		x0, x1 := max(0, cx-rx), min(m.width, cx+rx)
		for x := x0; x < x1; {
			end := min(x1, (x|63)+1)
			mask := (^uint64(0) << (x & 63)) & (^uint64(0) >> ((-end) & 63))
			if y := cy + j; uint(y) < uint(m.height) {
				m.bits[y*m.pitch+x/64] |= mask
			}
			if y := cy - j - 1; uint(y) < uint(m.height) {
				m.bits[y*m.pitch+x/64] |= mask
			}
			x = end
		}
	}
}
