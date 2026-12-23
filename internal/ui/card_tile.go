package ui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildTileCard(c *ui.Context, page, section int, width float32, t view.TileView) {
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

	card := ui.Box(c.Key(fmt.Sprintf("tile-%d-%d-%d", page, section, t.Card))).
		Size(width, h).Radius(radiusLogical).Clip()

	pressed := handleTapHold(c, card, t.Tappable && t.Available, true,
		func() { p.emit(view.Event{Kind: view.EventTap, Page: page, Section: section, Card: t.Card}) },
		func() { p.emit(view.Event{Kind: view.EventHold, Page: page, Section: section, Card: t.Card}) },
	)

	applyActionCardSurface(card, t.Action, pressed, whiteAlpha(opaCard), whiteAlpha(opaBorder), hairlineW)

	if lit && t.Action != view.ActionError {
		accent := t.Accent
		card.Draw(func(pt *ui.Painter, r ui.Rect) {
			paintTileGlow(pt, r, accent, 77, radiusLogical)
		})
	}

	card.Children(func() {
		switch {
		case t.HasGraph:
			p.buildTileGraphBody(c, width, h, lit, errMsg, t)
		case t.Lamp:
			p.buildTileLampBody(c, card, width, h, lit, errMsg, t)
		case t.Vertical:
			p.buildTileStackedBody(c, card, width, h, lit, errMsg, t)
		default:
			p.buildTileHorizBody(c, card, width, h, lit, errMsg, t)
		}
	})
}

func (p *Panel) buildTileGraphBody(c *ui.Context, width, h float32, lit bool, errMsg string, t view.TileView) {
	sx := float32(12)
	sw := max(float32(10), width-2*sx)
	sy := float32(64)
	sh := max(float32(14), h-sy-10)

	curve := t.Graph
	accent := t.Accent
	ui.Box(c).Absolute().Left(sx).Top(sy).Size(sw, sh).PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
		paintCurve(pt, r, curve, curveStyle{
			strokeA:     accent,
			strokeB:     accent,
			fillCol:     accent,
			fillOpa:     97,
			strokeWidth: 1.8,
		}, &p.radial)
	})

	padX := float32(10)
	innerW := max(float32(10), width-2*padX)
	ui.Column(c).Absolute().Left(padX).Top(11).Width(innerW).Gap(2).PassThrough().Children(func() {
		ui.Row(c).Width(innerW).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(5).PassThrough().Children(func() {
			labelText(c, t.Name, 13.5, 500, colMuted).Grow(1).SingleLine()
			if t.Action == view.ActionError {
				labelText(c, errMsg, 13.5, 600, colErrorText).SingleLine()
			} else if t.Badge != "" {
				labelText(c, t.Badge, 13.5, 600, rgbColor(t.BadgeColor)).SingleLine()
			}
		})

		ui.Row(c).Width(innerW).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(3).PassThrough().Children(func() {
			ui.Row(c).Grow(1).AlignItems(ui.End).PassThrough().Children(func() {
				valCol := colFaint
				if t.Available {
					valCol = colText
				}
				labelText(c, t.Value, 28, 600, valCol).LetterSpacing(-0.5).SingleLine()
				if t.Unit != "" {
					labelText(c, t.Unit, 13.5, 500, colMuted).Padding(0, 0, 3, 0).SingleLine()
				}
			})

			icoBox := ui.Box(c).Size(20, 20).Center().PassThrough()
			switch t.Action {
			case view.ActionError:
				icoBox.Children(func() { iconText(c, mdiError, 16, colBad) })
			case view.ActionBusy:
				spinCol := colText
				if lit {
					spinCol = rgbColor(t.Accent)
				}
				p.drawBusySpinner(icoBox, 18, 2.5, spinCol)
			default:
				icoBox.Children(func() { iconText(c, t.Icon, 16, rgbColor(t.Accent)) })
			}
		})
	})
}

func (p *Panel) buildTileLampBody(c *ui.Context, card ui.Element, width, h float32, lit bool, errMsg string, t view.TileView) {
	const bulbSz float32 = 34
	const bulbX float32 = 12
	bulbY := (h-14-bulbSz)/2 + 7
	if t.Vertical {
		bulbY = 11
	}

	if t.Action == view.ActionError || lit {
		haloCol := t.Accent
		haloOpa := uint8(115)
		if t.Action == view.ActionError {
			haloCol = rgbBad
			haloOpa = 70
		}
		ui.Box(c).Absolute().Left(bulbX-14).Top(bulbY-14).Size(62, 62).PassThrough().
			Draw(func(pt *ui.Painter, r ui.Rect) {
				paintRadialGlow(pt, r.X+r.W/2, r.Y+r.H/2, 28, 28, haloCol, haloOpa, 1.0, &p.radial)
			})
	}

	bulb := ui.Box(c).Absolute().Left(bulbX).Top(bulbY).Size(bulbSz, bulbSz).Center().PassThrough()
	switch t.Action {
	case view.ActionError:
		bulb.Children(func() { iconText(c, mdiError, 32, colBad) })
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
		bulb.Children(func() { iconText(c, t.Icon, 32, icoCol) })
	}

	tx := float32(58)
	if t.Vertical {
		tx = 12
	}
	tw := max(float32(10), width-tx-12)
	justify := ui.Center
	if t.Vertical {
		justify = ui.End
	}
	ui.Column(c).Absolute().Left(tx).Top(0).Size(tw, h).Padding(0, 0, 14, 0).
		Justify(justify).AlignItems(ui.Start).Gap(1).PassThrough().Children(func() {
		buildTileNameValue(c, tw, lit, errMsg, t)
	})
	p.buildTileLevelBar(c, card, width, h, lit, t)
}

func (p *Panel) buildTileStackedBody(c *ui.Context, card ui.Element, width, h float32, lit bool, errMsg string, t view.TileView) {
	const pad float32 = 12
	p.buildTileBubble(c, pad, 11, 30, 17, 18, lit, t)

	tw := max(float32(10), width-2*pad)
	ui.Column(c).Absolute().Left(pad).Top(0).Size(tw, h).Padding(0, 0, 14, 0).
		Justify(ui.End).AlignItems(ui.Start).Gap(1).PassThrough().Children(func() {
		buildTileNameValue(c, tw, lit, errMsg, t)
	})
	p.buildTileLevelBar(c, card, width, h, lit, t)
}

func (p *Panel) buildTileHorizBody(c *ui.Context, card ui.Element, width, h float32, lit bool, errMsg string, t view.TileView) {
	const pad float32 = 12
	const bsz float32 = 38
	p.buildTileBubble(c, pad, (h-4-bsz)/2, bsz, 20, 22, lit, t)

	tx := pad + bsz + 11
	tw := max(float32(10), width-tx-pad)
	ui.Column(c).Absolute().Left(tx).Top(0).Size(tw, h).Padding(0, 0, 4, 0).
		Justify(ui.Center).AlignItems(ui.Start).Gap(1).PassThrough().Children(func() {
		buildTileNameValue(c, tw, lit, errMsg, t)
	})
	p.buildTileLevelBar(c, card, width, h, lit, t)
}

func (p *Panel) buildTileBubble(c *ui.Context, x, y, bsz, iconSz, spinSz float32, lit bool, t view.TileView) {
	bubble := ui.Box(c).Absolute().Left(x).Top(y).Size(bsz, bsz).Radius(bsz / 2).Center().PassThrough()
	switch t.Action {
	case view.ActionError:
		bubble.Background(rgbAlpha(rgbBad, 0x38)).Children(func() {
			iconText(c, mdiError, iconSz, colBad)
		})
	case view.ActionBusy:
		if lit {
			bubble.Background(rgbAlpha(t.Accent, 56))
		} else {
			bubble.Background(whiteAlpha(opaWell))
		}
		spinCol := colText
		if lit {
			spinCol = rgbColor(t.Accent)
		}
		p.drawBusySpinner(bubble, spinSz, 2.5, spinCol)
	default:
		if lit {
			bubble.Background(rgbAlpha(t.Accent, 56))
		} else {
			bubble.Background(whiteAlpha(opaWell))
		}
		icoCol := colMuted
		if lit {
			icoCol = rgbColor(t.Accent)
		}
		bubble.Children(func() { iconText(c, t.Icon, iconSz, icoCol) })
	}
}

func buildTileNameValue(c *ui.Context, tw float32, lit bool, errMsg string, t view.TileView) {
	nameCol := colFaint
	if t.Available {
		nameCol = colText
	}
	labelText(c, t.Name, 16, 600, nameCol).Width(tw).SingleLine()

	if t.Action == view.ActionError {
		labelText(c, errMsg, 13.5, 400, colErrorText).Width(tw).SingleLine()
		return
	}
	valCol := colMuted
	if lit {
		valCol = rgbColor(mixRGB(t.Accent, rgbBright, 0.45))
	}
	labelText(c, t.Value, 13.5, 400, valCol).Width(tw).SingleLine()
}

func (p *Panel) buildTileLevelBar(c *ui.Context, card ui.Element, width, h float32, lit bool, t view.TileView) {
	if !lit || t.Level < 0 {
		return
	}
	const pad float32 = 12
	const barH float32 = 3
	trackW := max(float32(1), width-2*pad)
	targetW := trackW * clamp01(t.Level)
	animW := targetW
	if !p.headless {
		animW = card.Animate("lvl", targetW, 160*time.Millisecond)
	}

	ui.Box(c).Absolute().Left(pad).Top(h-8).Size(trackW, barH).Radius(barH / 2).
		Background(whiteAlpha(opaLine)).PassThrough().Children(func() {
		if animW > 0.5 {
			ui.Box(c).Absolute().Left(0).Top(0).Size(animW, barH).Radius(barH / 2).
				Background(rgbColor(t.Accent)).PassThrough()
		}
	})
}

func (p *Panel) drawBusySpinner(box ui.Element, size, stroke float32, col ui.Color) {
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
		drawSpinner(pt, sr, col, stroke, now, p.headless, &p.activeSpinners)
	})
}
