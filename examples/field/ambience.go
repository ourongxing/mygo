package main

import (
	"math"

	"github.com/egoist/mygo/plugins/game/audio"
)

// The listener hears the same gusts that move the grass.
func (a *ambience) fill(dst []float32, s *session, ear vec, level float32) {
	scene := s.game.scene
	a.target = [3]float32{clamp(scene.Wind.Strength) * level, scene.Gust(ear), clamp(scene.Weather.Rain) * level}
	for i := 0; i < len(dst); i += 2 {
		w := a.sample()
		dst[i], dst[i+1] = w[0], w[1]
	}
}

type drop struct{ phase, step, gain, pan float32 }
type ambience struct {
	noise         audio.WhiteNoise
	target, level [3]float32
	sides         [2][4]audio.Filter
	drift         vec
	drops         [12]drop
}

func (a *ambience) sample() vec {
	for i, target := range a.target {
		a.level[i] += float32((target - a.level[i]) * .00012)
	}
	wind, gust, rain := a.level[0], a.level[1], a.level[2]
	var out vec
	if wind <= .001 && rain <= .001 {
		return out
	}
	for i := range out {
		w := a.noise.Next()
		a.drift[i] += float32((float32(a.noise.Next()*14) - a.drift[i]) * .0006)
		pitch := (190 + float32(430*gust)) * (1 + max(-.35, min(.35, a.drift[i])))
		side := &a.sides[i]
		_, low, _ := side[0].Step(w, pitch, .9)
		_, thin, _ := side[1].Step(w, pitch*2.7, .12)
		_, dry, _ := side[2].Step(w, 3400+float32(900*gust), 1.1)
		out[i] = wind * .75 * (low*(.25+1.1*gust) + thin*.035*gust + dry*.22*gust*gust)
		_, band, high := side[3].Step(w, 2300, 1.4)
		out[i] += rain * (band*.3 + high*.06)
	}
	if a.noise.Next() > 1-2*rain*70/audio.SampleRate {
		hz := 1500 + float32(2600*abs(a.noise.Next()))
		k := a.noise.Next()
		k *= k
		d := drop{step: hz / audio.SampleRate * 2 * math.Pi, gain: .02 + float32(.07*float32(k*k)), pan: a.noise.Next()}
		for i := range a.drops {
			if a.drops[i].gain < .0005 {
				a.drops[i] = d
				break
			}
		}
	}
	for i := range a.drops {
		d := &a.drops[i]
		if d.gain < .0005 {
			continue
		}
		d.phase += d.step
		d.gain *= .9955
		s := sin(d.phase) * d.gain
		out[0] += s * (1 - d.pan) * .5
		out[1] += s * (1 + d.pan) * .5
	}
	return out
}
