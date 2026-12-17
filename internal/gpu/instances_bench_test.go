package gpu

import (
	"math"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// BenchmarkShaderInstances measures the shared builder only. Many small
// quads like slices of pixel art use the plain, unrounded path.
func BenchmarkShaderInstances(b *testing.B) {
	const count = 50000
	const n = scene.InstanceHead + 7
	words := make([]uint32, count*n)
	for i := range count {
		v := words[i*n:]
		v[0], v[1] = math.Float32bits(float32(i%600)), math.Float32bits(float32(i%320))
		for j := 2; j < n; j++ {
			v[j] = math.Float32bits(float32(12 + j))
		}
	}
	fx := &scene.Effect{Shader: &scene.ShaderLayout{}}
	s := &scene.Scene{Width: 640, Height: 360, Ops: []scene.Op{{Kind: scene.OpEffect, Rect: scene.Rect{W: 640, H: 360}, Opacity: 1}}, Effects: []scene.EffectOp{{Effect: fx, Instances: words, InstanceWords: n}}}
	EnableInstances()
	for _, name := range []string{"Plain", "Rounded"} {
		b.Run(name, func(b *testing.B) {
			if name == "Rounded" {
				s.Ops[0].Radii = [4]float32{2, 2, 2, 2}
			}
			var builder Builder
			builder.Build(s, nil)
			if len(builder.Instances) != count {
				b.Fatal(len(builder.Instances))
			}
			for b.Loop() {
				builder.Build(s, nil)
			}
		})
	}
}
