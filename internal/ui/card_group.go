package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildGroupCard(c *ui.Context, page, section, cardIdx int, width float32, g view.GroupView) {
	card := styleCard(ui.Column(c.Key(fmt.Sprintf("group-%d-%d-%d", page, section, cardIdx))).
		Width(width).Padding(0, 0, 6, 0).Clip())

	card.Children(func() {
		p.buildGroupHeader(c, page, section, width, g)
		p.buildGroupHeadlineSpark(c, page, section, width, g)
		p.buildGroupStats(c, page, section, width, g)
		p.buildGroupToggles(c, page, section, width, g)
	})
}

func (p *Panel) buildGroupHeader(c *ui.Context, page, section int, width float32, g view.GroupView) {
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

	hdr := ui.Row(c.Key("hdr")).Size(width, 54).Padding(6, 14, 0, 12).Gap(10).
		AlignItems(ui.Center).Radius(radiusLogical)

	var pressed bool
	if g.HasHeader {
		pressed = handleTapHold(c, hdr, g.Header.Tappable && g.Header.Available, true,
			func() { p.emit(view.Event{Kind: view.EventTap, Page: page, Section: section, Card: g.Header.Card}) },
			func() { p.emit(view.Event{Kind: view.EventHold, Page: page, Section: section, Card: g.Header.Card}) },
		)
	}
	applyActionCardSurface(hdr, hact, pressed, ui.Color{}, ui.Color{}, 0)

	hdr.Children(func() {
		bubble := ui.Box(c).Size(32, 32).Radius(16).Center().PassThrough()
		switch hact {
		case view.ActionError:
			bubble.Background(rgbAlpha(rgbBad, 0x38)).Children(func() {
				iconText(c, mdiError, 17, colBad)
			})
		case view.ActionBusy:
			if lit {
				bubble.Background(rgbAlpha(accent, 56))
			} else {
				bubble.Background(whiteAlpha(opaWell))
			}
			spinCol := colText
			if lit {
				spinCol = rgbColor(accent)
			}
			p.drawBusySpinner(bubble, 18, 2.3, spinCol)
		default:
			if lit {
				bubble.Background(rgbAlpha(accent, 56))
			} else {
				bubble.Background(whiteAlpha(opaWell))
			}
			icoCol := colMuted
			if lit {
				icoCol = rgbColor(accent)
			}
			bubble.Children(func() { iconText(c, glyph, 17, icoCol) })
		}

		ui.Column(c).Grow(1).Justify(ui.Center).PassThrough().Children(func() {
			labelText(c, g.Title, 16, 600, colText).FillWidth().SingleLine()
			if g.HasHeader && g.Header.Value != "" {
				if hact == view.ActionError {
					labelText(c, herr, 13.5, 400, colErrorText).SingleLine()
				} else {
					stCol := colMuted
					if lit {
						stCol = rgbColor(accent)
					}
					labelText(c, g.Header.Value, 13.5, 400, stCol).SingleLine()
				}
			}
		})

		if g.HasHeadline {
			ui.Row(c).AlignItems(ui.Center).PassThrough().Children(func() {
				labelText(c, g.Headline.Value, 28, 600, colText).LetterSpacing(-0.5).SingleLine()
				if g.Headline.Unit != "" {
					labelText(c, g.Headline.Unit, 13.5, 400, colMuted).SingleLine()
				}
			})
		}
	})
}

func (p *Panel) buildGroupHeadlineSpark(c *ui.Context, page, section int, width float32, g view.GroupView) {
	if !g.HasHeadline || !g.Headline.HasGraph || len(g.Headline.Graph.Segs) == 0 {
		return
	}
	row := ui.Box(c.Key("hspark")).Size(width, 30).Radius(radiusLogical)
	pressed := handleTapHold(c, row, g.Headline.Tappable && g.Headline.Available, true,
		func() { p.emit(view.Event{Kind: view.EventTap, Page: page, Section: section, Card: g.Headline.Card}) },
		func() { p.emit(view.Event{Kind: view.EventHold, Page: page, Section: section, Card: g.Headline.Card}) },
	)
	applyActionCardSurface(row, g.Headline.Action, pressed, ui.Color{}, ui.Color{}, 0)

	curve := g.Headline.Graph
	accent := g.Headline.Accent
	row.Children(func() {
		ui.Box(c).Absolute().Left(12).Top(0).Size(max(float32(10), width-24), 30).PassThrough().
			Draw(func(pt *ui.Painter, r ui.Rect) {
				paintCurve(pt, r, curve, curveStyle{
					strokeA:     accent,
					strokeB:     accent,
					fillCol:     accent,
					fillOpa:     97,
					strokeWidth: 1.8,
				}, &p.radial)
			})
		if g.Headline.Action == view.ActionBusy {
			sp := ui.Box(c).Absolute().Right(8).Top(8).Size(14, 14).PassThrough()
			p.drawBusySpinner(sp, 14, 2, rgbColor(accent))
		}
	})
}

func (p *Panel) buildGroupStats(c *ui.Context, page, section int, width float32, g view.GroupView) {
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

	ui.Column(c).Width(width).Padding(2, outerPad-cellPad, 2, outerPad-cellPad).Children(func() {
		for r := range rows {
			ui.Row(c).Gap(boxGap).Children(func() {
				for col := range cols {
					idx := r*cols + col
					if idx >= count {
						break
					}
					st := g.Stats[idx]
					p.buildGroupStatCell(c, page, section, idx, itemW, itemH, innerW, cellPad, g.StatGraphs, st)
				}
			})
		}
	})
}

func (p *Panel) buildGroupStatCell(c *ui.Context, page, section, idx int, itemW, itemH, innerW, cellPad float32, graphs bool, st view.TileView) {
	justify := ui.Center
	if graphs {
		justify = ui.Start
	}
	cell := ui.Column(c.Key(fmt.Sprintf("stat-%d", idx))).
		Size(itemW, itemH).Padding(0, cellPad).Gap(1).
		Justify(justify).AlignItems(ui.Start).Radius(10)

	pressed := handleTapHold(c, cell, st.Tappable && st.Available, true,
		func() { p.emit(view.Event{Kind: view.EventTap, Page: page, Section: section, Card: st.Card}) },
		func() { p.emit(view.Event{Kind: view.EventHold, Page: page, Section: section, Card: st.Card}) },
	)
	if pressed {
		cell.Background(whiteAlpha(opaPressed)).Border(hairlineW, whiteAlpha(opaPressedBdr))
	} else if st.Action == view.ActionError {
		cell.Border(hairlineW, rgbAlpha(rgbBad, opaErrBdr))
	}

	cell.Children(func() {
		ui.Row(c).Width(innerW).Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(4).PassThrough().Children(func() {
			labelText(c, st.Name, 12.5, 400, colMuted).Grow(1).SingleLine()
			switch st.Action {
			case view.ActionBusy:
				// Spinner drawn top-right overlay below.
			case view.ActionError:
				iconText(c, mdiError, 15, colBad)
			default:
				if st.Badge != "" {
					labelText(c, st.Badge, 12.5, 600, rgbColor(st.BadgeColor)).SingleLine()
				}
			}
		})

		ui.Row(c).Width(innerW).AlignItems(ui.End).PassThrough().Children(func() {
			valCol := colFaint
			if st.Available {
				valCol = colText
			}
			labelText(c, st.Value, 18, 600, valCol).SingleLine()
			if st.Unit != "" {
				labelText(c, st.Unit, 12.5, 400, colMuted).Padding(0, 0, 1, 0).SingleLine()
			}
		})

		if graphs {
			curve := st.Graph
			hasGraph := st.HasGraph
			accent := st.Accent
			ui.Box(c).Size(innerW, 30).PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
				if hasGraph {
					paintCurve(pt, r, curve, curveStyle{
						strokeA:     accent,
						strokeB:     accent,
						fillCol:     accent,
						fillOpa:     97,
						strokeWidth: 1.8,
					}, &p.radial)
				}
			})
		}

		if st.Action == view.ActionBusy {
			spinCol := colText
			if st.On && st.Available {
				spinCol = rgbColor(st.Accent)
			}
			sp := ui.Box(c).Absolute().Top(4).Right(4).Size(14, 14).PassThrough()
			p.drawBusySpinner(sp, 14, 2, spinCol)
		}
	})
}

func (p *Panel) buildGroupToggles(c *ui.Context, page, section int, width float32, g view.GroupView) {
	count := len(g.Toggles)
	if count == 0 {
		return
	}
	const padX float32 = 10
	const gap float32 = 6
	chipW := (width - 2*padX - 3*gap) / 4
	const chipH float32 = 44
	rows := (count + 3) / 4

	ui.Column(c).Width(width).Padding(4, padX, 4, padX).Gap(gap).Children(func() {
		for r := range rows {
			ui.Row(c).Gap(gap).Children(func() {
				for col := range 4 {
					idx := r*4 + col
					if idx >= count {
						break
					}
					tt := g.Toggles[idx]
					p.buildGroupToggleChip(c, page, section, idx, chipW, chipH, tt)
				}
			})
		}
	})
}

func (p *Panel) buildGroupToggleChip(c *ui.Context, page, section, idx int, chipW, chipH float32, tt view.TileView) {
	tlit := tt.On && tt.Available
	terr := tt.ActionMsg
	if terr == "" {
		terr = "Failed"
	}

	chip := ui.Column(c.Key(fmt.Sprintf("tog-%d", idx))).
		Size(chipW, chipH).Radius(12).Padding(0, 6, 0, 9).
		Justify(ui.Center).AlignItems(ui.Start).Clip()

	pressed := handleTapHold(c, chip, tt.Tappable && tt.Available, true,
		func() { p.emit(view.Event{Kind: view.EventTap, Page: page, Section: section, Card: tt.Card}) },
		func() { p.emit(view.Event{Kind: view.EventHold, Page: page, Section: section, Card: tt.Card}) },
	)

	applyActionCardSurface(chip, tt.Action, pressed, whiteAlpha(opaGrid), ui.Color{}, 0)

	if tlit && tt.Action != view.ActionError {
		accent := tt.Accent
		chip.Draw(func(pt *ui.Painter, r ui.Rect) {
			paintTileGlow(pt, r, accent, 77, 12)
		})
	}

	tw := max(float32(8), chipW-15)
	chip.Children(func() {
		labelText(c, tt.Name, 13.5, 600, colText).Width(tw).SingleLine()
		if tt.Action == view.ActionError {
			labelText(c, terr, 12.5, 400, colErrorText).Width(tw).SingleLine()
		} else {
			vcol := colMuted
			if tlit {
				vcol = colText
			}
			labelText(c, tt.Value, 12.5, 400, vcol).Width(tw).SingleLine()
		}
		if tt.Action == view.ActionBusy {
			spinCol := colText
			if tlit {
				spinCol = rgbColor(tt.Accent)
			}
			sp := ui.Box(c).Absolute().Right(6).Top((chipH-15)/2).Size(15, 15).PassThrough()
			p.drawBusySpinner(sp, 15, 2, spinCol)
		}
	})
}
