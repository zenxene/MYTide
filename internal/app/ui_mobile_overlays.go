//go:build android || mytide_mobile

package app

import (
	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"runtime"
	"time"
)

// scrim is the dimming an overlay lays over the page: at full strength from
// the frame it mounts, not faded with the slide.
//
// A scrim whose opacity moves changes every pixel of the window on every frame
// of the slide, so the renderer can redraw nothing less than the whole window
// per frame, which on the phone costs the frame (see stats.go: a window of
// fills is 26 ms). Held still, the slide redraws only the band the panel
// crosses, and stays smooth.
var scrim = sty.RGBA(0, 0, 0, .52)

// Each overlay keeps its mounted contents while closing. Only its pose and
// scrim opacity change during the animation.
// overlayDuration is how long an overlay's slide lasts. On the phone the
// slide draws whole windows at the GPU's pace, so the longer it runs the
// more stuttered frames it shows; a short slide shows none of them, and
// feels snappier. The desktop keeps the long, graceful slide.
func (a *app) overlayDuration() time.Duration {
	// A phone shades a shade of a window for every layer of the page: the
	// drawer's frame shades 4.4 Mpx for a 1.0 Mpx window, and one frame takes
	// 60-90 ms on this device. A long slide would show a handful of frames
	// spread over that time, and the panel would be seen creeping in. One
	// frame instead puts it where the tap asked, on every Android device,
	// without waiting for a probe to call the GPU slow.
	if mobileShell && runtime.GOOS == "android" {
		return time.Millisecond
	}
	return 400 * time.Millisecond
}

func (a *app) mobileOverlayProgress(state *mobileOverlayMotion, open func() bool) *ui.Animated {
	if state.anim != nil {
		return state.anim
	}
	// A value made afresh each build sits at 0 for good, because nothing
	// ever sets it: the panel then keeps its closed pose, off the edge,
	// and never slides in at all. Make it once and keep it in state, so a
	// panel mounted again starts where the last one ended.
	state.anim = ui.NewAnimated(0, ui.Animation{Duration: 400 * time.Millisecond, Ease: ui.EaseOut})
	return state.anim
}

// mobileOverlayFollow moves an overlay's slide to where open says, and keeps
// the state the status bars and the tests read in step with it. It is called
// from the overlay's own body, which is where effects run and re-run as what
// they read changes.
func (a *app) mobileOverlayFollow(state *mobileOverlayMotion, anim *ui.Animated, open func() bool) {
	c := ui.Current()
	ui.Effect(func() {
		to := float32(0)
		if open() {
			to = 1
		}
		// The pace is read here, not when the value was made: a device that
		// proves it cannot animate shows the overlay in one frame, and it
		// proves that only after the first frames it draws.
		if d := a.overlayDuration(); d <= time.Millisecond || a.lowOverhead() || c.Preferences().ReduceMotion {
			anim.Jump(to)
		} else {
			anim.Animate(to, ui.Animation{Duration: d, Ease: ui.EaseOut})
		}
		v := anim.Get()
		state.progress = v
		if state.value != nil {
			state.value.Set(v)
		}
	})
}

func (a *app) mobileSheet(height func() float32, content func(*ui.Animated)) {
	c := ui.Current()
	m := &a.mobile
	progress := a.mobileOverlayProgress(&m.sheetMotion, m.sheetOpen.Get)
	pull := ui.NewAnimated(0, ui.Animation{Duration: a.overlayDuration() * 3 / 4})
	m.sheetMotion.pull = 0
	// sheetCorner is the sheet's rounded top-corner radius. The scrim reaches
	// this far under the sheet so the corners are dimmed too.
	const sheetCorner = float32(28)
	ui.Show(func() bool { return m.sheetOpen.Get() || progress.Get() > 0 }, func() {
		start := time.Now()
		defer func() { probeStep("sheetShow", start) }()
		a.mobileOverlayFollow(&m.sheetMotion, progress, m.sheetOpen.Get)
		ui.Overlay(func() {
			ui.Shortcut(0, ui.KeyEscape, a.mobileBack)
			ui.Shortcut(0, ui.KeyBack, a.mobileBack)
			h := func() float32 { size := c.Size().Get(); return min(size.Height*.86, height()*size.Height) }
			back := ui.Box().Key("mytide-sheet-scrim").Style(sty.Position(sty.Absolute), sty.Top(0), sty.Bottom(0), sty.Left(0), sty.Right(0),
				sty.Background(sty.Transparent)).Modal().OnClick(func() { m.sheetOpen.Set(false) })
			back.Children(func() {
				// The scrim reaches under the sheet's rounded top corners:
				// the sheet is opaque and covers the overlap, but rounding
				// left gaps at both corners where the main page showed.
				ui.Box().Style(sty.Position(sty.Absolute), sty.Top(func() float32 { return c.SafeArea().Get().Top }), sty.Left(0), sty.Right(0),
					sty.Bottom(func() float32 {
						v := h()*progress.Get() - pull.Get() - sheetCorner
						if v < 0 {
							v = 0
						}
						return v
					}),
					sty.Background(scrim)).PassThrough(true)
				h := func() float32 { size := c.Size().Get(); return min(size.Height*.86, height()*size.Height) }
				panel := ui.Column().Key("mytide-sheet").Style(sty.Position(sty.Absolute), sty.Bottom(0), sty.Left(0), sty.Right(0), sty.Height(h), sty.Overflow(sty.Clip),
					sty.Background(a.pal.bg), sty.TextColor(a.pal.text), sty.Shadow(sty.BoxShadow{Y: -12, Blur: 44, Color: sty.RGBA(0, 0, 0, .28)}), sty.Radius(sheetCorner, sheetCorner, 0, 0),
					ui.LivePose(func() sty.Transform { return sty.Transform{Y: h()*(1-progress.Get()) + pull.Get()} })).OnClick(func() {})
				panel.Children(func() {
					handle := ui.Box().Key("sheet-grabber").Style(sty.Height(24), sty.NoShrink(true), sty.Align(sty.Center), sty.Justify(sty.Center)).Label(T("Close"))
					a.mobileSheetDrag(handle, pull)
					handle.Children(func() {
						ui.Box().Style(sty.Width(36), sty.Height(4), sty.Radius(2), sty.Background(a.pal.faint.Alpha(.55)))
					})
					ui.Column().Style(sty.Grow(1), sty.MinHeight(0), sty.PaddingBottom(func() float32 { return c.SafeArea().Get().Bottom })).Children(func() {
						ui.DynamicOn(m.sheetRev.Get, func(int) { content(pull) })
					})
				})
			})
		})
	})
}

func (a *app) mobileSheetDrag(handle ui.Element, pull *ui.Animated) {
	var start float32
	held := false
	handle.Draggable(nil, ui.DraggableOptions{Axis: sty.Vertical, Bounds: &ui.Rect{}, Rigid: true})
	handle.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				held = true
				start = ev.Window.Y
			}
		case ui.PointerMove:
			if held {
				a.mobile.sheetMotion.pull = max(float32(0), ev.Window.Y-start)
				pull.Jump(a.mobile.sheetMotion.pull)
			}
		case ui.PointerRelease, ui.PointerCancel:
			if !held {
				return
			}
			held = false
			if ev.Kind == ui.PointerRelease && a.mobile.sheetMotion.pull > 80 {
				a.mobile.sheetOpen.Set(false)
			}
			a.mobile.sheetMotion.pull = 0
			pull.Animate(0, ui.Animation{Duration: a.overlayDuration() * 3 / 4})
		}
	})
}

// Decorative motion follows the live low-overhead preference without remounting
// its contents; an exact lyric boundary still updates the retained text.
func (a *app) mobileAnimateTo(value func() float32, animation ui.Animation) *ui.Animated {
	c := ui.Current()
	v := ui.NewAnimated(ui.Untrack(value), animation)
	type target struct {
		value float32
		still bool
	}
	ui.Watch(func() target {
		a.settingsRev.Get()
		return target{value(), a.lowOverhead() || c.Preferences().ReduceMotion}
	}, func(to, _ target) {
		if to.still {
			v.Jump(to.value)
		} else {
			v.Animate(to.value, animation)
		}
	})
	return v
}
