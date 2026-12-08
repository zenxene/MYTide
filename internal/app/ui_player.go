package app

import (
	"fmt"
	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"time"

	"mygo-music/internal/i18n"
	"mygo-music/internal/player"
)

// scrubState is a progress bar's own: the value dragged, while it is, and
// the levels of the music its wave follows.
type scrubState struct {
	v *ui.Signal[float64]
	// held is set while the pointer pressed on the bar is down, wherever
	// it has gone since: Pressed is false off the bar, which is thin.
	held       *ui.Signal[bool]
	active     bool // dragged since the last frame, to seek once let go
	scope      progressScope
	path       ui.Path // reuse the curve's command storage between paints
	lastPos    float64
	nextSample time.Time
}

func secs(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// scrubber shows how far the track is, and seeks where it is dragged or
// clicked. Only the played side of a reactive track moves.
func (a *app) scrubber(st *scrubState, track, fill sty.Color, height float32, reactive bool) ui.Element {
	return a.scrubberTrack(st, track, fill, height, reactive, 4)
}

// The stage uses a finer line without shrinking the seek target.
func (a *app) scrubberTrack(st *scrubState, track, fill sty.Color, height float32, reactive bool, lineWidth float32) ui.Element {
	st.init()
	pl := a.pl
	hovered := ui.NewSignal(false)

	durFn := func() float64 {
		a.ps.dur.Get()
		return max(pl.Duration().Seconds(), 1)
	}

	// Keep st.v synced to playback position when not dragging.
	ui.Watch(func() time.Duration {
		return a.ps.pos.Get()
	}, func(pos, _ time.Duration) {
		if !st.active && !st.held.Peek() {
			st.v.Set(pos.Seconds())
		}
	})

	s := ui.SliderBase(st.v, 0, durFn).Style(sty.Height(height), sty.Cursor(sty.CursorPointer)).FocusRing(false).Label(T("Progress"))
	s.OnHover(func(in bool) { hovered.Set(in) })
	s.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				st.held.Set(true)
				st.active = true
			}
		case ui.PointerRelease, ui.PointerCancel:
			if st.held.Peek() {
				st.held.Set(false)
			}
			if st.active {
				st.active = false
				dur := pl.Duration().Seconds()
				pl.Seek(secs(min(st.v.Peek(), max(0, dur-1))))
			}
		}
	})
	s.OnChange(func() {
		if !st.active && !st.held.Peek() {
			dur := pl.Duration().Seconds()
			pl.Seek(secs(min(st.v.Peek(), max(0, dur-1))))
		}
		s.Repaint()
	})

	hot := ui.NewMemo(func() bool { return hovered.Get() || st.held.Get() })
	thickAnim := ui.AnimateTo(func() float32 {
		if hot.Get() {
			return lineWidth + 2
		}
		return lineWidth
	}, ui.Snappy)
	knobAnim := ui.AnimateTo(func() float32 {
		if hot.Get() {
			return 1
		}
		return 0
	}, ui.Snappy)

	ui.Effect(func() {
		thickAnim.Get()
		knobAnim.Get()
		st.v.Get()
		a.ps.rev.Get()
		a.settingsRev.Get()
		s.Repaint()
	})
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		dur := pl.Duration().Seconds()
		thick, knob := thickAnim.Peek(), knobAnim.Peek()
		wave := reactive && a.settings.ProgressWave && !a.lowOverhead() && !p.ReduceMotion()
		track, fill := p.Theme().Resolve(track), p.Theme().Resolve(fill)
		at := st.v.Peek()
		if !st.active {
			at = pl.Position().Seconds()
		}
		frac := float32(0)
		if dur > 0 {
			frac = float32(min(1, max(0, at/dur)))
		}
		y := r.Y + (r.H-thick)/2
		head, cy := r.X+r.W*frac, r.Y+r.H/2
		if head < r.X+r.W {
			p.Fill(ui.Rect{X: head, Y: y, W: r.X + r.W - head, H: thick}, track, thick/2)
		}
		now := p.Now()
		sampling := wave && dur > 0 && pl.Playing() && pl.Ready() && !pl.Loading() && !st.active
		// Only smooth samples after aligning their phase (see progressScope).
		if !sampling {
			st.scope = progressScope{}
			st.nextSample = time.Time{}
		} else if !now.Before(st.nextSample) {
			trace, live := pl.CurrentWaveform()
			if at < st.lastPos || at-st.lastPos > .35 || !live {
				st.scope = progressScope{}
			}
			if live {
				st.scope.update(trace, now)
			}
			st.lastPos = at
			interval := time.Second / 30
			if !live {
				interval = 250 * time.Millisecond
			}
			st.nextSample = now.Add(interval)
		}
		played := head - r.X
		peak := st.scope.peak
		if wave && played > 0 {
			drawProgressCurve(p, &st.path, r.X, cy, played, r.H, thick, fill, &st.scope)
		} else if played > 0 {
			p.Fill(ui.Rect{X: r.X, Y: y, W: played, H: thick}, fill, thick/2)
		}
		if wave || mobileShell {
			base := max(5, thick+2)
			if mobileShell {
				base = 10
			}
			hh := min(r.H-2, base+4*peak)
			p.Fill(ui.Rect{X: head - 1.5, Y: cy - hh/2, W: 3, H: hh}, fill.Mix(white, .16*peak).Alpha(1-clamp01(knob)), 1.5)
		}
		if knob > 0.01 {
			k := 12 * knob
			p.Shadow(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, k/2, 0, 1, 3, 0, sty.RGBA(0, 0, 0, 0.3))
			p.Fill(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, fill, k/2)
		}
		switch {
		case sampling:
			p.RepaintAfter(max(time.Millisecond, st.nextSample.Sub(now)))
		case a.lowOverhead() && pl.Playing() && !st.active && dur > 0:
			p.RepaintAfter(250 * time.Millisecond)
		case pl.Playing() && !st.active && dur > 0:
			// Again when the fill has moved a pixel of the screen, which
			// takes a good part of a second, rather than every frame.
			perPixel := dur / float64(r.W*p.Scale())
			p.RepaintAfter(max(16*time.Millisecond, secs(perPixel)))
		}
	})
	return s
}

// Midpoint quadratics share their tangent at each join. Endpoint control
// points hold the exact start and playhead positions; no curve can overshoot
// the samples' vertical bounds. Round caps also work for a flat silent trace.
func progressCurve(path *ui.Path, points [][2]float32) {
	path.Reset().Cap(ui.RoundCap).Join(ui.RoundJoin)
	if len(points) == 0 {
		return
	}
	path.MoveTo(points[0][0], points[0][1])
	for i := 0; i+1 < len(points); i++ {
		a, b := points[i], points[i+1]
		path.QuadTo(a[0], a[1], (a[0]+b[0])/2, (a[1]+b[1])/2)
	}
	last := points[len(points)-1]
	path.QuadTo(last[0], last[1], last[0], last[1])
}

func drawProgressCurve(p *ui.Painter, path *ui.Path, x, cy, played, height, thick float32, fill sty.Color, scope *progressScope) {
	// Use the same path at silence and at onset instead of swapping between
	// a rectangle and a fine stroke at an arbitrary signal threshold.
	activity := clamp01(scope.peak / .16)
	activity = activity * activity * (3 - 2*activity)
	stroke := lerp(thick, min(thick, 1.8), activity)
	glow := 3 * activity
	var points [maxProgressPoints][2]float32
	n := progressWavePoints(&points, x, cy, played, max(0, (height-stroke-glow)/2), scope)
	progressCurve(path, points[:n])
	if activity > .001 {
		p.StrokePath(path, stroke+glow, fill.Alpha(.12*activity))
	}
	p.StrokePathGradient(path, stroke, ui.LinearGradient{
		Angle: 90, Oklab: true,
		From: fill.Alpha(1 - .22*activity), To: fill.Mix(white, .18*activity),
	})
}

// The trace is already aligned and band-limited. Keep its endpoints tied to
// the track, and reduce detail on the first few pixels without inventing peaks.
func progressWavePoints(points *[maxProgressPoints][2]float32, x, mid, played, amp float32, s *progressScope) int {
	points[0] = [2]float32{x, mid}
	if played <= 0 {
		return 1
	}
	n := min(scopeKnots, max(1, int(played/2)))
	for i := range n {
		var v float32
		for _, sample := range s.line[i*scopeKnots/n : (i+1)*scopeKnots/n] {
			if abs32(sample) > abs32(v) {
				v = sample
			}
		}
		u := float32(i+1) / float32(n+1)
		edge := min(1, 8*u, 8*(1-u))
		points[i+1] = [2]float32{x + u*played, mid - v*amp*edge*min(1, played/8)}
	}
	points[n+1] = [2]float32{x + played, mid}
	return n + 2
}

// tickTimes redraws the view as the next second of the track begins, for
// the times shown.
func (a *app) tickTimes() {}

// volumeButton is the speaker, which opens the volume in a popover above
// it, as an AppKit popover: a native slider standing up, the volume in
// percent over it. The wheel over the speaker turns it up and down
// without opening it.
func (a *app) volumeButton(color sty.Color) {
	b := iconButtonDyn(
		func() *ui.SVG { return volumeIcon(a.volume.Get()) },
		16,
		func() sty.Color { return color },
		func() string { return T("Volume") },
	).Key("volume-button")
	b.OnClick(func() {
		a.volumeOpen.Set(!a.volumeOpen.Peek())
	})
	b.OnScroll(a.scrollVolume)
	const arrow = 7
	ui.PopoverBase(b, a.volumeOpen, func(panel ui.Element) {
		panel.Key("volume-popover").Style(
			sty.Width(52), sty.Padding(11, 0, 12, 0),
			sty.Radius(12), sty.Background(popColors.fill),
			sty.BorderWidth(0.5), sty.BorderColor(popColors.edge),
			sty.Shadow(sty.BoxShadow{X: 0, Y: 8, Blur: 0, Spread: -4, Color: sty.RGBA(0, 0, 0, 0.2)}),
			sty.Align(sty.Center), sty.Gap(8),
		).Label(T("Volume"))
		panel.Draw(func(p *ui.Painter, r ui.Rect) {
			// The arrow pointing at the speaker, its sides edged as the
			// panel is, over the panel's border.
			cx, foot := r.X+r.W/2, r.Y+r.H
			tip := (&ui.Path{}).MoveTo(cx-arrow-1, foot-0.75).LineTo(cx-1.2, foot+arrow-1.2).
				QuadTo(cx, foot+arrow, cx+1.2, foot+arrow-1.2).LineTo(cx+arrow+1, foot-0.75).Close()
			p.FillPath(tip, p.Theme().Resolve(popColors.fill))
			edge := (&ui.Path{}).MoveTo(cx-arrow-1, foot).LineTo(cx-1.2, foot+arrow-1.2).
				QuadTo(cx, foot+arrow, cx+1.2, foot+arrow-1.2).LineTo(cx+arrow+1, foot)
			p.StrokePath(edge, 0.5, p.Theme().Resolve(popColors.edge))
		})
		ui.Text(func() string {
			return fmt.Sprintf("%d%%", int(a.volume.Get()*100+0.5))
		}).Style(sty.FontSize(11), sty.FontWeight(500), sty.FontFeatures("tnum"), sty.TextColor(a.pal.muted))
		a.nativeVolumeSlider()
	}, ui.Placement{Side: ui.SideTop, Offset: arrow + 3})
}

// popover holds the colors of a popover as AppKit draws them.
type popover struct {
	fill, edge, track, knob sty.Color
}

var popColors = popover{
	fill:  sty.LightDark(sty.Hex("#f6f6f6"), sty.Hex("#2b2b2e")),
	edge:  sty.LightDark(sty.RGBA(0, 0, 0, 0.12), sty.RGBA(255, 255, 255, 0.14)),
	track: sty.LightDark(sty.RGBA(0, 0, 0, 0.12), sty.RGBA(255, 255, 255, 0.16)),
	knob:  sty.LightDark(sty.Hex("#ffffff"), sty.Hex("#ececec")),
}

var popKnobPressed = sty.LightDark(
	sty.Hex("#ffffff").Mix(sty.RGB(0, 0, 0), 0.06),
	sty.Hex("#ececec").Mix(sty.RGB(0, 0, 0), 0.06),
)

func popoverColors(dark bool) popover {
	if dark {
		return popover{fill: sty.Hex("#2b2b2e"), edge: sty.RGBA(255, 255, 255, 0.14), track: sty.RGBA(255, 255, 255, 0.16), knob: sty.Hex("#ececec")}
	}
	return popover{fill: sty.Hex("#f6f6f6"), edge: sty.RGBA(0, 0, 0, 0.12), track: sty.RGBA(0, 0, 0, 0.12), knob: sty.Hex("#ffffff")}
}

// nativeVolumeSlider is a vertical slider as AppKit draws one: a thin
// track, filled with the accent from the foot to a round knob.
func (a *app) nativeVolumeSlider() {
	const knob, track = 20, 4
	s := ui.SliderBase(a.volume, 0, 1, ui.SliderOptions{Orientation: ui.Vertical, Step: 0.01}).
		Key("volume").
		Style(sty.Width(knob+8), sty.Height(124), sty.Padding(knob/2, 0, knob/2, 0)).
		AutoFocus().FocusRing(false).Label(T("Volume"))
	s.OnChange(func() {
		a.pl.SetVolume(a.volume.Peek())
	})
	s.OnScroll(a.scrollVolume)
	accent := a.pal.accent
	ui.Effect(func() {
		a.volume.Get()
		s.Repaint()
	})
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		v := float32(a.volume.Peek())
		top, foot := r.Y+knob/2, r.Y+r.H-knob/2
		x := r.X + (r.W-track)/2
		y := foot - (foot-top)*v
		p.Fill(ui.Rect{X: x, Y: top - track/2, W: track, H: foot - top + track}, p.Theme().Resolve(popColors.track), track/2)
		p.Fill(ui.Rect{X: x, Y: y, W: track, H: foot - y + track/2}, p.Theme().Resolve(accent), track/2)
		k := ui.Rect{X: r.X + (r.W-knob)/2, Y: y - knob/2, W: knob, H: knob}
		p.Shadow(k, knob/2, 0, 0.5, 1.5, 0, sty.RGBA(0, 0, 0, 0.3))
		p.Shadow(k, knob/2, 0, 1, 4, 0, sty.RGBA(0, 0, 0, 0.12))
		fill := popColors.knob
		if p.Pressed() {
			fill = popKnobPressed
		}
		p.Fill(k, p.Theme().Resolve(fill), knob/2)
		p.Border(k, sty.RGBA(0, 0, 0, 0.08), 0.5, knob/2)
	})
}

// wheelVolumeStep is how much one mouse-wheel event turns the volume.
const wheelVolumeStep = 0.03

// scrollVolume turns the volume up as the wheel or the fingers scroll up.
// Fingers on a touchpad turn it as far as they scroll; a mouse wheel turns
// it a fixed step per event, as how far a notch scrolls depends on the
// system's lines-per-notch setting, so a notch was a third of the volume
// on some machines.
func (a *app) scrollVolume(ev ui.ScrollEvent) bool {
	v := min(1, max(0, a.volume.Peek()-volumeScroll(ev)))
	a.volume.Set(v)
	a.pl.SetVolume(v)
	return true
}

// volumeScroll is how much a scroll turns the volume down.
func volumeScroll(ev ui.ScrollEvent) float64 {
	if ev.Precise {
		return float64(ev.DY) / 400
	}
	switch {
	case ev.DY > 0:
		return wheelVolumeStep
	case ev.DY < 0:
		return -wheelVolumeStep
	}
	return 0
}

// volumeIcon is the speaker for volume v: silent, or with one or two waves.
func volumeIcon(v float64) *ui.SVG {
	switch {
	case v == 0:
		return iconMute
	case v < 0.4:
		return iconVolumeLow
	default:
		return iconVolume
	}
}

// muteButton is the speaker, which mutes and unmutes.
func (a *app) muteButton(color sty.Color) {
	iconButtonDyn(
		func() *ui.SVG {
			if a.volume.Get() == 0 {
				return iconMute
			}
			return iconVolume
		},
		16,
		func() sty.Color { return color },
		func() string { return T("Mute") },
	).Key("mute").OnClick(func() {
		v := a.volume.Peek()
		if v > 0 {
			a.mutedFrom = v
			v = 0
		} else {
			v = max(a.mutedFrom, 0.5)
		}
		a.volume.Set(v)
		a.pl.SetVolume(v)
	})
}

// volumeSlider is a slim slider with the speaker before it, which mutes.
func (a *app) volumeSlider(color, track sty.Color, width float32) {
	ui.Row().Style(sty.Gap(4), sty.Align(sty.Center)).Children(func() {
		a.muteButton(color)
		hovered := ui.NewSignal(false)
		pressed := ui.NewSignal(false)
		s := ui.SliderBase(a.volume, 0, 1).Key("volume").Style(sty.Width(width), sty.Height(16)).FocusRing(false).Label(T("Volume"))
		s.OnChange(func() {
			a.pl.SetVolume(a.volume.Peek())
		})
		s.OnHover(func(in bool) { hovered.Set(in) })
		s.OnPress(func(down bool) { pressed.Set(down) })
		thick := ui.AnimateTo(func() float32 {
			if hovered.Get() || pressed.Get() {
				return 5
			}
			return 4
		}, ui.Snappy)
		ui.Effect(func() {
			thick.Get()
			a.volume.Get()
			s.Repaint()
		})
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			th := thick.Peek()
			v := float32(a.volume.Peek())
			y := r.Y + (r.H-th)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: th}, p.Theme().Resolve(track), th/2)
			p.Fill(ui.Rect{X: r.X, Y: y, W: max(th, r.W*v), H: th}, p.Theme().Resolve(color), th/2)
		})
	})
}

// transport is the row of controls: shuffle, previous, play, next, repeat.
func (a *app) transport(color, dim, on sty.Color, size float32) {
	a.transportDyn(color, dim, func() sty.Color { return on }, size)
}

func (a *app) transportDyn(color, dim sty.Color, on func() sty.Color, size float32) {
	pl := a.pl
	ui.Row().Style(sty.Gap(size*0.42), sty.Align(sty.Center), sty.Justify(sty.Center)).Children(func() {
		iconButtonDyn(
			func() *ui.SVG { return iconShuffle },
			size*0.62,
			func() sty.Color {
				if a.ps.shuffle.Get() {
					return on()
				}
				return dim
			},
			func() string { return T("Shuffle") },
		).Key("shuffle").OnClick(func() {
			pl.ToggleShuffle()
		})
		iconButton(iconPrev, size*0.85, color, T("Previous")).Key("prev").OnClick(func() {
			pl.Prev()
		})
		playButton(a.ps.playing.Get, size*1.25, color).Key("play").OnClick(func() {
			pl.TogglePlay()
		})
		iconButton(iconNext, size*0.85, color, T("Next")).Key("next").OnClick(func() {
			pl.Next()
		})
		iconButtonDyn(
			func() *ui.SVG {
				if a.ps.repeat.Get() == player.RepeatOne {
					return iconRepeat1
				}
				return iconRepeat
			},
			size*0.62,
			func() sty.Color {
				if a.ps.repeat.Get() != player.RepeatOff {
					return on()
				}
				return dim
			},
			func() string { return T("Repeat") },
		).Key("repeat").OnClick(func() {
			pl.CycleRepeat()
		})
	})
}

// playerBar runs along the foot of the content: what plays, its controls
// and its progress, and the volume.

// PlayerBar.tsx, accessible over both pages and Now Playing.
func (a *app) queueDrawer() {
	c := ui.Current()
	p, pl := a.pal, a.pl
	ui.Show(a.queueOpen, func() {
		drawer := ui.Column().Key("queue-drawer").Style(sty.Position(sty.Absolute), sty.Right(16),
			sty.Top(func() float32 {
				if a.nowPlaying.Get() {
					return 64
				}
				return topBar() + 8
			}),
			sty.Bottom(func() float32 {
				if a.nowPlaying.Get() {
					return 18
				}
				return playerBarHeight + 12
			}),
			sty.Width(func() float32 { return min(376, max(280, c.Size().Get().Width-32)) }),
			sty.Radius(32), sty.Overflow(sty.Clip), sty.Background(p.card), sty.BorderWidth(.5), sty.BorderColor(p.hairline),
			sty.Enter(sty.X(404), sty.Opacity(0)), sty.Exit(sty.X(404), sty.Opacity(0)), ui.Animate(&ui.Transition{Animation: ui.Snappy}))
		shadowFloat(drawer, p)
		drawer.Children(func() {
			ui.Dynamic(func() {
				a.ps.queueRev.Get()
				a.ps.playing.Get()
				a.queueTab.Get()
				order, at := pl.PlayOrder()
				cur := pl.Current()
				origin := pl.Origin()
				if r := pl.Radio(); r != "" {
					origin = radioLabel(r)
				}

				ui.Column().Style(sty.Grow(1), sty.MinHeight(0)).Children(func() {
					// Drawer header.
					ui.Row().Style(sty.Padding(20, 16, 12, 22), sty.Align(sty.Center), sty.Justify(sty.SpaceBetween), sty.NoShrink(true)).Children(func() {
						ui.Column().Style(sty.Gap(3), sty.Shrink(1), sty.MinWidth(0)).Children(func() {
							ui.Text(T("Playback Queue")).Style(sty.FontSize(18), sty.FontWeight(700), sty.SingleLine(true))
							sub := i18n.Songs(len(order))
							if origin != "" {
								sub = Tf("%s · From “%s”", sub, origin)
							}
							ui.Text(sub).Style(sty.FontSize(12), sty.TextColor(p.muted), sty.SingleLine(true))
						})
						ui.Row().Style(sty.Gap(2), sty.Align(sty.Center), sty.NoShrink(true)).Children(func() {
							clearBtn := iconButton(iconTrash, 16, p.muted, T("Clear Upcoming")).Disabled(at >= len(order)-1)
							if at >= len(order)-1 {
								clearBtn.Style(ui.LiveOpacity(0.38))
							}
							clearBtn.OnClick(func() {
								if pl.ClearUpcoming() {
									a.toast.Set(T("Cleared upcoming queue"))
								}
							})
							iconButton(iconX, 17, p.muted, T("Close Queue")).OnClick(func() {
								a.queueOpen.Set(false)
							})
						})
					})
					if cur == nil || len(order) == 0 {
						ui.Column().Style(sty.Grow(1), sty.Align(sty.Center), sty.Justify(sty.Center), sty.Padding(24), sty.Gap(8)).Children(func() {
							ui.Icon(iconPlaylist).Style(sty.Width(28), sty.Height(28), sty.TextColor(p.faint))
							ui.Text(T("Nothing in the queue yet")).Style(sty.FontSize(13.5), sty.TextColor(p.muted))
						})
						return
					}

					// Current track card in warm/dynamic tint.
					ap := a.currentArtPal()
					curCard := ui.Row().Key("drawer-cur").Style(sty.Margin(0, 14, 12, 14), sty.Padding(12), sty.Gap(12), sty.Radius(24), sty.Align(sty.Center), sty.Background(ap.accent.Alpha(0.22)), sty.NoShrink(true))
					curCard.Children(func() {
						cov := a.coverSeeded(cur.Album.ImageURL, cur.Album.ID+cur.Album.Name+cur.Name+cur.ID, 120, 52, 14)
						shadowSoft(cov, p)
						ui.Column().Style(sty.Grow(1), sty.MinWidth(0), sty.Gap(2)).Children(func() {
							ui.Text(T("Now Playing")).Style(sty.FontSize(10.5), sty.FontWeight(700), sty.LetterSpacing(0.6), sty.TextColor(p.muted), sty.SingleLine(true))
							ui.Text(cur.Name).Style(sty.FontSize(14.5), sty.FontWeight(600), sty.SingleLine(true))
							ui.Text(cur.ArtistNames()).Style(sty.FontSize(12), sty.TextColor(p.muted), sty.SingleLine(true))
						})
						ui.Box().Style(sty.Padding(0, 4, 0, 0), sty.NoShrink(true)).Children(func() {
							if pl.Playing() {
								a.nowPlayingBars()
							} else {
								ui.Icon(iconPause).Style(sty.Width(15), sty.Height(15), sty.TextColor(p.muted))
							}
						})
					})

					ui.Row().Key("queue-tabs").Style(sty.Padding(0, 20, 8, 20), sty.Gap(8), sty.NoShrink(true)).Children(func() {
						for i, label := range []string{T("Pending"), T("Recommended")} {
							bg, fg := sty.Transparent, p.muted
							if a.queueTab.Peek() == i {
								bg, fg = p.card2, p.text
							}
							pillButton(nil, label, bg, fg).OnClick(func() {
								a.queueTab.Set(i)
								a.drawerList.ScrollTo(0, 0)
							})
						}
					})
					// The former cover wall used the entire queue. Retain that data in
					// Recommended; Pending contains only tracks after the current one.
					others := make([]int, 0, len(order))
					for r := range order {
						if (a.queueTab.Peek() == 0 && r > at) || (a.queueTab.Peek() == 1 && r != at) {
							others = append(others, r)
						}
					}
					if len(others) == 0 {
						label := T("No upcoming songs")
						if a.queueTab.Peek() == 1 {
							label = T("No recommendations")
						}
						ui.Column().Style(sty.Grow(1), sty.Align(sty.Center), sty.Justify(sty.Center), sty.Padding(20)).Children(func() {
							ui.Text(label).Style(sty.FontSize(13), sty.TextColor(p.faint))
						})
						return
					}
					queue := pl.Queue()

					ui.List(others, func(r int) int { return order[r] }, func(r int, _ ui.ListRow) {
						qi := order[r]
						if qi < 0 || qi >= len(queue) {
							return
						}
						tr := &queue[qi]
						earlier := r < at
						row := ui.ButtonBase().Key(qi).Style(sty.Height(56), sty.Padding(0, 10, 0, 10), sty.Gap(12), sty.Radius(16), sty.Align(sty.Center)).
							FocusRing(false).Label(tr.Name).ContextMenu(a.songItems(tr, ""))
						hovered := ui.NewSignal(false)
						row.OnHover(hovered.Set).Style(sty.Hover(sty.Background(p.hover)))
						if tr.Unavailable {
							row.Style(ui.LiveOpacity(0.45))
						}
						removed := false
						row.Children(func() {
							a.coverSeeded(tr.Album.ImageURL, tr.Album.ID+tr.Album.Name+tr.Name+tr.ID, 96, 42, 11)
							ui.Column().Style(sty.Grow(1), sty.MinWidth(0), sty.Gap(2)).Children(func() {
								titleCol := p.text
								if earlier {
									titleCol = p.muted
								}
								ui.Text(tr.Name).Style(sty.FontSize(13.5), sty.FontWeight(500), sty.TextColor(titleCol), sty.SingleLine(true))
								ui.Text(tr.ArtistNames()).Style(sty.FontSize(12), sty.TextColor(p.muted), sty.SingleLine(true))
							})
							ui.Show(hovered, func() {
								rm := iconButton(iconX, 14, p.muted, T("Remove from Queue")).Style(sty.Width(28), sty.Height(28))
								rm.OnClick(func() {
									removed = true
									pl.RemoveOrder(r)
								})
							}, func() {
								ui.Text(clock(tr.Length())).Style(sty.SingleLine(true), sty.NoShrink(true), sty.FontSize(12), sty.FontFeatures("tnum"), sty.TextColor(p.faint))
							})
						})
						row.OnClick(func() {
							if !removed && !tr.Unavailable {
								pl.Jump(qi)
							}
						})
					}).Key("drawer-list").TrackScroll(a.drawerList).
						Style(sty.Grow(1), sty.Padding(0, 12, 16, 12), sty.Gap(2))
				})

			})
		})
	})
}

func (st *scrubState) init() {
	if st.v == nil {
		st.v = ui.NewSignal(0.0)
	}
	if st.held == nil {
		st.held = ui.NewSignal(false)
	}
}

func (a *app) inlineVolumeBar(color, track sty.Color, width float32) {
	hot := ui.NewSignal(false)
	bar := ui.SliderBase(a.volume, 0, 1).Key("inline-volume").Style(sty.Width(width), sty.Height(22), sty.Cursor(sty.CursorPointer)).FocusRing(false).Label(T("Adjust Volume"))
	bar.OnChange(func() { a.pl.SetVolume(a.volume.Peek()) }).OnScroll(a.scrollVolume).OnHover(hot.Set)
	thick := ui.AnimateTo(func() float32 {
		if hot.Get() {
			return 5.5
		}
		return 4
	}, ui.Snappy)
	knob := ui.AnimateTo(func() float32 { return b2f(hot.Get()) }, ui.Snappy)
	ui.Effect(func() { thick.Get(); knob.Get(); a.volume.Get(); bar.Repaint() })
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		h, k := thick.Peek(), knob.Peek()
		v := float32(a.volume.Peek())
		x := r.X + r.W*v
		y := r.Y + (r.H-h)/2
		fg, bg := p.Theme().Resolve(color), p.Theme().Resolve(track)
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: h}, bg, h/2)
		p.Fill(ui.Rect{X: r.X, Y: y, W: max(h, x-r.X), H: h}, fg, h/2)
		if k > .02 {
			rad := 6.5 * k
			p.Fill(ui.Rect{X: x - rad, Y: r.Y + r.H/2 - rad, W: 2 * rad, H: 2 * rad}, fg, rad)
		}
	})
}
