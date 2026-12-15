package view

import (
	"maps"
	"math"

	"github.com/saanuregh/hapanel/internal/dashboard"
	"github.com/saanuregh/hapanel/internal/ha"
	"github.com/saanuregh/hapanel/internal/look"
)

type targetKind int

const (
	targetEntity targetKind = iota
	targetWeather
)

type sheetTarget struct {
	kind     targetKind
	entityID string
	name     string
	page     int
	section  int
	card     int
}

type openSheet struct {
	target     sheetTarget
	swatches   []look.Swatch
	hasHistory bool
}

func (c *Controller) openEntity(entityID, configuredName string) {
	c.OpenSheet = &openSheet{
		target: sheetTarget{
			kind:     targetEntity,
			entityID: entityID,
			name:     configuredName,
		},
		hasHistory: false,
	}
	c.send(ha.Command{
		Kind:     ha.CommandHistory,
		EntityID: entityID,
		Hours:    sheetHours,
	})
	c.showSheet()
}

func (c *Controller) showSheet() {
	if c.OpenSheet == nil {
		return
	}
	now := c.nowSec()
	var data SheetView
	var swatches []look.Swatch

	switch c.OpenSheet.target.kind {
	case targetEntity:
		eid := c.OpenSheet.target.entityID
		var hist []look.HistoryPoint
		if c.OpenSheet.hasHistory {
			raw := c.History[eid]
			hist = make([]look.HistoryPoint, len(raw))
			for i, p := range raw {
				hist[i] = look.HistoryPoint{Time: p.Time, State: p.State}
			}
		}
		data, swatches = look.BuildEntitySheet(
			eid,
			c.OpenSheet.target.name,
			c.entityInfo(eid),
			hist,
			c.OpenSheet.hasHistory,
			now,
		)
		c.applySheetActions(eid, &data)
	case targetWeather:
		card := c.cardAt(c.OpenSheet.target.page, c.OpenSheet.target.section, c.OpenSheet.target.card)
		if card == nil || card.Kind != dashboard.CardWeather || card.Weather == nil {
			return
		}
		data = look.BuildWeatherSheet(
			card.Weather.EntityID,
			card.Weather.Name,
			c.entityInfo(card.Weather.EntityID),
			c.entityInfo("sun.sun"),
			c.Forecasts,
			int64(now),
		)
	}

	c.OpenSheet.swatches = swatches
	c.renderer.SetSheet(true, data)
}

func (c *Controller) sheetEntityID() (string, bool) {
	if c.OpenSheet == nil || c.OpenSheet.target.kind != targetEntity {
		return "", false
	}
	return c.OpenSheet.target.entityID, true
}

func (c *Controller) sheetToggle() {
	c.sheetCall(scopeSheetPower, -1, true, true, "toggle", map[string]any{})
}

func (c *Controller) sheetCall(scope actionScope, index int, expectStateChange, blockWhileActive bool, service string, data map[string]any) {
	eid, ok := c.sheetEntityID()
	if !ok {
		return
	}
	key := actionKey{scope: scope, entityID: eid}
	c.dispatchAction(key, eid, index, expectStateChange, blockWhileActive, ha.Command{
		Kind:     ha.CommandCall,
		EntityID: eid,
		Service:  service,
		Data:     data,
	})
}

func (c *Controller) sheetLevel(level float32) {
	eid, ok := c.sheetEntityID()
	if !ok {
		return
	}
	clamped := min(max(float64(level), 0.0), 1.0)
	percent := int(math.Round(clamped * 100.0))
	if percent == 0 {
		c.sheetCall(scopeSheetLevel, -1, false, false, "turn_off", map[string]any{})
		return
	}
	switch ha.Domain(eid) {
	case "light":
		c.sheetCall(scopeSheetLevel, -1, false, false, "turn_on", map[string]any{"brightness_pct": percent})
	case "fan":
		c.sheetCall(scopeSheetLevel, -1, false, false, "set_percentage", map[string]any{"percentage": percent})
	}
}

func (c *Controller) sheetPreset(index int) {
	eid, ok := c.sheetEntityID()
	if !ok || index < 0 {
		return
	}
	st, ok := c.Entities[eid]
	if !ok {
		return
	}
	raw, ok := st.Attribute("preset_modes")
	if !ok {
		return
	}
	var preset string
	switch modes := raw.(type) {
	case []string:
		if index < len(modes) {
			preset = modes[index]
		}
	case []any:
		if index < len(modes) {
			preset, _ = modes[index].(string)
		}
	}
	if preset != "" {
		c.sheetCall(scopeSheetPreset, index, false, false, "set_preset_mode", map[string]any{"preset_mode": preset})
	}
}

func (c *Controller) sheetSwatch(index int) {
	if c.OpenSheet == nil || index < 0 || index >= len(c.OpenSheet.swatches) {
		return
	}
	data := maps.Clone(c.OpenSheet.swatches[index].Data)
	c.sheetCall(scopeSheetSwatch, index, false, false, "turn_on", data)
}
