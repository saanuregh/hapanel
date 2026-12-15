// Package ui bridges internal/view to LVGL v9.6.0 across DRM, SDL2, and headless backends.
package ui

/*
#cgo pkg-config: lvgl
#include <stdlib.h>
#include "ui.h"
*/
import "C"

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/saanuregh/hapanel/assets"
	"github.com/saanuregh/hapanel/internal/view"
)

const (
	efdCloexec  = 0o2000000
	efdNonblock = 0o4000
	lvNoTimer   = 0xffffffff
)

// BackendName reports which compiled LVGL display backend is linked.
func BackendName() string {
	return C.GoString(C.hapanel_ui_backend_name())
}

// Mailbox delivers thread-safe UI closures from background goroutines to the
// OS-locked LVGL thread using a Linux eventfd wake handle.
type Mailbox struct {
	fd     int
	mu     sync.Mutex
	fns    []func()
	wake   func()
	closed bool
}

// NewMailbox creates a non-blocking CLOEXEC eventfd-backed mailbox.
func NewMailbox() (*Mailbox, error) {
	r1, _, errno := syscall.Syscall(syscall.SYS_EVENTFD2, 0, uintptr(efdCloexec|efdNonblock), 0)
	if errno != 0 {
		return nil, fmt.Errorf("eventfd2: %w", errno)
	}
	return &Mailbox{fd: int(r1)}, nil
}

// FD returns the underlying Linux eventfd descriptor for poll().
func (m *Mailbox) FD() int {
	if m == nil {
		return -1
	}
	return m.fd
}

// Post queues fn to run on the UI thread and wakes the backend wait loop.
func (m *Mailbox) Post(fn func()) {
	if m == nil || fn == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.fns = append(m.fns, fn)
	if m.wake != nil {
		m.wake()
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

// Close releases the eventfd descriptor.
func (m *Mailbox) Close() error {
	if m == nil || m.fd < 0 {
		return nil
	}
	fd := m.fd
	m.fd = -1
	return syscall.Close(fd)
}

// Panel owns the single LVGL instance and implements view.Renderer and HeadlessStepper.
type Panel struct {
	width        int
	height       int
	scale        float32
	mailbox      *Mailbox
	onBrightness func(bool)
	closed       bool
}

// Ensure *Panel satisfies view.Renderer at compile time.
var _ view.Renderer = (*Panel)(nil)

// New initializes LVGL, embedded FreeType fonts, panel chrome, and the active backend.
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
	interPtr := (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(assets.InterTTF)))
	iconsPtr := (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(assets.IconsTTF)))

	rc := C.hapanel_ui_init(
		C.int(width), C.int(height), C.float(scale),
		interPtr, C.size_t(len(assets.InterTTF)),
		iconsPtr, C.size_t(len(assets.IconsTTF)),
		C.int(mb.FD()),
	)
	if rc != 0 {
		_ = mb.Close()
		return nil, fmt.Errorf("hapanel_ui_init failed (code %d)", int(rc))
	}
	mb.mu.Lock()
	mb.wake = func() { C.hapanel_ui_wake() }
	mb.mu.Unlock()

	var actualW, actualH C.int
	C.hapanel_ui_size(&actualW, &actualH)
	if actualW > 0 {
		width = int(actualW)
	}
	if actualH > 0 {
		height = int(actualH)
	}

	return &Panel{
		width:        width,
		height:       height,
		scale:        scale,
		mailbox:      mb,
		onBrightness: onBrightness,
	}, nil
}

// Size returns the active display width and height in physical pixels.
func (p *Panel) Size() (int, int) { return p.width, p.height }

// Mailbox returns the panel's thread-safe UI-thread wake mailbox.
func (p *Panel) Mailbox() *Mailbox { return p.mailbox }

// Close tears down LVGL widgets, FreeType font memfds, backend resources, and the mailbox.
func (p *Panel) Close() {
	if p == nil || p.closed {
		return
	}
	p.closed = true
	p.mailbox.mu.Lock()
	p.mailbox.closed = true
	p.mailbox.wake = nil
	p.mailbox.mu.Unlock()
	C.hapanel_ui_destroy()
	_ = p.mailbox.Close()
}

func (p *Panel) SetStatus(status, message string) {
	var a cArena
	defer a.free()
	C.hapanel_ui_set_status(a.str(status), a.str(message))
}

func (p *Panel) SetBackdrop(b view.BackdropView) {
	cb := C.ui_backdrop_t{
		top:    C.ui_rgb_t(b.Top),
		middle: C.ui_rgb_t(b.Middle),
		glow:   C.ui_rgb_t(b.Glow),
		night:  C.bool(b.Night),
	}
	C.hapanel_ui_set_backdrop(&cb)
}

func (p *Panel) SetClock(hour, minute, second int) {
	C.hapanel_ui_set_clock(C.int(hour), C.int(minute), C.int(second))
}

func (p *Panel) SetStatsEnabled(enabled bool) {
	C.hapanel_ui_set_stats_enabled(C.bool(enabled))
}

func (p *Panel) SetStats(tiles []view.StatTileView) {
	var a cArena
	defer a.free()
	ptr, dst := allocSlice[C.ui_stat_tile_t](&a, len(tiles))
	for i, t := range tiles {
		dst[i] = C.ui_stat_tile_t{
			label: a.str(t.Label),
			value: a.str(t.Value),
			glyph: a.str(t.Glyph),
			tone:  C.ui_stat_tone_t(t.Tone),
		}
	}
	C.hapanel_ui_set_stats(ptr, C.int(len(tiles)))
}

func (p *Panel) SetLayout(pages []view.PageView) {
	var a cArena
	defer a.free()
	ptr, dst := allocSlice[C.ui_page_t](&a, len(pages))
	for i, pg := range pages {
		dst[i] = marshalPage(&a, pg)
	}
	layout := C.ui_layout_t{pages: ptr, page_count: C.int32_t(len(pages))}
	C.hapanel_ui_set_layout(&layout)
}

func (p *Panel) UpdatePage(page int, pv view.PageView) {
	var a cArena
	defer a.free()
	cp := marshalPage(&a, pv)
	C.hapanel_ui_update_page(C.int(page), &cp)
}

func (p *Panel) SetPageMoving(page int, moving bool) {
	C.hapanel_ui_set_page_moving(C.int(page), C.bool(moving))
}

func (p *Panel) EvictPage(page int) {
	C.hapanel_ui_evict_page(C.int(page))
}

func (p *Panel) ShowPage(page int) {
	C.hapanel_ui_show_page(C.int(page))
}

func (p *Panel) KeepPage(count int) {
	C.hapanel_ui_keep_page(C.int(count))
}

func (p *Panel) SetSheet(open bool, s view.SheetView) {
	var a cArena
	defer a.free()
	if !open {
		C.hapanel_ui_set_sheet(C.bool(false), nil)
		return
	}
	cs := marshalSheet(&a, s)
	C.hapanel_ui_set_sheet(C.bool(true), &cs)
}

func (p *Panel) SetMotion(lively, resting bool) {
	C.hapanel_ui_set_motion(C.bool(lively), C.bool(resting))
}

func (p *Panel) SetBrightness(bright bool) {
	if p.onBrightness != nil {
		p.onBrightness(bright)
	}
}

func (p *Panel) SetAudioVolume(enabled bool, volume uint8, nightMuted bool) {
	C.hapanel_ui_set_audio_volume(C.bool(enabled), C.int(volume), C.bool(nightMuted))
}

func (p *Panel) SetVolumeHUD(visible bool, volume uint8, nightMuted bool) {
	C.hapanel_ui_set_volume_hud(C.bool(visible), C.int(volume), C.bool(nightMuted))
}

// PollEvents drains all queued UI events from the C ring buffer.
func (p *Panel) PollEvents() []view.Event {
	var out []view.Event
	var cev C.ui_event_t
	for C.hapanel_ui_poll_event(&cev) != 0 {
		out = append(out, view.Event{
			Kind:    view.EventKind(cev.kind),
			Page:    int(cev.page),
			Section: int(cev.section),
			Card:    int(cev.card),
			Index:   int(cev.index),
			Level:   float32(cev.level),
			Shown:   bool(cev.shown),
			Name:    C.GoString(&cev.name[0]),
			Value:   C.GoString(&cev.value[0]),
		})
	}
	return out
}

// RunLoop runs the single-threaded LVGL + Controller event loop on a locked OS thread
// until ctx is canceled or the backend reports quit (e.g. SDL window close).
func (p *Panel) RunLoop(ctx context.Context, ctrl *view.Controller) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	stopWake := context.AfterFunc(ctx, func() {
		p.mailbox.Post(func() {})
	})
	defer stopWake()

	dispatchEvents := func() bool {
		events := p.PollEvents()
		if len(events) == 0 {
			return false
		}
		for _, ev := range events {
			if ctrl != nil {
				ctrl.HandleEvent(ev)
			}
		}
		return true
	}

	for ctx.Err() == nil {
		p.mailbox.Drain()
		dispatchEvents()

		now := time.Now()
		if ctrl != nil {
			ctrl.Tick(now)
		}

		waitMS := uint32(C.hapanel_ui_step())

		if dispatchEvents() {
			// Re-step LVGL so invalidations from HandleEvent (sheets, cards, page
			// changes) render or refresh waitMS instead of sleeping until the next timer.
			waitMS = uint32(C.hapanel_ui_step())
		}

		if ctx.Err() != nil {
			break
		}

		timeoutMS := -1
		if waitMS != lvNoTimer {
			timeoutMS = int(waitMS)
		}
		if ctrl != nil {
			d := ctrl.NextTimeout(time.Now())
			rem := 0
			if d > 0 {
				rem = int((d + time.Millisecond - 1) / time.Millisecond)
			}
			if timeoutMS < 0 || rem < timeoutMS {
				timeoutMS = rem
			}
		}
		if C.hapanel_ui_wait(C.int(timeoutMS)) != 0 {
			break
		}
	}
	return nil
}

// HeadlessStepper exposes deterministic stepping and framebuffer capture in headless mode.
type HeadlessStepper interface {
	Advance(ms uint32)
	CaptureRGB() ([]byte, error)
	CapturePNG() ([]byte, error)
}

var _ HeadlessStepper = (*Panel)(nil)

// Advance steps LVGL's virtual clock by ms in 20ms increments and runs timers.
func (p *Panel) Advance(ms uint32) {
	C.hapanel_ui_headless_advance(C.uint32_t(ms))
}

// CaptureRGB forces a render pass and returns packed 8-bit R,G,B pixels.
func (p *Panel) CaptureRGB() ([]byte, error) {
	buf := make([]byte, p.width*p.height*3)
	rc := C.hapanel_ui_headless_capture_rgb(
		(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(buf))),
		C.size_t(len(buf)),
	)
	if rc != 0 {
		return nil, fmt.Errorf("headless capture failed (code %d)", int(rc))
	}
	return buf, nil
}

// CapturePNG renders the current frame and encodes it as an unfiltered 8-bit RGB PNG.
func (p *Panel) CapturePNG() ([]byte, error) {
	rgb, err := p.CaptureRGB()
	if err != nil {
		return nil, err
	}
	return EncodeRGBPNG(p.width, p.height, rgb)
}

func (p *Panel) runningAnims() uint32 {
	return uint32(C.hapanel_ui_running_anims())
}

func (p *Panel) stepOnce() uint32 {
	return uint32(C.hapanel_ui_step())
}

func (p *Panel) pointer(x, y int32, pressed bool) {
	C.hapanel_ui_headless_pointer(C.int32_t(x), C.int32_t(y), C.bool(pressed))
}

func (p *Panel) volumeKey(delta int) {
	C.hapanel_ui_headless_volume_key(C.int(delta))
}
