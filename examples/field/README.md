# The Field on MyGo

Play the Field from [Susuki](https://github.com/Baylel-Games/susuki) with
MyGo's `game.View`. Fight seven bandits on the way to the shrine. The game
runs in Go and uses the exported stacks, sprites, level and music in your
local Susuki checkout. Its [MIT license](LICENSE) applies to the port.

## Play

From the MyGo root, with Susuki at `../susuki`, run

```sh
go run ./examples/field
```

Use `--root /path/to/susuki` or set `SUSUKI_ROOT` if the checkout is
elsewhere. Keep `assets/`, `levels/` and `music/` together. Running the
game needs no Rust build. For a self-contained example with generated
art, see [Beacon Isle](../stack). [Level viewer](../levelview) remains
available for panning and walking through the map with a free camera.

| Action | Keys and mouse | Controller |
| --- | --- | --- |
| Move | WASD or arrows | Left stick or D-pad |
| Strike | J or left click | South, West or right trigger |
| Guard or parry | F or right click | Left trigger |
| Dash | Space, Shift or R | East or either shoulder |
| Whirl | Q | North |
| Gale | E | Click right stick |
| Select | Enter, J, Space or click | South or West |
| Pause or back | Esc | Start |

Hits earn spirit. Whirl hits nearby enemies and Gale travels straight
through them. Each costs one spirit. Guard as a blade lands to stun the
attacker. Esc opens the pause menu, where **Start again** resets the fight.

Hold N to change the time of day. B cycles weather, P cycles dithering,
L toggles light, O toggles outlines and M toggles sound. Keys 1 through
4 set the pixel scale. Key 0 renders at twice the physical resolution.
The window saves options and tips in `mygo-field/settings.json` under
the user configuration directory. Scripted and offscreen runs leave
that file alone.

During play the window follows the display. On a high refresh display it
draws the camera and moving actors between their last two positions.
This adds up to one 60 Hz step of visual delay. At 60 Hz it shows the
latest state directly. Menus, unfocused windows and two seconds of quiet
play request 30 fps. A paused menu reuses its texture until it changes.

For less work on a 160 Hz display, try `go run ./examples/field --fps 80`.
The window rounds the request up to a rate that divides the display
refresh evenly. A request of 120 gives 120 on a 120 Hz display and 160
on a 160 Hz display. An explicit rate keeps quiet play at that rate.

## Check and record a run

Run these commands from the MyGo root. All of them work without opening a
window. The game uses 60 updates per second and two combat ticks per update.

```sh
export SUSUKI_ROOT="$PWD/../susuki"
go test -count=1 ./plugins/game/... ./examples/field
go run ./examples/field --bench --scene fight-test
go run ./examples/field --bench
go run ./examples/field --bench --cpu --size 480x270 --frames 120
go run ./examples/field --bench --fit --frames 120
go run ./examples/field --hidden --script --size 1280x720 --scale 2 --frames 342 --shot ../susuki/out/view.png
go run ./examples/field --hidden --script --size 1600x900 --scale 2 --fps 120 --frames 120 \
  --video ../susuki/out/play-120.mp4
```

The arena checks movement, collisions, attacks, guarding, hit stop and
spirit. The field pilot visits nine stops. Both report failures through
the exit status. Use `--frames N` for a fixed recording, which may stop
before the checks finish. `--hidden` also exercises MyGo's UI compositor
and needs a desktop GPU. It drives the compositor at the requested
rate (default 60 Hz). The last command records two seconds of game time
as 240 frames at 120 Hz. Omit `--video` to skip encoding. Both
`--frames` and `--shot-frame` count game steps.
`--bench --cpu` runs without a GPU.

For a performance comparison use the same scene and internal resolution
on both engines. The render timer includes visibility, slice preparation,
HUD, upload and waiting for drawing to finish. Simulation is measured
separately. The render timer excludes presentation, readback and encoding.
Benchmarks and their video output always use 60 game steps per second
with one picture per step. On macOS the window submits work directly to
MyGo's Metal queue. Panning reuses the geometry of still objects while
wind and foot pressure change at presentation time. Other desktops
use a software renderer that caches the covered pixels of small stacks.
Use `go test ./examples/field -run '^$' -bench BenchmarkSoftware -benchtime=240x`
with `SUSUKI_ROOT` set to profile the same part of the route.

```sh
go run ./examples/field --bench --scene reel-rain --size 642x362 --frames 240 \
  --video ../susuki/out/rain.mp4 --wav ../susuki/out/rain.wav
go run ./examples/field --bench --size 640x360 --frames 342 --day .8 --fog .4 \
  --shot ../susuki/out/field.png --shot-scale 2
go run ./examples/field --help
```

Video needs ffmpeg. A hidden run records the entire composited view at
`--size`. A benchmark reserves a one-pixel border on each edge for camera
motion and scales the result with `--shot-scale`. WAV records stereo audio
separately. Trailer shots are `reel-open`,
`reel-gate`, `reel-guard`, `reel-whirl`, `reel-gale`, `reel-night`,
`reel-rain`, `reel-fog`, `reel-yard`, `reel-gold`, `reel-lamps` and
`reel-last`. Use `--ui title`, `pause`, `controls`, `options`, `won` or
`lost` for a specific menu. Allow a few frames for it to fade in.

## Change the game

- [session.go](session.go) loads a level and starts a run. Use
  `--level FILE` for an existing JSON level or `--save-level FILE` to
  generate one with [plant.go](plant.go). Levels need a `player` mark.
  Add `bandit` marks for enemies and a `route` for the pilot.
- [fight.go](fight.go), [actors.go](actors.go) and [skills.go](skills.go)
  implement combat. [pilot.go](pilot.go) and [script.go](script.go)
  exercise those rules through the same inputs as a player.
- [window.go](window.go) connects the session to MyGo. [hud.go](hud.go)
  and [sounds.go](sounds.go) turn game state and events into menus and audio.
- [level.go](level.go) reads and writes level data. [meadow.go](meadow.go)
  and [meadow.metal](meadow.metal) draw the ground from the same parameters.
  [menu.go](menu.go), [particles.go](particles.go) and
  [ambience.go](ambience.go) hold Field's menus, effects and weather sounds.
- [spritestack](../../plugins/game/spritestack) loads art and draws the
  scene. [spatial](../../plugins/game/spatial) handles collision,
  [particles](../../plugins/game/particles) advances the emitters and
  [audio](../../plugins/game/audio) mixes the stereo stream.
