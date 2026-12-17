package spritestack

import (
	"fmt"
	"image"
	"image/draw"
	"math"
)

type sliceInfo struct{ u, v, radius, halfHeight, extent, xLimit, yLimit, core float64 }

// Strip reads square slices left to right in rect. Their side is rect's
// height. It panics for empty, partial or out-of-bounds slices. Call it
// after painting the strip and before passing the atlas to NewCanvas.
func Strip(atlas *image.RGBA, rect image.Rectangle) *Model {
	return Frames(atlas, rect, rect.Dy())
}

// Frames reads a strip of rectangular horizontal slices of the given width.
// The pivot of each slice is its center. Invalid dimensions panic as in Strip.
func Frames(atlas *image.RGBA, rect image.Rectangle, width int) *Model {
	if rect.Empty() || width <= 0 || !rect.In(atlas.Bounds()) || rect.Dx()%width != 0 {
		panic("spritestack: invalid strip")
	}
	return fromSlices(scan(atlas, rect, width), width, rect.Dy())
}

func scan(atlas *image.RGBA, rect image.Rectangle, width int) []sliceInfo {
	m := make([]sliceInfo, rect.Dx()/width)
	rx, ry := float64(width)/2, float64(rect.Dy())/2
	for i := range m {
		x0, y0 := rect.Min.X+i*width, rect.Min.Y
		var extent, xlim, ylim float64
		inside := min(rx*rx, ry*ry)
		for y := range rect.Dy() {
			for x := range width {
				alpha := atlas.RGBAAt(x0+x, y0+y).A
				dx, dy := float64(x)-rx, float64(y)-ry
				if alpha != 255 {
					nearX, nearY := max(0, dx, -dx-1), max(0, dy, -dy-1)
					inside = min(inside, nearX*nearX+nearY*nearY)
				}
				if alpha != 0 {
					ax, ay := max(-dx, dx+1), max(-dy, dy+1)
					xlim, ylim = max(xlim, ax), max(ylim, ay)
					extent = max(extent, ax*ax+ay*ay)
				}
			}
		}
		m[i] = sliceInfo{float64(x0-atlas.Rect.Min.X) + rx, float64(y0-atlas.Rect.Min.Y) + ry, rx, ry, math.Sqrt(extent), xlim, ylim, math.Sqrt(inside)}
	}
	return m
}

// Atlas packs horizontal strips of square or rectangular slices into a
// texture. Add all the models first, then pass Image() to NewCanvas or NewIndexedCanvas.
type Atlas struct {
	img       *image.RGBA
	x, y, row int
}

// NewAtlas reserves a texture up to width by height pixels.
func NewAtlas(width, height int) *Atlas {
	if width <= 0 || height <= 0 {
		panic("spritestack: invalid atlas size")
	}
	return &Atlas{img: image.NewRGBA(image.Rect(0, 0, width, height))}
}

// Image returns the atlas up to the last used row. Once a scene reads
// it, leave the atlas unchanged.
func (a *Atlas) Image() *image.RGBA {
	return a.img.SubImage(image.Rect(0, 0, a.img.Rect.Dx(), a.y+a.row)).(*image.RGBA)
}

// Add packs slices from src into the atlas, wrapping rows between
// slices when a sheet is wider than the texture. An error leaves the
// previous contents and free space unchanged.
func (a *Atlas) Add(src image.Image, sliceWidth int) (*Model, error) {
	b := src.Bounds()
	width, height := a.img.Rect.Dx(), a.img.Rect.Dy()
	if b.Empty() || sliceWidth <= 0 || sliceWidth > width || b.Dx()%sliceWidth != 0 {
		return nil, fmt.Errorf("spritestack: invalid %v sheet for slice width %d", b.Size(), sliceWidth)
	}
	count := b.Dx() / sliceWidth
	x, y, row := a.x, a.y, a.row
	// Check capacity before copying. Only the first row may already be
	// occupied by other strips.
	available := (width - x) / sliceWidth
	end := y + b.Dy()
	if count > available {
		rows := 1 + (count-available-1)/(width/sliceWidth)
		first := row
		if available > 0 {
			first = max(first, b.Dy())
		}
		end = y + first + rows*b.Dy()
	}
	if end > height {
		return nil, fmt.Errorf("spritestack: no room in %dx%d atlas for %v", width, height, b.Size())
	}
	m := make([]sliceInfo, 0, count)
	for len(m) < count {
		if x+sliceWidth > width {
			x, y, row = 0, y+row, 0
		}
		n := min(count-len(m), (width-x)/sliceWidth)
		dst := image.Rect(x, y, x+n*sliceWidth, y+b.Dy())
		draw.Draw(a.img, dst, src, b.Min.Add(image.Pt(len(m)*sliceWidth, 0)), draw.Src)
		m = append(m, scan(a.img, dst, sliceWidth)...)
		x, row = dst.Max.X, max(row, b.Dy())
	}
	a.x, a.y, a.row = x, y, row
	return fromSlices(m, sliceWidth, b.Dy()), nil
}

// Raw strips share the same compact layer coordinates as animated art.
// Only the canvas path needs the extra opacity bounds for coverage tests.
func fromSlices(slices []sliceInfo, w, h int) *Model {
	body := make([]layer, len(slices))
	var radius float64
	for i, s := range slices {
		if s.extent == 0 {
			continue
		}
		body[i] = layer{x: uint16(s.u - s.radius), y: uint16(s.v - s.halfHeight), w: uint16(w), h: uint16(h), ox: int16(-w / 2), oy: int16(-h / 2)}
		radius = max(radius, s.extent)
	}
	return &Model{W: w, H: h, Count: len(body), top: len(body), LightScale: 1, Size: 1,
		radius: float32(radius), slices: slices, Paints: []paint{{body: [][]layer{body}}}}
}
