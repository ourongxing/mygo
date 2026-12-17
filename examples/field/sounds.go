package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/flac"
	_ "github.com/egoist/mygo/audio/mp3"
	_ "github.com/egoist/mygo/audio/vorbis"
	gameaudio "github.com/egoist/mygo/plugins/game/audio"
)

type samples [hz / 60 * 2]float32

type soundtrack struct {
	mix      *gameaudio.Mixer
	weather  ambience
	game     *fight
	heard    int
	noise    gameaudio.WhiteNoise
	last     vec
	distance float32
	buffer   samples
}

func newSoundtrack(root string) (*soundtrack, error) {
	m := &soundtrack{mix: gameaudio.NewMixer(), weather: ambience{noise: 0x2545f491}}
	for _, ext := range []string{"ogg", "mp3", "flac", "wav"} {
		file := filepath.Join(root, "music", "field."+ext)
		data, err := os.ReadFile(file)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return m, err
		}
		d, _, err := audio.NewDecoder(bytes.NewReader(data))
		if err != nil {
			return m, fmt.Errorf("decode %s: %w", file, err)
		}
		// The original music queue introduces 686 stereo frames of
		// latency, measured against the decoded track. Keep that cue
		// in sync with the field recording and the trailer cut.
		return m, m.mix.SetMusic(d, 686)
	}
	return m, nil
}
func gain(v float32) float32 { v /= mixed; return v * v }

// Consume combat events only once, including the frames when a hit
// freezes the combat clock but the weather and music continue.
func (m *soundtrack) advance(s *session) ([]float32, error) {
	g, h := s.game, s.hud
	if m.game != g {
		m.game, m.heard, m.noise = g, 0, 77
		m.last, m.distance = g.actors[0].pos, 0
	}
	b := sounds()
	ear := g.focus()
	dim := float32(1)
	if h.screen != playing && h.screen != options {
		dim = .55
	}
	if h.unmute {
		h.muted, h.unmute = false, false
	}
	set := h.settings
	m.mix.Master = set.Master * set.Master
	if h.muted {
		m.mix.Master = 0
	}
	effects := gain(set.Effects)
	m.mix.Music = .5 * dim * gain(set.Music)
	m.weather.fill(m.buffer[:], s, ear, .75*dim*gain(set.Weather))
	if h.ticks > 0 {
		m.mix.Play(b.tick, .5*effects, 0, 1)
	}
	if h.takes > 0 {
		m.mix.Play(b.take, .5*effects, 0, 1)
	}
	h.ticks, h.takes = 0, 0

	right := vec{1, 0}.Rotate(-s.follower.Angle)
	say := func(c clip, level float32, who int) {
		pos := ear
		if who >= 0 && who < len(g.actors) {
			pos = g.actors[who].pos
		}
		d := pos.Sub(ear)
		near := clamp(1 - d.Len()/420)
		loud := effects * level * near * near * (1 + float32(.12*m.noise.Next()))
		m.mix.Play(c, loud, d.Dot(right)/220, 1+float32(.07*m.noise.Next()))
	}
	for _, e := range g.since(m.heard) {
		switch e.kind {
		case swing:
			if e.by < len(g.actors) && g.actors[e.by].state == whirl {
				continue
			}
			if e.by == 0 {
				say(b.swing, .55, e.by)
			} else {
				say(b.foe, .55, e.by)
			}
		case hit:
			c, loud := b.hit, float32(.5)
			if e.on == 0 {
				c, loud = b.hurt, .6
			}
			if e.died {
				c = b.kill
			}
			say(c, loud, e.on)
		case clang:
			say(b.clang, .35, e.by)
		case dashed:
			say(b.dash, .6, e.by)
		case spun:
			say(b.whirl, .75, e.by)
		case loosed:
			say(b.gale, .65, e.by)
		case guarded:
			say(b.guard, .6, e.by)
		case parry:
			say(b.parry, .6, e.by)
		case refused:
			say(b.refused, .6, e.by)
		}
	}
	m.heard = g.ticks
	player := &g.actors[0]
	if player.state == run {
		m.distance += player.pos.Sub(m.last).Len()
		if m.distance > 24 {
			m.distance = 0
			say(b.step, .4, 0)
		}
	} else {
		m.distance = 24 * .6
	}
	m.last = player.pos
	return m.buffer[:], m.mix.MixInto(m.buffer[:])
}

func writeWAV(file string, recording []float32) error {
	f, err := output(file)
	if err != nil {
		return err
	}
	// The reference truncates after multiplying by 32767. MyGo writes
	// rounded signed 16-bit samples on a 32768 scale.
	for i, v := range recording {
		recording[i] = float32(int16(max(-1, min(1, v))*32767)) / 32768
	}
	err = audio.NewSound(hz, 2, recording).WriteWAV(f)
	return errors.Join(err, f.Close())
}

// The device reads on its own goroutine. Feed it just the audio for
// completed steps, so a stream decoder cannot run a second ahead of a
// button press. Shutting the channel wakes any waiting reader.
type playback struct {
	music   *soundtrack
	player  *audio.Player
	queue   chan samples
	current samples
	left    int
}

func liveSound(root string) *playback {
	music, err := newSoundtrack(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "music disabled:", err)
	}
	sounds()
	return &playback{music: music, queue: make(chan samples, 4)}
}

func (p *playback) step(s *session) {
	if p.queue == nil {
		return
	}
	if _, err := p.music.advance(s); err != nil {
		fmt.Fprintln(os.Stderr, "music disabled:", err)
		p.music.mix.SetMusic(nil, 0)
		return
	}
	select {
	case p.queue <- p.music.buffer:
	default: // A slow device must not stall an input step.
	}
	if p.player == nil && len(p.queue) >= 2 {
		p.player = audio.NewPlayer(p)
		p.player.Play()
	}
}
func (p *playback) stop() {
	close(p.queue)
	if p.player != nil {
		p.player.Close()
	}
}
func (*playback) SampleRate() int         { return hz }
func (*playback) Channels() int           { return 2 }
func (*playback) Len() int64              { return -1 }
func (*playback) SetPosition(int64) error { return errors.New("live game audio cannot seek") }
func (p *playback) Read(dst []float32) (int, error) {
	if len(dst) < 2 {
		return 0, nil
	}
	if p.left == 0 {
		block, ok := <-p.queue
		if !ok {
			return 0, io.EOF
		}
		p.current, p.left = block, len(block)
	}
	n := copy(dst[:len(dst)&^1], p.current[len(p.current)-p.left:])
	p.left -= n
	return n, nil
}
