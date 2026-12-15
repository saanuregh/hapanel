package view

import (
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/saanuregh/hapanel/internal/dashboard"
	"github.com/saanuregh/hapanel/internal/feedback"
	"github.com/saanuregh/hapanel/internal/ha"
	"github.com/saanuregh/hapanel/internal/look"
	"github.com/saanuregh/hapanel/internal/sys"
)

// sheetHours is the minimum history window kept beyond any trend graph: sheets show 24h.
const sheetHours uint32 = 24

var segmentColors = [6]look.RGB{0xa594ff, 0x36c2d8, 0xf5b14a, 0xff6b8b, 0x4cd68a, 0xc27cff}

func segmentColor(index int) look.RGB {
	return segmentColors[index%len(segmentColors)]
}

type pageState struct {
	snapshot PageView
	built    bool
	stale    bool
	moving   bool
}

// Option configures a Controller.
type Option func(*Controller)

// WithClock overrides the clock used by the controller and scheduler.
func WithClock(fn func() time.Time) Option {
	return func(c *Controller) {
		if fn != nil {
			c.Clock = fn
		}
	}
}

// WithStats configures the host stats page enablement, proc/sys root, and battery dir.
func WithStats(enabled bool, root, batteryDir string) Option {
	return func(c *Controller) {
		c.statsEnabled = enabled
		if root != "" {
			c.statsRoot = root
		}
		c.batteryDir = batteryDir
	}
}

// WithWatchdog configures the systemd watchdog interval and notification callback.
func WithWatchdog(interval time.Duration, notify func()) Option {
	return func(c *Controller) {
		c.watchdogInterval = interval
		if notify != nil {
			c.onWatchdog = notify
		}
	}
}

// WithFeedback configures the optional haptic/audio feedback player.
func WithFeedback(p feedback.Player) Option {
	return func(c *Controller) {
		c.feedback = p
	}
}

// Controller owns all live UI state, builds snapshots, diffs pages, routes user
// events to HA commands, and drives the single-threaded Scheduler.
type Controller struct {
	renderer Renderer
	cmds     chan<- ha.Command

	Clock func() time.Time
	sched *Scheduler

	Layout           *dashboard.Layout
	Entities         map[string]ha.EntityState
	History          map[string][]ha.Point
	Forecasts        map[look.ForecastKey][]look.ForecastEntry
	Extras           extrasState
	OpenSheet        *openSheet
	LayoutGeneration uint64

	actions      map[actionKey]*trackedAction
	nextActionID uint64

	pages        []pageState
	currentPage  int
	statsEnabled bool
	statsShown   bool
	statsRoot    string
	batteryDir   string
	statsSampler sys.Sampler
	lastStats    []StatTileView

	status      string
	message     string
	lastSky     BackdropView
	hasBackdrop bool

	lively  bool
	resting bool
	night   bool
	bright  bool

	watchdogInterval time.Duration
	onWatchdog       func()
	feedback         feedback.Player
	volume           volumeState
}

// NewController creates a view controller wired to renderer and cmds.
func NewController(renderer Renderer, cmds chan<- ha.Command, opts ...Option) *Controller {
	c := &Controller{
		renderer:     renderer,
		cmds:         cmds,
		Clock:        time.Now,
		Entities:     make(map[string]ha.EntityState),
		History:      make(map[string][]ha.Point),
		Forecasts:    make(map[look.ForecastKey][]look.ForecastEntry),
		Extras:       newExtrasState(),
		actions:      make(map[actionKey]*trackedAction),
		statsEnabled: true,
		statsRoot:    "/",
		lively:       true,
		resting:      false,
		bright:       true,
		onWatchdog:   func() { sys.Notify("WATCHDOG=1") },
	}
	for _, opt := range opts {
		opt(c)
	}
	now := c.localNow()
	c.night = look.IsNight(nil, now.Hour())
	if c.feedback != nil {
		c.feedback.SetNight(c.night)
	}
	c.initAudioVolume()
	c.sched = NewScheduler(now)
	if c.watchdogInterval > 0 {
		c.sched.SetWatchdog(c.watchdogInterval, now)
	}
	c.renderer.SetStatsEnabled(c.statsEnabled)
	c.renderer.SetClock(now.Hour(), now.Minute(), now.Second())
	c.renderer.SetMotion(c.lively, c.resting)
	return c
}

// SetClock replaces the clock function used for rendering and scheduling.
func (c *Controller) SetClock(fn func() time.Time) {
	if fn != nil {
		c.Clock = fn
	}
}

// SetStatsEnabled enables or disables the host stats page.
func (c *Controller) SetStatsEnabled(enabled bool) {
	if c.statsEnabled == enabled {
		return
	}
	c.statsEnabled = enabled
	c.renderer.SetStatsEnabled(enabled)
	c.keepPage()
	c.syncStatsShown()
}

// NextTimeout returns the duration until the next scheduled deadline from now.
func (c *Controller) NextTimeout(now time.Time) time.Duration {
	return c.sched.NextTimeout(now)
}

// CurrentPage returns the currently active page index.
func (c *Controller) CurrentPage() int {
	return c.currentPage
}

// PageCount returns the total number of pages (HA views + stats page if enabled).
func (c *Controller) PageCount() int {
	count := c.haPageCount()
	if c.statsEnabled {
		count++
	}
	return count
}

// StatsShown reports whether the host stats page is currently active.
func (c *Controller) StatsShown() bool {
	return c.statsShown
}

func (c *Controller) haPageCount() int {
	if c.Layout == nil {
		return 0
	}
	return len(c.Layout.Pages)
}

func (c *Controller) localNow() time.Time {
	return c.Clock().Local()
}

func (c *Controller) today() look.Date {
	return look.DateOf(c.localNow())
}

func (c *Controller) nowSec() float64 {
	return float64(c.localNow().UnixMilli()) / 1000.0
}

func (c *Controller) entityInfo(entityID string) *look.EntityInfo {
	st, ok := c.Entities[entityID]
	if !ok {
		return nil
	}
	return &look.EntityInfo{
		State:       st.State,
		Attrs:       st.Attributes,
		LastChanged: st.LastChanged,
	}
}

func (c *Controller) send(cmd ha.Command) bool {
	if c.cmds == nil {
		return false
	}
	select {
	case c.cmds <- cmd:
		return true
	default:
		fmt.Fprintf(os.Stderr, "hapanel: dropped a command, the client is busy or gone: %v\n", cmd.Kind)
		return false
	}
}

// Apply processes one Home Assistant client update and refreshes affected views.
func (c *Controller) Apply(u ha.Update) {
	switch u.Kind {
	case ha.UpdateConnection:
		c.status = statusText(u.Connection)
		c.renderer.SetStatus(c.status, c.message)
		if u.Connection.Kind != ha.ConnectionConnected {
			c.failAllActiveActions("Offline", c.localNow())
		}
	case ha.UpdateLayout:
		c.LayoutGeneration++
		c.applyLayout(u.Layout, u.LayoutErr)
	case ha.UpdateStates:
		now := c.nowSec()
		touched := make([]string, 0, len(u.States))
		for _, ch := range u.States {
			if ch.State != nil {
				if pts, ok := c.History[ch.EntityID]; ok {
					t := ch.State.LastChanged
					if t <= 0 {
						t = now
					}
					if len(pts) == 0 || pts[len(pts)-1].State != ch.State.State {
						c.History[ch.EntityID] = append(pts, ha.Point{Time: t, State: ch.State.State})
					}
				}
				c.Entities[ch.EntityID] = ch.State.Clone()
			} else {
				delete(c.Entities, ch.EntityID)
			}
			touched = append(touched, ch.EntityID)
		}
		confirmedBusy := false
		for _, eid := range touched {
			if c.noteEntityUpdated(eid) {
				confirmedBusy = true
			}
		}
		if confirmedBusy {
			c.play(feedback.CueConfirm)
		}
		c.refreshEntities(touched)
		c.updateMediaProgress()
	case ha.UpdateHistory:
		ids := make([]string, 0, len(u.History))
		for _, h := range u.History {
			ids = append(ids, h.EntityID)
			old, hadOld := c.History[h.EntityID]
			switch {
			case hadOld && len(h.Points) > 0:
				first := h.Points[0].Time
				merged := make([]ha.Point, 0, len(old)+len(h.Points))
				for _, p := range old {
					if p.Time < first {
						merged = append(merged, p)
					}
				}
				merged = append(merged, h.Points...)
				c.History[h.EntityID] = merged
			case hadOld && len(h.Points) == 0:
				c.History[h.EntityID] = old
			default:
				c.History[h.EntityID] = slices.Clone(h.Points)
			}
		}
		c.trimHistory()
		if c.OpenSheet != nil && c.OpenSheet.target.kind == targetEntity {
			if slices.Contains(ids, c.OpenSheet.target.entityID) {
				c.OpenSheet.hasHistory = true
			}
		}
		c.refreshEntities(ids)
	case ha.UpdateForecast:
		c.applyForecast(u.EntityID, u.ForecastKind, u.Forecast)
	case ha.UpdateCalendarEvents:
		c.applyCalendarEvents(u.EntityID, u.Events)
	case ha.UpdateTodoItems:
		c.applyTodoItems(u.EntityID, u.Items)
	case ha.UpdateArt:
		c.applyAlbumArt(u.EntityID, u.ArtURL, u.ArtBytes)
	case ha.UpdateActionResult:
		c.completeActionResult(u, c.localNow())
	}
	c.showSky()
}

func (c *Controller) applyForecast(entityID string, fallbackKind dashboard.ForecastKind, raw map[string]any) {
	kind, entries, ok := look.ParseForecast(raw)
	if !ok && raw != nil {
		if _, hasType := raw["type"]; !hasType {
			withType := make(map[string]any, len(raw)+1)
			for k, v := range raw {
				withType[k] = v
			}
			withType["type"] = fallbackKind.Name()
			kind, entries, ok = look.ParseForecast(withType)
		}
	}
	if !ok {
		return
	}
	c.Forecasts[look.ForecastKey{EntityID: entityID, Kind: kind}] = entries
	c.refreshEntities([]string{entityID})
}

// ShowPage navigates to page (clamped to valid bounds), counts as a touch,
// and catches up neighbor pages while evicting far pages.
func (c *Controller) ShowPage(page int) {
	clamped := c.clampPage(page)
	c.touched(c.localNow())
	c.renderer.ShowPage(clamped)
	c.setCurrentPage(clamped)
}

func (c *Controller) keepPage() {
	c.clampCurrentPage()
	c.renderer.KeepPage(c.PageCount())
}

func (c *Controller) clampCurrentPage() {
	c.currentPage = c.clampPage(c.currentPage)
}

func (c *Controller) clampPage(page int) int {
	count := c.PageCount()
	if count <= 0 || page < 0 {
		return 0
	}
	if page >= count {
		return count - 1
	}
	return page
}

func (c *Controller) setCurrentPage(page int) {
	if page == c.currentPage {
		return
	}
	c.currentPage = page
	c.onPageChanged(page)
}

// HandleEvent processes one user or lifecycle event from the renderer.
func (c *Controller) HandleEvent(ev Event) {
	now := c.localNow()
	switch ev.Kind {
	case EventTap:
		c.touched(now)
		c.tapped(ev.Page, ev.Section, ev.Card)
	case EventHold:
		c.touched(now)
		if c.held(ev.Page, ev.Section, ev.Card) {
			c.play(feedback.CueHold)
		}
	case EventHoldEntity:
		c.touched(now)
		c.openEntity(ev.Name, "")
		c.play(feedback.CueTap)
	case EventCardAction:
		c.touched(now)
		c.cardAction(ev.Page, ev.Section, ev.Card, ev.Name, ev.Value)
	case EventPageChanged:
		c.touched(now)
		clamped := c.clampPage(ev.Page)
		changed := clamped != c.currentPage
		c.setCurrentPage(clamped)
		if changed {
			c.play(feedback.CueTick)
		}
	case EventSheetClosed:
		c.touched(now)
		wasOpen := c.OpenSheet != nil
		c.OpenSheet = nil
		c.renderer.SetSheet(false, SheetView{})
		if wasOpen {
			c.play(feedback.CueTick)
		}
	case EventSheetToggle:
		c.touched(now)
		c.sheetToggle()
	case EventSheetLevel:
		c.touched(now)
		c.sheetLevel(ev.Level)
	case EventSheetPreset:
		c.touched(now)
		c.sheetPreset(ev.Index)
	case EventSheetSwatch:
		c.touched(now)
		c.sheetSwatch(ev.Index)
	case EventStatsShownChanged:
		c.setStatsShown(ev.Shown)
	case EventTouched:
		c.touched(now)
	case EventVolumeSet, EventVolumeStep, EventVolumeToggleMute:
		c.handleVolumeEvent(ev, now)
	}
}

// Tick evaluates all scheduled timers at now and performs any due work.
func (c *Controller) Tick(now time.Time) {
	due := c.sched.Due(now)
	if due.Clock {
		t := c.localNow()
		c.renderer.SetClock(t.Hour(), t.Minute(), t.Second())
	}
	if due.MediaProgress {
		ids := c.mediaOnCurrentPage()
		if len(ids) > 0 {
			c.refreshEntities(ids)
		}
	}
	if due.Refresh {
		c.refreshAll()
	}
	if due.Stats && c.statsShown {
		c.sampleStats()
	}
	if due.Idle {
		c.setMotion(false, c.resting)
		c.updateBrightness()
		if c.currentPage != 0 {
			c.renderer.ShowPage(0)
			c.setCurrentPage(0)
		}
		if c.OpenSheet != nil {
			c.OpenSheet = nil
			c.renderer.SetSheet(false, SheetView{})
		}
	}
	if due.Rest {
		c.setMotion(c.lively, true)
	}
	if due.Watchdog && c.onWatchdog != nil {
		c.onWatchdog()
	}
	if due.Actions {
		c.tickActions(now)
	}
	if due.VolumeHUD {
		c.hideVolumeHUD()
	}
}

func (c *Controller) touched(now time.Time) {
	c.sched.Touched(now)
	c.setMotion(true, false)
	c.updateBrightness()
}

func (c *Controller) setMotion(lively, resting bool) {
	if c.lively == lively && c.resting == resting {
		return
	}
	c.lively = lively
	c.resting = resting
	c.renderer.SetMotion(lively, resting)
}

func (c *Controller) play(cue feedback.Cue) {
	if c.feedback != nil {
		c.feedback.Play(cue)
	}
}

func (c *Controller) setNight(night bool) {
	c.night = night
	c.updateBrightness()
	if c.feedback != nil {
		c.feedback.SetNight(night)
	}
	c.syncAudioNight()
}

func (c *Controller) updateBrightness() {
	bright := !c.night || c.lively
	if bright == c.bright {
		return
	}
	c.bright = bright
	c.renderer.SetBrightness(bright)
}

func (c *Controller) section(page, section int) *dashboard.Section {
	if c.Layout == nil || page < 0 || page >= len(c.Layout.Pages) {
		return nil
	}
	p := &c.Layout.Pages[page]
	if section < 0 || section >= len(p.Sections) {
		return nil
	}
	return &p.Sections[section]
}

func (c *Controller) cardAt(page, section, card int) *dashboard.Card {
	sec := c.section(page, section)
	if sec == nil || card < 0 || card >= len(sec.Cards) {
		return nil
	}
	return &sec.Cards[card]
}

func (c *Controller) tapped(page, section, card int) {
	found := c.cardAt(page, section, card)
	if found == nil {
		return
	}
	if found.Kind == dashboard.CardTile && found.Tile != nil {
		c.tapTile(page, section, card, found.Tile)
		return
	}
	if c.held(page, section, card) {
		c.play(feedback.CueTap)
	}
}

func (c *Controller) held(page, section, card int) bool {
	found := c.cardAt(page, section, card)
	if found == nil {
		return false
	}
	switch found.Kind {
	case dashboard.CardTile:
		if found.Tile != nil {
			name := c.shownName(page, section, card)
			c.openEntity(found.Tile.EntityID, name)
			return true
		}
	case dashboard.CardWeather:
		if found.Weather == nil {
			return false
		}
		c.OpenSheet = &openSheet{
			target: sheetTarget{
				kind:    targetWeather,
				page:    page,
				section: section,
				card:    card,
			},
			hasHistory: true,
		}
		c.showSheet()
		return true
	}
	return false
}

func statusText(state ha.ConnectionState) string {
	switch state.Kind {
	case ha.ConnectionConnecting:
		return "Connecting…"
	case ha.ConnectionConnected:
		return ""
	case ha.ConnectionAuthFailed:
		return "Token refused"
	case ha.ConnectionRetrying:
		return fmt.Sprintf("Offline · retrying in %d s", state.Seconds)
	default:
		return ""
	}
}
