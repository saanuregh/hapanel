package ui

import (
	"fmt"
	"image"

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

func (p *Panel) buildMediaCard(c *ui.Context, page, section, cardIdx int, width float32, m view.MediaView) {
	if !m.Active {
		return
	}
	const cardH float32 = 124
	const padL float32 = 16
	textW := max(float32(40), width-padL-cardH-8)

	card := ui.Box(c.Key(fmt.Sprintf("media-%d-%d-%d", page, section, cardIdx))).
		Size(width, cardH).Radius(radiusLogical).Border(hairlineW, whiteAlpha(opaBorder)).Clip()

	if m.HasArt {
		card.Background(rgbColor(m.Tint))
	} else {
		card.Background(whiteAlpha(opaCard))
	}

	artBmp := p.mediaArtBitmap(m)

	card.Children(func() {
		if artBmp != nil {
			ui.Image(c, artBmp).Absolute().Left(width-cardH).Top(0).Size(cardH, cardH).
				Fit(ui.FillBox).PassThrough()
		} else {
			const fbPad float32 = 8
			fbSz := cardH - 2*fbPad
			ui.Box(c).Absolute().Left(width-fbSz-fbPad).Top(fbPad).Size(fbSz, fbSz).
				Radius(12).Background(whiteAlpha(opaWell)).Center().PassThrough().Children(func() {
				iconText(c, mdiSpeaker, 44, colMuted)
			})
		}

		// Title & artist.
		ui.Column(c).Absolute().Left(padL).Top(12).Width(textW).Gap(2).PassThrough().Children(func() {
			ui.Row(c).Width(textW).AlignItems(ui.Center).Gap(6).PassThrough().Children(func() {
				iconText(c, mdiMusic, 17, colGood)
				labelText(c, m.Title, 18, 600, colText).Grow(1).SingleLine()
			})
			labelText(c, m.Artist, 13.5, 400, colMuted).Width(textW).SingleLine()
		})

		// Transport controls.
		ui.Row(c).Absolute().Left(6).Top(cardH - 16 - 44).Height(44).AlignItems(ui.Center).Children(func() {
			p.buildMediaBtn(c, "prev", mdiPrev, 28, m.PrevAction, func() {
				p.emit(view.Event{Kind: view.EventCardAction, Page: page, Section: section, Card: cardIdx, Name: "media", Value: "media_previous_track"})
			})
			playGlyph := mdiPlay
			if m.Playing {
				playGlyph = mdiPause
			}
			p.buildMediaBtn(c, "play", playGlyph, 34, m.PlayAction, func() {
				p.emit(view.Event{Kind: view.EventCardAction, Page: page, Section: section, Card: cardIdx, Name: "media", Value: "media_play_pause"})
			})
			p.buildMediaBtn(c, "next", mdiNext, 28, m.NextAction, func() {
				p.emit(view.Event{Kind: view.EventCardAction, Page: page, Section: section, Card: cardIdx, Name: "media", Value: "media_next_track"})
			})
		})

		// Progress bar.
		if m.Position >= 0 {
			const barH float32 = 4
			fillW := textW * clamp01(m.Position)
			fillCol := colMuted
			if m.Playing {
				fillCol = colText
			}
			ui.Box(c).Absolute().Left(padL).Top(cardH-14).Size(textW, barH).Radius(barH / 2).
				Background(whiteAlpha(opaTrack)).PassThrough().Children(func() {
				if fillW > 0.5 {
					ui.Box(c).Absolute().Left(0).Top(0).Size(fillW, barH).Radius(barH / 2).
						Background(fillCol).PassThrough()
				}
			})
		}
	})
}

func (p *Panel) buildMediaBtn(c *ui.Context, key, glyph string, iconSize float32, action view.ActionState, onClick func()) {
	btn := ui.Box(c.Key(key)).Size(48, 44).Radius(22).Center()
	if btn.Clicked() {
		onClick()
	}
	if btn.Pressed() {
		btn.Background(whiteAlpha(opaPressed)).Border(hairlineW, whiteAlpha(opaPressedBdr))
	} else if action == view.ActionError {
		btn.Background(rgbAlpha(rgbBad, 0x30)).Border(hairlineW, rgbAlpha(rgbBad, opaErrBdr))
	}

	switch action {
	case view.ActionBusy:
		p.drawBusySpinner(btn, 22, 2.5, colText)
	case view.ActionError:
		btn.Children(func() { iconText(c, mdiError, iconSize, colBad) })
	default:
		btn.Children(func() { iconText(c, glyph, iconSize, colText) })
	}
}
