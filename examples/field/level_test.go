package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestFieldData(t *testing.T) {
	a := art(t)
	level, err := ReadLevel(os.DirFS(os.Getenv("SUSUKI_ROOT")), "levels/field.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := level.makeScene(a)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("atlas %v, sprites %v, %d objects", a.Atlas.Rect.Size(), a.Sprites.Rect.Size(), len(s.Objects))
	if len(s.Objects) != 34061 || len(a.Sheets) != 8 || len(s.Collision(level.Walls).Walls) != 634 {
		t.Fatal("wrong Field geometry")
	}
	saved := extractLevel(s, level.Meadow)
	saved.Marks, saved.Walls = level.Marks, level.Walls
	b, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	var again Level
	if err = json.Unmarshal(b, &again); err != nil {
		t.Fatal(err)
	}
	copyScene, err := again.makeScene(a)
	if err != nil {
		t.Fatal(err)
	}
	if len(copyScene.Objects) != len(s.Objects) {
		t.Fatal("missing objects")
	}
	for i, o := range s.Objects {
		if copyScene.Objects[i] != o {
			t.Fatalf("changed placement %d", i)
		}
	}
}
