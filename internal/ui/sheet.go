package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/look"
	"github.com/saanuregh/hapanel/internal/view"
)

const (
	sheetSlideDuration = 180 * time.Millisecond
	sheetScrimDuration = 160 * time.Millisecond
)

type sheetUIState struct {
	open           bool
	data           view.SheetView
	openAt         time.Time
	entityKey      string
	scroll         ui.ScrollState
	sliderPressing bool
	sliderDragged  float32
}

func (p *Panel) updateSheetState(open bool, s view.SheetView) {
	now := p.animNow()
	if !open {
		p.sheet.open = false
		p.sheet.sliderPressing = false
		p.sheet.entityKey = ""
		p.sheet.scroll = ui.ScrollState{}
		return
	}
	wasOpen := p.sheet.open
	key := fmt.Sprintf("%d:%s", s.Kind, s.Name)
	if !wasOpen {
		p.sheet.openAt = now
		p.sheet.scroll = ui.ScrollState{}
		p.sheet.sliderPressing = false
	} else if key != p.sheet.entityKey {
		p.sheet.scroll = ui.ScrollState{}
		p.sheet.sliderPressing = false
	}
	p.sheet.open = true
	p.sheet.entityKey = key
	p.sheet.data = s
}

func (p *Panel) sheetAnimating(now time.Time) bool {
	if !p.sheet.open {
		return false
	}
	elapsed := now.Sub(p.sheet.openAt)
	return elapsed >= 0 && elapsed < sheetSlideDuration
}

func (p *Panel) buildSheetOverlay(c *ui.Context, winW, winH float32) {
	if !p.sheet.open {
		return
	}
	s := p.sheet.data
	now := p.animNow()
	elapsed := now.Sub(p.sheet.openAt)

	// Open transition: scrim fade (160ms) + drawer lift (180ms).
	scrimT := float32(1)
	slideT := float32(1)
	if elapsed < sheetScrimDuration {
		scrimT = ui.EaseOut(clamp01(float32(elapsed) / float32(sheetScrimDuration)))
	}
	if elapsed < sheetSlideDuration {
		slideT = ui.EaseOut(clamp01(float32(elapsed) / float32(sheetSlideDuration)))
		if !p.headless {
			c.AnimationFrame()
		}
	}

	scrimAlpha := (153.0 / 255.0) * scrimT
	slideOffset := 48.0 * (1.0 - slideT)

	const padH float32 = 18
	innerW := max(float32(120), winW-2*padH)
	maxPanelH := max(float32(160), winH-70)

	ui.Overlay(c, func() {
		scrim := ui.Column(c.Key("sheet-scrim")).
			Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Justify(ui.End).AlignItems(ui.Stretch).
			Background(colScrim.Alpha(scrimAlpha)).Modal()

		if scrim.OverlayShortcut(0, ui.KeyEscape) {
			p.closeSheetFromUI()
		}
		if scrim.OverlayShortcut(0, ui.KeyVolumeUp) {
			p.emit(view.Event{Kind: view.EventVolumeStep, Index: 1})
		}
		if scrim.OverlayShortcut(0, ui.KeyVolumeDown) {
			p.emit(view.Event{Kind: view.EventVolumeStep, Index: -1})
		}
		if scrim.OverlayShortcut(0, ui.KeyMute) {
			p.emit(view.Event{Kind: view.EventVolumeToggleMute})
		}

		scrim.Children(func() {
			drawer := ui.Column(c.Key("sheet-panel")).
				Width(winW).MaxHeight(maxPanelH).
				Top(slideOffset).
				Radius(28, 28, 0, 0).
				Background(colSheet).
				Border(1, whiteAlpha(opaLine)).
				Clip()

			if drawer.PressedOutside() {
				p.closeSheetFromUI()
			}

			drawer.Children(func() {
				scroller := ui.Scroll(c.Key("sheet-scroll")).
					TrackScroll(&p.sheet.scroll).
					Width(winW).MaxHeight(maxPanelH-14).
					Margin(14, 0, 0, 0)

				scroller.Children(func() {
					ui.Column(c).Width(winW).Padding(0, padH, 36, padH).Gap(16).Children(func() {
						// 40x5 grab handle.
						ui.Row(c).Size(innerW, 5).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(40, 5).Radius(2.5).Background(whiteAlpha(opaHandle))
						})

						// Header row: 46px icon + name/since + 36px close button.
						p.buildSheetHeader(c, innerW, s)

						// Big value & controls (non-weather).
						if s.Kind != look.SheetWeather {
							p.buildSheetBigValue(c, innerW, s)
							p.buildSheetControls(c, innerW, s)
						}

						// History or weather body.
						if s.Kind != look.SheetWeather {
							p.buildSheetHistory(c, innerW, s)
						} else {
							p.buildSheetWeather(c, innerW, s)
						}

						// Detail key-value rows.
						if len(s.Details) > 0 {
							p.buildSheetDetails(c, innerW, s)
						}
					})
				})
			})
		})
	})
}

func (p *Panel) closeSheetFromUI() {
	p.sheet.open = false
	p.sheet.sliderPressing = false
	p.emit(view.Event{Kind: view.EventSheetClosed})
}

func (p *Panel) buildSheetHeader(c *ui.Context, innerW float32, s view.SheetView) {
	ui.Row(c).Width(innerW).AlignItems(ui.Center).Gap(12).Children(func() {
		bubble := ui.Box(c).Size(46, 46).Radius(23).Center()
		icoCol := colMuted
		if s.On {
			bubble.Background(rgbAlpha(s.Accent, 56))
			icoCol = rgbColor(s.Accent)
		} else {
			bubble.Background(whiteAlpha(opaWell))
		}
		bubble.Children(func() { iconText(c, s.Icon, 24, icoCol) })

		ui.Column(c).Grow(1).Gap(2).Children(func() {
			labelText(c, s.Name, 18, 600, colText).FillWidth().SingleLine()
			if s.ActionError != "" {
				labelText(c, s.ActionError, 13.5, 400, colErrorText).FillWidth().SingleLine()
			} else {
				labelText(c, s.Since, 13.5, 400, colMuted).FillWidth().SingleLine()
			}
		})

		cls := ui.Box(c.Key("sheet-close")).Size(36, 36).Radius(18).
			Background(whiteAlpha(opaBorder)).Center()
		if cls.Clicked() {
			p.closeSheetFromUI()
		}
		if cls.Pressed() {
			cls.Background(whiteAlpha(opaPressed)).Border(hairlineW, whiteAlpha(opaPressedBdr))
		}
		cls.Children(func() { iconText(c, mdiClose, 20, colMuted) })
	})
}

func (p *Panel) buildSheetBigValue(c *ui.Context, innerW float32, s view.SheetView) {
	valText := s.Value
	if p.sheet.sliderPressing {
		valText = fmt.Sprintf("%d%%", int(math.Round(float64(p.sheet.sliderDragged)*100)))
	}
	valCol := colFaint
	if s.Available {
		valCol = colText
	}
	ui.Row(c).Width(innerW).AlignItems(ui.Start).Gap(2).Children(func() {
		labelText(c, valText, 46, 600, valCol).LetterSpacing(-1.5).SingleLine()
		if s.Unit != "" && !p.sheet.sliderPressing {
			labelText(c, s.Unit, 18, 500, colMuted).Padding(6, 0, 0, 0).SingleLine()
		}
	})
}
