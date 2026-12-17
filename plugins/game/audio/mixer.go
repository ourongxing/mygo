// Package audio mixes game effects, arbitrary stereo ambience and looping
// music into a stereo stream for playback or offline capture.
// Adapted from Susuki (c) 2026 Baylel Games, MIT. See LICENSE.
package audio

import (
	"errors"
	"io"
	"math"

	media "github.com/egoist/mygo/audio"
)

// SampleRate is divisible by both 50 and 60. A 60 Hz recording holds
// exactly 735 stereo pairs per frame.
const SampleRate = 44100

// WhiteNoise is a seeded source of values in [-1,1].
type WhiteNoise uint32

func (n *WhiteNoise) Next() float32 {
	*n ^= *n << 13
	*n ^= *n >> 17
	*n ^= *n << 5
	return float32(*n)/float32(math.MaxUint32)*2 - 1
}

// Filter separates a signal into low, band and high frequency components.
// Use a separate zero value per channel. A smaller damping value rings longer.
type Filter struct{ low, band float32 }

func (f *Filter) Step(x, hz, damp float32) (low, band, high float32) {
	g := float32(math.Tan(float64(float32(math.Pi) * max(10, min(SampleRate*.45, hz)) / SampleRate)))
	high = (x - float32((damp+g)*f.band) - f.low) / (1 + float32(g*(g+damp)))
	band = float32(g*high) + f.band
	low = float32(g*band) + f.low
	f.band = float32(g*high) + band
	f.low = float32(g*band) + low
	return
}

type voice struct {
	clip     []float32
	at, step float64
	gains    [2]float32
}

// Mixer combines effects and a looping song. Both an
// offline recorder and an interactive game use the same stream. Own it
// from the game goroutine and give Mix a stereo buffer once per step.
type Mixer struct {
	Master, Music float32

	level, gain float32
	voices      []voice
	song        track
}

func NewMixer() *Mixer {
	return &Mixer{Master: 1, voices: make([]voice, 0, 24)}
}

// SetMusic starts a track from its current position. The caller owns the
// decoder and its file. Delay is in stereo frames and applies only once,
// at the start of playback. Pass nil to remove the current track.
func (m *Mixer) SetMusic(d media.Decoder, delay int) error {
	m.song = track{}
	m.level = 0
	if d == nil {
		return nil
	}
	ch, rate := d.Channels(), d.SampleRate()
	if ch < 1 || ch > 64 || rate < 1 || rate > 384000 {
		return errors.New("game/audio: unsupported channel count or sample rate")
	}
	m.song = track{decoder: d, delay: max(0, delay), channels: ch, src: make([]float32, ch*2048), step: float64(rate) / SampleRate}
	return nil
}

// Play queues a mono clip at a relative speed and an equal-power pan
// from -1 (left) to 1 (right). Clips are borrowed until playback ends.
func (m *Mixer) Play(clip []float32, gain, pan, speed float32) {
	if gain < .004 || len(m.voices) >= 24 || len(clip) == 0 {
		return
	}
	turn := (max(-1, min(1, pan)) + 1) * float32(math.Pi/4)
	m.voices = append(m.voices, voice{clip: clip, step: float64(max(.05, speed)), gains: gains(turn, gain)})
}

// Mix fills interleaved left and right samples. Gain changes are eased
// across frame boundaries and peaks over half scale are softly limited.
func (m *Mixer) Mix(dst []float32) error {
	clear(dst)
	return m.MixInto(dst)
}

// MixInto adds music and effects to an existing 44.1 kHz stereo
// buffer. The master gain and limiter apply to the combined signal.
func (m *Mixer) MixInto(dst []float32) error {
	if len(dst)%2 != 0 {
		return errors.New("game/audio: incomplete stereo frame")
	}
	frames := len(dst) / 2
	m.level += float32((max(0, m.Music) - m.level) * min(1, float32(frames)/SampleRate*1.5))
	if m.song.decoder != nil {
		for i := 0; i < len(dst); i += 2 {
			v, err := m.song.next(m.level)
			if err != nil {
				return err
			}
			dst[i] += v[0]
			dst[i+1] += v[1]
		}
	}
	active := m.voices[:0]
	for _, v := range m.voices {
		for i := 0; i < len(dst) && v.at < float64(len(v.clip)); i += 2 {
			j := int(v.at)
			var next float32
			if j+1 < len(v.clip) {
				next = v.clip[j+1]
			}
			sample := mix(v.clip[j], next, float32(v.at-float64(j)))
			dst[i] += float32(sample * v.gains[0])
			dst[i+1] += float32(sample * v.gains[1])
			v.at += v.step
		}
		if v.at < float64(len(v.clip)) {
			active = append(active, v)
		}
	}
	clear(m.voices[len(active):])
	m.voices = active
	master := max(0, min(1, m.Master))
	for i := 0; i < len(dst); i += 2 {
		m.gain += float32((master - m.gain) * .0008)
		dst[i] = ceiling(dst[i] * m.gain)
		dst[i+1] = ceiling(dst[i+1] * m.gain)
	}
	return nil
}

func gains(turn, gain float32) [2]float32 {
	s, c := math.Sincos(float64(turn))
	return [2]float32{float32(float32(c)*gain) * 1.2, float32(float32(s)*gain) * 1.2}
}

func mix(a, b, t float32) float32 { return a + float32((b-a)*t) }
func ceiling(v float32) float32 {
	a := float32(math.Abs(float64(v)))
	if a < .5 {
		return v
	}
	x := .5 + .5*math.Tanh(float64((a-.5)*2))
	return float32(math.Copysign(x, float64(v)))
}

// Decode a bounded block at a time. Linear resampling also works across
// the seam of a loop and for the last partial decoder block.
type track struct {
	delay           int
	decoder         media.Decoder
	channels, at, n int
	src             []float32
	last, following [2]float32
	part, step      float64
	playing         bool
	gain            float32
	untilGain       int
}

func (s *track) read() ([2]float32, error) {
	if s.at == s.n {
		for range 2 {
			n, err := s.decoder.Read(s.src)
			if err != nil && !errors.Is(err, io.EOF) {
				return [2]float32{}, err
			}
			s.at, s.n = 0, n-n%s.channels
			if s.n > 0 {
				break
			}
			if err := s.decoder.SetPosition(0); err != nil {
				return [2]float32{}, err
			}
		}
		if s.n == 0 {
			return [2]float32{}, io.ErrUnexpectedEOF
		}
	}
	out := [2]float32{s.src[s.at], s.src[s.at+min(1, s.channels-1)]}
	s.at += s.channels
	return out, nil
}
func (s *track) next(level float32) ([2]float32, error) {
	if s.delay > 0 {
		s.delay--
		return [2]float32{}, nil
	}
	if !s.playing {
		v, err := s.read()
		if err != nil {
			return [2]float32{}, err
		}
		s.following = v
		s.part = 1
		s.playing = true
	}
	for s.part >= 1 {
		v, err := s.read()
		if err != nil {
			return [2]float32{}, err
		}
		s.part--
		s.last, s.following = s.following, v
	}
	v := s.last
	for i := range v {
		v[i] = mix(v[i], s.following[i], float32(s.part))
	}
	s.part += s.step
	// Five milliseconds is an odd number of interleaved samples.
	for i := range v {
		if s.untilGain == 0 {
			s.gain = level
			s.untilGain = SampleRate * 2 / 200
		}
		s.untilGain--
		v[i] *= s.gain
	}
	return v, nil
}
