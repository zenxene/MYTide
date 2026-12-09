package app

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo"
	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

var white = sty.RGB(255, 255, 255)

// npSpring is how Now Playing comes and goes, sliding up from below the
// window and back down out of it, and how it springs back from a pull too
// short to close it.
var npSpring = ui.SpringOptions{Duration: 340 * time.Millisecond}

// npFade is how Now Playing comes and goes while the desktop asks for less
// motion: it fades, in place.
var npFade = ui.Animation{Duration: 200 * time.Millisecond, NonMotion: true}

// npState tracks Now Playing opening and closing, and reports whether it is
// open and whether it has come to rest, open or closed, as it last showed.
// Call it once a build, before the window's content.
func (a *app) syncNPButtons(open bool) {
	if open == a.npOpen {
		return
	}
	a.npOpen = open
	if a.win != nil {
		buttons := mygo.ThemeSystem
		if open {
			buttons = mygo.ThemeDark
		}
		a.win.SetWindowButtonsTheme(buttons)
	}
}

// npAtRest reports whether Now Playing showed at rest: all open, with
// nothing pulling on it, or all gone.
func (a *app) npAtRest(open bool) bool {
	if open {
		return a.npT.Get() >= 1 && a.npShift.Get() == 0 && !a.npHeld.Get()
	}
	return a.npT.Get() <= 0
}

// nowPlayingLayer holds Now Playing over the whole window. It slides up
// from below the window as it opens, and back down out of it as it closes;
// with less motion, it only fades. Pulled down, it follows the pointer,
// and let go far or fast enough it falls the rest of the way; otherwise it
// springs back. The layer stays on top all the way, rather than leaving as
// an exit transition would, under the rest of the window: that would show
// it going over the sidebar's material while the page above it hid it at
// once.
func (a *app) nowPlayingLayer(npOpen *ui.Memo[bool]) {
	c := ui.Current()
	size := c.Size()

	initT := float32(0)
	if npOpen.Peek() {
		initT = 1
	}
	openAnim := ui.NewAnimated(initT, ui.Animation{Spring: npSpring})
	pullAnim := ui.NewAnimated(0, ui.Animation{Spring: npSpring})

	// Mirror animated values into app signals for npMorph/npRise/bar cover.
	ui.Watch(openAnim.Get, func(v, _ float32) { a.npT.Set(v) })
	ui.Watch(pullAnim.Get, func(v, _ float32) { a.npShift.Set(v) })

	stillMemo := ui.NewMemo(func() bool { return true })
	ui.Watch(stillMemo.Get, func(v, _ bool) { a.npStill.Set(v) })

	var customClose bool
	ui.Watch(npOpen.Get, func(open, prev bool) {
		if open == prev {
			return
		}
		if !open && customClose {
			customClose = false
			return
		}
		target := float32(0)
		if open {
			target = 1
		}
		if c.Preferences().ReduceMotion {
			openAnim.Animate(target, npFade)
		} else {
			openAnim.Animate(target, ui.Animation{Spring: npSpring})
		}
		if !open {
			a.npHeld.Set(false)
			a.npPull = 0
			pullAnim.Animate(0, ui.Animation{Spring: npSpring})
		}
	})

	visible := ui.NewMemo(func() bool {
		if a.ps.track.Get() == nil {
			return false
		}
		return npOpen.Get() || openAnim.Get() > 0 || !openAnim.Settled()
	})
	ui.Watch(visible.Get, func(vis, _ bool) {
		if !vis {
			a.queueAt = -1
			a.backdropCache.canvas = nil
			a.backdropCache.before = nil
			a.backdropCache.art = nil
		}
	})

	// Pull-down gesture state on the layer.
	var (
		pressing bool
		startY   float32
		samples  [8]pullSample
		nsamp    int
	)
	record := func(now time.Time, y float32) {
		if nsamp < len(samples) {
			samples[nsamp] = pullSample{now, y}
			nsamp++
			return
		}
		copy(samples[:], samples[1:])
		samples[len(samples)-1] = pullSample{now, y}
	}
	velocity := func(now time.Time) float32 {
		if nsamp < 2 {
			return 0
		}
		last := samples[nsamp-1]
		if now.Sub(last.at) > 100*time.Millisecond {
			return 0
		}
		first := samples[0]
		for i := nsamp - 2; i >= 0; i-- {
			first = samples[i]
			if last.at.Sub(first.at) >= 60*time.Millisecond {
				break
			}
		}
		dt := last.at.Sub(first.at).Seconds()
		if dt <= 0.001 {
			return 0
		}
		return (last.y - first.y) / float32(dt)
	}

	layer := ui.Box().Key("now-playing-layer").Style(
		sty.Position(sty.Absolute), sty.Top(0), sty.Left(0), sty.Right(0), sty.Bottom(0),
		sty.Invisible(func() bool { return !visible.Get() }),

		ui.LiveOpacity(func() float32 {
			if c.Preferences().ReduceMotion {
				if t := openAnim.Get(); t < 1 {
					return max(t, 0)
				}
			}
			return 1
		}),
		ui.LivePose(func() sty.Transform {
			t, shift := openAnim.Get(), pullAnim.Get()
			reduce := c.Preferences().ReduceMotion
			still := stillMemo.Get()
			h := max(1, size.Get().Height)
			if still && !reduce {
				// Slide up/down and follow pull down.
				if k := 1 - clamp01(t); k > 0 || shift != 0 {
					return sty.Transform{Y: h*k + shift}
				}
				return sty.Transform{}
			}
			if !still && shift != 0 {
				pulled := clamp01(shift / h)
				sc := 1 - 0.12*pulled
				return sty.Transform{
					OriginX: sty.Frac(0.5),
					OriginY: sty.Frac(0),
					Scale:   sc,
					Y:       shift,
				}
			}
			return sty.Transform{}
		}),
	).PassThrough(func() bool {
		return !npOpen.Get()
	})

	// Let a finger starting on a child hand its vertical drag to the player,
	// while nested scrollers retain scrolling in their own direction. The
	// pull animation owns the pose, so the recognizer itself stays at zero.
	layer.Draggable(nil, ui.DraggableOptions{Axis: sty.Vertical, Bounds: &ui.Rect{}, Rigid: true})
	layer.OnPointer(func(ev ui.PointerEvent) {
		h := max(1, size.Get().Height)
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 || !npOpen.Peek() {
				return
			}
			pressing = true
			startY = ev.Window.Y
			nsamp = 0
			record(c.Now(), ev.Window.Y)
		case ui.PointerMove:
			if !pressing || !npOpen.Peek() {
				return
			}
			dy := ev.Window.Y - startY
			if !a.npHeld.Peek() && math.Abs(float64(dy)) < 3 {
				return
			}
			a.npHeld.Set(true)
			a.npPull = dy
			record(c.Now(), ev.Window.Y)
			// Pulled up, it gives less and less.
			pullAnim.Jump(ui.Rubberband(dy, 0, h, h))
		case ui.PointerRelease, ui.PointerCancel:
			if !pressing {
				return
			}
			pressing = false
			held := a.npHeld.Peek()
			pull := a.npPull
			a.npHeld.Set(false)
			a.npPull = 0
			if held && npOpen.Peek() && ev.Kind == ui.PointerRelease {
				vy := velocity(c.Now())
				if pull > h*0.2 || (pull > 24 && vy > 700) {
					// Let go far enough, or thrown: it falls the rest of the way
					// as fast as it was thrown.
					sp := npSpring
					sp.Velocity = -max(vy, 0) / h
					customClose = true
					a.nowPlaying.Set(false)
					if c.Preferences().ReduceMotion {
						openAnim.Animate(0, npFade)
					} else {
						openAnim.Animate(0, ui.Animation{Spring: sp})
					}
				}
			}
			pullAnim.Animate(0, ui.Animation{Spring: npSpring})
		}
	})

	layer.Children(func() {
		ui.Show(visible.Get, func() {
			a.nowPlayingView()
		})
	})
}

// npBreathe scales e, a cover that breathes, to scale: there as a pose
// moves it, while Now Playing is open.
func (a *app) npBreathe(e ui.Element, scale float32) {
	e.Style(sty.Scale(scale), ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: .25}}, Pose: true}))
}

// nowPlayingView fills the window with what plays: its cover over a slow
// drift of its own colors, the controls, and lyrics that follow the song.
func (a *app) nowPlayingView() {
	c := ui.Current()
	art := ui.NewMemo(func() *artwork {
		tr := a.ps.track.Get()
		if tr == nil {
			return nil
		}
		a.settingsRev.Get()
		return a.art.watch(sized(tr.Album.ImageURL, 600), !a.lowOverhead())
	})
	ui.Watch(art.Get, func(next, _ *artwork) {
		if next != nil {
			a.npArt = next
		}
	})
	tint := ui.NewMemo(func() sty.Color {
		if a.lowOverhead() {
			return sty.Hex("#1d1c19")
		}
		shown := art.Get()
		if shown == nil {
			shown = a.npArt
		}
		if shown != nil && !shown.failed {
			return shown.tint
		}
		return sty.RGB(120, 120, 130)
	})
	bg := ui.AnimateColorTo(func() sty.Color { return tint.Get().Mix(sty.Hex("#1d1c19"), .72) }, ui.Animation{Duration: 700 * time.Millisecond})
	root := ui.Box().Key("now-playing").Style(sty.Position(sty.Absolute), sty.Top(0), sty.Left(0), sty.Right(0), sty.Bottom(0), sty.Background(bg.Get), sty.TextColor(white))
	shown := a.observeImmersiveInput(root)
	root.Children(func() {
		ui.DynamicOn(func() int {
			a.settingsRev.Get()
			if a.lowOverhead() {
				return -1
			}
			return a.settings.backdropIndex()
		}, func(which int) {
			if which < 0 {
				return
			}
			if which != 0 {
				a.backdrop(art.Get, tint.Get)
				return
			}
			ui.Box().Style(sty.Position(sty.Absolute), sty.Left(-130), sty.Top(-160), sty.Width(560), sty.Height(560), sty.Radius(280), sty.Background(white.Alpha(.045))).PassThrough(true)
			ui.Box().Style(sty.Position(sty.Absolute), sty.Right(-120), sty.Bottom(-210), sty.Width(640), sty.Height(640), sty.Radius(320), sty.Background(white.Alpha(.065))).PassThrough(true)
		})
		ui.Watch(func() int {
			a.settingsRev.Get()
			a.captions.rev.Get()
			return a.normalizePane(a.ps.track.Get(), a.npPane.Get())
		}, func(pane, _ int) { a.npPane.Set(pane) })
		ui.Dynamic(func() {
			tr := a.ps.track.Get()
			if tr == nil {
				return
			}
			a.settingsRev.Get()
			a.npPane.Get()
			size := c.Size().Get()
			next := art.Get()
			accent := tint.Get().Mix(white, .45)
			ui.Column().Style(sty.Position(sty.Absolute), sty.Top(0), sty.Left(0), sty.Right(0), sty.Bottom(0)).Children(func() {
				a.nowPlayingBody(tr, next, accent, size.Width, size.Height, shown)
			})
		})
	})
}

func (a *app) nowPlayingBody(tr *music.Track, art *artwork, accent sty.Color, w, h float32, pointerIn *ui.Signal[bool]) {
	if !a.lowOverhead() || a.npPane.Peek() == paneComments {
		a.commentsFor(tr)
	}

	{
		ui.Box().Style(sty.Height(topBar()), sty.NoShrink(true))
		defer a.immersiveToolbar(pointerIn)
		if a.effectivePane() == paneStage {
			// The stage takes the whole view: the lyrics are the show, the
			// controls a slim bar at the foot.
			a.stage(tr, func() sty.Color { return accent })
			a.stageBar(tr, art, accent)
			return
		}

		side := float32(math.Min(float64(w)*0.36, 440))
		// Keep room between the toolbar and the cover.
		coverSize := max(144, min(side, min(h*0.44, h-420)))
		// The column is as wide as the cover, for the cover, what plays
		// and the tabs over it to start at one edge, but wide enough for
		// the controls.
		side = max(coverSize, 280)
		padX := npSideX(w)

		ui.Row().Style(sty.Grow(1), sty.Padding(0, padX, 24, padX), sty.Gap(48), sty.Align(sty.Stretch)).Children(func() {
			ui.Column().Style(sty.Width(side), sty.Gap(0)).Children(func() {
				// The column sits in the middle of its room, but never
				// closer to the tabs than npCoverTop: what shows only at
				// times, such as the radio's chip over the title, would
				// lift the cover up against them, so it pushes the
				// controls down into the room under them instead.
				ui.Box().Key("over-cover").Style(sty.Grow(1), sty.Basis(0), sty.MinHeight(npCoverTop))
				ui.Box().Key("cover-morph").Style(sty.Width(coverSize), sty.Height(coverSize), sty.AlignSelf(sty.Start)).Children(func() {
					a.npCover(func() *artwork { return art }, func() float32 { return coverSize }, func() sty.Color { return accent })
				})

				ui.Row().Style(sty.Gap(8), sty.Align(sty.Center), sty.Margin(24, 0, 16, 0)).Children(func() {
					ui.Column().Style(sty.Grow(1), sty.Shrink(1), sty.MinWidth(0), sty.Gap(4)).Children(func() {
						ui.Show(func() bool { return a.ps.radio.Get() != "" }, func() { a.radioChip(a.ps.radio.Get) })
						ui.Text(tr.Name).Style(sty.FontSize(28), sty.FontWeight(700), sty.LetterSpacing(-0.5), sty.SingleLine(true))
						a.artistLinks(tr, white.Alpha(0.6), white, true).Style(sty.FontSize(15), sty.SingleLine(true))
					})
					a.likeButton(tr, 22, white.Alpha(0.7)).Key("like")
					a.songMenu(tr, 22, white.Alpha(0.7)).Key("more").Style(sty.Margin(0, -8, 0, 0))
				})
				a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, true)
				// As tall with the quality's badge as without it: the badge goes
				// while the next song loads, and the column would move with it.
				ui.Row().Style(sty.Height(16), sty.Align(sty.Center)).Children(func() {
					ui.Text(func() string { return clock(a.ps.pos.Get()) }).Style(sty.SingleLine(true), sty.NoShrink(true), sty.FontSize(11), sty.FontFeatures("tnum"), sty.TextColor(white.Alpha(0.5)))
					ui.Spacer()
					ui.DynamicOn(a.ps.stream.Get, qualityBadge)
					ui.Spacer()
					ui.Text(func() string {
						if a.ps.loading.Get() {
							return T("Buffering…")
						}
						return "-" + clock(a.ps.dur.Get()-a.ps.pos.Get())
					}).Style(sty.SingleLine(true), sty.NoShrink(true), sty.FontSize(11), sty.FontFeatures("tnum"), sty.TextColor(white.Alpha(0.5)))
				})
				ui.Box().Style(sty.Margin(14, 0, 18, 0)).Children(func() {
					a.transport(white, white.Alpha(0.45), accent, 28)
				})
				ui.Row().Style(sty.Padding(8, 16), sty.Radius(999), sty.Background(white.Alpha(0.08)), sty.Justify(sty.Center)).Children(func() {
					a.volumeSlider(white.Alpha(0.7), white.Alpha(0.18), 140)
					iconButton(iconQueue, 18, white.Alpha(0.8), T("Queue")).OnClick(func() {
						a.queueOpen.Set(!a.queueOpen.Get())
					})
				})
				ui.Box().Key("under-controls").Style(sty.Grow(1), sty.Basis(0))
			})

			pane := ui.Column().Key("pane").Style(sty.Grow(1), sty.Basis(0), sty.MinWidth(0))
			pane.Children(func() {
				// The pane starts where the cover does as tall as its room,
				// below the tabs, which start level with the pane's top: they
				// come and go with the pointer, so they sit out of the flow,
				// never over it. In a tall window, where the cover sinks into
				// the middle of its column, the pane stays up there: level
				// with the cover, it left the top of the window empty, cutting
				// off the lines before the one sung.
				ui.Box().Style(sty.Height(npCoverTop))
				switch a.effectivePane() {
				case paneLyrics:
					a.lyricsPane(tr)
				case paneComments:
					a.commentsPane(tr)
				case paneShow:
					a.showPane(tr)
				case paneCaptions:
					a.captionsPane(tr)
				default:
					a.lyricsPane(tr)
				}
			})
		})
	}
}

// npMaxWidth is how wide the cover and the pane beside it go, at most.
const npMaxWidth = 1280

// npSideX is how far in from the sides of a view w wide the cover and the
// pane beside it are: in a wide window they keep together in the middle,
// rather than the pane taking all the width the cover leaves.
func npSideX(w float32) float32 {
	return max(48, (w-npMaxWidth)/2)
}

// npCoverTop is the minimum breathing room below the immersive toolbar.
const npCoverTop = 50

// lyricsPaneChosen is the pane of lyrics the listener chose last: what
// the app starts on, before the player is made. Now Playing shows what an
// episode is about in place of either.
func (a *app) lyricsPaneChosen() int {
	if a.settings.LyricsStage {
		return paneStage
	}
	return paneLyrics
}

// The panes of Now Playing.
const (
	paneLyrics = iota
	paneStage
	paneComments
	paneShow
	paneCaptions
)

// npTab is a tab of Now Playing: its pane, and what it says.
type npTab struct {
	pane  int
	label string
}

// npTabs returns the tabs of Now Playing, in order, for what plays: ⌘1
// chooses the first, ⌘2 the second, and on.
func (a *app) npTabs() []npTab {
	tr := a.pl.Current()
	var tabs []npTab
	if tr != nil && tr.ShowID != "" {
		tabs = []npTab{{paneShow, T("About")}}
		if a.captionsShown() {
			tabs = append(tabs, npTab{paneCaptions, T("Captions")})
		}

	} else {
		tabs = []npTab{{paneLyrics, T("Lyrics")}}
		if !a.lowOverhead() {
			tabs = append(tabs, npTab{paneStage, T("Stage")})
		}
	}
	if tr != nil && a.trackLib(tr).can("comments") {
		tabs = append(tabs, npTab{paneComments, T("Comments")})
	}
	return tabs
}

func (a *app) paneTabs() {
	for _, t := range a.npTabs() {
		a.paneTab(t.pane, t.label)
	}
}

// choosePane shows pane i in Now Playing, remembering lyrics or the stage,
// whichever was chosen, for the next song.
func (a *app) choosePane(i int) {
	start := time.Now()
	defer func() { probeStep("choosePane", start) }()
	if a.lowOverhead() && i == paneStage {
		return
	}
	if a.lowOverhead() && i == paneLyrics {
		// The temporary plain presentation must not replace the saved stage
		// choice, including when returning from comments or podcast details.
		a.npPane.Set(a.lyricsPaneChosen())
		return
	}
	a.npPane.Set(i)
	if (i == paneLyrics || i == paneStage) && a.settings.LyricsStage != (i == paneStage) {
		a.settings.LyricsStage = i == paneStage
		a.settings.save()
	}
}

// radioChip says which radio plays, over the title: a click on it, or on
// its cross, leaves the radio, playing on the song.
func (a *app) radioChip(nameFn func() string) {
	hovered := ui.NewSignal(false)
	bg := ui.AnimateColorTo(func() sty.Color {
		if hovered.Get() {
			return white.Alpha(0.12)
		}
		return sty.Transparent
	}, ui.Animation{Duration: 120 * time.Millisecond})
	exitFn := func() string { return Tf("Leave %s", radioLabel(nameFn())) }
	chip := ui.ButtonBase().Key("radio-chip").Style(
		sty.Gap(5), sty.Padding(3, 6, 3, 8), sty.Margin(0, 0, 4, -8), sty.Radius(999),
		sty.Align(sty.Center), sty.AlignSelf(sty.Start),
		sty.Background(bg.Get),
		sty.TextColor(func() sty.Color {
			if hovered.Get() {
				return white.Alpha(0.85)
			}
			return white.Alpha(0.6)
		}),
	).FocusRing(false).Label(exitFn).Tooltip(exitFn).OnHover(func(in bool) { hovered.Set(in) })
	chip.Children(func() {
		ui.Icon(iconRadio).Style(sty.Width(12), sty.Height(12))
		ui.Text(func() string { return radioLabel(nameFn()) }).Style(sty.FontSize(11.5), sty.FontWeight(700), sty.LetterSpacing(0.3))
		ui.Icon(iconX).Style(sty.Width(11), sty.Height(11), sty.Opacity(func() float32 {
			if hovered.Get() {
				return 1
			}
			return 0.5
		}))
	})
	chip.OnClick(func() {
		a.exitRadio()
	})
}

// qualityBadge marks a lossless stream, as it plays.
func qualityBadge(st *music.Stream) {
	if st == nil || st.Quality != "lossless" && st.Type != "flac" && st.Type != "wav" {
		return
	}
	ui.Text(T("Lossless")).Style(sty.FontSize(9.5), sty.FontWeight(800), sty.LetterSpacing(0.6), sty.TextColor(sty.Hex("#f5d58a")), sty.Padding(1, 6), sty.Radius(4), sty.BorderWidth(1), sty.BorderColor(sty.Hex("#f5d58a").Alpha(0.55)))
}

// stageBar is the slim bar along the foot of the stage: what plays, where
// it is, and the controls.
func (a *app) stageBar(tr *music.Track, art *artwork, accent sty.Color) {
	ui.Column().Style(sty.Width(sty.Percent(90)), sty.MaxWidth(680), sty.AlignSelf(sty.Center), sty.Padding(0, 0, 14, 0), sty.Gap(2)).Children(func() {
		a.scrubberTrack(&a.npScrub, white.Alpha(0.15), white.Alpha(0.60), 16, true, 2)
		ui.Row().Style(sty.Gap(8), sty.Align(sty.Center)).Children(func() {
			ui.Row().Style(sty.Grow(1), sty.Basis(0), sty.MinWidth(0), sty.Gap(5), sty.Align(sty.Center)).Children(func() {
				if bmp := bitmap(art); bmp != nil {
					cov := ui.Box().Key(tr.ID).Style(sty.Width(30), sty.Height(30))

					cov.Children(func() { artImage(bmp, 6) })
				}
				ui.Row().Style(sty.Shrink(1), sty.MinWidth(0), sty.Gap(5), sty.Align(sty.Center)).Children(func() {
					ui.Column().Style(sty.Shrink(1), sty.MinWidth(0), sty.Gap(2)).Children(func() {
						ui.Text(tr.Name).Style(sty.FontSize(12), sty.FontWeight(600), sty.SingleLine(true))
						a.artistLinks(tr, white.Alpha(0.55), white).Style(sty.FontSize(10.5), sty.SingleLine(true))
					})
					a.likeButton(tr, 15, white.Alpha(0.55))
					a.songMenu(tr, 15, white.Alpha(0.55))
				})
			})
			ui.Row().Children(func() { a.transport(white.Alpha(.86), white.Alpha(.48), white, 18) })
			ui.Row().Style(sty.Grow(1), sty.Basis(0), sty.MinWidth(0), sty.Justify(sty.End)).Children(func() {
				ui.Text(func() string { return clock(a.ps.pos.Get()) + " / " + clock(a.ps.dur.Get()) }).Style(sty.SingleLine(true), sty.NoShrink(true), sty.FontSize(10.5), sty.FontFeatures("tnum"), sty.TextColor(white.Alpha(0.5)))
			})
		})
	})
}

func (a *app) paneTab(i int, label string) {
	icon := iconLyrics
	switch i {
	case paneStage:
		icon = iconRadio
	case paneComments:
		icon = iconComment
	case paneShow:
		icon = iconPodcast
	case paneCaptions:
		icon = iconMicVocal
	}
	b := iconButton(icon, 20, white.Alpha(0.7), label).Tooltip(label).Style(sty.Width(38), sty.Height(38))
	if a.effectivePane() == i {
		b.Style(sty.Background(white.Alpha(0.14))).Style(sty.TextColor(white))
	}
	b.OnClick(func() {
		a.choosePane(i)
	})
}
func (a *app) lyricsPane(tr *music.Track) {
	c := ui.Current()
	size := c.Size()
	pl := a.pl
	linesFn := func() ([]lyrics.Line, bool) {
		a.ps.lyricsRev.Get()
		return pl.Lyrics()
	}
	q := a.quietShown(tr, linesFn)

	mode := ui.NewMemo(func() int {
		lines, loaded := linesFn()
		if len(lines) > 0 {
			return 2
		}
		if loaded {
			return 1
		}
		return 0
	})

	ui.DynamicOn(mode.Get, func(m int) {
		if m < 2 {
			col := ui.Column().Style(sty.Grow(1))
			if m == 1 {
				col.Style(sty.Align(sty.Center), sty.Justify(sty.Center))
			}
			quietUnder(col, q.dim)
			col.Children(func() {
				if m == 0 {
					lyricsSkeleton(npShimmer())
					return
				}
				ui.Text(T("No lyrics. Enjoy the music.")).Style(sty.FontSize(24), sty.FontWeight(700), sty.TextColor(white.Alpha(0.4)))
			})
			return
		}
		if key := tr.Source + "\x00" + tr.ID; a.lyricTrack != key {
			a.lyricTrack, a.lyricAt = key, -2
			a.lyricScroll.ScrollTo(0, 0)
		}
		onlyLines := func() []lyrics.Line {
			l, _ := linesFn()
			return l
		}
		cur := a.watchTimedIndex(onlyLines, nil)
		scroll := ui.ScrollView().Key("lyrics").Style(
			sty.Grow(1),
			sty.PaddingTop(0),
			sty.PaddingRight(8),
			sty.PaddingLeft(0),
			sty.PaddingBottom(func() float32 { return size.Get().Height * 0.5 }),
			sty.Invisible(func() bool { return q.dim.Get() > 0.98 }),
		).TrackScroll(a.lyricScroll)
		a.timedLines(scroll, onlyLines, cur.Get, linesStyle{size: 30, weight: 800, lineHeight: 1.25}, q.quiet.Get, nil)
	})
	a.quietCard(q, func() sty.Length { return sty.Length(size.Get().Height * 0.18) })
}

// linesStyle is how timedLines sets its lines: the size, weight and
// leading of their type; quiet nearly hides them, under a hot comment.
type linesStyle struct {
	size       float32
	weight     int
	lineHeight float32
	quiet      bool
}

// timedLines fills scroll with lines that follow the track playing at
// pos: the line at cur lit, and brought to a third of the way down once
// it changes, but none with cur -1 before the first; a click on one seeks
// to it. The lines are held back by lag, how far the glide to the line
// lit has still to go (lyricGlide). foot, if set, follows the lines.
func (a *app) timedLines(scroll ui.Element, linesFn func() []lyrics.Line, curFn func() int, st linesStyle, quietFn func() bool, foot func()) {
	c := ui.Current()
	pl := a.pl
	lineEls := map[int]ui.Element{}

	indices := ui.NewMemoFunc(func() []int {
		n := len(linesFn())
		out := make([]int, n)
		for i := range n {
			out[i] = i
		}
		return out
	}, slices.Equal)

	// Scroll active line to a third of the way down when cur changes.
	scrollToCur := func(cur int) bool {
		box := scroll.Bounds()
		if box.H <= 0 {
			return false
		}
		target := float32(0)
		if cur >= 0 {
			el, ok := lineEls[cur]
			if !ok || !el.Valid() {
				return false
			}
			lb := el.LayoutBounds()
			if lb.H <= 0 {
				return false
			}
			y := ui.Untrack(a.lyricScroll.Y)
			target = lb.Y - box.Y + y - box.H*0.3
		}
		maxY := ui.Untrack(a.lyricScroll.MaxY)
		target = min(max(0, target), maxY)
		a.lyricAt = cur
		a.lyricScroll.ScrollTo(0, target, ui.Smooth)
		return true
	}

	retry := ui.NewSignal(0).OwnedWrite()
	ui.Watch(func() struct {
		cur   int
		n     int
		retry int
	} {
		return struct {
			cur   int
			n     int
			retry int
		}{curFn(), len(linesFn()), retry.Get()}
	}, func(s, _ struct {
		cur   int
		n     int
		retry int
	}) {
		if s.cur == a.lyricAt && a.lyricAt != -2 {
			return
		}
		if !scrollToCur(s.cur) {
			// Not laid out yet: try again on the next frame.
			loop := ui.OnFrame(func(f ui.Frame) bool {
				if scrollToCur(s.cur) {
					return false
				}
				return true
			})
			ui.OnCleanup(loop.Stop)
		}
	})

	scroll.Children(func() {
		ui.Column().Style(sty.Gap(6)).Children(func() {
			ui.For(indices, func(i int) int { return i }, func(i int) {
				lines := ui.Untrack(linesFn)
				if i >= len(lines) {
					return
				}
				l := lines[i]
				lang := lyrics.Lang(lines)
				hovered := ui.NewSignal(false)
				on := ui.NewMemo(func() bool { return curFn() == i })

				scale := ui.AnimateTo(func() float32 {
					if on.Get() {
						return 1
					}
					return 0.94
				}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1}})

				alpha := ui.AnimateTo(func() float32 {
					al := float32(0.28)
					if on.Get() {
						al = 1
					} else if hovered.Get() {
						al = 0.55
					}
					if quietFn != nil && quietFn() {
						// Nearly gone under a hot comment.
						al *= quietFaded
					}
					return al
				}, ui.Animation{Duration: 380 * time.Millisecond, NonMotion: true})

				line := ui.ButtonBase().Key(i).Style(
					sty.Direction(sty.Vertical), sty.Align(sty.Start),
					sty.Padding(10, 12), sty.Radius(12), sty.Gap(6),
					sty.Hover(sty.Background(white.Alpha(0.06))),
					sty.Origin(0, 0.5),
					ui.LivePose(ui.AnimatedPose{Scale: scale}),
				).FocusRing(false).Label(l.Text).OnHover(func(in bool) { hovered.Set(in) })
				lineEls[i] = line
				ui.OnCleanup(func() { delete(lineEls, i) })

				line.Children(func() {
					// The line fades at paint time without rebuilding styles.
					text := ui.Column().Style(
						sty.Align(sty.Start), sty.Gap(6),
						ui.LiveOpacity(alpha),
					)
					text.Children(func() {
						if len(l.Words) > 0 {
							ui.Show(on.Get, func() {
								// The line sung lights up word by word as it is sung.
								wpos := ui.NewSignal(pl.Position()).OwnedWrite()
								wtick := ui.NewSignal(0).OwnedWrite()
								type wordWatch struct {
									playing bool
									quiet   bool
									seek    int
									tick    int
								}
								ui.Watch(func() wordWatch {
									return wordWatch{
										playing: a.ps.playing.Get(),
										quiet:   quietFn != nil && quietFn(),
										seek:    a.ps.seekRev.Get(),
										tick:    wtick.Get(),
									}
								}, func(ws, _ wordWatch) {
									pos := pl.Position()
									wpos.Set(pos)
									if !ws.playing || ws.quiet {
										return
									}
									wait := wordNextWait(l.Words, pos)
									if wait < 0 {
										return
									}
									cancel := c.After(wait+5*time.Millisecond, func() {
										wtick.Set(wtick.Peek() + 1)
									})
									ui.OnCleanup(cancel)
								})
								ui.RichText(func() {
									for wi, wd := range l.Words {
										w := wd
										step := ui.NewMemo(func() int {
											lit := clamp01(float32((wpos.Get() - w.Start).Seconds() / max(0.05, (w.End-w.Start).Seconds())))
											return int(lit*20 + 0.5)
										})
										ui.Text(w.Text).Key(wi).Style(sty.TextColor(func() sty.Color {
											return white.Alpha(0.38 + 0.62*float32(step.Get())/20)
										}))
									}
								}).Key("words").Lang(lang).Style(sty.FontSize(st.size), sty.FontWeight(sty.Weight(st.weight)), sty.LineHeight(st.lineHeight), sty.LetterSpacing(-0.4))
							}, func() {
								ui.Text(l.Text).Lang(lang).Style(sty.FontSize(st.size), sty.FontWeight(sty.Weight(st.weight)), sty.LineHeight(st.lineHeight), sty.LetterSpacing(-0.4), sty.TextColor(white))
							})
						} else {
							ui.Text(l.Text).Lang(lang).Style(sty.FontSize(st.size), sty.FontWeight(sty.Weight(st.weight)), sty.LineHeight(st.lineHeight), sty.LetterSpacing(-0.4), sty.TextColor(white))
						}
						if l.Translation != "" {
							ui.Text(l.Translation).Style(sty.FontSize(17), sty.FontWeight(600), sty.TextColor(white.Alpha(0.7)))
						}
					})
				})
				line.OnClick(func() {
					pl.Seek(l.At)
				})
			})
		})
		if foot != nil {
			foot()
		}
	})
}

// lyricGlide scrolls the lyrics to the line sung, as a critically damped
// spring, as ScrollTo's would. ScrollTo moves the offset in every frame,
// and MyGo builds the view again in the frame after each that moved it,
// and its spring creeps over the last pixel for half a second: with a line
// following another every second or two, most of a song. So the offset
// goes to the line at once, in one frame, and the lines are held back by
// what the glide has still to go, its lag, which settles to nothing within
// half a pixel.

type pullSample struct {
	at time.Time
	y  float32
}

func (a *app) watchTimedIndex(linesFn func() []lyrics.Line, adjust func(lines []lyrics.Line, pos time.Duration, i int) int) *ui.Signal[int] {
	c := ui.Current()
	pl := a.pl
	eval := func(lines []lyrics.Line, pos time.Duration) (int, int) {
		raw := lyrics.Index(lines, pos)
		shown := raw
		if adjust != nil {
			shown = adjust(lines, pos, raw)
		}
		return raw, shown
	}
	_, initShown := eval(ui.Untrack(linesFn), pl.Position())
	cur := ui.NewSignal(initShown).OwnedWrite()
	tick := ui.NewSignal(0).OwnedWrite()

	type snap struct {
		n       int
		playing bool
		seek    int
		tick    int
	}
	ui.Watch(func() snap {
		lines := linesFn()
		return snap{
			n:       len(lines),
			playing: a.ps.playing.Get(),
			seek:    a.ps.seekRev.Get(),
			tick:    tick.Get(),
		}
	}, func(st, _ snap) {
		lines := ui.Untrack(linesFn)
		pos := pl.Position()
		raw, shown := eval(lines, pos)
		cur.Set(shown)
		if st.playing && raw+1 < len(lines) {
			wait := max(time.Millisecond, lines[raw+1].At-pos+20*time.Millisecond)
			cancel := c.After(wait, func() {
				tick.Set(tick.Peek() + 1)
			})
			ui.OnCleanup(cancel)
		}
	})
	return cur
}

func wordNextWait(words []lyrics.Word, pos time.Duration) time.Duration {
	next := time.Duration(-1)
	for _, w := range words {
		end := max(w.End, w.Start+50*time.Millisecond)
		if pos >= w.Start && pos < end {
			return 50 * time.Millisecond
		}
		if pos < w.Start {
			d := w.Start - pos
			if next < 0 || d < next {
				next = d
			}
		}
	}
	return next
}

func (a *app) normalizePane(tr *music.Track, pane int) int {
	if tr == nil {
		return pane
	}
	switch episode := tr.ShowID != ""; {
	case episode && (pane == paneLyrics || pane == paneStage):
		pane = paneShow
		if a.captionsOn() {
			pane = paneCaptions
		}
	case episode && pane == paneCaptions && !a.captionsShown():
		pane = paneShow
	case !episode && (pane == paneShow || pane == paneCaptions):
		pane = a.lyricsPaneChosen()
	}
	if pane == paneComments && !a.trackLib(tr).can("comments") {
		pane = a.lyricsPaneChosen()
	}
	return pane
}

func (a *app) npRadius(radius, size float32) float32 { return radius }
