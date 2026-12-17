package main

import (
	"math"
	"sync"

	gameaudio "github.com/egoist/mygo/plugins/game/audio"
)

// Fight and menu sounds are synthesized once. No files are needed for
// these effects, even in a game without a soundtrack.
const hz = gameaudio.SampleRate
const tau float32 = 2 * math.Pi

type clip []float32

func synth(seconds float32, sample func(float32) float32) clip {
	n := int(seconds * hz)
	c := make(clip, n)
	for i := range c {
		edge := min(1, float32(i)/60, float32(n-i)/400)
		c[i] = max(-1, min(1, sample(float32(i)/hz)*edge))
	}
	return c
}
func exp(x float32) float32 { return float32(math.Exp(float64(x))) }
func swell(t, at, fall float32) float32 {
	if t < at {
		v := t / at
		return v * v
	}
	return exp(-(t - at) * fall)
}
func band(f *gameaudio.Filter, x, pitch, damp float32) float32 {
	_, v, _ := f.Step(x, pitch, damp)
	return v
}
func air(seconds, at, fall, low, high, damp float32, noise gameaudio.WhiteNoise) clip {
	var f gameaudio.Filter
	return synth(seconds, func(t float32) float32 {
		s := swell(t, at, fall)
		return band(&f, noise.Next(), low+float32((high-low)*s), damp) * s
	})
}
func steel(seconds, base, fall, bite float32, noise gameaudio.WhiteNoise) clip {
	partials := [...]vec{{1, .5}, {1.483, .42}, {2.114, .34}, {2.76, .3}, {3.91, .22}, {5.37, .14}}
	return synth(seconds, func(t float32) float32 {
		var ring float32
		for _, p := range partials {
			ring += sin(t*base*p[0]*tau) * p[1] * exp(-t*fall*(.5+p[0]*.5))
		}
		return ring*.45 + noise.Next()*bite*exp(-t*160)
	})
}
func thump(seconds, from, to, fall, crack float32, noise gameaudio.WhiteNoise) clip {
	var f gameaudio.Filter
	var phase float32
	return synth(seconds, func(t float32) float32 {
		phase += float32((to + float32((from-to)*exp(-t*30))) / hz * tau)
		wet := band(&f, noise.Next(), 1900-1200*min(t*12, 1), .8)
		return sin(phase)*.8*exp(-t*fall) + wet*crack*exp(-t*38)
	})
}

type bank struct {
	swing, foe, hit, kill, hurt, clang, dash, whirl, gale, guard, parry, refused, step, tick, take clip
}

var sounds = sync.OnceValue(func() *bank {
	wind, breath, block, foot := gameaudio.WhiteNoise(18), gameaudio.WhiteNoise(19), gameaudio.WhiteNoise(20), gameaudio.WhiteNoise(22)
	var blade, low, high, soil gameaudio.Filter
	return &bank{
		swing: air(.24, .07, 22, 500, 2600, .7, 11),
		foe:   air(.28, .09, 18, 350, 1700, .7, 12),
		hit:   thump(.22, 190, 70, 20, 1.3, 13),
		kill:  thump(.5, 170, 42, 9, 1.5, 14),
		hurt:  thump(.3, 130, 55, 14, .8, 15),
		clang: steel(.5, 910, 9, .5, 16),
		dash:  air(.3, .05, 14, 250, 1300, 1, 17),
		whirl: synth(.62, func(t float32) float32 {
			turn := .5 - .5*float32(math.Cos(float64(t/.25*tau)))
			s := min(t/.06, 1) * (1 - t/.62) * (.25 + .75*turn)
			return band(&blade, wind.Next(), 500+2000*turn, .6) * s * 1.3
		}),
		gale: synth(1.1, func(t float32) float32 {
			s, w := swell(t, .08, 3.6), breath.Next()
			return band(&low, w, 280+900*s, .5)*s*1.5 + band(&high, w, 4200, 1.2)*s*s*.35
		}),
		guard:   synth(.16, func(t float32) float32 { return sin(t*1500*tau)*.16*exp(-t*45) + block.Next()*.12*exp(-t*90) }),
		parry:   steel(.95, 1320, 4.2, .9, 21),
		refused: synth(.12, func(t float32) float32 { return sin(t*150*tau) * .4 * exp(-t*40) }),
		tick:    synth(.05, func(t float32) float32 { return sin(t*1250*tau) * .3 * exp(-t*110) }),
		take:    synth(.2, func(t float32) float32 { return (sin(t*660*tau) + .6*sin(t*990*tau)) * .3 * exp(-t*24) }),
		step:    synth(.11, func(t float32) float32 { return band(&soil, foot.Next(), 1500, 1.2) * swell(t, .025, 45) * .5 }),
	}
})
