package spritestack

import (
	"fmt"
	"image"
	"image/color"

	"github.com/egoist/mygo/ui"
)

// NewIndexedCanvas builds a scene for single-pass color and height rendering.
// The atlas may contain transparent texels and up to 65,536 distinct
// opaque colors. Use NewCanvas for translucent art or a larger color space.
// Models still use the original image's coordinates.
func NewIndexedCanvas(atlas *image.RGBA) (*Canvas, error) {
	encoded, palette, err := indexAtlas(atlas)
	if err != nil {
		return nil, err
	}
	s := NewCanvas(encoded)
	s.palette = ui.NewBitmap(palette).Pixelated()
	return s, nil
}

func indexAtlas(atlas *image.RGBA) (*image.RGBA, *image.RGBA, error) {
	b := atlas.Bounds()
	encoded := image.NewRGBA(b)
	palette := image.NewRGBA(image.Rect(0, 0, 256, 256))
	colors := make(map[color.RGBA]uint16)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := atlas.RGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			if c.A != 255 {
				return nil, nil, fmt.Errorf("spritestack: translucent texel at (%d, %d) in indexed atlas", x, y)
			}
			key, ok := colors[c]
			if !ok {
				if len(colors) == 1<<16 {
					return nil, nil, fmt.Errorf("spritestack: more than 65536 colors in indexed atlas")
				}
				key = uint16(len(colors))
				colors[c] = key
				palette.SetRGBA(int(key&255), int(key>>8), c)
			}
			encoded.SetRGBA(x, y, color.RGBA{R: byte(key), G: byte(key >> 8), A: 255})
		}
	}
	return encoded, palette, nil
}

// Palette returns the scene's 256×256 color table, or nil for NewCanvas.
func (s *Canvas) Palette() *ui.Bitmap { return s.palette }

// DrawBase draws just the ground and shadows. Paint these over the
// background before compositing the objects from DrawIndexed.
func (s *Canvas) DrawBase(p *ui.Painter) { s.draw(p, colorPass, 0, s.base) }

// DrawIndexed draws the objects of a NewIndexedCanvas scene into a transparent
// canvas. A single pass records color and height. The red and green bytes
// are x and y in Palette, blue is the height byte as in DrawHeights.
// Alpha is 255 on objects and 0 elsewhere. Read with nearest sampling
// at floor(pixel.rg*255+0.5)+0.5 in the lighting shader.
func (s *Canvas) DrawIndexed(p *ui.Painter) {
	if s.palette == nil {
		panic("spritestack: DrawIndexed requires NewIndexedCanvas")
	}
	s.draw(p, indexPass, s.base, len(s.rects))
}
