package spritestack

type Tint [4]byte

// Sprite is an upright billboard. Turn selects a facing row, Spin rotates
// the picture in screen space. Scale and Tint default to one in NewSprite.
type Sprite struct {
	Sheet                               *Sheet
	Anim                                *Anim
	Pos                                 V
	Alt, Turn, Time, Flash, Scale, Spin float32
	Tint                                Tint
}

func NewSprite(sheet *Sheet, pos V) Sprite {
	return Sprite{Sheet: sheet, Anim: sheet.first, Pos: pos, Scale: 1, Tint: Tint{255, 255, 255, 255}}
}
