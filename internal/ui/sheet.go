package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/style"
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
	scroll         *ui.ScrollState
	sliderPressing bool
	sliderDragged  float32
}

func (p *Panel) updateSheetState(open bool, s view.SheetView) bool {
	now := p.animNow()
	if p.sheet.scroll == nil {
		p.sheet.scroll = ui.NewScrollState()
	}
	wasOpen := p.sheet.open
	if !open {
		p.sheet.open = false
		p.sheet.sliderPressing = false
		p.sheet.entityKey = ""
		p.sheet.scroll.ScrollTo(0, 0)
		return wasOpen
	}
	key := fmt.Sprintf("%d:%s", s.Kind, s.Name)
	structureChanged := !wasOpen || key != p.sheet.entityKey
	if !wasOpen {
		p.sheet.openAt = now
		p.sheet.scroll.ScrollTo(0, 0)
		p.sheet.sliderPressing = false
	} else if key != p.sheet.entityKey {
		p.sheet.scroll.ScrollTo(0, 0)
		p.sheet.sliderPressing = false
	}
	p.sheet.open = true
	p.sheet.entityKey = key
	p.sheet.data = s
	return structureChanged
}

func (p *Panel) sheetAnimating(now time.Time) bool {
	if !p.sheet.open {
		return false
	}
	elapsed := now.Sub(p.sheet.openAt)
	return elapsed >= 0 && elapsed < sheetSlideDuration
}

func (p *Panel) sheetTransition() (scrimAlpha, slideOffset float32) {
	elapsed := p.animNow().Sub(p.sheet.openAt)
	scrimT := float32(1)
	slideT := float32(1)
	if elapsed < sheetScrimDuration {
		scrimT = ui.EaseOut(clamp01(float32(elapsed) / float32(sheetScrimDuration)))
	}
	if elapsed < sheetSlideDuration {
		slideT = ui.EaseOut(clamp01(float32(elapsed) / float32(sheetSlideDuration)))
	}
	return (153.0 / 255.0) * scrimT, 48.0 * (1.0 - slideT)
}

func (p *Panel) buildSheetOverlay(sizeReader ui.Reader[ui.Size]) {
	ui.Dynamic(func() {
		_ = p.sheetOpenVer.Get()
		if !p.sheet.open {
			return
		}
		winW, winH := p.resolveSize(sizeReader)
		kind := p.sheet.data.Kind

		if !p.headless && p.sheetAnimating(p.animNow()) {
			ui.OnFrame(func(ui.Frame) bool {
				bump(&p.sheetAnimVer)
				return p.sheetAnimating(p.animNow())
			})
		}

		const padH float32 = 18
		innerW := max(float32(120), winW-2*padH)
		maxPanelH := max(float32(160), winH-70)

		ui.Overlay(func() {
			scrim := ui.Column().Key("sheet-scrim").
				Style(
					style.Position(style.Absolute),
					style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
					style.Justify(style.End), style.Align(style.Stretch),
					style.Background(func() style.Color {
						_ = p.sheetAnimVer.Get()
						alpha, _ := p.sheetTransition()
						return colScrim.Alpha(alpha)
					}),
				).Modal()

			// Touching anywhere inside the modal sheet resets the idle/backlight timer.
			scrim.OnPressInside(func() {
				p.emit(view.Event{Kind: view.EventTouched})
			})

			scrim.OverlayShortcut(0, ui.KeyEscape, func() {
				p.closeSheetFromUI()
			})
			scrim.OverlayShortcut(0, ui.KeyVolumeUp, func() {
				p.emit(view.Event{Kind: view.EventVolumeStep, Index: 1})
			})
			scrim.OverlayShortcut(0, ui.KeyVolumeDown, func() {
				p.emit(view.Event{Kind: view.EventVolumeStep, Index: -1})
			})
			scrim.OverlayShortcut(0, ui.KeyMute, func() {
				p.emit(view.Event{Kind: view.EventVolumeToggleMute})
			})

			scrim.Children(func() {
				// Click-catcher filling the scrim above the drawer so tapping outside
				// closes on click release without leaking the tap to cards underneath.
				backdrop := ui.Box().Key("sheet-backdrop").Style(
					style.Grow(1),
					style.Width(style.Fill),
				)
				backdrop.OnClick(func() {
					p.closeSheetFromUI()
				})

				// Use style.Top (integer layout offset) rather than LivePose so the
				// sheet's children stay untransformed and opaque occlusion culling
				// stays active during the 180ms open slide (~3.5x faster on CPU DRM).
				drawer := ui.Column().Key("sheet-panel").
					Style(
						style.Width(winW),
						style.MaxHeight(maxPanelH),
						style.Top(func() float32 {
							_ = p.sheetAnimVer.Get()
							_, offset := p.sheetTransition()
							return offset
						}),
						style.Background(colSheet),
						style.BorderWidth(1),
						style.BorderColor(whiteAlpha(opaLine)),
						style.Overflow(style.Clip),
						style.Radius(28, 28, 0, 0),
					)

				drawer.Children(func() {
					scroller := ui.ScrollView().Key("sheet-scroll").
						TrackScroll(p.sheet.scroll).
						Style(style.Width(winW), style.MaxHeight(maxPanelH-14), style.Margin(14, 0, 0, 0))

					scroller.Children(func() {
						ui.Column().Style(style.Width(winW), style.Padding(0, padH, 36, padH), style.Gap(16)).Children(func() {
							// 40x5 grab handle.
							ui.Row().Style(style.Width(innerW), style.Height(5), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
								ui.Box().Style(style.Width(40), style.Height(5), style.Radius(2.5), style.Background(whiteAlpha(opaHandle)))
							})

							// Header row: 46px icon + name/since + 36px close button.
							ui.Dynamic(func() {
								_ = p.sheetVer.Get()
								p.buildSheetHeader(innerW, p.sheet.data)
							})

							// Big value & controls (non-weather).
							// Keep the brightness/fan slider persistent across in-place sheet
							// updates so HA state ticks never interrupt an active drag.
							if kind != look.SheetWeather {
								p.buildSheetBigValue(innerW)
								if kind == look.SheetLight || kind == look.SheetFan {
									p.buildSheetSlider(innerW)
								}
								ui.Dynamic(func() {
									_ = p.sheetVer.Get()
									p.buildSheetButtons(innerW, p.sheet.data)
								})
							}

							// History or weather body + detail key-value rows.
							ui.Dynamic(func() {
								_ = p.sheetVer.Get()
								s := p.sheet.data
								if s.Kind != look.SheetWeather {
									p.buildSheetHistory(innerW, s)
								} else {
									p.buildSheetWeather(innerW, s)
								}
								if len(s.Details) > 0 {
									p.buildSheetDetails(innerW, s)
								}
							})
						})
					})
				})
			})
		})
	})
}

func (p *Panel) closeSheetFromUI() {
	p.sheet.open = false
	p.sheet.sliderPressing = false
	bump(&p.sheetOpenVer)
	bump(&p.sheetVer)
	p.emit(view.Event{Kind: view.EventSheetClosed})
}

func (p *Panel) buildSheetHeader(innerW float32, s view.SheetView) {
	ui.Row().Style(style.Width(innerW), style.Align(style.Center), style.Gap(12)).Children(func() {
		bubbleBg := whiteAlpha(opaWell)
		icoCol := colMuted
		if s.On {
			bubbleBg = rgbAlpha(s.Accent, 56)
			icoCol = rgbColor(s.Accent)
		}
		bubble := ui.Box().Style(style.Width(46), style.Height(46), style.Radius(23), style.Background(bubbleBg), style.Align(style.Center), style.Justify(style.Center))
		bubble.Children(func() { iconText(s.Icon, 24, icoCol) })

		ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
			labelText(s.Name, 18, 600, colText).Style(style.Width(style.Fill), style.SingleLine(true))
			if s.ActionError != "" {
				labelText(s.ActionError, 13.5, 400, colErrorText).Style(style.Width(style.Fill), style.SingleLine(true))
			} else {
				labelText(s.Since, 13.5, 400, colMuted).Style(style.Width(style.Fill), style.SingleLine(true))
			}
		})

		cls := ui.Box().Key("sheet-close").Style(
			style.Width(36), style.Height(36), style.Radius(18),
			style.Background(whiteAlpha(opaBorder)),
			style.Align(style.Center), style.Justify(style.Center),
			pressedCardStyle(hairlineW),
		)
		cls.OnClick(func() {
			p.closeSheetFromUI()
		})
		cls.Children(func() { iconText(mdiClose, 20, colMuted) })
	})
}

func (p *Panel) buildSheetBigValue(innerW float32) {
	ui.Dynamic(func() {
		_ = p.sheetVer.Get()
		_ = p.sheetSliderVer.Get()
		s := p.sheet.data
		valText := s.Value
		if p.sheet.sliderPressing {
			valText = fmt.Sprintf("%d%%", int(math.Round(float64(p.sheet.sliderDragged)*100)))
		}
		valCol := colFaint
		if s.Available {
			valCol = colText
		}
		ui.Row().Style(style.Width(innerW), style.Align(style.Start), style.Gap(2)).Children(func() {
			labelText(valText, 46, 600, valCol).Style(style.LetterSpacing(-1.5), style.SingleLine(true))
			if s.Unit != "" && !p.sheet.sliderPressing {
				labelText(s.Unit, 18, 500, colMuted).Style(style.Padding(6, 0, 0, 0), style.SingleLine(true))
			}
		})
	})
}
