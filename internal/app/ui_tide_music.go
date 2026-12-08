package app

import (
	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
	"strconv"
	"time"
)

// tideFeature uses the source's actual songs for both the hero and its picks.
func (a *app) tideFeature(sec *music.Section, pageID string, at int, now time.Time) {
	ui.Dynamic(func() {
		c := ui.Current()
		songs := sec.Tracks
		if len(songs) == 0 {
			return
		}
		w := c.Size().Get().Width
		ours := ui.NewMemo(func() bool { a.ps.queueRev.Get(); a.ps.track.Get(); ours, _ := a.dailyPlaying(songs); return ours })
		playing := ui.NewMemo(func() bool { return ours.Get() && a.ps.playing.Get() })
		ui.Row().Style(sty.Height(dailyHeight), sty.NoShrink(true), sty.Align(sty.Stretch), sty.Gap(20)).Children(func() {
			card := ui.ButtonBase().Key("daily").Style(sty.Grow(7), sty.Basis(0), sty.Height(dailyHeight), sty.Radius(36), sty.Overflow(sty.Clip), sty.Background(sty.Hex("#f2b84b")), sty.TextColor(sty.Hex("#282722"))).Label(sec.Title)
			card.Children(func() {
				if w >= 1240 {
					ui.Box().Style(sty.Position(sty.Absolute), sty.Right(-40), sty.Top(30), sty.Width(240), sty.Height(240), sty.Radius(120), sty.Background(sty.Hex("#dfa335"))).PassThrough(true)
					for i := min(2, len(songs)-1); i >= 0; i-- {
						n := i
						size := float32(152 - 18*i)
						ui.Box().Key(i).Style(sty.Position(sty.Absolute), sty.Right(float32(22+40*i)), sty.Top(float32(78+10*i)), sty.Width(size), sty.Height(size), sty.Radius(22), sty.Shadow(sty.BoxShadow{X: 0, Y: 12, Blur: 0, Spread: -8, Color: a.pal.cardShade})).Style(sty.Rotate(float32(-9 * i))).PassThrough(true).Children(func() { a.coverFill(songs[n].Album.ImageURL, 400, 22) })
					}
				}
				ui.Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Padding(30), sty.Gap(12)).Children(func() {
					ui.Text(i18n.Today(now)).Style(sty.FontSize(12), sty.FontWeight(sty.Bold))
					ui.Text(sec.Title).Style(sty.FontSize(34), sty.FontWeight(sty.Bold), sty.MaxWidth(260), sty.MaxLines(2), sty.LineHeight(1.15))
					ui.Text(dailyArtists(songs)).Style(sty.FontSize(13), sty.MaxWidth(230), sty.MaxLines(2))
					ui.Spacer()
					ui.Row().Children(func() {
						a.dailyPlayButton(songs, ours, playing)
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
			ui.Column().Style(sty.Grow(4), sty.Basis(0), sty.Height(dailyHeight), sty.Gap(14)).Children(func() {
				shuffle := ui.ButtonBase().Key("featured-shuffle").Style(sty.Height(100), sty.Padding(20), sty.Radius(28), sty.Background(a.pal.accent)).Label(T("Shuffle"))
				shuffle.Children(func() {
					ui.Column().Style(sty.Gap(7)).Children(func() {
						ui.Text(T("Shuffle")).Style(sty.FontSize(22), sty.FontWeight(sty.Bold), sty.TextColor(white))
						ui.Text(i18n.Songs(len(songs))).Style(sty.FontSize(13), sty.TextColor(white.Alpha(0.8)))
					})
				})
				shuffle.OnClick(func() {
					a.pl.PlayShuffled(songs)
				})
				ui.Column().Style(sty.Grow(1), sty.Padding(10), sty.Radius(28), sty.Background(tideSurface(a.pal))).Children(func() {
					for i := 0; i < min(3, len(songs)); i++ {
						tr := songs[i]
						b := ui.ButtonBase().Key(tr.ID).Style(sty.Grow(1), sty.Padding(0, 8, 0, 8), sty.Gap(10), sty.Align(sty.Center), sty.Radius(16)).Label(tr.Name)
						b.Style(sty.Hover(sty.Background(a.pal.hover)))
						b.Children(func() {
							ui.Text(strconv.Itoa(i+1)).Style(sty.FontSize(13), sty.FontWeight(sty.Bold), sty.TextColor(a.pal.accent), sty.Width(14))
							ui.Column().Style(sty.Grow(1), sty.MinWidth(0), sty.Gap(3)).Children(func() {
								ui.Text(tr.Name).Style(sty.FontSize(14), sty.FontWeight(sty.Bold), sty.SingleLine(true))
								ui.Text(tr.ArtistNames()).Style(sty.FontSize(12), sty.TextColor(a.pal.muted), sty.SingleLine(true))
							})
						})
						b.OnClick(func() {
							a.pl.PlayQueue(songs, i)
						})
					}
				})
			})
		})
	})
}

func tideSurface(p palette) sty.Color {
	return p.card
}

// Recent tiles start the selected song with the same visible list as its queue.
func (a *app) tideRecent(tracks []music.Track) {
	ui.Box().Style(sty.Columns(sty.Repeat(a.columns(260), sty.Fr(1))), sty.Gap(12)).Children(func() {
		for i, tr := range tracks {
			b := ui.ButtonBase().Key(tr.Source+"/"+tr.ID).Style(sty.Height(76), sty.Padding(10), sty.Gap(14), sty.Radius(22), sty.Align(sty.Center), sty.Background(tideSurface(a.pal))).Label(tr.Name)
			b.Style(sty.Hover(sty.Background(a.pal.accent.Alpha(0.1))))
			b.Children(func() {
				a.cover(tr.Album.ImageURL, 120, 56, 14)
				ui.Column().Style(sty.Grow(1), sty.MinWidth(0), sty.Gap(4)).Children(func() {
					ui.Text(tr.Name).Style(sty.FontSize(14), sty.FontWeight(sty.Bold), sty.SingleLine(true))
					ui.Text(tr.ArtistNames()).Style(sty.FontSize(12), sty.TextColor(a.pal.muted), sty.SingleLine(true))
				})
				ui.Icon(iconPlay).Style(sty.Width(16), sty.Height(16), sty.TextColor(a.pal.accent))
			})
			b.OnClick(func() {
				a.pl.PlayTrack(tracks, i)
			})
		}
	})
}
