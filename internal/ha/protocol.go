// Package ha implements the Home Assistant WebSocket client, protocol messages,
// entity delta store, history parser, album-art HTTP client, and service allowlist.
package ha

func msgAuth(token string) map[string]any {
	return map[string]any{
		"type":         "auth",
		"access_token": token,
	}
}

func msgLovelaceConfig(id uint64, urlPath string) map[string]any {
	msg := map[string]any{
		"id":   id,
		"type": "lovelace/config",
	}
	if urlPath != "" {
		msg["url_path"] = urlPath
	}
	return msg
}

func msgSubscribeLovelaceUpdated(id uint64) map[string]any {
	return map[string]any{
		"id":         id,
		"type":       "subscribe_events",
		"event_type": "lovelace_updated",
	}
}

func msgSubscribeEntities(id uint64, entityIDs []string) map[string]any {
	return map[string]any{
		"id":         id,
		"type":       "subscribe_entities",
		"entity_ids": entityIDs,
	}
}

func msgUnsubscribeEvents(id, subscription uint64) map[string]any {
	return map[string]any{
		"id":           id,
		"type":         "unsubscribe_events",
		"subscription": subscription,
	}
}

func msgCallService(id uint64, domain, service string, target, serviceData map[string]any) map[string]any {
	msg := map[string]any{
		"id":      id,
		"type":    "call_service",
		"domain":  domain,
		"service": service,
		"target":  target,
	}
	if serviceData != nil {
		msg["service_data"] = serviceData
	}
	return msg
}

func msgPing(id uint64) map[string]any {
	return map[string]any{
		"id":   id,
		"type": "ping",
	}
}

func msgHistory(id uint64, entityIDs []string, startTime string) map[string]any {
	return map[string]any{
		"id":                       id,
		"type":                     "history/history_during_period",
		"start_time":               startTime,
		"entity_ids":               entityIDs,
		"minimal_response":         true,
		"no_attributes":            true,
		"significant_changes_only": false,
	}
}

func msgSubscribeForecast(id uint64, entityID, forecastType string) map[string]any {
	return map[string]any{
		"id":            id,
		"type":          "weather/subscribe_forecast",
		"entity_id":     entityID,
		"forecast_type": forecastType,
	}
}

func msgSubscribeTodoItems(id uint64, entityID string) map[string]any {
	return map[string]any{
		"id":        id,
		"type":      "todo/item/subscribe",
		"entity_id": entityID,
	}
}

// msgSubscribeCalendarEvents builds a calendar/event/subscribe message.
// start and end are RFC 3339 timestamps.
func msgSubscribeCalendarEvents(id uint64, entityID, start, end string) map[string]any {
	return map[string]any{
		"id":        id,
		"type":      "calendar/event/subscribe",
		"entity_id": entityID,
		"start":     start,
		"end":       end,
	}
}
