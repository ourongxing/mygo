// Adapted from Susuki (c) 2026 Baylel Games, MIT. See LICENSE.
package spatial

import "math"

// V is a point or a direction on the ground. Positive Y points down.
type V [2]float32

func (v V) Add(w V) V { return V{v[0] + w[0], v[1] + w[1]} }
func (v V) Sub(w V) V { return V{v[0] - w[0], v[1] - w[1]} }

// Round products before addition. Fusing them on ARM changes pursuit
// directions and eventually changes the outcome of a replay.
func (v V) Mul(s float32) V { return V{float32(v[0] * s), float32(v[1] * s)} }
func (v V) Dot(w V) float32 { return float32(v[0]*w[0]) + float32(v[1]*w[1]) }
func (v V) Len() float32    { return float32(math.Sqrt(float64(v.Dot(v)))) }
func (v V) Unit(fallback V) V {
	if l := v.Len(); l > 1e-6 {
		return v.Mul(1 / l)
	}
	return fallback
}
func (v V) Rotate(angle float32) V { return v.RotateBy(Axis(angle)) }

// RotateBy rotates v by the precomputed cosine and sine in cs.
func (v V) RotateBy(cs V) V {
	return V{float32(v[0]*cs[0]) - float32(v[1]*cs[1]), float32(v[0]*cs[1]) + float32(v[1]*cs[0])}
}

// Facing returns the turn that points a sprite's front along v.
func (v V) Facing() float32 { return angleOf(-v[0], v[1]) }

// Angle returns the clockwise angle from the X axis, in radians.
func (v V) Angle() float32 { return angleOf(v[1], v[0]) }

func angleOf(y, x float32) float32 {
	// The reference's atan2f keeps exact half-turns just inside [-π, π].
	// Rounding them past π reverses the sign of sin, flipping the texel
	// chosen at every integer boundary when the camera squash is 1/2.
	if y == 0 && math.Signbit(float64(x)) {
		below := math.Nextafter32(float32(math.Pi), 0)
		return float32(math.Copysign(float64(below), float64(y)))
	}
	return float32(math.Atan2(float64(y), float64(x)))
}
func Axis(angle float32) V {
	s, c := math.Sincos(float64(angle))
	return V{float32(c), float32(s)}
}
