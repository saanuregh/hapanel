package ui

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

const lvNoTimer = ^uint32(0)

// HeadlessStepper exposes deterministic stepping and framebuffer capture in headless mode.
type HeadlessStepper interface {
	Advance(ms uint32)
	CaptureRGB() ([]byte, error)
	CapturePNG() ([]byte, error)
}

var _ HeadlessStepper = (*Panel)(nil)

func (p *Panel) ensureHeadless() *ui.Tester {
	if p.tester != nil {
		return p.tester
	}
	p.headless = true
	tt := ui.NewTester(p.View, p.logicalW, p.logicalH)
	tt.SetDark(true)
	tt.SetNoNativeMenus(true)
	if p.scale != 1 {
		tt.SetScale(p.scale)
	}
	p.tester = tt
	return tt
}

// Advance steps the headless virtual clock by ms in 20ms increments and renders frames.
func (p *Panel) Advance(ms uint32) {
	tt := p.ensureHeadless()
	if ms == 0 {
		tt.Frame()
		return
	}
	var elapsed uint32
	for elapsed < ms {
		step := min(uint32(20), ms-elapsed)
		p.virtualMS += int64(step)
		if p.motionShouldRun() {
			p.motionT += float32(step) / 1000.0
		}
		tt.Frame()
		elapsed += step
	}
}

// CaptureRGB renders the current headless frame and returns packed 8-bit R,G,B pixels
// sized exactly to p.width x p.height (padding/cropping at most 1px if scale rounding differs).
func (p *Panel) CaptureRGB() ([]byte, error) {
	tt := p.ensureHeadless()
	tt.Frame()
	img := tt.Image()
	if img == nil {
		return nil, fmt.Errorf("headless capture returned nil image")
	}
	w, h := p.width, p.height
	srcW, srcH := img.Bounds().Dx(), img.Bounds().Dy()
	out := make([]byte, w*h*3)

	copyW := min(w, srcW)
	copyH := min(h, srcH)
	for y := range copyH {
		srcRow := y * img.Stride
		dstRow := y * w * 3
		for x := range copyW {
			so := srcRow + x*4
			do := dstRow + x*3
			out[do+0] = img.Pix[so+0]
			out[do+1] = img.Pix[so+1]
			out[do+2] = img.Pix[so+2]
		}
		// Pad extra right columns with the last pixel if needed.
		for x := copyW; x < w && copyW > 0; x++ {
			do := dstRow + x*3
			po := dstRow + (copyW-1)*3
			out[do+0] = out[po+0]
			out[do+1] = out[po+1]
			out[do+2] = out[po+2]
		}
	}
	// Pad extra bottom rows with the last rendered row if needed (e.g. 2245 -> 2246 at 2.5x).
	for y := copyH; y < h && copyH > 0; y++ {
		copy(out[y*w*3:(y+1)*w*3], out[(copyH-1)*w*3:copyH*w*3])
	}
	return out, nil
}

// CapturePNG renders the current frame and encodes it as an unfiltered 8-bit RGB PNG.
func (p *Panel) CapturePNG() ([]byte, error) {
	rgb, err := p.CaptureRGB()
	if err != nil {
		return nil, err
	}
	return EncodeRGBPNG(p.width, p.height, rgb)
}

// RunApp starts MyGo's native desktop or Linux DRM/KMS event loop on the main
// goroutine, connecting Mailbox posts and Controller ticks to the window.
func (p *Panel) RunApp(ctx context.Context, ctrl *view.Controller, display mygo.LinuxDisplay, onReady func()) error {
	p.ctrl = ctrl
	p.headless = false

	mygo.App.SetLinuxDisplay(display)
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:   "hapanel",
			Width:   p.logicalW,
			Height:  p.logicalH,
			Content: ui.View(p.View),
		})
		_ = win.SetBackgroundColor("#060709")
		p.win = win

		p.mailbox.mu.Lock()
		p.mailbox.wake = func() {
			win.Update(func() {
				p.mailbox.Drain()
			})
		}
		p.mailbox.mu.Unlock()

		// Drain anything queued before the window finished initializing.
		win.Update(func() {
			p.mailbox.Drain()
		})

		if onReady != nil {
			onReady()
		}
	})

	stopQuit := context.AfterFunc(ctx, func() {
		mygo.App.Quit()
	})
	defer stopQuit()

	return mygo.App.Run()
}

// RunLoop runs a headless pure-Go mailbox + controller loop until ctx is canceled.
func (p *Panel) RunLoop(ctx context.Context, ctrl *view.Controller) error {
	for ctx.Err() == nil {
		p.mailbox.Drain()
		for _, ev := range p.PollEvents() {
			if ctrl != nil {
				ctrl.HandleEvent(ev)
			}
		}
		if ctrl != nil {
			ctrl.Tick(time.Now())
		}
		if ctx.Err() != nil {
			break
		}

		var timerC <-chan time.Time
		var timer *time.Timer
		if ctrl != nil {
			d := ctrl.NextTimeout(time.Now())
			if d > 0 {
				timer = time.NewTimer(d)
				timerC = timer.C
			}
		}
		select {
		case <-ctx.Done():
		case <-p.mailbox.notify:
		case <-timerC:
		}
		if timer != nil {
			timer.Stop()
		}
	}
	return nil
}

// runningAnims reports the number of active animations (spinners, sheet transition, HUD fade, pager snap).
func (p *Panel) runningAnims() uint32 {
	now := p.animNow()
	n := uint32(p.activeSpinners)
	if p.sheetAnimating(now) {
		n++
	}
	if p.volHUD.animating(now) {
		n++
	}
	if p.pagerSnap.active {
		n++
	}
	if p.motionShouldRun() {
		n++
	}
	return n
}

// stepOnce returns lvNoTimer when completely idle (0% idle CPU), else a short wait in ms.
func (p *Panel) stepOnce() uint32 {
	if p.runningAnims() == 0 {
		return lvNoTimer
	}
	return 16
}

// pointer drives pointer press/move/release in physical pixels for headless tests.
func (p *Panel) pointer(x, y int32, pressed bool) {
	tt := p.ensureHeadless()
	dx := float32(x) / p.scale
	dy := float32(y) / p.scale
	if pressed {
		if !p.pointerOn {
			p.pointerOn = true
			p.pointerX, p.pointerY = dx, dy
			tt.Press(dx, dy)
		} else {
			p.pointerX, p.pointerY = dx, dy
			tt.Move(dx, dy)
		}
	} else if p.pointerOn {
		p.pointerOn = false
		p.pointerX, p.pointerY = dx, dy
		tt.Release(dx, dy)
	}
}

// swipe performs a touch swipe in physical pixels for headless tests.
func (p *Panel) swipe(x0, y0, x1, y1 int32, d time.Duration) {
	tt := p.ensureHeadless()
	tt.Swipe(
		float32(x0)/p.scale, float32(y0)/p.scale,
		float32(x1)/p.scale, float32(y1)/p.scale,
		d,
	)
}

// volumeKey injects a hardware volume key press in headless tests.
func (p *Panel) volumeKey(delta int) {
	tt := p.ensureHeadless()
	if delta > 0 {
		tt.Key(0, ui.KeyVolumeUp)
	} else if delta < 0 {
		tt.Key(0, ui.KeyVolumeDown)
	}
}
