package view

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/saanuregh/hapanel/internal/art"
	"github.com/saanuregh/hapanel/internal/dashboard"
	"github.com/saanuregh/hapanel/internal/feedback"
	"github.com/saanuregh/hapanel/internal/ha"
	"github.com/saanuregh/hapanel/internal/look"
)

const (
	// calendarAheadDays is how far past today the calendar asks for events for its "Next" list.
	calendarAheadDays = 60
	calendarUpcoming  = 3
	// todoTickSeconds is how long a ticked item waits for HA's next list before reverting to open.
	todoTickSeconds = 30.0
)

type cachedArt struct {
	url    string
	gen    uint64
	shaped art.Shaped
	tint   look.RGB
}

type calendarShown struct {
	entityIDs []string
	month     look.Date
	selected  look.Date
}

type todoTickKey struct {
	entityID string
	uid      string
}

type extrasState struct {
	art      map[string]cachedArt
	artGen   uint64
	events   map[string][]look.CalendarEvent
	items    map[string][]look.TodoItem
	shown    map[string]calendarShown
	ticked   map[todoTickKey]float64
	hasToday bool
	today    look.Date
	hasWin   bool
	winStart string
	winEnd   string
}

func newExtrasState() extrasState {
	return extrasState{
		art:    make(map[string]cachedArt),
		events: make(map[string][]look.CalendarEvent),
		items:  make(map[string][]look.TodoItem),
		shown:  make(map[string]calendarShown),
		ticked: make(map[todoTickKey]float64),
	}
}

func calendarKey(entityIDs []string) string {
	return strings.Join(entityIDs, "\x00")
}

func shiftMonth(d look.Date, delta int) look.Date {
	t := time.Date(d.Year, d.Month+time.Month(delta), 1, 12, 0, 0, 0, time.UTC)
	return look.Date{Year: t.Year(), Month: t.Month(), Day: 1}
}

func (c *Controller) picture(entityID string) (string, bool) {
	st, ok := c.Entities[entityID]
	if !ok {
		return "", false
	}
	return st.Text("entity_picture")
}

func (c *Controller) applyCalendarEvents(entityID string, raw map[string]any) {
	c.Extras.events[entityID] = look.ParseCalendar(raw)
	c.refreshEntities([]string{entityID})
}

func (c *Controller) applyTodoItems(entityID string, raw map[string]any) {
	items := look.ParseTodo(raw)
	openUIDs := make(map[string]struct{}, len(items))
	for _, item := range items {
		if !item.Done {
			openUIDs[item.UID] = struct{}{}
		}
	}
	// Drop optimistic ticks whose UID disappeared from the open list, keeping sibling pending ticks.
	for k := range c.Extras.ticked {
		if k.entityID == entityID {
			if _, stillOpen := openUIDs[k.uid]; !stillOpen {
				delete(c.Extras.ticked, k)
			}
		}
	}
	c.Extras.items[entityID] = items
	c.noteTodoUpdated(entityID, openUIDs)
	c.refreshEntities([]string{entityID})
}

// applyAlbumArt decodes and shapes new album art; art for a picture the player
// no longer names (a slow fetch for an earlier track) is dropped.
func (c *Controller) applyAlbumArt(entityID, url string, imgBytes []byte) {
	cur, ok := c.picture(entityID)
	if !ok || cur != url {
		return
	}
	shaped, ok := art.DecodeAndShape(imgBytes)
	if !ok {
		fmt.Fprintf(os.Stderr, "hapanel: album art for %s could not be decoded\n", entityID)
		delete(c.Extras.art, entityID)
		c.refreshEntities([]string{entityID})
		return
	}
	c.Extras.artGen++
	c.Extras.art[entityID] = cachedArt{
		url:    url,
		gen:    c.Extras.artGen,
		shaped: shaped,
		tint:   look.FromRGB(shaped.Tint[0], shaped.Tint[1], shaped.Tint[2]),
	}
	c.refreshEntities([]string{entityID})
}

func (c *Controller) buildMedia(page, section, cardIdx int, card *dashboard.MediaCard) MediaView {
	st := c.entityInfo(card.EntityID)
	pb := look.Playback(st, c.nowSec())
	pic, hasPic := c.picture(card.EntityID)
	var mv MediaView
	mv.Name = look.Name(card.EntityID, card.Name, st)
	mv.Title = pb.Title
	mv.Artist = pb.Artist
	mv.Active = pb.Active
	mv.Playing = pb.Playing
	mv.State, _ = look.Value(card.EntityID, st)
	if pb.HasPosition {
		mv.Position = pb.Position
	} else {
		mv.Position = -1.0
	}
	if cached, ok := c.Extras.art[card.EntityID]; ok && pb.Active && hasPic && pic == cached.url {
		mv.HasArt = true
		mv.ArtURL = cached.url
		mv.ArtGen = cached.gen
		mv.Art = cached.shaped
		mv.Tint = cached.tint
	}
	mv.PrevAction = c.cardSubActionState(page, section, cardIdx, "media_previous_track")
	mv.PlayAction = c.cardSubActionState(page, section, cardIdx, "media_play_pause")
	mv.NextAction = c.cardSubActionState(page, section, cardIdx, "media_next_track")
	return mv
}

func (c *Controller) calendarShownFor(card *dashboard.CalendarCard) calendarShown {
	if s, ok := c.Extras.shown[calendarKey(card.EntityIDs)]; ok {
		return s
	}
	today := c.today()
	return calendarShown{
		entityIDs: card.EntityIDs,
		month:     look.FirstOfMonth(today),
		selected:  today,
	}
}

func (c *Controller) buildCalendar(card *dashboard.CalendarCard) CalendarView {
	shown := c.calendarShownFor(card)
	today := c.today()
	var events []look.CalendarEvent
	for idx, entityID := range card.EntityIDs {
		for _, ev := range c.Extras.events[entityID] {
			ev.Calendar = idx
			events = append(events, ev)
		}
	}

	start := look.GridStart(shown.month)
	dayCount := look.GridDays(shown.month)
	days := make([]DayCellView, dayCount)
	for i := range dayCount {
		d := start.AddDays(i)
		onDay := look.OnDay(events, d)
		var cals []int
		for _, ev := range onDay {
			cals = append(cals, ev.Calendar)
		}
		slices.Sort(cals)
		cals = slices.Compact(cals)
		var dots []look.RGB
		if len(cals) > 0 {
			dots = make([]look.RGB, len(cals))
			for j, calIdx := range cals {
				dots[j] = segmentColor(calIdx)
			}
		}
		days[i] = DayCellView{
			Number:   strconv.Itoa(d.Day),
			InMonth:  d.Month == shown.month.Month,
			Today:    d == today,
			Selected: d == shown.selected,
			Dots:     dots,
		}
	}

	makeRow := func(ev look.CalendarEvent, withDate bool) EventRowView {
		entityID := card.EntityIDs[ev.Calendar]
		name := look.Name(entityID, "", c.entityInfo(entityID))
		return EventRowView{
			Summary: ev.Summary,
			Detail:  look.EventDetail(ev, name, withDate),
			Color:   segmentColor(ev.Calendar),
		}
	}

	selectedEvents := look.OnDay(events, shown.selected)
	onSelected := make([]EventRowView, len(selectedEvents))
	for i, ev := range selectedEvents {
		onSelected[i] = makeRow(ev, false)
	}

	var upcoming []EventRowView
	if shown.selected == today {
		up := look.Upcoming(events, c.localNow(), calendarUpcoming)
		upcoming = make([]EventRowView, len(up))
		for i, ev := range up {
			upcoming[i] = makeRow(ev, true)
		}
	}

	dateStr := strings.ToUpper(look.ShortDate(shown.selected))
	heading := dateStr
	if shown.selected == today {
		heading = "TODAY · " + dateStr
	}
	monthLabel := time.Date(shown.month.Year, shown.month.Month, 1, 12, 0, 0, 0, time.UTC).Format("January 2006")
	return CalendarView{
		Month:    monthLabel,
		Days:     days,
		Heading:  heading,
		Events:   onSelected,
		Upcoming: upcoming,
	}
}

func (c *Controller) buildTodo(card *dashboard.TodoCard) TodoView {
	now := c.localNow()
	var rows []TodoRowView
	openCount := 0
	for _, item := range c.Extras.items[card.EntityID] {
		if item.Done {
			continue
		}
		var due string
		var late bool
		if item.Due != nil {
			due, late = look.DueText(*item.Due, now)
		}
		_, ticked := c.Extras.ticked[todoTickKey{entityID: card.EntityID, uid: item.UID}]
		if !ticked {
			openCount++
		}
		rows = append(rows, TodoRowView{
			UID:     item.UID,
			Summary: item.Summary,
			Due:     due,
			Late:    late,
			Ticked:  ticked,
			Action:  c.todoActionState(card.EntityID, item.UID),
		})
	}
	title := "To-do"
	if st := c.entityInfo(card.EntityID); st != nil {
		title = look.Name(card.EntityID, "", st)
	}
	var openLabel string
	if openCount > 0 {
		openLabel = fmt.Sprintf("%d open", openCount)
	}
	return TodoView{
		Title: title,
		Open:  openLabel,
		Items: rows,
	}
}

func (c *Controller) cardAction(page, section, card int, name, value string) {
	found := c.cardAt(page, section, card)
	if found == nil {
		return
	}
	switch {
	case found.Kind == dashboard.CardMedia && found.Media != nil && name == "media":
		expectState := value == "media_play_pause"
		key := actionKey{scope: scopeCard, page: page, section: section, card: card, sub: value}
		c.dispatchAction(key, found.Media.EntityID, -1, expectState, expectState, ha.Command{
			Kind:     ha.CommandCall,
			EntityID: found.Media.EntityID,
			Service:  value,
			Data:     map[string]any{},
		})
	case found.Kind == dashboard.CardCalendar && found.Calendar != nil && name == "month":
		cal := found.Calendar
		shown := c.calendarShownFor(cal)
		delta := 1
		if value == "-1" {
			delta = -1
		}
		month := shiftMonth(shown.month, delta)
		today := c.today()
		selected := month
		if month == look.FirstOfMonth(today) {
			selected = today
		}
		c.Extras.shown[calendarKey(cal.EntityIDs)] = calendarShown{
			entityIDs: slices.Clone(cal.EntityIDs),
			month:     month,
			selected:  selected,
		}
		c.askCalendarWindow()
		c.refreshEntities(cal.EntityIDs)
		c.play(feedback.CueTick)
	case found.Kind == dashboard.CardCalendar && found.Calendar != nil && name == "day":
		cal := found.Calendar
		shown := c.calendarShownFor(cal)
		idx, err := strconv.Atoi(value)
		if err != nil || idx < 0 || idx >= look.GridDays(shown.month) {
			return
		}
		selected := look.GridStart(shown.month).AddDays(idx)
		c.Extras.shown[calendarKey(cal.EntityIDs)] = calendarShown{
			entityIDs: slices.Clone(cal.EntityIDs),
			month:     shown.month,
			selected:  selected,
		}
		c.refreshEntities(cal.EntityIDs)
		c.play(feedback.CueTick)
	case found.Kind == dashboard.CardTodo && found.Todo != nil && name == "done":
		todo := found.Todo
		key := todoTickKey{entityID: todo.EntityID, uid: value}
		if _, already := c.Extras.ticked[key]; already {
			return
		}
		actKey := actionKey{scope: scopeTodoItem, entityID: todo.EntityID, sub: value}
		now := c.localNow()
		id, ok, _ := c.startAction(actKey, todo.EntityID, -1, true, true, now)
		if !ok {
			return
		}
		c.Extras.ticked[key] = c.nowSec()
		if !c.send(ha.Command{
			Kind:     ha.CommandCall,
			ActionID: id,
			EntityID: todo.EntityID,
			Service:  "update_item",
			Data:     map[string]any{"item": value, "status": "completed"},
		}) {
			c.failAction(id, "Failed", now)
			return
		}
		c.play(feedback.CueTap)
		c.refreshEntities([]string{todo.EntityID})
	}
}

// resetCalendars resets every calendar to today on a page change or after midnight.
func (c *Controller) resetCalendars(pageChanged bool) {
	today := c.today()
	newDay := !c.Extras.hasToday || c.Extras.today != today
	c.Extras.hasToday = true
	c.Extras.today = today
	if !newDay && (!pageChanged || len(c.Extras.shown) == 0) {
		return
	}
	var ids []string
	for _, s := range c.Extras.shown {
		ids = append(ids, s.entityIDs...)
	}
	clear(c.Extras.shown)
	c.askCalendarWindow()
	if len(ids) > 0 {
		c.refreshEntities(ids)
	}
}

func (c *Controller) askCalendarWindow() {
	if c.Layout == nil {
		return
	}
	var first, last look.Date
	hasCal := false
	for _, page := range c.Layout.Pages {
		for _, sec := range page.Sections {
			for _, card := range sec.Cards {
				if card.Kind == dashboard.CardCalendar && card.Calendar != nil {
					start := look.GridStart(c.calendarShownFor(card.Calendar).month)
					if !hasCal {
						first, last = start, start
						hasCal = true
					} else {
						if start.Before(first) {
							first = start
						}
						if last.Before(start) {
							last = start
						}
					}
				}
			}
		}
	}
	if !hasCal {
		return
	}
	end := last.AddDays(42)
	ahead := c.today().AddDays(calendarAheadDays)
	if end.Before(ahead) {
		end = ahead
	}
	startStr := look.LocalMidnight(first).Format(time.RFC3339)
	endStr := look.LocalMidnight(end).Format(time.RFC3339)
	if c.Extras.hasWin && c.Extras.winStart == startStr && c.Extras.winEnd == endStr {
		return
	}
	c.Extras.hasWin = true
	c.Extras.winStart = startStr
	c.Extras.winEnd = endStr
	c.send(ha.Command{
		Kind:  ha.CommandCalendarWindow,
		Start: startStr,
		End:   endStr,
	})
}

func (c *Controller) extrasLayoutChanged() {
	c.Extras.hasWin = false
	c.Extras.winStart = ""
	c.Extras.winEnd = ""
	clear(c.Extras.shown)
	clear(c.Extras.ticked)
	c.Extras.hasToday = true
	c.Extras.today = c.today()
	c.askCalendarWindow()
	c.updateMediaProgress()
}

func (c *Controller) expireTicks() {
	cut := c.nowSec() - todoTickSeconds
	var lists []string
	for key, at := range c.Extras.ticked {
		if at <= cut {
			delete(c.Extras.ticked, key)
			lists = append(lists, key.entityID)
		}
	}
	if len(lists) > 0 {
		c.refreshEntities(lists)
	}
}

func (c *Controller) updateMediaProgress() {
	now := c.localNow()
	nowSec := float64(now.UnixMilli()) / 1000.0
	anyPlaying := false
	for _, id := range c.mediaOnCurrentPage() {
		if look.Playback(c.entityInfo(id), nowSec).Playing {
			anyPlaying = true
			break
		}
	}
	c.sched.SetMediaProgress(anyPlaying, now)
}

func (c *Controller) mediaOnCurrentPage() []string {
	if c.Layout == nil || c.currentPage < 0 || c.currentPage >= len(c.Layout.Pages) {
		return nil
	}
	var ids []string
	for _, sec := range c.Layout.Pages[c.currentPage].Sections {
		for _, card := range sec.Cards {
			if card.Kind == dashboard.CardMedia && card.Media != nil {
				ids = append(ids, card.Media.EntityID)
			}
		}
	}
	return ids
}
