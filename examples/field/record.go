package main

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func output(name string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		return nil, err
	}
	return os.Create(name)
}
func savePNG(name string, img *image.RGBA, scale int) error {
	if scale > 1 {
		w, h := img.Rect.Dx()*scale, img.Rect.Dy()*scale
		if !validOutput(w, h) {
			return errors.New("shot too large")
		}
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		enlarge(dst, img, scale, 0, 0)
		img = dst
	}
	file, err := output(name)
	if err != nil {
		return err
	}
	err = png.Encode(file, img)
	return errors.Join(err, file.Close())
}

func validOutput(w, h int) bool { return w > 0 && h > 0 && w <= 32768 && h <= 32768 && w*h <= 1<<27 }

// ox and oy are measured in output pixels. A film reserves a one-pixel
// border on every side for subpixel camera motion.
func enlarge(dst, src *image.RGBA, scale, ox, oy int) {
	for y := range dst.Rect.Dy() {
		row := dst.Pix[y*dst.Stride : (y+1)*dst.Stride]
		if y > 0 && (y+oy)%scale != 0 {
			copy(row, dst.Pix[(y-1)*dst.Stride:])
			continue
		}
		pixels := src.Pix[(y+oy)/scale*src.Stride:]
		if scale == 1 {
			copy(row, pixels[ox*4:])
			continue
		}
		for x := range dst.Rect.Dx() {
			i := (x + ox) / scale * 4
			copy(row[x*4:], pixels[i:i+4])
		}
	}
}

type movie struct {
	cmd   *exec.Cmd
	input io.WriteCloser
	frame *image.RGBA
	scale int
}

func record(path string, width, height, scale int) (*movie, error) {
	w, h := (width-2)*scale, (height-2)*scale
	m, err := openMovie(path, w, h, 60)
	if err != nil {
		return nil, err
	}
	m.frame, m.scale = image.NewRGBA(image.Rect(0, 0, w, h)), scale
	return m, nil
}

// The compositor already supplies a full-size RGBA frame. Only the
// benchmark needs a separate buffer for camera offsets and enlargement.
func openMovie(path string, w, h, fps int) (*movie, error) {
	if !validOutput(w, h) {
		return nil, errors.New("invalid video size")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	args := []string{"-v", "error", "-y", "-f", "rawvideo", "-pix_fmt", "rgba", "-s", fmt.Sprintf("%dx%d", w, h), "-r", strconv.Itoa(fps), "-i", "-"}
	if strings.EqualFold(filepath.Ext(path), ".mp4") {
		args = append(args, "-c:v", "libx264", "-crf", "15", "-preset", "fast", "-vf", "pad=ceil(iw/2)*2:ceil(ih/2)*2", "-pix_fmt", "yuv420p", "-movflags", "+faststart")
	} else {
		args = append(args, "-c:v", "libx264rgb", "-crf", "0", "-preset", "ultrafast")
	}
	dest, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command("ffmpeg", append(args, dest)...)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		return nil, fmt.Errorf("--video requires ffmpeg: %w", err)
	}
	return &movie{cmd: cmd, input: in}, nil
}
func (m *movie) write(img *image.RGBA, beside vec) error {
	offset := func(v float32) int { return min(2*m.scale, max(0, int(round((1+v)*float32(m.scale))))) }
	enlarge(m.frame, img, m.scale, offset(beside[0]), offset(beside[1]))
	_, err := m.input.Write(m.frame.Pix)
	return err
}
func (m *movie) close() error {
	if m.input == nil {
		return nil
	}
	err := m.input.Close()
	m.input = nil
	return errors.Join(err, m.cmd.Wait())
}
