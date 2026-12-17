package main

import (
	"image"
	"io"
	"math"
	"strconv"
	"testing"

	"github.com/egoist/mygo/plugins/game/spritestack"
)

func softwareField(t testing.TB, size string) (*session, *spritestack.Renderer) {
	t.Helper()
	s := testSession(t, "--size", size)
	r, err := spritestack.NewSoftwareRenderer(s.assets)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return s, r
}

// Draw one complete field, including its HUD. The full route and arena
// tests can run on build workers without a Metal device.
func TestFieldFrame(t *testing.T) {
	s, r := softwareField(t, "640x360")
	s.autoplay()
	s.follow()
	stats := r.Prepare(s.game.scene, s.cam, s.cfg.draw)
	if stats.Objects < 1000 || stats.Objects >= len(s.game.scene.Objects) || stats.Slices <= stats.Objects {
		t.Fatalf("unexpected visible geometry %+v", stats)
	}
	s.menu(MenuInput{})
	if len(s.overlay.Quads) == 0 {
		t.Fatal("missing HUD")
	}
	if err := r.Draw(&s.overlay); err != nil {
		t.Fatal(err)
	}
	img, err := r.Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	if img.Rect.Size() != image.Pt(640, 360) || img.RGBAAt(0, 0).A != 255 || img.RGBAAt(0, 0) == img.RGBAAt(320, 170) {
		t.Fatal("empty or incorrectly sized frame")
	}
}

func TestFlags(t *testing.T) {
	for _, args := range [][]string{
		{"--size", "1x0"}, {"--shot-frame", "10"}, {"--hidden", "--bench"},
		{"--day", "NaN"}, {"--look", "1,2,3"}, {"--ui", "missing"},
		{"--fps", "-1"}, {"--hidden", "--fps", "40"}, {"--level", "x", "--save-level", "y"}, {"--wav", "run.wav"},
		{"--hidden", "--frames", strconv.Itoa(math.MaxInt)}, {"--bench", "--fps", "120"}, {"--video", "run.mp4"},
	} {
		if _, err := parse(args, io.Discard); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
	if c, err := parse([]string{"--hidden", "--fps", "120", "--frames", "60", "--video", "run.mp4"}, io.Discard); err != nil || c.fps != 120 || c.frames != 60 || c.video != "run.mp4" {
		t.Fatalf("hidden video flags: %+v, %v", c, err)
	}
}

// The same scripted route as --bench, suitable for CPU and allocation
// profiles. Use -benchtime=240x to compare the same segment across builds.
func BenchmarkSoftware(b *testing.B) {
	s, r := softwareField(b, "960x540")
	b.ReportAllocs()
	for b.Loop() {
		s.autoplay()
		s.follow()
		r.Prepare(s.game.scene, s.cam, s.cfg.draw)
		if err := r.Draw(nil); err != nil {
			b.Fatal(err)
		}
	}
}
