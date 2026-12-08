package app

import (
	"fmt"
	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"math"
	"strconv"
	"strings"
	"time"

	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

// featureCard leads a source's Home: the songs of its first section, in the
// colors of their first cover, the day's date set huge and faint behind them.
// The first cover is a sleeve with its record peeking out, the next two behind
// it; on wide pages the first picks are listed between. Under the pointer the
// covers fan and the record slides out, turning; while its songs play it turns
// on, and grooves ripple out from it across the card. A click opens all of them.
func (a *app) featureCard(sec *music.Section, pageID string, at int, now time.Time) {
	c := ui.Current()
	songs := sec.Tracks
	if len(songs) == 0 {
		return
	}
	sz := c.Size()
	hovered := ui.NewSignal(false)
	artKey := sized(songs[0].Album.ImageURL, 600)
	art := ui.NewMemo(func() *artwork {
		if artKey == "" {
			return nil
		}
		return a.art.watch(artKey, true)
	})

	ours := ui.NewMemo(func() bool {
		a.ps.queueRev.Get()
		a.ps.track.Get()
		o, _ := a.dailyPlaying(songs)
		return o
	})
	playing := ui.NewMemo(func() bool {
		return ours.Get() && a.ps.playing.Get()
	})

	// The cover's colors, eased in as it loads.
	fade := ui.Animation{Duration: 600 * time.Millisecond}
	deep := ui.AnimateColorTo(func() sty.Color {
		d, _, _ := dailyColors(art.Get())
		return d
	}, fade)
	rich := ui.AnimateColorTo(func() sty.Color {
		_, r, _ := dailyColors(art.Get())
		return r
	}, fade)
	glow := ui.AnimateColorTo(func() sty.Color {
		_, _, g := dailyColors(art.Get())
		return g
	}, fade)

	lift := ui.AnimateTo(func() float32 { return b2f(hovered.Get()) }, ui.Snappy)
	sweep := ui.NewAnimated(0, ui.Animation{Duration: 1100 * time.Millisecond, Ease: ui.EaseInOut})
	ui.Watch(func() bool {
		return hovered.Get() && !c.Preferences().ReduceMotion
	}, func(on, _ bool) {
		if on {
			sweep.Set(1)
		} else {
			sweep.Jump(0)
		}
	})

	// The record: tucked in, out a little under the pointer, out while it plays.
	out := ui.AnimateTo(func() float32 {
		switch {
		case ours.Get():
			return 1
		case hovered.Get():
			return 0.6
		}
		return 0
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.25}})

	showStack := ui.NewMemo(func() bool { return sz.Get().Width-sidebarWidth-2*pagePad >= 620 })
	showPicks := ui.NewMemo(func() bool { return sz.Get().Width-sidebarWidth-2*pagePad >= 1040 })
	showDay := ui.NewMemo(func() bool { return sz.Get().Width-sidebarWidth-2*pagePad >= 900 })

	card := ui.ButtonBase().Key("daily").Style(
		sty.Height(dailyHeight), sty.Radius(dailyRadius), sty.TextColor(white),
		sty.Background(deep.Get),
		sty.Dynamic(func() sty.Attr {
			l := lift.Get()
			return sty.Shadow(sty.BoxShadow{X: 0, Y: 14 + 8*l, Blur: 0, Spread: -14, Color: a.pal.cardShade})
		}),
	).FocusRing(false).Label(sec.Title)
	card.OnHover(func(in bool) { hovered.Set(in) })

	card.Children(func() {
		bgBox := ui.Box().Style(sty.Position(sty.Absolute), sty.Top(0), sty.Left(0), sty.Right(0), sty.Bottom(0)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
			turn := 0.0
			if !p.ReduceMotion() {
				switch {
				case playing.Peek():
					turn = 1
				case hovered.Peek():
					turn = 0.12
				}
			}
			spin := &a.dailySpin
			if spin.step(p.Now(), turn) {
				p.AnimationFrameRate(dailyRate)
			}
			// Where the record turns: at the right, in its sleeve's stack.
			cx := r.X + r.W - dailyPadX - 120
			if showStack.Peek() {
				cx = r.X + r.W - dailyPadX - stackWidth + sleeveLeft + sleeveSize/2 + recordOut(out.Peek())
			}
			drawDailyBackdrop(p, r, backdrop(art.Peek()), deep.Peek(), rich.Peek(), glow.Peek(), cx, float32(spin.ripple), sweep.Peek())
			// The day, set huge and faint after the words, cut off by the
			// foot, where the covers leave it room.
			if showDay.Peek() {
				day := ui.Span{Text: fmt.Sprint(now.Day()), Style: sty.Of(sty.FontSize(240), sty.FontWeight(800), sty.LetterSpacing(-12), sty.FontFeatures("tnum"), sty.TextColor(white.Alpha(0.055)))}
				p.Clip(r, dailyRadius, func() { p.RichText(r.X+dailyPadX+300, r.Y+r.H*0.22, 0, day) })
			}
		})
		ui.Effect(func() {
			art.Get()
			deep.Get()
			rich.Get()
			glow.Get()
			out.Get()
			sweep.Get()
			playing.Get()
			hovered.Get()
			showStack.Get()
			showDay.Get()
			bgBox.Repaint()
		})

		ui.Row().Style(sty.Position(sty.Absolute), sty.Top(0), sty.Left(0), sty.Right(0), sty.Bottom(0), sty.Padding(0, dailyPadX), sty.Gap(28), sty.Align(sty.Center)).Children(func() {
			ui.Column().Style(sty.Grow(1), sty.Shrink(1), sty.MinWidth(0), sty.Gap(6)).Children(func() {
				ui.Text(i18n.Today(now)).Style(sty.FontSize(12), sty.FontWeight(600), sty.LetterSpacing(0.3), sty.TextColor(white.Alpha(0.66)), sty.MaxLines(1))
				ui.Text(sec.Title).Style(sty.FontSize(32), sty.FontWeight(800), sty.LetterSpacing(-0.8), sty.LineHeight(1.15))
				ui.Text(dailyArtists(songs)).Style(sty.FontSize(13), sty.TextColor(white.Alpha(0.8)), sty.MaxLines(1))
				ui.Row().Style(sty.Gap(10), sty.Margin(12, 0, 0, 0)).Children(func() {
					a.dailyPlayButton(songs, ours, playing)
					lib := a.library
					ui.Show(func() bool {
						lib.accountRev.Get()
						return lib.signedOut()
					}, func() {
						pillButton(iconUser, T("Sign In"), white.Alpha(0.16), white).Key("daily-signin").OnClick(func() {
							a.promptSignIn(lib)
						})
					})
				})
			})
			ui.Show(showPicks, func() {
				a.dailyPicks(songs, ours)
			})
			ui.Show(showStack, func() {
				a.dailyStack(songs, hovered, playing, out)
			})
		})
	})
	card.OnClick(func() {
		if sec.MorePage != "" {
			a.open(route{page: pageBrowse, id: sec.MorePage})
		} else {
			a.open(route{page: pageSection, id: pageID, query: strconv.Itoa(at)})
		}
	})
}

// dayCover heads the page of the feature card's songs as the card is: the
// first cover blurred through its colors, the day's number set large over
// it.
func (a *app) dayCover(songs []music.Track, now time.Time) {
	var artKey string
	if len(songs) > 0 {
		artKey = sized(songs[0].Album.ImageURL, 600)
	}
	art := ui.NewMemo(func() *artwork {
		if artKey == "" {
			return nil
		}
		return a.art.watch(artKey, true)
	})
	fade := ui.Animation{Duration: 600 * time.Millisecond}
	deep := ui.AnimateColorTo(func() sty.Color {
		d, _, _ := dailyColors(art.Get())
		return d
	}, fade)
	rich := ui.AnimateColorTo(func() sty.Color {
		_, r, _ := dailyColors(art.Get())
		return r
	}, fade)
	box := ui.Box().Style(
		sty.Width(212), sty.Height(212), sty.Radius(14),
		sty.Align(sty.Center), sty.Justify(sty.Center),
		sty.Shadow(sty.BoxShadow{X: 0, Y: 18, Blur: 0, Spread: -10, Color: a.pal.cardShade}),
	)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		blurred := backdrop(art.Peek())
		p.Clip(r, 14, func() {
			p.FillGradient(r, ui.LinearGradient{Angle: 135, Oklab: true, Stops: []ui.GradientStop{
				{Color: deep.Peek(), At: 0}, {Color: rich.Peek(), At: 1},
			}}, 0)
			if blurred != nil {
				p.ImageRegion(blurred, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: white.Alpha(0.34)})
			}
		})
		p.Border(r, white.Alpha(0.1), 1, 14)
	}).Children(func() {
		ui.Text(fmt.Sprint(now.Day())).Style(sty.FontSize(112), sty.FontWeight(800), sty.LetterSpacing(-5), sty.TextColor(white), sty.LineHeight(1))
	})
	ui.Effect(func() {
		art.Get()
		deep.Get()
		rich.Get()
		box.Repaint()
	})
}

// The daily card's measures; the stack of covers is laid out by hand.
const (
	dailyHeight = 300
	dailyRadius = 36
	dailyPadX   = 40
	stackWidth  = 300
	sleeveLeft  = 64 // where the first cover's sleeve is in the stack
	sleeveSize  = 156
	recordSize  = 146
)

// dailyRate is how many frames a second the daily card draws what moves
// on it, its record turning and the bars on its play button: every frame
// of a 120 Hz display, it redrew the whole card 120 times a second, for
// motion that looks as smooth at half of that; at a quarter, the record's
// label steps.
const dailyRate = 60

// recordOut is how far right of its sleeve's middle the record's is, as
// far out as out.
func recordOut(out float32) float32 { return 30 + 46*out }

// dailyPlaying reports whether songs are what plays, and whether they play now
// rather than paused.
func (a *app) dailyPlaying(songs []music.Track) (ours, playing bool) {
	q, cur := a.pl.Queue(), a.pl.Current()
	if cur == nil || len(q) != len(songs) || len(q) == 0 || q[0].ID != songs[0].ID || q[len(q)-1].ID != songs[len(q)-1].ID {
		return false, false
	}
	return true, a.pl.Playing()
}

// dailyColors returns the card's colors for the first cover: a deep
// and a rich shade of its hue, a little turned, and a bright one to glow,
// at depths that white reads over whatever the cover. A gray cover, or one
// still loading, takes the app's red.
func dailyColors(art *artwork) (deep, rich, glow sty.Color) {
	h, s := 356.0, 0.74
	if art != nil && !art.failed {
		th, ts, _ := hsv(float64(art.tint.R)/255, float64(art.tint.G)/255, float64(art.tint.B)/255)
		if ts > 0.15 {
			h, s = th, min(max(ts*1.2, 0.5), 0.78)
		}
	}
	return hsvColor(h, s, 0.24), hsvColor(math.Mod(h+16, 360), s*0.9, 0.5), hsvColor(math.Mod(h+32, 360), s*0.55, 1)
}

// drawDailyBackdrop paints the daily card in r: a gradient of the cover's
// colors, the cover itself blurred faintly through it, a glow where the
// record turns at cx, and grooves rippling out from it, ripple points
// past where they start; and, as sweep goes from 0 to 1, a sheen crossing
// it.
func drawDailyBackdrop(p *ui.Painter, r ui.Rect, blurred *ui.Bitmap, deep, rich, glow sty.Color, cx, ripple, sweep float32) {
	cy := r.Y + r.H/2
	p.Clip(r, dailyRadius, func() {
		p.FillGradient(r, ui.LinearGradient{Angle: 100, Oklab: true, Stops: []ui.GradientStop{
			{Color: deep, At: 0.1}, {Color: rich, At: 0.85}, {Color: rich.Mix(deep, 0.3), At: 1},
		}}, 0)
		if blurred != nil {
			p.ImageRegion(blurred, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: white.Alpha(0.28)})
		}
		// Deeper behind the words, at the left.
		p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: deep.Alpha(0.85), At: 0}, {Color: deep.Alpha(0), At: 0.6},
		}}, 0)
		// The glow behind the record, and light from above.
		p.Shadow(ui.Rect{X: cx - 60, Y: cy - 60, W: 120, H: 120}, 60, 0, 0, 140, 30, glow.Alpha(0.32))
		p.Shadow(ui.Rect{X: r.X + r.W*0.3, Y: r.Y - 80, W: r.W * 0.4, H: 40}, 20, 0, 0, 120, 0, white.Alpha(0.08))
		// Grooves rippling out, fainter as they go, by whole points: the
		// card around the record is drawn again only as they move one, not
		// for each frame the record turns.
		off := float32(math.Floor(float64(ripple)))
		const gap = rippleGap
		for rr := float32(recordSize/2+6) + off; rr < r.W; rr += gap {
			a := 0.05 * (1 - (rr-recordSize/2)/(r.H*1.6))
			if a <= 0.004 {
				break
			}
			// Faded in as each leaves the record.
			a *= min(1, (rr-recordSize/2-6)/gap)
			p.Border(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, white.Alpha(a), 1, rr)
		}
		if sweep > 0 && sweep < 1 {
			at := -0.25 + 1.5*sweep
			p.FillGradient(r, ui.LinearGradient{Angle: 110, Stops: []ui.GradientStop{
				{Color: white.Alpha(0), At: clamp01(at - 0.12)},
				{Color: white.Alpha(0.13 * (1 - sweep*0.5)), At: clamp01(at)},
				{Color: white.Alpha(0), At: clamp01(at + 0.12)},
			}}, 0)
		}
	})
	// A hairline of light around its edge, as on glass.
	p.Border(r, white.Alpha(0.1), 1, dailyRadius)
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// spinState turns the daily card's record: its angle, in degrees, how far
// the grooves around it have rippled out, up to a groove, and how fast it
// turns, as a part of a turntable's speed, which eases up and glides to a
// stop.
type spinState struct {
	angle, ripple, speed float64
	last                 time.Time
}

// The grooves around the record are rippleGap apart, and ripple out a
// groove every ripplePeriod at a turntable's speed. Each step they take
// redraws most of the card, in each of the window's buffers in turn: at a
// groove a turn, 1.8 seconds, by pixels of a Retina display, they took 20
// steps a second while the card's songs played; by points, a groove in 6
// seconds, they take 3.
const (
	rippleGap    = 18
	ripplePeriod = 6.0 // seconds
)

// step turns the record on to now, its speed easing to to, and reports
// whether it still turns.
func (s *spinState) step(now time.Time, to float64) bool {
	dt := now.Sub(s.last).Seconds()
	if s.last.IsZero() || dt > 0.2 {
		dt = 1.0 / 60
	}
	s.last = now
	s.speed += (to - s.speed) * min(1, 2.2*dt)
	if math.Abs(to-s.speed) < 0.002 {
		s.speed = to
	}
	// 33⅓ turns a minute.
	s.angle = math.Mod(s.angle+s.speed*dt*200, 360)
	s.ripple = math.Mod(s.ripple+s.speed*dt*rippleGap/ripplePeriod, rippleGap)
	return s.speed > 0
}

// dailyArtists names the first few singers of songs, and how many songs.
func dailyArtists(songs []music.Track) string {
	var names []string
	seen := map[string]bool{}
	for i := range songs {
		if len(songs[i].Artists) == 0 {
			continue
		}
		n := songs[i].Artists[0].Name
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		names = append(names, n)
		if len(names) == 3 {
			break
		}
	}
	if len(names) == 0 {
		return i18n.Songs(len(songs))
	}
	return Tf("%s and more · %s", strings.Join(names, ", "), i18n.Songs(len(songs)))
}

// dailyPlayButton plays the songs; while they play it says so, its
// bars dancing, and pauses them; paused, it goes on.
func (a *app) dailyPlayButton(songs []music.Track, ours, playing *ui.Memo[bool]) {
	ink := sty.Hex("#1d1d1f")
	hovered := ui.NewSignal(false)
	label := ui.NewMemo(func() string {
		p, h, o := playing.Get(), hovered.Get(), ours.Get()
		switch {
		case p && h:
			return T("Pause")
		case p:
			return T("Playing")
		case o:
			return T("Resume")
		default:
			return T("Play")
		}
	})
	// As wide hovered as not: narrower, it would leave the pointer, and flicker
	// between the two.
	b := ui.ButtonBase().Key("daily-play").Style(
		sty.Height(38), sty.MinWidth(112), sty.Padding(0, 20, 0, 20), sty.Gap(8),
		sty.Radius(999), sty.Align(sty.Center), sty.TextColor(ink),
		sty.Background(white),
		sty.Hover(sty.Background(sty.Hex("#f2f2f4"))),
		sty.Pressed(sty.Scale(0.95)),
		sty.Shadow(sty.BoxShadow{X: 0, Y: 6, Blur: 0, Spread: -6, Color: sty.RGBA(0, 0, 0, 0.35)}),
		pillBtnTransition,
	).Label(label)
	b.OnHover(func(in bool) { hovered.Set(in) })
	b.Children(func() {
		ui.Show(func() bool { return playing.Get() && !hovered.Get() }, func() {
			accent := a.pal.accent
			ui.Box().Style(sty.Width(14), sty.Height(13)).Draw(func(p *ui.Painter, r ui.Rect) {
				lv, live := a.pl.Levels()
				a.dailyBars.step(p.Now(), lv, live)
				drawBars(p, r, &a.dailyBars, 4, p.Theme().Resolve(accent), 2.5)
				if live || a.dailyBars.group(0, player.Bands) > 0.01 {
					p.AnimationFrameRate(dailyRate)
				}
			})
		}, func() {
			ui.Icon(func() *ui.SVG {
				if playing.Get() {
					return iconPause
				}
				return iconPlay
			}).Style(sty.Width(14), sty.Height(14))
		})
		ui.Text(label).Style(sty.FontSize(14), sty.FontWeight(650), sty.SingleLine(true))
	})
	b.OnClick(func() {
		if ours.Peek() {
			a.pl.TogglePlay()
		} else {
			a.pl.PlayQueue(songs, firstPlayable(songs))
		}
	})
}

// dailyPicks lists the first songs, numbered, the one playing with
// its bars; each plays the songs from it.
func (a *app) dailyPicks(songs []music.Track, ours *ui.Memo[bool]) {
	ui.Column().Key("picks").Style(sty.Width(236), sty.NoShrink(true), sty.Gap(2)).Children(func() {
		for i := range min(3, len(songs)) {
			i := i
			tr := &songs[i]
			current := ui.NewMemo(func() bool {
				return ours.Get() && sameTrack(a.ps.track.Get(), tr)
			})
			row := ui.ButtonBase().Key(tr.ID).Style(
				sty.Direction(sty.Horizontal), sty.Gap(12), sty.Padding(7, 12), sty.Radius(12), sty.Align(sty.Center),
				sty.Background(white.Alpha(0)),
				sty.Hover(sty.Background(white.Alpha(0.1))),
				hoverColor120,
			).FocusRing(false).Label(tr.Name).ContextMenu(a.songItems(tr, ""))
			row.Children(func() {
				ui.Box().Style(sty.Width(18), sty.Align(sty.Center), sty.Justify(sty.Center)).Children(func() {
					ui.Show(current, func() {
						ui.Icon(iconPlay).Style(sty.Width(11), sty.Height(11), sty.TextColor(white))
					}, func() {
						ui.Textf("%02d", i+1).Style(sty.FontSize(12), sty.FontWeight(700), sty.FontFeatures("tnum"), sty.TextColor(white.Alpha(0.45)))
					})
				})
				ui.Column().Style(sty.Grow(1), sty.Shrink(1), sty.MinWidth(0), sty.Gap(1)).Children(func() {
					ui.Text(tr.Name).Style(sty.FontSize(13), sty.FontWeight(600), sty.MaxLines(1))
					a.artistLinks(tr, white.Alpha(0.6), white).Style(sty.FontSize(11.5), sty.MaxLines(1))
				})
			})
			row.OnClick(func() {
				a.pl.PlayTrack(songs, i)
			})
		}
	})
}

var stackSpring = ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.3}}, Pose: true})

// dailyStack is the first cover, as a sleeve with its record out as
// far as out, the two covers after it behind; fanned, they spread.
func (a *app) dailyStack(songs []music.Track, hovered *ui.Signal[bool], playing *ui.Memo[bool], out *ui.Animated) {
	c := ui.Current()
	fanned := ui.NewMemo(func() bool {
		return hovered.Get() && !c.Preferences().ReduceMotion
	})
	ui.Box().Key("stack").Style(sty.Width(stackWidth), sty.Height(sleeveSize), sty.NoShrink(true)).Children(func() {
		// The covers behind, the farthest first.
		for i := min(2, len(songs)-1); i >= 1; i-- {
			i := i
			size := float32(sleeveSize - 18*i)
			cov := ui.Box().Key(i).Style(
				sty.Position(sty.Absolute),
				sty.Left(sleeveLeft-30*float32(i)), sty.Top((sleeveSize-size)/2),
				sty.Width(size), sty.Height(size),
				sty.Radius(10), sty.Opacity(1-0.12*float32(i)),
				sty.Shadow(sty.BoxShadow{X: 0, Y: 10, Blur: 0, Spread: -6, Color: sty.RGBA(0, 0, 0, 0.45)}),
				sty.Dynamic(func() sty.Attr {
					if fanned.Get() {
						return sty.Pose(sty.Transform{Rotate: -9 * float32(i), X: -10 * float32(i), Y: -2})
					}
					return sty.Pose(sty.Transform{Rotate: -5 * float32(i), Y: 2})
				}),
				stackSpring,
			)
			cov.Children(func() { a.coverFill(songs[i].Album.ImageURL, 240, 10) })
		}
		// The record, behind its sleeve.
		mid := float32(sleeveLeft + sleeveSize/2)
		recArtKey := sized(songs[0].Album.ImageURL, 240)
		recArt := ui.NewMemo(func() *artwork {
			if recArtKey == "" {
				return nil
			}
			return a.art.watch(recArtKey, false)
		})
		rec := ui.Box().Key("record").Style(
			sty.Position(sty.Absolute),
			sty.Left(mid-recordSize/2), sty.Top((sleeveSize-recordSize)/2),
			sty.Width(recordSize), sty.Height(recordSize),
			sty.Radius(recordSize/2),
			sty.Shadow(sty.BoxShadow{X: 0, Y: 8, Blur: 0, Spread: -4, Color: sty.RGBA(0, 0, 0, 0.5)}),
			ui.LivePose(func() sty.Transform {
				return sty.Transform{X: recordOut(out.Get())}
			}),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			drawRecord(p, r, bitmap(recArt.Peek()), float32(a.dailySpin.angle))
			if a.dailySpin.speed > 0 {
				p.AnimationFrameRate(dailyRate)
			}
		})
		ui.Effect(func() {
			recArt.Get()
			playing.Get()
			hovered.Get()
			out.Get()
			rec.Repaint()
		})

		// The sleeve.
		sleeve := ui.Box().Key("sleeve").Style(
			sty.Position(sty.Absolute), sty.Left(sleeveLeft), sty.Top(0),
			sty.Width(sleeveSize), sty.Height(sleeveSize),
			sty.Radius(12), sty.Shadow(sty.BoxShadow{X: 0, Y: 16, Blur: 0, Spread: -8, Color: sty.RGBA(0, 0, 0, 0.5)}),
			sty.Dynamic(func() sty.Attr {
				f := b2f(fanned.Get())
				return sty.Pose(sty.Transform{Rotate: -2 * f, Y: -3 * f})
			}),
			stackSpring,
		)
		sleeve.Children(func() {
			a.coverFill(songs[0].Album.ImageURL, 400, 12)
			// Light on its gloss, and its edge.
			ui.Box().Style(sty.Position(sty.Absolute), sty.Top(0), sty.Left(0), sty.Right(0), sty.Bottom(0), sty.Radius(12), sty.BorderWidth(1), sty.BorderColor(white.Alpha(0.14)), ui.GradientFill(ui.LinearGradient{Angle: 145, Stops: []ui.GradientStop{
				{Color: white.Alpha(0.22), At: 0}, {Color: white.Alpha(0), At: 0.42},
				{Color: sty.RGBA(0, 0, 0, 0), At: 0.7}, {Color: sty.RGBA(0, 0, 0, 0.18), At: 1},
			}})).PassThrough(true)
		})
	})
}

// drawRecord paints a vinyl record in r, its label the cover bmp, turned
// to angle: grooves catching the light, which stays where it is as the
// record turns, round a label that turns with it.
func drawRecord(p *ui.Painter, r ui.Rect, bmp *ui.Bitmap, angle float32) {
	d := r.W
	cx, cy := r.X+d/2, r.Y+d/2
	p.Fill(r, sty.Hex("#0e0e10"), d/2)
	for i, rr := 0, d*0.21; rr < d*0.48; i, rr = i+1, rr+2.2 {
		a := float32(0.035)
		if i%3 == 0 {
			a = 0.07
		}
		p.Border(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, white.Alpha(a), 0.7, rr)
	}
	// The light on it, in two opposite fans.
	p.FillConicGradient(r, ui.ConicGradient{Angle: 20, Stops: []ui.GradientStop{
		{Color: white.Alpha(0), At: 0}, {Color: white.Alpha(0.13), At: 0.08}, {Color: white.Alpha(0), At: 0.2},
		{Color: white.Alpha(0), At: 0.5}, {Color: white.Alpha(0.13), At: 0.58}, {Color: white.Alpha(0), At: 0.7},
		{Color: white.Alpha(0), At: 1},
	}}, d/2)
	p.Border(r, white.Alpha(0.1), 1, d/2)
	// The label, turning: clipped still, its cover turning inside.
	lr := d * 0.18
	label := ui.Rect{X: cx - lr, Y: cy - lr, W: 2 * lr, H: 2 * lr}
	p.Fill(label, sty.Hex("#d8262d"), lr)
	if bmp != nil {
		p.Clip(label, lr, func() {
			p.Transform(ui.Rotation(angle).Around(cx, cy), func() { p.Image(bmp, label, ui.Cover) })
		})
	}
	p.Border(label, sty.RGBA(0, 0, 0, 0.35), 1.5, lr)
	// The spindle hole.
	p.Fill(ui.Rect{X: cx - 2.5, Y: cy - 2.5, W: 5, H: 5}, sty.Hex("#0e0e10"), 2.5)
}
