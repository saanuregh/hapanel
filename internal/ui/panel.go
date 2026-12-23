package ui

import (
	"fmt"
	"math"
	"runtime"
	"runtime/debug"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/look"
	"github.com/saanuregh/hapanel/internal/view"
)

const (
	defaultLogicalW = 432
	defaultLogicalH = 898
)

// Mailbox delivers thread-safe UI closures from background goroutines to the
// UI thread, waking either the live MyGo window or a headless RunLoop.
type Mailbox struct {
	mu     sync.Mutex
	fns    []func()
	wake   func()
	notify chan struct{}
	closed bool
}

// NewMailbox creates a pure-Go channel-backed mailbox.
func NewMailbox() (*Mailbox, error) {
	return &Mailbox{notify: make(chan struct{}, 1)}, nil
}

// Post queues fn to run on the UI thread and wakes the active UI loop.
func (m *Mailbox) Post(fn func()) {
	if m == nil || fn == nil {
		return
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.fns = append(m.fns, fn)
	wake := m.wake
	notify := m.notify
	m.mu.Unlock()

	if wake != nil {
		wake()
		return
	}
	select {
	case notify <- struct{}{}:
	default:
	}
}

// Drain executes all queued closures on the caller's (UI) thread.
func (m *Mailbox) Drain() {
	if m == nil {
		return
	}
	m.mu.Lock()
	if len(m.fns) == 0 {
		m.mu.Unlock()
		return
	}
	batch := m.fns
	m.fns = nil
	m.mu.Unlock()
	for _, fn := range batch {
		fn()
	}
}

// Close stops accepting new closures.
func (m *Mailbox) Close() error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	m.closed = true
	m.wake = nil
	m.mu.Unlock()
	return nil
}

// Panel owns the MyGo native UI state and implements view.Renderer and HeadlessStepper.
type Panel struct {
	width        int
	height       int
	logicalW     int
	logicalH     int
	scale        float32
	mailbox      *Mailbox
	onBrightness func(bool)
	closed       bool

	// Live window / controller integration.
	win  *mygo.Window
	ctrl *view.Controller

	// Headless test & screenshot runner.
	headless   bool
	tester     *ui.Tester
	virtualMS  int64
	epoch      time.Time
	pointerOn  bool
	pointerX   float32
	pointerY   float32
	lastFrameN uint64

	// Queued events (drained by PollEvents in headless mode or dispatched to ctrl in live mode).
	events []view.Event

	// Render state pushed via view.Renderer.
	status          string
	message         string
	backdrop        view.BackdropView
	clockH          int
	clockM          int
	clockS          int
	statsEnabled    bool
	statsShown      bool
	statsTiles      []view.StatTileView
	pages           []pageSlot
	currentPage     int
	lively          bool
	resting         bool
	audioEnabled    bool
	audioVolume     int
	audioNightMuted bool
	sheet           sheetUIState
	volHUD          volumeHUDState
	volSlider       volumeSliderState

	// Pager scroll & snap state.
	pagerScroll      ui.ScrollState
	pagerLastX       float32
	pagerLastSpeed   float32
	pagerMovedAt     time.Time
	pagerMovedAnimAt time.Time
	pagerDragging    bool
	pagerSnap        pagerSnapState
	statsScroll      ui.ScrollState

	// Motion & caches.
	motionT        float32
	lastMotionTick time.Time
	activeSpinners int
	radial         radialCache
	artCache       map[uint64]artBitmapEntry
}

var _ view.Renderer = (*Panel)(nil)

// New creates a Panel with the given physical pixel dimensions and logical scale factor.
func New(width, height int, scale float32, onBrightness func(bool)) (*Panel, error) {
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("invalid panel size %dx%d", width, height)
	}
	if scale <= 0 {
		scale = 1
	}
	mb, err := NewMailbox()
	if err != nil {
		return nil, err
	}
	lw := max(1, int(math.Round(float64(width)/float64(scale))))
	lh := max(1, int(math.Round(float64(height)/float64(scale))))

	return &Panel{
		width:        width,
		height:       height,
		logicalW:     lw,
		logicalH:     lh,
		scale:        scale,
		mailbox:      mb,
		onBrightness: onBrightness,
		epoch:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		backdrop: view.BackdropView{
			Top:    0x111a3a,
			Middle: 0x0b1128,
			Glow:   0x3b3f8a,
		},
		statsEnabled: true,
		lively:       true,
	}, nil
}

// Size returns the panel width and height in physical pixels.
func (p *Panel) Size() (int, int) { return p.width, p.height }

// Mailbox returns the panel's thread-safe UI-thread wake mailbox.
func (p *Panel) Mailbox() *Mailbox { return p.mailbox }

// Close marks the panel closed and releases mailbox callbacks.
func (p *Panel) Close() {
	if p == nil || p.closed {
		return
	}
	p.closed = true
	_ = p.mailbox.Close()
}

func (p *Panel) invalidate() {
	if p.win != nil {
		p.win.Invalidate()
	}
}

func (p *Panel) emit(ev view.Event) {
	p.events = append(p.events, ev)
}

// PollEvents drains all queued UI events.
func (p *Panel) PollEvents() []view.Event {
	if len(p.events) == 0 {
		return nil
	}
	out := make([]view.Event, len(p.events))
	copy(out, p.events)
	p.events = p.events[:0]
	return out
}

func (p *Panel) totalPages() int {
	n := len(p.pages)
	if p.statsEnabled {
		n++
	}
	return n
}

func (p *Panel) setStatsShown(shown bool) {
	if p.statsShown == shown {
		return
	}
	p.statsShown = shown
	p.emit(view.Event{Kind: view.EventStatsShownChanged, Shown: shown})
}

func (p *Panel) snapPagerImmediate(page int) {
	x := float32(page) * float32(p.logicalW)
	p.pagerScroll.X = x
	p.pagerLastX = x
	p.pagerLastSpeed = 0
	p.pagerDragging = false
	p.pagerSnap.active = false
}

func (p *Panel) SetStatus(status, message string) {
	p.status = status
	p.message = message
	p.invalidate()
}

func (p *Panel) SetBackdrop(b view.BackdropView) {
	p.backdrop = b
	p.invalidate()
}

func (p *Panel) SetClock(hour, minute, second int) {
	p.clockH, p.clockM, p.clockS = hour, minute, second
	p.invalidate()
}

func (p *Panel) SetStatsEnabled(enabled bool) {
	if p.statsEnabled == enabled {
		return
	}
	p.statsEnabled = enabled
	p.KeepPage(p.totalPages())
	p.invalidate()
}

func (p *Panel) SetStats(tiles []view.StatTileView) {
	p.statsTiles = append(p.statsTiles[:0], tiles...)
	p.invalidate()
}

func (p *Panel) SetLayout(pages []view.PageView) {
	p.pages = make([]pageSlot, len(pages))
	for i, pg := range pages {
		p.pages[i] = pageSlot{
			page:  pg,
			built: len(pg.Sections) > 0,
		}
	}
	p.KeepPage(p.totalPages())
	p.invalidate()
}

func (p *Panel) UpdatePage(page int, pv view.PageView) {
	if page < 0 || page >= len(p.pages) {
		return
	}
	p.pages[page].page = pv
	p.pages[page].built = true
	p.invalidate()
}

func (p *Panel) SetPageMoving(page int, moving bool) {
	if page < 0 || page >= len(p.pages) {
		return
	}
	p.pages[page].page.Moving = moving
	p.invalidate()
}

func (p *Panel) EvictPage(page int) {
	if page < 0 || page >= len(p.pages) {
		return
	}
	p.pages[page].page.Sections = nil
	p.pages[page].built = false
	p.invalidate()
}

func (p *Panel) ShowPage(page int) {
	total := p.totalPages()
	if total <= 0 {
		p.currentPage = 0
		p.snapPagerImmediate(0)
		p.invalidate()
		return
	}
	if page < 0 {
		page = 0
	}
	if page >= total {
		page = total - 1
	}
	p.currentPage = page
	p.snapPagerImmediate(page)
	p.setStatsShown(p.statsEnabled && page == len(p.pages))
	p.invalidate()
}

func (p *Panel) KeepPage(count int) {
	total := count
	if total <= 0 {
		total = p.totalPages()
	}
	if total <= 0 {
		p.currentPage = 0
	} else if p.currentPage >= total {
		p.currentPage = total - 1
	}
	p.snapPagerImmediate(p.currentPage)
	p.setStatsShown(p.statsEnabled && p.currentPage == len(p.pages))
	p.invalidate()
}

func (p *Panel) SetSheet(open bool, s view.SheetView) {
	p.updateSheetState(open, s)
	p.invalidate()
}

func (p *Panel) SetMotion(lively, resting bool) {
	wasResting := p.resting
	p.lively = lively
	p.resting = resting
	p.invalidate()
	if resting && !wasResting {
		go func() {
			runtime.GC()
			debug.FreeOSMemory()
		}()
	}
}

func (p *Panel) SetBrightness(bright bool) {
	if p.onBrightness != nil {
		p.onBrightness(bright)
	}
}

func (p *Panel) SetAudioVolume(enabled bool, volume uint8, nightMuted bool) {
	p.audioEnabled = enabled
	p.audioNightMuted = nightMuted
	vol := clampVolume(int(volume))
	if !enabled {
		p.volSlider.dragging = false
		p.volSlider.pressInIcon = false
	}
	p.audioVolume = vol
	p.invalidate()
}

func (p *Panel) SetVolumeHUD(visible bool, volume uint8, nightMuted bool) {
	p.updateVolumeHUD(visible, volume, nightMuted)
	p.invalidate()
}

func (p *Panel) motionShouldRun() bool {
	if p.resting || p.statsShown {
		return false
	}
	if p.sheet.open && p.sheet.data.Kind == look.SheetWeather {
		return true
	}
	return p.currentPage >= 0 && p.currentPage < len(p.pages) && p.pages[p.currentPage].page.Moving
}

func (p *Panel) currentMotionT(now time.Time) float32 {
	if p.headless {
		return p.motionT
	}
	if !p.motionShouldRun() {
		p.lastMotionTick = time.Time{}
		return p.motionT
	}
	if !p.lastMotionTick.IsZero() {
		dt := now.Sub(p.lastMotionTick).Seconds()
		if dt > 0 && dt < 1.0 {
			p.motionT += float32(dt)
		}
	}
	p.lastMotionTick = now
	return p.motionT
}

func (p *Panel) scheduleMotionPainter(pt *ui.Painter) {
	if p.headless || !p.motionShouldRun() {
		return
	}
	if p.lively {
		pt.After(33 * time.Millisecond)
	} else {
		pt.After(200 * time.Millisecond)
	}
}

func (p *Panel) virtualNow() time.Time {
	return p.epoch.Add(time.Duration(p.virtualMS) * time.Millisecond)
}

func (p *Panel) animNow() time.Time {
	if p.headless {
		return p.virtualNow()
	}
	return time.Now()
}

// View builds the full wall-panel interface for MyGo's native UI engine.
func (p *Panel) View(c *ui.Context) {
	applyDarkTheme(c)
	p.activeSpinners = 0

	// Live mode: drain mailbox closures and run controller ticks on the main thread.
	if p.ctrl != nil {
		p.mailbox.Drain()
		now := c.Now()
		p.ctrl.Tick(now)
	}

	winW, winH := c.Size()
	if winW <= 0 {
		winW = float32(p.logicalW)
	}
	if winH <= 0 {
		winH = float32(p.logicalH)
	}
	if int(math.Round(float64(winW))) != p.logicalW && winW > 0 {
		p.logicalW = int(math.Round(float64(winW)))
		p.logicalH = int(math.Round(float64(winH)))
	}

	// Hardware volume keys work on both DRM and desktop.
	if c.Shortcut(0, ui.KeyVolumeUp) {
		p.emit(view.Event{Kind: view.EventVolumeStep, Index: 1})
	}
	if c.Shortcut(0, ui.KeyVolumeDown) {
		p.emit(view.Event{Kind: view.EventVolumeStep, Index: -1})
	}
	if c.Shortcut(0, ui.KeyMute) {
		p.emit(view.Event{Kind: view.EventVolumeToggleMute})
	}
	// Keyboard left/right arrows for desktop convenience when no sheet is open.
	if !p.sheet.open && p.totalPages() > 1 {
		if c.Shortcut(0, ui.KeyLeft) && p.currentPage > 0 {
			p.ShowPage(p.currentPage - 1)
			p.emit(view.Event{Kind: view.EventPageChanged, Page: p.currentPage})
		}
		if c.Shortcut(0, ui.KeyRight) && p.currentPage+1 < p.totalPages() {
			p.ShowPage(p.currentPage + 1)
			p.emit(view.Event{Kind: view.EventPageChanged, Page: p.currentPage})
		}
	}

	root := ui.Box(c.Key("root")).Fill().Background(colBackground).Clip()
	if root.Pressed() {
		p.emit(view.Event{Kind: view.EventTouched})
	}

	bd := p.backdrop
	root.Draw(func(pt *ui.Painter, r ui.Rect) {
		paintBackdrop(pt, r, bd, &p.radial)
	})

	pagerH := max(float32(40), winH-stripLogical)
	root.Children(func() {
		p.buildPager(c, winW, pagerH)
		p.buildTopStrip(c, winW)
		p.buildStatusPill(c, winW)
		p.buildFallbackMessage(c, winW)
	})

	// Sheet overlay first, then Volume HUD overlay above it so HUD is never buried.
	p.buildSheetOverlay(c, winW, winH)
	p.buildVolumeHUDOverlay(c, winW)

	// In live mode, dispatch any events raised during this build pass and schedule next tick.
	if p.ctrl != nil {
		if len(p.events) > 0 {
			for _, ev := range p.PollEvents() {
				p.ctrl.HandleEvent(ev)
			}
			c.Invalidate()
		}
		if d := p.ctrl.NextTimeout(c.Now()); d > 0 {
			c.After(d)
		}
	}
}

func (p *Panel) buildTopStrip(c *ui.Context, winW float32) {
	title := ""
	if p.currentPage >= 0 && p.currentPage < len(p.pages) {
		title = p.pages[p.currentPage].page.Title
	} else if p.statsEnabled && p.currentPage == len(p.pages) {
		title = "Stats"
	}

	labelText(c, title, 16, 600, colMuted).
		Absolute().Left(marginLogical + 6).Top(8).Width(winW * 0.35).SingleLine().PassThrough()

	total := p.totalPages()
	if total <= 0 {
		return
	}
	ui.Row(c).Absolute().Right(marginLogical + 6).Top(0).Height(stripLogical).
		AlignItems(ui.Center).Gap(8).PassThrough().Children(func() {
		for i := range total {
			active := i == p.currentPage
			targetW := float32(8)
			col := colDot
			if active {
				targetW = 24
				col = colBright
			}
			dot := ui.Box(c.Key(fmt.Sprintf("dot-%d", i))).Height(8).Radius(4).Background(col).PassThrough()
			w := targetW
			if !p.headless {
				w = dot.Animate("w", targetW, 160*time.Millisecond)
			}
			dot.Width(w)
		}
	})
}

func (p *Panel) buildStatusPill(c *ui.Context, winW float32) {
	if p.status == "" {
		return
	}
	ui.Row(c).Absolute().Left(0).Top(stripLogical + 4).Width(winW).
		Justify(ui.Center).PassThrough().Children(func() {
		ui.Row(c).Height(30).Radius(15).Padding(0, 12).Gap(6).
			Background(colWarnSurface).Border(1, rgbAlpha(rgbWarn, 102)).
			AlignItems(ui.Center).PassThrough().Children(func() {
			iconText(c, mdiAlert, 15, colWarn)
			labelText(c, p.status, 13.5, 600, colWarn).SingleLine()
		})
	})
}

func (p *Panel) buildFallbackMessage(c *ui.Context, winW float32) {
	if len(p.pages) != 0 || p.message == "" {
		return
	}
	boxW := max(float32(40), winW-2*marginLogical)
	styleCard(ui.Box(c).Absolute().Left(marginLogical).Top(stripLogical + 42).Width(boxW).Padding(14)).
		Children(func() {
			labelText(c, p.message, 16, 500, colMuted).Width(max(float32(20), boxW-28))
		})
}
