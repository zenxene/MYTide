//go:build android || mytide_mobile

package app

import (
	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"log"
	"runtime"
	"time"
)

// Each overlay keeps its mounted contents while closing. Only its pose and
// scrim opacity change during the animation.
// overlayDuration is how long an overlay's slide lasts. On the phone the
// slide draws whole windows at the GPU's pace, so the longer it runs the
// more stuttered frames it shows; a short slide shows none of them, and
// feels snappier. The desktop keeps the long, graceful slide.
func (a *app) overlayDuration() time.Duration {
	if mobileShell && runtime.GOOS == "android" {
		if a.overlayInstant {
			return time.Millisecond // appear at once: one frame, no stutter
		}
	}
	return 400 * time.Millisecond
}

func (a *app) mobileOverlayProgress(state *mobileOverlayMotion, open func() bool) *ui.Animated {
	c := ui.Current()
	progress := ui.NewAnimated(0, ui.Animation{Duration: a.overlayDuration(), Ease: ui.EaseOut})
	// Count the frames one slide drew: the timeline always runs its
	// duration in wall time, so the jank is in the frame count, not the
	// clock. Fewer than one frame per 40 ms means the device cannot
	// animate here, and the next overlays appear in one frame.
	ui.Watch(progress.Get, func(now, _ float32) {
		if !open() || state.slideStart.IsZero() {
			return
		}
		if now < 0.9999 {
			state.slideFrames++
			log.Printf("slideframe now=%.3f frames=%d", now, state.slideFrames)
			return
		}
		asked := state.slideAsked
		frames := state.slideFrames
		state.slideStart = time.Time{}
		state.slideFrames = 0
		if asked <= 0 || runtime.GOOS != "android" {
			return
		}
		if float64(frames)*40.0 < float64(asked)/1e6 {
			a.overlayInstant = true
			log.Printf("overlay: the slide drew %d frames in %.0f ms, the overlays appear at once from here", frames, float64(asked)/1e6)
		}
	})
	ui.Watch(func() struct{ open, still bool } {
		a.settingsRev.Get()
		return struct{ open, still bool }{open(), a.lowOverhead() || c.Preferences().ReduceMotion}
	}, func(v, _ struct{ open, still bool }) {
		state.open = v.open
		if v.still {
			progress.Jump(b2f(v.open))
		} else {
			state.slideAsked = a.overlayDuration()
			if v.open {
				state.slideStart = time.Now()
			} else {
				state.slideStart = time.Time{}
			}
			progress.Animate(b2f(v.open), ui.Animation{Duration: a.overlayDuration(), Ease: ui.EaseOut})
		}
	})
	ui.Watch(progress.Get, func(v, _ float32) { state.progress = v; state.value.Set(v) })
	return progress
}

func (a *app) mobileSheet(height func() float32, content func(*ui.Animated)) {
	c := ui.Current()
	m := &a.mobile
	progress := a.mobileOverlayProgress(&m.sheetMotion, m.sheetOpen.Get)
	pull := ui.NewAnimated(0, ui.Animation{Duration: a.overlayDuration() * 3 / 4})
	m.sheetMotion.pull = 0
	ui.Show(func() bool { return m.sheetOpen.Get() || progress.Get() > 0 }, func() {
		start := time.Now()
		defer func() { probeStep("sheetShow", start) }()
		ui.Overlay(func() {
			ui.Shortcut(0, ui.KeyEscape, a.mobileBack)
			ui.Shortcut(0, ui.KeyBack, a.mobileBack)
			h := func() float32 { size := c.Size().Get(); return min(size.Height*.86, height()*size.Height) }
			back := ui.Box().Key("mytide-sheet-scrim").Style(sty.Position(sty.Absolute), sty.Top(0), sty.Bottom(0), sty.Left(0), sty.Right(0),
				sty.Background(sty.Transparent)).Modal().OnClick(func() { m.sheetOpen.Set(false) })
			back.Children(func() {
				// The scrim stops at the sheet's top edge, which the opaque
				// sheet covers anyway: not drawing behind it halves the
				// dimmed area.
				ui.Box().Style(sty.Position(sty.Absolute), sty.Top(func() float32 { return c.SafeArea().Get().Top }), sty.Left(0), sty.Right(0),
					sty.Bottom(func() float32 {
						v := h()*progress.Get() - pull.Get()
						if v < 0 {
							v = 0
						}
						return v
					}),
					sty.Background(func() sty.Color { return sty.RGBA(0, 0, 0, .52*progress.Get()) })).PassThrough(true)
				h := func() float32 { size := c.Size().Get(); return min(size.Height*.86, height()*size.Height) }
				panel := ui.Column().Key("mytide-sheet").Style(sty.Position(sty.Absolute), sty.Bottom(0), sty.Left(0), sty.Right(0), sty.Height(h), sty.Overflow(sty.Clip),
					sty.Background(a.pal.bg), sty.TextColor(a.pal.text), sty.Shadow(sty.BoxShadow{Y: -12, Blur: 44, Color: sty.RGBA(0, 0, 0, .28)}), sty.Radius(28, 28, 0, 0),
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
