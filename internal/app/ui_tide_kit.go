package app

import (
	sty "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"time"
)

func readableOn(bg sty.Color) sty.Color {
	lum := (0.2126*float64(bg.R) + 0.7152*float64(bg.G) + 0.0722*float64(bg.B)) / 255
	if lum > 0.6 {
		return sty.Hex("#1d1c19")
	}
	return sty.Hex("#ffffff")
}

func shadowSoft(el ui.Element, p palette) ui.Element {
	return el.Style(sty.Shadow(
		sty.BoxShadow{Y: 1, Blur: 0, Color: sty.LightDark(sty.RGBA(64, 48, 20, .06), sty.RGBA(0, 0, 0, .3))},
		sty.BoxShadow{Y: 3, Blur: 0, Color: sty.LightDark(sty.RGBA(64, 48, 20, .05), sty.RGBA(0, 0, 0, .22))},
	))
}

func shadowLift(el ui.Element, p palette) ui.Element {
	return el.Style(sty.Shadow(
		sty.BoxShadow{Y: 2, Blur: 0, Color: sty.LightDark(sty.RGBA(64, 48, 20, .06), sty.RGBA(0, 0, 0, .3))},
		sty.BoxShadow{Y: 10, Blur: 0, Color: sty.LightDark(sty.RGBA(64, 48, 20, .13), sty.RGBA(0, 0, 0, .42))},
	))
}

func shadowFloat(el ui.Element, p palette) ui.Element {
	return el.Style(sty.Shadow(
		sty.BoxShadow{Y: 4, Blur: 0, Color: sty.LightDark(sty.RGBA(64, 48, 20, .08), sty.RGBA(0, 0, 0, .35))},
		sty.BoxShadow{Y: 26, Blur: 0, Color: sty.LightDark(sty.RGBA(64, 48, 20, .24), sty.RGBA(0, 0, 0, .6))},
	))
}

type segmentItem struct {
	label string
	icon  *ui.SVG
}

func segmented(selected *ui.Signal[int], onChange func(int), labels ...string) ui.Element {
	items := make([]segmentItem, len(labels))
	for i, label := range labels {
		items[i].label = label
	}
	return segmentedItems(selected, 0, onChange, items...)
}

func segmentedItems(selected *ui.Signal[int], totalWidth float32, onChange func(int), items ...segmentItem) ui.Element {
	if len(items) == 0 {
		return ui.Element{}
	}
	p := appPalette
	const height, inset = 40, 4
	width := float32(0)
	if totalWidth > 0 {
		width = (totalWidth - 2*inset) / float32(len(items))
	} else {
		for _, it := range items {
			extra := float32(28)
			if it.icon != nil {
				extra += 20
			}
			w := ui.ShapeText(it.label, sty.Of(sty.FontSize(13.5), sty.FontWeight(500)), 0).Width
			width = max(width, w+extra)
		}
	}
	parts := ui.SegmentedBase(selected)
	at := ui.AnimateTo(func() float32 { return float32(selected.Get()) }, ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: .1}})
	parts.Group.Style(sty.Height(height), sty.Padding(inset), sty.Radius(999), sty.Background(p.card2)).Draw(func(pt *ui.Painter, r ui.Rect) {
		w := width
		if totalWidth > 0 && r.W > 2*inset {
			w = (r.W - 2*inset) / float32(len(items))
		}
		pill := ui.Rect{X: r.X + inset + at.Peek()*w, Y: r.Y + inset, W: w, H: r.H - 2*inset}
		pt.Shadow(pill, 16, 0, 1, 3, 0, sty.RGBA(0, 0, 0, .12))
		pt.Fill(pill, pt.Theme().Resolve(p.card), 16)
	}).Children(func() {
		for i, it := range items {
			seg := parts.Segment().Style(sty.Width(width), sty.Height(height-2*inset), sty.Gap(6), sty.Align(sty.Center), sty.Justify(sty.Center), sty.Radius(999),
				sty.TextColor(func() sty.Color {
					if selected.Get() == i {
						return p.text
					}
					return p.muted
				}),
				sty.Hover(sty.TextColor(p.text)), sty.Checked(sty.Background(sty.Transparent)))
			seg.Children(func() {
				if it.icon != nil {
					ui.Icon(it.icon).Style(sty.Width(15), sty.Height(15))
				}
				ui.Text(it.label).Style(sty.FontSize(13.5), sty.FontWeight(500), sty.SingleLine(true))
			})
		}
	})
	ui.Effect(func() { at.Get(); parts.Group.Repaint() })
	if onChange != nil {
		parts.Group.OnChange(func() { onChange(selected.Peek()) })
	}
	return parts.Group
}

func tideChip(active bool, icon *ui.SVG, label string) ui.Element {
	p := appPalette
	bg, fg := p.card, p.muted
	if active {
		bg, fg = p.text, p.bg
	}
	b := ui.ButtonBase().Style(sty.Height(36), sty.Padding(0, 16), sty.Gap(6), sty.Radius(999), sty.Align(sty.Center), sty.Justify(sty.Center),
		sty.Background(bg), sty.TextColor(fg), sty.Hover(sty.Background(p.card2), sty.TextColor(p.text)), sty.Pressed(sty.Scale(.94)), pillBtnTransition).FocusRing(false).Label(label)
	shadowSoft(b, p)
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(sty.Width(14), sty.Height(14))
		}
		ui.Text(label).Style(sty.FontSize(13.5), sty.FontWeight(500), sty.SingleLine(true))
	})
	return b
}

func playFab(size float32, bg, fg sty.Color, label string) ui.Element {
	b := ui.ButtonBase().Style(sty.Width(size), sty.Height(size), sty.Radius(999), sty.Align(sty.Center), sty.Justify(sty.Center), sty.Background(bg), sty.TextColor(fg),
		sty.Hover(sty.Scale(1.05)), sty.Pressed(sty.Scale(.94)), roundBtnTransition).FocusRing(false).Label(label)
	shadowLift(b, appPalette)
	b.Children(func() { ui.Icon(iconPlay).Style(sty.Width(size*.42), sty.Height(size*.42), sty.Margin(0, 0, 0, 2)) })
	return b
}

func tideLogo(size float32) ui.Element {
	return ui.Image(brandBitmap()).Style(sty.Width(size), sty.Height(size), sty.NoShrink(true))
}

func (a *app) sectionHeader(title, action string, onAction func()) {
	p := a.pal
	ui.Row().Style(sty.Align(sty.End), sty.Justify(sty.SpaceBetween), sty.Margin(0, 0, 14, 0)).Children(func() {
		ui.Text(title).Style(sty.FontSize(22), sty.FontWeight(700), sty.LetterSpacing(-.4))
		if action != "" && onAction != nil {
			b := ui.ButtonBase().Key("sec-act-"+title).Style(sty.Height(30), sty.Padding(0, 10), sty.Gap(3), sty.Radius(999), sty.Align(sty.Center), sty.TextColor(p.muted), sty.Hover(sty.Background(p.hover), sty.TextColor(p.text))).FocusRing(false).Label(action)
			b.Children(func() {
				ui.Text(action).Style(sty.FontSize(13.5), sty.FontWeight(500))
				ui.Icon(iconForward).Style(sty.Width(15), sty.Height(15))
			})
			b.OnClick(onAction)
		}
	})
}
