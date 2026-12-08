package app

import (
	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"

	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
)

// albumData is what the app has of an album.
type albumData struct {
	album   *music.AlbumPage
	loading bool
	saving  bool
	err     string
}

func (a *app) loadAlbum(lib *library, id string) {
	d := lib.albums[id]
	if d == nil {
		d = &albumData{}
		lib.albums[id] = d
		trimCache(lib.albums, 24, id)
	}
	if d.album != nil || d.loading {
		return
	}
	d.loading, d.err = true, ""
	bump(lib.pageRev)
	go func() {
		al, err := answered(lib.src.Album(id))
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = a.problem(lib, err, T("Couldn't load this album"))
				bump(lib.pageRev)
				return
			}
			d.album = al
			bump(lib.pageRev)
		})
	}()
}

func (a *app) albumPage() {
	id := a.route.Peek().id
	lib := a.library
	if lib.albums[id] == nil {
		a.loadAlbum(lib, id)
	}
	ui.Dynamic(func() {
		lib.pageRev.Get()
		d := lib.albums[id]
		if d == nil || d.album == nil {
			if d != nil && !d.loading {
				a.centered(d.err, func() { a.loadAlbum(lib, id) })
				return
			}
			s := a.pageShimmer()
			a.trackSkeleton(s, false, func() { a.playlistHeaderSkeleton(s) })
			return
		}
		a.trackRows(d.album.Tracks, false, func() { a.albumHeader(d) })
	})
}

func (a *app) albumHeader(d *albumData) {
	if mobileShell {
		a.mobileListHeader(d.album.Album.Name, T("Album"), d.album.Album.ImageURL, d.album.Tracks)
		return
	}
	p := a.pal
	lib := a.library
	al := &d.album.Album
	tracks := d.album.Tracks
	ui.Row().Style(sty.Gap(28), sty.Align(sty.End), sty.Padding(0, 0, 26, 0)).Children(func() {
		ui.Box().Style(sty.Width(212), sty.Height(212), sty.Radius(14), sty.Shadow(sty.BoxShadow{X: 0, Y: 18, Blur: 0, Spread: -10, Color: p.cardShade})).Children(func() {
			a.coverFill(al.ImageURL, 600, 14)
		})
		ui.Column().Style(sty.Grow(1), sty.Shrink(1), sty.MinWidth(0), sty.Gap(8)).Children(func() {
			ui.Text(T("Album")).Style(sty.FontSize(12), sty.FontWeight(600), sty.TextColor(p.accent))
			ui.Text(al.Name).Style(sty.FontSize(30), sty.FontWeight(800), sty.LetterSpacing(-0.6), sty.MaxLines(2), sty.LineHeight(1.2))
			ui.RichText(func() {
				for i, ar := range al.Artists {
					if i > 0 {
						ui.Text(", ")
					}
					if ar.ID != "" && a.can("artist") {
						a.link(ar.Name, p.muted, p.text, route{page: pageArtist, id: ar.ID})
					} else {
						ui.Text(ar.Name)
					}
				}
				meta := []string{i18n.Songs(len(tracks))}
				if al.Released != "" {
					meta = append([]string{al.Released}, meta...)
				}
				sep := ""
				if len(al.Artists) > 0 {
					sep = " · "
				}
				ui.Text(sep + strings.Join(meta, " · "))
			}).Style(sty.FontSize(13), sty.TextColor(p.muted))
			ui.Row().Style(sty.Gap(10), sty.Margin(10, 0, 0, 0)).Children(func() {
				a.playButtons(tracks)
				if a.can("saveAlbum") {
					pillButtonDyn(
						func() *ui.SVG {
							lib.pageRev.Get()
							if al.Saved {
								return iconCheck
							}
							return iconPlus
						},
						func() string {
							lib.pageRev.Get()
							if al.Saved {
								return T("Saved")
							}
							return TC("Save", "library")
						},
						p.subtle, p.text,
					).Key("save-album").OnClick(func() {
						a.toggleAlbumSaved(lib, d)
					})
				}
			})
		})
	})
}

// toggleAlbumSaved saves an album or lets it go, at once in the app and then
// with its source, going back if it refuses.
func (a *app) toggleAlbumSaved(lib *library, d *albumData) {
	if lib.signedOut() {
		a.promptSignIn(lib)
		return
	}
	if d.saving {
		return
	}
	al := &d.album.Album
	save := !al.Saved
	al.Saved, d.saving = save, true
	bump(lib.pageRev)
	id := al.ID
	go func() {
		err := lib.src.SaveAlbum(id, save)
		a.post(func() {
			d.saving = false
			if err != nil {
				al.Saved = !save
				bump(lib.pageRev)
				a.actionFailed(lib, err, T("That didn't work. Try again later."))
				return
			}
			// Their page lists it, or doesn't, once it loads anew.
			lib.savedAlbums, lib.savedAlbumsPaged = nil, paged{}
			bump(lib.pageRev)
			if r := a.route.Peek(); r.page == pageSavedAlbums && r.src == lib.id {
				a.loadSavedAlbums(lib)
			}
		})
	}()
}

// loadSavedAlbums loads the next page of the albums the listener saved.
func (a *app) loadSavedAlbums(lib *library) {
	if lib.savedAlbumsPaged.loading {
		return
	}
	lib.savedAlbumsPaged.loading, lib.savedAlbumsPaged.err = true, ""
	bump(lib.pageRev)
	offset := len(lib.savedAlbums)
	go func() {
		page, err := answered(lib.src.SavedAlbums(offset))
		a.post(func() {
			lib.savedAlbumsPaged.loading = false
			if err != nil {
				lib.savedAlbumsPaged.err = a.problem(lib, err, T("Couldn't load your albums"))
				bump(lib.pageRev)
				return
			}
			lib.savedAlbums = append(lib.savedAlbums, page.Albums...)
			lib.savedAlbumsPaged.loaded, lib.savedAlbumsPaged.more = true, page.More && len(page.Albums) > 0
			bump(lib.pageRev)
		})
	}()
}

// savedAlbumsPage lists the albums the listener saved.
func (a *app) savedAlbumsPage() {
	lib := a.library
	a.scrollPage(func() {
		ui.Box().Style(sty.Padding(0, 12, 0, 12)).Children(func() { a.heading(a.builtinTitle("savedAlbums"), "") })
		ui.Dynamic(func() {
			lib.pageRev.Get()
			ui.Box().Style(sty.Padding(0, 12, 0, 12)).Children(func() { a.albumGrid(lib.savedAlbums) })
			if lib.savedAlbumsPaged.loaded && len(lib.savedAlbums) == 0 {
				a.empty(T("Albums you save will show here"))
			}
		})
		a.pageFoot(func() paged { lib.pageRev.Get(); return lib.savedAlbumsPaged }, func() { a.loadSavedAlbums(lib) })
	})
}

// albumGrid shows albums as cards, each opening its page.
func (a *app) albumGrid(albums []music.Album) {
	ui.Box().Style(
		sty.Dynamic(func() sty.Attr { return sty.Columns(sty.Repeat(a.columns(156), sty.Fr(1))) }),
		sty.GapX(20), sty.GapY(28),
	).Children(func() {
		for i := range albums {
			a.albumCard(&albums[i])
		}
	})
}

// artistNames joins the names of an album's artists.
func artistNames(artists []music.Artist) string {
	names := make([]string, len(artists))
	for i, ar := range artists {
		names[i] = ar.Name
	}
	return strings.Join(names, ", ")
}

// albumCard is an album's cover, lifting under the pointer, over its name
// and the year it came out.
func (a *app) albumCard(al *music.Album) {
	p := a.pal
	id := al.ID
	hovered := ui.NewSignal(false)
	card := ui.ButtonBase().Key(id).Style(sty.Direction(sty.Vertical), sty.Gap(10), sty.Align(sty.Stretch)).FocusRing(false).Label(al.Name)
	card.OnHover(func(in bool) { hovered.Set(in) })
	card.Children(func() {
		art := ui.Box().Style(
			sty.AspectRatio(1), sty.Radius(10),
			sty.Dynamic(func() sty.Attr {
				if hovered.Get() {
					return sty.Of(
						sty.Y(-3),
						sty.Shadow(sty.BoxShadow{X: 0, Y: 12, Blur: 0, Spread: -6, Color: p.cardShade}),
					)
				}
				return sty.Of(
					sty.Y(0),
					sty.Shadow(sty.BoxShadow{X: 0, Y: 2, Blur: 0, Spread: -2, Color: p.cardShade}),
				)
			}),
			cardLiftAnim,
		)
		art.Children(func() { a.coverFill(al.ImageURL, 400, 10) })
		ui.Text(al.Name).Style(sty.FontSize(13), sty.FontWeight(500), sty.MaxLines(2), sty.LineHeight(1.35))
		var meta []string
		if a.route.Peek().page != pageArtist && len(al.Artists) > 0 {
			meta = append(meta, artistNames(al.Artists))
		}
		if len(al.Released) >= 4 {
			meta = append(meta, al.Released[:4])
		}
		ui.Text(strings.Join(meta, " · ")).Style(sty.FontSize(12), sty.TextColor(p.muted), sty.SingleLine(true), sty.Margin(-6, 0, 0, 0))
	})
	card.OnClick(func() {
		if a.can("album") {
			a.open(route{page: pageAlbum, id: id})
		}
	})
}
