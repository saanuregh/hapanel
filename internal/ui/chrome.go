package ui

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (p *Panel) buildTopStrip(sizeReader ui.Reader[ui.Size]) {
	ui.Dynamic(func() {
		_ = p.layoutVer.Get()
		curPage := p.pageIdxSig.Get()
		winW, _ := p.resolveSize(sizeReader)

		title := ""
		if curPage >= 0 && curPage < len(p.pages) {
			title = p.pages[curPage].page.Title
		} else if p.statsEnabled && curPage == len(p.pages) {
			title = "Stats"
		}

		labelText(title, 16, 600, colMuted).
			Style(style.Position(style.Absolute), style.Left(marginLogical+6), style.Top(8), style.Width(winW*0.35), style.SingleLine(true)).
			PassThrough(true)

		total := p.totalPages()
		if total <= 0 {
			return
		}
		ui.Row().Style(style.Position(style.Absolute), style.Right(marginLogical+6), style.Top(0), style.Height(stripLogical), style.Align(style.Center), style.Gap(8)).PassThrough(true).Children(func() {
			for i := range total {
				active := i == curPage
				dotW := float32(8)
				col := colDot
				if active {
					dotW = 24
					col = colBright
				}
				ui.Box().Key(fmt.Sprintf("dot-%d", i)).
					Style(style.Width(dotW), style.Height(8), style.Radius(4), style.Background(col)).
					PassThrough(true)
			}
		})
	})
}

func (p *Panel) buildStatusPill(sizeReader ui.Reader[ui.Size]) {
	ui.Dynamic(func() {
		_ = p.statusVer.Get()
		if p.status == "" {
			return
		}
		winW, _ := p.resolveSize(sizeReader)
		ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Top(stripLogical+4), style.Width(winW), style.Justify(style.Center)).PassThrough(true).Children(func() {
			ui.Row().Style(style.Height(30), style.Radius(15), style.Padding(0, 12), style.Gap(6), style.Background(colWarnSurface), style.BorderWidth(1), style.BorderColor(rgbAlpha(rgbWarn, 102)), style.Align(style.Center)).PassThrough(true).Children(func() {
				iconText(mdiAlert, 15, colWarn)
				labelText(p.status, 13.5, 600, colWarn).Style(style.SingleLine(true))
			})
		})
	})
}

func (p *Panel) buildFallbackMessage(sizeReader ui.Reader[ui.Size]) {
	ui.Dynamic(func() {
		_ = p.statusVer.Get()
		_ = p.layoutVer.Get()
		if len(p.pages) != 0 || p.message == "" {
			return
		}
		winW, _ := p.resolveSize(sizeReader)
		boxW := max(float32(40), winW-2*marginLogical)
		styleCard(ui.Box().Style(style.Position(style.Absolute), style.Left(marginLogical), style.Top(stripLogical+42), style.Width(boxW), style.Padding(14))).
			Children(func() {
				labelText(p.message, 16, 500, colMuted).Style(style.Width(max(float32(20), boxW-28)))
			})
	})
}
