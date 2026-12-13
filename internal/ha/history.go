package ha

import (
	"fmt"
	"slices"
	"time"
)

// Point is one recorded entity state from HA's history/history_during_period.
type Point struct {
	// Time is seconds since the Unix epoch.
	Time  float64
	State string
}

// EntityHistory pairs an entity ID with its parsed history points.
type EntityHistory struct {
	EntityID string
	Points   []Point
}

// NumericPoint is one numeric reading at a Unix timestamp in seconds.
type NumericPoint struct {
	Time  float64
	Value float64
}

// ParseHistory parses a minimal_response history result:
// {entity_id: [{"s": state, "lu": seconds}, ...]}.
// Output is sorted by EntityID for deterministic ordering.
func ParseHistory(result any) []EntityHistory {
	entities, ok := result.(map[string]any)
	if !ok || len(entities) == 0 {
		return nil
	}
	ids := make([]string, 0, len(entities))
	for id := range entities {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	out := make([]EntityHistory, 0, len(ids))
	for _, id := range ids {
		var points []Point
		if entries, ok := entities[id].([]any); ok {
			for _, raw := range entries {
				entry, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				state, ok := entry["s"].(string)
				if !ok {
					continue
				}
				ts, ok := asFloat64(entry["lu"])
				if !ok {
					ts, ok = asFloat64(entry["lc"])
				}
				if !ok {
					continue
				}
				points = append(points, Point{Time: ts, State: state})
			}
		}
		out = append(out, EntityHistory{EntityID: id, Points: points})
	}
	return out
}

// NumericSince returns the numeric points from since onward, prepending the last
// reading before since at timestamp since so step-function graphs start at the held value.
func NumericSince(points []Point, since float64) []NumericPoint {
	var values []NumericPoint
	var held float64
	hasHeld := false
	for _, p := range points {
		v, ok := Numeric(p.State)
		if !ok {
			continue
		}
		if p.Time < since {
			held = v
			hasHeld = true
		} else {
			values = append(values, NumericPoint{Time: p.Time, Value: v})
		}
	}
	if hasHeld {
		out := make([]NumericPoint, 0, len(values)+1)
		out = append(out, NumericPoint{Time: since, Value: held})
		out = append(out, values...)
		return out
	}
	return values
}

// ISOTime formats seconds since the Unix epoch as the UTC RFC 3339 timestamp HA's history API expects.
func ISOTime(seconds int64) string {
	t := time.Unix(seconds, 0).UTC()
	return fmt.Sprintf(
		"%04d-%02d-%02dT%02d:%02d:%02d+00:00",
		t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(),
	)
}
