package spritestack

// Motion keeps the previous positions of a scene's moving objects,
// sprites and pushers. Capture it just before each fixed update, not
// once per paint. Their indices must stay stable through the update.
// After teleporting or reordering objects, draw without Previous once.
type Motion struct {
	scene            *Scene
	time             float32
	movers           map[int]V
	sprites, pushers []V
}

func (m *Motion) Capture(s *Scene) {
	m.scene, m.time = s, s.Time
	if s.grid.count != len(s.Objects) {
		s.Regrid()
	}
	if m.movers == nil && len(s.grid.movers) > 0 {
		m.movers = make(map[int]V, len(s.grid.movers))
	}
	clear(m.movers)
	for _, i := range s.grid.movers {
		m.movers[i] = s.Objects[i].Pos
	}
	m.sprites = m.sprites[:0]
	for i := range s.Sprites {
		m.sprites = append(m.sprites, s.Sprites[i].Pos)
	}
	m.pushers = m.pushers[:0]
	for i := range s.Pushers {
		m.pushers = append(m.pushers, s.Pushers[i].Pos)
	}
}

func between(a, b V, alpha float32) V {
	return a.Add(b.Sub(a).Mul(alpha))
}
