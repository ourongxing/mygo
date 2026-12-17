//go:build darwin

package metal

import (
	"errors"
	"fmt"
	"math/bits"
	"unsafe"

	"github.com/egoist/mygo/internal/scene"
)

// Program is an opt-in offscreen Metal program. It draws instanced strips
// through several render passes, including passes with multiple targets
// and a depth attachment. Render waits for completion. Submit can
// draw on the presenting renderer's queue, so the main thread can return
// to input while the GPU draws and composites the picture.
type Program struct {
	device, queue id
	pipes         []id
	depth         [3]id
	shared        bool
	next          int
	slots         [ringSize]programSlot
	err           error
}
type programSlot struct {
	cb      id
	buffers []programBuffer
}
type programBuffer struct {
	obj      id
	data     []byte
	revision uint64
	prefix   int
}

// Buffer is borrowed only for the upload. A non-zero Revision names
// a run of unchanged leading bytes, shared across draws of the same
// program. Each upload slot keeps its own copy.
type Buffer struct {
	Data     []byte
	Prefix   int
	Revision uint64
}

type Format uint

const (
	RGBA8    Format = pixelFormatRGBA8Unorm
	R8       Format = pixelFormatR8Unorm
	R8Uint   Format = 13
	RG16Uint Format = 63
	Depth32  Format = 252
)

type Blend uint8

const (
	Replace Blend = iota
	Over
	Add
	Alpha
)

type DepthMode uint8

const (
	NoDepth DepthMode = iota
	WriteDepth
	TestDepth
)

// Pipeline describes shader entry points, color formats and blending.
// Depth tests use reversed depth (clear to zero, nearer values larger).
type Pipeline struct {
	Vertex, Fragment string
	Formats          [2]Format
	Blend            [2]Blend
	Depth            DepthMode
}

func NewProgram(src string, pipelines []Pipeline) (*Program, error) {
	if err := load(); err != nil {
		return nil, err
	}
	var err error
	p := new(Program)
	pool(func() {
		p.device = createDevice()
		p.queue = send(p.device, "newCommandQueue")
		if p.queue == 0 {
			err = errors.New("metal: no command queue")
			return
		}
		var problem id
		lib := send(p.device, "newLibraryWithSource:options:error:", nsString(src), 0, uintptr(unsafe.Pointer(&problem)))
		if lib == 0 {
			err = fmt.Errorf("metal: %s", describe(problem))
			return
		}
		defer release(&lib)
		for _, desc := range pipelines {
			var pipe id
			pipe, err = p.pipeline(lib, desc)
			if err != nil {
				return
			}
			p.pipes = append(p.pipes, pipe)
		}
	})
	if err != nil {
		p.Close()
		return nil, err
	}
	return p, nil
}
func (p *Program) pipeline(lib id, d Pipeline) (id, error) {
	vs := send(lib, "newFunctionWithName:", nsString(d.Vertex))
	fs := send(lib, "newFunctionWithName:", nsString(d.Fragment))
	defer release(&vs)
	defer release(&fs)
	if vs == 0 || fs == 0 {
		return 0, fmt.Errorf("metal: missing %q or %q", d.Vertex, d.Fragment)
	}
	desc := send(send(class("MTLRenderPipelineDescriptor"), "alloc"), "init")
	defer release(&desc)
	send(desc, "setVertexFunction:", vs)
	send(desc, "setFragmentFunction:", fs)
	if d.Depth != NoDepth {
		send(desc, "setDepthAttachmentPixelFormat:", uintptr(Depth32))
		if p.depth[d.Depth] == 0 {
			depth := send(send(class("MTLDepthStencilDescriptor"), "alloc"), "init")
			defer release(&depth)
			send(depth, "setDepthCompareFunction:", 6) // greater or equal
			if d.Depth == WriteDepth {
				send(depth, "setDepthWriteEnabled:", 1)
			}
			p.depth[d.Depth] = send(p.device, "newDepthStencilStateWithDescriptor:", depth)
			if p.depth[d.Depth] == 0 {
				return 0, errors.New("metal: cannot create depth state")
			}
		}
	}
	for i, f := range d.Formats {
		if f == 0 {
			continue
		}
		a := send(send(desc, "colorAttachments"), "objectAtIndexedSubscript:", uintptr(i))
		send(a, "setPixelFormat:", uintptr(f))
		if d.Blend[i] == Replace {
			continue
		}
		src, dst := uintptr(blendOne), uintptr(5) // one minus source alpha
		if d.Blend[i] == Add {
			dst = blendOne
		}
		if d.Blend[i] == Alpha {
			src = 4
		} // source alpha
		send(a, "setBlendingEnabled:", 1)
		send(a, "setSourceRGBBlendFactor:", src)
		send(a, "setDestinationRGBBlendFactor:", dst)
		send(a, "setSourceAlphaBlendFactor:", blendOne)
		send(a, "setDestinationAlphaBlendFactor:", dst)
	}
	var problem id
	pipe := send(p.device, "newRenderPipelineStateWithDescriptor:error:", desc, uintptr(unsafe.Pointer(&problem)))
	if pipe == 0 {
		return 0, fmt.Errorf("metal: pipeline %s: %s", d.Fragment, describe(problem))
	}
	return pipe, nil
}

// Target owns a texture. When presented via scene.Image the window takes
// its own reference to the last frame, without a CPU readback.
type Target struct {
	obj         id
	owner       *Program
	w, h        int
	managed     bool
	passDesc    id
	attachments [2]*Target
	mode        DepthMode
}

func (t *Target) GPUTexture(api scene.GPUAPI, device, queue uintptr) uintptr {
	if api == scene.Metal && device == t.owner.device && t.obj != 0 {
		t.useMetalQueue(queue)
		return send(t.obj, "retain")
	}
	return 0
}

// The first frame is synchronous. Once the presenter identifies
// its queue, later frames need no CPU fence between the two submissions.
// Changing queues (e.g. drawing in another window) drains the old one.
func (t *Target) useMetalQueue(queue id) {
	p := t.owner
	if queue == p.queue {
		return
	}
	if err := p.drain(); err != nil {
		p.err = err
		return
	}
	if queue == 0 {
		return
	}
	release(&p.queue)
	p.queue = send(queue, "retain")
	p.shared = true
}
func (t *Target) Close() { pool(func() { release(&t.passDesc); release(&t.obj) }) }

// Texture makes a read-only atlas when pixels are given, or a render
// target otherwise. Only the final RGBA texture needs to be readable.
func (p *Program) Texture(w, h int, format Format, pixels []byte, readable bool) (*Target, error) {
	t := &Target{owner: p, w: w, h: h}
	if w <= 0 || h <= 0 || w > 16384 || h > 16384 {
		return nil, fmt.Errorf("metal: invalid target %dx%d", w, h)
	}
	if pixels != nil {
		stride := 4
		if format == R8 || format == R8Uint {
			stride = 1
		}
		if len(pixels) != w*h*stride {
			return nil, errors.New("metal: invalid texture data")
		}
		pool(func() {
			r := Renderer{device: p.device}
			t.obj = r.newTexture(w, h, uint(format), usageShaderRead, pixels, w*stride)
		})
	} else {
		pool(func() {
			desc := send(class("MTLTextureDescriptor"), "texture2DDescriptorWithPixelFormat:width:height:mipmapped:", uintptr(format), uintptr(w), uintptr(h), 0)
			send(desc, "setUsage:", usageRenderTarget|usageShaderRead)
			storage := uintptr(2) // private
			if readable {
				storage = storageShared
				if respondsTo(p.device, "hasUnifiedMemory") && byte(send(p.device, "hasUnifiedMemory")) == 0 {
					storage = storageManaged
					t.managed = true
				}
			}
			send(desc, "setStorageMode:", storage)
			t.obj = send(p.device, "newTextureWithDescriptor:", desc)
		})
	}
	if t.obj == 0 {
		return nil, fmt.Errorf("metal: cannot create %dx%d texture (format %d)", w, h, format)
	}
	return t, nil
}

// ReadRGBA copies a completed, readable RGBA8 target to dst.
func (t *Target) ReadRGBA(dst []byte) error {
	if len(dst) < t.w*t.h*4 || t.obj == 0 {
		return errors.New("metal: invalid readback")
	}
	var err error
	pool(func() {
		if err = t.owner.drain(); err != nil {
			return
		}
		if t.managed {
			cb := send(t.owner.queue, "commandBuffer")
			blit := send(cb, "blitCommandEncoder")
			send(blit, "synchronizeResource:", t.obj)
			send(blit, "endEncoding")
			err = complete(cb)
			if err != nil {
				return
			}
		}
		msgGetBytes(t.obj, sel("getBytes:bytesPerRow:fromRegion:mipmapLevel:"), unsafe.Pointer(&dst[0]), uint(t.w*4), mtlRegion{W: uint(t.w), H: uint(t.h), D: 1}, 0)
	})
	return err
}

// Strip selects program buffer slots for vertex inputs 1 and up.
// The pass selects the uniform buffer, visible to both shader stages.
type Strip struct {
	Pipeline, Vertices, Instances, FirstInstance int
	Buffers                                      [3]int
	Textures                                     [5]*Target
}
type Pass struct {
	Uniform int
	Colors  [2]*Target
	Depth   *Target
	Mode    DepthMode
	Strips  []Strip
}

func (slot *programSlot) upload(device id, data []Buffer) error {
	for len(slot.buffers) < len(data) {
		slot.buffers = append(slot.buffers, programBuffer{})
	}
	for i, input := range data {
		src := input.Data
		b := &slot.buffers[i]
		if len(src) > len(b.data) {
			release(&b.obj)
			b.data = nil
			b.revision = 0
			size := 1 << bits.Len(uint(len(src)-1))
			b.obj = send(device, "newBufferWithLength:options:", uintptr(size), 0)
			addr := send(b.obj, "contents")
			if addr == 0 {
				return fmt.Errorf("metal: cannot map buffer of %d bytes", size)
			}
			b.data = unsafe.Slice((*byte)(ptr(addr)), size)
		}
		from := 0
		if input.Revision != 0 && b.revision == input.Revision && input.Prefix == b.prefix {
			from = input.Prefix
		}
		copy(b.data[from:], src[from:])
		b.revision, b.prefix = input.Revision, input.Prefix
	}
	return nil
}

func (slot *programSlot) wait() error {
	if slot.cb == 0 {
		return nil
	}
	err := waitProgram(slot.cb)
	release(&slot.cb)
	return err
}
func (p *Program) drain() error {
	err := p.err
	for i := range p.slots {
		if e := p.slots[i].wait(); err == nil {
			err = e
		}
	}
	return err
}

// Render is synchronous, including with a connected window.
func (p *Program) Render(buffers []Buffer, passes []Pass) error {
	return p.render(buffers, passes, false)
}

// Submit borrows buffers until it returns. Two independent upload slots
// bound the work in flight. Only reuse, readback or shutdown may wait.
func (p *Program) Submit(buffers []Buffer, passes []Pass) error {
	return p.render(buffers, passes, p.shared)
}
func (p *Program) render(buffers []Buffer, passes []Pass, async bool) error {
	if p.err != nil {
		return p.err
	}
	var err error
	pool(func() {
		slot := &p.slots[p.next]
		if err = slot.wait(); err != nil {
			return
		}
		if err = slot.upload(p.device, buffers); err != nil {
			return
		}
		cb := send(p.queue, "commandBuffer")
		if cb == 0 {
			err = errors.New("metal: no command buffer")
			return
		}
		for _, pass := range passes {
			if err = p.encodePass(cb, slot.buffers, pass); err != nil {
				return
			}
		}
		if !async {
			err = complete(cb)
			return
		}
		slot.cb = send(cb, "retain")
		send(cb, "commit")
		p.next = (p.next + 1) % len(p.slots)
	})
	return err
}
func complete(cb id) error {
	if cb == 0 {
		return errors.New("metal: missing command buffer")
	}
	send(cb, "commit")
	return waitProgram(cb)
}
func waitProgram(cb id) error {
	send(cb, "waitUntilCompleted")
	if send(cb, "status") == statusError {
		return fmt.Errorf("metal: %s", describe(send(cb, "error")))
	}
	return nil
}

// Render pass descriptors own references to their attachments. Keep one
// with its first color target across frames, including the clear values.
func descriptor(pass Pass) id {
	first := pass.Colors[0]
	key := [2]*Target{pass.Colors[1], pass.Depth}
	if first.passDesc != 0 && first.attachments == key && first.mode == pass.Mode {
		return first.passDesc
	}
	release(&first.passDesc)
	d := send(renderPass, "renderPassDescriptor")
	colors := send(d, "colorAttachments")
	for j, t := range pass.Colors {
		if t == nil {
			continue
		}
		a := send(colors, "objectAtIndexedSubscript:", uintptr(j))
		send(a, "setTexture:", t.obj)
		msgSetClearColor(a, sel("setClearColor:"), mtlClearColor{})
		send(a, "setLoadAction:", loadActionClear)
		send(a, "setStoreAction:", storeActionStore)
	}
	if t := pass.Depth; t != nil {
		a := send(d, "depthAttachment")
		send(a, "setTexture:", t.obj)
		if pass.Mode == WriteDepth {
			send(a, "setLoadAction:", loadActionClear)
			msgSetFloat(a, sel("setClearDepth:"), 0)
			send(a, "setStoreAction:", storeActionStore)
		} else {
			send(a, "setLoadAction:", loadActionLoad)
			send(a, "setStoreAction:", 0)
		}
	}
	first.passDesc = send(d, "retain")
	first.attachments, first.mode = key, pass.Mode
	return d
}

func (p *Program) encodePass(cb id, buffers []programBuffer, pass Pass) error {
	enc := send(cb, "renderCommandEncoderWithDescriptor:", descriptor(pass))
	if enc == 0 {
		return errors.New("metal: cannot begin pass")
	}
	if pass.Mode != NoDepth {
		send(enc, "setDepthStencilState:", p.depth[pass.Mode])
	}
	send(enc, "setVertexBuffer:offset:atIndex:", buffers[pass.Uniform].obj, 0, 0)
	send(enc, "setFragmentBuffer:offset:atIndex:", buffers[pass.Uniform].obj, 0, 0)
	for _, draw := range pass.Strips {
		if draw.Instances == 0 {
			continue
		}
		send(enc, "setRenderPipelineState:", p.pipes[draw.Pipeline])
		for j, k := range draw.Buffers {
			if k != 0 {
				send(enc, "setVertexBuffer:offset:atIndex:", buffers[k].obj, 0, uintptr(j+1))
			}
		}
		for j, t := range draw.Textures {
			if t != nil {
				msg2(enc, selSetFragmentTexture, t.obj, uintptr(j))
			}
		}
		msg5(enc, selDraw, primitiveTriStrip, 0, uintptr(draw.Vertices), uintptr(draw.Instances), uintptr(draw.FirstInstance))
	}
	send(enc, "endEncoding")
	return nil
}
func (p *Program) Close() {
	pool(func() {
		_ = p.drain()
		for i := range p.pipes {
			release(&p.pipes[i])
		}
		for i := range p.depth {
			release(&p.depth[i])
		}
		for i := range p.slots {
			slot := &p.slots[i]
			for j := range slot.buffers {
				release(&slot.buffers[j].obj)
			}
			slot.buffers = nil
		}
		release(&p.queue)
		release(&p.device)
	})
}
