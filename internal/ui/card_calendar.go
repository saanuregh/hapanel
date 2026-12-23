package ui

import (
	"fmt"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

var calWeekdays = [7]string{"S", "M", "T", "W", "T", "F", "S"}

func (p *Panel) buildCalendarCard(page, section, cardIdx int, width float32, cal view.CalendarView) {
	const pad float32 = 14
	innerW := max(float32(70), width-2*pad)

	card := styleCard(ui.Column().Key(fmt.Sprintf("cal-%d-%d-%d", page, section, cardIdx)).
		Style(s.Width(width), s.Padding(12, pad, pad, pad)))

	card.Children(func() {
		// Header row: calendar icon, month label, prev/next buttons.
		ui.Row().Style(s.Width(innerW), s.Height(36), s.Align(s.Center), s.Gap(4)).Children(func() {
			iconText(mdiCalendar, 20, colMuted).Style(s.Width(28))
			labelText(cal.Month, 18, 600, colText).Style(s.Grow(1), s.SingleLine(true))
			p.buildCalArrowBtn("prev", mdiChevLeft, func() {
				p.emit(view.Event{Kind: view.EventCardAction, Page: page, Section: section, Card: cardIdx, Name: "month", Value: "-1"})
			})
			p.buildCalArrowBtn("next", mdiChevRight, func() {
				p.emit(view.Event{Kind: view.EventCardAction, Page: page, Section: section, Card: cardIdx, Name: "month", Value: "1"})
			})
		})

		// Weekday row.
		ui.Row().Style(s.Width(innerW), s.Padding(10, 0, 2, 0)).Children(func() {
			for _, wd := range calWeekdays {
				labelText(wd, 12.5, 500, colMuted).Style(s.Grow(1), s.TextAlign(s.Center))
			}
		})

		// 7-column day grid.
		count := min(len(cal.Days), 42)
		rows := (count + 6) / 7
		const cellH float32 = 44
		const circSz float32 = 30
		cellW := innerW / 7

		ui.Column().Style(s.Width(innerW)).Children(func() {
			for r := range rows {
				ui.Row().Style(s.Width(innerW), s.Height(cellH)).Children(func() {
					for col := range 7 {
						idx := r*7 + col
						if idx >= count {
							ui.Box().Style(s.Width(cellW), s.Height(cellH))
							continue
						}
						d := cal.Days[idx]
						dayIdx := idx
						cell := ui.Column().Key(fmt.Sprintf("d-%d", idx)).
							Style(s.Width(cellW), s.Height(cellH), s.Align(s.Center), s.Radius(10), pressedCardStyle(hairlineW))
						cell.OnClick(func() {
							p.emit(view.Event{
								Kind: view.EventCardAction, Page: page, Section: section, Card: cardIdx,
								Name: "day", Value: strconv.Itoa(dayIdx),
							})
						})
						cell.Children(func() {
							circAttrs := []s.Attr{
								s.Margin(1, 0, 0, 0), s.Width(circSz), s.Height(circSz),
								s.Radius(circSz / 2), s.Align(s.Center), s.Justify(s.Center),
							}
							if d.Today {
								circAttrs = append(circAttrs, s.Background(colPrimary))
							} else if d.Selected {
								circAttrs = append(circAttrs, s.BorderWidth(2), s.BorderColor(colText))
							}
							circ := ui.Box().Style(circAttrs...).PassThrough(true)
							numW := 500
							numCol := colFaint
							if d.Today {
								numW = 700
								numCol = colBright
							} else if d.InMonth {
								numCol = colText
							}
							circ.Children(func() {
								labelText(d.Number, 16, numW, numCol).Style(s.NoWrap(true))
							})

							ui.Row().Style(s.Margin(2, 0, 0, 0), s.Height(9), s.Justify(s.Center), s.Align(s.Center), s.Gap(3)).PassThrough(true).Children(func() {
								dc := min(len(d.Dots), 6)
								for k := range dc {
									ui.Box().Style(s.Width(9), s.Height(9), s.Radius(4.5), s.Background(rgbColor(d.Dots[k]))).PassThrough(true)
								}
							})
						})
					}
				})
			}
		})

		// Hairline divider.
		ui.Box().Style(s.Width(innerW), s.Height(1), s.Background(whiteAlpha(opaLine)))

		// Event lists.
		ui.Column().Style(s.Width(innerW), s.Padding(10, 0, 0, 0)).Children(func() {
			labelText(cal.Heading, 12.5, 600, colMuted).Style(s.Width(innerW), s.Height(22), s.LetterSpacing(0.3), s.SingleLine(true))
			if len(cal.Events) == 0 {
				labelText("No events", 13.5, 400, colMuted).Style(s.Width(innerW), s.Height(26))
			} else {
				buildCalendarEventRows(innerW, cal.Events)
			}

			if len(cal.Upcoming) > 0 {
				labelText("NEXT", 12.5, 600, colMuted).Style(s.Width(innerW), s.Height(30), s.Padding(10, 0, 0, 0), s.LetterSpacing(0.3))
				buildCalendarEventRows(innerW, cal.Upcoming)
			}
		})
	})
}

func (p *Panel) buildCalArrowBtn(key, glyph string, onClick func()) {
	btn := ui.Box().Key(key).Style(
		s.Width(36), s.Height(36), s.Radius(18),
		s.Background(whiteAlpha(opaWell)),
		s.Align(s.Center), s.Justify(s.Center),
		pressedCardStyle(hairlineW),
	)
	btn.OnClick(func() {
		onClick()
	})
	btn.Children(func() { iconText(glyph, 22, colText) })
}

func buildCalendarEventRows(innerW float32, rows []view.EventRowView) {
	for _, ev := range rows {
		ui.Row().Style(s.Width(innerW), s.Padding(5, 0), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Box().Style(s.Width(4), s.Height(36), s.Radius(2), s.Background(rgbColor(ev.Color)))
			ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
				labelText(ev.Summary, 16, 500, colText).Style(s.Width(s.Fill), s.SingleLine(true))
				labelText(ev.Detail, 12.5, 400, colMuted).Style(s.Width(s.Fill), s.SingleLine(true))
			})
		})
	}
}
