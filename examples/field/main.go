package main

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/plugins/game"
	"github.com/egoist/mygo/plugins/game/spritestack"
)

type config struct {
	root, assets, sprites, level, saveLevel            string
	scene, ui, dither                                  string
	bench, compare, fit, script, noShake, mute, hidden bool
	software                                           bool
	draw                                               spritestack.Options
	frames, shotFrame, scale, shotScale, fps           int
	size                                               image.Point
	look                                               vec
	shot, video, wav, out                              string
	day, rain, fog, steps, turn, tilt                  float64
}

func defaultRoot() string {
	if path := os.Getenv("SUSUKI_ROOT"); path != "" {
		return path
	}
	for _, dir := range []string{"../susuki", ".", "../../../susuki"} {
		if _, err := os.Stat(filepath.Join(dir, "assets", "objects.json")); err == nil {
			return dir
		}
	}
	return "../susuki"
}

func parse(args []string, out io.Writer) (config, error) {
	c := config{size: image.Pt(960, 540)}
	f := flag.NewFlagSet("field", flag.ContinueOnError)
	f.SetOutput(out)
	f.Usage = func() {
		fmt.Fprintln(out, "Field on MyGo. Move with WASD or arrows. Strike J or left click, dash Space/R, guard F or right click, whirl Q, gale E. Esc pauses.")
		fmt.Fprintln(out, "Use --bench for an offscreen playthrough or --bench --scene fight-test for the scripted checks.")
		f.PrintDefaults()
	}
	f.StringVar(&c.root, "root", defaultRoot(), "Susuki data directory (SUSUKI_ROOT)")
	f.StringVar(&c.assets, "assets", "", "override the stack assets directory")
	f.StringVar(&c.sprites, "sprites", "", "override the directory containing sprites.json")
	f.StringVar(&c.scene, "scene", "field", "field, fight-test or reel-NAME")
	f.StringVar(&c.level, "level", "", "play another level file")
	f.StringVar(&c.saveLevel, "save-level", "", "plant the field and write a level file")
	f.StringVar(&c.ui, "ui", "", "title, playing, pause, options, controls, won or lost")
	f.BoolVar(&c.bench, "bench", false, "play offscreen, check the outcome and print timings")
	f.BoolVar(&c.software, "cpu", false, "draw on the CPU even if Metal is available")
	f.BoolVar(&c.hidden, "hidden", false, "exercise game.View offscreen without a window (default 60 Hz)")
	f.BoolVar(&c.compare, "compare", false, "draw and compare every supplied reference picture")
	f.StringVar(&c.out, "out", "", "write --compare pictures into this directory")
	f.BoolVar(&c.fit, "fit", false, "show the whole world in the benchmark")
	f.BoolVar(&c.script, "script", false, "use the pilot in a window")
	f.BoolVar(&c.noShake, "no-shake", false, "keep the camera steady during hits")
	f.BoolVar(&c.mute, "mute", false, "start the window muted")
	f.BoolVar(&c.draw.BottomUp, "bottom-up", false, "draw stacks from the bottom")
	f.BoolVar(&c.draw.NoLight, "no-light", false, "disable lighting and halos")
	f.BoolVar(&c.draw.NoOutline, "no-outline", false, "disable outlines")
	f.Float64Var(&c.day, "day", -1, "freeze time of day at a fraction of a day")
	f.Float64Var(&c.rain, "rain", -1, "rain intensity from 0 to 1")
	f.Float64Var(&c.fog, "fog", -1, "fog intensity from 0 to 1")
	f.StringVar(&c.dither, "dither", "", "noise, fine or coarse")
	f.Float64Var(&c.steps, "light-steps", 0, "brightness levels from 2 to 16")
	f.Float64Var(&c.turn, "turn", 0, "camera rotation in degrees")
	f.Float64Var(&c.tilt, "tilt", 0, "camera elevation in degrees, 10 to 90")
	f.IntVar(&c.scale, "scale", 0, "window pixels per picture pixel")
	f.IntVar(&c.fps, "fps", 0, "window presentation rate rounded up to a display divisor (0 follows the display), or hidden test rate")
	f.IntVar(&c.frames, "frames", 0, "play exactly N game steps (60 per second) instead of stopping when done")
	f.StringVar(&c.shot, "shot", "", "save a PNG")
	f.IntVar(&c.shotFrame, "shot-frame", 0, "save the given frame (counting from 1) instead of the last")
	f.IntVar(&c.shotScale, "shot-scale", 1, "integer scale for PNG and video output")
	f.StringVar(&c.video, "video", "", "record with ffmpeg at 60 Hz in --bench or at --fps in --hidden")
	f.StringVar(&c.wav, "wav", "", "record stereo sound to WAV in --bench")
	f.Func("size", "internal resolution WxH (default 960x540 in --bench)", func(s string) error {
		x, y, ok := strings.Cut(s, "x")
		w, e := strconv.Atoi(x)
		h, e2 := strconv.Atoi(y)
		if !ok || e != nil || e2 != nil || w < 1 || h < 1 || w > 16384 || h > 16384 {
			return errors.New("expected WxH, both in 1..16384")
		}
		c.size = image.Pt(w, h)
		return nil
	})
	f.Func("look", "offset the camera by X,Y world pixels", func(s string) error {
		a, b, ok := strings.Cut(s, ",")
		x, e := strconv.ParseFloat(a, 32)
		y, e2 := strconv.ParseFloat(b, 32)
		if !ok || e != nil || e2 != nil || !finite(x) || !finite(y) {
			return errors.New("expected X,Y")
		}
		c.look = vec{float32(x), float32(y)}
		return nil
	})
	if err := f.Parse(args); err != nil {
		return c, err
	}
	if f.NArg() > 0 {
		return c, fmt.Errorf("unexpected argument %q", f.Arg(0))
	}
	switch screen(c.ui) {
	case "", title, playing, paused, options, controls, won, lost:
	default:
		return c, fmt.Errorf("unknown screen %q", c.ui)
	}
	switch c.dither {
	case "", "noise", "fine", "coarse":
	default:
		return c, fmt.Errorf("unknown dither pattern %q", c.dither)
	}
	if c.scene != "field" && c.scene != "fight-test" && !strings.HasPrefix(c.scene, "reel-") {
		return c, fmt.Errorf("unknown scene %q", c.scene)
	}
	if strings.HasPrefix(c.scene, "reel-") {
		c.script = true
	}
	if c.frames < 0 || c.shotFrame < 0 || c.frames > 0 && c.shotFrame > c.frames || c.shotFrame > 0 && c.shot == "" {
		return c, errors.New("invalid frame count or shot frame")
	}
	if c.fps < 0 || c.fps > 1000 || c.hidden && c.fps > 0 && c.fps < game.Rate {
		return c, errors.New("use --fps 0 for automatic, 1..1000 in a window or 60..1000 with --hidden")
	}
	if c.fps != 0 && (c.bench || c.compare) {
		return c, errors.New("--fps applies to a window or --hidden")
	}
	if c.hidden && c.frames > (math.MaxInt-game.Rate)/max(game.Rate, c.fps) {
		return c, errors.New("too many pictures for --hidden")
	}
	if c.scale < 0 || c.scale > 32 || c.shotScale < 1 || c.shotScale > 32 {
		return c, errors.New("invalid scale")
	}
	if c.bench && c.hidden {
		return c, errors.New("choose one of --bench and --hidden")
	}
	if c.hidden && c.shotFrame > max(1, c.frames) {
		return c, errors.New("shot frame exceeds hidden run length")
	}
	if c.level != "" && c.saveLevel != "" {
		return c, errors.New("choose one of --level and --save-level")
	}
	if c.scene != "field" && (c.level != "" || c.saveLevel != "") {
		return c, errors.New("level options require --scene field")
	}
	if c.video != "" && (!c.bench && !c.hidden || c.compare) {
		return c, errors.New("--video requires --bench or --hidden")
	}
	if !c.bench && (c.wav != "" || c.fit) {
		return c, errors.New("--wav and --fit require --bench")
	}
	for _, v := range []float64{c.day, c.rain, c.fog, c.turn, c.tilt, c.steps} {
		if !finite(v) {
			return c, errors.New("scene settings must be finite")
		}
	}
	if c.assets == "" {
		c.assets = filepath.Join(c.root, "assets")
	}
	if c.tilt == 0 {
		c.tilt = 30
		if c.scene == "fight-test" {
			c.tilt = float64(defaultTiltDegrees)
		}
	}
	return c, nil
}
func finite(x float64) bool { return !math.IsNaN(x) && math.Abs(x) <= math.MaxFloat32 }

func (c config) loadArt() (*spritestack.Assets, error) {
	dir := os.DirFS(c.assets)
	if c.sprites != "" {
		return spritestack.LoadWithSprites(dir, os.DirFS(c.sprites))
	}
	if _, err := fs.Stat(dir, "sprites/sprites.json"); errors.Is(err, fs.ErrNotExist) {
		return spritestack.LoadWithSprites(dir, os.DirFS(filepath.Join(c.root, "assets", "sprites")))
	}
	return spritestack.Load(dir)
}

func execute(c config) error {
	a, err := c.loadArt()
	if err != nil {
		return fmt.Errorf("load art from %s (set --root to your Susuki checkout): %w", c.assets, err)
	}
	a.Ground = meadowShader
	renderer := spritestack.NewRenderer
	if c.software {
		renderer = spritestack.NewSoftwareRenderer
	}
	r, err := renderer(a)
	if err != nil {
		return err
	}
	defer r.Close()
	if c.compare {
		return compare(c, r, a)
	}
	s, err := start(c, a)
	if err != nil {
		return err
	}
	if c.bench {
		return benchmark(s, r)
	}
	return window(s, r)
}

func main() {
	c, err := parse(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err == nil {
		err = execute(c)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "field:", err)
		os.Exit(1)
	}
}
