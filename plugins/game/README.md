# game

What games need beyond what apps do, for [MyGo](https://github.com/egoist/mygo),
opt-in: MyGo is an app framework.

- `game.View` runs a game's loop in a native UI element, in fixed steps
  with the player's input, `game.Camera` looks at its world, and
  `game.IntegerFit` shows a canvas of pixel art pixel-perfect at any size.
- `gamepad` reads game controllers in one standard layout, on macOS
  (GameController.framework), Windows (XInput), Linux (evdev) and in
  browsers (the Gamepad API).
- [spatial](spatial) indexes static scenery, sweeps circles against
  obstacles and tests contacts at different heights.
- [particles](particles) runs bounded bursts and continuous emitters.
- [audio](audio) mixes sound effects, ambience and looping music.
- [spritestack](spritestack) shares one scene, camera and model format
  between a canvas and a depth renderer. Start with
  [Beacon Isle](../../examples/stack), which draws its own art in Go.
  [Level viewer](../../examples/levelview) explores a large map from a
  local Susuki checkout. [The Field](../../examples/field) adds combat,
  menus, weather and music. Check its whole route without a window
  with `go run ./examples/field --bench` from the MyGo root.

```go
import "github.com/egoist/mygo/plugins/game/gamepad"

for _, pad := range gamepad.Pads() {
	s := pad.State()
	x, y := s.LeftStick()
	move(x, y)
}
```

See [the documentation](../../docs/plugins/game.md).
