package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

const (
	pagerSnapDuration    = 220 * time.Millisecond
	pagerSettleDelay     = 80 * time.Millisecond
	pagerThrowFactor     = 0.12 // seconds of velocity projection (~LVGL scroll_throw=14)
	pagerCommitThreshold = 0.50 // half-page snap threshold after velocity projection
)

type pageSlot struct {
	page   view.PageView
	built  bool
	scroll ui.ScrollState
}

type pagerSnapState struct {
	active    bool
	startAt   time.Time
	fromX     float32
	targetX   float32
	targetIdx int
}

func (p *Panel) buildPager(c *ui.Context, winW, pagerH float32) {
	total := p.totalPages()
	if total <= 0 {
		return
	}

	p.stepPagerSnap(c, winW, total, c.Now())

	scroller := ui.ScrollHorizontal(c.Key("pager")).
		TrackScroll(&p.pagerScroll).
		Absolute().Left(0).Top(stripLogical).Size(winW, pagerH)

	scroller.Children(func() {
		ui.Row(c).Height(pagerH).Children(func() {
			for i := range p.pages {
				p.buildPageSlot(c, i, winW, pagerH)
			}
			if p.statsEnabled {
				ui.Scroll(c.Key("stats-scroll")).TrackScroll(&p.statsScroll).
					Size(winW, pagerH).Children(func() {
					p.buildStatsPage(c, winW)
				})
			}
		})
	})
}

func (p *Panel) stepPagerSnap(c *ui.Context, pageW float32, total int, now time.Time) {
	if pageW <= 0 || total <= 0 {
		return
	}
	animNow := p.animNow()
	if p.pagerSnap.active {
		elapsed := animNow.Sub(p.pagerSnap.startAt)
		if elapsed >= pagerSnapDuration {
			p.pagerScroll.X = p.pagerSnap.targetX
			p.pagerLastX = p.pagerSnap.targetX
			p.pagerSnap.active = false
		} else {
			t := ui.EaseOut(clamp01(float32(elapsed) / float32(pagerSnapDuration)))
			p.pagerScroll.X = p.pagerSnap.fromX + (p.pagerSnap.targetX-p.pagerSnap.fromX)*t
			p.pagerLastX = p.pagerScroll.X
			if !p.headless {
				c.AnimationFrame()
			}
		}
		return
	}

	expectedX := float32(p.currentPage) * pageW
	curX := p.pagerScroll.X
	step := curX - p.pagerLastX

	// Detect movement away from resting page position.
	if math.Abs(float64(step)) > 0.5 {
		dt := now.Sub(p.pagerMovedAt).Seconds()
		var speed float32
		if p.pagerDragging && dt > 0.001 && dt < 0.2 {
			speed = step / float32(dt)
		}

		// Detect fling deceleration (speed strictly slowing in the same direction)
		// or crossing nearly a full page to enforce scroll_one immediately.
		decelerating := p.pagerDragging && p.pagerLastSpeed != 0 &&
			((speed > 0 && p.pagerLastSpeed > 0 && speed < p.pagerLastSpeed*0.985) ||
				(speed < 0 && p.pagerLastSpeed < 0 && speed > p.pagerLastSpeed*0.985))

		p.pagerLastX = curX
		p.pagerMovedAt = now
		p.pagerMovedAnimAt = animNow
		p.pagerDragging = true
		if speed != 0 {
			p.pagerLastSpeed = speed
		}

		delta := curX - expectedX
		if decelerating || math.Abs(float64(delta)) >= float64(pageW*0.95) {
			p.commitPagerSnap(pageW, total, animNow, p.pagerLastSpeed)
			return
		}
		if !p.headless {
			c.After(pagerSettleDelay)
		}
		return
	}

	if p.pagerDragging && math.Abs(float64(curX-expectedX)) > 0.5 {
		elapsed := max(now.Sub(p.pagerMovedAt), animNow.Sub(p.pagerMovedAnimAt))
		if elapsed >= pagerSettleDelay {
			p.commitPagerSnap(pageW, total, animNow, p.pagerLastSpeed)
		} else if !p.headless {
			c.After(pagerSettleDelay - elapsed)
		}
		return
	}

	p.pagerDragging = false
	p.pagerLastSpeed = 0
	if math.Abs(float64(curX-expectedX)) > 0.5 {
		p.pagerScroll.X = expectedX
		p.pagerLastX = expectedX
	}
}

func (p *Panel) commitPagerSnap(pageW float32, total int, animNow time.Time, velX float32) {
	p.pagerDragging = false
	p.pagerLastSpeed = 0
	expectedX := float32(p.currentPage) * pageW
	delta := p.pagerScroll.X - expectedX
	projected := delta + velX*pagerThrowFactor
	thresh := pageW * pagerCommitThreshold

	target := p.currentPage
	if projected >= thresh && p.currentPage+1 < total {
		target = p.currentPage + 1
	} else if projected <= -thresh && p.currentPage-1 >= 0 {
		target = p.currentPage - 1
	}

	targetX := float32(target) * pageW
	p.pagerSnap = pagerSnapState{
		active:    true,
		startAt:   animNow,
		fromX:     p.pagerScroll.X,
		targetX:   targetX,
		targetIdx: target,
	}
	// Nudging TrackScroll.X stops any active MyGo fling immediately.
	p.pagerScroll.X = p.pagerScroll.X + 0.01
	p.pagerLastX = p.pagerScroll.X

	if target != p.currentPage {
		p.currentPage = target
		p.setStatsShown(p.statsEnabled && target == len(p.pages))
		p.emit(view.Event{Kind: view.EventPageChanged, Page: target})
	}
}

func (p *Panel) buildPageSlot(c *ui.Context, pageIdx int, pageW, pagerH float32) {
	slot := &p.pages[pageIdx]
	scroller := ui.Scroll(c.Key(fmt.Sprintf("page-%d", pageIdx))).
		TrackScroll(&slot.scroll).Size(pageW, pagerH)

	if !slot.built {
		return
	}

	rowW := max(float32(20), pageW-2*marginLogical)
	unit := (rowW - 11*gapLogical) / 12.0

	scroller.Children(func() {
		content := ui.Column(c).Width(pageW).Padding(marginLogical).Gap(6)
		if p.status != "" {
			content.Opacity(140.0 / 255.0)
		}
		content.Children(func() {
			if p.message != "" {
				styleCard(ui.Box(c).Width(rowW).Padding(14)).Children(func() {
					labelText(c, p.message, 13.5, 400, colMuted).Width(max(float32(20), rowW-28))
				})
			} else if len(slot.page.Sections) == 0 {
				labelText(c, "Nothing on this page can be shown here.", 13.5, 400, colMuted).Width(rowW)
			}

			for si, sec := range slot.page.Sections {
				ui.Column(c.Key(fmt.Sprintf("sec-%d", si))).Width(rowW).Gap(gapLogical).Children(func() {
					if sec.Title != "" {
						hdrH := float32(26)
						padTop := float32(4)
						if sec.LargeTitle {
							hdrH = 34
							padTop = 6
						}
						ui.Row(c).Size(rowW, hdrH).Padding(padTop, 4, 0, 4).
							Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
							if sec.LargeTitle {
								labelText(c, sec.Title, 20, 700, colText).SingleLine()
								if sec.Subtitle != "" {
									labelText(c, sec.Subtitle, 16, 600, colText).SingleLine()
								}
							} else {
								labelText(c, strings.ToUpper(sec.Title), 12.5, 600, colMuted).
									LetterSpacing(0.8).SingleLine()
								if sec.Subtitle != "" {
									labelText(c, sec.Subtitle, 12.5, 400, colMuted).SingleLine()
								}
							}
						})
					}

					for ri, row := range sec.Rows {
						ui.Row(c.Key(fmt.Sprintf("row-%d", ri))).Width(rowW).
							AlignItems(ui.Start).Gap(gapLogical).Children(func() {
							for _, cell := range row.Cells {
								cw := max(float32(0), cell.Span*unit+(cell.Span-1)*gapLogical)
								p.buildCard(c, pageIdx, si, cw, cell)
							}
						})
					}
				})
			}
		})
	})
}

func (p *Panel) buildCard(c *ui.Context, page, section int, width float32, cell view.CardView) {
	switch cell.Kind {
	case view.CardTile:
		p.buildTileCard(c, page, section, width, cell.Tile)
	case view.CardGroup:
		p.buildGroupCard(c, page, section, cell.Card, width, cell.Group)
	case view.CardWeather:
		p.buildWeatherCard(c, page, section, cell.Card, width, cell.Weather)
	case view.CardDistribution:
		p.buildDistCard(c, page, section, cell.Card, width, cell.Distribution)
	case view.CardClock:
		p.buildClockCard(c, page, section, cell.Card, width, cell.Clock)
	case view.CardMedia:
		p.buildMediaCard(c, page, section, cell.Card, width, cell.Media)
	case view.CardCalendar:
		p.buildCalendarCard(c, page, section, cell.Card, width, cell.Calendar)
	case view.CardTodo:
		p.buildTodoCard(c, page, section, cell.Card, width, cell.Todo)
	}
}
