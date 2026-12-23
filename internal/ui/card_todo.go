package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

func (p *Panel) buildTodoCard(c *ui.Context, page, section, cardIdx int, width float32, td view.TodoView) {
	const pad float32 = 14
	const rowInset float32 = 6
	cardPad := pad - rowInset
	innerW := max(float32(60), width-2*pad)
	rowW := innerW + 2*rowInset

	card := styleCard(ui.Column(c.Key(fmt.Sprintf("todo-%d-%d-%d", page, section, cardIdx))).
		Width(width).Padding(12, cardPad, 8, cardPad))

	card.Children(func() {
		// Header row.
		ui.Row(c).Size(rowW, 36).Padding(0, rowInset).AlignItems(ui.Center).Gap(4).Children(func() {
			iconText(c, mdiTodoHdr, 20, colMuted).Width(28)
			labelText(c, td.Title, 18, 600, colText).Grow(1).SingleLine()
			labelText(c, td.Open, 13.5, 500, colMuted).SingleLine()
		})

		if len(td.Items) == 0 {
			ui.Row(c).Size(rowW, 40).Padding(0, rowInset).AlignItems(ui.Center).Gap(10).Children(func() {
				iconText(c, mdiCheckCirc, 22, colGood)
				labelText(c, "Nothing to do", 16, 500, colMuted)
			})
			return
		}

		for i, item := range td.Items {
			p.buildTodoRow(c, page, section, cardIdx, i, rowW, innerW, rowInset, item)
		}
	})
}

func (p *Panel) buildTodoRow(c *ui.Context, page, section, cardIdx, i int, rowW, innerW, rowInset float32, item view.TodoRowView) {
	const rowH float32 = 50
	const chkSz float32 = 24

	clickable := !item.Ticked && item.Action != view.ActionBusy && item.UID != ""
	row := ui.Box(c.Key(fmt.Sprintf("item-%s-%d", item.UID, i))).Size(rowW, rowH).Radius(10)

	if clickable && row.Clicked() {
		p.emit(view.Event{
			Kind: view.EventCardAction, Page: page, Section: section, Card: cardIdx,
			Name: "done", Value: item.UID,
		})
	}
	if clickable && row.Pressed() {
		row.Background(whiteAlpha(opaPressed)).Border(hairlineW, whiteAlpha(opaPressedBdr))
	} else if item.Action == view.ActionError {
		row.Background(rgbAlpha(rgbBad, 0x20)).Border(hairlineW, rgbAlpha(rgbBad, opaErrBdr))
	}

	row.Children(func() {
		if i > 0 {
			ui.Box(c).Absolute().Left(rowInset).Top(0).Size(innerW, 1).Background(whiteAlpha(opaWell)).PassThrough()
		}

		ui.Row(c).Absolute().Left(rowInset).Top(0).Size(innerW, rowH).
			AlignItems(ui.Center).Gap(12).PassThrough().Children(func() {
			chk := ui.Box(c).Size(chkSz, chkSz).Radius(chkSz / 2).Center().PassThrough()
			switch item.Action {
			case view.ActionBusy:
				p.drawBusySpinner(chk, 22, 2.4, colGood)
			case view.ActionError:
				chk.Border(2, colBad).Children(func() {
					iconText(c, mdiError, 15, colBad)
				})
			default:
				if item.Ticked {
					chk.Background(colGood).Children(func() {
						iconText(c, mdiCheck, 16, colBackground)
					})
				} else {
					chk.Border(2, colMuted)
				}
			}

			ui.Column(c).Grow(1).Gap(1).PassThrough().Children(func() {
				sumCol := colText
				if item.Ticked {
					sumCol = colMuted
				}
				labelText(c, item.Summary, 16, 500, sumCol).FillWidth().SingleLine()
				if item.Due != "" {
					dueCol := colMuted
					if item.Late && !item.Ticked {
						dueCol = colBad
						if item.Action == view.ActionError {
							dueCol = colErrorText
						}
					}
					labelText(c, item.Due, 12.5, 400, dueCol).FillWidth().SingleLine()
				}
			})
		})
	})
}
