package main

import (
	"errors"
	"math"

	"github.com/egoist/mygo/plugins/game/particles"
	"github.com/egoist/mygo/plugins/game/spritestack"
)

// The scripted test is also a playable yard. Use the same seed and
// placements so wall approaches and attack distances are comparable.
func arenaFight(a *spritestack.Assets) (*fight, error) {
	s := spritestack.NewScene(vec{720, 560})
	mid := s.Focus
	rng := particles.Seed(7)
	put := func(id string, at vec, turn float32) *spritestack.Object {
		d := a.Model(id)
		if d == nil {
			return nil
		}
		o := spritestack.Place(d, mid.Add(at))
		o.Turn, o.Paint, o.Phase = turn, rng.Below(len(d.Paints)), rng.Float()*4
		s.Objects = append(s.Objects, o)
		return &s.Objects[len(s.Objects)-1]
	}
	shrine := put("shrine", vec{0, -70}, 0)
	if shrine == nil {
		shrine = put("apartment", vec{0, -70}, 0)
	}
	if shrine == nil {
		return nil, errors.New("fight-test needs a shrine or apartment")
	}
	if shrine.Model.Solid == (spritestack.Solid{}) {
		shrine.Solid = shrine.Model.Footprint()
	}
	for k := -2; k <= 2; k++ {
		put("fence", vec{float32(k) * 32, 100}, 0)
	}
	for _, at := range []vec{{-70, -30}, {-112, 52}, {236, 96}} {
		put("rock", at, rng.Float()*2*math.Pi)
	}
	put("maple", vec{-150, -92}, 0)
	put("maple", vec{250, -40}, 1)
	put("pine", vec{190, -116}, 0)
	put("pine", vec{-176, 112}, 2)
	put("lantern", vec{-44, -62}, 0)
	put("banner", vec{-64, -104}, 0)
	put("banner", vec{64, -104}, 0)
	put("torii", vec{0, 150}, 0)
	if a.Model("grass") == nil && a.Model("rock") == nil {
		for _, at := range []vec{{-90, -20}, {-96, 64}, {226, 80}, {-150, -92}, {190, -116}} {
			id := "car"
			if at[1] < -90 {
				id = "apartment"
			}
			if o := put(id, at, 0); o != nil && o.Model.Solid == (spritestack.Solid{}) {
				o.Solid = o.Model.Footprint()
			}
		}
	}
	for j := range 20 {
		for i := range 45 {
			at := vec{-212 + float32((float32(i)+float32(rng.Float()*.8))*10), -30 + float32((float32(j)+float32(rng.Float()*.8))*9)}
			turn, size := rng.Float()*2*math.Pi, rng.Float()
			if o := put("grass", at, turn); o != nil {
				tone := spritestack.Noise(at.Add(vec{500, 500}), 90) + (size-.5)*.2
				o.Paint = 0
				if tone > .6 {
					o.Paint = 1
				} else if tone < .4 {
					o.Paint = 2
				}
				o.Model = a.Sized(o.Model, 1.1+size*.5)
				o.Paint %= len(o.Model.Paints)
			}
		}
	}
	for _, at := range []vec{{-204, -58}, {-196, -50}, {-214, -46}, {214, 30}, {222, 40}, {208, 44}, {-190, 150}, {150, 162}, {160, 170}} {
		put("pampas", at, 0)
	}
	(Meadow{Yard: vec{-9000, -9000}, Radius: 1, Period: 1, Half: 1}).apply(s)
	g, err := newFight(a, s, nil)
	if err != nil {
		return nil, err
	}
	g.spawn(swordsman, mid, 0, nil)
	g.spawn(bandit, mid.Add(vec{90, 30}), 1, nil)
	g.actors[1].face = vec{-1, 0}
	g.sync()
	return g, nil
}
