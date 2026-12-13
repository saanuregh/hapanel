// Package look holds pure-Go presentation rules for Home Assistant entities,
// weather, skies, calendars, to-do lists, media playback, and detail sheets.
package look

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// RGB is a packed 24-bit sRGB colour (0xRRGGBB).
type RGB uint32

// R returns the red channel.
func (c RGB) R() uint8 { return uint8(c >> 16) }

// G returns the green channel.
func (c RGB) G() uint8 { return uint8(c >> 8) }

// B returns the blue channel.
func (c RGB) B() uint8 { return uint8(c) }

// FromRGB packs red, green, and blue channels into an RGB value.
func FromRGB(r, g, b uint8) RGB {
	return RGB(uint32(r)<<16 | uint32(g)<<8 | uint32(b))
}

// Status colours mirroring the panel theme tokens.
const (
	Good  RGB = 0x4cd68a
	Warn  RGB = 0xffb547
	Amber RGB = 0xffc107
	Bad   RGB = 0xff5c5c
	Faint RGB = 0x5a606d
)

// EntityInfo is a pure-Go snapshot of a Home Assistant entity state.
type EntityInfo struct {
	State       string
	Attrs       map[string]any
	LastChanged float64
}

// Attr returns the raw attribute value if present.
func (e *EntityInfo) Attr(name string) (any, bool) {
	if e == nil || e.Attrs == nil {
		return nil, false
	}
	v, ok := e.Attrs[name]
	return v, ok
}

// Text returns a string attribute if present and of string type.
func (e *EntityInfo) Text(name string) (string, bool) {
	v, ok := e.Attr(name)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

// Number returns a numeric attribute as float64 if present.
func (e *EntityInfo) Number(name string) (float64, bool) {
	v, ok := e.Attr(name)
	if !ok {
		return 0, false
	}
	return asFloat64(v)
}

// Bool returns a boolean attribute if present.
func (e *EntityInfo) Bool(name string) (bool, bool) {
	v, ok := e.Attr(name)
	if !ok {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}

// Numeric parses the entity's state as a finite float64.
func (e *EntityInfo) Numeric() (float64, bool) {
	if e == nil {
		return 0, false
	}
	return Numeric(e.State)
}

func asFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		return n, true
	case float32:
		f := float64(n)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	default:
		return 0, false
	}
}

// Domain returns the entity domain prefix ("light.desk" -> "light").
func Domain(entityID string) string {
	d, _, ok := strings.Cut(entityID, ".")
	if !ok {
		return entityID
	}
	return d
}

// Numeric parses a string as a finite float64.
func Numeric(s string) (float64, bool) {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// Available reports whether an entity state is present and neither "unavailable" nor "unknown".
func Available(state *EntityInfo) bool {
	return state != nil && state.State != "unavailable" && state.State != "unknown"
}

// IsOn reports whether an entity is in an active/lit state.
func IsOn(state *EntityInfo) bool {
	if state == nil {
		return false
	}
	switch state.State {
	case "on", "open", "playing", "home", "heat", "cool", "heat_cool", "unlocked":
		return true
	default:
		return false
	}
}

// Active reports whether HA draws the entity in its active colour: available and
// not in an off-like state.
func Active(state *EntityInfo) bool {
	if !Available(state) {
		return false
	}
	switch state.State {
	case "off", "closed", "idle", "standby", "paused", "locked", "not_home", "docked":
		return false
	default:
		return true
	}
}

// ThemeColor resolves a tile card's HA theme colour name or "#rrggbb" hex colour.
func ThemeColor(name string) (RGB, bool) {
	switch name {
	case "accent", "orange":
		return 0xff9800, true
	case "red":
		return 0xf44336, true
	case "pink":
		return 0xe91e63, true
	case "purple":
		return 0x926bc7, true
	case "deep-purple":
		return 0x6e41ab, true
	case "indigo":
		return 0x3f51b5, true
	case "blue":
		return 0x2196f3, true
	case "light-blue":
		return 0x03a9f4, true
	case "cyan":
		return 0x00bcd4, true
	case "teal":
		return 0x009688, true
	case "green":
		return 0x4caf50, true
	case "light-green":
		return 0x8bc34a, true
	case "lime":
		return 0xcddc39, true
	case "yellow":
		return 0xffeb3b, true
	case "amber":
		return Amber, true
	case "deep-orange":
		return 0xff6f22, true
	case "brown":
		return 0x795548, true
	case "light-grey":
		return 0xbdbdbd, true
	case "grey":
		return 0x9e9e9e, true
	case "dark-grey":
		return 0x606060, true
	case "blue-grey":
		return 0x607d8b, true
	case "black":
		return 0x000000, true
	case "white":
		return 0xffffff, true
	default:
		digits, ok := strings.CutPrefix(name, "#")
		if !ok || len(digits) != 6 {
			return 0, false
		}
		v, err := strconv.ParseUint(digits, 16, 32)
		if err != nil {
			return 0, false
		}
		return RGB(v), true
	}
}

// Name returns the card's configured name, else the entity's friendly_name with
// a doubled phrase collapsed ("Fan Remote Fan Remote" -> "Fan Remote"), else entityID.
func Name(entityID, configured string, state *EntityInfo) string {
	if configured != "" {
		return configured
	}
	friendly, ok := state.Text("friendly_name")
	if !ok {
		return entityID
	}
	words := strings.Fields(friendly)
	half := len(words) / 2
	if len(words)%2 == 0 && half > 0 {
		doubled := true
		for i := range half {
			if words[i] != words[half+i] {
				doubled = false
				break
			}
		}
		if doubled {
			return strings.Join(words[:half], " ")
		}
	}
	return strings.Join(words, " ")
}

// Shorten drops words shared by every name at its start and end, mutating names in place.
// Names are left untouched if fewer than 2 or stripping would empty any name.
func Shorten(names []string) {
	if len(names) < 2 {
		return
	}
	split := make([][]string, len(names))
	shortest := math.MaxInt
	for i, n := range names {
		w := strings.Fields(n)
		split[i] = w
		if len(w) < shortest {
			shortest = len(w)
		}
	}
	front := 0
	for front < shortest {
		ref := strings.ToLower(split[0][front])
		all := true
		for _, w := range split[1:] {
			if strings.ToLower(w[front]) != ref {
				all = false
				break
			}
		}
		if !all {
			break
		}
		front++
	}
	back := 0
	for back < shortest {
		ref := strings.ToLower(split[0][len(split[0])-1-back])
		all := true
		for _, w := range split[1:] {
			if strings.ToLower(w[len(w)-1-back]) != ref {
				all = false
				break
			}
		}
		if !all {
			break
		}
		back++
	}
	if front+back >= shortest {
		return
	}
	for i, w := range split {
		joined := strings.Join(w[front:len(w)-back], " ")
		trimmed := strings.TrimLeft(joined, "-·:")
		names[i] = strings.TrimSpace(trimmed)
	}
}

// Value returns the formatted entity value and its separate unit label.
func Value(entityID string, state *EntityInfo) (string, string) {
	if state == nil {
		return "Unavailable", ""
	}
	if !Available(state) {
		return Humanize(state.State), ""
	}
	on := state.State == "on"
	switch Domain(entityID) {
	case "light":
		if on {
			if b, ok := state.Number("brightness"); ok {
				return fmt.Sprintf("%.0f%%", b/255.0*100.0), ""
			}
			return "On", ""
		}
	case "fan":
		if on {
			var parts []string
			if preset, ok := state.Text("preset_mode"); ok {
				parts = append(parts, preset)
			}
			if pct, ok := state.Number("percentage"); ok {
				parts = append(parts, fmt.Sprintf("%.0f%%", pct))
			}
			if len(parts) == 0 {
				return "On", ""
			}
			return strings.Join(parts, " · "), ""
		}
	case "weather":
		return Humanize(state.State), ""
	case "binary_sensor":
		if state.State == "on" || state.State == "off" {
			class, _ := state.Text("device_class")
			return binaryWords(class, on), ""
		}
	}
	if unit, ok := state.Text("unit_of_measurement"); ok {
		return Reading(state.State, unit), UnitLabel(unit)
	}
	return Humanize(state.State), ""
}

func binaryWords(deviceClass string, on bool) string {
	var offWord, onWord string
	switch deviceClass {
	case "battery":
		offWord, onWord = "Normal", "Low"
	case "battery_charging":
		offWord, onWord = "Not charging", "Charging"
	case "carbon_monoxide", "gas", "motion", "occupancy", "smoke", "sound", "vibration":
		offWord, onWord = "Clear", "Detected"
	case "cold":
		offWord, onWord = "Normal", "Cold"
	case "connectivity":
		offWord, onWord = "Disconnected", "Connected"
	case "door", "garage_door", "opening", "window":
		offWord, onWord = "Closed", "Open"
	case "glass_break":
		offWord, onWord = "Clear", "Glass break detected"
	case "heat":
		offWord, onWord = "Normal", "Hot"
	case "light":
		offWord, onWord = "No light", "Light detected"
	case "lock":
		offWord, onWord = "Locked", "Unlocked"
	case "moisture":
		offWord, onWord = "Dry", "Wet"
	case "moving":
		offWord, onWord = "Not moving", "Moving"
	case "plug":
		offWord, onWord = "Unplugged", "Plugged in"
	case "presence":
		offWord, onWord = "Away", "Home"
	case "problem":
		offWord, onWord = "OK", "Problem"
	case "running":
		offWord, onWord = "Not running", "Running"
	case "safety":
		offWord, onWord = "Safe", "Unsafe"
	case "tamper":
		offWord, onWord = "Clear", "Tampering detected"
	case "update":
		offWord, onWord = "Up-to-date", "Update available"
	default:
		offWord, onWord = "Off", "On"
	}
	if on {
		return onWord
	}
	return offWord
}

// Level returns brightness or fan speed in 0..1; false for entities without one.
func Level(entityID string, state *EntityInfo) (float32, bool) {
	switch Domain(entityID) {
	case "light":
		if b, ok := state.Number("brightness"); ok {
			return float32(b / 255.0), true
		}
		if IsOn(state) {
			return 1.0, true
		}
		return 0.0, true
	case "fan":
		if p, ok := state.Number("percentage"); ok {
			return float32(p / 100.0), true
		}
		return 0, false
	default:
		return 0, false
	}
}

// Spin returns how fast a running fan's icon turns, in turns per second.
func Spin(entityID string, state *EntityInfo) float32 {
	if Domain(entityID) != "fan" || !IsOn(state) {
		return 0
	}
	lvl, ok := Level(entityID, state)
	if !ok {
		lvl = 0.5
	}
	return 0.35 + 0.65*lvl
}

func lightColor(state *EntityInfo) RGB {
	if raw, ok := state.Attr("rgb_color"); ok {
		if arr, ok := raw.([]any); ok {
			var c []uint8
			for _, v := range arr {
				if f, ok := asFloat64(v); ok && f >= 0 {
					if f > 255 {
						f = 255
					}
					c = append(c, uint8(f))
				}
			}
			if len(c) == 3 {
				return FromRGB(c[0], c[1], c[2])
			}
		}
	}
	if kelvin, ok := state.Number("color_temp_kelvin"); ok {
		return KelvinColor(kelvin)
	}
	return 0xffc069
}

// KelvinColor linearly interpolates warm amber at 2000 K to cool white at 6500 K.
func KelvinColor(kelvin float64) RGB {
	t := float32(min(max((kelvin-2000.0)/4500.0, 0.0), 1.0))
	mix := func(a, b float32) uint8 { return uint8(a + (b-a)*t) }
	return FromRGB(
		mix(255.0, 220.0),
		mix(170.0, 232.0),
		mix(80.0, 255.0),
	)
}

type qualityBand struct {
	limit float64
	label string
	color RGB
}

var (
	// US EPA PM2.5 breakpoints (2024).
	pm25Bands = []qualityBand{
		{9.0, "Good", Good},
		{35.4, "Moderate", 0xffd84d},
		{55.4, "Sensitive", 0xff9f43},
		{125.4, "Unhealthy", Bad},
		{math.Inf(1), "Hazardous", 0xc27cff},
	}
	pm10Bands = []qualityBand{
		{54.0, "Good", Good},
		{154.0, "Moderate", 0xffd84d},
		{254.0, "Sensitive", 0xff9f43},
		{math.Inf(1), "Unhealthy", Bad},
	}
	co2Bands = []qualityBand{
		{800.0, "Good", Good},
		{1200.0, "Fair", 0xffd84d},
		{math.Inf(1), "Poor", Bad},
	}
)

// Badge returns a short air-quality verdict and colour for PM2.5, PM10, and CO2 sensors.
func Badge(state *EntityInfo) (string, RGB, bool) {
	class, ok := state.Text("device_class")
	if !ok {
		return "", 0, false
	}
	val, ok := state.Numeric()
	if !ok {
		return "", 0, false
	}
	var bands []qualityBand
	switch class {
	case "pm25":
		bands = pm25Bands
	case "pm10":
		bands = pm10Bands
	case "carbon_dioxide":
		bands = co2Bands
	default:
		return "", 0, false
	}
	for _, b := range bands {
		if val <= b.limit {
			return b.label, b.color, true
		}
	}
	return "", 0, false
}

// Accent returns the entity's accent colour.
func Accent(entityID string, state *EntityInfo) RGB {
	if !Available(state) {
		return Faint
	}
	if _, c, ok := Badge(state); ok {
		return c
	}
	class, _ := state.Text("device_class")
	switch Domain(entityID) {
	case "light":
		return lightColor(state)
	case "fan":
		return 0x00bcd4
	case "switch", "input_boolean":
		return Amber
	case "automation", "script":
		return 0x5b9cff
	case "remote", "media_player":
		return 0x9a8cff
	case "climate":
		return 0xff8a50
	case "lock":
		return Good
	case "binary_sensor":
		return Warn
	default:
		switch class {
		case "temperature":
			return 0xff9f43
		case "humidity", "moisture":
			return 0x4fb3ff
		case "power", "energy", "current", "voltage":
			return 0x8b7bff
		case "illuminance":
			return 0xffd84d
		case "battery":
			if p, ok := state.Numeric(); ok {
				if p <= 20.0 {
					return Bad
				}
				if p <= 50.0 {
					return Warn
				}
			}
			return Good
		default:
			return 0x7aa2ff
		}
	}
}
