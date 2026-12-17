package spritestack

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io/fs"
	"math"
	"path"
	"slices"
)

const atlasWidth = 4096
const maxBlinks = 64

// Assets holds the two atlases. A stack pixel's alpha stores material
// flags. The flat sprites keep their straight alpha for the effects pass.
type Assets struct {
	Objects        []*Model
	Refs           []struct{ Turn, T float32 }
	Background     [3]byte
	Ground         GroundShader
	Atlas, Sprites *image.NRGBA
	Sheets         map[string]*Sheet
	byID           map[string]*Model
	variants       map[string][]*Model
	blinks         []blink
}

// NewAssets copies the RGBA atlas used by Strip, Frames or Atlas.Add
// for a depth renderer. The atlas may be a subimage. Stack pixels must
// be fully opaque or transparent because the depth pass uses alpha for
// material flags. Canvas also accepts translucent pixels.
func NewAssets(atlas *image.RGBA) (*Assets, error) {
	if atlas == nil || atlas.Rect.Empty() || atlas.Rect.Dx() > 16384 || atlas.Rect.Dy() > 16384 {
		return nil, errors.New("spritestack: expected an atlas of up to 16384 × 16384 pixels")
	}
	size := atlas.Rect.Size()
	pixels := image.NewNRGBA(image.Rectangle{Max: size})
	for y := range size.Y {
		row := atlas.Pix[y*atlas.Stride:][:size.X*4]
		for x := range size.X {
			if a := row[4*x+3]; a != 0 && a != 255 {
				return nil, fmt.Errorf("spritestack: translucent stack pixel at (%d, %d)", x+atlas.Rect.Min.X, y+atlas.Rect.Min.Y)
			}
		}
		copy(pixels.Pix[y*pixels.Stride:], row)
	}
	return &Assets{Atlas: pixels, Sprites: image.NewNRGBA(image.Rect(0, 0, 1, 1))}, nil
}

// Model describes a stack shared by any number of object placements.
// Strip, Frames, Atlas.Add and Assets.Model all return the same model type.
type Model struct {
	slices                                     []sliceInfo
	ID, Of                                     string
	Size                                       float32
	W, H, Count, View, ShadowSlice, LightScale int
	Pos                                        V
	Loop, FPS, Rate, Sway                      float32
	Bob                                        []float32
	Solid                                      Solid
	Parts                                      []part
	Paints                                     []paint
	top                                        int
	radius                                     float32
}
type part struct {
	W, H, Count, Z           int
	At                       V
	FPS                      float32
	Turn, MoveX, MoveY, Lift []float32
}
type paint struct {
	Emissive [][3]byte
	Blink    []blink
	Frames   []string
	Parts    [][]string
	base     int
	body     [][]layer
	pieces   [][][]layer
}
type blink struct {
	C, Off            [3]byte
	Period, On, Phase float32
}
type layer struct {
	x, y, w, h uint16
	ox, oy     int16
}

// Model returns the exported stack with the given ID, or nil.
func (a *Assets) Model(id string) *Model { return a.byID[id] }

// Sized picks a redrawn variant so one texel is still one screen pixel.
func (a *Assets) Sized(d *Model, size float32) *Model {
	best := float32(math.MaxFloat32)
	for _, v := range a.variants[d.Of] {
		if delta := abs(v.Size - size); delta < best {
			best, d = delta, v
		}
	}
	return d
}

func (d *Model) Footprint() Solid {
	for _, l := range d.Paints[0].body[0] {
		if l.w != 0 {
			edge := func(o int16, n uint16) float32 { return max(abs(float32(o)), abs(float32(o)+float32(n))) }
			return Solid{Half: V{edge(l.ox, l.w), edge(l.oy, l.h)}}
		}
	}
	return Solid{Half: V{float32(d.W) / 2, float32(d.H) / 2}}
}
func (d *Model) curve(v []float32, t float32, step bool) float32 {
	if len(v) == 0 {
		return 0
	}
	x := mod(t, d.Loop) * d.Rate
	if step || len(v) == 1 {
		return v[min(int(x+.001), len(v)-1)]
	}
	i := min(int(x), len(v)-2)
	return mix(v[i], v[i+1], x-float32(i))
}

func readJSON(files fs.FS, name string, to any) error {
	b, err := fs.ReadFile(files, name)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, to); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}
func readPNG(files fs.FS, name string) (*image.NRGBA, error) {
	f, err := files.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if n, ok := img.(*image.NRGBA); ok {
		return n, nil
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Rect, img, img.Bounds().Min, draw.Src)
	return out, nil
}

// Crop before packing. Sorting the cells by height avoids reserving a
// row as tall as a tree for a handful of flowers. Allocate the final
// atlas just once, when all the coordinates are known.
type cellPixels struct {
	*layer
	pix []byte
}
type packer struct {
	files fs.FS
	cells []cellPixels
	area  int
}

func (p *packer) crop(pic *image.NRGBA, area image.Rectangle, pivot image.Point, dest *layer, mat *paint) error {
	x0, y0, x1, y1 := area.Max.X, area.Max.Y, area.Min.X, area.Min.Y
	for y := area.Min.Y; y < area.Max.Y; y++ {
		row := pic.Pix[y*pic.Stride:][:4*area.Max.X]
		for x := area.Min.X; x < area.Max.X; x++ {
			if row[4*x+3] != 0 {
				x0, y0 = min(x0, x), min(y0, y)
				x1, y1 = max(x1, x+1), max(y1, y+1)
			}
		}
	}
	if x0 >= x1 {
		return nil
	}
	w, h := x1-x0, y1-y0
	if w > atlasWidth || h > 16384 || p.area+w*h > atlasWidth*16384 {
		return errors.New("atlas exceeds 4096 x 16384")
	}
	p.area += w * h
	*dest = layer{w: uint16(w), h: uint16(h), ox: int16(x0 - pivot.X), oy: int16(y0 - pivot.Y)}
	data := make([]byte, 4*w*h)
	for y := range h {
		src := pic.Pix[(y+y0)*pic.Stride+4*x0:][:4*w]
		row := data[y*w*4:][:4*w]
		copy(row, src)
		if mat == nil {
			continue
		}
		for x := range w {
			px := row[4*x:]
			if px[3] == 0 {
				continue
			}
			c := [3]byte(px)
			var flags byte
			if slices.Contains(mat.Emissive, c) {
				flags = 1
			}
			for j, b := range mat.Blink {
				if b.C == c {
					flags += byte((j + 1) * 2)
					break
				}
			}
			if flags == 0 {
				px[3] = 255
			} else {
				px[3] = flags + 2
			}
		}
	}
	p.cells = append(p.cells, cellPixels{dest, data})
	return nil
}

func (p *packer) atlas() (*image.NRGBA, error) {
	slices.SortStableFunc(p.cells, func(a, b cellPixels) int { return int(b.h) - int(a.h) })
	var x, y, height, width int
	for _, c := range p.cells {
		if x+int(c.w) > atlasWidth {
			x, y = 0, height
		}
		c.x, c.y = uint16(x), uint16(y)
		x += int(c.w)
		width, height = max(width, x), max(height, y+int(c.h))
		if height > 16384 {
			return nil, errors.New("atlas exceeds 4096 x 16384")
		}
	}
	im := image.NewNRGBA(image.Rect(0, 0, max(1, width), max(1, height)))
	for _, c := range p.cells {
		stride := int(c.w) * 4
		for i := range int(c.h) {
			offset := (int(c.y)+i)*im.Stride + int(c.x)*4
			copy(im.Pix[offset:offset+stride], c.pix[i*stride:])
		}
	}
	p.cells = nil
	return im, nil
}

func (p *packer) frames(names []string, w, h, count int, mat *paint) ([][]layer, float32, error) {
	if len(names) == 0 || w < 1 || h < 1 || count < 1 || w > 16384 || h > 16384 || count > 65535 {
		return nil, 0, errors.New("missing frames or invalid sheet dimensions")
	}
	frames := make([][]layer, len(names))
	var reach float32
	for i, name := range names {
		pic, err := readPNG(p.files, name)
		if err != nil {
			return nil, 0, err
		}
		if pic.Rect.Dx() != w*count || pic.Rect.Dy() != h {
			return nil, 0, fmt.Errorf("%s: expected %d x %d, got %v", name, w*count, h, pic.Rect.Size())
		}
		layers := make([]layer, count)
		for z := range layers {
			rect := image.Rect(z*w, 0, (z+1)*w, h)
			if err := p.crop(pic, rect, image.Pt(z*w+w/2, h/2), &layers[z], mat); err != nil {
				return nil, 0, err
			}
			l := layers[z]
			dx := max(-int(l.ox), int(l.ox)+int(l.w))
			dy := max(-int(l.oy), int(l.oy)+int(l.h))
			reach = max(reach, V{float32(dx), float32(dy)}.Len())
		}
		frames[i] = layers
	}
	return frames, reach, nil
}

// Load reads objects.json, the sheets it references and (if present)
// sprites/sprites.json relative to the supplied assets directory.
func Load(files fs.FS) (*Assets, error) {
	sprites, err := fs.Sub(files, "sprites")
	if err != nil {
		return nil, err
	}
	return LoadWithSprites(files, sprites)
}

// LoadWithSprites keeps the shared flat sprites separate from a game's
// own stack sheets. sprites is the directory containing sprites.json.
func LoadWithSprites(files, sprites fs.FS) (*Assets, error) {
	a := &Assets{Sheets: make(map[string]*Sheet), byID: make(map[string]*Model), variants: make(map[string][]*Model)}
	if err := readJSON(files, "objects.json", &struct {
		Objects    *[]*Model
		Refs       *[]struct{ Turn, T float32 }
		Background *[3]byte
	}{&a.Objects, &a.Refs, &a.Background}); err != nil {
		return nil, err
	}
	pk := packer{files: files}
	for _, d := range a.Objects {
		if d == nil || d.ID == "" || a.Model(d.ID) != nil || len(d.Paints) == 0 {
			return nil, errors.New("object needs a unique id and paints")
		}
		if d.Of == "" {
			d.Of = d.ID
		}
		if d.Size <= 0 {
			d.Size = 1
		}
		d.LightScale = max(1, min(3, d.LightScale))
		d.Loop = max(d.Loop, .001)
		if d.Rate < 0 || d.FPS < 0 {
			return nil, fmt.Errorf("%s: invalid rate", d.ID)
		}
		d.Sway = clamp(d.Sway)
		d.top = d.Count
		for _, part := range d.Parts {
			d.top = max(d.top, part.Z+part.Count+1)
		}
		for i := range d.Paints {
			m := &d.Paints[i]
			m.base = len(a.blinks)
			a.blinks = append(a.blinks, m.Blink...)
			if len(a.blinks) > maxBlinks {
				return nil, fmt.Errorf("more than %d blinking lamps", maxBlinks)
			}
			body, r, err := pk.frames(m.Frames, d.W, d.H, d.Count, m)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", d.ID, err)
			}
			m.body = body
			d.radius = max(d.radius, r)
			if len(m.Parts) != len(d.Parts) {
				return nil, fmt.Errorf("%s: part count mismatch", d.ID)
			}
			for j, part := range d.Parts {
				piece, r, err := pk.frames(m.Parts[j], part.W, part.H, part.Count, m)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", d.ID, err)
				}
				at := part.At.Sub(V{float32(d.W/2) - .5, float32(d.H/2) - .5})
				d.radius = max(d.radius, r+at.Len()+8)
				m.pieces = append(m.pieces, piece)
			}
		}
		d.radius += 2
		a.byID[d.ID] = d
		a.variants[d.Of] = append(a.variants[d.Of], d)
	}
	var err error
	a.Atlas, err = pk.atlas()
	if err != nil {
		return nil, err
	}
	if err := a.loadSprites(sprites); err != nil {
		return nil, err
	}
	return a, nil
}

// Sheet contains named animations. Consecutive rows hold the directions
// of an animation, starting with the character facing the camera.
type Sheet struct {
	ID, File       string
	FrameW, FrameH int
	Pivot          V
	Height         float32
	Glow, Additive bool
	Shadow         *float32
	Anims          map[string]*Anim
	cells          []layer
	columns        int
	shadow         float32
	first          *Anim
}
type Anim struct {
	Row, Dirs, Frames int
	FPS               float32
	Loop              bool
}

func (a *Anim) Seconds() float32 { return float32(a.Frames) / a.FPS }
func (a *Anim) frame(t float32) int {
	n := int(max(0, t)*a.FPS + .0001)
	if a.Loop {
		return n % a.Frames
	}
	return min(n, a.Frames-1)
}

func (a *Assets) loadSprites(files fs.FS) error {
	var manifest struct{ Sheets []*Sheet }
	if err := readJSON(files, "sprites.json", &manifest); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var pk packer
	for _, s := range manifest.Sheets {
		if s == nil || s.ID == "" || a.Sheets[s.ID] != nil || len(s.Anims) == 0 || s.FrameW <= 0 || s.FrameH <= 0 || s.FrameW > 1024 || s.FrameH > 1024 {
			return errors.New("invalid sprite sheet")
		}
		pic, err := readPNG(files, s.File)
		if errors.Is(err, fs.ErrNotExist) {
			pic, err = readPNG(files, path.Base(s.File))
		}
		if err != nil {
			return err
		}
		w, h := pic.Rect.Dx(), pic.Rect.Dy()
		var first string
		for name, anim := range s.Anims {
			if anim == nil || anim.Row < 0 || anim.Frames <= 0 || anim.Dirs < 0 || anim.FPS < 0 {
				return fmt.Errorf("%s: invalid %s", s.ID, name)
			}
			if anim.FPS == 0 {
				anim.FPS = 10
			}
			if anim.Dirs == 0 {
				anim.Dirs = 1
			}
			if anim.Frames > w/s.FrameW || anim.Row > h/s.FrameH-anim.Dirs {
				return fmt.Errorf("%s: animation %s exceeds sheet", s.ID, name)
			}
			if s.first == nil || name < first {
				s.first = anim
				first = name
			}
		}
		if s.Shadow != nil {
			s.shadow = max(0, min(64, *s.Shadow))
		} else if !s.Additive && !s.Glow {
			s.shadow = max(3, s.Height*.27)
		}
		s.columns = w / s.FrameW
		s.cells = make([]layer, s.columns*(h/s.FrameH))
		for i := range s.cells {
			x, y := (i%s.columns)*s.FrameW, (i/s.columns)*s.FrameH
			rect := image.Rect(x, y, x+s.FrameW, y+s.FrameH)
			if err := pk.crop(pic, rect, rect.Min, &s.cells[i], nil); err != nil {
				return fmt.Errorf("%s: %w", s.ID, err)
			}
		}
		a.Sheets[s.ID] = s
	}
	var err error
	a.Sprites, err = pk.atlas()
	return err
}
