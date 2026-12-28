package ui

import (
	"fmt"
	"math"
	"reflect"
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
	slideAnim      *ui.Animated
	scrimAnim      *ui.Animated
	sliderPressing bool
	sliderPending  bool
	sliderDragged  float32
}

func (p *Panel) updateSheetState(open bool, s view.SheetView) (structureChanged, dataChanged bool) {
	now := p.animNow()
	if p.sheet.scroll == nil {
		p.sheet.scroll = ui.NewScrollState()
	}
	wasOpen := p.sheet.open
	if !open {
		p.sheet.open = false
		p.sheet.sliderPressing = false
		p.sheet.sliderPending = false
		p.sheet.entityKey = ""
		p.sheet.slideAnim = nil
		p.sheet.scrimAnim = nil
		p.sheet.scroll.ScrollTo(0, 0)
		return wasOpen, wasOpen
	}
	key := fmt.Sprintf("%d:%s", s.Kind, s.Name)
	structureChanged = !wasOpen || key != p.sheet.entityKey
	prevData := p.sheet.data
	prevPending := p.sheet.sliderPending
	if !wasOpen {
		p.sheet.openAt = now
		p.sheet.slideAnim = nil
		p.sheet.scrimAnim = nil
		p.sheet.scroll.ScrollTo(0, 0)
		p.sheet.sliderPressing = false
		p.sheet.sliderPending = false
	} else if key != p.sheet.entityKey {
		p.sheet.scroll.ScrollTo(0, 0)
		p.sheet.sliderPressing = false
		p.sheet.sliderPending = false
	} else if p.sheet.sliderPending {
		// Clear optimistic release hold once HA reports updated state, acks a
		// busy level command, or rolls back on error.
		if s.LevelAction == view.ActionError ||
			s.Level != prevData.Level ||
			s.On != prevData.On ||
			(prevData.LevelAction == view.ActionBusy && s.LevelAction == view.ActionNone) {
			p.sheet.sliderPending = false
		}
	}
	p.sheet.open = true
	p.sheet.entityKey = key
	p.sheet.data = s
	if structureChanged || p.sheet.sliderPending != prevPending {
		return structureChanged, true
	}
	return false, !reflect.DeepEqual(prevData, s)
}

func (p *Panel) sheetAnimating(now time.Time) bool {
	if !p.sheet.open {
		return false
	}
	if p.sheet.slideAnim != nil || p.sheet.scrimAnim != nil {
		if p.sheet.slideAnim != nil && !p.sheet.slideAnim.Settled() {
			return true
		}
		if p.sheet.scrimAnim != nil && !p.sheet.scrimAnim.Settled() {
			return true
		}
		return false
	}
	elapsed := now.Sub(p.sheet.openAt)
	return elapsed >= 0 && elapsed < sheetSlideDuration
}

func (p *Panel) buildSheetOverlay(sizeReader ui.Reader[ui.Size]) {
	ui.Dynamic(func() {
		_ = p.sheetOpenVer.Get()
		if !p.sheet.open {
			return
		}
		winW, winH := p.resolveSize(sizeReader)
		kind := p.sheet.data.Kind

		// Drive the scrim fade and bottom-drawer lift with MyGo's compositor-only
		// LiveOpacity / LivePose + Animated values so the open animation triggers
		// zero layout, zero restyle, zero curve cache invalidation, and zero clip
		// mask re-rasterization on the GPU.
		scrimOpa := ui.NewAnimated(0, ui.Animation{Duration: sheetScrimDuration, Ease: ui.EaseOut})
		slideY := ui.NewAnimated(48, ui.Animation{Duration: sheetSlideDuration, Ease: ui.EaseOut})
		p.sheet.scrimAnim = scrimOpa
		p.sheet.slideAnim = slideY
		ui.OnCleanup(func() {
			if p.sheet.scrimAnim == scrimOpa {
				p.sheet.scrimAnim = nil
			}
			if p.sheet.slideAnim == slideY {
				p.sheet.slideAnim = nil
			}
		})
		if p.headless {
			scrimOpa.Set(1)
			slideY.Set(0)
		} else {
			// Start on the next vsync frame after Frame 1 completes cold sheet
			// layout, text shaping, and glyph atlas uploads so the slide starts
			// smoothly at t=0 without a first-frame jump.
			ui.OnFrame(func(ui.Frame) bool {
				scrimOpa.Set(1)
				slideY.Set(0)
				return false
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
				// Full-bleed dark scrim faded purely via LiveOpacity behind the drawer's
				// rounded top corners.
				ui.Box().Key("sheet-scrim-fill").Style(
					style.Position(style.Absolute),
					style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
					style.Background(colScrim.Alpha(153.0/255.0)),
					ui.LiveOpacity(scrimOpa),
				).PassThrough(true)

				// Click-catcher filling the scrim above the drawer so tapping outside
				// closes on click release without leaking the tap to cards underneath.
				backdrop := ui.Box().Key("sheet-backdrop").Style(
					style.Grow(1),
					style.Width(style.Fill),
				)
				backdrop.OnClick(func() {
					p.closeSheetFromUI()
				})

				// Keep Overflow(Clip) off drawer itself and place the rounded clip solely
				// on sheet-scroll (without top Margin cutting the 28px corners) so the GPU
				// evaluates the rounded clip analytically in the shader instead of
				// CPU-rasterizing a window-sized mask texture every frame.
				drawer := ui.Column().Key("sheet-panel").
					Style(
						style.Width(winW),
						style.MaxHeight(maxPanelH),
						style.Background(colSheet),
						style.BorderWidth(1),
						style.BorderColor(whiteAlpha(opaLine)),
						style.Radius(28, 28, 0, 0),
						ui.LivePose(ui.AnimatedPose{Y: slideY}),
					)

				drawer.Children(func() {
					scroller := ui.ScrollView().Key("sheet-scroll").
						TrackScroll(p.sheet.scroll).
						Style(
							style.Width(style.Fill),
							style.MaxHeight(maxPanelH-2),
							style.Radius(27, 27, 0, 0),
						)

					scroller.Children(func() {
						ui.Column().Style(style.Width(winW), style.Padding(14, padH, 36, padH), style.Gap(16)).Children(func() {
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
	p.sheet.sliderPending = false
	p.sheet.entityKey = ""
	p.sheet.slideAnim = nil
	p.sheet.scrimAnim = nil
	if p.sheet.scroll != nil {
		p.sheet.scroll.ScrollTo(0, 0)
	}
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
		holding := p.sheet.sliderPressing || p.sheet.sliderPending
		if holding {
			valText = fmt.Sprintf("%d%%", int(math.Round(float64(p.sheet.sliderDragged)*100)))
		}
		valCol := colFaint
		if s.Available {
			valCol = colText
		}
		ui.Row().Style(style.Width(innerW), style.Align(style.Start), style.Gap(2)).Children(func() {
			labelText(valText, 46, 600, valCol).Style(style.LetterSpacing(-1.5), style.SingleLine(true))
			if s.Unit != "" && !holding {
				labelText(s.Unit, 18, 500, colMuted).Style(style.Padding(6, 0, 0, 0), style.SingleLine(true))
			}
		})
	})
}
