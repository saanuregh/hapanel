package dashboard

import "math"

// Columns is the width of a Home Assistant Sections grid.
const Columns float32 = 12.0

// NoGroup marks a Place that is not part of an auto-grouped tile stack or grid.
const NoGroup = -1

// Place describes where a card sits in HA's 12-column grid.
type Place struct {
	// Columns is the width in grid columns, above 0 and at most 12; stacks give fractions.
	Columns float32
	// NewRow reports whether the card starts a new row.
	NewRow bool
	// EndsRow reports whether nothing follows the card on its row.
	EndsRow bool
	// Group is the index in its section of the grid or stack card that groups it,
	// or NoGroup (-1) when ungrouped.
	Group int
}

// NewPlace returns an ungrouped Place with the given width and row boundaries.
func NewPlace(columns float32, newRow, endsRow bool) Place {
	return Place{
		Columns: columns,
		NewRow:  newRow,
		EndsRow: endsRow,
		Group:   NoGroup,
	}
}

// Span returns a card's width in a Sections view: its grid_options.columns, or "full",
// else its default, clamped to [minimum, Columns].
func Span(card map[string]any) float32 {
	def, minW := cardGridSize(card)
	cols := def
	if opts := objField(card, "grid_options"); opts != nil {
		if asked, ok := opts["columns"]; ok {
			switch v := asked.(type) {
			case string:
				if v == "full" {
					cols = Columns
				}
			case float64:
				if !math.IsNaN(v) && !math.IsInf(v, 0) {
					cols = float32(v)
				}
			case int:
				cols = float32(v)
			case int64:
				cols = float32(v)
			}
		}
	}
	if cols < minW {
		return minW
	}
	if cols > Columns {
		return Columns
	}
	return cols
}

// cardGridSize returns HA's default and minimum width for a card, matching each
// card's getGridOptions() in the HA frontend.
func cardGridSize(card map[string]any) (float32, float32) {
	switch strField(card, "type") {
	case "tile":
		inline := strField(card, "features_position") == "inline" && len(arrayField(card, "features")) > 0
		var minW float32
		switch {
		case boolField(card, "vertical"):
			minW = 3.0
		case inline:
			minW = Columns
		default:
			minW = 6.0
		}
		return 6.0, minW
	case "button":
		showName, hasShowName := optBoolField(card, "show_name")
		showState := boolField(card, "show_state")
		showIcon, hasShowIcon := optBoolField(card, "show_icon")
		showsText := (!hasShowName || showName) || showState
		if (!hasShowIcon || showIcon) && showsText {
			return 6.0, 2.0
		}
		return 3.0, 2.0
	case "entity", "sensor":
		return 6.0, 6.0
	case "entities", "distribution":
		return Columns, 3.0
	case "weather-forecast":
		showCurrent, hasShowCurrent := optBoolField(card, "show_current")
		showForecast, hasShowForecast := optBoolField(card, "show_forecast")
		both := (!hasShowCurrent || showCurrent) && (!hasShowForecast || showForecast)
		if both {
			return Columns, 5.0
		}
		return Columns, 4.0
	case "clock":
		analog := strField(card, "clock_style") == "analog"
		size := strField(card, "clock_size")
		large := size == "large"
		medium := size == "medium"
		var minW float32
		switch {
		case large:
			minW = 6.0
		case analog && medium:
			minW = 5.0
		case analog:
			minW = 2.0
		case medium:
			minW = 4.0
		default:
			minW = 3.0
		}
		return 6.0, minW
	case "heading":
		return Columns, Columns
	default:
		// Light, glance, stacks and the grid card declare nothing: HA's default is a full row.
		return Columns, 1.0
	}
}
