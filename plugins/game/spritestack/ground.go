package spritestack

// GroundParams supplies three float4 uniforms to the ground shader.
// A nil Scene.Ground uses the background color.
type GroundParams [3][4]float32

// GroundShader draws a floor in world coordinates before lighting. Set it
// on Assets before creating a renderer. Supply both implementations for
// portable games. Pixel runs concurrently and must treat params as read-only.
// Both functions receive whole world pixels, scene size, time in seconds
// and Scene.Ground, and return RGB in the range 0..255.
//
// Metal defines float3 terrain(float2 p, float2 size, float time,
// constant float4 *params). hash2 and vnoise match Hash and Noise in Go.
type GroundShader struct {
	Pixel func(p, size V, time float32, params *GroundParams) [3]float32
	Metal string
}
