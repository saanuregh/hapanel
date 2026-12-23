package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"syscall"

	"github.com/egoist/mygo"
	"github.com/saanuregh/hapanel/internal/config"
	"github.com/saanuregh/hapanel/internal/feedback"
	"github.com/saanuregh/hapanel/internal/ha"
	"github.com/saanuregh/hapanel/internal/sys"
	"github.com/saanuregh/hapanel/internal/ui"
	"github.com/saanuregh/hapanel/internal/view"
)

const (
	defaultDesktopWidth  = 432
	defaultDesktopHeight = 898
)

func main() {
	os.Exit(runMain())
}

func runMain() int {
	action, err := config.LoadProcess()
	if err != nil {
		fmt.Fprintf(os.Stderr, "hapanel: %v\n", err)
		return 2
	}
	switch action.Kind {
	case config.ActionHelp:
		fmt.Print(action.Text)
		return 0
	case config.ActionVersion:
		fmt.Println(action.Text)
		return 0
	}
	cfg := action.Config
	for _, w := range cfg.Warnings {
		fmt.Fprintf(os.Stderr, "hapanel: %s\n", w)
	}
	token, err := config.ReadToken(cfg.TokenFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "hapanel: %v\n", err)
		return 2
	}
	if err := run(cfg, token); err != nil {
		fmt.Fprintf(os.Stderr, "hapanel: %v\n", err)
		return 1
	}
	return 0
}

func run(cfg config.Config, token string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var backlight *sys.Backlight
	var onBrightness func(bool)
	if cfg.Backlight != nil {
		bl := cfg.Backlight
		var blDir string
		switch bl.Device.Kind {
		case config.DeviceAuto:
			found, err := sys.DiscoverBacklight("/")
			if err != nil {
				fmt.Fprintf(os.Stderr, "hapanel: %v\n", err)
			} else if found == "" {
				fmt.Fprintln(os.Stderr, "hapanel: no backlight device found under /sys/class/backlight")
			} else {
				blDir = found
			}
		case config.DevicePath:
			blDir = bl.Device.Path
		}
		if blDir != "" {
			if opened := sys.OpenBacklight(blDir); opened != nil {
				backlight = opened
				defer backlight.Close()
				day := bl.DayPercent
				night := bl.NightPercent
				backlight.FadeTo(day)
				onBrightness = func(bright bool) {
					if bright {
						backlight.FadeTo(day)
					} else {
						backlight.FadeTo(night)
					}
				}
			} else {
				fmt.Fprintf(os.Stderr, "hapanel: could not open backlight at %s (missing or zero max_brightness)\n", blDir)
			}
		}
	}

	var haptics *feedback.Haptics
	var hapticsPath string
	switch cfg.Haptics.Kind {
	case config.DeviceAuto:
		found, err := feedback.DiscoverHaptics("/")
		if err != nil {
			fmt.Fprintf(os.Stderr, "hapanel: %v\n", err)
		} else {
			hapticsPath = found
		}
	case config.DevicePath:
		hapticsPath = cfg.Haptics.Path
	}
	if hapticsPath != "" {
		opened, err := feedback.OpenHaptics(hapticsPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "hapanel: could not open haptics at %s: %v\n", hapticsPath, err)
		} else {
			haptics = opened
		}
	}

	var audio *feedback.Audio
	muteAtNight := false
	var audioOpt view.Option
	if cfg.Audio != nil {
		statePath := config.StatePath(os.LookupEnv)
		saved, _, stateErr := config.LoadState(statePath)
		if stateErr != nil {
			fmt.Fprintf(os.Stderr, "hapanel: %v\n", stateErr)
		}
		startVol := cfg.Audio.Volume
		if !cfg.Audio.VolumeExplicit && saved.AudioVolume != nil {
			startVol = *saved.AudioVolume
		}
		var startUnmute uint8
		if saved.AudioUnmuteVolume != nil {
			startUnmute = *saved.AudioUnmuteVolume
		} else if startVol > 0 {
			startUnmute = startVol
		} else {
			startUnmute = cfg.Audio.Volume
		}
		audio = feedback.OpenAudio(cfg.Audio.Device, startVol)
		muteAtNight = cfg.Audio.MuteAtNight
		var lastSaveErr string
		audioOpt = view.WithAudioVolume(startVol, startUnmute, muteAtNight, func(vol, unmute uint8) {
			st := config.State{
				AudioVolume:       &vol,
				AudioUnmuteVolume: &unmute,
			}
			if err := config.SaveState(statePath, st); err != nil {
				msg := err.Error()
				if msg != lastSaveErr {
					lastSaveErr = msg
					fmt.Fprintf(os.Stderr, "hapanel: %v\n", err)
				}
			} else {
				lastSaveErr = ""
			}
		})
	}

	var fb *feedback.Coordinator
	if haptics != nil || audio != nil {
		fb = feedback.New(haptics, audio, muteAtNight)
		defer fb.Close()
	}

	scale := float32(cfg.ScaleFactor)
	if scale <= 0 {
		scale = 1.0
	}
	winW := max(1, int(math.Round(defaultDesktopWidth*float64(scale))))
	winH := max(1, int(math.Round(defaultDesktopHeight*float64(scale))))
	panel, err := ui.New(winW, winH, scale, onBrightness)
	if err != nil {
		return err
	}
	defer panel.Close()

	var batteryDir string
	switch cfg.Battery.Kind {
	case config.DeviceAuto:
		batteryDir = sys.DiscoverBattery("/")
	case config.DevicePath:
		batteryDir = cfg.Battery.Path
	}

	opts := []view.Option{
		view.WithStats(cfg.Stats, "/", batteryDir),
	}
	if fb != nil {
		opts = append(opts, view.WithFeedback(fb))
	}
	if audioOpt != nil {
		opts = append(opts, audioOpt)
	}
	if interval, ok := sys.WatchdogInterval(); ok {
		opts = append(opts, view.WithWatchdog(interval, func() {
			sys.Notify("WATCHDOG=1")
		}))
	}

	cmds := make(chan ha.Command, 16)
	ctrl := view.NewController(panel, cmds, opts...)
	defer ctrl.FlushState()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	var wg sync.WaitGroup
	// Defers run LIFO: cancel context -> wait for ha.Run -> FlushState -> panel.Close() -> fb.Close() / backlight.Close().
	defer wg.Wait()
	defer cancel()

	wg.Add(1)
	go func() {
		defer wg.Done()
		ha.Run(ctx, ha.ClientConfig{
			URL:       cfg.WSURL,
			Token:     token,
			Dashboard: cfg.Dashboard,
			Timing:    ha.DefaultTiming(),
		}, cmds, func(u ha.Update) {
			panel.Mailbox().Post(func() {
				ctrl.Apply(u)
			})
		})
	}()

	display := mygo.LinuxDisplay{
		ScaleFactor: cfg.ScaleFactor,
		GPU:         cfg.GPU,
	}
	return panel.RunApp(ctx, ctrl, display, func() {
		sys.Notify("READY=1")
	})
}
