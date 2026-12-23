package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildDistCard(c *ui.Context, page, section, cardIdx int, width float32, d view.DistView) {
	const pad float32 = 14
	innerW := max(float32(20), width-2*pad)

	card := styleCard(ui.Column(c.Key(fmt.Sprintf("dist-%d-%d-%d", page, section, cardIdx))).
		Width(width).Padding(pad, pad, 10, pad).Gap(12))

	segs := d.Segments
	card.Children(func() {
		const barH float32 = 12
		ui.Box(c).Size(innerW, barH).Radius(barH / 2).Background(whiteAlpha(opaWell)).Clip().
			Draw(func(pt *ui.Painter, r ui.Rect) {
				if len(segs) == 0 {
					return
				}
				const gap float32 = 3
				usable := max(float32(0), r.W-float32(len(segs)-1)*gap)
				pt.Clip(r, barH/2, func() {
					for i, seg := range segs {
						sx := r.X + usable*seg.Start + float32(i)*gap
						sw := max(float32(0), usable*seg.Fraction)
						if sw <= 0 {
							continue
						}
						pt.FillGradient(ui.Rect{X: sx, Y: r.Y, W: sw, H: r.H}, ui.LinearGradient{
							From:  rgbColor(dimRGB(seg.Color, 0.85)),
							To:    rgbColor(seg.Color),
							Angle: 90,
						}, 0)
					}
				})
			})

		ui.Row(c).Width(innerW).Gap(6).Children(func() {
			for i, seg := range segs {
				entity := seg.Entity
				btn := ui.Column(c.Key(fmt.Sprintf("seg-%d", i))).
					Grow(1).Padding(2, 0).Gap(2).Radius(10)
				openEntity := func() {
					if entity != "" {
						p.emit(view.Event{Kind: view.EventHoldEntity, Name: entity})
					}
				}
				pressed := handleTapHold(c, btn, entity != "", entity != "", openEntity, openEntity)
				if pressed {
					btn.Background(whiteAlpha(opaPressed)).Border(hairlineW, whiteAlpha(opaPressedBdr))
				}

				btn.Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(5).PassThrough().Children(func() {
						ui.Box(c).Size(8, 8).Radius(3).Background(rgbColor(seg.Color)).PassThrough()
						labelText(c, seg.Name, 13.5, 400, colMuted).Grow(1).SingleLine()
					})
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).PassThrough().Children(func() {
						labelText(c, seg.Value, 18, 600, colText).SingleLine()
						labelText(c, seg.Share, 12.5, 400, colMuted).SingleLine()
					})
				})
			}
		})
	})
}
