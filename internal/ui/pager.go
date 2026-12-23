package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

const pagerMinDragFraction = 0.12 // ignore tiny accidental brushes (<12% page width)

type cardSlot struct {
	data        view.CardView
	ver         ui.Signal[uint64]
	mediaPosVer ui.Signal[uint64]
}

type pageSlot struct {
	page   view.PageView
	built  bool
	scroll *ui.ScrollState
	ver    ui.Signal[uint64]
	cards  []*cardSlot
}

func (ps *pageSlot) rebuildCards(pv view.PageView) {
	var total int
	for _, sec := range pv.Sections {
		for _, row := range sec.Rows {
			total += len(row.Cells)
		}
	}
	cards := make([]*cardSlot, 0, total)
	for _, sec := range pv.Sections {
		for _, row := range sec.Rows {
			for _, cell := range row.Cells {
				cards = append(cards, &cardSlot{data: cell})
			}
		}
	}
	ps.cards = cards
}

func pageLayoutMatches(a, b view.PageView) bool {
	if len(a.Sections) != len(b.Sections) {
		return false
	}
	for si := range a.Sections {
		sa, sb := a.Sections[si], b.Sections[si]
		if sa.Title != sb.Title || sa.Subtitle != sb.Subtitle || sa.LargeTitle != sb.LargeTitle {
			return false
		}
		if len(sa.Rows) != len(sb.Rows) {
			return false
		}
		for ri := range sa.Rows {
			ra, rb := sa.Rows[ri], sb.Rows[ri]
			if len(ra.Cells) != len(rb.Cells) {
				return false
			}
			for ci := range ra.Cells {
				ca, cb := ra.Cells[ci], rb.Cells[ci]
				if ca.Kind != cb.Kind || ca.Span != cb.Span || ca.Card != cb.Card {
					return false
				}
			}
		}
	}
	return true
}

func (p *Panel) buildPager(sizeReader ui.Reader[ui.Size]) {
	ui.Dynamic(func() {
		_ = p.layoutVer.Get()
		total := p.totalPages()
		if total <= 0 {
			return
		}
		winW, winH := p.resolveSize(sizeReader)
		pagerH := max(float32(40), winH-stripLogical)

		watchReady := false
		ui.Watch(func() float32 {
			return p.pagerScroll.X()
		}, func(curX, _ float32) {
			if !watchReady {
				watchReady = true
				return
			}
			p.onPagerScrollX(curX, winW)
		})
		ui.Watch(func() bool {
			return p.pagerScroll.Scrolling()
		}, func(scrolling, prev bool) {
			if !scrolling || prev {
				return
			}
			if p.pagerDragMaxDelta > 0.5 && p.pagerDragMaxDelta < winW*pagerMinDragFraction {
				expectedX := float32(p.currentPage) * winW
				p.pagerDragMaxDelta = 0
				p.pagerScroll.ScrollTo(expectedX, 0, ui.Animation{
					Duration: 180 * time.Millisecond,
					Ease:     ui.EaseOut,
				})
			}
		})

		scroller := ui.Row().Key("pager").
			ScrollSnap(s.SnapPaged).
			Style(s.Overflow(s.ScrollX), s.Position(s.Absolute), s.Left(0), s.Top(stripLogical), s.Width(winW), s.Height(pagerH)).
			TrackScroll(p.pagerScroll)

		scroller.Children(func() {
			for i := range p.pages {
				p.buildPageSlot(i, winW, pagerH)
			}
			if p.statsEnabled {
				ui.ScrollView().Key("stats-scroll").TrackScroll(p.statsScroll).
					Style(s.Width(winW), s.Height(pagerH), s.NoShrink(true), s.SnapAlign(s.Start)).Children(func() {
					p.buildStatsPage(winW)
				})
			}
		})
	})
}

func (p *Panel) onPagerScrollX(curX, pageW float32) {
	total := p.totalPages()
	if pageW <= 0 || total <= 0 {
		return
	}
	if !p.pagerScroll.Scrolling() {
		delta := float32(math.Abs(float64(curX - float32(p.currentPage)*pageW)))
		if delta > p.pagerDragMaxDelta {
			p.pagerDragMaxDelta = delta
		}
	}
	idx := int(math.Round(float64(curX / pageW)))
	if idx < 0 {
		idx = 0
	}
	if idx >= total {
		idx = total - 1
	}
	if math.Abs(float64(curX-float32(idx)*pageW)) > 1.0 {
		return
	}
	if !p.pagerScroll.Scrolling() {
		p.pagerDragMaxDelta = 0
	}
	if idx != p.currentPage {
		p.currentPage = idx
		p.pageIdxSig.Set(idx)
		p.setStatsShown(p.statsEnabled && idx == len(p.pages))
		p.emit(view.Event{Kind: view.EventPageChanged, Page: idx})
	}
}

func (p *Panel) buildPageSlot(pageIdx int, pageW, pagerH float32) {
	slot := p.pages[pageIdx]
	scroller := ui.ScrollView().Key(fmt.Sprintf("page-%d", pageIdx)).
		TrackScroll(slot.scroll).Style(s.Width(pageW), s.Height(pagerH), s.NoShrink(true), s.SnapAlign(s.Start))

	rowW := max(float32(20), pageW-2*marginLogical)
	unit := (rowW - 11*gapLogical) / 12.0

	scroller.Children(func() {
		content := ui.Column().Style(
			s.Width(pageW),
			s.Padding(marginLogical),
			s.Gap(6),
			ui.LiveOpacity(func() float32 {
				_ = p.statusVer.Get()
				if p.status != "" {
					return 140.0 / 255.0
				}
				return 1
			}),
		)

		content.Children(func() {
			ui.Dynamic(func() {
				_ = p.statusVer.Get()
				_ = slot.ver.Get()
				if !slot.built {
					return
				}
				if p.message != "" {
					styleCard(ui.Box().Style(s.Width(rowW), s.Padding(14))).Children(func() {
						labelText(p.message, 13.5, 400, colMuted).Style(s.Width(max(float32(20), rowW-28)))
					})
				} else if len(slot.page.Sections) == 0 {
					labelText("Nothing on this page can be shown here.", 13.5, 400, colMuted).Style(s.Width(rowW))
				}
			})

			ui.Dynamic(func() {
				_ = slot.ver.Get()
				if !slot.built {
					return
				}
				ci := 0
				for si, sec := range slot.page.Sections {
					secIdx := si
					ui.Column().Key(fmt.Sprintf("sec-%d", si)).Style(s.Width(rowW), s.Gap(gapLogical)).Children(func() {
						if sec.Title != "" {
							hdrH := float32(26)
							padTop := float32(4)
							if sec.LargeTitle {
								hdrH = 34
								padTop = 6
							}
							ui.Row().Style(s.Width(rowW), s.Height(hdrH), s.Padding(padTop, 4, 0, 4), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
								if sec.LargeTitle {
									labelText(sec.Title, 20, 700, colText).Style(s.SingleLine(true))
									if sec.Subtitle != "" {
										labelText(sec.Subtitle, 16, 600, colText).Style(s.SingleLine(true))
									}
								} else {
									labelText(strings.ToUpper(sec.Title), 12.5, 600, colMuted).
										Style(s.LetterSpacing(0.8), s.SingleLine(true))
									if sec.Subtitle != "" {
										labelText(sec.Subtitle, 12.5, 400, colMuted).Style(s.SingleLine(true))
									}
								}
							})
						}

						for ri, row := range sec.Rows {
							ui.Row().Key(fmt.Sprintf("row-%d", ri)).Style(s.Width(rowW), s.Align(s.Start), s.Gap(gapLogical)).Children(func() {
								for _, cell := range row.Cells {
									cw := max(float32(0), cell.Span*unit+(cell.Span-1)*gapLogical)
									cs := slot.cards[ci]
									ci++
									ui.Dynamic(func() {
										_ = cs.ver.Get()
										p.buildCard(pageIdx, secIdx, cw, cs)
									})
								}
							})
						}
					})
				}
			})
		})
	})
}

func (p *Panel) buildCard(page, section int, width float32, cs *cardSlot) {
	cell := cs.data
	switch cell.Kind {
	case view.CardTile:
		p.buildTileCard(page, section, width, cell.Tile)
	case view.CardGroup:
		p.buildGroupCard(page, section, cell.Card, width, cell.Group)
	case view.CardWeather:
		p.buildWeatherCard(page, section, cell.Card, width, cell.Weather)
	case view.CardDistribution:
		p.buildDistCard(page, section, cell.Card, width, cell.Distribution)
	case view.CardClock:
		p.buildClockCard(page, section, cell.Card, width, cell.Clock)
	case view.CardMedia:
		p.buildMediaCard(page, section, cell.Card, width, cs)
	case view.CardCalendar:
		p.buildCalendarCard(page, section, cell.Card, width, cell.Calendar)
	case view.CardTodo:
		p.buildTodoCard(page, section, cell.Card, width, cell.Todo)
	}
}
