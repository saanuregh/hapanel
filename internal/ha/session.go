package ha

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/saanuregh/hapanel/internal/dashboard"
)

type forecastSub struct {
	id       uint64
	entityID string
	kind     dashboard.ForecastKind
}

type entitySub struct {
	id       uint64
	entityID string
}

type artRequest struct {
	entityID string
	path     string
}

type historyReq struct {
	id    uint64
	asked []string
}

type pendingPing struct {
	id   uint64
	sent time.Time
}

// session holds one WebSocket connection's state; message IDs and subscriptions die with the socket.
type session struct {
	token            string
	dashboard        string
	entities         *Entities
	layoutGeneration *uint64
	now              func() time.Time

	authenticated         bool
	nextID                uint64
	outbox                []map[string]any
	layout                *dashboard.Layout
	configRequest         uint64
	lovelaceSubscription  uint64
	entitySubscription    uint64
	awaitingFirstEntities bool
	forecastSubscriptions []forecastSub
	todoSubscriptions     []entitySub
	calendarSubscriptions []entitySub
	artRequested          map[string]string
	artWanted             []artRequest
	historyRequests       []historyReq
	pendingPing           *pendingPing
}

func newSession(token, dashboardPath string, entities *Entities, layoutGeneration *uint64) *session {
	return &session{
		token:            token,
		dashboard:        dashboardPath,
		entities:         entities,
		layoutGeneration: layoutGeneration,
		now:              time.Now,
		nextID:           1,
		artRequested:     make(map[string]string),
	}
}

func (s *session) request(build func(uint64) map[string]any) uint64 {
	id := s.nextID
	s.nextID++
	s.outbox = append(s.outbox, build(id))
	return id
}

func (s *session) receive(data []byte, updates func(Update)) *connEnd {
	var msg map[string]any
	if err := json.Unmarshal(data, &msg); err != nil {
		fmt.Fprintf(os.Stderr, "hapanel: ignoring a frame that is not JSON: %v\n", err)
		return nil
	}
	return s.handle(msg, updates)
}

func (s *session) handle(msg map[string]any, updates func(Update)) *connEnd {
	kind, _ := msg["type"].(string)
	id, hasID := asUint64(msg["id"])

	switch kind {
	case "auth_required":
		if !s.authenticated {
			s.outbox = append(s.outbox, msgAuth(s.token))
			return nil
		}
	case "auth_ok":
		if !s.authenticated {
			s.authenticated = true
			updates(Update{
				Kind:       UpdateConnection,
				Connection: ConnectionState{Kind: ConnectionConnected},
			})
			s.loadLayout()
			s.lovelaceSubscription = s.request(msgSubscribeLovelaceUpdated)
			return nil
		}
	case "auth_invalid":
		reason, _ := msg["message"].(string)
		if reason == "" {
			reason = "?"
		}
		fmt.Fprintf(os.Stderr, "hapanel: authentication failed: %s\n", reason)
		return &connEnd{kind: connEndAuthFailed}
	case "result":
		if hasID && s.authenticated {
			s.handleResult(id, msg, updates)
			return nil
		}
	case "event":
		if hasID && s.authenticated {
			s.handleEvent(id, msg["event"], updates)
			return nil
		}
	case "pong":
		if hasID {
			if s.pendingPing != nil && s.pendingPing.id == id {
				s.pendingPing = nil
			}
			return nil
		}
	}

	fmt.Fprintf(os.Stderr, "hapanel: ignoring a message of type %q with id %v\n", kind, msg["id"])
	return nil
}

func (s *session) loadLayout() {
	dash := s.dashboard
	s.configRequest = s.request(func(id uint64) map[string]any {
		return msgLovelaceConfig(id, dash)
	})
}

func (s *session) handleResult(id uint64, msg map[string]any, updates func(Update)) {
	success, _ := msg["success"].(bool)

	if s.configRequest == id {
		s.configRequest = 0
		var layoutPtr *dashboard.Layout
		var layoutErr *dashboard.LayoutError
		if success {
			parsed, err := dashboard.ParseLayoutValue(msg["result"])
			if err != nil {
				var le *dashboard.LayoutError
				if errors.As(err, &le) {
					layoutErr = le
				} else {
					layoutErr = &dashboard.LayoutError{
						Kind:   dashboard.LayoutErrorUnavailable,
						Reason: err.Error(),
					}
				}
			} else {
				layoutPtr = &parsed
			}
		} else {
			errMsg := errorText(msg)
			fmt.Fprintf(os.Stderr, "hapanel: lovelace/config for %q failed: %s\n", s.dashboard, errMsg)
			layoutErr = &dashboard.LayoutError{
				Kind:   dashboard.LayoutErrorUnavailable,
				Reason: errMsg,
			}
		}
		s.layout = layoutPtr
		*s.layoutGeneration++
		updates(Update{
			Kind:      UpdateLayout,
			Layout:    layoutPtr,
			LayoutErr: layoutErr,
		})
		s.subscribeEntities()
		return
	}

	if idx := slices.IndexFunc(s.forecastSubscriptions, func(f forecastSub) bool { return f.id == id }); idx >= 0 {
		if !success {
			// Likely the weather integration still loading after an HA restart; the next
			// history refresh, or the entity's next change, subscribes again.
			sub := s.forecastSubscriptions[idx]
			s.forecastSubscriptions = swapRemove(s.forecastSubscriptions, idx)
			fmt.Fprintf(os.Stderr, "hapanel: %s forecast for %s refused: %s\n",
				sub.kind.Name(), sub.entityID, errorText(msg))
		}
		return
	}

	if !success {
		if entityID, ok := takeEntitySub(&s.todoSubscriptions, id); ok {
			fmt.Fprintf(os.Stderr, "hapanel: to-do list %s refused: %s\n", entityID, errorText(msg))
			return
		}
		if entityID, ok := takeEntitySub(&s.calendarSubscriptions, id); ok {
			fmt.Fprintf(os.Stderr, "hapanel: calendar %s refused: %s\n", entityID, errorText(msg))
			return
		}
	}

	if idx := slices.IndexFunc(s.historyRequests, func(h historyReq) bool { return h.id == id }); idx >= 0 {
		req := s.historyRequests[idx]
		s.historyRequests = swapRemove(s.historyRequests, idx)
		if success {
			found := ParseHistory(msg["result"])
			// HA leaves out entities without history; they get an empty one so a sheet
			// waiting for it stops waiting.
			for _, askedID := range req.asked {
				if !slices.ContainsFunc(found, func(h EntityHistory) bool { return h.EntityID == askedID }) {
					found = append(found, EntityHistory{EntityID: askedID})
				}
			}
			updates(Update{Kind: UpdateHistory, History: found})
		} else {
			fmt.Fprintf(os.Stderr, "hapanel: history request %d failed: %s\n", id, errorText(msg))
		}
		return
	}

	if !success {
		fmt.Fprintf(os.Stderr, "hapanel: request %d failed: %s\n", id, errorText(msg))
	}
}

func (s *session) unsubscribeIDs(ids ...uint64) {
	for _, old := range ids {
		subID := old
		s.request(func(id uint64) map[string]any { return msgUnsubscribeEvents(id, subID) })
	}
}

func (s *session) subscribeEntities() {
	if s.entitySubscription != 0 {
		s.unsubscribeIDs(s.entitySubscription)
		s.entitySubscription = 0
	}
	for _, old := range s.forecastSubscriptions {
		s.unsubscribeIDs(old.id)
	}
	s.forecastSubscriptions = nil

	// Calendars wait for the view's next CommandCalendarWindow, which follows every layout.
	for _, old := range s.todoSubscriptions {
		s.unsubscribeIDs(old.id)
	}
	s.todoSubscriptions = nil
	for _, old := range s.calendarSubscriptions {
		s.unsubscribeIDs(old.id)
	}
	s.calendarSubscriptions = nil

	// The first states of the new subscription ask again for every media card's art.
	clear(s.artRequested)

	if s.layout == nil {
		return
	}
	if ids := s.layout.EntityIDs(); len(ids) > 0 {
		s.entitySubscription = s.request(func(id uint64) map[string]any { return msgSubscribeEntities(id, ids) })
		s.awaitingFirstEntities = true
	}
	for _, entityID := range s.layout.TodoLists() {
		eid := entityID
		id := s.request(func(id uint64) map[string]any { return msgSubscribeTodoItems(id, eid) })
		s.todoSubscriptions = append(s.todoSubscriptions, entitySub{id: id, entityID: eid})
	}
}

func (s *session) calendarWindow(start, end string) {
	if s.layout == nil {
		return
	}
	calendars := s.layout.Calendars()
	for _, old := range s.calendarSubscriptions {
		s.unsubscribeIDs(old.id)
	}
	s.calendarSubscriptions = nil
	for _, entityID := range calendars {
		eid := entityID
		id := s.request(func(id uint64) map[string]any { return msgSubscribeCalendarEvents(id, eid, start, end) })
		s.calendarSubscriptions = append(s.calendarSubscriptions, entitySub{id: id, entityID: eid})
	}
}

func (s *session) wantArt(changed []string) {
	if s.layout == nil {
		return
	}
	for _, entityID := range changed {
		if !s.isMediaCardEntity(entityID) {
			continue
		}
		st, ok := s.entities.Get(entityID)
		if !ok {
			continue
		}
		path, ok := st.Text("entity_picture")
		if !ok || !strings.HasPrefix(path, "/") {
			continue
		}
		if s.artRequested[entityID] == path {
			continue
		}
		s.artRequested[entityID] = path
		s.artWanted = append(s.artWanted, artRequest{entityID: entityID, path: path})
	}
}

// artFailed clears a failed fetch so the next state update retries it, unless newer art superseded it.
func (s *session) artFailed(entityID, path string) {
	if s.artRequested[entityID] == path {
		delete(s.artRequested, entityID)
	}
}

func (s *session) handleEvent(id uint64, rawEvent any, updates func(Update)) {
	event, ok := rawEvent.(map[string]any)
	if !ok {
		fmt.Fprintf(os.Stderr, "hapanel: ignoring event %d without a body\n", id)
		return
	}

	if s.entitySubscription == id {
		replace := s.awaitingFirstEntities
		s.awaitingFirstEntities = false
		changed := s.entities.Apply(event, replace)
		if replace {
			s.requestTrends()
		}
		s.wantArt(changed)
		// Also on later changes: a weather entity may load after the panel connects.
		if slices.ContainsFunc(changed, func(cid string) bool { return strings.HasPrefix(cid, "weather.") }) {
			s.subscribeForecasts()
		}
		if len(changed) > 0 {
			changes := make([]EntityChange, len(changed))
			for i, cid := range changed {
				if st, exists := s.entities.Get(cid); exists {
					cloned := st.Clone()
					changes[i] = EntityChange{EntityID: cid, State: &cloned}
				} else {
					changes[i] = EntityChange{EntityID: cid, State: nil}
				}
			}
			updates(Update{Kind: UpdateStates, States: changes})
		}
		return
	}

	if s.lovelaceSubscription == id {
		data, _ := event["data"].(map[string]any)
		urlPath, hasPath := data["url_path"]
		var ours bool
		if s.dashboard == "" {
			ours = !hasPath || urlPath == nil
		} else {
			p, ok := urlPath.(string)
			ours = ok && p == s.dashboard
		}
		if ours {
			s.loadLayout()
		}
		return
	}

	if idx := slices.IndexFunc(s.todoSubscriptions, func(t entitySub) bool { return t.id == id }); idx >= 0 {
		updates(Update{
			Kind:     UpdateTodoItems,
			EntityID: s.todoSubscriptions[idx].entityID,
			Items:    event,
		})
		return
	}

	if idx := slices.IndexFunc(s.calendarSubscriptions, func(c entitySub) bool { return c.id == id }); idx >= 0 {
		updates(Update{
			Kind:     UpdateCalendarEvents,
			EntityID: s.calendarSubscriptions[idx].entityID,
			Events:   event,
		})
		return
	}

	if idx := slices.IndexFunc(s.forecastSubscriptions, func(f forecastSub) bool { return f.id == id }); idx >= 0 {
		sub := s.forecastSubscriptions[idx]
		updates(Update{
			Kind:         UpdateForecast,
			EntityID:     sub.entityID,
			ForecastKind: sub.kind,
			Forecast:     event,
		})
		return
	}
	// Any other ID is a subscription already replaced; its events are stale.
}

func (s *session) subscribeForecasts() {
	if s.awaitingFirstEntities || s.entitySubscription == 0 || s.layout == nil {
		return
	}
	for _, req := range s.layout.Forecasts() {
		var features uint64
		if st, ok := s.entities.Get(req.EntityID); ok {
			if raw, ok := st.Attribute("supported_features"); ok {
				features, _ = asUint64(raw)
			}
		}
		subscribed := slices.ContainsFunc(s.forecastSubscriptions, func(f forecastSub) bool {
			return f.entityID == req.EntityID && f.kind == req.Kind
		})
		if subscribed || features&req.Kind.FeatureBit() == 0 {
			continue
		}
		eid, kind := req.EntityID, req.Kind
		id := s.request(func(id uint64) map[string]any { return msgSubscribeForecast(id, eid, kind.Name()) })
		s.forecastSubscriptions = append(s.forecastSubscriptions, forecastSub{id: id, entityID: eid, kind: kind})
	}
}

func (s *session) requestTrends() {
	if s.layout == nil {
		return
	}
	trends := s.layout.Trends()
	if len(trends) == 0 {
		return
	}
	var maxHours uint32
	ids := make([]string, len(trends))
	for i, t := range trends {
		ids[i] = t.EntityID
		if t.Hours > maxHours {
			maxHours = t.Hours
		}
	}
	s.requestHistory(ids, maxHours)
}

func (s *session) requestHistory(entityIDs []string, hours uint32) {
	start := ISOTime(s.now().UTC().Unix() - int64(hours)*3600)
	asked := slices.Clone(entityIDs)
	id := s.request(func(id uint64) map[string]any { return msgHistory(id, asked, start) })
	s.historyRequests = append(s.historyRequests, historyReq{id: id, asked: asked})
}

func (s *session) hasCard(match func(dashboard.Card) bool) bool {
	if s.layout == nil {
		return false
	}
	for _, p := range s.layout.Pages {
		for _, sec := range p.Sections {
			if slices.ContainsFunc(sec.Cards, match) {
				return true
			}
		}
	}
	return false
}

func (s *session) inLayout(entityID string) bool {
	return s.hasCard(func(c dashboard.Card) bool { return slices.Contains(c.EntityIDs(), entityID) })
}

func (s *session) isMediaCardEntity(entityID string) bool {
	return s.hasCard(func(c dashboard.Card) bool {
		return c.Kind == dashboard.CardMedia && c.Media != nil && c.Media.EntityID == entityID
	})
}

func (s *session) command(cmd Command) {
	if !s.authenticated {
		fmt.Fprintf(os.Stderr, "hapanel: not connected, dropped command %v\n", cmd.Kind)
		return
	}
	switch cmd.Kind {
	case CommandTap:
		s.tap(cmd.Generation, cmd.Page, cmd.Section, cmd.Card)
	case CommandCall:
		if !Allowed(cmd.EntityID, cmd.Service) ||
			!DataAllowed(cmd.EntityID, cmd.Service, cmd.Data) ||
			!s.inLayout(cmd.EntityID) {
			fmt.Fprintf(os.Stderr, "hapanel: refused %s on %s\n", cmd.Service, cmd.EntityID)
			return
		}
		domain := Domain(cmd.EntityID)
		target := map[string]any{"entity_id": cmd.EntityID}
		s.request(func(id uint64) map[string]any {
			return msgCallService(id, domain, cmd.Service, target, cmd.Data)
		})
	case CommandHistory:
		if s.inLayout(cmd.EntityID) {
			hours := max(uint32(1), min(cmd.Hours, 24*7))
			s.requestHistory([]string{cmd.EntityID}, hours)
		}
	case CommandCalendarWindow:
		s.calendarWindow(cmd.Start, cmd.End)
	}
}

func (s *session) tap(generation uint64, page, section, card int) {
	if generation != *s.layoutGeneration {
		fmt.Fprintf(os.Stderr,
			"hapanel: dropped a tap on %d/%d/%d for layout %d; the current one is %d\n",
			page, section, card, generation, *s.layoutGeneration)
		return
	}
	if s.layout == nil || page < 0 || page >= len(s.layout.Pages) {
		return
	}
	p := s.layout.Pages[page]
	if section < 0 || section >= len(p.Sections) {
		return
	}
	sec := p.Sections[section]
	if card < 0 || card >= len(sec.Cards) {
		return
	}
	c := sec.Cards[card]
	if c.Kind != dashboard.CardTile || c.Tile == nil {
		return
	}
	tile := c.Tile
	switch tile.Action.Kind {
	case dashboard.TapActionToggle:
		target := map[string]any{"entity_id": tile.EntityID}
		s.request(func(id uint64) map[string]any {
			return msgCallService(id, "homeassistant", "toggle", target, nil)
		})
	case dashboard.TapActionCall:
		act := tile.Action
		s.request(func(id uint64) map[string]any {
			return msgCallService(id, act.Domain, act.Service, act.Target, act.Data)
		})
	case dashboard.TapActionNone, dashboard.TapActionMoreInfo:
	}
}

func (s *session) ping(now time.Time) {
	id := s.request(msgPing)
	s.pendingPing = &pendingPing{id: id, sent: now}
}

func takeEntitySub(subs *[]entitySub, id uint64) (string, bool) {
	idx := slices.IndexFunc(*subs, func(e entitySub) bool { return e.id == id })
	if idx < 0 {
		return "", false
	}
	entityID := (*subs)[idx].entityID
	*subs = swapRemove(*subs, idx)
	return entityID, true
}

func swapRemove[T any](s []T, idx int) []T {
	last := len(s) - 1
	s[idx] = s[last]
	var zero T
	s[last] = zero
	return s[:last]
}

func errorText(msg map[string]any) string {
	errObj, _ := msg["error"].(map[string]any)
	code, _ := errObj["code"].(string)
	if code == "" {
		code = "no code"
	}
	message, _ := errObj["message"].(string)
	if message == "" {
		message = "no message"
	}
	return fmt.Sprintf("%s (%s)", code, message)
}
