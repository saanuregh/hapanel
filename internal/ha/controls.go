package ha

import (
	"slices"
	"strings"
)

func allowedServices(domain string) []string {
	switch domain {
	case "light":
		return []string{"turn_on", "turn_off", "toggle"}
	case "fan":
		return []string{"turn_on", "turn_off", "toggle", "set_percentage", "set_preset_mode"}
	case "switch", "input_boolean", "remote", "automation":
		return []string{"turn_on", "turn_off", "toggle"}
	case "media_player":
		return []string{"media_play_pause", "media_next_track", "media_previous_track"}
	// Only ticking an item off; see DataAllowed.
	case "todo":
		return []string{"update_item"}
	default:
		return nil
	}
}

// Allowed reports whether the panel's controls may call service on entityID.
func Allowed(entityID, service string) bool {
	domain, _, ok := strings.Cut(entityID, ".")
	if !ok {
		return false
	}
	return slices.Contains(allowedServices(domain), service)
}

var forbiddenTargetKeys = []string{"entity_id", "device_id", "area_id", "floor_id", "label_id"}

// targetsNothingElse rejects HA target keys that HA merges from service_data into target,
// which would let a call reach entities outside the card's entity.
func targetsNothingElse(data map[string]any) bool {
	if data == nil {
		return false
	}
	for _, key := range forbiddenTargetKeys {
		if _, present := data[key]; present {
			return false
		}
	}
	return true
}

// DataAllowed reports whether service_data is permitted for service on entityID.
// For todo.update_item, only marking an item completed (exactly {"item": string, "status": "completed"})
// is allowed; other services only must not retarget.
func DataAllowed(entityID, service string, data map[string]any) bool {
	if Domain(entityID) == "todo" && service == "update_item" {
		if len(data) != 2 {
			return false
		}
		if _, ok := data["item"].(string); !ok {
			return false
		}
		status, ok := data["status"].(string)
		return ok && status == "completed"
	}
	return targetsNothingElse(data)
}

// CanToggle reports whether detail sheets show an on/off toggle for entityID.
func CanToggle(entityID string) bool {
	return Allowed(entityID, "toggle")
}
