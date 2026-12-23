package ui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildTileCard(page, section int, width float32, t view.TileView) {
	h := float32(78)
	if t.HasGraph {
		h = 100
	} else if t.Vertical {
		h = 90
	}
	lit := t.On && t.Available
	errMsg := t.ActionMsg
	if errMsg == "" {
		errMsg = "Failed"
	}

	card := ui.Box().Key(fmt.Sprintf("tile-%d-%d-%d", page, section, t.Card)).
		Style(s.Width(width), s.Height(h), s.Radius(radiusLogical))

	interactive := t.Tappable && t.Available
	handleTapHold(card, interactive, true,
		func() { p.emit(view.Event{Kind: view.EventTap, Page: page, Section: section, Card: t.Card}) },
		func() { p.emit(view.Event{Kind: view.EventHold, Page: page, Section: section, Card: t.Card}) },
	)

	applyActionCardSurface(card, t.Action, true, whiteAlpha(opaCard), whiteAlpha(opaBorder), hairlineW)

	showHalo := t.Lamp && (t.Action == view.ActionError || lit)
	if (lit && t.Action != view.ActionError) || showHalo {
		accent := t.Accent
		drawGlow := lit && t.Action != view.ActionError
		haloCol := t.Accent
		haloOpa := uint8(115)
		if t.Action == view.ActionError {
			haloCol = rgbBad
			haloOpa = 70
		}
		vertical := t.Vertical
		card.Draw(func(pt *ui.Painter, r ui.Rect) {
			if drawGlow {
				paintTileGlow(pt, r, accent, 77, radiusLogical)
			}
			if showHalo {
				const bulbSz float32 = 34
				const bulbX float32 = 12
				bulbY := (h-14-bulbSz)/2 + 7
				if vertical {
					bulbY = 11
				}
				// The 28px halo centered at (29.75, 28.75+) fits strictly inside the
				// rounded card bounds, so no rounded clip is needed here.
				paintRadialGlow(pt, r.X+hairlineW+bulbX+bulbSz/2, r.Y+hairlineW+bulbY+bulbSz/2, 28, 28, haloCol, haloOpa, 1.0, &p.radial)
			}
		})
	}

	card.Children(func() {
		switch {
		case t.HasGraph:
			p.buildTileGraphBody(width, h, lit, errMsg, t)
		case t.Lamp:
			p.buildTileLampBody(width, h, lit, errMsg, t)
		case t.Vertical:
			p.buildTileStackedBody(width, h, lit, errMsg, t)
		default:
			p.buildTileHorizBody(width, h, lit, errMsg, t)
		}
	})
}

func (p *Panel) buildTileGraphBody(width, h float32, lit bool, errMsg string, t view.TileView) {
	sx := float32(12)
	sw := max(float32(10), width-2*sx)
	sy := float32(64)
	sh := max(float32(14), h-sy-10)

	curve := t.Graph
	accent := t.Accent
	var curveBuf curveCache
	ui.Box().Style(s.Position(s.Absolute), s.Left(sx), s.Top(sy), s.Width(sw), s.Height(sh)).PassThrough(true).Draw(func(pt *ui.Painter, r ui.Rect) {
		paintCurveCached(pt, r, curve, curveStyle{
			strokeA:     accent,
			strokeB:     accent,
			fillCol:     accent,
			fillOpa:     97,
			strokeWidth: 1.8,
		}, &p.radial, &curveBuf)
	})

	padX := float32(10)
	innerW := max(float32(10), width-2*padX)
	ui.Column().Style(s.Position(s.Absolute), s.Left(padX), s.Top(11), s.Width(innerW), s.Gap(2)).PassThrough(true).Children(func() {
		ui.Row().Style(s.Width(innerW), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(5)).PassThrough(true).Children(func() {
			labelText(t.Name, 13.5, 500, colMuted).Style(s.Grow(1), s.SingleLine(true))
			if t.Action == view.ActionError {
				labelText(errMsg, 13.5, 600, colErrorText).Style(s.SingleLine(true))
			} else if t.Badge != "" {
				labelText(t.Badge, 13.5, 600, rgbColor(t.BadgeColor)).Style(s.SingleLine(true))
			}
		})

		ui.Row().Style(s.Width(innerW), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(3)).PassThrough(true).Children(func() {
			ui.Row().Style(s.Grow(1), s.Align(s.End)).PassThrough(true).Children(func() {
				valCol := colFaint
				if t.Available {
					valCol = colText
				}
				labelText(t.Value, 28, 600, valCol).Style(s.LetterSpacing(-0.5), s.SingleLine(true))
				if t.Unit != "" {
					labelText(t.Unit, 13.5, 500, colMuted).Style(s.Padding(0, 0, 3, 0), s.SingleLine(true))
				}
			})

			icoBox := ui.Box().Style(s.Width(20), s.Height(20), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true)
			switch t.Action {
			case view.ActionError:
				icoBox.Children(func() { iconText(mdiError, 16, colBad) })
			case view.ActionBusy:
				spinCol := colText
				if lit {
					spinCol = rgbColor(t.Accent)
				}
				p.drawBusySpinner(icoBox, 18, 2.5, spinCol)
			default:
				icoBox.Children(func() { iconText(t.Icon, 16, rgbColor(t.Accent)) })
			}
		})
	})
}

func (p *Panel) buildTileLampBody(width, h float32, lit bool, errMsg string, t view.TileView) {
	const bulbSz float32 = 34
	const bulbX float32 = 12
	bulbY := (h-14-bulbSz)/2 + 7
	if t.Vertical {
		bulbY = 11
	}

	bulb := ui.Box().Style(s.Position(s.Absolute), s.Left(bulbX), s.Top(bulbY), s.Width(bulbSz), s.Height(bulbSz), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true)
	switch t.Action {
	case view.ActionError:
		bulb.Children(func() { iconText(mdiError, 32, colBad) })
	case view.ActionBusy:
		spinCol := colText
		if lit {
			spinCol = rgbColor(t.Accent)
		}
		p.drawBusySpinner(bulb, 26, 2.5, spinCol)
	default:
		icoCol := colMuted
		if !t.Available {
			icoCol = colFaint
		} else if lit {
			icoCol = rgbColor(t.Accent)
		}
		bulb.Children(func() { iconText(t.Icon, 32, icoCol) })
	}

	tx := float32(58)
	if t.Vertical {
		tx = 12
	}
	tw := max(float32(10), width-tx-12)
	justify := s.Center
	if t.Vertical {
		justify = s.End
	}
	ui.Column().Style(s.Position(s.Absolute), s.Left(tx), s.Top(0), s.Width(tw), s.Height(h), s.Padding(0, 0, 14, 0), s.Justify(justify), s.Align(s.Start), s.Gap(1)).PassThrough(true).Children(func() {
		buildTileNameValue(tw, lit, errMsg, t)
	})
	p.buildTileLevelBar(width, h, lit, t)
}

func (p *Panel) buildTileStackedBody(width, h float32, lit bool, errMsg string, t view.TileView) {
	const pad float32 = 12
	p.buildTileBubble(pad, 11, 30, 17, 18, lit, t)

	tw := max(float32(10), width-2*pad)
	ui.Column().Style(s.Position(s.Absolute), s.Left(pad), s.Top(0), s.Width(tw), s.Height(h), s.Padding(0, 0, 14, 0), s.Justify(s.End), s.Align(s.Start), s.Gap(1)).PassThrough(true).Children(func() {
		buildTileNameValue(tw, lit, errMsg, t)
	})
	p.buildTileLevelBar(width, h, lit, t)
}

func (p *Panel) buildTileHorizBody(width, h float32, lit bool, errMsg string, t view.TileView) {
	const pad float32 = 12
	const bsz float32 = 38
	p.buildTileBubble(pad, (h-4-bsz)/2, bsz, 20, 22, lit, t)

	tx := pad + bsz + 11
	tw := max(float32(10), width-tx-pad)
	ui.Column().Style(s.Position(s.Absolute), s.Left(tx), s.Top(0), s.Width(tw), s.Height(h), s.Padding(0, 0, 4, 0), s.Justify(s.Center), s.Align(s.Start), s.Gap(1)).PassThrough(true).Children(func() {
		buildTileNameValue(tw, lit, errMsg, t)
	})
	p.buildTileLevelBar(width, h, lit, t)
}

func (p *Panel) buildTileBubble(x, y, bsz, iconSz, spinSz float32, lit bool, t view.TileView) {
	var bg s.Color
	switch t.Action {
	case view.ActionError:
		bg = rgbAlpha(rgbBad, 0x38)
	default:
		if lit {
			bg = rgbAlpha(t.Accent, 56)
		} else {
			bg = whiteAlpha(opaWell)
		}
	}
	bubble := ui.Box().Style(
		s.Position(s.Absolute), s.Left(x), s.Top(y),
		s.Width(bsz), s.Height(bsz), s.Radius(bsz/2),
		s.Background(bg),
		s.Align(s.Center), s.Justify(s.Center),
	).PassThrough(true)

	switch t.Action {
	case view.ActionError:
		bubble.Children(func() { iconText(mdiError, iconSz, colBad) })
	case view.ActionBusy:
		spinCol := colText
		if lit {
			spinCol = rgbColor(t.Accent)
		}
		p.drawBusySpinner(bubble, spinSz, 2.5, spinCol)
	default:
		icoCol := colMuted
		if lit {
			icoCol = rgbColor(t.Accent)
		}
		bubble.Children(func() { iconText(t.Icon, iconSz, icoCol) })
	}
}

func buildTileNameValue(tw float32, lit bool, errMsg string, t view.TileView) {
	nameCol := colFaint
	if t.Available {
		nameCol = colText
	}
	labelText(t.Name, 16, 600, nameCol).Style(s.Width(tw), s.SingleLine(true))

	if t.Action == view.ActionError {
		labelText(errMsg, 13.5, 400, colErrorText).Style(s.Width(tw), s.SingleLine(true))
		return
	}
	valCol := colMuted
	if lit {
		valCol = rgbColor(mixRGB(t.Accent, rgbBright, 0.45))
	}
	labelText(t.Value, 13.5, 400, valCol).Style(s.Width(tw), s.SingleLine(true))
}

func (p *Panel) buildTileLevelBar(width, h float32, lit bool, t view.TileView) {
	if !lit || t.Level < 0 {
		return
	}
	const pad float32 = 12
	const barH float32 = 3
	trackW := max(float32(1), width-2*pad)
	fillW := trackW * clamp01(t.Level)

	ui.Box().Style(s.Position(s.Absolute), s.Left(pad), s.Top(h-8), s.Width(trackW), s.Height(barH), s.Radius(barH/2), s.Background(whiteAlpha(opaLine))).PassThrough(true).Children(func() {
		if fillW > 0.5 {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(fillW), s.Height(barH), s.Radius(barH/2), s.Background(rgbColor(t.Accent))).PassThrough(true)
		}
	})
}

func (p *Panel) drawBusySpinner(box ui.Element, size, stroke float32, col s.Color) {
	p.activeSpinners++
	ui.OnCleanup(func() {
		if p.activeSpinners > 0 {
			p.activeSpinners--
		}
	})
	ui.Effect(func() {
		_ = p.spinnerVer.Get()
		box.Repaint()
	})
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		sr := ui.Rect{
			X: r.X + (r.W-size)/2,
			Y: r.Y + (r.H-size)/2,
			W: size,
			H: size,
		}
		now := pt.Now()
		if p.headless {
			now = p.virtualNow()
		}
		drawSpinner(pt, sr, col, stroke, now, p.headless)
	})
}
