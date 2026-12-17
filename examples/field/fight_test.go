package main

import (
	"io"
	"os"
	"sync"
	"testing"

	"github.com/egoist/mygo/plugins/game/spritestack"
)

var testArt = sync.OnceValues(func() (*spritestack.Assets, error) {
	a, err := spritestack.Load(os.DirFS(os.Getenv("SUSUKI_ROOT") + "/assets"))
	if err == nil {
		a.Ground = meadowShader
	}
	return a, err
})

func art(t testing.TB) *spritestack.Assets {
	t.Helper()
	if os.Getenv("SUSUKI_ROOT") == "" {
		t.Skip("set SUSUKI_ROOT to play through the supplied assets")
	}
	a, err := testArt()
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func testSession(t testing.TB, args ...string) *session {
	t.Helper()
	c, err := parse(append([]string{"--bench"}, args...), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	s, err := start(c, art(t))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func play(s *session) {
	for n := 0; !s.pilot.done() && n < 3000; n++ {
		s.autoplay()
	}
}

func TestRoute(t *testing.T) {
	s := testSession(t)
	play(s)
	g, p := s.game, s.pilot.(*routePilot)
	if !p.report(false) || g.foes() != 0 || !g.actors[0].alive() || p.frames != 2036 || g.ticks != 3784 || g.frozen != 288 {
		t.Fatalf("%d frames, %d ticks, %d frozen, %d foes, %g health", p.frames, g.ticks, g.frozen, g.foes(), g.actors[0].health)
	}
}

func TestArena(t *testing.T) {
	s := testSession(t, "--scene", "fight-test")
	play(s)
	g, p := s.game, s.pilot.(*script)
	if !p.report(false) || len(p.checks) != 16 || p.frames != 990 || g.ticks != 1882 || g.frozen != 98 {
		t.Fatalf("arena %d frames, %d ticks, %d frozen", p.frames, g.ticks, g.frozen)
	}
}
