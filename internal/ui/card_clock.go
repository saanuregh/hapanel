package ui

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/dashboard"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildClockCard(page, section, cardIdx int, width float32, ck view.ClockView) {
	const pad float32 = 14
	innerW := max(float32(20), width-2*pad)
	padTop := pad
	if ck.Title != "" {
		padTop = 10
	}

	attrs := []s.Attr{
		s.Width(width),
		s.Padding(padTop, pad, pad, pad),
		s.Gap(4),
		s.Align(s.Center),
		s.Radius(radiusLogical),
	}
	if ck.Background {
		attrs = append(attrs,
			s.Background(whiteAlpha(opaCard)),
			s.BorderWidth(hairlineW),
			s.BorderColor(whiteAlpha(opaBorder)),
		)
	}
	card := ui.Column().Key(fmt.Sprintf("clock-%d-%d-%d", page, section, cardIdx)).Style(attrs...)

	card.Children(func() {
		if ck.Title != "" {
			labelText(ck.Title, 13.5, 600, colMuted).Style(s.Width(innerW), s.SingleLine(true))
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
			ui.Row().Style(s.Width(innerW), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
				faceAttrs := []s.Attr{
					s.Width(faceLog),
					s.Height(faceLog),
					s.Radius(faceLog * 0.5),
					s.Background(whiteAlpha(0x08)),
				}
				if border {
					faceAttrs = append(faceAttrs, s.BorderWidth(2.0), s.BorderColor(whiteAlpha(0x30)))
				}
				face := ui.Box().Style(faceAttrs...)
				face.Draw(func(pt *ui.Painter, r ui.Rect) {
					paintAnalogClock(pt, r, ticks, secs, p.clockH, p.clockM, p.clockS)
				})
				ui.Effect(func() {
					if secs {
						_ = p.clockVer.Get()
					} else {
						_ = p.clockMinVer.Get()
					}
					face.Repaint()
				})
			})
		} else {
			sample := "00:00"
			if ck.TwelveHour {
				sample = "12:00"
			}
			d := computeClockDigits(width, ck, sample)
			twelveHour := ck.TwelveHour
			ui.Row().Style(s.Width(innerW), s.Justify(s.Center), s.Align(s.End), s.Gap(4)).Children(func() {
				ui.Text(func() string {
					_ = p.clockMinVer.Get()
					if twelveHour {
						h12 := (p.clockH+11)%12 + 1
						return fmt.Sprintf("%d:%02d", h12, p.clockM)
					}
					return fmt.Sprintf("%02d:%02d", p.clockH, p.clockM)
				}).Style(
					s.Font(fontFamilyText), s.FontSize(d), s.FontWeight(600), s.TextColor(colText),
					s.LetterSpacing(-1), s.FontFeatures("tnum"), s.NoWrap(true),
				)
				if ck.Seconds || ck.TwelveHour {
					ui.Column().Style(s.Justify(s.End), s.Align(s.Start), s.Padding(0, 0, d*0.16, 0)).Children(func() {
						if ck.TwelveHour {
							ui.Text(func() string {
								_ = p.clockMinVer.Get()
								if p.clockH < 12 {
									return "AM"
								}
								return "PM"
							}).Style(
								s.Font(fontFamilyText), s.FontSize(max(float32(10), d*0.30)), s.FontWeight(700),
								s.TextColor(colMuted), s.NoWrap(true),
							)
						}
						if ck.Seconds {
							ui.Text(func() string {
								_ = p.clockVer.Get()
								return fmt.Sprintf("%02d", p.clockS)
							}).Style(
								s.Font(fontFamilyText), s.FontSize(max(float32(10), d*0.42)), s.FontWeight(600),
								s.TextColor(colMuted), s.Width(d*0.62), s.FontFeatures("tnum"), s.NoWrap(true),
							)
						}
					})
				}
			})
		}

		if ck.Date != "" {
			labelText(ck.Date, 16, 600, colMuted).Style(s.Width(innerW), s.TextAlign(s.Center), s.SingleLine(true))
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
	layout := ui.ShapeText(sample, s.Of(s.Font(fontFamilyText), s.FontSize(46), s.FontWeight(600), s.FontFeatures("tnum")), 0)
	refW := layout.Width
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
