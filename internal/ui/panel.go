package ui

import (
	"fmt"
	"math"
	"reflect"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/look"
	"github.com/saanuregh/hapanel/internal/view"
)

const (
	defaultLogicalW = 432
	defaultLogicalH = 898
)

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
	win             *mygo.Window
	ctrl            *view.Controller
	uiCtx           *ui.Context
	cancelCtrlTimer func()

	// Headless test & screenshot runner.
	headless  bool
	tester    *ui.Tester
	virtualMS int64
	epoch     time.Time
	pointerOn bool
	pointerX  float32
	pointerY  float32

	// Queued events (drained by PollEvents in headless mode).
	events []view.Event

	// Reactive version signals driving targeted MyGo 1.0 updates.
	backdropVer    ui.Signal[uint64]
	statusVer      ui.Signal[uint64]
	clockVer       ui.Signal[uint64]
	layoutVer      ui.Signal[uint64]
	statsVer       ui.Signal[uint64]
	audioVer       ui.Signal[uint64]
	pageIdxSig     ui.Signal[int]
	sheetOpenVer   ui.Signal[uint64]
	sheetVer       ui.Signal[uint64]
	sheetSliderVer ui.Signal[uint64]
	volSliderVer   ui.Signal[uint64]
	hudOpenVer     ui.Signal[uint64]
	hudVer         ui.Signal[uint64]
	motionVer      ui.Signal[uint64]
	spinnerVer     ui.Signal[uint64]

	// Render state pushed via view.Renderer.
	layoutLoaded    bool
	status          string
	message         string
	backdrop        view.BackdropView
	clockH          int
	clockM          int
	clockS          int
	statsEnabled    bool
	statsShown      bool
	statsTiles      []view.StatTileView
	pages           []*pageSlot
	currentPage     int
	lively          bool
	resting         bool
	audioEnabled    bool
	audioVolume     int
	audioNightMuted bool
	sheet           sheetUIState
	volHUD          volumeHUDState
	volSlider       volumeSliderState

	// Pager scroll state.
	pagerScroll       *ui.ScrollState
	pagerDragActive   bool
	pagerDragStartX   float32
	pagerDragMaxDelta float32
	pagerSnappingBack bool
	statsScroll       *ui.ScrollState

	// Motion & caches.
	motionT        float32
	lastMotionTick time.Time
	activeSpinners int
	radial         radialCache
	artCache       map[uint64]artBitmapEntry
}

var _ view.Renderer = (*Panel)(nil)

func bump(sig *ui.Signal[uint64]) {
	sig.Update(func(v uint64) uint64 { return v + 1 })
}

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
		pagerScroll:  ui.NewScrollState(),
		statsScroll:  ui.NewScrollState(),
		sheet: sheetUIState{
			scroll: ui.NewScrollState(),
		},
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
	if p.cancelCtrlTimer != nil {
		p.cancelCtrlTimer()
		p.cancelCtrlTimer = nil
	}
	_ = p.mailbox.Close()
}

func (p *Panel) scheduleCtrlTick() {
	if p.ctrl == nil || p.uiCtx == nil {
		return
	}
	if p.cancelCtrlTimer != nil {
		p.cancelCtrlTimer()
		p.cancelCtrlTimer = nil
	}
	// Scheduler.NextTimeout returns -1 when no timers are armed and 0 when a
	// deadline is already due; drain due ticks instead of dropping the timer.
	var d time.Duration
	for range 4 {
		now := p.uiCtx.Now()
		d = p.ctrl.NextTimeout(now)
		if d != 0 {
			break
		}
		p.ctrl.Tick(now)
	}
	if d < 0 {
		return
	}
	if d == 0 {
		d = time.Millisecond
	}
	p.cancelCtrlTimer = p.uiCtx.After(d, func() {
		p.cancelCtrlTimer = nil
		if p.ctrl == nil || p.uiCtx == nil {
			return
		}
		p.ctrl.Tick(p.uiCtx.Now())
		p.scheduleCtrlTick()
	})
}

func (p *Panel) emit(ev view.Event) {
	if p.ctrl != nil {
		p.ctrl.HandleEvent(ev)
		p.scheduleCtrlTick()
		return
	}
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
	if !p.layoutLoaded {
		return 0
	}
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
	p.pagerDragActive = false
	p.pagerDragMaxDelta = 0
	p.pagerSnappingBack = false
	x := float32(page) * float32(p.logicalW)
	p.pagerScroll.ScrollTo(x, 0)
}

func (p *Panel) SetStatus(status, message string) {
	p.status = status
	p.message = message
	bump(&p.statusVer)
	if p.volHUD.shown {
		bump(&p.hudVer)
	}
}

func (p *Panel) SetBackdrop(b view.BackdropView) {
	p.backdrop = b
	bump(&p.backdropVer)
}

func (p *Panel) SetClock(hour, minute, second int) {
	if p.clockH == hour && p.clockM == minute && p.clockS == second {
		return
	}
	p.clockH, p.clockM, p.clockS = hour, minute, second
	bump(&p.clockVer)
}

func (p *Panel) SetStatsEnabled(enabled bool) {
	if p.statsEnabled == enabled {
		return
	}
	p.statsEnabled = enabled
	if !p.layoutLoaded {
		return
	}
	p.KeepPage(p.totalPages())
	bump(&p.layoutVer)
}

func (p *Panel) SetStats(tiles []view.StatTileView) {
	p.statsTiles = append(p.statsTiles[:0], tiles...)
	bump(&p.statsVer)
}

func (p *Panel) SetLayout(pages []view.PageView) {
	p.layoutLoaded = true
	p.pages = make([]*pageSlot, len(pages))
	for i, pg := range pages {
		slot := &pageSlot{
			page:   pg,
			built:  len(pg.Sections) > 0,
			scroll: ui.NewScrollState(),
		}
		if slot.built {
			slot.rebuildCards(pg)
		}
		p.pages[i] = slot
	}
	p.KeepPage(p.totalPages())
	bump(&p.layoutVer)
	bump(&p.statusVer)
}

func mediaOnlyPositionChanged(oldCard, newCard view.CardView) bool {
	if oldCard.Kind != view.CardMedia || newCard.Kind != view.CardMedia {
		return false
	}
	a, b := oldCard.Media, newCard.Media
	if !a.Active || !b.Active || (a.Position < 0) != (b.Position < 0) {
		return false
	}
	a.Position = b.Position
	return reflect.DeepEqual(a, b)
}

func (p *Panel) UpdatePage(page int, pv view.PageView) {
	if page < 0 || page >= len(p.pages) {
		return
	}
	slot := p.pages[page]
	if slot.built && pageLayoutMatches(slot.page, pv) {
		titleChanged := slot.page.Title != pv.Title
		slot.page = pv
		ci := 0
		for _, sec := range pv.Sections {
			for _, row := range sec.Rows {
				for _, cell := range row.Cells {
					if ci < len(slot.cards) {
						cs := slot.cards[ci]
						if mediaOnlyPositionChanged(cs.data, cell) {
							cs.data.Media.Position = cell.Media.Position
							bump(&cs.mediaPosVer)
						} else if !reflect.DeepEqual(cs.data, cell) {
							cs.data = cell
							bump(&cs.ver)
						}
					}
					ci++
				}
			}
		}
		if titleChanged && page == p.currentPage {
			p.pageIdxSig.Notify()
		}
		return
	}
	slot.page = pv
	slot.built = true
	slot.rebuildCards(pv)
	bump(&slot.ver)
	if page == p.currentPage {
		p.pageIdxSig.Notify()
	}
}

func (p *Panel) SetPageMoving(page int, moving bool) {
	if page < 0 || page >= len(p.pages) {
		return
	}
	p.pages[page].page.Moving = moving
	bump(&p.motionVer)
}

func (p *Panel) EvictPage(page int) {
	// MyGo culls off-screen pager slots automatically during paint, so keeping
	// previously built page trees avoids blank flashes and redundant rebuilds
	// during rapid back-and-forth swipes; Controller still refreshes them via
	// UpdatePage when they re-enter neighbor range.
	_ = page
}

func (p *Panel) ShowPage(page int) {
	total := p.totalPages()
	if total <= 0 {
		p.currentPage = 0
		p.snapPagerImmediate(0)
		p.pageIdxSig.Set(0)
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
	p.pageIdxSig.Set(page)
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
	p.pageIdxSig.Set(p.currentPage)
}

func (p *Panel) SetSheet(open bool, s view.SheetView) {
	structureChanged := p.updateSheetState(open, s)
	if structureChanged {
		bump(&p.sheetOpenVer)
	}
	bump(&p.sheetVer)
}

func (p *Panel) SetMotion(lively, resting bool) {
	wasResting := p.resting
	p.lively = lively
	p.resting = resting
	bump(&p.motionVer)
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
	metaChanged := p.audioEnabled != enabled || p.audioNightMuted != nightMuted
	p.audioEnabled = enabled
	p.audioNightMuted = nightMuted
	vol := clampVolume(int(volume))
	if !enabled {
		p.volSlider.dragging = false
		p.volSlider.pressInIcon = false
	}
	p.audioVolume = vol
	if metaChanged {
		bump(&p.audioVer)
	}
	if !p.volSlider.dragging {
		bump(&p.volSliderVer)
	}
}

func (p *Panel) SetVolumeHUD(visible bool, volume uint8, nightMuted bool) {
	if p.updateVolumeHUD(visible, volume, nightMuted) {
		bump(&p.hudOpenVer)
	}
	bump(&p.hudVer)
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
		pt.AnimationFrameRate(30)
	} else {
		pt.RepaintAfter(200 * time.Millisecond)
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

func (p *Panel) resolveSize(r ui.Reader[ui.Size]) (float32, float32) {
	sz := r.Get()
	winW, winH := sz.Width, sz.Height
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
	return winW, winH
}

// View builds the full wall-panel interface for MyGo 1.0's retained UI engine.
func (p *Panel) View() {
	c := ui.Current()
	p.uiCtx = c
	applyDarkTheme()

	ui.OnCleanup(func() {
		if p.cancelCtrlTimer != nil {
			p.cancelCtrlTimer()
			p.cancelCtrlTimer = nil
		}
	})

	if p.ctrl != nil {
		p.mailbox.Drain()
		p.ctrl.Tick(c.Now())
		p.scheduleCtrlTick()
	}

	sizeReader := c.Size()

	// Hardware volume keys work on both DRM and desktop.
	ui.Shortcut(0, ui.KeyVolumeUp, func() {
		p.emit(view.Event{Kind: view.EventVolumeStep, Index: 1})
	})
	ui.Shortcut(0, ui.KeyVolumeDown, func() {
		p.emit(view.Event{Kind: view.EventVolumeStep, Index: -1})
	})
	ui.Shortcut(0, ui.KeyMute, func() {
		p.emit(view.Event{Kind: view.EventVolumeToggleMute})
	})
	// Keyboard left/right arrows for desktop convenience when no sheet is open.
	ui.Shortcut(0, ui.KeyLeft, func() {
		if !p.sheet.open && p.totalPages() > 1 && p.currentPage > 0 {
			p.ShowPage(p.currentPage - 1)
			p.emit(view.Event{Kind: view.EventPageChanged, Page: p.currentPage})
		}
	})
	ui.Shortcut(0, ui.KeyRight, func() {
		if !p.sheet.open && p.totalPages() > 1 && p.currentPage+1 < p.totalPages() {
			p.ShowPage(p.currentPage + 1)
			p.emit(view.Event{Kind: view.EventPageChanged, Page: p.currentPage})
		}
	})

	root := ui.Box().Key("root").Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(colBackground),
		style.Overflow(style.Clip),
	)
	root.OnPressInside(func() {
		p.emit(view.Event{Kind: view.EventTouched})
	})
	root.Draw(func(pt *ui.Painter, r ui.Rect) {
		paintBackdrop(pt, r, p.backdrop, &p.radial)
	})
	ui.Effect(func() {
		_ = p.backdropVer.Get()
		root.Repaint()
	})

	root.Children(func() {
		p.buildPager(sizeReader)
		p.buildTopStrip(sizeReader)
		p.buildStatusPill(sizeReader)
		p.buildFallbackMessage(sizeReader)
	})

	// Sheet overlay first, then Volume HUD overlay above it so HUD is never buried.
	p.buildSheetOverlay(sizeReader)
	p.buildVolumeHUDOverlay(sizeReader)
}
