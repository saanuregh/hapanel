package ui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildDistCard(page, section, cardIdx int, width float32, d view.DistView) {
	const pad float32 = 14
	innerW := max(float32(20), width-2*pad)

	card := styleCard(ui.Column().Key(fmt.Sprintf("dist-%d-%d-%d", page, section, cardIdx)).
		Style(s.Width(width), s.Padding(pad, pad, 10, pad), s.Gap(12)))

	segs := d.Segments
	card.Children(func() {
		const barH float32 = 12
		ui.Box().Style(s.Width(innerW), s.Height(barH), s.Radius(barH/2), s.Background(whiteAlpha(opaWell)), s.Overflow(s.Clip)).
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

		ui.Row().Style(s.Width(innerW), s.Gap(6)).Children(func() {
			for i, seg := range segs {
				entity := seg.Entity
				attrs := []s.Attr{s.Grow(1), s.Padding(2, 0), s.Gap(2), s.Radius(10)}
				if entity != "" {
					attrs = append(attrs, pressedCardStyle(hairlineW))
				}
				btn := ui.Column().Key(fmt.Sprintf("seg-%d", i)).Style(attrs...)
				openEntity := func() {
					if entity != "" {
						p.emit(view.Event{Kind: view.EventHoldEntity, Name: entity})
					}
				}
				handleTapHold(btn, entity != "", entity != "", openEntity, openEntity)

				btn.Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(5)).PassThrough(true).Children(func() {
						ui.Box().Style(s.Width(8), s.Height(8), s.Radius(3), s.Background(rgbColor(seg.Color))).PassThrough(true)
						labelText(seg.Name, 13.5, 400, colMuted).Style(s.Grow(1), s.SingleLine(true))
					})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).PassThrough(true).Children(func() {
						labelText(seg.Value, 18, 600, colText).Style(s.SingleLine(true))
						labelText(seg.Share, 12.5, 400, colMuted).Style(s.SingleLine(true))
					})
				})
			}
		})
	})
}
