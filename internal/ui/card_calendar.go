package ui

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

var calWeekdays = [7]string{"S", "M", "T", "W", "T", "F", "S"}

func (p *Panel) buildCalendarCard(c *ui.Context, page, section, cardIdx int, width float32, cal view.CalendarView) {
	const pad float32 = 14
	innerW := max(float32(70), width-2*pad)

	card := styleCard(ui.Column(c.Key(fmt.Sprintf("cal-%d-%d-%d", page, section, cardIdx))).
		Width(width).Padding(12, pad, pad, pad))

	card.Children(func() {
		// Header row: calendar icon, month label, prev/next buttons.
		ui.Row(c).Size(innerW, 36).AlignItems(ui.Center).Gap(4).Children(func() {
			iconText(c, mdiCalendar, 20, colMuted).Width(28)
			labelText(c, cal.Month, 18, 600, colText).Grow(1).SingleLine()
			p.buildCalArrowBtn(c, "prev", mdiChevLeft, func() {
				p.emit(view.Event{Kind: view.EventCardAction, Page: page, Section: section, Card: cardIdx, Name: "month", Value: "-1"})
			})
			p.buildCalArrowBtn(c, "next", mdiChevRight, func() {
				p.emit(view.Event{Kind: view.EventCardAction, Page: page, Section: section, Card: cardIdx, Name: "month", Value: "1"})
			})
		})

		// Weekday row.
		ui.Row(c).Width(innerW).Padding(10, 0, 2, 0).Children(func() {
			for _, wd := range calWeekdays {
				labelText(c, wd, 12.5, 500, colMuted).Grow(1).TextAlign(ui.Center)
			}
		})

		// 7-column day grid.
		count := min(len(cal.Days), 42)
		rows := (count + 6) / 7
		const cellH float32 = 44
		const circSz float32 = 30
		cellW := innerW / 7

		ui.Column(c).Width(innerW).Children(func() {
			for r := range rows {
				ui.Row(c).Width(innerW).Height(cellH).Children(func() {
					for col := range 7 {
						idx := r*7 + col
						if idx >= count {
							ui.Box(c).Size(cellW, cellH)
							continue
						}
						d := cal.Days[idx]
						cell := ui.Column(c.Key(fmt.Sprintf("d-%d", idx))).
							Size(cellW, cellH).AlignItems(ui.Center).Radius(10)
						if cell.Clicked() {
							p.emit(view.Event{
								Kind: view.EventCardAction, Page: page, Section: section, Card: cardIdx,
								Name: "day", Value: strconv.Itoa(idx),
							})
						}
						if cell.Pressed() {
							cell.Background(whiteAlpha(opaPressed)).Border(hairlineW, whiteAlpha(opaPressedBdr))
						}
						cell.Children(func() {
							circ := ui.Box(c).Margin(1, 0, 0, 0).Size(circSz, circSz).Radius(circSz / 2).Center().PassThrough()
							if d.Today {
								circ.Background(colPrimary)
							} else if d.Selected {
								circ.Border(2, colText)
							}
							numW := 500
							numCol := colFaint
							if d.Today {
								numW = 700
								numCol = colBright
							} else if d.InMonth {
								numCol = colText
							}
							circ.Children(func() {
								labelText(c, d.Number, 16, numW, numCol).NoWrap()
							})

							ui.Row(c).Margin(2, 0, 0, 0).Height(9).Justify(ui.Center).AlignItems(ui.Center).Gap(3).PassThrough().Children(func() {
								dc := min(len(d.Dots), 6)
								for k := range dc {
									ui.Box(c).Size(9, 9).Radius(4.5).Background(rgbColor(d.Dots[k])).PassThrough()
								}
							})
						})
					}
				})
			}
		})

		// Hairline divider.
		ui.Box(c).Size(innerW, 1).Background(whiteAlpha(opaLine))

		// Event lists.
		ui.Column(c).Width(innerW).Padding(10, 0, 0, 0).Children(func() {
			labelText(c, cal.Heading, 12.5, 600, colMuted).Size(innerW, 22).LetterSpacing(0.3).SingleLine()
			if len(cal.Events) == 0 {
				labelText(c, "No events", 13.5, 400, colMuted).Size(innerW, 26)
			} else {
				buildCalendarEventRows(c, innerW, cal.Events)
			}

			if len(cal.Upcoming) > 0 {
				labelText(c, "NEXT", 12.5, 600, colMuted).Size(innerW, 30).Padding(10, 0, 0, 0).LetterSpacing(0.3)
				buildCalendarEventRows(c, innerW, cal.Upcoming)
			}
		})
	})
}

func (p *Panel) buildCalArrowBtn(c *ui.Context, key, glyph string, onClick func()) {
	btn := ui.Box(c.Key(key)).Size(36, 36).Radius(18).Background(whiteAlpha(opaWell)).Center()
	if btn.Clicked() {
		onClick()
	}
	if btn.Pressed() {
		btn.Background(whiteAlpha(opaPressed)).Border(hairlineW, whiteAlpha(opaPressedBdr))
	}
	btn.Children(func() { iconText(c, glyph, 22, colText) })
}

func buildCalendarEventRows(c *ui.Context, innerW float32, rows []view.EventRowView) {
	for _, ev := range rows {
		ui.Row(c).Width(innerW).Padding(5, 0).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(4, 36).Radius(2).Background(rgbColor(ev.Color))
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				labelText(c, ev.Summary, 16, 500, colText).FillWidth().SingleLine()
				labelText(c, ev.Detail, 12.5, 400, colMuted).FillWidth().SingleLine()
			})
		})
	}
}
