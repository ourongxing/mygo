# Field level viewer

For combat, menus and sound, run the [playable Field](../field) with
`go run ./examples/field` from the MyGo root.

The viewer loads a subset of the level for `spritestack.Canvas`. A
`spatial.Grid` limits visible objects and `spatial.Space` handles walking.
From the MyGo root with a Susuki checkout next to it, run

```sh
go run ./examples/levelview -walk -view grass
go run ./examples/levelview -walk -night -view gate
go run ./examples/levelview -walk -view tree -size 320x180
go run ./examples/levelview -view yard -turn 42 -shot /tmp/yard.png
```

Pass `-root /path/to/susuki` for another checkout. The example opens
`levels/field.json`, `assets/objects.json` and the referenced PNG sheets
read-only. The art stays in its original checkout. No Rust build is needed.
For a self-contained example, run `go run ./examples/stack`.

| Key | Action |
| --- | --- |
| F | Switch between free pan (default) and walking |
| WASD | Move in screen directions |
| Q / E, ↑ / ↓ | Turn and tilt the camera |
| 1 / 2 / 3 | Jump to `start`, `yard` or `gate` |
| 4 / 5 | Jump to `grass` or `tree` to inspect interaction and occlusion |
| Space | Freeze wind, water and flicker while keeping movement active |
| N | Switch to night, with a moving light in walk mode |
| L | Toggle the lighting pass, also available as `-raw` |

## What to look for

Walk north from the gate. The gap between the two posts is clear and
the posts stop the hiker. Boots and arms follow the distance actually
traveled. In tall grass, stems bend away from the feet and return as the
hiker leaves. A tree in front opens a small window through its canopy.
Turn the camera to see which objects count as in front.

Starting with `-raw` skips palette construction and samples the original
RGBA atlas. Turning lights on with L then uses a separate height pass.
A normal start uses indexed colors when the art allows it. L keeps the
current atlas in both cases.

The viewer reads the first frame of each paint and supports five- and
six-value placements. It builds an atlas and a spatial index once. Each
frame queries only the camera's area, updates nearby wind and grass,
then projects the visible stacks at 640 × 360. Use `-size 320x180` for
a smaller area or `-size 960x540` for a wider view. The hiker's eight poses
are generated in Go. Static collision uses circles and oriented boxes in
the ground plane. The ground, lighting, wind and shadows approximate
the scene. The viewer omits the original actors, combat, HUD and audio.

## Offscreen checks

`-shot` writes one PNG and exits. The optional video test needs ffmpeg
on PATH. It walks through grass, passes behind a tree, crosses the gate
at night and turns in the yard. The still, video and GPU benchmark use
the desktop GPU without opening a window.

```sh
export SUSUKI_ROOT="$PWD/../susuki"
go test -count=1 -v ./examples/levelview
FIELD_MP4=/tmp/field-walk.mp4 go test -count=1 ./examples/levelview -run TestWalkPreview
go test ./examples/levelview -run '^$' -bench Field -benchtime=120x -benchmem -count=3
```

Each 120-frame run uses the same camera path and clock. Meadow and Yard
stay in place with wind and water running. Turn rotates once around the
gate and Travel crosses the map and returns. Raw starts with `-raw`.
Bypass tests L on the indexed atlas. Walk follows the hiker at night.
Small and Wide repeat Meadow at 320 × 180 and 960 × 540.
Prepare measures CPU scene setup and projection. GPU measures elapsed
time per frame including preparation,
UI commands, drawing, readback to a fresh RGBA image and a share of
startup. It checks the repaint count and that the output changed.
`quads/frame` counts submitted rectangles in the scene. Frame times vary
with the machine and driver.

To see the original starting view, run this from the Susuki root.

```sh
cargo run --release --example field -- --bench --size 640x360 --frames 1 --shot out/reference.png
```
