package ui

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/dashboard"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildClockCard(c *ui.Context, page, section, cardIdx int, width float32, ck view.ClockView) {
	const pad float32 = 14
	innerW := max(float32(20), width-2*pad)
	padTop := pad
	if ck.Title != "" {
		padTop = 10
	}

	card := ui.Column(c.Key(fmt.Sprintf("clock-%d-%d-%d", page, section, cardIdx))).
		Width(width).Padding(padTop, pad, pad, pad).Gap(4).
		AlignItems(ui.Center).Radius(radiusLogical)
	if ck.Background {
		card.Background(whiteAlpha(opaCard)).Border(hairlineW, whiteAlpha(opaBorder))
	}

	hour, minute, second := p.clockH, p.clockM, p.clockS

	card.Children(func() {
		if ck.Title != "" {
			labelText(c, ck.Title, 13.5, 600, colMuted).Width(innerW).SingleLine()
		}

		if ck.Analog {
			faceLog := float32(110)
			switch ck.Size {
			case dashboard.ClockSizeLarge:
				faceLog = 200
			case dashboard.ClockSizeMedium:
				faceLog = 150
			}
			maxFace := width - 28
			if maxFace > 20 && faceLog > maxFace {
				faceLog = maxFace
			}
			ticks := ck.Ticks
			border := ck.Border
			secs := ck.Seconds
			ui.Row(c).Width(innerW).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(faceLog, faceLog).Draw(func(pt *ui.Painter, r ui.Rect) {
					paintAnalogClock(pt, r, ticks, border, secs, hour, minute, second)
				})
			})
		} else {
			var timeStr string
			if ck.TwelveHour {
				h12 := (hour+11)%12 + 1
				timeStr = fmt.Sprintf("%d:%02d", h12, minute)
			} else {
				timeStr = fmt.Sprintf("%02d:%02d", hour, minute)
			}
			d := computeClockDigits(width, ck, timeStr)
			ui.Row(c).Width(innerW).Justify(ui.Center).AlignItems(ui.End).Gap(4).Children(func() {
				labelText(c, timeStr, d, 600, colText).LetterSpacing(-1).FontFeatures("tnum").NoWrap()
				if ck.Seconds || ck.TwelveHour {
					ui.Column(c).Justify(ui.End).AlignItems(ui.Start).Padding(0, 0, d*0.16, 0).Children(func() {
						if ck.TwelveHour {
							ap := "PM"
							if hour < 12 {
								ap = "AM"
							}
							labelText(c, ap, max(float32(10), d*0.30), 700, colMuted).NoWrap()
						}
						if ck.Seconds {
							secStr := fmt.Sprintf("%02d", second)
							labelText(c, secStr, max(float32(10), d*0.42), 600, colMuted).
								Width(d * 0.62).FontFeatures("tnum").NoWrap()
						}
					})
				}
			})
		}

		if ck.Date != "" {
			labelText(c, ck.Date, 16, 600, colMuted).Width(innerW).TextAlign(ui.Center).SingleLine()
		}
	})
}

func computeClockDigits(width float32, ck view.ClockView, sample string) float32 {
	asked := float32(44)
	switch ck.Size {
	case dashboard.ClockSizeLarge:
		asked = 84
	case dashboard.ClockSizeMedium:
		asked = 64
	}
	// Estimate normalized advance ratio using Go shaping at 46px reference size.
	glyphs := ui.Shape(sample, ui.Font{Family: fontFamilyText, Size: 46, Weight: 600})
	var refW float32
	if len(glyphs) > 0 {
		last := glyphs[len(glyphs)-1]
		refW = last.X + last.Advance
	}
	span := float32(2.6)
	if refW > 0 {
		span = refW / 46.0
	}
	if ck.Seconds || ck.TwelveHour {
		span += 0.62
	}
	avail := max(float32(20), width-32)
	fit := avail / span
	d := min(asked, fit)
	if d < 12 {
		d = 12
	}
	d = float32(math.Floor(float64(d)*0.5)) * 2.0
	if d < 12 {
		d = 12
	}
	return d
}
