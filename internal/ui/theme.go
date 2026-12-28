// Package ui renders hapanel's dark-theme wall panel interface using MyGo's
// pure-Go native UI and direct Linux DRM/KMS backend.
package ui

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/assets"
	"github.com/saanuregh/hapanel/internal/look"
	"github.com/saanuregh/hapanel/internal/view"
)

const (
	fontFamilyText = "Inter"
	fontFamilyIcon = "MDI"
)

func init() {
	for _, ttf := range assets.InterFonts {
		if err := ui.RegisterFont(ttf, fontFamilyText); err != nil {
			panic(fmt.Sprintf("hapanel: register Inter font: %v", err))
		}
	}
	if err := ui.RegisterFont(assets.IconsTTF, fontFamilyIcon); err != nil {
		panic(fmt.Sprintf("hapanel: register MDI icon font: %v", err))
	}
}

// Theme colour tokens matching the original LVGL dark theme.
const (
	rgbBackground  look.RGB = 0x060709
	rgbText        look.RGB = 0xf3f4f7
	rgbMuted       look.RGB = 0xbcc3ce
	rgbFaint       look.RGB = 0x5a606d
	rgbGood        look.RGB = 0x4cd68a
	rgbWarn        look.RGB = 0xffb547
	rgbBad         look.RGB = 0xff5c5c
	rgbBright      look.RGB = 0xffffff
	rgbPrimary     look.RGB = 0x03a9f4
	rgbOnAccent    look.RGB = 0x101114
	rgbSheet       look.RGB = 0x14151b
	rgbScrim       look.RGB = 0x000000
	rgbWarnSurface look.RGB = 0x2a2214
	rgbDot         look.RGB = 0x6b7080
	rgbRain        look.RGB = 0x7cc4ff
	rgbRainText    look.RGB = 0xa8d8ff
	rgbRainBar     look.RGB = 0x5aa9ff
)

var (
	colBackground  = rgbColor(rgbBackground)
	colText        = rgbColor(rgbText)
	colMuted       = rgbColor(rgbMuted)
	colFaint       = rgbColor(rgbFaint)
	colGood        = rgbColor(rgbGood)
	colWarn        = rgbColor(rgbWarn)
	colBad         = rgbColor(rgbBad)
	colBright      = rgbColor(rgbBright)
	colPrimary     = rgbColor(rgbPrimary)
	colOnAccent    = rgbColor(rgbOnAccent)
	colSheet       = rgbColor(rgbSheet)
	colScrim       = rgbColor(rgbScrim)
	colWarnSurface = rgbColor(rgbWarnSurface)
	colDot         = rgbColor(rgbDot)
	colRain        = rgbColor(rgbRain)
	colRainText    = rgbColor(rgbRainText)
	colRainBar     = rgbColor(rgbRainBar)
	colErrorText   = rgbColor(mixRGB(rgbBad, rgbBright, 0.25))
)

// White wash opacities (0..255).
const (
	opaWash       uint8 = 0x06
	opaGrid       uint8 = 0x0a
	opaWell       uint8 = 0x0c
	opaLine       uint8 = 0x14
	opaBorder     uint8 = 0x18
	opaCard       uint8 = 0x1a
	opaPressed    uint8 = 0x3a
	opaPressedBdr uint8 = 0x68
	opaBusyBdr    uint8 = 0x36
	opaErrBg      uint8 = 0x22
	opaErrBdr     uint8 = 0xb0
	opaTrack      uint8 = 0x26
	opaHandle     uint8 = 0x30
)

// Logical layout metrics (DIPs).
const (
	marginLogical float32 = 12
	gapLogical    float32 = 8
	radiusLogical float32 = 20
	stripLogical  float32 = 36
	hairlineW     float32 = 0.75
)

// MDI UTF-8 glyphs used across cards, sheets, and chrome.
const (
	mdiAlert      = "\U000F05AA" // wifi-off
	mdiError      = "\U000F0028" // alert-circle
	mdiVolHigh    = "\U000F057E" // volume-high
	mdiVolMed     = "\U000F0580" // volume-medium
	mdiVolLow     = "\U000F057F" // volume-low
	mdiVolOff     = "\U000F0581" // volume-off
	mdiNight      = "\U000F0594" // weather-night
	mdiUmbrella   = "\U000F054A" // umbrella
	mdiSpeaker    = "\U000F04C3" // speaker
	mdiMusic      = "\U000F04C7" // spotify / music
	mdiPrev       = "\U000F04AE" // skip-previous
	mdiPause      = "\U000F03E4" // pause
	mdiPlay       = "\U000F040A" // play
	mdiNext       = "\U000F04AD" // skip-next
	mdiCalendar   = "\U000F0E17" // calendar
	mdiChevLeft   = "\U000F0141" // chevron-left
	mdiChevRight  = "\U000F0142" // chevron-right
	mdiTodoHdr    = "\U000F08A8" // clipboard-check-outline
	mdiCheckCirc  = "\U000F05E1" // check-circle-outline
	mdiCheck      = "\U000F012C" // check
	mdiClose      = "\U000F0156" // close
	mdiBrightness = "\U000F00DF" // brightness-6
	mdiFan        = "\U000F0210" // fan
	mdiPower      = "\U000F0425" // power
)

func rgbColor(rgb look.RGB) style.Color {
	return style.RGB(uint8(rgb>>16), uint8(rgb>>8), uint8(rgb))
}

func rgbAlpha(rgb look.RGB, a uint8) style.Color {
	return style.RGBA(uint8(rgb>>16), uint8(rgb>>8), uint8(rgb), float32(a)/255.0)
}

func whiteAlpha(a uint8) style.Color {
	return style.RGBA(255, 255, 255, float32(a)/255.0)
}

func mixRGB(a, b look.RGB, factor float32) look.RGB {
	if factor <= 0 {
		return a & 0x00ffffff
	}
	if factor >= 1 {
		return b & 0x00ffffff
	}
	mix := func(ca, cb uint32) uint32 {
		v := math.Round(float64(ca) + float64(int32(cb)-int32(ca))*float64(factor))
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint32(v)
	}
	r := mix(uint32((a>>16)&0xff), uint32((b>>16)&0xff))
	g := mix(uint32((a>>8)&0xff), uint32((b>>8)&0xff))
	bl := mix(uint32(a&0xff), uint32(b&0xff))
	return look.RGB((r << 16) | (g << 8) | bl)
}

func dimRGB(rgb look.RGB, scale float32) look.RGB {
	r := uint32(math.Round(float64((rgb>>16)&0xff) * float64(scale)))
	g := uint32(math.Round(float64((rgb>>8)&0xff) * float64(scale)))
	b := uint32(math.Round(float64(rgb&0xff) * float64(scale)))
	return look.RGB((min(r, 255) << 16) | (min(g, 255) << 8) | min(b, 255))
}

func clampVolume(vol int) int {
	if vol < 0 {
		return 0
	}
	if vol > 100 {
		return 100
	}
	return vol
}

func volumeGlyph(vol int, nightMuted bool) string {
	if nightMuted || vol <= 0 {
		return mdiVolOff
	}
	if vol <= 33 {
		return mdiVolLow
	}
	if vol <= 66 {
		return mdiVolMed
	}
	return mdiVolHigh
}

func volumeIconColor(vol int, nightMuted bool) style.Color {
	if nightMuted {
		return colWarn
	}
	if vol > 0 {
		return colBright
	}
	return colMuted
}

func applyDarkTheme() {
	c := ui.Current()
	t := *c.Theme()
	t.Font = fontFamilyText
	t.Background = colBackground
	t.Surface = whiteAlpha(opaCard)
	t.SurfaceHover = whiteAlpha(opaPressed)
	t.Border = whiteAlpha(opaBorder)
	t.Text = colText
	t.TextMuted = colMuted
	t.Accent = colPrimary
	t.AccentText = colOnAccent
	t.Danger = colBad
	t.Radius = radiusLogical
	t.ScrollbarWidth = 0
	c.SetTheme(&t)
}

func labelText(s string, size float32, weight int, col style.Color) ui.Element {
	return ui.Text(s).Style(style.Font(fontFamilyText), style.FontSize(size), style.FontWeight(style.Weight(weight)), style.TextColor(col))
}

func iconText(glyph string, size float32, col style.Color) ui.Element {
	return ui.Text(glyph).Style(style.Font(fontFamilyIcon), style.FontSize(size), style.FontWeight(400), style.TextColor(col), style.NoWrap(true))
}

func styleCard(e ui.Element) ui.Element {
	return e.Style(
		style.Background(whiteAlpha(opaCard)),
		style.BorderWidth(hairlineW),
		style.BorderColor(whiteAlpha(opaBorder)),
		style.Radius(radiusLogical),
	)
}

func pressedCardStyle(bdrW float32) style.Attr {
	return style.Pressed(
		style.Background(whiteAlpha(opaPressed)),
		style.BorderWidth(max(bdrW, hairlineW)),
		style.BorderColor(whiteAlpha(opaPressedBdr)),
	)
}

func applyActionCardSurface(e ui.Element, action view.ActionState, interactive bool, restBg, restBdr style.Color, restBdrW float32) {
	var attrs []style.Attr
	switch action {
	case view.ActionError:
		attrs = append(attrs,
			style.Background(rgbAlpha(rgbBad, opaErrBg)),
			style.BorderWidth(max(restBdrW, hairlineW)),
			style.BorderColor(rgbAlpha(rgbBad, opaErrBdr)),
		)
	case view.ActionBusy:
		if restBg != (style.Color{}) {
			attrs = append(attrs, style.Background(restBg))
		}
		attrs = append(attrs,
			style.BorderWidth(max(restBdrW, hairlineW)),
			style.BorderColor(whiteAlpha(opaBusyBdr)),
		)
	default:
		if restBg != (style.Color{}) {
			attrs = append(attrs, style.Background(restBg))
		}
		if restBdrW > 0 && restBdr != (style.Color{}) {
			attrs = append(attrs,
				style.BorderWidth(restBdrW),
				style.BorderColor(restBdr),
			)
		}
	}
	if interactive {
		attrs = append(attrs, pressedCardStyle(restBdrW))
	}
	if len(attrs) > 0 {
		e.Style(attrs...)
	}
}

// handleTapHold wires tap, 500ms press-and-hold (touch & mouse), and secondary-button hold on e
// without capturing touch drags that should pan surrounding scroll containers.
func handleTapHold(e ui.Element, canTap, canHold bool, onTap, onHold func()) {
	if !canTap && !canHold {
		return
	}
	c := ui.Current()
	var (
		mouseHeld   bool
		cancelTimer func()
	)
	stopTimer := func() {
		if cancelTimer != nil {
			cancelTimer()
			cancelTimer = nil
		}
	}
	ui.OnCleanup(stopTimer)

	if canHold && onHold != nil {
		// On touchscreens, MyGo's native OnLongPress enforces touch slop,
		// cancels the press highlight, and suppresses OnClick on finger lift.
		e.OnLongPress(func() {
			stopTimer()
			mouseHeld = false
			onHold()
		})
		e.OnMenuPress(func(ui.Point) {
			stopTimer()
			mouseHeld = false
			onHold()
		})
		// Desktop mouse / headless pointer hold fallback (cancelled on touch when
		// OnLongPress calls cancelPress -> OnPress(false) at 500ms).
		e.OnPress(func(down bool) {
			if down {
				mouseHeld = false
				stopTimer()
				cancelTimer = c.After(500*time.Millisecond, func() {
					cancelTimer = nil
					mouseHeld = true
					onHold()
				})
			} else {
				stopTimer()
			}
		})
	}
	if canTap && onTap != nil {
		e.OnClick(func() {
			stopTimer()
			if !mouseHeld {
				onTap()
			}
			mouseHeld = false
		})
	}
}

// drawSpinner paints a rotating 105° arc spinner inside r and requests frames while active.
func drawSpinner(p *ui.Painter, r ui.Rect, col style.Color, stroke float32, now time.Time, headless bool) {
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	rad := min(r.W, r.H)/2 - stroke/2
	if rad <= 1 {
		return
	}

	// Track ring.
	var track ui.Path
	track.Circle(cx, cy, rad)
	p.StrokePath(&track, stroke, whiteAlpha(opaTrack))

	// Rotating 105-degree indicator arc (900ms period).
	phase := float64(now.UnixMilli()%900) / 900.0
	startDeg := phase*360.0 - 90.0
	const sweepDeg = 105.0
	const steps = 16
	var arc ui.Path
	for i := 0; i <= steps; i++ {
		ang := (startDeg + sweepDeg*float64(i)/float64(steps)) * math.Pi / 180.0
		x := cx + rad*float32(math.Cos(ang))
		y := cy + rad*float32(math.Sin(ang))
		if i == 0 {
			arc.MoveTo(x, y)
		} else {
			arc.LineTo(x, y)
		}
	}
	p.StrokePath(&arc, stroke, col)
	if !headless {
		p.AnimationFrameRate(30)
	}
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
