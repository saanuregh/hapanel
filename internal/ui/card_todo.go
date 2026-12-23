package ui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildTodoCard(page, section, cardIdx int, width float32, td view.TodoView) {
	const pad float32 = 14
	const rowInset float32 = 6
	cardPad := pad - rowInset
	innerW := max(float32(60), width-2*pad)
	rowW := innerW + 2*rowInset

	card := styleCard(ui.Column().Key(fmt.Sprintf("todo-%d-%d-%d", page, section, cardIdx)).
		Style(s.Width(width), s.Padding(12, cardPad, 8, cardPad)))

	card.Children(func() {
		// Header row.
		ui.Row().Style(s.Width(rowW), s.Height(36), s.Padding(0, rowInset), s.Align(s.Center), s.Gap(4)).Children(func() {
			iconText(mdiTodoHdr, 20, colMuted).Style(s.Width(28))
			labelText(td.Title, 18, 600, colText).Style(s.Grow(1), s.SingleLine(true))
			labelText(td.Open, 13.5, 500, colMuted).Style(s.SingleLine(true))
		})

		if len(td.Items) == 0 {
			ui.Row().Style(s.Width(rowW), s.Height(40), s.Padding(0, rowInset), s.Align(s.Center), s.Gap(10)).Children(func() {
				iconText(mdiCheckCirc, 22, colGood)
				labelText("Nothing to do", 16, 500, colMuted)
			})
			return
		}

		for i, item := range td.Items {
			p.buildTodoRow(page, section, cardIdx, i, rowW, innerW, rowInset, item)
		}
	})
}

func (p *Panel) buildTodoRow(page, section, cardIdx, i int, rowW, innerW, rowInset float32, item view.TodoRowView) {
	const rowH float32 = 50
	const chkSz float32 = 24

	clickable := !item.Ticked && item.Action != view.ActionBusy && item.UID != ""
	attrs := []s.Attr{s.Width(rowW), s.Height(rowH), s.Radius(10)}
	if item.Action == view.ActionError {
		attrs = append(attrs,
			s.Background(rgbAlpha(rgbBad, 0x20)),
			s.BorderWidth(hairlineW),
			s.BorderColor(rgbAlpha(rgbBad, opaErrBdr)),
		)
	}
	if clickable {
		attrs = append(attrs, pressedCardStyle(hairlineW))
	}
	row := ui.Box().Key(fmt.Sprintf("item-%s-%d", item.UID, i)).Style(attrs...)

	if clickable {
		uid := item.UID
		row.OnClick(func() {
			p.emit(view.Event{
				Kind: view.EventCardAction, Page: page, Section: section, Card: cardIdx,
				Name: "done", Value: uid,
			})
		})
	}

	row.Children(func() {
		if i > 0 {
			ui.Box().Style(s.Position(s.Absolute), s.Left(rowInset), s.Top(0), s.Width(innerW), s.Height(1), s.Background(whiteAlpha(opaWell))).PassThrough(true)
		}

		ui.Row().Style(s.Position(s.Absolute), s.Left(rowInset), s.Top(0), s.Width(innerW), s.Height(rowH), s.Align(s.Center), s.Gap(12)).PassThrough(true).Children(func() {
			chkAttrs := []s.Attr{
				s.Width(chkSz), s.Height(chkSz), s.Radius(chkSz / 2),
				s.Align(s.Center), s.Justify(s.Center),
			}
			switch item.Action {
			case view.ActionError:
				chkAttrs = append(chkAttrs, s.BorderWidth(2), s.BorderColor(colBad))
			case view.ActionBusy:
			default:
				if item.Ticked {
					chkAttrs = append(chkAttrs, s.Background(colGood))
				} else {
					chkAttrs = append(chkAttrs, s.BorderWidth(2), s.BorderColor(colMuted))
				}
			}
			chk := ui.Box().Style(chkAttrs...).PassThrough(true)
			switch item.Action {
			case view.ActionBusy:
				p.drawBusySpinner(chk, 22, 2.4, colGood)
			case view.ActionError:
				chk.Children(func() { iconText(mdiError, 15, colBad) })
			default:
				if item.Ticked {
					chk.Children(func() { iconText(mdiCheck, 16, colBackground) })
				}
			}

			ui.Column().Style(s.Grow(1), s.Gap(1)).PassThrough(true).Children(func() {
				sumCol := colText
				if item.Ticked {
					sumCol = colMuted
				}
				labelText(item.Summary, 16, 500, sumCol).Style(s.Width(s.Fill), s.SingleLine(true))
				if item.Due != "" {
					dueCol := colMuted
					if item.Late && !item.Ticked {
						dueCol = colBad
						if item.Action == view.ActionError {
							dueCol = colErrorText
						}
					}
					labelText(item.Due, 12.5, 400, dueCol).Style(s.Width(s.Fill), s.SingleLine(true))
				}
			})
		})
	})
}
