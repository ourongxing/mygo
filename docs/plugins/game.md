# Game

The game plugin (`plugins/game`) has what games need beyond what apps do:
MyGo is an app framework, and these are opt-in, in a package of their
own. It is all Go. Native UI draws a game as it draws the rest: package
`game` runs its loop in an element and looks at its world through a
camera, package `game/gamepad` reads its controllers, and core packages
draw its pixel art ([Pixelated bitmaps](../ui/image.md) and
[parts of them](../ui/drawing.md#images-and-icons)) and play its sound
([`audio`](../audio.md)).

[examples/mayoi](../../examples/mayoi), a little survivor game after the
anime MyGO!!!!!, which MyGo is named after, is made of all of them, and
plays here, compiled to WebAssembly. Click it, then walk with WASD or the
arrows: Tomori sings on her own at stage fright, picks up stones, and at
each level a bandmate may join her, and the music.

<!-- app mayoi 480 -->

[examples/farm](../../examples/farm) is a calmer one, a farm to till and
water.

## The game loop

A `game.Game` has two methods: `Update` advances its world one step with
the player's input, and `Draw` draws it. `game.View` runs it in an
element:

```go
import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/game"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type farm struct {
	x, y   float32 // the player, in the world
	px, py float32 // where they were a step before
}

func (f *farm) Update(in *game.Input) {
	f.px, f.py = f.x, f.y
	if in.Down(ui.KeyD) {
		f.x += 2
	}
	if in.Pressed(ui.KeySpace) {
		f.jump()
	}
}

func (f *farm) Draw(p *ui.Painter, r ui.Rect, alpha float64) {
	// Between the last two steps, as far as the frame is into the next.
	x := f.px + (f.x-f.px)*float32(alpha)
	y := f.py + (f.y-f.py)*float32(alpha)
	p.ImageRegion(sheet, hero, ui.Rect{X: r.X + x, Y: r.Y + y, W: 48, H: 48}, ui.ImageOptions{})
}

mygo.NewWindow(mygo.WindowOptions{
	Title:   "Farm",
	Content: ui.View(func() { game.View(f).Style(s.Width(s.Fill), s.Height(s.Fill)) }),
})
```

Steps are fixed, `game.Rate` (60) a second, or what a `Rate() int` method
of the game says, whatever the display's rate, as Ebitengine and MonoGame
run games: a game plays alike on a display of 60 Hz and one of 120, and
its physics stay stable. `Draw` runs every frame; its `alpha`, from 0 to 1,
is how far the frame is into the next step, for drawing what moves
between its last two places. After a pause, as a window out of sight,
steps catch up on a quarter of a second at most. Frames uncapped
(`MYGO_UNCAPPED=1`, see [Frame pacing](../ui/rendering.md#frame-pacing)),
thousands a second, run the same steps, and `Draw` more often between
them.

Implement `FrameRate() float32` to request a drawing rate independently
of the update rate. Return zero for every refresh, or a lower rate such
as 30 for a menu. `Painter.AnimationFrameRate` rounds up to a rate the
display can show evenly. `p.RefreshRate()` reports the display's maximum
in Hz, or zero if unknown. The Field uses this to interpolate motion on
fast displays and show the latest state immediately at 60 Hz.

### Input

`game.Input` is the player's input as a step sees it:

| method | reports |
|---|---|
| `Down(k)` | key `k` held |
| `Pressed(k)`, `Released(k)` | `k` pressed or released since the step before, even between two steps |
| `Pointer()` | where the pointer is, from the view's corner, and whether it is over it |
| `PointerDown(b)`, `PointerPressed(b)`, `PointerReleased(b)` | pointer button `b` (0 the primary) |
| `Wheel()` | how far the wheel scrolled since the step before |
| `Size()` | the view's size |
| `Focused()` | the view has the keyboard: a game pauses without it |

Keys are by position: `KeyW` is the key in W's place on any layout, as
WASD wants. The view takes the keyboard focus as it appears and when
clicked, leaves keys with ⌘, Ctrl or Alt to the menus' shortcuts, and lets
go of everything held when another element takes the keyboard; the
platform lets go of the keys held as the window loses it. It hears
presses with `OnKey` and releases with `OnKeyUp`, by `KeyEvent.Physical`.
A frame runs the steps due and draws (`Painter.AnimationFrame`): no
binding runs and nothing lays out.

### Testing

A game's `Update` is plain Go: test its world without a window. The view
runs in a `ui.Tester`, as any element: `KeyPress` and `KeyRelease` hold
a key between frames, and a step runs once a frame comes a step's time
after the last.

## The camera

A `game.Camera` looks at the world's point `X, Y`, which shows at the
middle of the view, `Zoom` times as large, turned `Rotation` degrees, as
raylib's `Camera2D`. `Draw` draws a world in its own coordinates through
it, clipped to the view:

```go
cam := game.Camera{X: player.x, Y: player.y, Zoom: 3}
cam.Draw(p, r, func() {
	for _, t := range tiles {
		p.ImageRegion(sheet, t.src, t.box) // culled where the camera does not look
	}
})
wx, wy := cam.ToWorld(r, px, py) // the pointer, in the world
```

Unturned, the world moves by whole pixels of the screen, so that tiles
drawn at whole units keep their edges on them, while parts of bitmaps,
placed where they are under a transform, glide. `Visible` returns the
world's part in view, for a game that iterates its tiles itself, and
`Transform` the camera's transform, a `ui.Matrix` for `Painter.Transform`.

Zooms that are whole numbers give each of a `Pixelated` bitmap's pixels
the same whole number of the screen's; others keep them square, with
edges blended across one screen pixel. For a whole number at any window
size, fit a pixel buffer with `IntegerFit` (below).

## Pixel-perfect scaling

For pixel art that is pixel-perfect at any window size, as Godot's
viewport stretch and Stardew Valley draw it, `game.IntegerFit` returns the
centered destination rectangle inside `r` at the largest whole multiple `k`
of a logical `w×h` pixel size that fits (letterboxed):

```go
// world is a pixelated *ui.Bitmap of 480×270 pixels updated each frame.
func (f *farm) Draw(p *ui.Painter, r ui.Rect, alpha float64) {
	dst, _ := game.IntegerFit(p, 480, 270, r)
	p.Image(world, dst, ui.FillBox)
}
```

## Gamepads

Package `plugins/game/gamepad` reads game controllers, in apps of native
UI or web pages, on every platform MyGo runs on, browsers included. Every
pad reads in one layout, the standard one of the W3C's Gamepad API and
SDL's game controller database, whatever pad it is: buttons by place, two
sticks, analog triggers and a d-pad.

```go
import "github.com/egoist/mygo/plugins/game/gamepad"

var last gamepad.State

func update() {
	pads := gamepad.Pads()
	if len(pads) == 0 {
		return
	}
	s := pads[0].State()
	x, y := s.LeftStick() // -1 to 1, right and down, with a dead zone
	player.move(x, y)
	if s.JustPressed(last, gamepad.South) {
		player.jump()
	}
	last = s
}
```

### Pads

`Pads` returns the pads connected, in the order they connected, and looks
for new ones at most once a second; a game calls it once a frame. A
`Pad` lasts from when it connects until it disconnects (`Connected` turns
false, and it leaves `Pads`); plugged in again, it is a new one. `Name` is
what its maker calls it.

`State` reads a pad's controls now, as a value: keep the last one to
tell a button just pressed (`JustPressed`) or released (`JustReleased`)
from one held.

### The layout

| button | Xbox | PlayStation | Nintendo |
|---|---|---|---|
| `South` | A | Cross | B |
| `East` | B | Circle | A |
| `West` | X | Square | Y |
| `North` | Y | Triangle | X |
| `LeftShoulder`, `RightShoulder` | LB, RB | L1, R1 | L, R |
| `LeftTrigger`, `RightTrigger` | LT, RT | L2, R2 | ZL, ZR |
| `Back`, `Start` | View, Menu | Create, Options | −, + |
| `LeftStickButton`, `RightStickButton` | LS, RS | L3, R3 | |
| `Up`, `Down`, `Left`, `Right` | d-pad | d-pad | d-pad |
| `Guide` | Xbox | PS | Home |

Buttons read from 0 to 1 (`Value`), the triggers by how far they are
pulled; `Pressed` is a quarter of the way. Axes (`Axis`) read from -1 to 1,
right and down positive, as the pad reports them; `LeftStick` and
`RightStick` apply a radial dead zone (`Deadzone`, 0.15), so that a stick
at rest reads nothing and leans as far in every direction.

### Platforms

| platform | from | pads |
|---|---|---|
| macOS | GameController.framework | Xbox, PlayStation, Switch Pro and MFi controllers |
| Windows | XInput | Xbox controllers and those that act as one (Steam Input makes others so); Guide through `XInputGetStateEx` |
| Linux | evdev, `/dev/input/event*` | what the kernel's drivers report as gamepads, readable by the user at the seat; Xbox controllers' X and Y, reported as BTN_X and BTN_Y, read in place |
| browsers | the Gamepad API | those with the standard mapping; others in the order the browser gives |

On macOS, a pad's input reaches the app in front only: in the background
it reads nothing pressed, as games expect. Browsers report a pad only
once the page saw one of its buttons pressed.
Windows sees no PlayStation or Nintendo controller without Steam Input or
a driver that makes it an XInput one.

[examples/farm](../../examples/farm) plays with a gamepad as with the
keyboard.

## Sprite stacking

Use `plugins/game/spritestack` for pixel art built from horizontal
slices. A `Scene` holds objects and lights. A `Camera` projects them onto a
canvas or into a depth buffer. In [Beacon Isle](../../examples/stack),
the arrow keys turn and tilt the island, W toggles wind and N toggles night.

### Draw to a canvas

Arrange square slices from bottom to top in a horizontal strip of an RGBA
atlas. This tree has 16 slices of 16 × 16 pixels. Build the model once and
share it across placements. `NewCanvas` creates an empty scene. You can
also assign an existing scene to `view.Scene`.

```go
tree := spritestack.Strip(atlas, image.Rect(0, 0, 256, 16))
view := spritestack.NewCanvas(atlas)
view.Objects = []spritestack.Object{{
	Model: tree, Pos: spritestack.V{20, 0}, Shadow: 6,
}}
canvas := ui.NewCanvas(384, 216)
canvas.Bitmap().Pixelated()
camera := spritestack.NewCamera(384, 216, 0.6)
```

In `Draw`, set the camera angle in radians. The world point `camera.Center`
maps to the middle of the view, offset by `camera.Shake` in screen pixels.

```go
camera.Angle = angle
view.PrepareView(camera)
canvas.Draw(p, view.Draw)
dst, _ := game.IntegerFit(p, 384, 216, r)
p.Image(canvas.Bitmap(), dst, ui.FillBox)
```

For rectangular slices use `spritestack.Frames(atlas, rect, sliceWidth)`.
To pack several sheets, call `NewAtlas(width, height)` and then
`atlas.Add(sheet, sliceWidth)` for each. Add returns a model and an error
and can wrap a strip across rows. After the last sheet, pass
`atlas.Image()` to `NewCanvas` and leave the pixels unchanged.

### Projection and visibility

- Set `Object.Turn` in radians, `Z` in layers above ground and `Bend` to
  the tip displacement in world pixels. `Layers` limits the stack to its
  lowest layers. Zero shows all of them. Swap `Model` to animate.
- `camera.SetTilt` takes radians above the horizon. It sets `Squash` and
  `Rise`. Scale `Rise` afterwards to adjust vertical spacing.
- `PrepareView` skips offscreen and fully covered slices at 1:1. Use
  `Prepare` to retain geometry for drawing under transforms. Both draw in
  height order, with later objects on top at the same height.
- Use `Camera.Project(x, y, z)` to position a label and
  `Camera.Unproject(u, v, z)` to map a canvas point back to that plane.
  Mark objects in front of the player with `Occluder` and set
  `Canvas.Reveal` to a canvas rectangle around the player. Its ellipse
  opens a window with a stippled edge. A zero rectangle disables it.

### Lights

Keep one `Lighting` per view. Add lights to the scene. Both renderers
select up to 16 enabled lights nearest the camera.

```go
lighting := spritestack.Lighting{Ambient: [3]float32{.3, .35, .55}}
view.Lights = []spritestack.Light{{
	Pos: spritestack.V{20, 10}, Radius: 70, Strength: 1,
	Color: [3]float32{1, .8, .5},
}}
```

After preparing the view, replace `canvas.Draw(p, view.Draw)` with
`lighting.Draw(p, canvas, view, nil)`. The last argument can paint a
background with a `func(*ui.Painter)`. Height differences shade edges and
nearby ground.

`NewCanvas` accepts translucent art. `NewIndexedCanvas` returns a view and
an error and requires binary alpha and at most 65,536 opaque colors. It
submits the objects once for both color and height. For custom shaders,
`DrawHeights` puts the visible layer number in red, 1–255 with ground 0.
`DrawIndexed` packs palette coordinates in red and green and height in
blue. Draw the background and `DrawBase` separately before compositing
these objects.

### Draw with depth

Use `NewRenderer` for depth testing, animated parts, directional sprites,
wind and weather. Both paths draw strips with the same position, turn,
height, layer range, bend and ground shadow. Only the depth renderer uses
`Scale`, `Paint`, `Phase`, `Sway` and `Flash`. The canvas uses `Occluder`
for its reveal mask.

The following function draws one frame from the same
atlas, `view.Scene` and camera. Stack alpha must be 0 or 255 since this
path reserves other values for material flags.

```go
func picture(atlas *image.RGBA, scene *spritestack.Scene, camera spritestack.Camera) (*image.RGBA, error) {
	art, err := spritestack.NewAssets(atlas)
	if err != nil {
		return nil, err
	}
	r, err := spritestack.NewRenderer(art)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	r.Prepare(scene, camera, spritestack.Options{})
	if err := r.Draw(nil); err != nil {
		return nil, err
	}
	return r.Read(nil)
}
```

In a game, reuse the renderer and close it on exit. Call
`renderer.DrawForView(overlay)` after `Prepare`, check the error and use
`p.Image(renderer.Picture(), dst, ui.FillBox)`. The overlay is unlit.
On macOS, MyGo shares the Metal texture and command queue. Other desktops
use software. `NewSoftwareRenderer` also works without a graphics device.

For exported art, use `spritestack.Load(files)` with an `fs.FS` rooted
at the assets directory. Place a model with
`spritestack.Place(art.Model(id), pos)` after checking the model exists.
Call `scene.Update(dt)` once per fixed step. Set `scene.Day` in [0, 1)
to enable time of day and the lights that come on after dark. The
default negative value leaves the colors ungraded.

For smooth motion, keep a `spritestack.Motion` and call
`previous.Capture(scene)` before each update. Pass
`spritestack.Options{Previous: &previous, Alpha: float32(alpha)}` to
`Prepare`. Keep indices of movers, sprites and pushers stable across the
step. After a teleport, omit `Previous` for one step. Interpolate the
camera by the same fraction and use `camera.SnapScreen()` to align it to
the pixel grid.

Set `Moving` on actors before indexing the scene. Put still objects
before movers and enable `Options.CacheStill` to reuse their geometry
while panning. The renderer keeps wind and foot pressure live. After
editing a still object call `scene.Regrid()`. Rebuild
`scene.Collision(walls)` if its footprint changed.

## Static maps and collision

`plugins/game/spatial` works independently of the renderer. Add circles
and boxes to a `Space` once, then move a circular actor in each `Update`.
The box dimensions are half extents, its rotation clockwise in radians.
`MoveCircle` sweeps the displacement and slides along obstacles.

```go
var world spatial.Space
world.AddCircle(60, 15, 8)
world.AddBox(0, 30, 80, 2, math.Pi/6)
x, y := world.MoveCircle(10, 10, 5, dx, dy)
```

`MoveCircleIf` accepts a filter on insertion IDs and returns the last
contact normal as well as the position. For walls with height, add
`spatial.Wall` values to a `spatial.Collision` or build one with
`scene.Collision(walls)`. Its `Move` and `FirstWall` queries take a
half-open height interval. Use `spatial.Arc` for sector hits and
`spatial.Separate` for circles in a small crowd.

For a large map, add each static footprint to a `spatial.Grid`, including
the maximum wind displacement. The zero value uses 128-unit cells.
Query `camera.Bounds(top)` with the maximum world height in layers.
`Grid.Query` returns matching IDs in insertion order until the next
query. Keep moving actors separately.

[Level viewer](../../examples/levelview) combines these packages with
a local Susuki checkout. Try `go run ./examples/levelview -walk -night`
to see the camera, grass, collision and lighting follow the hiker.

## Particles and audio

`plugins/game/particles` runs bursts and continuous emitters without a
window. Set `System[T].Limit` before emitting. A particle borrows a
pointer to its visual data of type `T`. Use the same nonzero `Seed` and
fixed updates for repeatable runs. A stack scene advances its
`scene.Effects` in `scene.Update(dt)`.

`plugins/game/audio` mixes mono clips and looping music. Create a mixer
with `audio.NewMixer()`, queue clips with `Play` and pass a decoder to
`SetMusic`. The caller owns the clips and decoder. `Mix` fills an
interleaved 44.1 kHz stereo buffer. `MixInto` combines the same stream
with audio already in the buffer. At 60 Hz one update takes 735 stereo
pairs.

## Playable Field example

Put Susuki and MyGo next to each other and run the following commands
from the MyGo root. Use `--root` to select another Susuki directory.

```sh
go run ./examples/field
go run ./examples/field --bench
go run ./examples/field --bench --scene fight-test
```

The first command starts [The Field](../../examples/field). Follow the
path to the shrine. Move with WASD, attack with J or left click, guard
with F or right click, dash with Shift or Space, spin with Q and launch
a gale with E. Hits restore spirit. Esc opens the pause menu, options
and restart. The last two commands exercise the route and combat
offscreen.

Field updates at 60 Hz with two combat ticks per step. The window
follows the display during play. Try `--fps 80` on a 160 Hz display to
reduce drawing work. For actions like a Shift dash, check
`in.PressedModifiers() & ui.Shift != 0` in `Update`. With ffmpeg
installed, the command below records eight seconds of interpolated
play at exactly 120 fps.

```sh
go run ./examples/field --hidden --script --size 1600x900 --scale 2 \
  --fps 120 --frames 480 --video ../susuki/out/play-120.mp4
```

[Level data](../../examples/field/level.go), menus, particle presets,
ambience and combat belong to the example. Its
[terrain](../../examples/field/meadow.go) supplies a `GroundShader`
with a Go pixel function and a [Metal function](../../examples/field/meadow.metal).
Set `Assets.Ground` before creating the renderer. Each scene supplies
three vectors of four floats through `Scene.Ground`. Leave it nil to
use the background color from `Assets.Background`.
