// Package icons maps Material Design Icons names and Home Assistant entities
// to their Private Use Area UTF-8 glyphs from the embedded assets/icons.txt table.
package icons

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/saanuregh/hapanel/assets"
)

type iconEntry struct {
	name  string
	glyph string
	r     rune
}

var (
	once  sync.Once
	table []iconEntry
)

func load() {
	once.Do(func() {
		lines := strings.Split(assets.IconsTxt, "\n")
		entries := make([]iconEntry, 0, len(lines))
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			name, hexCode, ok := strings.Cut(line, " ")
			if !ok {
				continue
			}
			code, err := strconv.ParseUint(strings.TrimSpace(hexCode), 16, 32)
			if err != nil {
				continue
			}
			r := rune(code)
			entries = append(entries, iconEntry{
				name:  name,
				glyph: string(r),
				r:     r,
			})
		}
		table = entries
	})
}

// Count returns the number of MDI glyphs loaded from assets/icons.txt.
func Count() int {
	load()
	return len(table)
}

// Glyph returns the UTF-8 glyph for an icon name, with or without its "mdi:" prefix.
func Glyph(name string) (string, bool) {
	load()
	name = strings.TrimPrefix(name, "mdi:")
	i, ok := slices.BinarySearchFunc(table, name, func(e iconEntry, target string) int {
		return strings.Compare(e.name, target)
	})
	if !ok {
		return "", false
	}
	return table[i].glyph, true
}

// Named returns the glyph for a name known to be in assets/icons.txt, or "".
func Named(name string) string {
	g, _ := Glyph(name)
	return g
}

// ForEntity returns the icon Home Assistant would show for an entity: the card's
// configured icon, else the entity's icon attribute, else one for its domain,
// device class, and state.
func ForEntity(entityID, configured, stateStr, attrIcon, deviceClass string) string {
	iconName := configured
	if iconName == "" {
		iconName = attrIcon
	}
	if iconName != "" {
		if g, ok := Glyph(iconName); ok {
			return g
		}
	}
	domain := entityID
	if d, _, ok := strings.Cut(entityID, "."); ok {
		domain = d
	}
	on := stateStr == "on"
	var name string
	switch domain {
	case "light":
		// Solid either way: a thin outline is hard to make out from across the room.
		name = "lightbulb"
	case "fan":
		if stateStr == "off" {
			name = "fan-off"
		} else {
			name = "fan"
		}
	case "remote":
		if stateStr == "off" {
			name = "remote-off"
		} else {
			name = "remote"
		}
	case "switch", "input_boolean":
		if on {
			name = "toggle-switch"
		} else {
			name = "toggle-switch-off-outline"
		}
	case "automation", "script":
		name = "script-text"
	case "scene":
		name = "palette"
	case "climate":
		name = "thermostat"
	case "media_player":
		name = "speaker"
	case "vacuum":
		name = "robot-vacuum"
	case "camera":
		name = "cctv"
	case "lock":
		if stateStr == "unlocked" {
			name = "lock-open"
		} else {
			name = "lock"
		}
	case "person", "device_tracker":
		name = "account"
	case "sun":
		name = "white-balance-sunny"
	case "weather":
		return Condition(stateStr, false)
	case "binary_sensor":
		switch deviceClass {
		case "door", "garage_door":
			if on {
				name = "door-open"
			} else {
				name = "door"
			}
		case "window":
			if on {
				name = "window-open"
			} else {
				name = "window-closed"
			}
		case "motion", "occupancy", "presence":
			name = "motion-sensor"
		default:
			name = "eye-outline"
		}
	default:
		switch deviceClass {
		case "temperature":
			name = "thermometer"
		case "humidity", "moisture":
			name = "water-percent"
		case "pm25", "pm10", "pm1", "volatile_organic_compounds", "aqi", "carbon_dioxide":
			name = "molecule"
		case "power", "current", "voltage", "apparent_power":
			name = "flash"
		case "energy":
			name = "lightning-bolt"
		case "battery":
			name = "battery"
		case "illuminance":
			name = "brightness-6"
		case "pressure":
			name = "gauge"
		case "precipitation", "precipitation_intensity":
			name = "weather-rainy"
		case "wind_speed":
			name = "weather-windy"
		default:
			name = "eye"
		}
	}
	return Named(name)
}

// Condition returns the glyph for a weather condition; night swaps sunny variants
// for their night equivalents.
func Condition(cond string, night bool) string {
	var name string
	switch cond {
	case "sunny":
		if night {
			name = "weather-night"
		} else {
			name = "weather-sunny"
		}
	case "clear-night":
		name = "weather-night"
	case "partlycloudy":
		if night {
			name = "weather-night-partly-cloudy"
		} else {
			name = "weather-partly-cloudy"
		}
	case "cloudy":
		name = "weather-cloudy"
	case "fog":
		name = "weather-fog"
	case "hail":
		name = "weather-hail"
	case "lightning":
		name = "weather-lightning"
	case "lightning-rainy":
		name = "weather-lightning-rainy"
	case "pouring":
		name = "weather-pouring"
	case "rainy":
		name = "weather-rainy"
	case "snowy":
		name = "weather-snowy"
	case "snowy-rainy":
		name = "weather-snowy-rainy"
	case "windy":
		name = "weather-windy"
	case "windy-variant":
		name = "weather-windy-variant"
	default:
		name = "alert-circle-outline"
	}
	return Named(name)
}
