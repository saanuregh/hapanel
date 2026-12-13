package ha

import (
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// Domain returns the domain part of an entity ID ("light.desk" -> "light").
func Domain(entityID string) string {
	domain, _, _ := strings.Cut(entityID, ".")
	return domain
}

// Numeric parses a state or history value as a finite float64.
func Numeric(value string) (float64, bool) {
	if value == "" || strings.ContainsRune(value, '_') {
		return 0, false
	}
	v, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// EntityState holds the current state, attributes, and last-changed timestamp of an entity.
type EntityState struct {
	State      string
	Attributes map[string]any
	// LastChanged is seconds since the Unix epoch; 0 when HA did not report it.
	LastChanged float64
}

// Clone returns a deep copy of EntityState so callers cannot alias the store.
func (e EntityState) Clone() EntityState {
	attrs := make(map[string]any, len(e.Attributes))
	for k, v := range e.Attributes {
		attrs[k] = deepCloneJSON(v)
	}
	return EntityState{
		State:       e.State,
		Attributes:  attrs,
		LastChanged: e.LastChanged,
	}
}

// Attribute returns the raw attribute value for name.
func (e EntityState) Attribute(name string) (any, bool) {
	if e.Attributes == nil {
		return nil, false
	}
	v, ok := e.Attributes[name]
	return v, ok
}

// Number returns attribute name as a float64 if it is a JSON number.
func (e EntityState) Number(name string) (float64, bool) {
	v, ok := e.Attribute(name)
	if !ok {
		return 0, false
	}
	return asFloat64(v)
}

// Text returns attribute name as a string if it is a JSON string.
func (e EntityState) Text(name string) (string, bool) {
	v, ok := e.Attribute(name)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

// Numeric parses e.State as a finite float64.
func (e EntityState) Numeric() (float64, bool) {
	return Numeric(e.State)
}

// Entities tracks live entity states updated by HA's compact subscribe_entities deltas.
type Entities struct {
	states map[string]EntityState
}

// NewEntities creates an empty entity store.
func NewEntities() *Entities {
	return &Entities{states: make(map[string]EntityState)}
}

// Get returns a copy of the current state for entityID.
func (e *Entities) Get(entityID string) (EntityState, bool) {
	if e == nil || e.states == nil {
		return EntityState{}, false
	}
	st, ok := e.states[entityID]
	if !ok {
		return EntityState{}, false
	}
	return st, true
}

// Apply applies one subscribe_entities event ("a", "r", "c.+", "c.-") and returns
// the sorted, deduplicated list of entity IDs that changed.
// When replace is true, all prior entities are cleared and included in the result.
func (e *Entities) Apply(event any, replace bool) []string {
	if e.states == nil {
		e.states = make(map[string]EntityState)
	}
	touched := make(map[string]struct{})
	if replace {
		for id := range e.states {
			touched[id] = struct{}{}
		}
		clear(e.states)
	}

	obj, ok := event.(map[string]any)
	if !ok {
		return sortedKeys(touched)
	}

	if added, ok := obj["a"].(map[string]any); ok {
		for id, rawEntry := range added {
			entry, ok := rawEntry.(map[string]any)
			if !ok {
				continue
			}
			state, ok := entry["s"].(string)
			if !ok {
				continue
			}
			attrs := make(map[string]any)
			if rawAttrs, ok := entry["a"].(map[string]any); ok {
				for k, v := range rawAttrs {
					attrs[k] = deepCloneJSON(v)
				}
			}
			lc, _ := asFloat64(entry["lc"])
			e.states[id] = EntityState{
				State:       state,
				Attributes:  attrs,
				LastChanged: lc,
			}
			touched[id] = struct{}{}
		}
	}

	if removed, ok := obj["r"].([]any); ok {
		for _, rawID := range removed {
			id, ok := rawID.(string)
			if !ok {
				continue
			}
			if _, exists := e.states[id]; exists {
				delete(e.states, id)
				touched[id] = struct{}{}
			}
		}
	}

	if changes, ok := obj["c"].(map[string]any); ok {
		for id, rawChange := range changes {
			entity, exists := e.states[id]
			if !exists {
				continue
			}
			change, ok := rawChange.(map[string]any)
			if !ok {
				continue
			}
			before := entity.Clone()
			if plus, ok := change["+"].(map[string]any); ok {
				if state, ok := plus["s"].(string); ok {
					entity.State = state
				}
				if lc, ok := asFloat64(plus["lc"]); ok {
					entity.LastChanged = lc
				}
				if attrs, ok := plus["a"].(map[string]any); ok {
					if entity.Attributes == nil {
						entity.Attributes = make(map[string]any, len(attrs))
					}
					for k, v := range attrs {
						entity.Attributes[k] = deepCloneJSON(v)
					}
				}
			}
			if minus, ok := change["-"].(map[string]any); ok {
				if names, ok := minus["a"].([]any); ok {
					for _, rawName := range names {
						if name, ok := rawName.(string); ok {
							delete(entity.Attributes, name)
						}
					}
				}
			}
			e.states[id] = entity
			if !entityStateEqual(before, entity) {
				touched[id] = struct{}{}
			}
		}
	}

	return sortedKeys(touched)
}

func entityStateEqual(a, b EntityState) bool {
	return a.State == b.State &&
		a.LastChanged == b.LastChanged &&
		reflect.DeepEqual(a.Attributes, b.Attributes)
}

func sortedKeys(m map[string]struct{}) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func deepCloneJSON(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = deepCloneJSON(item)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = deepCloneJSON(item)
		}
		return out
	default:
		return v
	}
}

func asFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		return n, true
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

func asUint64(v any) (uint64, bool) {
	switch n := v.(type) {
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > float64(1<<53-1) || math.Trunc(n) != n {
			return 0, false
		}
		return uint64(n), true
	case int:
		if n < 0 {
			return 0, false
		}
		return uint64(n), true
	case int64:
		if n < 0 {
			return 0, false
		}
		return uint64(n), true
	case uint64:
		return n, true
	case json.Number:
		u, err := strconv.ParseUint(n.String(), 10, 64)
		if err != nil {
			return 0, false
		}
		return u, true
	default:
		return 0, false
	}
}
