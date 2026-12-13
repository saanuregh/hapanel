package dashboard

import (
	"math"
	"slices"
	"strings"
)

// CardKind identifies the concrete card variant stored in a Card.
type CardKind int

const (
	CardTile CardKind = iota
	CardWeather
	CardDistribution
	CardClock
	CardMedia
	CardCalendar
	CardTodo
)

// Card is a tagged union of the supported Lovelace card types.
type Card struct {
	Kind         CardKind
	Tile         *Tile
	Weather      *WeatherCard
	Distribution *Distribution
	Clock        *ClockCard
	Media        *MediaCard
	Calendar     *CalendarCard
	Todo         *TodoCard
}

// EntityIDs returns the entity IDs referenced by this card.
func (c Card) EntityIDs() []string {
	switch c.Kind {
	case CardTile:
		if c.Tile != nil {
			return []string{c.Tile.EntityID}
		}
	case CardWeather:
		if c.Weather != nil {
			// The sky follows the sun, so a weather card also needs sun.sun.
			return []string{c.Weather.EntityID, "sun.sun"}
		}
	case CardDistribution:
		if c.Distribution != nil {
			ids := make([]string, len(c.Distribution.Entities))
			for i, e := range c.Distribution.Entities {
				ids[i] = e.EntityID
			}
			return ids
		}
	case CardMedia:
		if c.Media != nil {
			return []string{c.Media.EntityID}
		}
	case CardCalendar:
		if c.Calendar != nil {
			return slices.Clone(c.Calendar.EntityIDs)
		}
	case CardTodo:
		if c.Todo != nil {
			return []string{c.Todo.EntityID}
		}
	}
	return nil
}

// Tile represents a single-entity tile, button, light, entity, sensor, or expanded row.
type Tile struct {
	EntityID   string
	Name       string
	Icon       string
	Action     TapAction
	TrendHours uint32
	Vertical   bool
	Color      string
}

// WeatherCard represents a weather-forecast card.
type WeatherCard struct {
	EntityID string
	Name     string
}

// ClockSize matches HA's clock_size option.
type ClockSize int

const (
	ClockSizeSmall ClockSize = iota
	ClockSizeMedium
	ClockSizeLarge
)

// ClockTicks matches HA's analog_options.ticks option.
type ClockTicks int

const (
	ClockTicksNone ClockTicks = iota
	ClockTicksQuarter
	ClockTicksHour
	ClockTicksMinute
)

// ClockCard represents HA's clock card.
type ClockCard struct {
	Title       string
	Analog      bool
	Size        ClockSize
	ShowSeconds bool
	TwelveHour  bool
	Background  bool
	DateFormat  []string
	Ticks       ClockTicks
	Border      bool
}

// Distribution represents a distribution card.
type Distribution struct {
	Entities []DistributionEntity
}

// DistributionEntity is one entry in a Distribution card.
type DistributionEntity struct {
	EntityID string
	Name     string
}

// MediaCard represents a media-control card.
type MediaCard struct {
	EntityID string
	Name     string
}

// CalendarCard represents a calendar card.
type CalendarCard struct {
	EntityIDs []string
}

// TodoCard represents a todo-list card.
type TodoCard struct {
	EntityID string
}

// TapActionKind identifies what happens when a tile is tapped.
type TapActionKind int

const (
	TapActionNone TapActionKind = iota
	TapActionToggle
	TapActionMoreInfo
	TapActionCall
)

// TapAction describes a tile's tap behavior.
type TapAction struct {
	Kind    TapActionKind
	Domain  string
	Service string
	Target  map[string]any
	Data    map[string]any
}

func entityIDField(obj map[string]any) (string, bool) {
	id := strField(obj, "entity")
	if !IsEntityID(id) {
		return "", false
	}
	return id, true
}

func entityTile(item map[string]any, trend uint32) (Tile, bool) {
	id, ok := entityIDField(item)
	if !ok {
		return Tile{}, false
	}
	actionVal, hasAction := item["tap_action"]
	return Tile{
		EntityID:   id,
		Name:       strField(item, "name"),
		Icon:       strField(item, "icon"),
		Action:     parseTapAction(actionVal, hasAction, id),
		TrendHours: trend,
		Vertical:   boolField(item, "vertical"),
		Color:      strField(item, "color"),
	}, true
}

func hoursToShow(item map[string]any) uint32 {
	if h, ok := uintField(item, "hours_to_show"); ok && h > 0 && h <= math.MaxUint32 {
		return uint32(h)
	}
	return 24
}

func trendHours(card map[string]any) uint32 {
	for _, raw := range arrayField(card, "features") {
		f, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if strField(f, "type") == "trend-graph" {
			return hoursToShow(f)
		}
	}
	return 0
}

func weatherCard(card map[string]any) (WeatherCard, bool) {
	id, ok := entityIDField(card)
	if !ok {
		return WeatherCard{}, false
	}
	return WeatherCard{
		EntityID: id,
		Name:     strField(card, "name"),
	}, true
}

func mediaCard(card map[string]any) (MediaCard, bool) {
	id, ok := entityIDField(card)
	if !ok {
		return MediaCard{}, false
	}
	return MediaCard{
		EntityID: id,
		Name:     strField(card, "name"),
	}, true
}

// calendarCard accepts each calendar entry as an entity ID string or as {"entity": id}.
func calendarCard(card map[string]any) (CalendarCard, bool) {
	var ids []string
	for _, entry := range arrayField(card, "entities") {
		var id string
		switch v := entry.(type) {
		case string:
			id = v
		case map[string]any:
			id = strField(v, "entity")
		}
		if IsEntityID(id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return CalendarCard{}, false
	}
	return CalendarCard{EntityIDs: ids}, true
}

func todoCard(card map[string]any) (TodoCard, bool) {
	id, ok := entityIDField(card)
	if !ok {
		return TodoCard{}, false
	}
	return TodoCard{EntityID: id}, true
}

func clockCard(card map[string]any) ClockCard {
	analog := objField(card, "analog_options")
	size := ClockSizeSmall
	switch strField(card, "clock_size") {
	case "medium":
		size = ClockSizeMedium
	case "large":
		size = ClockSizeLarge
	}

	var dateFormat []string
	for _, raw := range arrayField(card, "date_format") {
		if s, ok := raw.(string); ok {
			dateFormat = append(dateFormat, s)
		}
	}

	ticks := ClockTicksHour
	switch strField(analog, "ticks") {
	case "none":
		ticks = ClockTicksNone
	case "quarter":
		ticks = ClockTicksQuarter
	case "minute":
		ticks = ClockTicksMinute
	}

	return ClockCard{
		Title:       strField(card, "title"),
		Analog:      strField(card, "clock_style") == "analog",
		Size:        size,
		ShowSeconds: boolField(card, "show_seconds"),
		TwelveHour:  strField(card, "time_format") == "12",
		Background:  !boolField(card, "no_background"),
		DateFormat:  dateFormat,
		Ticks:       ticks,
		Border:      boolField(analog, "border"),
	}
}

func distributionCard(card map[string]any) (Distribution, bool) {
	var entities []DistributionEntity
	for _, item := range arrayField(card, "entities") {
		switch v := item.(type) {
		case string:
			if IsEntityID(v) {
				entities = append(entities, DistributionEntity{EntityID: v})
			}
		case map[string]any:
			if id, ok := entityIDField(v); ok {
				entities = append(entities, DistributionEntity{
					EntityID: id,
					Name:     strField(v, "name"),
				})
			}
		}
	}
	if len(entities) == 0 {
		return Distribution{}, false
	}
	return Distribution{Entities: entities}, true
}

// IsEntityID validates HA's domain.object_id shape. One malformed ID makes HA
// reject the whole subscribe_entities request, which would blank every tile.
func IsEntityID(id string) bool {
	domain, objectID, ok := strings.Cut(id, ".")
	if !ok {
		return false
	}
	return isEntityPart(domain) && isEntityPart(objectID)
}

func isEntityPart(p string) bool {
	if len(p) == 0 || p[0] == '_' || p[len(p)-1] == '_' {
		return false
	}
	for i := 0; i < len(p); i++ {
		b := p[i]
		if !((b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_') {
			return false
		}
	}
	return true
}

func entityDomain(entityID string) string {
	domain, _, _ := strings.Cut(entityID, ".")
	return domain
}

func parseTapAction(raw any, present bool, entityID string) TapAction {
	if !present {
		switch entityDomain(entityID) {
		case "light", "switch", "fan", "input_boolean", "automation":
			return TapAction{Kind: TapActionToggle}
		default:
			// HA's tile opens its more-info dialog when there is nothing to toggle.
			return TapAction{Kind: TapActionMoreInfo}
		}
	}
	action, ok := raw.(map[string]any)
	if !ok {
		return TapAction{Kind: TapActionNone}
	}
	// The panel has no confirm dialog, so a guarded action must not run at all.
	if conf, hasConf := action["confirmation"]; hasConf {
		if b, isBool := conf.(bool); !isBool || b {
			return TapAction{Kind: TapActionNone}
		}
	}
	var serviceKey string
	switch strField(action, "action") {
	case "toggle":
		return TapAction{Kind: TapActionToggle}
	case "more-info":
		return TapAction{Kind: TapActionMoreInfo}
	case "perform-action":
		serviceKey = "perform_action"
	case "call-service":
		serviceKey = "service"
	default:
		return TapAction{Kind: TapActionNone}
	}
	rawService := strField(action, serviceKey)
	domain, service, ok := strings.Cut(rawService, ".")
	if !ok || domain == "" || service == "" || strings.Contains(service, ".") {
		return TapAction{Kind: TapActionNone}
	}
	target := objField(action, "target")
	if target == nil {
		target = map[string]any{}
	}
	data := objField(action, "data")
	if data == nil {
		data = objField(action, "service_data")
	}
	if data == nil {
		data = map[string]any{}
	}
	return TapAction{
		Kind:    TapActionCall,
		Domain:  domain,
		Service: service,
		Target:  target,
		Data:    data,
	}
}
