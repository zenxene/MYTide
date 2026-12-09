//go:build android || mytide_mobile

package app

import (
	"fmt"
	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/local"
	"mygo-music/internal/music"
	"time"
)

func (a *app) mobileOpen(kind string) {
	mobileHaptic()
	a.mobile.sheet = kind
	bump(a.mobile.sheetRev)
	start := time.Now()
	defer func() { probeStep("openSheet", start) }()
	a.mobile.sheetOpen.Set(true)
	a.mobileNav.Set(false)
	a.queueOpen.Set(false)
	a.mobileSources.Set(false)
}
func (a *app) mobileOpenSong(kind string, tr *music.Track) {
	copy := *tr
	a.mobile.song = &copy
	a.mobileOpen(kind)
}
func (a *app) mobileChoose(title string, options []string, selected string, pick func(string)) {
	a.mobile.title = title
	a.mobile.options = options
	a.mobile.selected = selected
	a.mobile.pick = pick
	a.mobileOpen("options")
}
func (a *app) mobileSheetTitle() string {
	switch a.mobile.sheet {
	case "queue":
		return T("Playback Queue")
	case "song":
		if a.mobile.song != nil {
			return a.mobile.song.Name
		}
	case "comments":
		return T("Comments")
	case "stage":
		return T("Stage Style")
	case "sources":
		return T("Music Source")
	case "manage":
		return T("App Menu")
	case "playlists":
		return T("Playlists")
	case "sleep":
		return T("Sleep Timer")
	case "install":
		return T("Install a Plugin")
	case "proxy":
		return T("Proxy")
	case "options":
		return a.mobile.title
	}
	return "MYTide"
}
func (a *app) mobileSheets() {
	ui.Watch(a.queueOpen.Get, func(open, _ bool) {
		if open {
			a.mobileOpen("queue")
		}
	})
	ui.Watch(a.mobileSources.Get, func(open, _ bool) {
		if open {
			a.mobileOpen("sources")
		}
	})
	p := a.pal
	height := func() float32 {
		a.mobile.sheetRev.Get()
		switch a.mobile.sheet {
		case "manage":
			return .44
		case "sleep", "install", "options":
			return .52
		default:
			return .76
		}
	}
	a.mobileSheet(height, func(pull *ui.Animated) {
		kind := a.mobile.sheet
		head := ui.Row().Style(sty.Padding(6, 20, 12, 20), sty.Gap(8), sty.Align(sty.Center))
		a.mobileSheetDrag(head, pull)
		head.Children(func() {
			ui.Column().Style(sty.Grow(1), sty.MinWidth(0), sty.Gap(3)).Children(func() {
				ui.Text(a.mobileSheetTitle()).Style(sty.FontSize(18), sty.FontWeight(800), sty.TextColor(p.text), sty.SingleLine(true))
				if kind == "queue" {
					ui.Text(func() string { a.ps.queueRev.Get(); return a.pl.Origin() }).Style(sty.FontSize(12.5), sty.TextColor(p.muted), sty.SingleLine(true))
				} else if (kind == "song" || kind == "comments") && a.mobile.song != nil {
					ui.Text(a.mobile.song.ArtistNames()).Style(sty.FontSize(12.5), sty.TextColor(p.muted), sty.SingleLine(true))
				}
			})
			if kind == "queue" {
				segmented(a.queueTab, func(int) { a.drawerList.ScrollTo(0, 0) }, T("Pending"), T("Recommended"))
			} else {
				iconButton(iconX, 18, p.muted, T("Close")).Style(sty.Width(40), sty.Height(40)).OnClick(func() {
					a.mobile.sheetOpen.Set(false)
				})
			}
		})
		switch kind {
		case "queue":
			a.mobileQueueBody()
		case "comments":
			a.mobileComments()
		default:
			ui.ScrollView().Key(kind).Style(sty.Grow(1), sty.MinHeight(0)).Children(func() {
				ui.Column().Style(sty.Padding(0, 8, 20, 8)).Children(func() {
					switch kind {
					case "song":
						a.mobileSongActions()
					case "stage":
						a.mobileStageOptions()
					case "sources":
						a.mobileSourceOptions()
					case "manage":
						a.mobileAction(iconPlug, T("Plugins"), "", false).OnClick(func() {
							a.open(route{page: pagePlugins})
							a.history = nil
						})
						a.mobileAction(iconSettings, T("Settings"), "", false).OnClick(func() {
							a.open(route{page: pageSettings})
							a.history = nil
						})
						a.mobileAction(iconPalette, T("Appearance"), "", false).OnClick(func() {
							a.open(route{page: pageAppearance})
							a.history = nil
						})
						a.mobileAction(iconCloud, T("Cloud Sync"), "", false).OnClick(func() {
							a.open(route{page: pageCloudSync})
							a.history = nil
						})
					case "playlists":
						a.mobilePlaylists()
					case "sleep":
						a.mobileSleepOptions()
					case "install":
						a.mobileInstallOptions()
					case "proxy":
						a.mobileProxySettings()
					case "options":
						for _, option := range a.mobile.options {
							a.mobileAction(nil, option, "", option == a.mobile.selected).OnClick(func() {
								pick := a.mobile.pick
								a.mobile.sheetOpen.Set(false)
								if pick != nil {
									pick(option)
								}
							})
						}
					}
				})
			})
		}
	})
}
func (a *app) mobileAction(icon *ui.SVG, label, sub string, selected bool) ui.Element {
	p := a.pal
	b := ui.ButtonBase().Style(sty.MinHeight(54), sty.Padding(8, 12), sty.Gap(14), sty.Align(sty.Center), sty.TextColor(p.text)).Label(label)
	b.Style(sty.Pressed(sty.Background(p.press)))
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(sty.Width(21), sty.Height(21), sty.TextColor(p.muted))
		}
		ui.Column().Style(sty.Grow(1), sty.MinWidth(0), sty.Gap(3)).Children(func() {
			ui.Text(label).Style(sty.FontSize(15), sty.FontWeight(600), sty.SingleLine(true))
			if sub != "" {
				ui.Text(sub).Style(sty.FontSize(12.5), sty.TextColor(p.muted))
			}
		})
		if selected {
			ui.Icon(iconCheck).Style(sty.Width(20), sty.Height(20), sty.TextColor(p.accent))
		}
	})
	return b
}
func (a *app) mobileSongActions() {
	tr := a.mobile.song
	if tr == nil {
		return
	}
	lib := a.trackLib(tr)
	if lib == nil {
		return
	}
	action := func(icon *ui.SVG, label string, fn func()) {
		a.mobileAction(icon, label, "", false).OnClick(func() {
			a.mobile.sheetOpen.Set(false)
			fn()
		})
	}
	if !tr.Unavailable {
		action(iconNext, T("Play Next"), func() { a.playNextTrack(*tr) })
		action(iconQueue, T("Add to Queue"), func() { a.enqueueTrack(*tr) })
	}
	if lib.can("addToPlaylist") {
		action(iconPlus, T("Add to Playlist"), func() { a.mobile.addSong = tr; a.mobileOpen("playlists") })
	}
	if lib.can("comments") {
		action(iconComment, T("Comments"), func() { a.mobileOpenSong("comments", tr) })
	}
	for _, ar := range tr.Artists {
		if ar.ID != "" && lib.can("artist") {
			ar := ar
			action(iconUser, Tf("Go to Artist: %s", ar.Name), func() { a.openArtist(lib.id, ar.ID) })
		}
	}
	if tr.Album.ID != "" && lib.can("album") {
		action(iconAlbum, Tf("Go to Album: %s", tr.Album.Name), func() { a.open(route{page: pageAlbum, src: lib.id, id: tr.Album.ID}) })
	}
	action(iconClock, T("Sleep Timer"), func() { a.mobileOpen("sleep") })
	action(iconNote, T("Copy Title and Artists"), func() {
		if copyText(tr.Name+" - "+tr.ArtistNames()) == nil {
			a.toast.Set(T("Copied"))
		}
	})
	if a.canDownload(tr) {
		action(iconDownload, T("Download…"), func() { a.download(*tr) })
	}
}
func (a *app) mobileQueueBody() {
	type queueRow struct {
		order, index int
		track        music.Track
	}
	items := func() []queueRow {
		a.ps.queueRev.Get()
		tab := a.queueTab.Get()
		order, at := a.pl.PlayOrder()
		q := a.pl.Queue()
		rows := make([]queueRow, 0, len(order))
		for r, qi := range order {
			if qi >= 0 && qi < len(q) && (tab == 0 && r >= at || tab == 1 && r != at) {
				rows = append(rows, queueRow{r, qi, q[qi]})
			}
		}
		return rows
	}
	ui.Show(func() bool { return len(items()) == 0 }, func() {
		ui.DynamicOn(a.queueTab.Get, func(tab int) {
			if tab == 0 {
				a.mobileEmpty(T("Nothing in the queue yet"))
			} else {
				a.mobileEmpty(T("No recommendations"))
			}
		})
	}, func() {
		list := ui.List(items, func(row queueRow) string { return fmt.Sprintf("%d:%s:%s", row.order, row.track.Source, row.track.ID) }, func(row queueRow, _ ui.ListRow) {
			tr := &row.track
			a.mobileSongRow(tr, func() {
				_, at := a.pl.PlayOrder()
				if row.order == at {
					a.pl.TogglePlay()
				} else {
					a.pl.Jump(row.index)
				}
			}, func() {
				ui.Show(func() bool { a.ps.queueRev.Get(); _, at := a.pl.PlayOrder(); return row.order == at }, func() {
					ui.Text(T("Now Playing")).Style(sty.FontSize(11), sty.TextColor(a.pal.accent))
				}, func() {
					ui.DynamicOn(a.queueTab.Get, func(tab int) {
						if tab == 0 {
							iconButton(iconX, 18, a.pal.muted, T("Remove from Queue")).Style(sty.Width(44), sty.Height(44)).OnClick(func() { a.pl.RemoveOrder(row.order) })
						} else {
							iconButton(iconPlus, 20, a.pal.muted, T("Add to Queue")).Style(sty.Width(44), sty.Height(44)).OnClick(func() { a.enqueueTrack(*tr) })
						}
					})
				})
			})
		}).RowHeight(64).Style(sty.Grow(1), sty.MinHeight(0))
		list.TrackScroll(a.drawerList)
	})
}

func (a *app) mobileSongRow(tr *music.Track, play func(), trail func()) {
	ui.Row().Style(sty.Height(64), sty.Padding(6, 8, 6, 20), sty.Gap(8), sty.Align(sty.Center)).Children(func() {
		row := ui.ButtonBase().Style(sty.Grow(1), sty.MinWidth(0), sty.Height(52), sty.Gap(14), sty.Align(sty.Center)).Label(tr.Name).Disabled(tr.Unavailable)
		row.Children(func() {
			a.coverSeeded(tr.Album.ImageURL, tr.ID, 128, 46, 13)
			ui.Column().Style(sty.Grow(1), sty.MinWidth(0), sty.Gap(3)).Children(func() {
				fg := func() sty.Color {
					if sameTrack(a.ps.track.Get(), tr) {
						return a.pal.accent
					}
					return a.pal.text
				}
				ui.Text(tr.Name).Style(sty.FontSize(15), sty.FontWeight(600), sty.TextColor(fg), sty.SingleLine(true))
				ui.Text(tr.ArtistNames()+" · "+tr.Album.Name).Style(sty.FontSize(12.5), sty.TextColor(a.pal.muted), sty.SingleLine(true))
			})
		})
		row.OnClick(func() {
			play()
		})
		if trail != nil {
			trail()
		} else {
			iconButton(iconMore, 20, a.pal.muted, T("More")).Style(sty.Width(44), sty.Height(44)).OnClick(func() { a.mobileOpenSong("song", tr) })
		}
	})
}
func (a *app) mobileEmpty(label string) {
	ui.Column().Style(sty.Grow(1), sty.Padding(28), sty.Align(sty.Center), sty.Justify(sty.Center), sty.Gap(16)).Children(func() {
		a.coverSeeded("", label, 100, 84, 24)
		ui.Text(label).Style(sty.FontSize(15), sty.FontWeight(700), sty.TextColor(a.pal.muted), sty.TextAlign(sty.Center))
	})
}
func (a *app) mobileStageOptions() {
	ui.DynamicOn(a.settingsRev.Get, func(int) { a.mobileStageOptionsBody() })
}
func (a *app) mobileStageOptionsBody() {
	ui.Box().Style(sty.Columns(sty.Repeat(3, sty.Fr(1))), sty.Gap(10), sty.Padding(8, 12, 16, 12)).Children(func() {
		for _, style := range stageStyles {
			if !stageStyleAvailable(style.id) {
				continue
			}
			selected := a.settings.stageStyle() == style.id
			bg, fg := a.pal.card2, a.pal.text
			if selected {
				bg, fg = a.pal.text, a.pal.bg
			}
			b := ui.ButtonBase().Key(style.id).Style(sty.Direction(sty.Vertical), sty.Padding(12), sty.Gap(12), sty.Radius(20), sty.Background(bg), sty.TextColor(fg)).Label(T(style.label))
			b.Children(func() {
				ui.Box().Style(sty.Height(36), sty.Width(sty.Percent(100))).Draw(func(p *ui.Painter, r ui.Rect) { drawStageSketch(p, r, style.id, fg) })
				ui.Text(T(style.label)).Style(sty.FontSize(15), sty.FontWeight(800))
			})
			b.OnClick(func() {
				a.settings.StageStyle = style.id
				a.choosePane(paneStage)
				a.changed()
			})
		}
	})
	a.mobileToggle(T("Sparks"), "", &a.settings.StageSparks)
	ui.Text(T("Player Background")).Style(sty.FontSize(15), sty.FontWeight(700), sty.Padding(16, 12, 8, 12))
	ui.Box().Key("stage-backgrounds").Style(sty.Columns(sty.Repeat(2, sty.Fr(1))), sty.Gap(10), sty.Padding(8, 12, 16, 12)).Role(ui.RoleRadioGroup).Label(T("Player Background")).Children(func() {
		for i, style := range backdropStyles {
			selected := i == a.settings.backdropIndex()
			bg, border := a.pal.card2, a.pal.hairline
			if selected {
				bg, border = a.pal.tint.Alpha(.12), a.pal.tint
			}
			b := ui.ButtonBase().Key(style.id).Style(sty.Direction(sty.Vertical), sty.MinWidth(0), sty.Padding(8), sty.Gap(6), sty.Radius(16), sty.Background(bg), sty.BorderWidth(1), sty.BorderColor(border)).Role(ui.RoleRadio).Checked(selected).Label(T(style.label))
			b.Children(func() {
				ui.Image(backdropThumbnails()[style.id]).Fit(ui.Cover).Style(sty.Width(sty.Percent(100)), sty.Height(42), sty.Radius(8)).AccessHidden(true)
				ui.Text(T(style.label)).Style(sty.FontSize(12), sty.FontWeight(700), sty.SingleLine(true))
			})
			b.OnClick(func() {
				a.selectBackdrop(i)
			})
		}
	})
}
func (a *app) mobileSourceOptions() {
	ui.Dynamic(func() {
		a.libsRev.Get()
		a.libSig.Get()
		for _, lib := range a.libs {
			lib.accountRev.Get()
		}
		a.mobileSourceOptionsBody()
	})
}
func (a *app) mobileSourceOptionsBody() {
	for _, lib := range a.libs {
		sub := T("Not Signed In")
		if lib.account != nil {
			sub = lib.account.Name
		} else if lib.id == local.ID {
			sub = T("Local music")
		}
		a.mobileAction(iconNote, lib.name(), sub, lib == a.library).OnClick(func() {
			a.mobile.sheetOpen.Set(false)
			a.switchSource(lib.id)
		})
	}
}
func (a *app) mobilePlaylists() {
	lib := a.library
	if tr := a.mobile.addSong; tr != nil {
		lib = a.trackLib(tr)
	}
	if lib == nil {
		return
	}
	adding := a.mobile.addSong
	if adding == nil {
		ui.Box().Style(sty.Padding(12)).Children(func() { segmented(a.mobile.listTab, nil, T("My Playlists"), T("Saved Playlists")) })
	}
	ui.Dynamic(func() {
		lib.mineRev.Get()
		list := lib.mine
		if a.mobile.listTab.Get() == 1 && adding == nil {
			list = lib.saved
		}
		if len(list) == 0 {
			a.mobileEmpty(T("Your music starts here"))
		}
		for _, pl := range list {
			if adding != nil && pl.Fixed {
				continue
			}
			a.mobileAction(iconPlaylist, pl.Name, "", false).OnClick(func() {
				a.mobile.sheetOpen.Set(false)
				if adding != nil {
					a.addTo(lib, pl.ID, adding)
					a.mobile.addSong = nil
				} else {
					a.open(route{page: pagePlaylist, src: lib.id, id: pl.ID})
				}
			})
		}
	})
}

func (a *app) mobileComments() {
	tr := a.mobile.song
	if tr == nil {
		return
	}
	lib := a.trackLib(tr)
	if lib == nil || !lib.can("comments") {
		a.mobileEmpty(T("No comments yet"))
		return
	}
	cs := a.commentsFor(tr)
	ui.ScrollView().Style(sty.Grow(1), sty.MinHeight(0)).TrackScroll(cs.scroll).Children(func() {
		ui.Column().Style(sty.Padding(0, 20, 24, 20), sty.Gap(18)).Children(func() {
			ui.DynamicOn(cs.rev.Get, func(int) {
				for _, cm := range cs.list {
					ui.Column().Key(cm.ID).Style(sty.Gap(7)).Children(func() {
						ui.Row().Style(sty.Gap(10), sty.Align(sty.Center)).Children(func() {
							a.avatar(cm.AvatarURL, 32, a.pal.card2)
							ui.Text(cm.Author).Style(sty.FontSize(13), sty.TextColor(a.pal.muted), sty.SingleLine(true), sty.Grow(1), sty.MinWidth(0))
							if cs.lib.can("likeComment") {
								fg := a.pal.muted
								if cm.Liked {
									fg = a.pal.accent
								}
								iconButton(iconThumb, 16, fg, T("Like")).Style(sty.Width(36), sty.Height(36)).OnClick(func() {
									a.toggleCommentLike(cm.ID)
								})
							}
							ui.Text(fmt.Sprint(cm.Likes)).Style(sty.FontSize(11), sty.TextColor(a.pal.faint))
						})
						ui.Text(cm.Text).Style(sty.FontSize(14), sty.LineHeight(1.55), sty.TextColor(a.pal.text))
					})
				}
				if cs.loading {
					ui.Text(T("Loading…")).Style(sty.TextColor(a.pal.muted))
				} else if cs.err != "" {
					ui.Text(cs.err).Style(sty.TextColor(a.pal.muted))
					pillButton(nil, T("Retry"), a.pal.card2, a.pal.text).OnClick(func() {
						a.loadComments()
					})
				} else if cs.more {
					pillButton(nil, T("Load More"), a.pal.card2, a.pal.text).OnClick(func() {
						a.loadComments()
					})
				} else if len(cs.list) == 0 {
					a.mobileEmpty(T("No comments yet"))
				}
			})
		})
	})
	if lib.can("postComment") {
		ui.Row().Style(sty.Padding(8, 20), sty.Gap(8)).Children(func() {
			ui.TextInput(cs.draft).Placeholder(T("Write a comment…")).Style(sty.Grow(1), sty.MinWidth(0))
			pillButton(nil, T("Post"), a.pal.tint, a.pal.onTint).Disabled(func() bool { cs.rev.Get(); return cs.posting }).OnClick(func() {
				a.postComment(cs)
			})
		})
	}
}
func (a *app) mobileSleepOptions() {
	for _, minutes := range []int{0, 15, 30, 45, 60, -1} {
		label := T("Off")
		if minutes == -1 {
			label = T("After Current Song")
		}
		if minutes > 0 {
			label = Tf("%d minutes", minutes)
		}
		a.mobileAction(iconClock, label, "", minutes == 0 && a.mobile.sleepUntil.IsZero()).OnClick(func() {
			a.pl.StopAfterCurrent = minutes == -1
			a.mobile.sleepGeneration++
			gen := a.mobile.sleepGeneration
			a.mobile.sleepUntil = time.Time{}
			defer bump(a.mobile.rev)
			a.mobile.sheetOpen.Set(false)
			if minutes > 0 {
				a.mobile.sleepUntil = time.Now().Add(time.Duration(minutes) * time.Minute)
				sessionAfter(time.Duration(minutes)*time.Minute, func() {
					if a.mobile.sleepGeneration != gen {
						return
					}
					a.mobile.sleepUntil = time.Time{}
					bump(a.mobile.rev)
					if a.pl.Playing() {
						a.pl.TogglePlay()
					}
					a.saveBackgroundState()
				})
			}
		})
	}
}
func (a *app) mobileInstallOptions() {
	for _, entry := range []struct {
		label string
		fn    func()
	}{{T("From GitHub…"), a.askForRepo}, {T("From a Zip…"), func() { a.installFromDisk(false) }}, {T("From a Folder…"), func() { a.installFromDisk(true) }}} {
		a.mobileAction(iconPlus, entry.label, "", false).Disabled(func() bool { a.installer.rev.Get(); return a.installer.busy }).OnClick(func() {
			a.mobile.sheetOpen.Set(false)
			entry.fn()
		})
	}
}
func (a *app) mobileToggle(label, hint string, value *bool) {
	on := func() bool { a.settingsRev.Get(); return *value }
	ui.Row().Style(sty.Padding(14, 16), sty.Gap(14), sty.Align(sty.Center)).Children(func() {
		ui.Column().Style(sty.Grow(1), sty.MinWidth(0), sty.Gap(4)).Children(func() {
			ui.Text(label).Style(sty.FontSize(14.5), sty.FontWeight(600))
			if hint != "" {
				ui.Text(hint).Style(sty.FontSize(12), sty.TextColor(a.pal.muted))
			}
		})
		b := ui.ButtonBase().Style(sty.Width(46), sty.Height(28), sty.NoShrink(true), sty.Radius(14), sty.Background(func() sty.Color {
			if on() {
				return a.pal.accent
			}
			return a.pal.faint
		})).Role(ui.RoleSwitch).Checked(on).Label(label)
		b.Children(func() {
			x := a.mobileAnimateTo(func() float32 {
				if on() {
					return 21
				}
				return 3
			}, ui.Snappy)
			ui.Box().Style(sty.Position(sty.Absolute), sty.Left(x.Get), sty.Top(3), sty.Width(22), sty.Height(22), sty.Radius(11), sty.Background(white))
		})
		b.OnClick(func() { *value = !*value; a.changed() })
	})
}

func (a *app) mobileSettings() {
	s := &a.settings
	p := a.pal
	choose := func(label, value string, options []string, fn func(string)) {
		a.mobileSettingChoice(label, value).OnClick(func() {
			a.mobileChoose(label, options, value, fn)
		})
	}
	group := func(title string, icon *ui.SVG, body func()) {
		ui.Row().Style(sty.Gap(8), sty.Padding(10, 4), sty.Align(sty.Center)).Children(func() {
			ui.Icon(icon).Style(sty.Width(16), sty.Height(16), sty.TextColor(p.muted))
			ui.Text(title).Style(sty.FontSize(12), sty.FontWeight(700), sty.TextColor(p.muted))
		})
		ui.Column().Style(sty.Radius(22), sty.Background(p.card), sty.Padding(0, 4)).Children(body)
	}
	ui.ScrollView().Style(sty.Grow(1)).TrackScroll(a.pageScroll).Children(func() {
		ui.Column().Style(sty.Padding(8, 20, 24, 20), sty.Gap(10)).Children(func() {
			ui.DynamicOn(func() struct {
				settings       int
				cache, artwork int64
				sleep          time.Time
				stop           bool
			} {
				a.externalRev.Get()
				a.mobile.rev.Get()
				return struct {
					settings       int
					cache, artwork int64
					sleep          time.Time
					stop           bool
				}{a.settingsRev.Get(), a.cacheUsed.Get(), a.imageCacheUsed, a.mobile.sleepUntil, a.pl.StopAfterCurrent}
			}, func(_ struct {
				settings       int
				cache, artwork int64
				sleep          time.Time
				stop           bool
			}) {
				group(T("General"), iconSettings, func() {
					a.mobileToggle(T("Low overhead mode"), T("Keep playback and loading; turn off stage, backgrounds, visualizers and decorative motion. Your appearance choices are kept."), &s.LowOverhead)
					names := []string{T("Follow System"), i18n.Languages[1].Name, "English"}
					codes := []string{i18n.System, i18n.Chinese, i18n.English}
					value := names[0]
					for i, code := range codes {
						if s.Language == code {
							value = names[i]
						}
					}
					choose(T("Language"), value, names, func(v string) {
						for i, n := range names {
							if n == v {
								a.setLanguage(codes[i])
							}
						}
					})
				})
				group(T("Playback"), iconVolume, func() {
					labels := []string{T("Standard"), T("High"), T("Lossless")}
					qualities := []string{"standard", "high", "lossless"}
					value := labels[1]
					for i, q := range qualities {
						if s.Quality == q {
							value = labels[i]
						}
					}
					choose(T("Quality"), value, labels, func(v string) {
						for i, n := range labels {
							if n == v {
								s.Quality = qualities[i]
								a.changed()
							}
						}
					})
					value = T("Off")
					if a.pl.StopAfterCurrent {
						value = T("After Current Song")
					}
					if !a.mobile.sleepUntil.IsZero() {
						value = a.mobile.sleepUntil.Format("15:04")
					}
					a.mobileAction(nil, T("Sleep Timer"), value, false).OnClick(func() {
						a.mobileOpen("sleep")
					})
					a.mobileToggle(T("Top Comments in Quiet Parts"), "", &s.HotComments)
					a.mobileToggle(T("Volume Normalization"), "", &s.Normalize)
				})
				group(T("Cache"), iconFolder, func() {
					labels := []string{T("Off"), "1 GB", "2 GB", "5 GB"}
					sizes := []int{0, 1024, 2048, 5120}
					value := fmt.Sprintf("%d MB", s.CacheMB)
					for i, size := range sizes {
						if s.CacheMB == size {
							value = labels[i]
						}
					}
					choose(T("Song Cache"), value, labels, func(v string) {
						for i, n := range labels {
							if n == v {
								s.CacheMB = sizes[i]
								a.changed()
								a.applyCacheLimit()
							}
						}
					})
					a.mobileAction(nil, T("Clear Cache"), a.cacheUsage(), false).OnClick(func() {
						a.mobileChoose(T("Clear Cache"), []string{T("Clear"), T("Cancel")}, "", func(v string) {
							if v == T("Clear") {
								a.clearCache()
							}
						})
					})
					labels = make([]string, len(imageCacheLimits))
					value = fmt.Sprintf("%d MB", s.ArtworkCacheMB)
					for i, limit := range imageCacheLimits {
						labels[i] = T(limit.label)
						if s.ArtworkCacheMB == limit.mb {
							value = labels[i]
						}
					}
					choose(T("Artwork Cache"), value, labels, func(v string) {
						for _, limit := range imageCacheLimits {
							if v == T(limit.label) {
								s.ArtworkCacheMB = limit.mb
								a.changed()
								a.applyImageCacheLimit()
							}
						}
					})
					a.mobileAction(nil, T("Clear Artwork Cache"), cacheSizeUsage(a.imageCacheUsed), false).OnClick(func() {
						a.mobileChoose(T("Clear Artwork Cache"), []string{T("Clear"), T("Cancel")}, "", func(v string) {
							if v == T("Clear") {
								a.clearImageCache()
							}
						})
					})
				})
				group(T("Network"), iconSettings, func() {
					labels := map[string]string{"system": T("System Proxy"), "none": T("No Proxy"), "custom": T("Custom Proxy")}
					a.mobileAction(nil, T("Proxy"), labels[proxyMode(*s)], false).OnClick(func() {
						a.proxyEdit = &proxyDraft{proxyMode(*s), s.ProxyURL}
						a.mobileOpen("proxy")
					})
				})
				group(T("About MYTide"), iconInfo, func() { a.aboutContent() })
			})
		})
	})
}

func (a *app) mobileProxySettings() {
	a.proxySettings(func(label, desc string, control func()) {
		settingsRowView(a.pal, label, desc, control)
	})
}

func (a *app) mobileSettingChoice(label, value string) ui.Element {
	b := ui.ButtonBase().Style(sty.MinHeight(54), sty.Padding(12, 12), sty.Gap(12), sty.Align(sty.Center), sty.TextColor(a.pal.text)).Label(label)
	b.Style(sty.Pressed(sty.Background(a.pal.press)))
	b.Children(func() {
		ui.Text(label).Style(sty.FontSize(14.5), sty.FontWeight(600), sty.Grow(1), sty.MinWidth(0))
		ui.Text(value).Style(sty.FontSize(12.5), sty.TextColor(a.pal.muted), sty.MaxWidth(sty.Percent(45)), sty.SingleLine(true))
		ui.Icon(iconArrowRight).Style(sty.Width(14), sty.Height(14), sty.TextColor(a.pal.faint))
	})
	return b
}
