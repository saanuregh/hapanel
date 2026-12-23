package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildSheetHistory(c *ui.Context, width float32, s view.SheetView) {
	ui.Column(c).Width(width).Gap(8).Children(func() {
		ui.Row(c).Width(width).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
			labelText(c, "LAST 24 HOURS", 13.5, 600, colMuted).LetterSpacing(0.8)
			if s.GraphLow != "" {
				rangeTxt := fmt.Sprintf("Low %s   High %s", s.GraphLow, s.GraphHigh)
				labelText(c, rangeTxt, 13.5, 400, colMuted)
			}
		})

		const gh float32 = 150
		box := ui.Box(c).Size(width, gh).Radius(16).Background(whiteAlpha(opaWash)).Center().Clip()

		hasGraph := s.HasGraph && len(s.Graph.Segs) > 0
		curve := s.Graph
		accent := s.Accent
		timeline := s.Timeline

		box.Draw(func(pt *ui.Painter, r ui.Rect) {
			for i := 1; i <= 3; i++ {
				gy := r.Y + r.H*float32(i)/4
				pt.Fill(ui.Rect{X: r.X, Y: gy, W: r.W, H: 1}, whiteAlpha(opaGrid), 0)
			}
			if hasGraph {
				const padY float32 = 14
				cr := ui.Rect{X: r.X, Y: r.Y + padY, W: r.W, H: r.H - 2*padY}
				paintCurve(pt, cr, curve, curveStyle{
					strokeA:     accent,
					strokeB:     accent,
					fillCol:     accent,
					fillOpa:     72,
					strokeWidth: 2.2,
				}, &p.radial)
			} else if !s.Loading && len(timeline) > 0 {
				const padX float32 = 12
				const barH float32 = 28
				barW := max(float32(1), r.W-2*padX)
				barR := ui.Rect{X: r.X + padX, Y: r.Y + (r.H-barH)/2, W: barW, H: barH}
				pt.Clip(barR, 8, func() {
					for _, seg := range timeline {
						sx := barR.X + barW*seg.Start
						sw := max(float32(1), barW*seg.Fraction+1)
						pt.Fill(ui.Rect{X: sx, Y: barR.Y, W: sw, H: barH}, rgbColor(seg.Color), 0)
					}
				})
			}
		})

		if !hasGraph {
			if s.Loading {
				box.Children(func() { labelText(c, "Loading history…", 13.5, 400, colMuted) })
			} else if len(timeline) == 0 {
				box.Children(func() { labelText(c, "No history in the last day", 13.5, 400, colMuted) })
			}
		}

		// Time marks row.
		times := s.GraphTimes
		ui.Box(c).Size(width, 16).Draw(func(pt *ui.Painter, r ui.Rect) {
			paintHourMarks(pt, r.X, r.W, r.Y, times, 12.5, 400, colFaint)
		})
	})
}

func (p *Panel) buildSheetDetails(c *ui.Context, width float32, s view.SheetView) {
	valMax := width * 0.6
	ui.Column(c).Width(width).Children(func() {
		for i, det := range s.Details {
			if i > 0 {
				ui.Box(c).Size(width, 1).Background(whiteAlpha(opaGrid))
			}
			ui.Row(c).Size(width, 38).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				labelText(c, det.Label, 16, 500, colMuted).Grow(1).SingleLine()
				labelText(c, det.Value, 16, 500, colText).MaxWidth(valMax).TextAlign(ui.End).SingleLine()
			})
		}
	})
}
