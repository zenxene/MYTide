package ui

import (
	"errors"
	"log"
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
	start := time.Now()
	r.w.MakeCurrent()
	if err := r.Renderer.Render(s); err != nil {
		return err
	}
	if !r.Drew() {
		return nil
	}
	// A probe, where MYGO_SWAP_LOG names a file: how long a frame takes to
	// show, which is where the GPU's fence and the buffer queue wait, apart
	// from everything else the frame costs. Temporary, measurement only.
	//
	// The whole present is what counts, not the swap alone: a driver that
	// queues a buffer and returns at once spends the frame's time inside
	// the draws of the next one, waiting for the GPU there. Measured on
	// eglSwapBuffers only, a phone whose frames take 60 ms reported swaps of
	// 1.4 ms, never counted as slow, and kept animating overlays at the pace
	// it could not keep. The device's own verdict: three presents past 40 ms
	// of the last ten mean the GPU cannot keep the animation pace (a healthy
	// one keeps every present inside the vsync), so MYGO_SLOW_GPU asks the
	// app to show overlays in one frame. It is reached after four presents,
	// not ten: an idle app draws only what it is asked to, so waiting for
	// ten would leave the first taps stuttering on exactly the devices this
	// is for. A stray fast present does not reset the count: the wait comes
	// and goes with the vsync.
	swapStart := time.Now()
	err := r.w.Swap()
	swap := time.Since(swapStart)
	took := time.Since(start)
	if len(swaps) == 0 {
		log.Printf("mygo: swap probe active, the first present took %.1f ms (%.1f of them in the swap)",
			float64(took)/1e6, float64(swap)/1e6)
	}
	swaps = append(swaps, took > 40*time.Millisecond)
	if len(swaps) > 10 {
		swaps = swaps[len(swaps)-10:]
	}
	presents++
	if presents <= 40 {
		// Startup is not the app's pace: the first frames carry the
		// fonts, the shaders and the uploads, and run slow on every
		// device. Judging them would call a phone slow that keeps up
		// once it is up, and keep its overlays from animating for the
		// rest of the session.
		return err
	}
	slow := 0
	for _, s := range swaps {
		if s {
			slow++
		}
	}
	if len(swaps) >= 4 && slow >= 3 && os.Getenv("MYGO_SLOW_GPU") != "1" {
		os.Setenv("MYGO_SLOW_GPU", "1")
		log.Printf("mygo: %d of the last %d presents past 40 ms; overlays appear at once on this device", slow, len(swaps))
	}
	return err
}

var swaps []bool

// presents counts the presents this process made, so that the slow-GPU verdict
// waits for the app to be up.
var presents int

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
