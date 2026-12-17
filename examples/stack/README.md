# Beacon Isle

Run `go run ./examples/stack` from the repository root. Left and right
turn the island and stop automatic rotation. Up and down tilt the camera.
Space toggles automatic rotation, W toggles wind and N switches between day and night.

The artwork is generated in Go. Each horizontal strip of the atlas holds
one model, one square per layer. The CPU projects the anchors and submits
quads from the ground up, splitting at the shader's instance limit.
`PrepareView` bounds each slice by the painted pixels, then works down
from the top. A bit per canvas pixel records where opaque pixels are
certain to cover lower slices. Fully covered slices can be skipped. The
fragment shader maps pixel centers back into the atlas. The
384 × 216 canvas is enlarged by an integer factor.

This demo uses `spritestack.Canvas` with a flat ground plane, a common
height step and elliptical ground shadows. The example alternates two
walking poses and applies a night shader with screen-space glows following
the keeper, cabin and beacon. For the depth renderer, see [The Field](../field).

## Offscreen checks

Run these from the repository root. The preview and GPU benchmark need a
supported GPU. Neither opens a window.

```sh
go test ./plugins/game/... ./examples/stack
STACK_PNG=/tmp/beacon-isle.png go test -count=1 ./examples/stack -run TestPreview
STACK_NIGHT=1 STACK_PNG=/tmp/beacon-night.png go test -count=1 ./examples/stack -run TestPreview
go test ./examples/stack -run '^$' -bench Stack -benchtime=120x -benchmem -count=3
```

The benchmark packs overlapping trees into the same view at three slice
counts. The input count includes the ground. `quads/frame` counts
submissions after culling. Project measures CPU projection into reusable
buffers at a fixed angle. GPU rotates the camera and measures
the whole offscreen run per frame, including projection, UI commands,
drawing and readback at 768 × 432, with startup amortized across the run.
It checks that the view repainted every frame.
