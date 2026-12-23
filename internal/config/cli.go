package config

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// HelpText returns the CLI usage message.
func HelpText() string {
	return fmt.Sprintf(`hapanel %s — native full-screen Home Assistant kiosk

USAGE:
    hapanel [OPTIONS]

OPTIONS:
    -c, --config <PATH>               TOML config file (default: $XDG_CONFIG_HOME/hapanel/config.toml or /etc/hapanel/config.toml)
        --url <URL>                   Home Assistant URL (https://, http://, wss://, or ws://)
        --token-file <PATH>           File containing a Home Assistant long-lived access token
        --dashboard <PATH>            Home Assistant dashboard url_path (omit for default)
        --no-stats                    Hide the host stats page
        --battery <auto|off|PATH>     Power supply sysfs dir (default: auto)
        --backlight <auto|off|PATH>   Backlight sysfs dir (opt-in; default: off)
        --day-brightness <1-100>      Daytime backlight percentage
        --night-brightness <0-100>    Nighttime backlight percentage (<= day)
        --haptics <auto|off|PATH>     Haptics evdev device (default: auto)
        --audio <default|off|DEVICE>  ALSA PCM audio device (opt-in; default: off)
        --audio-volume <0-100>        Audio feedback volume percentage (default: 40)
        --audio-mute-at-night <BOOL>  Mute audio feedback at night (default: true)
        --scale <FLOAT>               UI scale factor (default: auto)
        --gpu                         Enable GBM/EGL OpenGL ES 3.0 on DRM (default: false; ignored on mygo_drm static builds)
    -h, --help                        Print help and exit
    -V, --version                     Print version and exit

ENVIRONMENT:
    HAPANEL_CONFIG, HAPANEL_URL, HAPANEL_TOKEN_FILE, HAPANEL_DASHBOARD,
    HAPANEL_STATS, HAPANEL_BATTERY, HAPANEL_BACKLIGHT,
    HAPANEL_DAY_BRIGHTNESS, HAPANEL_NIGHT_BRIGHTNESS,
    HAPANEL_HAPTICS, HAPANEL_AUDIO, HAPANEL_AUDIO_VOLUME,
    HAPANEL_AUDIO_MUTE_AT_NIGHT, HAPANEL_SCALE_FACTOR, HAPANEL_GPU,
    CREDENTIALS_DIRECTORY (reads ha-token when no token file is set)
`, Version)
}

// VersionText returns the single-line version string.
func VersionText() string {
	return fmt.Sprintf("hapanel %s", Version)
}

func firstNonNil[T any](vals ...*T) *T {
	for _, v := range vals {
		if v != nil {
			return v
		}
	}
	return nil
}

func parseDevice(raw, name string) (DeviceSelect, error) {
	trimmed := strings.TrimSpace(raw)
	switch trimmed {
	case "":
		return DeviceSelect{}, fmt.Errorf("%s setting cannot be empty", name)
	case "auto":
		return DeviceSelect{Kind: DeviceAuto}, nil
	case "off":
		return DeviceSelect{Kind: DeviceOff}, nil
	default:
		return DeviceSelect{Kind: DevicePath, Path: trimmed}, nil
	}
}

func parseAudioDevice(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("audio device setting cannot be empty")
	}
	return trimmed, nil
}

func parseBool(raw, name string) (bool, error) {
	lower := strings.ToLower(strings.TrimSpace(raw))
	switch lower {
	case "1", "true", "yes", "on":
		return true, nil
	case "0", "false", "no", "off":
		return false, nil
	default:
		return false, fmt.Errorf("invalid boolean for %s: %q", name, lower)
	}
}

func parsePercent(raw, name string) (int, error) {
	v, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 8)
	if err != nil || v > 100 {
		return 0, fmt.Errorf("invalid percentage for %s: %q (expected integer 0..=100)", name, raw)
	}
	return int(v), nil
}

func parseScale(raw, name string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0, fmt.Errorf("invalid scale factor for %s: %q (expected finite number > 0)", name, raw)
	}
	return v, nil
}

func parseArgs(args []string) (cliOverrides, error) {
	var out cliOverrides
	for i := 0; i < len(args); i++ {
		arg := args[i]
		flag := arg
		var inlineVal string
		hasInline := false
		if k, v, ok := strings.Cut(arg, "="); ok && strings.HasPrefix(k, "-") {
			flag = k
			inlineVal = v
			hasInline = true
		}

		takeVal := func(name string) (string, error) {
			if hasInline {
				return inlineVal, nil
			}
			i++
			if i >= len(args) {
				return "", fmt.Errorf("missing value for %s", name)
			}
			return args[i], nil
		}

		switch flag {
		case "-h", "--help":
			out.help = true
			return out, nil
		case "-V", "--version":
			out.version = true
			return out, nil
		case "-c", "--config":
			v, err := takeVal(flag)
			if err != nil {
				return out, err
			}
			out.configPath = &v
		case "--url":
			v, err := takeVal(flag)
			if err != nil {
				return out, err
			}
			out.url = &v
		case "--token-file":
			v, err := takeVal(flag)
			if err != nil {
				return out, err
			}
			out.tokenFile = &v
		case "--dashboard":
			v, err := takeVal(flag)
			if err != nil {
				return out, err
			}
			out.dashboard = &v
		case "--no-stats":
			if hasInline {
				return out, errors.New("--no-stats does not take a value")
			}
			out.noStats = true
		case "--battery":
			v, err := takeVal(flag)
			if err != nil {
				return out, err
			}
			out.battery = &v
		case "--backlight":
			v, err := takeVal(flag)
			if err != nil {
				return out, err
			}
			out.backlightDevice = &v
		case "--day-brightness":
			raw, err := takeVal(flag)
			if err != nil {
				return out, err
			}
			v, err := parsePercent(raw, flag)
			if err != nil {
				return out, err
			}
			out.dayPercent = &v
		case "--night-brightness":
			raw, err := takeVal(flag)
			if err != nil {
				return out, err
			}
			v, err := parsePercent(raw, flag)
			if err != nil {
				return out, err
			}
			out.nightPercent = &v
		case "--haptics":
			v, err := takeVal(flag)
			if err != nil {
				return out, err
			}
			out.haptics = &v
		case "--audio":
			v, err := takeVal(flag)
			if err != nil {
				return out, err
			}
			out.audioDevice = &v
		case "--audio-volume":
			raw, err := takeVal(flag)
			if err != nil {
				return out, err
			}
			v, err := parsePercent(raw, flag)
			if err != nil {
				return out, err
			}
			out.audioVolume = &v
		case "--audio-mute-at-night":
			raw, err := takeVal(flag)
			if err != nil {
				return out, err
			}
			v, err := parseBool(raw, flag)
			if err != nil {
				return out, err
			}
			out.audioMuteAtNight = &v
		case "--scale":
			raw, err := takeVal(flag)
			if err != nil {
				return out, err
			}
			v, err := parseScale(raw, flag)
			if err != nil {
				return out, err
			}
			out.scaleFactor = &v
		case "--gpu":
			v := true
			if hasInline {
				var err error
				v, err = parseBool(inlineVal, flag)
				if err != nil {
					return out, err
				}
			}
			out.gpu = &v
		case "--token":
			return out, errors.New("raw --token is not supported (it leaks in process lists); use --token-file")
		default:
			return out, fmt.Errorf("unknown argument %q (try --help)", flag)
		}
	}
	return out, nil
}
