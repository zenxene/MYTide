package app

import (
	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
	"time"
)

// suggestDelay is how long typing pauses before suggestions are asked for.
const suggestDelay = 220 * time.Millisecond

// suggestState is what a search may be after, as its query is typed.
type suggestState struct {
	rev     *ui.Signal[int]
	query   string   // what they are for
	items   []string // what the source says it may be after
	loading bool
	failed  bool
	timer   *time.Timer // waiting for typing to pause
}

// suggest asks the source for suggestions for q, once typing pauses, if it has
// any to give.
func (a *app) suggest(q string) {
	s := &a.suggestions
	if q == s.query {
		return
	}
	a.dismissSuggestions()
	s.query = q
	lib := a.library
	if !lib.can("suggest") {
		return
	}
	s.loading = true
	bump(s.rev)
	s.timer = time.AfterFunc(suggestDelay, func() {
		items, err := lib.src.Suggest(q)
		a.post(func() {
			// Typed on, or searched since.
			if q != s.query {
				return
			}
			s.timer, s.loading, s.failed = nil, false, err != nil
			s.items = items[:min(len(items), 10)]
			bump(s.rev)
		})
	})
}

func (a *app) dismissSuggestions() {
	s := &a.suggestions
	if s.timer != nil {
		s.timer.Stop()
	}
	rev := s.rev
	*s = suggestState{rev: rev}
	bump(rev)
}

// searchField is the centered pill search box in the top title bar, matching
// React's Desktop.tsx SearchBox: translucent card at rest, lifted card on
// focus, Ctrl+K hint when empty, and a floating rounded suggestion popover.
func (a *app) searchField() {
	p := a.pal
	focused := ui.NewSignal(false)

	field := ui.Row().Style(
		sty.Height(32), sty.Radius(9), sty.Align(sty.Stretch),
		sty.Dynamic(func() sty.Attr {
			if focused.Get() {
				return sty.Of(
					sty.Background(p.bg),
					sty.Shadow(sty.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: p.accent.Alpha(0.25)}),
					sty.BorderWidth(1), sty.BorderColor(p.accent.Alpha(0.6)),
				)
			}
			return sty.Of(
				sty.Background(p.hover),
				sty.BorderWidth(1), sty.BorderColor(p.hairline),
			)
		}),
	)
	if mobileShell {
		field.Style(sty.MarginBottom(14))
	}
	field.Children(func() {
		clearable := ui.NewMemo(func() bool {
			lib := a.libSig.Get()
			if lib != nil {
				lib.pageRev.Get()
			}
			return a.query.Get() != "" || (lib != nil && lib.searched.query != "" && lib.searched.src == lib.id)
		})

		cb := ui.ComboboxBase(a.query)
		mobileSearchInput(cb.Input)
		cb.Input.Placeholder(T("Search")).OnSubmit(func() {
			if q := strings.TrimSpace(a.query.Peek()); q != "" {
				cb.SetOpen(false)
				a.search(q)
			}
		}).Key("search").Ref(&a.searchBox).Label(T("Search")).OnFocus(func(in bool) {
			focused.Set(in)
		}).Style(
			sty.Grow(1), sty.MinWidth(0), sty.PaddingStart(31), sty.FontSize(13),
			sty.Dynamic(func() sty.Attr {
				if clearable.Get() {
					return sty.PaddingEnd(28)
				}
				return sty.PaddingEnd(10)
			}),
		)

		ui.Icon(iconSearch).Style(sty.Width(14), sty.Height(14), sty.TextColor(p.muted), sty.Position(sty.Absolute), sty.Left(10), sty.Top(8)).IgnoreInput(true)

		ui.Show(clearable, func() {
			x := ui.ButtonBase().Key("clear-search").Style(
				sty.Width(22), sty.Height(22),
				sty.Align(sty.Center), sty.Justify(sty.Center),
				sty.Position(sty.Absolute), sty.Right(4), sty.Top(4),
			).KeepFocus().FocusRing(false).Label(T("Clear Search"))
			x.Children(func() {
				ui.Box().Style(
					sty.Width(14), sty.Height(14), sty.Radius(7),
					sty.Align(sty.Center), sty.Justify(sty.Center),
					sty.Background(p.faint),
					sty.Hover(sty.Background(p.muted)),
				).Children(func() {
					ui.Icon(iconX).Style(sty.Width(8), sty.Height(8), sty.TextColor(p.bg))
				})
			})
			x.OnClick(func() {
				cb.SetOpen(false)
				if mobileShell {
					x.Focus() // Release the text editor and Android's editing toolbar.
				}
				a.clearSearch()
			})
		})

		// Ask for suggestions while focused and open with a non-empty query;
		// close the empty popup when there is no history.
		ui.Watch(func() string {
			a.settingsRev.Get()
			q := strings.TrimSpace(a.query.Get())
			open := cb.Open()
			foc := focused.Get()
			if !open {
				return "\x00closed"
			}
			if q == "" && len(a.settings.SearchHistory) == 0 {
				return "\x00empty"
			}
			if foc && q != "" {
				return q
			}
			return "\x00idle"
		}, func(state, _ string) {
			switch state {
			case "\x00empty":
				cb.SetOpen(false)
				if a.suggestions.query != "" {
					a.dismissSuggestions()
				}
			case "\x00closed", "\x00idle":
				if a.suggestions.query != "" {
					a.dismissSuggestions()
				}
			default:
				a.suggest(state)
			}
		})

		// It drops down as NSSearchField's menu does, in the colors of the
		// sidebar's other dropdowns: a header, the options, and clearing
		// the searches before last.
		cb.Popup(func(panel ui.Element) {
			panel.Style(
				sty.Padding(5), sty.Gap(1), sty.MaxWidth(sidebarWidth+60),
				sty.Radius(12), sty.Background(popColors.fill),
				sty.BorderWidth(0.5), sty.BorderColor(popColors.edge),
				sty.Shadow(sty.BoxShadow{X: 0, Y: 8, Blur: 0, Spread: -4, Color: sty.RGBA(0, 0, 0, 0.2)}),
				sty.Dynamic(func() sty.Attr {
					if w := field.Bounds().W; w > 0 {
						return sty.MinWidth(w)
					}
					return sty.Attr{}
				}),
			)
			header := func(label string) {
				ui.Text(label).Style(sty.FontSize(11), sty.FontWeight(600), sty.TextColor(p.faint), sty.SingleLine(true), sty.Padding(4, 8, 2, 8))
			}
			option := func(value, label string, weight int, onChoose func()) {
				row := cb.Item(value).Style(
					sty.Height(26), sty.Padding(0, 8, 0, 8), sty.Radius(6), sty.Align(sty.Center),
					sty.Checked(sty.Background(p.press)),
				).Label(label)
				row.Children(func() {
					ui.Text(label).Style(sty.FontSize(13.5), sty.FontWeight(sty.Weight(weight)), sty.TextColor(p.text), sty.SingleLine(true), sty.Grow(1), sty.Shrink(1), sty.MinWidth(0))
				})
				row.OnClick(onChoose)
			}
			ui.Dynamic(func() {
				q := strings.TrimSpace(a.query.Get())
				a.settingsRev.Get()
				a.suggestions.rev.Get()
				if q == "" {
					panel.Label(T("Recent Searches"))
					if len(a.settings.SearchHistory) == 0 {
						return
					}
					header(T("Recent Searches"))
					for _, h := range a.settings.SearchHistory {
						h := h
						option(h, h, 400, func() { a.search(h) })
					}
					ui.Box().Style(sty.Height(0.5), sty.Margin(4, 8), sty.Background(popColors.edge))
					option("", T("Clear Recent Searches"), 400, func() { a.clearSearchHistory() })
					return
				}
				panel.Label(T("Suggestions"))
				// The query first, which Enter searches as typed.
				option(q, Tf("Search for “%s”", q), 500, func() { a.search(q) })
				s := &a.suggestions
				if s.query == q && len(s.items) > 0 {
					ui.Box().Style(sty.Height(0.5), sty.Margin(4, 8), sty.Background(popColors.edge))
					for _, item := range s.items {
						item := item
						option(item, item, 400, func() { a.search(item) })
					}
				}
			})
		}, ui.Placement{Side: ui.SideBottom, Align: sty.Start, Offset: 6})
	})
}

// choose goes where the option chosen in the search field's popup goes.
func (a *app) choose(key, q string) {
	if key == "clear" {
		a.clearSearchHistory()
		return
	}
	if h, ok := strings.CutPrefix(key, "history:"); ok {
		a.query.Set(h)
		a.search(h)
		return
	}
	if key == "query" {
		a.search(q)
		return
	}
	if item, ok := strings.CutPrefix(key, "suggest:"); ok {
		a.query.Set(item)
		a.search(item)
	}
}
