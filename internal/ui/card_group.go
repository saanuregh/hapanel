package ui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildGroupCard(page, section, cardIdx int, width float32, g view.GroupView) {
	card := styleCard(ui.Column().Key(fmt.Sprintf("group-%d-%d-%d", page, section, cardIdx)).
		Style(s.Width(width), s.Padding(0, 0, 6, 0)))

	card.Children(func() {
		p.buildGroupHeader(page, section, width, g)
		p.buildGroupHeadlineSpark(page, section, width, g)
		p.buildGroupStats(page, section, width, g)
		p.buildGroupToggles(page, section, width, g)
	})
}

func (p *Panel) buildGroupHeader(page, section int, width float32, g view.GroupView) {
	lit := g.HasHeader && g.Header.On && g.Header.Available
	accent := rgbMuted
	if g.HasHeader {
		accent = g.Header.Accent
	}
	glyph := g.Headline.Icon
	if g.HasHeader {
		glyph = g.Header.Icon
	}
	hact := view.ActionNone
	if g.HasHeader {
		hact = g.Header.Action
	}
	herr := g.Header.ActionMsg
	if herr == "" {
		herr = "Failed"
	}

	hdr := ui.Row().Key("hdr").Style(s.Width(width), s.Height(54), s.Padding(6, 14, 0, 12), s.Gap(10), s.Align(s.Center), s.Radius(radiusLogical))

	if g.HasHeader {
		handleTapHold(hdr, g.Header.Tappable && g.Header.Available, true,
			func() { p.emit(view.Event{Kind: view.EventTap, Page: page, Section: section, Card: g.Header.Card}) },
			func() { p.emit(view.Event{Kind: view.EventHold, Page: page, Section: section, Card: g.Header.Card}) },
		)
	}
	applyActionCardSurface(hdr, hact, g.HasHeader, s.Color{}, s.Color{}, 0)

	hdr.Children(func() {
		var bg s.Color
		if hact == view.ActionError {
			bg = rgbAlpha(rgbBad, 0x38)
		} else if lit {
			bg = rgbAlpha(accent, 56)
		} else {
			bg = whiteAlpha(opaWell)
		}
		bubble := ui.Box().Style(s.Width(32), s.Height(32), s.Radius(16), s.Background(bg), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true)
		switch hact {
		case view.ActionError:
			bubble.Children(func() { iconText(mdiError, 17, colBad) })
		case view.ActionBusy:
			spinCol := colText
			if lit {
				spinCol = rgbColor(accent)
			}
			p.drawBusySpinner(bubble, 18, 2.3, spinCol)
		default:
			icoCol := colMuted
			if lit {
				icoCol = rgbColor(accent)
			}
			bubble.Children(func() { iconText(glyph, 17, icoCol) })
		}

		ui.Column().Style(s.Grow(1), s.Justify(s.Center)).PassThrough(true).Children(func() {
			labelText(g.Title, 16, 600, colText).Style(s.Width(s.Fill), s.SingleLine(true))
			if g.HasHeader && g.Header.Value != "" {
				if hact == view.ActionError {
					labelText(herr, 13.5, 400, colErrorText).Style(s.SingleLine(true))
				} else {
					stCol := colMuted
					if lit {
						stCol = rgbColor(accent)
					}
					labelText(g.Header.Value, 13.5, 400, stCol).Style(s.SingleLine(true))
				}
			}
		})

		if g.HasHeadline {
			ui.Row().Style(s.Align(s.Center)).PassThrough(true).Children(func() {
				labelText(g.Headline.Value, 28, 600, colText).Style(s.LetterSpacing(-0.5), s.SingleLine(true))
				if g.Headline.Unit != "" {
					labelText(g.Headline.Unit, 13.5, 400, colMuted).Style(s.SingleLine(true))
				}
			})
		}
	})
}

func (p *Panel) buildGroupHeadlineSpark(page, section int, width float32, g view.GroupView) {
	if !g.HasHeadline || !g.Headline.HasGraph || len(g.Headline.Graph.Segs) == 0 {
		return
	}
	row := ui.Box().Key("hspark").Style(s.Width(width), s.Height(30), s.Radius(radiusLogical))
	handleTapHold(row, g.Headline.Tappable && g.Headline.Available, true,
		func() { p.emit(view.Event{Kind: view.EventTap, Page: page, Section: section, Card: g.Headline.Card}) },
		func() { p.emit(view.Event{Kind: view.EventHold, Page: page, Section: section, Card: g.Headline.Card}) },
	)
	applyActionCardSurface(row, g.Headline.Action, true, s.Color{}, s.Color{}, 0)

	curve := g.Headline.Graph
	accent := g.Headline.Accent
	var curveBuf curveCache
	row.Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Left(12), s.Top(0), s.Width(max(float32(10), width-24)), s.Height(30)).PassThrough(true).
			Draw(func(pt *ui.Painter, r ui.Rect) {
				paintCurveCached(pt, r, curve, curveStyle{
					strokeA:     accent,
					strokeB:     accent,
					fillCol:     accent,
					fillOpa:     97,
					strokeWidth: 1.8,
				}, &p.radial, &curveBuf)
			})
		if g.Headline.Action == view.ActionBusy {
			sp := ui.Box().Style(s.Position(s.Absolute), s.Right(8), s.Top(8), s.Width(14), s.Height(14)).PassThrough(true)
			p.drawBusySpinner(sp, 14, 2, rgbColor(accent))
		}
	})
}

func (p *Panel) buildGroupStats(page, section int, width float32, g view.GroupView) {
	count := len(g.Stats)
	if count == 0 {
		return
	}
	cols := min(count, 4)
	const cellPad float32 = 4
	const outerPad float32 = 12
	origGap := float32(0)
	if g.StatGraphs {
		origGap = 10
	}
	colStride := (width - 2*outerPad + origGap) / float32(cols)
	boxGap := float32(0)
	if g.StatGraphs {
		boxGap = max(float32(0), origGap-2*cellPad)
	}
	itemW := colStride - boxGap
	innerW := max(float32(8), itemW-2*cellPad)
	itemH := float32(48)
	if g.StatGraphs {
		itemH = 84
	}
	rows := (count + cols - 1) / cols

	ui.Column().Style(s.Width(width), s.Padding(2, outerPad-cellPad, 2, outerPad-cellPad)).Children(func() {
		for r := range rows {
			ui.Row().Style(s.Gap(boxGap)).Children(func() {
				for col := range cols {
					idx := r*cols + col
					if idx >= count {
						break
					}
					st := g.Stats[idx]
					p.buildGroupStatCell(page, section, idx, itemW, itemH, innerW, cellPad, g.StatGraphs, st)
				}
			})
		}
	})
}

func (p *Panel) buildGroupStatCell(page, section, idx int, itemW, itemH, innerW, cellPad float32, graphs bool, st view.TileView) {
	justify := s.Center
	if graphs {
		justify = s.Start
	}
	attrs := []s.Attr{
		s.Width(itemW), s.Height(itemH), s.Padding(0, cellPad),
		s.Gap(1), s.Justify(justify), s.Align(s.Start), s.Radius(10),
		pressedCardStyle(hairlineW),
	}
	if st.Action == view.ActionError {
		attrs = append(attrs, s.BorderWidth(hairlineW), s.BorderColor(rgbAlpha(rgbBad, opaErrBdr)))
	}
	cell := ui.Column().Key(fmt.Sprintf("stat-%d", idx)).Style(attrs...)

	handleTapHold(cell, st.Tappable && st.Available, true,
		func() { p.emit(view.Event{Kind: view.EventTap, Page: page, Section: section, Card: st.Card}) },
		func() { p.emit(view.Event{Kind: view.EventHold, Page: page, Section: section, Card: st.Card}) },
	)

	cell.Children(func() {
		ui.Row().Style(s.Width(innerW), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(4)).PassThrough(true).Children(func() {
			labelText(st.Name, 12.5, 400, colMuted).Style(s.Grow(1), s.SingleLine(true))
			switch st.Action {
			case view.ActionBusy:
				// Spinner drawn top-right overlay below.
			case view.ActionError:
				iconText(mdiError, 15, colBad)
			default:
				if st.Badge != "" {
					labelText(st.Badge, 12.5, 600, rgbColor(st.BadgeColor)).Style(s.SingleLine(true))
				}
			}
		})

		ui.Row().Style(s.Width(innerW), s.Align(s.End)).PassThrough(true).Children(func() {
			valCol := colFaint
			if st.Available {
				valCol = colText
			}
			labelText(st.Value, 18, 600, valCol).Style(s.SingleLine(true))
			if st.Unit != "" {
				labelText(st.Unit, 12.5, 400, colMuted).Style(s.Padding(0, 0, 1, 0), s.SingleLine(true))
			}
		})

		if graphs {
			curve := st.Graph
			hasGraph := st.HasGraph
			accent := st.Accent
			var curveBuf curveCache
			ui.Box().Style(s.Width(innerW), s.Height(30)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
				if hasGraph {
					paintCurveCached(pt, r, curve, curveStyle{
						strokeA:     accent,
						strokeB:     accent,
						fillCol:     accent,
						fillOpa:     97,
						strokeWidth: 1.8,
					}, &p.radial, &curveBuf)
				}
			})
		}

		if st.Action == view.ActionBusy {
			spinCol := colText
			if st.On && st.Available {
				spinCol = rgbColor(st.Accent)
			}
			sp := ui.Box().Style(s.Position(s.Absolute), s.Top(4), s.Right(4), s.Width(14), s.Height(14)).PassThrough(true)
			p.drawBusySpinner(sp, 14, 2, spinCol)
		}
	})
}

func (p *Panel) buildGroupToggles(page, section int, width float32, g view.GroupView) {
	count := len(g.Toggles)
	if count == 0 {
		return
	}
	const padX float32 = 10
	const gap float32 = 6
	chipW := (width - 2*padX - 3*gap) / 4
	const chipH float32 = 44
	rows := (count + 3) / 4

	ui.Column().Style(s.Width(width), s.Padding(4, padX, 4, padX), s.Gap(gap)).Children(func() {
		for r := range rows {
			ui.Row().Style(s.Gap(gap)).Children(func() {
				for col := range 4 {
					idx := r*4 + col
					if idx >= count {
						break
					}
					tt := g.Toggles[idx]
					p.buildGroupToggleChip(page, section, idx, chipW, chipH, tt)
				}
			})
		}
	})
}

func (p *Panel) buildGroupToggleChip(page, section, idx int, chipW, chipH float32, tt view.TileView) {
	tlit := tt.On && tt.Available
	terr := tt.ActionMsg
	if terr == "" {
		terr = "Failed"
	}

	chip := ui.Column().Key(fmt.Sprintf("tog-%d", idx)).
		Style(s.Width(chipW), s.Height(chipH), s.Radius(12), s.Padding(0, 6, 0, 9), s.Justify(s.Center), s.Align(s.Start))

	handleTapHold(chip, tt.Tappable && tt.Available, true,
		func() { p.emit(view.Event{Kind: view.EventTap, Page: page, Section: section, Card: tt.Card}) },
		func() { p.emit(view.Event{Kind: view.EventHold, Page: page, Section: section, Card: tt.Card}) },
	)

	applyActionCardSurface(chip, tt.Action, true, whiteAlpha(opaGrid), s.Color{}, 0)

	if tlit && tt.Action != view.ActionError {
		accent := tt.Accent
		chip.Draw(func(pt *ui.Painter, r ui.Rect) {
			paintTileGlow(pt, r, accent, 77, 12)
		})
	}

	tw := max(float32(8), chipW-15)
	chip.Children(func() {
		labelText(tt.Name, 13.5, 600, colText).Style(s.Width(tw), s.SingleLine(true))
		if tt.Action == view.ActionError {
			labelText(terr, 12.5, 400, colErrorText).Style(s.Width(tw), s.SingleLine(true))
		} else {
			vcol := colMuted
			if tlit {
				vcol = colText
			}
			labelText(tt.Value, 12.5, 400, vcol).Style(s.Width(tw), s.SingleLine(true))
		}
		if tt.Action == view.ActionBusy {
			spinCol := colText
			if tlit {
				spinCol = rgbColor(tt.Accent)
			}
			sp := ui.Box().Style(s.Position(s.Absolute), s.Right(6), s.Top((chipH-15)/2), s.Width(15), s.Height(15)).PassThrough(true)
			p.drawBusySpinner(sp, 15, 2, spinCol)
		}
	})
}
