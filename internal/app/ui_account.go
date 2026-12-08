package app

import (
	"fmt"

	"time"

	"github.com/egoist/mygo"
	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
	"rsc.io/qr"
)

// mygoOpenFolders asks for folders of music with the native dialog.
func mygoOpenFolders(a *app) ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:             T("Add a Music Folder"),
		ButtonLabel:       T("Add"),
		Directory:         true,
		Multiple:          true,
		CreateDirectories: false,
	})
}

// signInDialog is signing in to a source. The source does it its own way, in
// the listener's browser or wherever, which can take minutes.
type signInDialog struct {
	open    *ui.Signal[bool]
	rev     *ui.Signal[int]
	lib     *library
	waiting bool
	gen     int // counts the ones started, to tell the last
	err     string
	prompt  music.SignInPrompt // what the source wants shown
	qr      *qr.Code           // prompt's QR, encoded

	// settled is true once waiting has lasted signInSettle, or the source sent
	// a prompt/QR: a sign-in that answers at once would otherwise flash its wait.
	settled bool
	last    string
}

const signInSettle = 250 * time.Millisecond

// loadAccount asks a source who is signed in.
func (a *app) loadAccount(lib *library) {
	if !lib.can("account") || lib.accountBusy {
		return
	}
	lib.accountBusy = true
	epoch := lib.accountEpoch
	bump(lib.accountRev)
	go func() {
		acc, err := lib.src.Account()
		a.post(func() {
			lib.accountBusy = false
			if epoch != lib.accountEpoch {
				return
			}
			first := !lib.accountAsked
			lib.accountAsked = true
			if err != nil {
				a.problem(lib, err, T("Couldn't reach this plugin"))
				bump(lib.accountRev)
				return
			}
			was := lib.account
			lib.account = acc
			bump(lib.accountRev)
			switch {
			case first && was == nil && acc != nil && lib.homeErr == "" && !lib.needsSignIn:
				// What it listed as it started was already this listener's, and
				// loading it again could only move it. But hearts asked about
				// before they were known are dropped as someone else'sty.
				lib.liked = nil
				bump(lib.likedRev)
			case (was == nil) != (acc == nil):
				a.afterAccount(lib)
			}
		})
	}()
}

// afterAccount loads anew what's personal to who listens to a source.
func (a *app) afterAccount(lib *library) {
	lib.accountAsked = true
	lib.forget()
	lib.needsSignIn, lib.askedSignIn = false, false
	bump(lib.accountRev)
	a.loadMine(lib)
	a.loadHome(lib)
	if r := a.route.Peek(); r.src == lib.id {
		a.reload(r)
	}
}

// promptSignIn asks the listener to sign in to a source, showing the window it
// asks in. A source that has no accounts has nothing to ask.
func (a *app) promptSignIn(lib *library) {
	if !lib.can("signIn") {
		a.toast.Set(Tf("%s isn't available right now", lib.name()))
		return
	}
	a.showMain()
	d := &a.signIn
	d.lib = lib
	d.waiting = false
	d.gen++
	d.err = ""
	d.prompt = music.SignInPrompt{}
	d.qr = nil
	d.settled = false
	d.last = ""
	d.open.Set(true)
	bump(d.rev)
}

// startSignIn signs in to the source asked about, off the main thread: it
// waits for the listener at the source. A sign-in that ends after they closed
// the dialog still counts.
func (a *app) startSignIn() {
	d := &a.signIn
	lib := d.lib
	if lib == nil || d.waiting {
		return
	}
	d.waiting, d.err, d.last = true, "", d.err
	lib.accountEpoch++
	d.prompt, d.qr = music.SignInPrompt{}, nil
	d.settled = false
	bump(d.rev)
	gen := d.gen
	if a.signInOver != nil {
		a.signInOver.Store(a.win)
	}
	if p, ok := lib.src.(music.Prompter); ok {
		p.OnSignInPrompt(func(prompt music.SignInPrompt) {
			a.post(func() {
				if a.signIn.gen == gen {
					a.signInPrompted(prompt)
				}
			})
		})
	}
	go func() {
		acc, err := lib.src.SignIn()
		a.post(func() {
			current := a.signIn.gen == gen
			if current {
				a.signIn.waiting = false
			}
			if err != nil {
				log := err.Error()
				if current {
					a.signIn.err = log
					bump(a.signIn.rev)
				}
				return
			}
			if current {
				a.signIn.open.Set(false)
				bump(a.signIn.rev)
			}
			lib.account = acc
			a.afterAccount(lib)
			a.scheduleWebDAV()
			// Signed in to another source from the settings: that's the one they're
			// after. One finishing after they closed the dialog doesn't move them.
			if current && a.library != lib {
				a.switchSource(lib.id)
			}
		})
	}()
}

// signInPrompted shows what the source wants shown. A QR that can't be encoded
// leaves its text, which should say how else to go on.
func (a *app) signInPrompted(prompt music.SignInPrompt) {
	d := &a.signIn
	d.prompt, d.qr = prompt, nil
	if prompt.QR != "" {
		code, err := qr.Encode(prompt.QR, qr.M)
		if err != nil {
			d.err = err.Error()
			bump(d.rev)
			return
		}
		d.qr = code
	}
	bump(d.rev)
}

// signOut signs out of a source.
func (a *app) signOut(lib *library) {
	lib.accountEpoch++
	lib.account = nil
	a.afterAccount(lib)
	go func() {
		if err := lib.src.SignOut(); err != nil {
			a.post(func() { a.actionFailed(lib, err, T("Couldn't sign out")) })
		} else {
			a.post(a.scheduleWebDAV)
		}
	}()
}

var dialogAnim = ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true, Pose: true, Opacity: true})

// signInDialog says which source the listener signs in to, while it waits for
// them there.
func (a *app) signInDialog(p palette) {
	c := ui.Current()
	d := &a.signIn
	ui.DialogBase(d.open, func(backdrop, panel ui.Element) {
		backdrop.Style(sty.Background(sty.RGBA(0, 0, 0, 0.35)))
		panel.Key("sign-in").Style(
			sty.Width(360), sty.Padding(24), sty.Radius(18), sty.Gap(10),
			sty.Background(p.bg), sty.BorderWidth(1), sty.BorderColor(p.hairline),
			sty.Shadow(sty.BoxShadow{X: 0, Y: 24, Blur: 0, Spread: -12, Color: sty.RGBA(0, 0, 0, 0.4)}),
			dialogAnim,
			sty.Enter(sty.Opacity(0), sty.Scale(0.94)),
			sty.Exit(sty.Opacity(0), sty.Scale(0.96)),
		)
		// Wait signInSettle before showing the waiting text when no prompt/QR arrived yet.
		ui.Watch(func() bool {
			d.rev.Get()
			return d.waiting && !d.settled && d.prompt.Text == "" && d.qr == nil
		}, func(pending, _ bool) {
			if !pending {
				return
			}
			cancel := c.After(signInSettle, func() {
				if d.waiting && !d.settled {
					d.settled = true
					bump(d.rev)
				}
			})
			ui.OnCleanup(cancel)
		})

		waitingMemo := ui.NewMemo(func() bool {
			d.rev.Get()
			waiting := d.waiting
			if waiting && d.prompt.Text == "" && d.qr == nil && !d.settled {
				waiting = false
			}
			return waiting
		})
		ui.Text(func() string {
			d.rev.Get()
			name := ""
			if d.lib != nil {
				name = d.lib.name()
			}
			return Tf("Sign in to %s", name)
		}).Style(sty.FontSize(17), sty.FontWeight(700))
		ui.Text(func() string {
			d.rev.Get()
			waiting := waitingMemo.Get()
			text := T("You'll finish signing in with the plugin, on a page it opens.")
			switch {
			case d.err != "":
				text = d.err
			case waiting && d.prompt.Text != "":
				text = d.prompt.Text
			case waiting && d.lib != nil && a.signInPages[d.lib.id] != nil:
				text = T("Continue in the window that opened.")
			case waiting:
				text = T("Waiting for you to finish signing in…")
			case d.last != "":
				text = d.last
			}
			return text
		}).Style(sty.FontSize(13), sty.TextColor(p.muted), sty.LineHeight(1.45))
		ui.Show(func() bool {
			d.rev.Get()
			return d.qr != nil && waitingMemo.Get() && d.err == ""
		}, func() {
			// On white whatever the appearance, for cameras to read it.
			ui.Row().Style(sty.Justify(sty.Center), sty.Margin(6, 0, 2, 0)).Children(func() {
				qrBox := ui.Box().Style(sty.Width(208), sty.Height(208), sty.Radius(12), sty.Background(sty.Hex("#ffffff"))).
					Draw(func(pt *ui.Painter, r ui.Rect) {
						if code := d.qr; code != nil {
							drawQR(pt, r, code, 14)
						}
					})
				ui.Effect(func() {
					d.rev.Get()
					qrBox.Repaint()
				})
			})
		})
		ui.Row().Style(sty.Gap(10), sty.Justify(sty.End), sty.Margin(8, 0, 0, 0)).Children(func() {
			pillButton(nil, T("Cancel"), p.subtle, p.text).Key("cancel").OnClick(func() {
				d.open.Set(false)
				// Its page goes too. Put away otherwise, the dialog leaves it to
				// finish signing in on.
				if d.lib != nil {
					a.closeSignInPage(d.lib.id)
				}
			})
			ui.Show(func() bool { return !waitingMemo.Get() }, func() {
				pillButton(nil, T("Sign In"), p.accent, p.onAccent).Key("sign-in").OnClick(func() {
					a.startSignIn()
				})
			})
		})
	})
}

// drawQR draws a QR code in r, as crisp squares inside a quiet zone of pad.
func drawQR(p *ui.Painter, r ui.Rect, code *qr.Code, pad float32) {
	n := code.Size
	cell := (min(r.W, r.H) - 2*pad) / float32(n)
	x0 := r.X + (r.W-cell*float32(n))/2
	y0 := r.Y + (r.H-cell*float32(n))/2
	ink := sty.Hex("#141416")
	for y := range n {
		for x := range n {
			if code.Black(x, y) {
				// A hair larger, so neighbors join without seams.
				p.Fill(ui.Rect{X: x0 + float32(x)*cell, Y: y0 + float32(y)*cell, W: cell + 0.3, H: cell + 0.3}, ink, 0)
			}
		}
	}
}

// openMyPage opens the listener's own page at lib, loaded anew each time: they
// follow and save on other pages, and it keeps up. What it had shows meanwhile.
func (a *app) openMyPage(lib *library) {
	r := route{page: pageBrowse, id: lib.account.Page, src: lib.id}
	a.open(r)
	a.loadBrowse(lib, r.id, true)
}

// menuItem is an item of a dropdown: an icon, its label, and the shortcut
// that does the same, if any.
func (a *app) menuItem(icon *ui.SVG, label, shortcut string) ui.Element {
	p := a.pal
	b := ui.ButtonBase().Key(label).Role(ui.RoleMenuItem).Label(label).Style(
		sty.Height(30), sty.Padding(0, 8, 0, 8), sty.Gap(9), sty.Radius(7),
		sty.Align(sty.Center), sty.Justify(sty.Start),
		sty.Hover(sty.Background(p.press)),
		sty.FocusVisible(sty.Background(p.press)),
	).FocusRing(false)
	b.Children(func() {
		ui.Icon(icon).Style(sty.Width(15), sty.Height(15), sty.TextColor(p.muted))
		ui.Text(label).Style(sty.FontSize(13.5), sty.FontWeight(500), sty.Grow(1))
		if shortcut != "" {
			ui.Text(shortcut).Style(sty.FontSize(12), sty.TextColor(p.faint))
		}
	})
	return b
}

// avatar shows a listener's picture, round, over empty while it loads.
func (a *app) avatar(url string, size float32, empty sty.Color) {
	box := ui.Box().Style(sty.Width(size), sty.Height(size), sty.Radius(size/2), sty.NoShrink(true))
	key := sized(url, int(size*3))
	if url == "" {
		box.Style(sty.Background(empty))
		return
	}
	if art := a.art.get(key, false); art != nil {
		if art.bmp != nil {
			box.Children(func() { artImage(art.bmp, size/2) })
			return
		}
		box.Style(sty.Background(empty))
		return
	}
	bmp := ui.NewMemo(func() *ui.Bitmap { return bitmap(a.art.watch(key, false)) })
	in := ui.AnimateTo(func() float32 {
		if bmp.Get() != nil {
			return 1
		}
		return 0
	}, artFade)
	box.Style(sty.Background(func() sty.Color {
		if in.Get() < 1 {
			return empty
		}
		return sty.Transparent
	})).Children(func() {
		ui.Show(func() bool { return bmp.Get() != nil }, func() {
			ui.Image(func() ui.ImageSource { return bmp.Get() }).Fit(ui.Cover).Style(
				sty.Position(sty.Absolute), sty.Top(0), sty.Left(0), sty.Right(0), sty.Bottom(0),
				sty.Radius(size/2),
				ui.LiveOpacity(in),
			)
		})
	})
}

// myPlaylists lists the listener's playlists under a header that opens
// and closes them: those they made, if mine, with a button to make one
// and a menu to rename them, or else with a menu to unsave them.
func (a *app) myPlaylists(title string, mine bool, collapsed *ui.Signal[bool]) {
	p := a.pal
	type sectionKey struct {
		lib       *library
		mineRev   int
		canCreate bool
		hasMenu   bool
	}
	sk := ui.NewMemo(func() sectionKey {
		a.libsRev.Get()
		lib := a.libSig.Get()
		if lib == nil {
			return sectionKey{}
		}
		hasMenu := lib.can("savePlaylist")
		if mine {
			hasMenu = lib.can("renamePlaylist") || lib.can("deletePlaylist")
		}
		return sectionKey{
			lib:       lib,
			mineRev:   lib.mineRev.Get(),
			canCreate: mine && lib.can("createPlaylist"),
			hasMenu:   hasMenu,
		}
	})
	ui.DynamicOn(sk.Get, func(k sectionKey) {
		lib := k.lib
		if lib == nil {
			return
		}
		lists := lib.saved
		if mine {
			lists = lib.mine
		}
		canCreate := k.canCreate
		if len(lists) == 0 && !canCreate {
			return
		}
		ui.Row().Key(fmt.Sprint("lists-", mine)).Style(sty.Align(sty.Center), sty.Margin(18, 4, 6, 6)).Children(func() {
			b := ui.ButtonBase().Key("toggle").Style(
				sty.Grow(1), sty.Height(26), sty.Padding(0, 4, 0, 4), sty.Gap(6),
				sty.Radius(6), sty.Align(sty.Center), sty.Justify(sty.Start),
				sty.Hover(sty.Background(p.hover)),
			).Role(ui.RoleDisclosure).Label(title).Expanded(func() bool { return !collapsed.Get() })
			b.OnClick(func() {
				collapsed.Set(!collapsed.Peek())
			})
			b.Children(func() {
				ui.Text(title).Style(sty.FontSize(11.5), sty.FontWeight(600), sty.TextColor(p.faint), sty.Grow(1))
				ui.Icon(func() *ui.SVG {
					if collapsed.Get() {
						return iconForward
					}
					return iconDown
				}).Style(sty.Width(12), sty.Height(12), sty.TextColor(p.faint))
			})
			if canCreate {
				iconButton(iconPlus, 13, p.faint, T("New Playlist")).Key("new-playlist").Style(sty.Width(26), sty.Height(26), sty.Radius(6)).OnClick(func() {
					a.newPlaylist(nil)
				})
			}
		})
		ui.Show(func() bool { return !collapsed.Get() }, func() {
			for i := range lists {
				pl := lists[i]
				plCopy := pl
				selected := ui.NewMemo(func() bool {
					r := a.route.Get()
					return r.page == pagePlaylist && r.id == plCopy.ID && !a.nowPlaying.Get()
				})
				b := ui.ButtonBase().Key(plCopy.ID).Style(
					sty.Height(34), sty.Padding(0, 8, 0, 8), sty.Gap(10), sty.Radius(8),
					sty.Align(sty.Center), sty.Justify(sty.Start),
					sty.Background(func() sty.Color {
						if selected.Get() {
							return p.press
						}
						return sty.Transparent
					}),
					sty.Hover(sty.Background(p.hover)),
				).FocusRing(false).Label(plCopy.Name)
				b.Children(func() {
					a.cover(plCopy.ImageURL, 80, 22, 5)
					ui.Text(plCopy.Name).Style(sty.FontSize(13), sty.SingleLine(true), sty.Shrink(1), sty.MinWidth(0))
				})
				switch {
				case mine && plCopy.Fixed:
				case mine && (lib.can("renamePlaylist") || lib.can("deletePlaylist")):
					b.ContextMenu(func(m *ui.Menu) { a.playlistMenu(m, &plCopy) })
				case !mine && lib.can("savePlaylist"):
					b.ContextMenu(func(m *ui.Menu) {
						m.Item(T("Remove from Saved")).OnClick(func() {
							a.toggleSaved(plCopy)
						})
					})
				}
				b.OnClick(func() {
					a.open(route{page: pagePlaylist, id: plCopy.ID})
				})
			}
		})
	})
}

// playlistMenu has what can be done with a playlist of the listener's, as far
// as the source can.
func (a *app) playlistMenu(m *ui.Menu, pl *music.Playlist) {
	if a.can("renamePlaylist") {
		m.Item(T("Rename…")).OnClick(func() {
			a.startRename(pl)
		})
	}
	if a.can("deletePlaylist") {
		if a.can("renamePlaylist") {
			m.Separator()
		}
		m.Item(T("Delete Playlist…")).OnClick(func() {
			a.confirmDelete(pl)
		})
	}
}
