package ha

import (
	"fmt"
	"os"

	"github.com/saanuregh/hapanel/internal/dashboard"
)

func (s *session) command(cmd Command, updates func(Update)) {
	if !s.authenticated {
		fmt.Fprintf(os.Stderr, "hapanel: not connected, dropped command %v\n", cmd.Kind)
		emitActionResult(updates, cmd.ActionID, false, "Offline")
		return
	}
	switch cmd.Kind {
	case CommandTap:
		s.tap(cmd.Generation, cmd.Page, cmd.Section, cmd.Card, cmd.ActionID, updates)
	case CommandCall:
		if !Allowed(cmd.EntityID, cmd.Service) ||
			!DataAllowed(cmd.EntityID, cmd.Service, cmd.Data) ||
			!s.inLayout(cmd.EntityID) {
			fmt.Fprintf(os.Stderr, "hapanel: refused %s on %s\n", cmd.Service, cmd.EntityID)
			emitActionResult(updates, cmd.ActionID, false, "Refused")
			return
		}
		domain := Domain(cmd.EntityID)
		target := map[string]any{"entity_id": cmd.EntityID}
		s.requestAction(cmd.ActionID, func(id uint64) map[string]any {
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

func (s *session) requestAction(actionID uint64, build func(uint64) map[string]any) {
	id := s.request(build)
	if actionID != 0 {
		s.pendingActions = append(s.pendingActions, pendingAction{wsID: id, actionID: actionID})
	}
}

func (s *session) tileAt(page, section, card int) *dashboard.Tile {
	if s.layout == nil || page < 0 || page >= len(s.layout.Pages) {
		return nil
	}
	p := s.layout.Pages[page]
	if section < 0 || section >= len(p.Sections) {
		return nil
	}
	sec := p.Sections[section]
	if card < 0 || card >= len(sec.Cards) {
		return nil
	}
	c := sec.Cards[card]
	if c.Kind != dashboard.CardTile {
		return nil
	}
	return c.Tile
}

func (s *session) tap(generation uint64, page, section, card int, actionID uint64, updates func(Update)) {
	if generation != *s.layoutGeneration {
		fmt.Fprintf(os.Stderr,
			"hapanel: dropped a tap on %d/%d/%d for layout %d; the current one is %d\n",
			page, section, card, generation, *s.layoutGeneration)
		emitActionResult(updates, actionID, false, "Unavailable")
		return
	}
	tile := s.tileAt(page, section, card)
	if tile == nil {
		emitActionResult(updates, actionID, false, "Unavailable")
		return
	}
	switch tile.Action.Kind {
	case dashboard.TapActionToggle:
		target := map[string]any{"entity_id": tile.EntityID}
		s.requestAction(actionID, func(id uint64) map[string]any {
			return msgCallService(id, "homeassistant", "toggle", target, nil)
		})
	case dashboard.TapActionCall:
		act := tile.Action
		s.requestAction(actionID, func(id uint64) map[string]any {
			return msgCallService(id, act.Domain, act.Service, act.Target, act.Data)
		})
	default:
		emitActionResult(updates, actionID, false, "Unavailable")
	}
}

func (s *session) failPendingActions(reason string, updates func(Update)) {
	if len(s.pendingActions) == 0 {
		return
	}
	if reason == "" {
		reason = "Disconnected"
	}
	pending := s.pendingActions
	s.pendingActions = nil
	for _, pa := range pending {
		emitActionResult(updates, pa.actionID, false, reason)
	}
}

func emitActionResult(updates func(Update), actionID uint64, ok bool, errMsg string) {
	if actionID == 0 || updates == nil {
		return
	}
	updates(Update{
		Kind:      UpdateActionResult,
		ActionID:  actionID,
		ActionOK:  ok,
		ActionErr: errMsg,
	})
}
