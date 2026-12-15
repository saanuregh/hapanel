package view

import (
	"slices"
	"time"

	"github.com/saanuregh/hapanel/internal/dashboard"
	"github.com/saanuregh/hapanel/internal/feedback"
	"github.com/saanuregh/hapanel/internal/ha"
)

const (
	actionBusyDelay     = 250 * time.Millisecond
	actionConfirmGrace  = 750 * time.Millisecond
	actionTodoGrace     = 1000 * time.Millisecond
	actionTimeout       = 8 * time.Second
	actionErrorDuration = 2500 * time.Millisecond
)

type actionScope uint8

const (
	scopeCard actionScope = iota
	scopeTodoItem
	scopeSheetPower
	scopeSheetLevel
	scopeSheetPreset
	scopeSheetSwatch
)

type actionKey struct {
	scope    actionScope
	page     int
	section  int
	card     int
	entityID string
	sub      string
}

type actionPhase uint8

const (
	phaseQueued actionPhase = iota
	phaseBusy
	phaseError
)

type trackedAction struct {
	id                uint64
	key               actionKey
	entityID          string
	index             int
	expectStateChange bool
	phase             actionPhase
	ackReceived       bool
	stateSeen         bool
	busyAt            time.Time
	graceAt           time.Time
	timeoutAt         time.Time
	errorUntil        time.Time
	errText           string
}

func (a *trackedAction) state() ActionState {
	switch a.phase {
	case phaseBusy:
		return ActionBusy
	case phaseError:
		return ActionError
	default:
		return ActionNone
	}
}

func (a *trackedAction) nextDeadline() time.Time {
	switch a.phase {
	case phaseError:
		return a.errorUntil
	case phaseQueued, phaseBusy:
		end := a.timeoutAt
		if a.ackReceived {
			end = a.graceAt
		}
		if a.phase == phaseQueued && a.busyAt.Before(end) {
			return a.busyAt
		}
		return end
	default:
		return time.Time{}
	}
}

type actionRefresh struct {
	pages    []int
	entities []string
	sheet    bool
}

func (r *actionRefresh) add(c *Controller, key actionKey) {
	switch key.scope {
	case scopeCard:
		if !slices.Contains(r.pages, key.page) {
			r.pages = append(r.pages, key.page)
		}
	case scopeTodoItem:
		if !slices.Contains(r.entities, key.entityID) {
			r.entities = append(r.entities, key.entityID)
		}
	case scopeSheetPower, scopeSheetLevel, scopeSheetPreset, scopeSheetSwatch:
		if c.OpenSheet != nil && c.OpenSheet.target.kind == targetEntity && c.OpenSheet.target.entityID == key.entityID {
			r.sheet = true
		}
	}
}

func (r *actionRefresh) flush(c *Controller) {
	for _, p := range r.pages {
		if p < 0 || p >= len(c.pages) {
			continue
		}
		if isNeighbor(c.currentPage, p) {
			c.refreshPage(p)
		} else {
			c.pages[p].stale = true
		}
	}
	if len(r.entities) > 0 {
		c.refreshEntities(r.entities)
	}
	if r.sheet {
		c.showSheet()
	}
}

func shortActionError(reason string) string {
	switch reason {
	case "Offline", "Disconnected", "Auth failed":
		return "Offline"
	case "Timed out":
		return "Timed out"
	default:
		return "Failed"
	}
}

func sheetActionError(short string) string {
	switch short {
	case "Offline", "Timed out":
		return short
	default:
		return "Action failed · try again"
	}
}

func (c *Controller) startAction(
	key actionKey,
	entityID string,
	index int,
	expectStateChange, blockWhileActive bool,
	now time.Time,
) (uint64, bool, bool) {
	if c.actions == nil {
		c.actions = make(map[actionKey]*trackedAction)
	}
	clearedVisible := false
	if cur, exists := c.actions[key]; exists {
		if blockWhileActive && cur.phase != phaseError {
			return 0, false, false
		}
		clearedVisible = cur.phase != phaseQueued
	}
	c.nextActionID++
	id := c.nextActionID
	c.actions[key] = &trackedAction{
		id:                id,
		key:               key,
		entityID:          entityID,
		index:             index,
		expectStateChange: expectStateChange,
		phase:             phaseQueued,
		busyAt:            now.Add(actionBusyDelay),
		timeoutAt:         now.Add(actionTimeout),
	}
	c.syncActionDeadline()
	return id, true, clearedVisible
}

func (c *Controller) dispatchAction(
	key actionKey,
	entityID string,
	index int,
	expectStateChange, blockWhileActive bool,
	cmd ha.Command,
) {
	now := c.localNow()
	id, ok, cleared := c.startAction(key, entityID, index, expectStateChange, blockWhileActive, now)
	if !ok {
		return
	}
	cmd.ActionID = id
	if !c.send(cmd) {
		c.failAction(id, "Failed", now)
		return
	}
	c.play(feedback.CueTap)
	if cleared {
		c.refreshActionKey(key)
	}
}

func (c *Controller) tapTile(page, section, card int, tile *dashboard.Tile) {
	switch tile.Action.Kind {
	case dashboard.TapActionNone:
		return
	case dashboard.TapActionMoreInfo:
		if c.held(page, section, card) {
			c.play(feedback.CueTap)
		}
		return
	case dashboard.TapActionToggle, dashboard.TapActionCall:
		expectState := tile.Action.Kind == dashboard.TapActionToggle
		key := actionKey{scope: scopeCard, page: page, section: section, card: card}
		c.dispatchAction(key, tile.EntityID, -1, expectState, expectState, ha.Command{
			Kind:       ha.CommandTap,
			Generation: c.LayoutGeneration,
			Page:       page,
			Section:    section,
			Card:       card,
		})
	}
}

func (c *Controller) findActionByID(id uint64) *trackedAction {
	if id == 0 {
		return nil
	}
	for _, act := range c.actions {
		if act.id == id {
			return act
		}
	}
	return nil
}

func (c *Controller) failTrackedAction(act *trackedAction, reason string, now time.Time, ref *actionRefresh) {
	act.phase = phaseError
	act.errText = shortActionError(reason)
	act.errorUntil = now.Add(actionErrorDuration)
	if act.key.scope == scopeTodoItem {
		delete(c.Extras.ticked, todoTickKey{entityID: act.key.entityID, uid: act.key.sub})
	}
	ref.add(c, act.key)
}

func (c *Controller) failTrackedAndFlush(act *trackedAction, reason string, now time.Time) {
	var ref actionRefresh
	c.failTrackedAction(act, reason, now, &ref)
	c.syncActionDeadline()
	ref.flush(c)
	c.play(feedback.CueError)
}

func (c *Controller) failAction(id uint64, reason string, now time.Time) {
	act := c.findActionByID(id)
	if act == nil || act.phase == phaseError {
		return
	}
	c.failTrackedAndFlush(act, reason, now)
}

func (c *Controller) completeActionResult(u ha.Update, now time.Time) {
	act := c.findActionByID(u.ActionID)
	if act == nil || act.phase == phaseError {
		return
	}
	if !u.ActionOK {
		c.failTrackedAndFlush(act, u.ActionErr, now)
		return
	}
	if !act.expectStateChange || act.stateSeen {
		wasBusy := act.phase == phaseBusy
		key := act.key
		delete(c.actions, key)
		c.syncActionDeadline()
		if wasBusy {
			c.refreshActionKey(key)
			c.play(feedback.CueConfirm)
		}
		return
	}
	if act.ackReceived {
		return
	}
	act.ackReceived = true
	grace := actionConfirmGrace
	if act.key.scope == scopeTodoItem {
		grace = actionTodoGrace
	}
	graceAt := now.Add(grace)
	if graceAt.After(act.timeoutAt) {
		graceAt = act.timeoutAt
	}
	act.graceAt = graceAt
	c.syncActionDeadline()
}

func (c *Controller) noteEntityUpdated(entityID string) bool {
	if len(c.actions) == 0 {
		return false
	}
	changed := false
	confirmedBusy := false
	for key, act := range c.actions {
		if act.phase == phaseError || !act.expectStateChange || key.scope == scopeTodoItem || act.entityID != entityID {
			continue
		}
		act.stateSeen = true
		if act.ackReceived {
			if act.phase == phaseBusy {
				confirmedBusy = true
			}
			delete(c.actions, key)
			changed = true
		}
	}
	if changed {
		c.syncActionDeadline()
	}
	return confirmedBusy
}

func (c *Controller) noteTodoUpdated(entityID string, openUIDs map[string]struct{}) {
	if len(c.actions) == 0 {
		return
	}
	changed := false
	confirmedBusy := false
	for key, act := range c.actions {
		if act.phase == phaseError || key.scope != scopeTodoItem || act.entityID != entityID {
			continue
		}
		if _, stillOpen := openUIDs[key.sub]; !stillOpen {
			act.stateSeen = true
			if act.ackReceived {
				if act.phase == phaseBusy {
					confirmedBusy = true
				}
				delete(c.actions, key)
				changed = true
			}
		}
	}
	if changed {
		c.syncActionDeadline()
	}
	if confirmedBusy {
		c.play(feedback.CueConfirm)
	}
}

func (c *Controller) failAllActiveActions(reason string, now time.Time) {
	if len(c.actions) == 0 {
		return
	}
	var ref actionRefresh
	any := false
	for _, act := range c.actions {
		if act.phase == phaseError {
			continue
		}
		c.failTrackedAction(act, reason, now, &ref)
		any = true
	}
	if !any {
		return
	}
	c.syncActionDeadline()
	ref.flush(c)
	c.play(feedback.CueError)
}

func (c *Controller) clearLayoutActions() {
	if len(c.actions) == 0 {
		return
	}
	changed := false
	for key := range c.actions {
		if key.scope == scopeCard || key.scope == scopeTodoItem {
			delete(c.actions, key)
			changed = true
		}
	}
	if changed {
		c.syncActionDeadline()
	}
}

func (c *Controller) tickActions(now time.Time) {
	if len(c.actions) == 0 {
		c.syncActionDeadline()
		return
	}
	var ref actionRefresh
	confirmedBusy := false
	timedOut := false
	for key, act := range c.actions {
		switch act.phase {
		case phaseError:
			if !now.Before(act.errorUntil) {
				delete(c.actions, key)
				ref.add(c, key)
			}
		case phaseQueued, phaseBusy:
			switch {
			case act.ackReceived && !now.Before(act.graceAt):
				wasBusy := act.phase == phaseBusy
				delete(c.actions, key)
				if wasBusy {
					ref.add(c, key)
					confirmedBusy = true
				}
			case !act.ackReceived && !now.Before(act.timeoutAt):
				c.failTrackedAction(act, "Timed out", now, &ref)
				timedOut = true
			case act.phase == phaseQueued && !now.Before(act.busyAt):
				act.phase = phaseBusy
				ref.add(c, key)
			}
		}
	}
	c.syncActionDeadline()
	ref.flush(c)
	if confirmedBusy {
		c.play(feedback.CueConfirm)
	}
	if timedOut {
		c.play(feedback.CueError)
	}
}

func (c *Controller) syncActionDeadline() {
	var earliest time.Time
	has := false
	for _, act := range c.actions {
		at := act.nextDeadline()
		if at.IsZero() {
			continue
		}
		if !has || at.Before(earliest) {
			earliest = at
			has = true
		}
	}
	c.sched.SetActionDeadline(has, earliest)
}

func (c *Controller) refreshActionKey(key actionKey) {
	var ref actionRefresh
	ref.add(c, key)
	ref.flush(c)
}

func (c *Controller) cardActionState(page, section, card int) (ActionState, string) {
	act, ok := c.actions[actionKey{scope: scopeCard, page: page, section: section, card: card}]
	if !ok {
		return ActionNone, ""
	}
	st := act.state()
	if st == ActionError {
		return st, act.errText
	}
	return st, ""
}

func (c *Controller) cardSubActionState(page, section, card int, sub string) ActionState {
	act, ok := c.actions[actionKey{scope: scopeCard, page: page, section: section, card: card, sub: sub}]
	if !ok {
		return ActionNone
	}
	return act.state()
}

func (c *Controller) todoActionState(entityID, uid string) ActionState {
	act, ok := c.actions[actionKey{scope: scopeTodoItem, entityID: entityID, sub: uid}]
	if !ok {
		return ActionNone
	}
	return act.state()
}

func (c *Controller) applySheetActions(entityID string, data *SheetView) {
	var latestErrID uint64
	var latestErr string
	recordErr := func(act *trackedAction) {
		if act.phase == phaseError && act.id >= latestErrID {
			latestErrID = act.id
			latestErr = sheetActionError(act.errText)
		}
	}

	if act, ok := c.actions[actionKey{scope: scopeSheetPower, entityID: entityID}]; ok {
		data.PowerAction = act.state()
		recordErr(act)
	}
	if act, ok := c.actions[actionKey{scope: scopeSheetLevel, entityID: entityID}]; ok {
		data.LevelAction = act.state()
		recordErr(act)
	}
	if act, ok := c.actions[actionKey{scope: scopeSheetPreset, entityID: entityID}]; ok {
		if st := act.state(); st != ActionNone {
			data.PresetAction = st
			data.PresetTarget = act.index
		}
		recordErr(act)
	}
	if act, ok := c.actions[actionKey{scope: scopeSheetSwatch, entityID: entityID}]; ok {
		if st := act.state(); st != ActionNone {
			data.SwatchAction = st
			data.SwatchTarget = act.index
		}
		recordErr(act)
	}
	data.ActionError = latestErr
}
