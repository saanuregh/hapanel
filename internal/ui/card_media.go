package ui

import (
	"fmt"
	"image"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/art"
	"github.com/saanuregh/hapanel/internal/view"
)

type artBitmapEntry struct {
	gen uint64
	w   int
	h   int
	bmp *ui.Bitmap
}

func (p *Panel) mediaArtBitmap(m view.MediaView) *ui.Bitmap {
	if !m.Active || !m.HasArt || m.Art.Width <= 0 || m.Art.Height <= 0 || len(m.Art.BGRA) < m.Art.Width*m.Art.Height*4 {
		return nil
	}
	if p.artCache == nil {
		p.artCache = make(map[uint64]artBitmapEntry, 4)
	}
	if e, ok := p.artCache[m.ArtGen]; ok && e.w == m.Art.Width && e.h == m.Art.Height && e.bmp != nil {
		return e.bmp
	}
	if len(p.artCache) >= 8 {
		clear(p.artCache)
	}
	bmp := bgraToBitmap(m.Art)
	p.artCache[m.ArtGen] = artBitmapEntry{gen: m.ArtGen, w: m.Art.Width, h: m.Art.Height, bmp: bmp}
	return bmp
}

func bgraToBitmap(a art.Shaped) *ui.Bitmap {
	img := image.NewNRGBA(image.Rect(0, 0, a.Width, a.Height))
	src := a.BGRA
	dst := img.Pix
	pixels := a.Width * a.Height
	for i := range pixels {
		off := i * 4
		// internal/art stores straight-alpha [B, G, R, A].
		dst[off+0] = src[off+2]
		dst[off+1] = src[off+1]
		dst[off+2] = src[off+0]
		dst[off+3] = src[off+3]
	}
	return ui.NewBitmap(img)
}

func (p *Panel) buildMediaCard(page, section, cardIdx int, width float32, cs *cardSlot) {
	m := cs.data.Media
	if !m.Active {
		return
	}
	const cardH float32 = 124
	const padL float32 = 16
	textW := max(float32(40), width-padL-cardH-8)

	bg := whiteAlpha(opaCard)
	if m.HasArt {
		bg = rgbColor(m.Tint)
	}
	card := ui.Box().Key(fmt.Sprintf("media-%d-%d-%d", page, section, cardIdx)).
		Style(s.Width(width), s.Height(cardH), s.Radius(radiusLogical), s.Background(bg), s.BorderWidth(hairlineW), s.BorderColor(whiteAlpha(opaBorder)))

	artBmp := p.mediaArtBitmap(m)

	card.Children(func() {
		if artBmp != nil {
			// Round the artwork's right corners directly on the Image quad so the
			// card needs no Overflow(Clip) around its SingleLine title/artist labels.
			rArt := max(float32(0), radiusLogical-hairlineW)
			ui.Image(artBmp).
				Fit(ui.FillBox).Style(
				s.Position(s.Absolute),
				s.Left(width-cardH),
				s.Top(hairlineW),
				s.Width(cardH-hairlineW),
				s.Height(cardH-2*hairlineW),
				s.Radius(0, rArt, rArt, 0),
			).PassThrough(true)
		} else {
			const fbPad float32 = 8
			fbSz := cardH - 2*fbPad
			ui.Box().Style(s.Position(s.Absolute), s.Left(width-fbSz-fbPad), s.Top(fbPad), s.Width(fbSz), s.Height(fbSz), s.Radius(12), s.Background(whiteAlpha(opaWell)), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true).Children(func() {
				iconText(mdiSpeaker, 44, colMuted)
			})
		}

		// Title & artist.
		ui.Column().Style(s.Position(s.Absolute), s.Left(padL), s.Top(12), s.Width(textW), s.Gap(2)).PassThrough(true).Children(func() {
			ui.Row().Style(s.Width(textW), s.Align(s.Center), s.Gap(6)).PassThrough(true).Children(func() {
				iconText(mdiMusic, 17, colGood)
				labelText(m.Title, 18, 600, colText).Style(s.Grow(1), s.SingleLine(true))
			})
			labelText(m.Artist, 13.5, 400, colMuted).Style(s.Width(textW), s.SingleLine(true))
		})

		// Transport controls.
		ui.Row().Style(s.Position(s.Absolute), s.Left(6), s.Top(cardH-16-44), s.Height(44), s.Align(s.Center)).Children(func() {
			p.buildMediaBtn("prev", mdiPrev, 28, m.PrevAction, func() {
				p.emit(view.Event{Kind: view.EventCardAction, Page: page, Section: section, Card: cardIdx, Name: "media", Value: "media_previous_track"})
			})
			playGlyph := mdiPlay
			if m.Playing {
				playGlyph = mdiPause
			}
			p.buildMediaBtn("play", playGlyph, 34, m.PlayAction, func() {
				p.emit(view.Event{Kind: view.EventCardAction, Page: page, Section: section, Card: cardIdx, Name: "media", Value: "media_play_pause"})
			})
			p.buildMediaBtn("next", mdiNext, 28, m.NextAction, func() {
				p.emit(view.Event{Kind: view.EventCardAction, Page: page, Section: section, Card: cardIdx, Name: "media", Value: "media_next_track"})
			})
		})

		// Progress bar updates in place on 1s ticks without tearing down transport buttons.
		if m.Position >= 0 {
			const barH float32 = 4
			fillCol := colMuted
			if m.Playing {
				fillCol = colText
			}
			bar := ui.Box().Style(s.Position(s.Absolute), s.Left(padL), s.Top(cardH-14), s.Width(textW), s.Height(barH), s.Radius(barH/2), s.Background(whiteAlpha(opaTrack))).PassThrough(true)
			bar.Draw(func(pt *ui.Painter, r ui.Rect) {
				fillW := r.W * clamp01(cs.data.Media.Position)
				if fillW > 0.5 {
					pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, fillCol, barH/2)
				}
			})
			ui.Effect(func() {
				_ = cs.mediaPosVer.Get()
				bar.Repaint()
			})
		}
	})
}

func (p *Panel) buildMediaBtn(key, glyph string, iconSize float32, action view.ActionState, onClick func()) {
	attrs := []s.Attr{
		s.Width(48), s.Height(44), s.Radius(22),
		s.Align(s.Center), s.Justify(s.Center),
		pressedCardStyle(hairlineW),
	}
	if action == view.ActionError {
		attrs = append(attrs,
			s.Background(rgbAlpha(rgbBad, 0x30)),
			s.BorderWidth(hairlineW),
			s.BorderColor(rgbAlpha(rgbBad, opaErrBdr)),
		)
	}
	btn := ui.Box().Key(key).Style(attrs...)
	btn.OnClick(func() {
		onClick()
	})

	switch action {
	case view.ActionBusy:
		p.drawBusySpinner(btn, 22, 2.5, colText)
	case view.ActionError:
		btn.Children(func() { iconText(mdiError, iconSize, colBad) })
	default:
		btn.Children(func() { iconText(glyph, iconSize, colText) })
	}
}
