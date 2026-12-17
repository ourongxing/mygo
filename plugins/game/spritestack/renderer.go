package spritestack

import (
	"errors"
	"image"

	"github.com/egoist/mygo/internal/imagesrc"
	"github.com/egoist/mygo/internal/scene"
)

// Renderer builds and draws one camera at a time. The game owns the
// renderer and calls Close after its last draw. Use it from one goroutine.
type Renderer struct {
	assets   *Assets
	frame    frame
	device   device
	picture  Picture
	prepared bool
}
type device interface {
	name() string
	draw(*frame, int, int, bool) (scene.GPUSource, error)
	read([]byte) error
	close()
}

// NewRenderer creates an offscreen renderer. No window or event loop is
// needed, even for a complete game with menus and animated effects.
func NewRenderer(a *Assets) (*Renderer, error) {
	return newRenderer(a, newDevice)
}

// NewSoftwareRenderer draws the same batches on the CPU. It can render
// offscreen without a graphics device, including on a build server.
func NewSoftwareRenderer(a *Assets) (*Renderer, error) {
	return newRenderer(a, softwareDevice)
}

func newRenderer(a *Assets, create func(*Assets) (device, error)) (*Renderer, error) {
	if a == nil || a.Atlas == nil || a.Sprites == nil {
		return nil, errors.New("spritestack: missing atlases")
	}
	d, err := create(a)
	if err != nil {
		return nil, err
	}
	return &Renderer{assets: a, device: d}, nil
}
func (r *Renderer) Backend() string { return r.device.name() }
func (r *Renderer) Close() {
	if r.device == nil {
		return
	}
	r.device.close()
	*r = Renderer{}
}

// Prepare culls objects and builds batches. Call Draw before preparing
// the next frame. Camera dimensions are whole internal pixels.
func (r *Renderer) Prepare(s *Scene, c Camera, opt Options) Stats {
	r.frame.build(r.assets, s, c, opt)
	r.prepared = true
	return r.frame.stats
}

// Draw completes the prepared frame, with an optional unlit overlay.
// It waits for GPU completion. Pixels stay on the GPU until Read is called.
func (r *Renderer) Draw(ui *Overlay) error { return r.draw(ui, false) }

// DrawForView submits the picture for presentation with ui.Painter.Image.
// On Metal, the game and the UI share a command queue after the first
// presentation. Read still returns a completed picture when requested.
func (r *Renderer) DrawForView(ui *Overlay) error { return r.draw(ui, true) }

func (r *Renderer) draw(ui *Overlay, forView bool) error {
	if r.device == nil || !r.prepared {
		return errors.New("spritestack: prepare a frame before drawing")
	}
	r.prepared = false
	f := &r.frame
	w, h := int(f.globals.view[0]), int(f.globals.view[1])
	if w < 1 || h < 1 || w > 16384 || h > 16384 {
		return errors.New("spritestack: invalid view dimensions")
	}
	f.quads = nil
	if ui != nil {
		f.quads = ui.Quads
	}
	gpu, err := r.device.draw(f, w, h, forView)
	if err != nil {
		return err
	}
	m := r.picture.image
	if m == nil || m.W != w || m.H != h {
		m = scene.NewImageRGBA(w, h, nil)
		r.picture.image = m
		m.Restore = func() []byte {
			pix := make([]byte, w*h*4)
			if r.device != nil && r.picture.image == m {
				_ = r.device.read(pix)
			}
			return pix
		}
	}
	m.Pix, m.GPU = nil, gpu
	if sw, ok := r.device.(*software); ok {
		m.Pix = sw.pixels
	}
	m.Changed()
	return nil
}

// Read copies the last picture. Pass the previous image to reuse its pixels.
func (r *Renderer) Read(dst *image.RGBA) (*image.RGBA, error) {
	m := r.picture.image
	if m == nil {
		return nil, errors.New("spritestack: no frame")
	}
	rect := image.Rect(0, 0, m.W, m.H)
	if dst == nil || dst.Rect != rect || dst.Stride != m.W*4 {
		dst = image.NewRGBA(rect)
	}
	return dst, r.device.read(dst.Pix)
}

// Picture is the last completed frame as a source for ui.Painter.Image.
// Draw once per game.View paint. The renderer owns the frame.
func (r *Renderer) Picture() *Picture {
	imagesrc.Enable()
	return &r.picture
}

// Picture is a renderer-owned, nearest-neighbor image source.
type Picture struct {
	imagesrc.Mark
	image *scene.Image
}

func (p *Picture) Size() (float32, float32) {
	if p.image == nil {
		return 0, 0
	}
	return float32(p.image.W), float32(p.image.H)
}
func (p *Picture) Frame(any, func()) *scene.Image { return p.image }
func (p *Picture) NearestNeighbor() bool          { return true }
