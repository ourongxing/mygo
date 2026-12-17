package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"runtime/debug"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/game"
	"github.com/egoist/mygo/plugins/game/gamepad"
	"github.com/egoist/mygo/plugins/game/spritestack"
	"github.com/egoist/mygo/plugins/render"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type view struct {
	s            *session
	renderer     *spritestack.Renderer
	buttons      buttons
	scale, dpi   float32
	hz           float32
	away         bool
	stillSteps   int
	alpha        float64
	dst          ui.Rect
	steps, drawn int
	pending      request
	err          error
	exit         func()
	caption      func(string)
	lastTitle    time.Time
	paints       int
	sound        func(*session)
	previous     spritestack.Motion
	center       vec
	pausedFrame  frozen
	overlay      []spritestack.Quad
}

func newView(s *session, r *spritestack.Renderer) *view {
	scale := float32(s.cfg.scale)
	if scale == 0 {
		scale = 3
		if s.cfg.scene == "fight-test" {
			scale = 2
		}
	}
	return &view{s: s, renderer: r, scale: scale, dpi: 1, drawn: -1}
}

// The game always paints at whole internal pixels. Align the letterbox
// to physical pixels too. Input arrives in the view's local DIPs.
func (v *view) resize(width, height, dpi float32) bool {
	v.dpi = max(dpi, .01)
	w, h := width*v.dpi, height*v.dpi
	size := vec{max(1, min(16384, floor(w/v.scale))), max(1, min(16384, floor(h/v.scale)))}
	dw, dh := min(w, size[0]*v.scale), min(h, size[1]*v.scale)
	v.dst = ui.Rect{X: floor((w-dw)*.5) / v.dpi, Y: floor((h-dh)*.5) / v.dpi, W: dw / v.dpi, H: dh / v.dpi}
	changed := size != v.s.cam.Size
	v.s.follower.Size, v.s.cam.Size = size, size
	return changed
}

func (v *view) finish(err error) {
	v.err = err
	v.pending = quit
	if v.exit != nil {
		v.exit()
	}
}

// In play, use the display clock. Menus need fewer frames while
// the environment stays animated. Hidden runs supply their own clock.
func (v *view) FrameRate() float32 {
	if v.s.cfg.hidden {
		return 0
	}
	fps := v.s.cfg.fps
	if v.away || v.s.hud.screen != playing || fps == 0 && v.stillSteps >= 2*game.Rate {
		if fps == 0 {
			return 30
		}
		return float32(min(30, fps))
	}
	return float32(fps)
}

func (v *view) smooth() bool {
	s := v.s
	// With one paint per update, show the current state immediately.
	// Interpolation deliberately trails by up to one simulation step.
	rate := v.FrameRate()
	return v.hz > game.Rate+.5 && s.reel() == nil && s.hud.screen == playing && (rate == 0 || rate >= game.Rate)
}

// A player standing among sleeping bandits needs only the ambient
// animation. An attack, movement or an alerted enemy wakes the view.
func (v *view) rest(in input) {
	g := v.s.game
	if in != (input{}) || v.s.hud.screen != playing || len(g.gales) > 0 {
		v.stillSteps = 0
		return
	}
	for i := range g.actors {
		a := &g.actors[i]
		if a.alive() && (a.state != idle || a.brain != nil && a.brain.awake) {
			v.stillSteps = 0
			return
		}
	}
	v.stillSteps++
}

func (v *view) Update(in *game.Input) {
	s := v.s
	if v.pending == quit || s.cfg.frames > 0 && v.steps >= s.cfg.frames {
		return
	}
	if v.pending == restart {
		s.cfg.mute = s.hud.muted
		if err := s.begin(s.hud.settings); err != nil {
			v.finish(err)
			return
		}
		v.pending = nothing
	}
	v.away = !s.cfg.hidden && !s.cfg.script && !in.Focused()
	v.center = s.follower.Center
	if v.smooth() {
		v.previous.Capture(s.game.scene)
	} else {
		v.previous = spritestack.Motion{}
	}
	v.shortcuts(in)
	width, height := in.Size()
	v.resize(width, height, v.dpi)
	a, m := v.buttons.read(in, v.dst, s.cam.Size)
	if s.cfg.script {
		if m.Back {
			v.finish(nil)
			return
		}
		s.autoplay()
		m = MenuInput{}
	} else {
		s.manual(a)
	}
	v.rest(a)
	if v.sound != nil {
		v.sound(s)
	}
	s.follow()
	v.steps++
	v.pending = s.menu(m)
	if v.pending == quit {
		v.finish(nil)
	}
}

// Paused menus can still animate, accept input and change the weather.
// Once the picture is steady, leave the last texture on screen.
type frozen struct {
	cam     spritestack.Camera
	day     float32
	weather spritestack.Weather
	pattern spritestack.Pattern
	draw    spritestack.Options
}

func (v *view) frozen() bool {
	s := v.s
	if s.cfg.hidden || s.hud.base() != paused || s.cfg.script {
		v.overlay = v.overlay[:0]
		return false
	}
	scene := s.game.scene
	state := frozen{s.cam, scene.Day, scene.Weather, scene.Pattern, s.cfg.draw}
	if v.pausedFrame == state && len(v.overlay) > 0 && slices.Equal(v.overlay, s.overlay.Quads) {
		return true
	}
	v.pausedFrame = state
	v.overlay = append(v.overlay[:0], s.overlay.Quads...)
	return false
}

func (v *view) Draw(p *ui.Painter, box ui.Rect, alpha float64) {
	if v.err != nil {
		return
	}
	s := v.s
	if s.cfg.hidden {
		v.hz = float32(max(s.cfg.fps, game.Rate))
	} else {
		v.hz = p.RefreshRate()
	}
	resized := v.resize(box.W, box.H, p.Scale())
	if resized || v.drawn < 0 && v.steps == 0 {
		if s.cfg.scene != "fight-test" {
			s.follower.KeepIn(s.game.scene.Size)
		}
		s.cam = s.follower
		s.cam.Center = s.cam.Center.Add(s.cfg.look)
		s.cam.Snap()
		s.overlay.Clear(s.cam)
		if s.reel() == nil {
			// A layout-only repaint must not advance a tip, consume a
			// menu event or change the animation visible on the next step.
			still := *s.hud
			still.draw(&s.overlay, MenuInput{}, s.game)
		}
	}
	advanced := v.steps != v.drawn
	smooth := v.smooth() && v.steps > 0 && !resized
	if (advanced || resized || smooth && v.alpha != alpha) && !v.frozen() {
		v.alpha = alpha
		cam, opt := s.cam, s.cfg.draw
		opt.CacheStill = !s.cfg.hidden || smooth
		if smooth {
			opt.Previous, opt.Alpha = &v.previous, float32(alpha)
			cam.Center = v.center.Add(s.follower.Center.Sub(v.center).Mul(opt.Alpha)).Add(s.cfg.look)
			cam.SnapScreen()
		}
		v.renderer.Prepare(s.game.scene, cam, opt)
		if err := v.renderer.DrawForView(&s.overlay); err != nil {
			v.finish(err)
			return
		}
		v.paints++
	}
	if advanced {
		v.drawn = v.steps
		if !s.cfg.hidden && s.cfg.shot != "" && s.cfg.shotFrame == v.steps && v.steps > 0 {
			if err := v.save(); err != nil {
				v.finish(err)
				return
			}
		}
		if v.steps > 0 && s.cfg.frames == v.steps && !s.cfg.hidden {
			v.finish(nil)
		}
	}
	dst := v.dst
	dst.X += box.X
	dst.Y += box.Y
	p.Fill(box, style.RGB(0, 0, 0), 0)
	p.Image(v.renderer.Picture(), dst, ui.FillBox)
	if v.caption != nil {
		if now := p.Now(); v.lastTitle.IsZero() {
			v.lastTitle = now
		} else if elapsed := now.Sub(v.lastTitle); elapsed >= time.Second {
			if s.hud.base() == paused {
				v.caption("The Field   ·   Paused")
			} else {
				v.caption(fmt.Sprintf("The Field   ·   %.0f HP    %d bandits    %.0f fps    %s", s.game.actors[0].health, s.game.foes(), float64(v.paints)/elapsed.Seconds(), v.renderer.Backend()))
			}
			v.lastTitle, v.paints = now, 0
		}
	}
}
func (v *view) save() error {
	img, err := v.renderer.Read(nil)
	if err != nil {
		return err
	}
	return savePNG(v.s.cfg.shot, img, v.s.cfg.shotScale)
}
func (v *view) content() {
	game.View(v).Style(style.Width(style.Fill), style.Height(style.Fill))
}

func window(s *session, r *spritestack.Renderer) error {
	// The sole Metal renderer has copied the atlases. Release the
	// decoded sheets and startup scratch space before the game loop.
	if r.Backend() == "Metal" {
		s.assets.Atlas, s.assets.Sprites = nil, nil
		debug.FreeOSMemory()
	}
	v := newView(s, r)
	if s.cfg.hidden {
		return v.hidden()
	}
	sound := liveSound(s.cfg.root)
	defer sound.stop()
	v.sound = sound.step
	v.buttons.pads = make(map[*gamepad.Pad]gamepad.State)
	v.exit = mygo.App.Quit
	mygo.App.OnWindowAllClosed(mygo.App.Quit)
	mygo.App.OnQuit(func() { s.hud.settings.flush() })
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title: "The Field", Width: 1200, Height: 675, UseContentSize: true,
			Content: ui.View(v.content),
		})
		v.caption = win.SetTitle
	})
	if err := mygo.App.Run(); err != nil {
		return err
	}
	if v.err != nil {
		return v.err
	}
	if s.cfg.shot != "" && s.cfg.shotFrame == 0 && v.drawn >= 0 {
		return v.save()
	}
	return nil
}

// Exercise game.View and MyGo's compositor without opening windows,
// polling hardware or touching the player's settings. The first paint
// initializes the view's clock before the first fixed update.
func (v *view) hidden() error {
	c := v.s.cfg
	frames := max(1, c.frames)
	fps := max(game.Rate, c.fps)
	// --frames and --shot-frame count game steps, even when the
	// compositor is driven faster than the simulation.
	pictures := (frames*fps + game.Rate - 1) / game.Rate
	shot := (c.shotFrame*fps + game.Rate - 1) / game.Rate
	comp := render.Composition{
		Width: c.size.X, Height: c.size.Y, FPS: float64(fps), Frames: pictures + 1,
		View: func(render.Frame) { v.content() },
	}
	var film *movie
	if c.video != "" {
		var err error
		film, err = openMovie(c.video, comp.Width, comp.Height, fps)
		if err != nil {
			return err
		}
	}
	err := render.Frames(context.Background(), comp, render.Options{Workers: 1}, func(n int, pic *image.RGBA) error {
		if v.err != nil {
			return v.err
		}
		if film != nil && n > 0 { // frame zero only starts the clock
			if _, err := film.input.Write(pic.Pix); err != nil {
				return err
			}
		}
		if c.shot != "" && (shot == n && n > 0 || shot == 0 && n == pictures) {
			return savePNG(c.shot, pic, c.shotScale)
		}
		return nil
	})
	if film != nil {
		err = errors.Join(err, film.close())
	}
	if err != nil {
		return err
	}
	if v.steps != frames {
		return fmt.Errorf("game.View advanced %d steps in %d frames, expected %d steps", v.steps, pictures, frames)
	}
	if c.script && !v.s.pilot.report(true) {
		return errors.New("a check failed")
	}
	fmt.Printf("%d game.View steps, %d output frames at %d Hz, %d world draws, %d x %d px\n", v.steps, pictures, fps, v.paints, c.size.X, c.size.Y)
	return nil
}
