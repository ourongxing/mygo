package audio

import (
	"io"
	"testing"
)

func TestSoundLoopAndPan(t *testing.T) {
	m := NewMixer()
	if err := m.Mix(make([]float32, 3)); err == nil {
		t.Fatal("accepted an incomplete pair")
	}
	m.gain = 1
	m.Play([]float32{.25, .1}, 1, -1, 1)
	var out [8]float32
	if err := m.Mix(out[:]); err != nil {
		t.Fatal(err)
	}
	if out[0] <= 0 || out[1] != 0 || out[4] != 0 || len(m.voices) != 0 {
		t.Fatalf("pan or clip duration %v", out)
	}
	d := &loopSource{samples: []float32{.25, -.25}}
	if err := m.SetMusic(d, 1); err != nil {
		t.Fatal(err)
	}
	m.level, m.Music = 1, 1
	if err := m.Mix(out[:]); err != nil {
		t.Fatal(err)
	}
	if out != ([8]float32{0, 0, .25, .25, -.25, -.25, .25, .25}) {
		t.Fatalf("song loop %v", out)
	}
}

type loopSource struct {
	samples []float32
	at      int
}

func (*loopSource) SampleRate() int             { return SampleRate }
func (*loopSource) Channels() int               { return 1 }
func (d *loopSource) Len() int64                { return int64(len(d.samples)) }
func (d *loopSource) SetPosition(n int64) error { d.at = int(n); return nil }
func (d *loopSource) Read(dst []float32) (int, error) {
	if d.at >= len(d.samples) {
		return 0, io.EOF
	}
	n := copy(dst, d.samples[d.at:])
	d.at += n
	return n, nil
}

func TestMixInto(t *testing.T) {
	m := NewMixer()
	m.gain = 1
	dst := [4]float32{.1, -.1, .14, -.14}
	m.Play([]float32{.25}, 1, -1, 1)
	if err := m.MixInto(dst[:]); err != nil {
		t.Fatal(err)
	}
	if dst != ([4]float32{.4, -.1, .14, -.14}) {
		t.Fatal("did not preserve stereo bed", dst)
	}
	if len(m.voices) != 0 || m.voices[:1][0].clip != nil {
		t.Fatal("held on to a finished clip")
	}
	if err := m.Mix(dst[:]); err != nil || dst != ([4]float32{}) {
		t.Fatal("stale samples", dst, err)
	}
	if err := m.SetMusic(&loopSource{}, 0); err != nil {
		t.Fatal(err)
	}
	if err := m.Mix(dst[:]); err != io.ErrUnexpectedEOF {
		t.Fatal("empty song should not spin", err)
	}
	if err := m.SetMusic(nil, 0); err != nil {
		t.Fatal(err)
	}
	if err := m.Mix(dst[:]); err != nil {
		t.Fatal(err)
	}
}
