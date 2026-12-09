package ui

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/egoist/mygo/internal/gpu/gl"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
)

// newGPURenderer returns an OpenGL ES renderer drawing into the surface's
// ANativeWindow, with an EGL context of its own.
func newGPURenderer(n platform.SurfaceNative) (gpuRenderer, error) {
	if n.Window == 0 {
		return nil, nil
	}
	w, err := gl.NewWindow(n.Window)
	if err != nil {
		return nil, err
	}
	r, err := gl.New()
	if err != nil {
		w.Release()
		return nil, err
	}
	// A frame that changes nothing, as after Window.Invalidate, draws
	// nothing and is not swapped: the surface keeps showing the last
	// one, and the GPU, which the views' frames share, stays free (#2339).
	r.Unchanged = true
	return &windowRenderer{Renderer: r, w: w}, nil
}

// windowRenderer draws a frame and shows it: an EGL window's buffers keep
// nothing from one frame to the next, so frames draw whole, but for one
// the same as the last, which draws nothing and is not swapped
// (gl.Renderer.Unchanged); the first frame on a new EGL surface, after a
// resize or the background, draws (Invalidate). It outlives the
// SurfaceView's surface (renewableRenderer): as the app goes to the
// background and comes back, the EGL context and the renderer's
// programs, atlases and textures stay, and only the EGL surface is made
// anew, in milliseconds rather than the second making them again took,
// past the second Android waits for the window's first draw (#2055).
type windowRenderer struct {
	*gl.Renderer
	w *gl.Window
}

func (r *windowRenderer) Render(s *scene.Scene) error {
	r.w.MakeCurrent()
	if err := r.Renderer.Render(s); err != nil {
		return err
	}
	if !r.Drew() {
		return nil
	}
	// A probe, where MYGO_SWAP_LOG names a file: how long the swap takes,
	// which is where the GPU's fence and the buffer queue wait, apart
	// from everything else the frame costs. Temporary, measurement only.
	if p := os.Getenv("MYGO_SWAP_LOG"); p != "" {
		start := time.Now()
		err := r.w.Swap()
		took := time.Since(start)
		f, e := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if e == nil {
			fmt.Fprintf(f, "swap %.1f\n", float64(took)/1e6)
			f.Close()
		}
		return err
	}
	return r.w.Swap()
}

func (r *windowRenderer) Release() {
	r.w.MakeCurrent()
	r.Renderer.Release()
	r.w.Release()
}

var _ renewableRenderer = (*windowRenderer)(nil)

func (r *windowRenderer) Detach() { r.w.Detach() }

func (r *windowRenderer) Attach(n platform.SurfaceNative) error {
	if n.Window == 0 {
		return errors.New("ui: no window to draw into")
	}
	return r.w.Attach(n.Window)
}
