package look

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Weekdays are Monday-first short weekday names matching HA's formatting.
var Weekdays = [7]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

var monthsLong = [12]string{
	"January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December",
}

var daysLong = [7]string{
	"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday",
}

// LocalTime converts Unix seconds to local time.
func LocalTime(unixSec int64) time.Time {
	return time.Unix(unixSec, 0).Local()
}

// ClockText formats a 24-hour clock reading ("09:05").
func ClockText(hour, minute int) string {
	return fmt.Sprintf("%02d:%02d", hour, minute)
}

// DateLine formats HA's clock card date_format parts in order: weekday parts,
// then day/month/year separated by spaces or slashes when the month is numeric.
func DateLine(parts []string, date time.Time) string {
	weekday := (int(date.Weekday()) + 6) % 7
	month := int(date.Month()) - 1
	var weekdays []string
	var rest []string
	numericMonth := false
	for _, part := range parts {
		var text string
		switch part {
		case "weekday-long":
			text = daysLong[weekday]
		case "weekday-short":
			text = Weekdays[weekday]
		case "day-numeric":
			text = fmt.Sprintf("%d", date.Day())
		case "day-2-digit":
			text = fmt.Sprintf("%02d", date.Day())
		case "month-long":
			text = monthsLong[month]
		case "month-short":
			text = monthsLong[month][:3]
		case "month-numeric":
			numericMonth = true
			text = fmt.Sprintf("%d", int(date.Month()))
		case "month-2-digit":
			numericMonth = true
			text = fmt.Sprintf("%02d", int(date.Month()))
		case "year-numeric":
			text = fmt.Sprintf("%d", date.Year())
		case "year-2-digit":
			text = fmt.Sprintf("%02d", date.Year()%100)
		default:
			continue
		}
		if strings.HasPrefix(part, "weekday") {
			weekdays = append(weekdays, text)
		} else {
			rest = append(rest, text)
		}
	}
	sep := " "
	if numericMonth {
		sep = "/"
	}
	restJoined := strings.Join(rest, sep)
	switch {
	case len(weekdays) > 0 && restJoined != "":
		return strings.Join(weekdays, " ") + ", " + restJoined
	case len(weekdays) > 0:
		return strings.Join(weekdays, " ")
	default:
		return restJoined
	}
}

// Humanize turns raw HA state tokens into readable text ("partlycloudy" -> "Partly cloudy").
func Humanize(state string) string {
	words := state
	switch state {
	case "partlycloudy":
		words = "partly cloudy"
	case "lightning-rainy":
		words = "lightning, rainy"
	case "snowy-rainy":
		words = "snowy, rainy"
	case "windy-variant":
		words = "windy"
	}
	spaced := strings.NewReplacer("_", " ", "-", " ").Replace(words)
	runes := []rune(spaced)
	if len(runes) == 0 {
		return ""
	}
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

// Since formats a relative change time ("Changed 5 min ago") from epoch seconds.
func Since(lastChanged, now float64) string {
	if lastChanged <= 0 {
		return ""
	}
	secs := uint64(max(now-lastChanged, 0))
	switch {
	case secs < 60:
		return "Changed just now"
	case secs < 3600:
		return fmt.Sprintf("Changed %d min ago", secs/60)
	case secs < 86400:
		return fmt.Sprintf("Changed %d h ago", secs/3600)
	default:
		return fmt.Sprintf("Changed %d d ago", secs/86400)
	}
}

// Number formats value with at most decimals places and no trailing zeros.
func Number(value float64, decimals int) string {
	text := fmt.Sprintf("%.*f", decimals, value)
	if strings.Contains(text, ".") {
		text = strings.TrimRight(text, "0")
		text = strings.TrimRight(text, ".")
	}
	return text
}

// Reading rounds a numeric state according to its unit; non-numeric states and
// units without a rule are returned unchanged.
func Reading(value, unit string) string {
	v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return value
	}
	decimals, ok := DecimalsFor(unit, v)
	if !ok {
		return value
	}
	return Number(v, decimals)
}

// DecimalsFor returns how many decimal places a reading in unit shows by magnitude.
func DecimalsFor(unit string, value float64) (int, bool) {
	size := math.Abs(value)
	switch unit {
	case "W":
		if size < 10.0 {
			return 1, true
		}
		return 0, true
	case "kWh", "kW", "Wh", "A", "V":
		switch {
		case size < 1.0:
			return 2, true
		case size < 100.0:
			return 1, true
		default:
			return 0, true
		}
	default:
		return 0, false
	}
}

// UnitLabel formats a unit as it follows a value: "%" and "°..." attach directly,
// all other non-empty units get a leading space.
func UnitLabel(unit string) string {
	if unit == "" || unit == "%" || strings.HasPrefix(unit, "°") {
		return unit
	}
	return " " + unit
}

// WithUnit joins a formatted value and its unit label ("11 km/h", "21°C").
func WithUnit(value, unit string) string {
	return value + UnitLabel(unit)
}
