package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
)

const sidebarWidth = 240

func (a *app) sideWidth() float32 {
	if a.navCollapsed.Get() {
		return 68
	}
	return sidebarWidth
}

func (a *app) viewBody() {
	// Diagnostic: while the drawer is out, draw a bare page — one flat
	// fill and nothing else — so the drawer's own frame can be weighed
	// without the page's layers. Not a fix.
	if a.mobileNav.Get() {
		ui.Box().Style(sty.Background(sty.RGBA(0.06, 0.08, 0.12, 1)))
		return
	}

	c := ui.Current()
	c.SetThemes(appThemes())
	a.pal = appPalette
	ui.Watch(func() bool { return c.Theme().Dark }, func(dark, _ bool) { a.pal.dark = dark })
	a.watchPlaybackClock()
	ui.Watch(c.WindowActive().Get, func(active, _ bool) {
		if active && a.wasBehind {
			a.freshen()
		}
		a.wasBehind = !active
	})
	ui.Watch(a.toast.Get, func(message, _ string) {
		if message != "" {
			c.Toast(message)
			ui.OnCleanup(c.After(3*time.Second, func() {
				if a.toast.Peek() == message {
					a.toast.Set("")
				}
			}))
		}
	})
	ui.Watch(a.ps.rev.Get, func(_, _ int) { a.syncWindows() })
	ui.Watch(func() [2]bool {
		y, maxY := a.pageScroll.Y(), a.pageScroll.MaxY()
		return [2]bool{y > .5, maxY-y > 32.5}
	}, func(edges, _ [2]bool) { a.underTop.Set(edges[0]); a.underBottom.Set(edges[1]) })
	if mobileShell {
		a.mobileView()
		return
	}
	a.shortcuts()
	ui.Shortcut(ui.Cmd, ui.KeyK, func() { a.nowPlaying.Set(false); a.queueOpen.Set(false); ui.Flush(); a.searchBox.Focus() })
	ui.Shortcut(ui.Cmd, ui.KeyComma, a.openSettings)
	vibrancy := c.Vibrancy()
	c.Root().Style(sty.Background(func() sty.Color {
		if vibrancy.Get() {
			return sty.Transparent
		}
		return a.pal.sidebar
	}))
	npOpen := ui.NewMemo(func() bool { return a.nowPlaying.Get() && a.ps.track.Get() != nil })
	ui.Watch(npOpen.Get, func(open, _ bool) { a.syncNPButtons(open) })
	covered := ui.NewMemo(func() bool { return npOpen.Get() && a.npAtRest(true) })
	root := ui.Box().Style(sty.Width(sty.Fill), sty.Height(sty.Fill))
	ui.Show(func() bool { return !c.FocusTakesText() }, func() { ui.Shortcut(0, ui.KeySpace, a.pl.TogglePlay) })
	root.Children(func() {
		ui.Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Align(sty.Stretch), sty.Background(a.pal.sidebar)).Children(func() {
			ui.Show(func() bool { return !covered.Get() }, func() {
				a.titleBar()
				ui.Row().Style(sty.Grow(1), sty.MinHeight(0), sty.Align(sty.Stretch)).Children(func() {
					ui.Column().Key("sidebar").Style(sty.Width(a.sideWidth), sty.NoShrink(true)).Children(func() { a.sidebar() })
					main := ui.Box().Key("main").Style(sty.Grow(1), sty.MinWidth(0), sty.Radius(22, 0, 0, 0), sty.Overflow(sty.Clip), sty.Background(a.pal.bg))
					shadowSoft(main, a.pal)
					main.Children(func() { a.content(); a.pageTop(); a.playerBar() })
				})
			})
		})
		a.nowPlayingLayer(npOpen)
		a.queueDrawer()
	})
	a.toastViewport()
	a.signInDialog(a.pal)
	a.installDialog(a.pal)
	a.playlistNameDialog()
	a.deletePlaylistDialog()
	a.signOutDialog()
	a.likesQueued = false
	a.askLikes()
}

func (a *app) toastViewport() {
	p := a.pal
	ui.ToastViewportBase(func(viewport ui.Element) {
		viewport.PassThrough(true).Style(sty.Position(sty.Absolute), sty.Left(0), sty.Right(0), sty.Bottom(func() sty.Length {
			if mobileShell || a.nowPlaying.Get() {
				return sty.Length(28)
			}
			return sty.Length(playerBarHeight + 16)
		}), sty.Align(sty.Center), sty.Gap(8), sty.Padding(16))
	}, func(t ui.ToastParts) {
		t.Root.Style(sty.Direction(sty.Horizontal), sty.Gap(10), sty.Padding(10, 16, 10, 12), sty.Radius(16), sty.Align(sty.Center), sty.Background(p.text), sty.TextColor(p.bg),
			ui.Animate(&ui.Transition{Animation: ui.Snappy}), sty.Enter(sty.Y(14), sty.Scale(.92)), sty.Exit(sty.Y(8), sty.Scale(.95)))
		shadowFloat(t.Root, p)
		ui.Box().Style(sty.Width(24), sty.Height(24), sty.Radius(12), sty.Align(sty.Center), sty.Justify(sty.Center), sty.Background(p.bg.Alpha(.18))).Children(func() {
			ui.Icon(iconCheck).Style(sty.Width(13), sty.Height(13), sty.TextColor(p.bg))
		})
		ui.Text(t.Title).Style(sty.FontSize(13.5), sty.FontWeight(500), sty.TextColor(p.bg), sty.SingleLine(true))
	})
}

func (a *app) toggleAppearance() {
	if a.pal.dark {
		a.settings.Appearance = "light"
		a.toast.Set(T("Switched to light theme"))
	} else {
		a.settings.Appearance = "dark"
		a.toast.Set(T("Switched to dark theme"))
	}
	a.changed()
}

// titleBar is the full-width top window bar from React's Desktop.tsx:
// brand logo + source switcher, back/forward history buttons, centered pill
// search box, and a quick light/dark theme toggle beside the window buttons.
func (a *app) titleBar() {
	c := ui.Current()
	p := a.pal
	bar := ui.Row().Key("title-bar").Style(sty.Height(topBar), sty.NoShrink(true), sty.Gap(6), sty.Align(sty.Center),
		sty.PaddingLeft(func() float32 { return max(16, c.TitleBar().Get().Left+14) }), sty.PaddingRight(func() float32 { return max(16, c.TitleBar().Get().Right+10) })).DragWindow()
	bar.Children(func() {
		ui.Row().Style(sty.Gap(9), sty.Margin(0, 8, 0, 0), sty.Align(sty.Center), sty.NoShrink(true)).Children(func() {
			tideLogo(22)
			ui.Text("MYTide").Style(sty.FontSize(13.5), sty.FontWeight(600), sty.TextColor(p.text), sty.SingleLine(true))
		})
		a.sourceSwitcher()
		back := func() bool { a.historyRev.Get(); return len(a.history) > 0 || a.nowPlaying.Get() }
		forward := func() bool { a.historyRev.Get(); return len(a.forward) > 0 }
		iconButton(iconArrowLeft, 18, p.muted, T("Back")).Disabled(func() bool { return !back() }).Style(ui.LiveOpacity(func() float32 {
			if back() {
				return 1
			}
			return .38
		})).OnClick(a.back)
		iconButton(iconArrowRight, 18, p.muted, T("Forward")).Disabled(func() bool { return !forward() }).Style(ui.LiveOpacity(func() float32 {
			if forward() {
				return 1
			}
			return .38
		})).OnClick(a.goForward)
		ui.Row().Style(sty.Grow(1), sty.MinWidth(0), sty.Justify(sty.Center), sty.Padding(0, 12)).Children(func() {
			ui.Show(func() bool { a.libSig.Get(); return a.can("search") }, func() { ui.Box().Key("tide-top-search").Style(sty.Grow(1), sty.MaxWidth(500)).Children(a.searchField) })
		})
		iconButtonDyn(func() *ui.SVG {
			if c.Theme().Dark {
				return iconSun
			}
			return iconMoon
		}, 17, func() sty.Color { return p.muted }, func() string { return T("Switch Theme") }).OnClick(a.toggleAppearance)
		a.fullScreenButton(p.muted)
	})
}

func (a *app) shortcuts() {
	ui.Shortcut(ui.Alt, ui.KeyEnter, a.toggleFullScreen)
	ui.Shortcut(0, ui.KeyBack, a.back)
	ui.Shortcut(0, ui.KeyForward, a.goForward)
	ui.Shortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	ui.Shortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	ui.Shortcut(ui.Cmd, ui.KeyF, func() { a.nowPlaying.Set(false); a.queueOpen.Set(false); ui.Flush(); a.searchBox.Focus() })
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.queueOpen.Peek() {
			a.queueOpen.Set(false)
		} else if a.isFullScreen() {
			a.setFullScreen(false)
		} else {
			a.nowPlaying.Set(false)
		}
	})
	ui.Show(a.nowPlaying, func() {
		ui.Dynamic(func() {
			a.ps.track.Get()
			a.settingsRev.Get()
			a.captions.rev.Get()
			for i, t := range a.npTabs() {
				ui.Shortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.choosePane(t.pane) })
			}
		})
	})
}

// open opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open. A page of another
// source makes that source the active one.
func (a *app) open(r route) {
	defer bump(a.historyRev)
	wasMobilePage := a.mobilePage.Get()
	if mobileShell {
		{
			mygoValue0, mygoValue1 := true, false
			a.mobilePage.Set(mygoValue0)
			a.mobileNav.Set(mygoValue1)
		}
		a.mobile.sheetOpen.Set(false)
	}
	a.manageMenuOpen.Set(false)
	a.nowPlaying.Set(false)
	if r.src == "" {
		r.src = a.route.Get().src
	}
	if r == a.route.Get() {
		return
	}
	if mobileShell && !wasMobilePage {
		a.history, a.forward = nil, nil
	} else {
		a.history, a.forward = append(a.history, a.route.Get()), nil
	}
	a.show(r)
}

// show shows the page of r.
func (a *app) show(r route) {
	if r.src == "" {
		r.src = a.route.Get().src
	}
	a.installer.marked = "" // a plugin just installed is marked until the listener leaves
	lib := a.libOf(r.src)
	if lib == nil {
		// Its source went away since: the active one's Home instead.
		r = route{page: pageHome, src: a.library.id}
		lib = a.library
		if mobileShell {
			a.mobileHomeReturn()
		}
	}
	a.activate(lib)
	a.route.Set(r)
	if r.page == pageSearch {
		{
			mygoValue0, mygoValue1 := r.query, r
			a.query.Set(mygoValue0)
			a.searched = mygoValue1
		}
	}
	a.load(r)
}

// load loads what the page of r shows, unless it has.
func (a *app) load(r route) {
	lib := a.libOf(r.src)
	if lib == nil {
		return
	}
	switch r.page {
	case pageHome, pageExplore:
		if lib.home == nil && !lib.homeLoading && lib.can("home") {
			a.loadHome(lib)
		} else {
			a.freshenHome()
		}
	case pageLibrary:
		if !lib.likedPaged.loaded && lib.can("liked") {
			a.loadLikedPage(lib)
		} else if lib.can("liked") {
			a.freshenLiked(lib)
		}
		if !lib.savedAlbumsPaged.loaded && lib.can("savedAlbums") {
			a.loadSavedAlbums(lib)
		}
		if lib.can("browse") && lib.id == "local" {
			a.loadBrowse(lib, "songs", false)
			a.loadBrowse(lib, "albums", false)
			a.loadBrowse(lib, "artists", false)
		}
	case pageSettings:
		a.measureCache()
	case pagePlaylist:
		a.loadPlaylist(lib, r.id, false)
	case pageSearch:
		a.loadSearch(r, false)
	case pageArtist:
		a.loadArtist(lib, r.id)
	case pageAlbum:
		a.loadAlbum(lib, r.id)
	case pageShow:
		a.loadShow(lib, r.id)
	case pageShows:
		a.loadSubscribed(lib)
	case pageStations:
		a.loadStations(lib)
	case pageLiked:
		if !lib.likedPaged.loaded {
			a.loadLikedPage(lib)
		} else {
			a.freshenLiked(lib)
		}
	case pageSavedAlbums:
		if !lib.savedAlbumsPaged.loaded {
			a.loadSavedAlbums(lib)
		}
	case pageBrowse:
		a.loadBrowse(lib, r.id, false)
	case pageSection:
		if r.id != "" {
			a.loadBrowse(lib, r.id, false)
		}
	case pagePlugins:
		if r.id == communityTab {
			a.loadCommunity()
		}
	}
}

// back goes to the page before, as the back button of a mouse does, or
// closes Now Playing, which covers the pages.
func (a *app) back() {
	defer bump(a.historyRev)
	if a.nowPlaying.Get() {
		a.nowPlaying.Set(false)
		return
	}
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route.Get())
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.show(r)
}

// goForward goes to the page back left, as the forward button of a mouse
// does.
func (a *app) goForward() {
	defer bump(a.historyRev)
	if len(a.forward) == 0 {
		return
	}
	a.history = append(a.history, a.route.Get())
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.nowPlaying.Set(false)
	a.show(r)
}

func (a *app) sidebar() {
	p := a.pal
	ui.Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.PaddingTop(4), sty.PaddingBottom(12), sty.PaddingX(func() float32 {
		if a.navCollapsed.Get() {
			return 10
		}
		return 12
	}), sty.Gap(4)).DragWindow().Children(func() {
		toggle := ui.ButtonBase().Key("nav-collapse").Style(sty.Width(44), sty.Height(40), sty.Radius(12), sty.Align(sty.Center), sty.Justify(sty.Center), sty.Hover(sty.Background(p.hover))).FocusRing(false).Label(T("Toggle Sidebar"))
		toggle.Children(func() { ui.Icon(iconMenu).Style(sty.Width(19), sty.Height(19), sty.TextColor(p.muted)) })
		toggle.OnClick(func() { a.navCollapsed.Set(!a.navCollapsed.Peek()) })
		ui.ScrollView().Key("nav").TrackScroll(a.navScroll).Style(sty.Grow(1), sty.Margin(0, -4), sty.Padding(0, 4), sty.Gap(3)).Children(func() {
			ui.Dynamic(func() {
				a.libSig.Get()
				a.library.pageRev.Get()
				for _, n := range a.sidebarItems() {
					a.navItem(n.icon, n.label, n.route)
				}
				if a.searched.query != "" && a.searched.src == a.id {
					a.navItem(iconSearch, T("Search Results"), a.searched)
				}
			})
			ui.Show(func() bool { a.libSig.Get(); return a.can("playlists") && !a.navCollapsed.Get() }, func() {
				a.myPlaylists(T("My Playlists"), true, a.mineCollapsed)
				a.myPlaylists(T("Saved Playlists"), false, a.savedCollapsed)
			})
		})
		a.accountRow()
	})
}

func (a *app) navItem(icon *ui.SVG, label string, r route) {
	p := a.pal
	selected := ui.NewMemo(func() bool {
		cur := a.route.Get()
		return cur.page == r.page && !a.nowPlaying.Get() && (r.page != pageBrowse || cur.id == r.id)
	})
	b := ui.ButtonBase().Key(label).Style(sty.Height(42), sty.Radius(12), sty.Align(sty.Center), sty.Gap(13), sty.PaddingX(12),
		sty.Justify(func() sty.Alignment {
			if a.navCollapsed.Get() {
				return sty.Center
			}
			return sty.Start
		}),
		sty.Background(func() sty.Color {
			if selected.Get() {
				return p.card
			}
			return sty.Transparent
		}), sty.Hover(sty.Background(p.hover)), hoverColor120).FocusRing(false).Label(label)
	b.Children(func() {
		ui.Icon(icon).Style(sty.Width(19), sty.Height(19), sty.NoShrink(true), sty.TextColor(func() sty.Color {
			if selected.Get() {
				return p.accent
			}
			return p.muted
		}))
		ui.Show(func() bool { return !a.navCollapsed.Get() }, func() {
			ui.Text(label).Style(sty.FontSize(14.5), sty.FontWeight(500), sty.SingleLine(true), sty.Shrink(1), sty.MinWidth(0), sty.TextColor(func() sty.Color {
				if selected.Get() {
					return p.text
				}
				return p.muted
			}))
		})
	})
	b.OnClick(func() { a.open(r) })
}

// clearSearch empties the field and returns to the platform's home surface.
func (a *app) clearSearch() {
	{
		mygoValue0, mygoValue1 := route{}, ""
		a.searched = mygoValue0
		a.query.Set(mygoValue1)
	}
	a.dismissSuggestions()
	bump(a.library.pageRev)
	if a.route.Get().page == pageSearch && !a.nowPlaying.Get() {
		if mobileShell {
			a.mobileHomeReturn()
		} else {
			a.open(route{page: pageHome})
		}
	}
}

// The phone's home is the listening surface; pageHome is plugin content.
func (a *app) mobileHomeReturn() {
	defer bump(a.historyRev)
	{
		mygoValue0, mygoValue1, mygoValue2 := false, false, false
		a.mobilePage.Set(mygoValue0)
		a.mobileNav.Set(mygoValue1)
		a.mobileSources.Set(mygoValue2)
	}
	{
		mygoValue0, mygoValue1, mygoValue2 := false, false, false
		a.queueOpen.Set(mygoValue0)
		a.mobile.sheetOpen.Set(mygoValue1)
		a.manageMenuOpen.Set(mygoValue2)
	}
	a.history, a.forward = nil, nil
	a.nowPlaying.Set(true)
	a.dismissSuggestions()
}

// playerBarHeight is the room reserved along the foot of the pages for the
// floating player bar.
const playerBarHeight = 104

// pageGap is the room between the top of the main surface and its content.
const pageGap = 12

// insets returns the room at the top and bottom of the rounded main surface.
func (a *app) insets() (top, bottom float32) {
	if mobileShell {
		return 8, 8
	}
	return 14, playerBarHeight
}

// topEdgePad is the room above/below the caption strip.
const topEdgePad = 6

// buttonsHeight is the height of the window title bar off macOS.
const buttonsHeight = topBarHeight + topEdgePad

// topBar returns the height of the full-width header strip along the top of
// the window.
func topBar() float32 {
	c := ui.Current()
	if runtime.GOOS != "darwin" {
		return buttonsHeight
	}
	return max(c.TitleBar().Get().Height, buttonsHeight)
}

// topBarHeight is the base height of the strip along the top.
const topBarHeight = 42

// startMark marks where a page's content starts, first in what scrolls:
// once it has moved up inside mainBox (which sits below topBar), content is
// under the top scroll edge.
func (a *app) startMark() { ui.Box().Key("start-mark").Style(sty.Height(0)) }

// endMark marks where a page's content ends, last in what scrolls: while it
// is below the top of the player zone, content is under the player.
func (a *app) endMark() { ui.Box().Key("end-mark").Style(sty.Height(0)) }

// edgeShown returns how much of a scroll edge shows over el.
func edgeShown(under func() bool) *ui.Animated {
	return ui.AnimateTo(func() float32 {
		if under() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 180 * time.Millisecond})
}

// pageTop draws a subtle frosted scroll edge at the top of the rounded main
// surface once content scrolls under it.
func (a *app) pageTop() {
	top, _ := a.insets()
	edge := ui.Box().Key("top-edge").Style(sty.Position(sty.Absolute), sty.Top(0), sty.Left(0), sty.Right(0), sty.Height(top)).PassThrough(true).
		Material(glass.ScrollEdge{Hard: false, Background: a.pal.bg})
	edge.Style(ui.LiveOpacity(edgeShown(a.underTop.Get)))
}

func (a *app) content() {
	ui.Watch(a.route.Get, func(r, _ route) {
		if a.scrolled != r {
			a.pageScroll.ScrollTo(0, 0)
			a.scrolled = r
		}
	})
	ui.DynamicOn(a.route.Get, func(r route) {
		switch r.page {
		case pageHome:
			a.homePage()
		case pageExplore:
			a.explorePage()
		case pageLibrary:
			a.libraryPage()
		case pageSettings:
			a.embeddedSettingsPage()
		case pageAppearance:
			a.appearancePage()
		case pageCloudSync:
			a.cloudSyncPage()
		case pagePlaylist:
			a.playlistPage()
		case pageSearch:
			a.searchPage()
		case pageStations:
			a.stationsPage()
		case pageArtist:
			a.artistPage()
		case pageAlbum:
			a.albumPage()
		case pageShow:
			a.showPage()
		case pageShows:
			a.showsPage()
		case pageLiked:
			a.likedPage()
		case pageSavedAlbums:
			a.savedAlbumsPage()
		case pageBrowse:
			a.browsePage()
		case pageSection:
			a.sectionPage()
		case pagePlugins:
			a.pluginsPage()
		}

	})
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load. Where the source wants the
// listener to sign in or set it up, it offers that.
func (a *app) centered(err string, retry func()) {
	top, bottom := a.insets()
	ui.Column().Style(sty.Grow(1), sty.Padding(top, 32, bottom, 32), sty.Align(sty.Center), sty.Justify(sty.Center)).Children(func() {
		a.emptyStateCard(kindRings, T("Something went wrong"), err, func() {
			a.remedy()
			if retry != nil {
				pillButton(iconRefresh, T("Retry"), a.pal.card2, a.pal.text).OnClick(retry)
			}
		})
	})
}

// remedy is a button that takes the listener where the source's error can be
// fixed, if it said one.
func (a *app) remedy() {
	lib := a.library
	switch {
	case lib.needsSignIn && lib.signedOut():
		pillButton(iconUser, T("Sign In"), a.pal.accent, a.pal.onAccent).OnClick(func() {
			a.promptSignIn(lib)
		})
	case lib.needsSetup:
		pillButton(iconPlug, T("Open Plugins"), a.pal.accent, a.pal.onAccent).OnClick(func() {
			a.openPlugins()
		})
	}
}

// Loading what the pages show.

// homeFresh is how long what Home shows stays good.
const homeFresh = time.Hour

// loadHome loads what the Home of a source shows: its own page if it makes one
// up, else what it played lately, the playlists being the sidebar's.
func (a *app) loadHome(lib *library) {
	lib.homeLoading, lib.homeErr = true, ""
	bump(lib.homeRev)
	at := time.Now()
	go func() {
		var home *music.Browse
		var recent []music.Track
		var homeErr, recentErr error
		if lib.can("home") {
			home, homeErr = lib.src.Home()
		}
		if home == nil || len(home.Sections) == 0 {
			home = nil
			if lib.can("recent") {
				recent, recentErr = lib.src.Recent()
			}
		}
		a.post(func() {
			lib.homeLoading = false
			lib.home, lib.recent = home, recent
			lib.homeAt = at
			switch {
			case homeErr != nil:
				lib.homeErr = a.problem(lib, homeErr, T("Couldn't load this page"))
			case recentErr != nil:
				lib.homeErr = a.problem(lib, recentErr, T("Couldn't load this page"))
			}
			bump(lib.homeRev)
		})
	}()
}

// freshenHome loads the home page again a while after it last did.
func (a *app) freshenHome() {
	lib := a.library
	if !lib.homeLoading && !lib.homeAt.IsZero() && time.Since(lib.homeAt) > homeFresh {
		a.loadHome(lib)
	}
}

const listsFresh = 30 * time.Second

// loadPlaylist loads a playlist's page, and plays it once it has, if thenPlay.
func (a *app) loadPlaylist(lib *library, id string, thenPlay bool) {
	if pl := lib.playlists[id]; pl != nil {
		if thenPlay {
			a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
		}
		if !lib.freshPl[id] && time.Since(lib.plAt[id]) > listsFresh {
			a.freshenPlaylist(lib, id)
		}
		return
	}
	if lib.loadingPl[id] {
		return
	}
	lib.loadingPl[id] = true
	delete(lib.plErr, id)
	bump(lib.plRev)
	at := time.Now()
	go func() {
		pl, err := answered(lib.src.Playlist(id))
		a.post(func() {
			delete(lib.loadingPl, id)
			if err != nil {
				lib.plErr[id] = a.problem(lib, err, T("Couldn't load this playlist"))
				bump(lib.plRev)
				return
			}
			lib.playlists[id], lib.plAt[id] = pl, at
			trimCache(lib.playlists, 24, id)
			for k := range lib.plAt {
				if _, ok := lib.playlists[k]; !ok {
					delete(lib.plAt, k)
				}
			}
			bump(lib.plRev)
			if thenPlay {
				a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
			}
		})
	}()
}

// freshenPlaylist asks for a loaded playlist anew.
func (a *app) freshenPlaylist(lib *library, id string) {
	was := lib.playlists[id]
	before := *was
	lib.freshPl[id] = true
	at := time.Now()
	go func() {
		pl, err := answered(lib.src.Playlist(id))
		a.post(func() {
			delete(lib.freshPl, id)
			// Changed in the app meanwhile, its songs or name, or forgotten:
			// what's there is newer than what was asked for.
			if err != nil || lib.playlists[id] != was || !sameList(was.Tracks, before.Tracks) ||
				was.Name != before.Name || was.Saved != before.Saved {
				return
			}
			lib.playlists[id], lib.plAt[id] = pl, at
			trimCache(lib.playlists, 24, id)
			for k := range lib.plAt {
				if _, ok := lib.playlists[k]; !ok {
					delete(lib.plAt, k)
				}
			}
			bump(lib.plRev)
		})
	}()
}

func sameList(x, y []music.Track) bool {
	return len(x) == len(y) && (len(x) == 0 || &x[0] == &y[0])
}

func (a *app) freshen() {
	lib := a.library
	if lib == nil || !lib.started {
		return
	}
	if time.Since(lib.mineAt) > listsFresh {
		a.loadMine(lib)
	}
	if r := a.route.Get(); r.src == lib.id && (r.page == pagePlaylist || r.page == pageLiked || r.page == pageLibrary) {
		a.load(r)
	}
}

func firstPlayable(tracks []music.Track) int {
	for i := range tracks {
		if !tracks[i].Unavailable {
			return i
		}
	}
	return 0
}

// sidebarItem is an entry of the sidebar.
type sidebarItem struct {
	icon  *ui.SVG
	label string
	route route
}

// builtinPages are the app's pages a source's sidebar can have, each with what
// it needs the source to do, and how it's called and looks by default.
var builtinPages = map[string]struct {
	page  pageKind
	needs string
	label string
	icon  func() *ui.SVG
}{
	"home":        {pageHome, "", "Home", func() *ui.SVG { return iconHome }},
	"liked":       {pageLiked, "liked", "Liked Songs", func() *ui.SVG { return iconHeart }},
	"savedAlbums": {pageSavedAlbums, "savedAlbums", "Saved Albums", func() *ui.SVG { return iconAlbum }},
	"stations":    {pageStations, "stations", "Radio", func() *ui.SVG { return iconRadio }},
	"shows":       {pageShows, "shows", "Podcasts", func() *ui.SVG { return iconPodcast }},
}

// sidebarItems is what the source's Navigation says the sidebar has, or else an
// entry for each of the app's pages it can do.
func (a *app) sidebarItems() []sidebarItem {
	var items []sidebarItem
	nav := a.src.Info().Navigation
	if len(nav) == 0 {
		for _, name := range []string{"home", "liked", "savedAlbums", "stations", "shows"} {
			nav = append(nav, music.NavItem{Builtin: name})
		}
	}
	for _, n := range nav {
		if n.Builtin == "" {
			if a.can("browse") {
				items = append(items, sidebarItem{navIcon(n.Icon), n.Title, route{page: pageBrowse, id: n.Page}})
			}
			continue
		}
		b, ok := builtinPages[n.Builtin]
		if !ok || b.needs != "" && !a.can(b.needs) {
			continue
		}
		item := sidebarItem{b.icon(), n.Title, route{page: b.page}}
		if item.label == "" {
			item.label = T(b.label)
		}
		if n.Icon != "" {
			item.icon = navIcon(n.Icon)
		}
		items = append(items, item)
	}
	return items
}

// builtinTitle is what the source calls one of the app's pages, or else what the
// app does.
func (a *app) builtinTitle(name string) string {
	for _, n := range a.src.Info().Navigation {
		if n.Builtin == name && n.Title != "" {
			return n.Title
		}
	}
	return T(builtinPages[name].label)
}

// sourceSwitcher chooses the active source in the top title bar once there is
// more than one source enabled.
func (a *app) sourceSwitcher() {
	hasMany := ui.NewMemo(func() bool {
		a.libsRev.Get()
		return len(a.libs) >= 2
	})
	ui.Show(hasMany, func() {
		p := a.pal
		const height = 24
		chosen := ui.NewSignal(a.library.id)
		open := ui.NewSignal(false)
		ui.Watch(a.libSig.Get, func(lib, _ *library) {
			if lib != nil {
				chosen.Set(lib.id)
			}
		})
		sel := ui.SelectBaseOpen(chosen, open)
		sel.Trigger.Key("source").Style(
			sty.Height(height), sty.Padding(0, 7, 0, 7), sty.Gap(4), sty.Radius(7), sty.Align(sty.Center),
			sty.MaxWidth(200),
			sty.Background(func() sty.Color {
				if open.Get() {
					return p.hover
				}
				return sty.Transparent
			}),
			sty.TextColor(func() sty.Color {
				if open.Get() {
					return p.text
				}
				return p.muted
			}),
			sty.Hover(sty.Background(p.hover), sty.TextColor(p.text)),
		).FocusRing(false).Label(T("Plugin")).Children(func() {
			ui.Text(func() string {
				if lib := a.libSig.Get(); lib != nil {
					return lib.name()
				}
				return ""
			}).Style(sty.FontSize(12.5), sty.FontWeight(600), sty.SingleLine(true), sty.Shrink(1), sty.MinWidth(0))
			ui.Icon(iconUpDown).Style(sty.Width(11), sty.Height(11), sty.TextColor(p.faint))
		})
		sel.Popup(func(panel ui.Element) {
			panel.Style(
				sty.Margin(6, 0, 0, 0), sty.Padding(5), sty.Gap(1), sty.MinWidth(180), sty.MaxWidth(sidebarWidth+60),
				sty.Radius(12), sty.Background(popColors.fill), sty.BorderWidth(0.5), sty.BorderColor(popColors.edge),
				sty.Shadow(sty.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -4, Color: sty.RGBA(0, 0, 0, 0.2)}),
			)
			ui.Dynamic(func() {
				a.libsRev.Get()
				for _, lib := range a.libs {
					lib := lib
					name := lib.name()
					sel.Item(lib.id).Label(name).Style(
						sty.Height(30), sty.Padding(0, 8, 0, 8), sty.Gap(8), sty.Radius(7), sty.Align(sty.Center),
						sty.Focused(sty.Background(p.press)),
					).Children(func() {
						ui.Icon(iconCheck).Style(
							sty.Width(14), sty.Height(14), sty.TextColor(p.text), sty.NoShrink(true),
							ui.LiveOpacity(func() float32 {
								if a.libSig.Get() == lib {
									return 1
								}
								return 0
							}),
						)
						ui.Text(name).Style(sty.FontSize(13), sty.TextColor(p.text), sty.SingleLine(true), sty.Shrink(1), sty.MinWidth(0))
					})
				}
			})
		})
		sel.Trigger.OnChange(func() {
			a.switchSource(chosen.Peek())
		})
	})
}

func (a *app) watchPlaybackClock() {
	c := ui.Current()
	ui.Watch(func() bool {
		return a.ps.playing.Get() && a.ps.ready.Get()
	}, func(live, _ bool) {
		if !live {
			return
		}
		var cancel func()
		var schedule func()
		schedule = func() {
			pos := a.pl.Position()
			a.ps.pos.Set(pos)
			if !a.pl.Playing() || !a.pl.Ready() {
				return
			}
			d := time.Second - pos%time.Second + 10*time.Millisecond
			cancel = c.After(d, schedule)
		}
		pos := a.pl.Position()
		cancel = c.After(time.Second-pos%time.Second+10*time.Millisecond, schedule)
		ui.OnCleanup(func() {
			if cancel != nil {
				cancel()
			}
		})
	})
}

func (a *app) view() {
	c := ui.Current()
	c.SetThemes(appThemes())
	a.pal = appPalette
	ui.DynamicOn(func() struct {
		language string
		caps     int
	} {
		a.settingsRev.Get()
		return struct {
			language string
			caps     int
		}{i18n.Language(), a.structureRev.Get()}
	}, func(_ struct {
		language string
		caps     int
	}) {
		a.viewBody()
	})
}
