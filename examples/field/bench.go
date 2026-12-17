package main

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"time"

	"github.com/egoist/mygo/plugins/game/spritestack"
)

type timings struct {
	step, build, total time.Duration
	stats              spritestack.Stats
	times              []time.Duration
}

func (t *timings) add(stat spritestack.Stats, build, total time.Duration) {
	t.times = append(t.times, total)
	t.total += total
	t.build += build
	t.stats.Objects += stat.Objects
	t.stats.Slices += stat.Slices
	t.stats.Sprites += stat.Sprites
	t.stats.Particles += stat.Particles
}
func (t *timings) show(g *fight, frames int, backend string) {
	s := g.scene
	slices.Sort(t.times)
	n := float64(len(t.times))
	ms := func(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
	pick := func(q float64) float64 { return ms(t.times[int((n-1)*q)]) }
	fmt.Printf("scene: %d objects, atlas %d x %d\n", len(s.Objects), g.assets.Atlas.Rect.Dx(), g.assets.Atlas.Rect.Dy())
	fmt.Printf("in view: %.0f objects, %.0f slices drawn per frame\n", float64(t.stats.Objects)/n, float64(t.stats.Slices)/n)
	fmt.Printf("flat sprites: %d sheets, %d sprites (%.0f in view), %.0f particles in view per frame, %d alive at the end\n", len(g.assets.Sheets), len(s.Sprites), float64(t.stats.Sprites)/n, float64(t.stats.Particles)/n, len(s.Effects.Particles))
	fmt.Printf("game: %d actors, %d solid shapes, %d ticks stepped and %d skipped by hit-stop, %d frames\n", len(g.actors), len(g.walls.Walls), g.ticks, g.frozen, frames)
	fmt.Printf("game step (CPU): %.3f ms a frame\nbuild slice list (CPU): %.3f ms\n", ms(t.step)/float64(frames), ms(t.build)/n)
	fmt.Printf("render (%s, including preparation and completion): mean %.3f ms, median %.3f ms, p99 %.3f ms\n", backend, ms(t.total)/n, pick(.5), pick(.99))
}

// As in Susuki, the timed interval starts after scene, game and camera
// updates. It includes culling, HUD, upload, drawing and the completion
// fence. Only a requested recording or screenshot reads back pixels.
func benchmark(s *session, r *spritestack.Renderer) error {
	c, g := s.cfg, s.game
	fmt.Printf("renderer: %s, picture %d x %d px, scene %s\n", r.Backend(), int(s.cam.Size[0]), int(s.cam.Size[1]), c.scene)
	limit := c.frames
	if limit == 0 {
		limit = 3000
	}
	warm := min(20, limit/2)
	var t timings
	var picture *image.RGBA
	var film *movie
	var music *soundtrack
	var recording []float32
	var err error
	if c.wav != "" {
		music, err = newSoundtrack(c.root)
		if err != nil {
			return err
		}
	}
	if c.video != "" {
		film, err = record(c.video, int(s.cam.Size[0]), int(s.cam.Size[1]), c.shotScale)
		if err != nil {
			return err
		}
		defer film.close()
	}
	frames := 0
	for frames < limit {
		frames++
		start := time.Now()
		s.autoplay()
		t.step += time.Since(start)
		if music != nil {
			block, err := music.advance(s)
			if err != nil {
				return err
			}
			recording = append(recording, block...)
		}
		s.follow()
		start = time.Now()
		stat := r.Prepare(g.scene, s.cam, c.draw)
		build := time.Since(start)
		s.menu(MenuInput{})
		if err := r.Draw(&s.overlay); err != nil {
			return err
		}
		elapsed := time.Since(start)
		over := c.frames == 0 && s.pilot.done()
		if frames > warm || over {
			t.add(stat, build, elapsed)
		}
		shot := c.shot != "" && (c.shotFrame == frames || c.shotFrame == 0 && (over || frames == limit))
		if film != nil || shot {
			picture, err = r.Read(picture)
			if err != nil {
				return err
			}
			if shot {
				if err := savePNG(c.shot, picture, c.shotScale); err != nil {
					return err
				}
				fmt.Printf("saved %s (frame %d)\n", c.shot, frames)
			}
			if film != nil {
				if err = film.write(picture, s.beside); err != nil {
					return err
				}
			}
		}
		if over {
			break
		}
	}
	if film != nil {
		if err = film.close(); err != nil {
			return err
		}
		fmt.Println("saved", c.video)
	}
	if music != nil {
		if err = writeWAV(c.wav, recording); err != nil {
			return err
		}
		fmt.Println("saved", c.wav)
	}
	t.show(g, frames, r.Backend())
	if !s.pilot.report(c.frames != 0) {
		return errors.New("a check failed")
	}
	if c.shotFrame > frames {
		return fmt.Errorf("shot frame %d exceeds run of %d frames", c.shotFrame, frames)
	}
	return nil
}
