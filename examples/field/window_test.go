package main

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/game/gamepad"
	"github.com/egoist/mygo/plugins/game/spritestack"
	"github.com/egoist/mygo/ui"
)

// A tiny field exercises gameplay and the real view without depending on
// an external checkout, a GPU, a controller or the player's settings.
func smallSession(t *testing.T) *session {
	t.Helper()
	tex := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for i := range tex.Pix {
		tex.Pix[i] = 255
	}
	sheet := &spritestack.Sheet{FrameW: 2, FrameH: 2, Anims: map[string]*spritestack.Anim{"idle": {Frames: 1, Dirs: 1, FPS: 3}}}
	a := &spritestack.Assets{Atlas: tex, Sprites: tex, Sheets: map[string]*spritestack.Sheet{"swordsman": sheet, "bandit": sheet}}
	s := &session{
		cfg:    config{scene: "field", hidden: true, scale: 2, tilt: 30, size: image.Pt(320, 180), day: -1, rain: -1, fog: -1},
		assets: a,
		level:  &Level{Size: vec{900, 900}, Focus: vec{450, 450}, Marks: map[string][]vec{"player": {{450, 450}}, "bandit": {{120, 120}}}},
	}
	if err := s.begin(defaults()); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestWindowInput(t *testing.T) {
	s := smallSession(t)
	r, err := spritestack.NewSoftwareRenderer(s.assets)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	v := newView(s, r)
	tt := ui.NewTester(v.content, 640, 360)
	defer tt.Close()
	tt.Frame()
	tap := func(key ui.Key) { tt.KeyPress(0, key); tt.KeyRelease(0, key); tt.Frame() }
	screenIs := func(want screen) {
		t.Helper()
		if s.hud.screen != want || v.err != nil {
			t.Fatalf("screen %q, want %q, error %v", s.hud.screen, want, v.err)
		}
	}
	screenIs(title)
	tt.Advance(180 * time.Millisecond)
	tt.ClickAt(ui.Point{X: 320, Y: 162})
	tt.Frame()
	screenIs(playing)
	before := s.game.actors[0].pos
	tt.KeyPress(0, ui.KeyW)
	tt.Advance(80 * time.Millisecond)
	tt.KeyRelease(0, ui.KeyW)
	if after := s.game.actors[0].pos; after[1] >= before[1] {
		t.Fatalf("no movement from %v to %v", before, after)
	}
	tt.CodeDown(ui.Shift, ui.CodeShiftLeft)
	tt.CodeUp(0, ui.CodeShiftLeft)
	tt.Frame()
	if s.game.actors[0].state != dash {
		t.Fatalf("shift did not dash, state %v", s.game.actors[0].state)
	}
	tap(ui.KeyEscape)
	screenIs(paused)
	frozen, clock := s.game.ticks, s.game.scene.Time
	tap(ui.KeyDown)
	tap(ui.KeyEnter)
	screenIs(controls)
	tap(ui.KeyEscape)
	screenIs(paused)
	tap(ui.KeyDown)
	tap(ui.KeyEnter)
	screenIs(options)
	tap(ui.KeyLeft)
	if s.hud.settings.Master != .95 {
		t.Fatalf("volume %g", s.hud.settings.Master)
	}
	tap(ui.KeyEscape)
	tap(ui.KeyB)
	if s.game.ticks != frozen || s.game.scene.Time != clock {
		t.Fatal("simulation advanced while paused")
	}
	old := s.game
	tap(ui.KeyDown)
	tap(ui.KeyEnter)
	screenIs(playing)
	if s.game == old || s.game.scene.Weather.Rain == 0 || s.hud.settings.Master != .95 || s.game.actors[0].pos != before {
		t.Fatal("restart must reset combat and preserve weather and settings")
	}
	tt.ClickAt(ui.Point{X: 50, Y: 60})
	tt.Frame()
	if s.game.actors[0].state != slash {
		t.Fatalf("click did not strike, state %v", s.game.actors[0].state)
	}
}

func TestEndingScreens(t *testing.T) {
	for i, want := range []screen{lost, won} {
		s := smallSession(t)
		s.hud.show(playing)
		s.game.actors[i].enter(dead)
		for range 100 {
			s.manual(input{})
			s.menu(MenuInput{})
		}
		if s.hud.screen != want || s.menu(MenuInput{Accept: true}) != restart {
			t.Errorf("expected %s and a restart action, got %s", want, s.hud.screen)
		}
	}
}
func TestPad(t *testing.T) {
	var b buttons
	var state gamepad.State
	state.Axes[gamepad.LeftY] = 1
	state.Axes[gamepad.LeftX] = .1
	state.Buttons[gamepad.LeftTrigger] = .6
	state.Buttons[gamepad.South] = 1
	check := func(old gamepad.State, first bool) {
		t.Helper()
		var a input
		var m MenuInput
		b.pad(state, old, &a, &m)
		b.stickMenu(a.move, &m)
		if a.move != (vec{0, 1}) || a.slash != first || a.skills[2] != first || m.Down != first || m.Accept != first {
			t.Fatalf("pad edges %+v, %+v", a, m)
		}
	}
	check(gamepad.State{}, true)
	check(state, false)
}

func TestSaveSettings(t *testing.T) {
	file := filepath.Join(t.TempDir(), "subdir", "settings.json")
	opts := loadSettings(file)
	opts.Known[1], opts.Music, opts.Shake = true, .2, false
	opts.changed()
	opts.tick(.6)
	if got := loadSettings(file); got != opts {
		t.Fatalf("saved %+v, got %+v", opts, got)
	}
}
func TestWindowPacing(t *testing.T) {
	s := smallSession(t)
	s.cfg.hidden = false
	v := newView(s, nil)
	v.hz = 160
	if v.FrameRate() != 30 || v.smooth() {
		t.Fatal("title should run at menu rate")
	}
	s.hud.show(playing)
	if v.FrameRate() != 0 || !v.smooth() {
		t.Fatal("playing should follow the display")
	}
	v.hz = 60
	if v.smooth() {
		t.Fatal("60 Hz should show the latest state without interpolation lag")
	}
	v.hz = 160
	for range 120 {
		v.rest(input{})
	}
	if v.FrameRate() != 30 || v.smooth() {
		t.Fatal("standing still did not reduce the rate")
	}
	s.cfg.fps = 80
	if v.FrameRate() != 80 {
		t.Fatal("explicit play rate was overridden")
	}
	s.cfg.fps = 0
	v.rest(input{move: vec{1, 0}})
	if v.FrameRate() != 0 {
		t.Fatal("movement did not wake the view")
	}
	s.game.actors[1].brain.awake = true
	for range 120 {
		v.rest(input{})
	}
	if v.FrameRate() != 0 {
		t.Fatal("throttled in combat")
	}
	v.away = true
	if v.FrameRate() != 30 || v.smooth() {
		t.Fatal("unfocused window still interpolating")
	}
}

// Run the same half-second of player movement with several display
// clocks, including one that isn't a multiple of the simulation rate.
func TestHighRefreshPlay(t *testing.T) {
	var end vec
	for _, hz := range []int{60, 80, 120, 160} {
		s := smallSession(t)
		s.hud.show(playing)
		s.cfg.fps, s.cfg.script = hz, true
		s.pilot = walk([]vec{{700, 450}})
		r, err := spritestack.NewSoftwareRenderer(s.assets)
		if err != nil {
			t.Fatal(err)
		}
		v := newView(s, r)
		rec := ui.NewRecorder(v.content, ui.RecorderOptions{Width: 160, Height: 90, FrameRate: float64(hz)})
		for i := 0; i <= hz/2; i++ {
			rec.Frame(time.Second*time.Duration(i)/time.Duration(hz), nil)
		}
		rec.Close()
		r.Close()
		if v.err != nil || v.steps != 30 || s.game.ticks != 60 || v.paints < hz/2-1 {
			t.Fatalf("%d Hz: %d pictures, %d steps, %d ticks, error %v", hz, v.paints, v.steps, s.game.ticks, v.err)
		}
		at := s.game.actors[0].pos
		if hz == 60 {
			end = at
		}
		if at != end || at[0] <= 450 {
			t.Fatalf("%d Hz: player at %v, expected %v after moving right", hz, at, end)
		}
	}
}

func TestPausedTexture(t *testing.T) {
	s := smallSession(t)
	s.cfg.hidden = false
	v := newView(s, nil)
	s.hud.show(paused)
	s.menu(MenuInput{})
	if v.frozen() || !v.frozen() {
		t.Fatal("expected to reuse the second paused frame")
	}
	s.game.scene.Weather.Rain = 1
	if v.frozen() {
		t.Fatal("weather change did not repaint")
	}
	s.overlay.Quads[0].Color[0]++
	if v.frozen() {
		t.Fatal("menu animation did not repaint")
	}
	s.cam.Size[0]++
	if v.frozen() {
		t.Fatal("size change did not repaint")
	}
	s.hud.show(playing)
	if v.frozen() {
		t.Fatal("resumed game did not repaint")
	}
}
