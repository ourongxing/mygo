package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const mixed = .7

// Private settings for this example. A benchmark or scripted run never
// opens the player's store, including on restart.
type settings struct {
	Master, Music, Effects, Weather float32
	Shake, Tips                     bool
	Known                           [6]bool
	file                            string
	due                             float32
}

func defaults() settings {
	return settings{Master: 1, Music: mixed, Effects: mixed, Weather: mixed, Shake: true, Tips: true}
}
func loadSettings(file string) settings {
	s := defaults()
	data, err := os.ReadFile(file)
	if err == nil {
		if err = json.Unmarshal(data, &s); err != nil {
			s = defaults()
		}
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintln(os.Stderr, "cannot load settings:", err)
	}
	for _, v := range []*float32{&s.Master, &s.Music, &s.Effects, &s.Weather} {
		*v = clamp(*v)
	}
	s.file = file
	return s
}
func (s *settings) changed() {
	if s.file != "" {
		s.due = .5
	}
}
func (s *settings) tick(dt float32) {
	if s.due > 0 {
		if s.due <= dt {
			s.flush()
		} else {
			s.due -= dt
		}
	}
}
func (s *settings) flush() {
	if s.due <= 0 || s.file == "" {
		return
	}
	s.due = 0
	if err := s.save(); err != nil {
		fmt.Fprintln(os.Stderr, "cannot save settings:", err)
	}
}
func (s *settings) save() error {
	dir := filepath.Dir(s.file)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), s.file)
}
