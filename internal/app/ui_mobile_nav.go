//go:build android || mytide_mobile

package app

import (
	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"time"
	// The drawer's body is supplied by the selected source; only app utilities
	// (search, source switcher, account, plugins, settings) stay in the shell.
)

func (a *app) mobileNavigation() {
	c := ui.Current()
	progress := a.mobileOverlayProgress(&a.mobile.navMotion, a.mobileNav.Get)
	p := a.pal
	width := func() float32 { return min(c.Size().Get().Width*.84, 344) }
	drag := ui.NewSignal(float32(0))
	// navCorner is the panel's rounded-corner radius. The scrim reaches this
	// far under the panel so the corners are dimmed too.
	const navCorner = float32(18)
	ui.Show(func() bool { return a.mobileNav.Get() || progress.Get() > 0 }, func() {
		start := time.Now()
		defer func() { probeStep("navShow", start) }()
		a.mobileOverlayFollow(&a.mobile.navMotion, progress, a.mobileNav.Get)
		ui.Overlay(func() {
			ui.Shortcut(0, ui.KeyEscape, a.mobileBack)
			ui.Shortcut(0, ui.KeyBack, a.mobileBack)
			backdrop := ui.Box().Key("mobile-nav-overlay").Style(sty.Position(sty.Absolute), sty.Top(0), sty.Bottom(0), sty.Left(0), sty.Right(0),
				sty.Background(sty.Transparent)).Modal().OnClick(func() { a.mobileNav.Set(false) })
			backdrop.Children(func() {
				// The persistent status strip draws its own tint above the safe area.
				// The scrim stops just past the panel's rounded corner: the
				// panel is opaque and covers the overlap, but its corners do
				// not, so ending the scrim at the panel's straight edge left
				// the main page showing through each rounded corner.
				ui.Box().Style(sty.Position(sty.Absolute), sty.Top(func() float32 { return c.SafeArea().Get().Top }), sty.Bottom(0), sty.Right(0),
					sty.Left(func() float32 {
						v := width()*progress.Get() + drag.Get() - navCorner
						if v < 0 {
							v = 0
						}
						return v
					}),
					sty.Background(scrim)).PassThrough(true)
				panel := ui.Column().Key("mobile-nav-panel").Style(sty.Position(sty.Absolute), sty.Top(func() float32 { return c.SafeArea().Get().Top }), sty.Bottom(0), sty.Left(0), sty.Width(width),
					sty.Padding(10, 12, 4, 12), sty.PaddingBottom(func() float32 { return c.SafeArea().Get().Bottom + 4 }), sty.Background(p.sidebar), sty.TextColor(p.text), sty.Radius(0, navCorner, navCorner, 0),
					ui.LivePose(func() sty.Transform { return sty.Transform{X: -width()*(1-progress.Get()) + drag.Get()} })).OnClick(func() {})
				panel.Draggable(nil, ui.DraggableOptions{Axis: sty.Horizontal, Bounds: &ui.Rect{}, Rigid: true})
				var start float32
				held := false
				panel.OnPointer(func(ev ui.PointerEvent) {
					switch ev.Kind {
					case ui.PointerPress:
						if ev.Button == 0 {
							held = true
							start = ev.Window.X
						}
					case ui.PointerMove:
						if held {
							a.mobileDX = ev.Window.X - start
							drag.Set(min(float32(0), a.mobileDX))
						}
					case ui.PointerRelease, ui.PointerCancel:
						if held {
							held = false
							if ev.Kind == ui.PointerRelease && a.mobileDX < -56 {
								a.mobileNav.Set(false)
							}
							a.mobileDX = 0
							drag.Set(0)
						}
					}
				})
				panel.Children(func() {
					ui.DynamicOn(func() struct {
						lib           *library
						account, mine int
					} {
						lib := a.libSig.Get()
						if lib == nil {
							lib = a.library
						}
						return struct {
							lib           *library
							account, mine int
						}{lib, lib.accountRev.Get(), lib.mineRev.Get()}
					}, func(_ struct {
						lib           *library
						account, mine int
					}) {
						a.mobileNavigationBody()
					})
				})
			})
		})
	})
}

func (a *app) mobileNavigationBody() {
	p := a.pal

	ui.Row().Style(sty.Height(48), sty.Padding(0, 8, 0, 8), sty.Gap(12), sty.Align(sty.Center)).Children(func() {
		tideLogo(36)
		ui.Column().Style(sty.Grow(1), sty.MinWidth(0), sty.Gap(3)).Children(func() {
			ui.Text("MYTide").Style(sty.FontSize(19), sty.FontWeight(800))
			ui.Text(T("Let music become your tide")).Style(sty.FontSize(11), sty.TextColor(p.faint), sty.SingleLine(true))
		})
		c := ui.Current()
		iconButtonDyn(func() *ui.SVG {
			if c.Theme().Dark {
				return iconSun
			}
			return iconMoon
		}, 20, func() sty.Color { return p.muted }, func() string { return T("Switch Theme") }).Style(sty.Width(40), sty.Height(40)).OnClick(func() {
			a.toggleAppearance()
		})
	})
	if a.can("search") {
		search := ui.ButtonBase().Key("mobile-search-entry").Style(sty.Height(46), sty.NoShrink(true), sty.Margin(16, 0, 12, 0), sty.Radius(23), sty.Background(p.card2), sty.Padding(0, 16, 0, 16), sty.Gap(12), sty.Align(sty.Center)).Label(T("Search"))
		search.Children(func() {
			ui.Icon(iconSearch).Style(sty.Width(18), sty.Height(18), sty.TextColor(p.faint))
			ui.Text(T("Search songs, albums, artists")).Style(sty.FontSize(14), sty.TextColor(p.faint))
		})
		search.OnClick(func() {
			a.open(route{page: pageSearch})
			a.history = nil
		})
	}
	ui.ScrollView().Style(sty.Grow(1), sty.MinHeight(0)).Children(func() {
		ui.Column().Children(func() {
			for _, entry := range a.sidebarItems() {
				a.mobileNavItem(entry.icon, entry.label).OnClick(func() {
					a.open(entry.route)
					a.history = nil
				})
			}
			if len(a.mine) > 0 || len(a.saved) > 0 || a.can("createPlaylist") {
				ui.Text(T("Playlists")).Style(sty.FontSize(11.5), sty.FontWeight(700), sty.TextColor(p.faint), sty.Padding(20, 12, 6, 12))
				a.mobileNavItem(iconPlaylist, T("My Playlists")).OnClick(func() {
					a.mobile.listTab.Set(0)
					a.mobile.addSong = nil
					a.mobileOpen("playlists")
				})
				a.mobileNavItem(iconAlbum, T("Saved Playlists")).OnClick(func() {
					a.mobile.listTab.Set(1)
					a.mobile.addSong = nil
					a.mobileOpen("playlists")
				})
			}
		})
	})
	a.mobileAccount()
}
func (a *app) mobileNavItem(icon *ui.SVG, label string) ui.Element {
	p := a.pal
	b := ui.ButtonBase().Style(sty.Height(46), sty.NoShrink(true), sty.Padding(0, 12, 0, 12), sty.Radius(14), sty.Gap(14), sty.Align(sty.Center)).Label(label)
	b.Style(sty.Pressed(sty.Background(p.press)))
	b.Children(func() {
		ui.Icon(icon).Style(sty.Width(20), sty.Height(20), sty.TextColor(p.muted))
		ui.Text(label).Style(sty.FontSize(15), sty.FontWeight(600), sty.TextColor(p.text), sty.SingleLine(true), sty.Grow(1), sty.MinWidth(0))
	})
	return b
}

// Keep source switching visible beside the compact Windows-style account strip.
func (a *app) mobileAccount() {
	p, lib := a.pal, a.library
	ui.Column().Key("mobile-account-area").Style(sty.NoShrink(true), sty.Margin(8, 0, 0, 0), sty.Gap(4)).Children(func() {
		source := ui.ButtonBase().Key("mobile-source").Style(sty.Height(32), sty.Padding(0, 12, 0, 12), sty.Gap(8), sty.Align(sty.Center)).Label(T("Music Source"))
		source.Children(func() {
			ui.Text(lib.name()).Style(sty.FontSize(12), sty.TextColor(p.muted), sty.Grow(1), sty.MinWidth(0), sty.SingleLine(true))
			ui.Icon(iconUpDown).Style(sty.Width(16), sty.Height(16), sty.NoShrink(true), sty.TextColor(p.faint))
		})
		source.OnClick(func() {
			a.mobileOpen("sources")
		})
		ui.Row().Key("mobile-account").Style(sty.Height(46), sty.Radius(14), sty.Background(p.card), sty.Padding(3, 6), sty.Gap(4), sty.Align(sty.Center)).Children(func() {
			iconButton(iconMenu, 17, p.muted, T("App Menu")).Style(sty.Width(36), sty.Height(40), sty.NoShrink(true)).OnClick(func() {
				a.mobileOpen("manage")
			})
			if lib.accountUnknown() {
				a.pageShimmer().text(13, 1.3).Style(sty.Grow(1))
				return
			}
			if acc := lib.account; acc != nil {
				b := ui.ButtonBase().Key("mobile-account-profile").Style(sty.Height(40), sty.Grow(1), sty.MinWidth(0), sty.Gap(8), sty.Align(sty.Center)).Label(acc.Name)
				b.Children(func() {
					a.avatar(acc.ImageURL, 26, p.card2)
					ui.Text(acc.Name).Style(sty.FontSize(13.5), sty.FontWeight(sty.Bold), sty.SingleLine(true), sty.Grow(1), sty.MinWidth(0))
				})
				b.OnClick(func() {
					if acc.Page != "" {
						a.mobileNav.Set(false)
						a.openMyPage(lib)
					}
				})
				if lib.can("signOut") {
					c := ui.Current()
					red := func() sty.Color {
						if c.Theme().Dark {
							return sty.Hex("#ff6b6b")
						}
						return sty.Hex("#d93838")
					}
					exit := ui.ButtonBase().Key("mobile-sign-out").Style(sty.Width(40), sty.Height(40), sty.NoShrink(true), sty.Align(sty.Center), sty.Justify(sty.Center)).Label(T("Sign Out"))
					exit.Children(func() {
						ui.Box().Style(sty.Width(32), sty.Height(32), sty.Radius(16), sty.Background(func() sty.Color { return red().Alpha(.1) }), sty.Align(sty.Center), sty.Justify(sty.Center)).Children(func() {
							ui.Icon(iconSignOut).Style(sty.Width(17), sty.Height(17), sty.TextColor(red))
						})
					})
					exit.OnClick(func() {
						a.mobileNav.Set(false)
						a.requestSignOut(lib)
					})
				}
			} else {
				label := "MYTide"
				if lib.can("signIn") {
					label = Tf("Sign in to %s", lib.name())
				}
				b := ui.ButtonBase().Key("mobile-sign-in").Style(sty.Height(40), sty.Grow(1), sty.MinWidth(0), sty.Gap(8), sty.Align(sty.Center)).Label(label)
				b.Children(func() {
					ui.Icon(iconUser).Style(sty.Width(22), sty.Height(22), sty.NoShrink(true), sty.TextColor(p.muted))
					ui.Text(label).Style(sty.FontSize(13), sty.SingleLine(true), sty.Grow(1), sty.MinWidth(0))
				})
				b.OnClick(func() {
					if lib.can("signIn") {
						a.mobileNav.Set(false)
						a.promptSignIn(lib)
					}
				})
			}
		})
	})
}
