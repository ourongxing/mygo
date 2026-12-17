package main

import (
	"image"
	"image/color"
	"math"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/game"
	"github.com/egoist/mygo/plugins/game/spritestack"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCulling(t *testing.T) {
	v := viewer{size: image.Pt(width, height), scene: &spritestack.Canvas{Scene: spritestack.NewScene(spritestack.V{})}, tilt: .5}
	for _, x := range []float64{0, width/2 + 3, 900} {
		v.add(placement{Pos: spritestack.V{float32(x), 0}, Model: &spritestack.Model{}, reach: 5})
	}
	v.prepare()
	if len(v.scene.Objects) != 2 {
		t.Fatal(v.scene.Objects)
	}
	v.focus[0] = 900
	v.prepare()
	if len(v.scene.Objects) != 1 || v.scene.Objects[0].Pos[0] != 900 {
		t.Fatal(v.scene.Objects)
	}
}

func TestCheckout(t *testing.T) {
	root := os.Getenv("SUSUKI_ROOT")
	if root == "" {
		t.Skip("set SUSUKI_ROOT to inspect a local checkout")
	}
	v, err := load(root, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, focus := range [][2]float64{v.level.Focus, v.gate(), v.level.Meadow.Yard} {
		v.focus = focus
		v.prepare()
		if v.quads == 0 || len(v.scene.Objects) >= len(v.items) {
			t.Fatalf("invalid view at %v", focus)
		}
		t.Logf("%v: %d objects, %d quads", focus, len(v.scene.Objects), v.quads)
	}

	v.walking = true
	// The two gate posts are solid, with a clear passage between them.
	v.focus = v.gate()
	v.walk(0, -60)
	if v.focus != [2]float64{1200, 1010} {
		t.Fatal("gate blocked", v.focus)
	}
	v.focus = [2]float64{1172, 1070}
	v.walk(0, -60)
	if math.Abs(v.focus[1]-1050) > 1e-4 {
		t.Fatal("missed gate post", v.focus)
	}
	v.walk(0, -10)
	if v.distance != 0 {
		t.Fatal("feet kept moving against gate post")
	}
	v.focus = [2]float64{}
	v.walk(0, 0)
	if v.focus[0] < 100 || v.focus[1] < 100 {
		t.Fatal("walk mode outside the boundary", v.focus)
	}
	v.bookmark(4)
	v.prepare()
	var canopy bool
	for _, o := range v.scene.Objects {
		canopy = canopy || o.Occluder
	}
	if !canopy || v.scene.Reveal.W <= 0 {
		t.Fatal("missing cutaway")
	}
}

func TestControls(t *testing.T) {
	a := spritestack.NewAtlas(1024, 100)
	poses, err := hiker(a)
	if err != nil {
		t.Fatal(err)
	}
	v := &viewer{size: image.Pt(width, height), scene: spritestack.NewCanvas(a.Image()), poses: poses, angle: math.Pi / 2, tilt: .61}
	v.level.World = [2]float64{640, 640}
	v.level.Focus = [2]float64{320, 320}
	v.level.Meadow.Length = 20
	v.level.Meadow.Stream.Length = 50
	v.focus = v.level.Focus
	tt := ui.NewTester(func() {
		game.View(v).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, width, height)
	tt.Key(0, ui.KeyF)
	tt.Key(0, ui.KeySpace)
	tt.Key(0, ui.KeyN)
	tt.KeyPress(0, ui.KeyW)
	tt.Advance(50 * time.Millisecond)
	if !v.paused || !v.walking || !v.night || len(v.scene.Lights) != 1 {
		t.Fatal("walk, freeze and night keys")
	}
	if v.distance <= 3 || v.focus[0] >= 320 || v.focus[1] != 320 || v.facing != math.Pi/2 {
		t.Fatal(v.focus, v.distance, v.facing)
	}
	if o := v.scene.Objects[0]; o.Model != v.poses[int(v.distance/3)%cycle] {
		t.Fatal("pose did not follow distance")
	}
	tt.KeyRelease(0, ui.KeyW)
	tt.Advance(50 * time.Millisecond)
	if v.distance != 0 || v.quads <= 0 {
		t.Fatal("idle pose")
	}
	// Paint again with the clock frozen and no changes to the camera.
	v.quads = -1
	tt.Advance(50 * time.Millisecond)
	if v.quads != -1 {
		t.Fatal("rebuilt a frozen view")
	}
	tt.Key(0, ui.KeyF)
	tt.Key(0, ui.Key1)
	tt.Key(0, ui.KeyL)
	tt.Advance(50 * time.Millisecond)
	if v.walking || !v.raw || v.focus != v.level.Focus || v.scene.Reveal.W != 0 || v.quads != 0 {
		t.Fatal("switching back to pan")
	}
}

func TestBrush(t *testing.T) {
	var v viewer
	p := spritestack.Object{Model: &spritestack.Model{Count: 30}, Pos: spritestack.V{6, -4}}
	o := p
	v.brush(&o, true, 0)
	if o.Bend[0] <= 0 || o.Bend[1] >= 0 || o.Layers <= 0 || o.Layers >= 30 || p.Model.Count != 30 {
		t.Fatal("grass should bend only in this frame")
	}
	o = p
	o.Pos[0] = 32
	v.brush(&o, true, 0)
	if o.Layers != 0 || o.Model.Count != 30 {
		t.Fatal("distant grass changed")
	}
	v.brush(&o, false, 5)
	if !o.Occluder {
		t.Fatal("object in front")
	}
	v.brush(&o, false, -5)
	if o.Occluder {
		t.Fatal("object behind actor")
	}
}

func TestSize(t *testing.T) {
	for _, bad := range []string{"", "0x100", "-2x2", "640", "2x3x4", "12x", "640x360px"} {
		if _, err := parseSize(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	size, err := parseSize("321x181")
	if err != nil || size.X != 321 || size.Y != 181 {
		t.Fatal(size, err)
	}
	v := viewer{size: size, scene: &spritestack.Canvas{Scene: spritestack.NewScene(spritestack.V{})}, tilt: math.Pi / 6}
	v.add(placement{Pos: spritestack.V{200, 0}, Model: &spritestack.Model{}, reach: 10})
	v.prepare()
	if len(v.scene.Objects) != 0 {
		t.Fatal("object outside the small canvas")
	}
	v.size = image.Pt(960, 540)
	v.prepare()
	if len(v.scene.Objects) != 1 {
		t.Fatal("object missing on the larger canvas")
	}
}

func TestSceneFormat(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.SetRGBA(0, 0, color.RGBA{A: 255})
	if newScene(img, false).Palette() == nil || newScene(img, true).Palette() != nil {
		t.Fatal("only the lit view needs a palette")
	}
	img.SetRGBA(1, 0, color.RGBA{A: 128})
	if newScene(img, false).Palette() != nil {
		t.Fatal("translucent art needs separate color and height passes")
	}
}
