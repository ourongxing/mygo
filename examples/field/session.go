package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/plugins/game/spritestack"
)

const defaultTiltDegrees float32 = 48.590378

// Field art has one screen pixel per layer at the default tilt.
func newFieldCamera(width, height int, degrees float32) spritestack.Camera {
	c := spritestack.NewCamera(width, height, float64(max(10, min(90, degrees))*float32(math.Pi/180)))
	c.Rise /= float32(math.Sqrt(1 - .75*.75))
	if math.Abs(float64(degrees-defaultTiltDegrees)) < .01 {
		c.Squash, c.Rise = .75, 1
	}
	return c
}

// The same session drives a game.View and the offscreen benchmark.
// The camera follows at 60 Hz, independently of combat's 120 Hz clock.
type session struct {
	cfg           config
	assets        *spritestack.Assets
	level         *Level
	game          *fight
	pilot         pilot
	hud           *hud
	follower, cam spritestack.Camera
	beside        vec
	overlay       spritestack.Overlay
}

func start(c config, a *spritestack.Assets) (*session, error) {
	s := &session{cfg: c, assets: a}
	var err error
	if c.scene != "fight-test" {
		s.level, err = loadField(c, a)
		if err != nil {
			return nil, err
		}
	}
	opts := defaults()
	if !c.bench && !c.script && !c.hidden {
		if dir, e := os.UserConfigDir(); e == nil {
			opts = loadSettings(filepath.Join(dir, "mygo-field", "settings.json"))
		}
	}
	if err = s.begin(opts); err != nil {
		return nil, err
	}
	return s, nil
}

func loadField(c config, a *spritestack.Assets) (*Level, error) {
	if c.level != "" {
		return ReadLevel(os.DirFS(filepath.Dir(c.level)), filepath.Base(c.level))
	}
	if c.saveLevel == "" {
		l, err := ReadLevel(os.DirFS(c.root), "levels/field.json")
		if !errors.Is(err, fs.ErrNotExist) || c.scene != "field" {
			return l, err
		}
	}
	l, err := plant(a, 7)
	if err != nil {
		return nil, err
	}
	if c.saveLevel != "" {
		b, err := json.Marshal(l)
		if err != nil {
			return nil, err
		}
		if err = os.MkdirAll(filepath.Dir(c.saveLevel), 0755); err != nil {
			return nil, err
		}
		if err = os.WriteFile(c.saveLevel, b, 0644); err != nil {
			return nil, err
		}
		fmt.Println("level written to", c.saveLevel)
	}
	return l, nil
}

func (s *session) begin(opts settings) error {
	c := s.cfg
	var g *fight
	var p pilot
	var err error
	first := playing
	if c.scene == "fight-test" {
		g, err = arenaFight(s.assets)
		p = testPilot()
	} else {
		g, err = fieldFight(s.assets, s.level)
		if err != nil {
			return err
		}
		if shot, ok := strings.CutPrefix(c.scene, "reel-"); ok {
			p, err = newReel(shot, g)
			opts.Music = 0
		} else {
			p = walk(s.level.Marks["route"])
			if c.ui != "" && s.game == nil {
				first = screen(c.ui)
			} else if !c.bench && !c.script && s.game == nil {
				first = title
			}
		}
	}
	if err != nil {
		return err
	}
	scene := g.scene
	if c.day >= 0 {
		scene.Day, scene.DaySecs = float32(c.day), 0
	}
	if c.rain >= 0 {
		scene.Weather.Rain = float32(c.rain)
	}
	if c.fog >= 0 {
		scene.Weather.Fog = float32(c.fog)
	}
	if c.steps > 0 {
		scene.Steps = float32(c.steps)
	}
	switch c.dither {
	case "noise":
		scene.Pattern = spritestack.Speckle
	case "fine":
		scene.Pattern = spritestack.Fine
	case "coarse":
		scene.Pattern = spritestack.Coarse
	}
	if s.game != nil {
		old := s.game.scene
		if old.Day >= 0 {
			scene.Day = old.Day
		}
		scene.Weather, scene.Pattern, scene.Steps = old.Weather, old.Pattern, old.Steps
	}
	s.game, s.pilot, s.hud = g, p, newHUD(first, opts, g)
	s.hud.muted = c.mute
	w, h := c.size.X, c.size.Y
	if c.fit {
		w = int(math.Ceil(float64(scene.Size[0]))) + 64
		h = int(math.Ceil(float64(scene.Size[1]*.75))) + 320
		if w > 16384 || h > 16384 || w <= 0 || h <= 0 {
			return errors.New("world too large for --fit")
		}
	}
	s.follower = newFieldCamera(w, h, float32(c.tilt))
	s.follower.Center = scene.Focus
	s.follower.Angle = float32(c.turn) * float32(math.Pi/180)
	s.cam = s.follower
	return nil
}

func (s *session) reel() *reel {
	r, _ := s.pilot.(*reel)
	return r
}

// Keep windowed playback and offscreen runs on the same simulation step.
func (s *session) autoplay() {
	dt := frameTime
	if r := s.reel(); r != nil {
		dt = r.pace / 60
	}
	s.game.scene.Update(dt)
	s.pilot.frame(s.game, s.follower.Angle, dt)
}

func (s *session) manual(in input) {
	g, h := s.game, s.hud
	if h.base() == paused {
		return
	}
	g.scene.Update(frameTime)
	if h.base() == title {
		return
	}
	if h.screen != playing {
		in = input{}
	}
	g.update(in, s.follower.Angle, frameTime)
	if !h.settings.Shake {
		g.scene.Shake.Amount, g.scene.Shake.Offset = 0, vec{}
	}
	if g.foes() == 0 {
		h.quiet += frameTime
	} else {
		h.quiet = 0
	}
}

func (s *session) follow() {
	scene := s.game.scene
	s.follower.Follow(s.game.focus(), frameTime)
	if s.cfg.scene != "fight-test" {
		s.follower.KeepIn(scene.Size)
	}
	c := s.follower
	s.beside = vec{}
	if r := s.reel(); r != nil {
		c.Center, c.Angle = r.center, r.angle
		s.beside = c.Snap()
	} else if s.cfg.fit {
		c.Center, c.Angle = scene.Size.Mul(.5).Sub(vec{0, 100}), 0
	} else {
		c.Center = c.Center.Add(s.cfg.look)
		c.Snap()
	}
	if !s.cfg.noShake {
		c.Shake = scene.Shake.Offset
	}
	s.cam = c
}

func (s *session) menu(in MenuInput) request {
	s.overlay.Clear(s.cam)
	if s.reel() != nil {
		return nothing
	}
	in.DT = frameTime
	return s.hud.draw(&s.overlay, in, s.game)
}
