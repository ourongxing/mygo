package main

import (
	"encoding/json"
	"fmt"
	"io/fs"

	"github.com/egoist/mygo/plugins/game/spatial"
	"github.com/egoist/mygo/plugins/game/spritestack"
)

// Level is Susuki's editable level format. Placements are arrays of
// id index, x, y, turn, paint, then optional sway, altitude, scale and phase.
type Level struct {
	Size    vec                 `json:"world"`
	Focus   vec                 `json:"focus"`
	Wind    spritestack.Wind    `json:"wind"`
	Meadow  *Meadow             `json:"meadow,omitempty"`
	Day     *float32            `json:"day,omitempty"`
	DaySecs float32             `json:"day_secs"`
	Lights  []spritestack.Light `json:"lights"`
	Weather spritestack.Weather `json:"weather"`
	IDs     []string            `json:"ids"`
	Objects [][]float32         `json:"objects"`
	Marks   map[string][]vec    `json:"marks"`
	Walls   []spatial.Wall      `json:"walls"`
}

func ReadLevel(files fs.FS, name string) (*Level, error) {
	level := Level{Wind: spritestack.DefaultWind()}
	data, err := fs.ReadFile(files, name)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &level); err != nil {
		return nil, err
	}
	return &level, nil
}

// makeScene resolves all references. Multiple scenes from a level can play
// independently (for example, to restart a run).
func (l *Level) makeScene(a *spritestack.Assets) (*spritestack.Scene, error) {
	if l.Size[0] <= 0 || l.Size[1] <= 0 {
		return nil, fmt.Errorf("invalid world size %v", l.Size)
	}
	if m := l.Meadow; m != nil && (m.Period <= 0 || m.Stream != nil && m.Stream.Period <= 0) {
		return nil, fmt.Errorf("invalid path or stream period")
	}
	defs := make([]*spritestack.Model, len(l.IDs))
	for i, id := range l.IDs {
		d := a.Model(id)
		if d == nil {
			return nil, fmt.Errorf("missing object %q", id)
		}
		defs[i] = d
	}
	s := spritestack.NewScene(l.Size)
	s.Objects = make([]spritestack.Object, len(l.Objects))
	for i, r := range l.Objects {
		if len(r) < 5 || len(r) > 9 || r[0] != floor(r[0]) || r[0] < 0 || r[0] >= float32(len(defs)) {
			return nil, fmt.Errorf("invalid object %d", i)
		}
		d := defs[int(r[0])]
		if r[4] != floor(r[4]) || r[4] < 0 || r[4] >= float32(len(d.Paints)) {
			return nil, fmt.Errorf("invalid paint for object %d (%s)", i, d.ID)
		}
		o := spritestack.Place(d, vec{r[1], r[2]})
		o.Turn, o.Paint = r[3], int(r[4])
		for n, p := range []*float32{&o.Sway, &o.Alt, &o.Scale, &o.Phase} {
			if n+5 < len(r) {
				*p = r[n+5]
			}
		}
		if o.Scale <= 0 || o.Scale > 64 {
			return nil, fmt.Errorf("invalid scale for object %d", i)
		}
		s.Objects[i] = o
	}
	s.Focus, s.Wind, s.Weather = l.Focus, l.Wind, l.Weather
	if l.Day != nil {
		s.Day = *l.Day - floor(*l.Day)
	}
	if l.Meadow != nil {
		l.Meadow.apply(s)
	}
	s.DaySecs = l.DaySecs
	s.Lights = append(s.Lights, l.Lights...)
	for i, w := range l.Walls {
		if w.Z[0] >= w.Z[1] || w.R <= 0 && (w.Half[0] <= 0 || w.Half[1] <= 0) {
			return nil, fmt.Errorf("invalid wall %d", i)
		}
	}
	return s, nil
}

// extractLevel extracts the static scene. Add game-specific marks and extra
// walls to the returned level before saving it.
func extractLevel(s *spritestack.Scene, meadow *Meadow) *Level {
	l := &Level{Size: s.Size, Focus: s.Focus, Wind: s.Wind, Weather: s.Weather, Meadow: meadow, DaySecs: s.DaySecs,
		Marks: make(map[string][]vec), Lights: append([]spritestack.Light{}, s.Lights...), Walls: []spatial.Wall{}, IDs: []string{}, Objects: [][]float32{}}
	if s.Day >= 0 {
		d := s.Day
		l.Day = &d
	}
	ids := make(map[string]int)
	for _, o := range s.Objects {
		if o.Moving {
			continue
		}
		n, ok := ids[o.Model.ID]
		if !ok {
			n = len(l.IDs)
			ids[o.Model.ID] = n
			l.IDs = append(l.IDs, o.Model.ID)
		}
		r := []float32{float32(n), o.Pos[0], o.Pos[1], o.Turn, float32(o.Paint), o.Sway, o.Alt, o.Scale, o.Phase}
		for _, v := range [...]float32{0, 1, 0, -1} {
			if r[len(r)-1] != v {
				break
			}
			r = r[:len(r)-1]
		}
		l.Objects = append(l.Objects, r)
	}
	return l
}
