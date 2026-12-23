package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runLoad(args []string, env map[string]string, files map[string]string) (CLIAction, error) {
	return Load(
		args,
		func(k string) (string, bool) {
			v, ok := env[k]
			return v, ok
		},
		func(p string) bool {
			_, ok := files[p]
			return ok
		},
		func(p string) (string, error) {
			v, ok := files[p]
			if !ok {
				return "", os.ErrNotExist
			}
			return v, nil
		},
	)
}

func TestParseHAURL(t *testing.T) {
	valid := []struct {
		in   string
		want string
	}{
		{"https://ha.example.com", "wss://ha.example.com/api/websocket"},
		{"http://192.168.1.5:8123/", "ws://192.168.1.5:8123/api/websocket"},
		{"https://example.com/ha/", "wss://example.com/ha/api/websocket"},
		{"wss://[fd00::5]:8443/api/websocket", "wss://[fd00::5]:8443/api/websocket"},
		{"ws://ha.local/api/websocket/", "ws://ha.local/api/websocket"},
	}
	for _, tc := range valid {
		got, err := ParseHAURL(tc.in)
		if err != nil {
			t.Fatalf("ParseHAURL(%q) unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("ParseHAURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	invalid := []string{
		"",
		"ha.local:8123",
		"ftp://ha.local",
		"https://",
		"https://user@ha.local",
		"https://[::1]@evil.com",
		"https://[::1]junk",
		"https://ha.local?x=1",
		"https://ha.local#top",
		"https://ha.local/bad path",
		"https://ha.local:99999",
	}
	for _, bad := range invalid {
		if got, err := ParseHAURL(bad); err == nil {
			t.Errorf("ParseHAURL(%q) = %q, want error", bad, got)
		}
	}
}

func TestPrecedenceCLIOverEnvOverTOMLOverCredentials(t *testing.T) {
	tomlText := `
url = "https://from-toml.local"
dashboard = "toml-dash"
stats = false
battery = "/sys/class/power_supply/toml-bat"
scale_factor = 1.5
[backlight]
device = "/sys/class/backlight/toml-bl"
day_percent = 50
night_percent = 10
`
	act, err := runLoad(
		[]string{"--dashboard=cli-dash", "--day-brightness", "80"},
		map[string]string{
			"HAPANEL_URL":           "https://from-env.local",
			"HAPANEL_DASHBOARD":     "env-dash",
			"HAPANEL_STATS":         "true",
			"HAPANEL_SCALE_FACTOR":  "2.5",
			"CREDENTIALS_DIRECTORY": "/run/cred",
		},
		map[string]string{
			"/etc/hapanel/config.toml": tomlText,
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if act.Kind != ActionRun {
		t.Fatalf("Kind = %v, want ActionRun", act.Kind)
	}
	cfg := act.Config
	if cfg.WSURL != "wss://from-env.local/api/websocket" {
		t.Errorf("WSURL = %q", cfg.WSURL)
	}
	if cfg.TokenFile != "/run/cred/ha-token" {
		t.Errorf("TokenFile = %q", cfg.TokenFile)
	}
	if cfg.Dashboard != "cli-dash" {
		t.Errorf("Dashboard = %q", cfg.Dashboard)
	}
	if !cfg.Stats {
		t.Errorf("Stats = false, want true")
	}
	if cfg.ScaleFactor != 2.5 {
		t.Errorf("ScaleFactor = %v, want 2.5", cfg.ScaleFactor)
	}
	wantBat := DeviceSelect{Kind: DevicePath, Path: "/sys/class/power_supply/toml-bat"}
	if cfg.Battery != wantBat {
		t.Errorf("Battery = %+v, want %+v", cfg.Battery, wantBat)
	}
	if cfg.Backlight == nil {
		t.Fatalf("Backlight is nil")
	}
	wantBL := BacklightConfig{
		Device:       DeviceSelect{Kind: DevicePath, Path: "/sys/class/backlight/toml-bl"},
		DayPercent:   80,
		NightPercent: 10,
	}
	if *cfg.Backlight != wantBL {
		t.Errorf("Backlight = %+v, want %+v", *cfg.Backlight, wantBL)
	}
}

func TestScaleFactorPrecedenceAndValidation(t *testing.T) {
	tomlText := "url = \"https://ha.local\"\nscale_factor = 1.5\n"

	// CLI beats env and TOML.
	act, err := runLoad(
		[]string{"--scale", "3.0", "--token-file", "/t"},
		map[string]string{"HAPANEL_SCALE_FACTOR": "2.0"},
		map[string]string{"/etc/hapanel/config.toml": tomlText},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if act.Config.ScaleFactor != 3.0 {
		t.Errorf("ScaleFactor = %v, want 3.0", act.Config.ScaleFactor)
	}

	// TOML used when CLI and env unset.
	act, err = runLoad(
		[]string{"--token-file", "/t"},
		nil,
		map[string]string{"/etc/hapanel/config.toml": tomlText},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if act.Config.ScaleFactor != 1.5 {
		t.Errorf("ScaleFactor = %v, want 1.5", act.Config.ScaleFactor)
	}

	// Default is 0 (auto/1.0), and SLINT_SCALE_FACTOR is ignored.
	act, err = runLoad(
		[]string{"--url", "https://ha.local", "--token-file", "/t"},
		map[string]string{"SLINT_SCALE_FACTOR": "2.5"},
		nil,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if act.Config.ScaleFactor != 0 {
		t.Errorf("ScaleFactor = %v, want 0", act.Config.ScaleFactor)
	}

	// Reject non-positive, NaN, and Inf in CLI, env, and TOML.
	for _, bad := range []string{"0", "-1", "NaN", "Inf", "abc"} {
		if _, err := runLoad([]string{"--url", "https://ha.local", "--token-file", "/t", "--scale", bad}, nil, nil); err == nil {
			t.Errorf("expected error for --scale %q", bad)
		}
		if _, err := runLoad([]string{"--url", "https://ha.local", "--token-file", "/t"}, map[string]string{"HAPANEL_SCALE_FACTOR": bad}, nil); err == nil {
			t.Errorf("expected error for HAPANEL_SCALE_FACTOR=%q", bad)
		}
	}
	for _, badTOML := range []string{
		"url = \"https://ha.local\"\nscale_factor = 0.0\n",
		"url = \"https://ha.local\"\nscale_factor = -2.0\n",
		"url = \"https://ha.local\"\nscale_factor = nan\n",
		"url = \"https://ha.local\"\nscale_factor = inf\n",
	} {
		if _, err := runLoad([]string{"--token-file", "/t"}, nil, map[string]string{"/etc/hapanel/config.toml": badTOML}); err == nil {
			t.Errorf("expected error for TOML %q", badTOML)
		}
	}
}

func TestXDGConfigWinsOverEtcAndExplicitMissingErrors(t *testing.T) {
	act, err := runLoad(
		nil,
		map[string]string{
			"XDG_CONFIG_HOME":       "/home/u/.config",
			"CREDENTIALS_DIRECTORY": "/run/cred",
		},
		map[string]string{
			"/home/u/.config/hapanel/config.toml": "url = \"https://xdg.local\"\n",
			"/etc/hapanel/config.toml":            "url = \"https://etc.local\"\n",
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if act.Config.WSURL != "wss://xdg.local/api/websocket" {
		t.Errorf("WSURL = %q, want xdg.local", act.Config.WSURL)
	}

	_, err = runLoad([]string{"-c", "/nope.toml"}, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "/nope.toml") {
		t.Errorf("err = %v, want path in error", err)
	}
}

func TestRejectsUnknownTOMLFieldsRawTokenAndBadBrightness(t *testing.T) {
	_, err := runLoad(
		[]string{"--config", "/c.toml"},
		nil,
		map[string]string{"/c.toml": "url = \"https://ha.local\"\nunknown = 1\n"},
	)
	if err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Errorf("err = %v, want unknown field error", err)
	}

	// Unknown nested field under [backlight] must also fail.
	_, err = runLoad(
		[]string{"--config", "/c.toml"},
		nil,
		map[string]string{"/c.toml": "url = \"https://ha.local\"\n[backlight]\nextra = 1\n"},
	)
	if err == nil || !strings.Contains(err.Error(), "extra") {
		t.Errorf("err = %v, want nested unknown field error", err)
	}

	if _, err := runLoad([]string{"--token", "abc"}, nil, nil); err == nil {
		t.Errorf("expected error for --token")
	}
	if _, err := runLoad([]string{"--token=abc"}, nil, nil); err == nil {
		t.Errorf("expected error for --token=abc")
	}

	badArgSets := [][]string{
		{"--url", "https://ha.local", "--token-file", "/t", "--day-brightness", "0"},
		{"--url", "https://ha.local", "--token-file", "/t", "--day-brightness", "101"},
		{"--url", "https://ha.local", "--token-file", "/t", "--night-brightness", "150"},
		{"--url", "https://ha.local", "--token-file", "/t", "--day-brightness", "0.10"},
		{"--url", "https://ha.local", "--token-file", "/t", "--day-brightness", "10", "--night-brightness", "20"},
		{"--no-stats=true"},
	}
	for _, bad := range badArgSets {
		if _, err := runLoad(bad, nil, nil); err == nil {
			t.Errorf("expected error for %v", bad)
		}
	}
}

func TestBacklightDefaultsAndOffOverrideRules(t *testing.T) {
	// Default: opt-in (nil).
	act, err := runLoad([]string{"--url", "https://ha.local", "--token-file", "/t"}, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if act.Config.Backlight != nil {
		t.Errorf("Backlight = %+v, want nil", act.Config.Backlight)
	}

	// Only day set -> night == day (no dimming, no night > day error).
	act, err = runLoad([]string{"--url", "https://ha.local", "--token-file", "/t", "--day-brightness", "10"}, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := BacklightConfig{Device: DeviceSelect{Kind: DeviceAuto}, DayPercent: 10, NightPercent: 10}
	if act.Config.Backlight == nil || *act.Config.Backlight != want {
		t.Errorf("Backlight = %+v, want %+v", act.Config.Backlight, want)
	}

	// Explicit off in TOML + CLI brightness flag -> stays nil with a warning.
	act, err = runLoad(
		[]string{"--day-brightness", "50", "--token-file", "/t"},
		nil,
		map[string]string{
			"/etc/hapanel/config.toml": "url = \"https://ha.local\"\n[backlight]\ndevice = \"off\"\n",
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if act.Config.Backlight != nil {
		t.Errorf("Backlight = %+v, want nil", act.Config.Backlight)
	}
	if len(act.Config.Warnings) != 1 {
		t.Errorf("Warnings = %v, want 1 warning", act.Config.Warnings)
	}
}

func TestHelpAndVersionActions(t *testing.T) {
	act, err := runLoad([]string{"--help"}, nil, nil)
	if err != nil || act.Kind != ActionHelp {
		t.Fatalf("help action = %+v, err = %v", act, err)
	}
	for _, want := range []string{
		"--scale",
		"HAPANEL_SCALE_FACTOR",
		"--haptics",
		"--audio",
		"--audio-volume",
		"--audio-mute-at-night",
		"HAPANEL_HAPTICS",
		"HAPANEL_AUDIO",
		"HAPANEL_AUDIO_VOLUME",
		"HAPANEL_AUDIO_MUTE_AT_NIGHT",
	} {
		if !strings.Contains(act.Text, want) {
			t.Errorf("help text missing %q", want)
		}
	}
	act, err = runLoad([]string{"-V"}, nil, nil)
	if err != nil || act.Kind != ActionVersion || !strings.HasPrefix(act.Text, "hapanel ") {
		t.Errorf("version action = %+v, err = %v", act, err)
	}
}

func TestLoadHapticsAndAudioConfig(t *testing.T) {
	baseArgs := []string{"--url", "https://ha.local", "--token-file", "/t"}

	// Defaults: haptics is auto, audio is opt-in (nil).
	act, err := runLoad(baseArgs, nil, nil)
	if err != nil {
		t.Fatalf("defaults unexpected error: %v", err)
	}
	if act.Config.Haptics != (DeviceSelect{Kind: DeviceAuto}) {
		t.Errorf("default Haptics = %+v, want DeviceAuto", act.Config.Haptics)
	}
	if act.Config.Audio != nil {
		t.Errorf("default Audio = %+v, want nil", act.Config.Audio)
	}
	if DefaultAudioVolume != 40 || DefaultAudioDevice != "default" {
		t.Errorf("constants = (%d, %q), want (40, %q)", DefaultAudioVolume, DefaultAudioDevice, "default")
	}

	// Haptics precedence: CLI > Env > TOML > Default.
	tomlHaptics := "url = \"https://ha.local\"\nhaptics = \"/dev/input/event4\"\n"
	act, err = runLoad([]string{"--token-file", "/t"}, nil, map[string]string{"/etc/hapanel/config.toml": tomlHaptics})
	if err != nil {
		t.Fatalf("TOML haptics unexpected error: %v", err)
	}
	if act.Config.Haptics != (DeviceSelect{Kind: DevicePath, Path: "/dev/input/event4"}) {
		t.Errorf("TOML Haptics = %+v, want /dev/input/event4", act.Config.Haptics)
	}

	act, err = runLoad(
		[]string{"--token-file", "/t"},
		map[string]string{"HAPANEL_HAPTICS": "off"},
		map[string]string{"/etc/hapanel/config.toml": tomlHaptics},
	)
	if err != nil {
		t.Fatalf("env haptics unexpected error: %v", err)
	}
	if act.Config.Haptics != (DeviceSelect{Kind: DeviceOff}) {
		t.Errorf("env Haptics = %+v, want DeviceOff", act.Config.Haptics)
	}

	act, err = runLoad(
		[]string{"--token-file", "/t", "--haptics", "/dev/input/event9"},
		map[string]string{"HAPANEL_HAPTICS": "off"},
		map[string]string{"/etc/hapanel/config.toml": tomlHaptics},
	)
	if err != nil {
		t.Fatalf("CLI haptics unexpected error: %v", err)
	}
	if act.Config.Haptics != (DeviceSelect{Kind: DevicePath, Path: "/dev/input/event9"}) {
		t.Errorf("CLI Haptics = %+v, want /dev/input/event9", act.Config.Haptics)
	}

	// Empty [audio] table enables audio with defaults.
	act, err = runLoad(
		[]string{"--token-file", "/t"},
		nil,
		map[string]string{"/etc/hapanel/config.toml": "url = \"https://ha.local\"\n[audio]\n"},
	)
	if err != nil {
		t.Fatalf("empty [audio] unexpected error: %v", err)
	}
	wantDefaultAudio := AudioConfig{Device: "default", Volume: 40, VolumeExplicit: false, MuteAtNight: true}
	if act.Config.Audio == nil || *act.Config.Audio != wantDefaultAudio {
		t.Errorf("empty [audio] = %+v, want %+v", act.Config.Audio, wantDefaultAudio)
	}

	// Opt-in via individual CLI/env settings uses defaults for unspecified fields.
	act, err = runLoad(append(baseArgs, "--audio", "plughw:0,0"), nil, nil)
	if err != nil {
		t.Fatalf("--audio unexpected error: %v", err)
	}
	if want := (AudioConfig{Device: "plughw:0,0", Volume: 40, VolumeExplicit: false, MuteAtNight: true}); act.Config.Audio == nil || *act.Config.Audio != want {
		t.Errorf("--audio = %+v, want %+v", act.Config.Audio, want)
	}

	act, err = runLoad(append(baseArgs, "--audio-volume", "0"), nil, nil)
	if err != nil {
		t.Fatalf("--audio-volume 0 unexpected error: %v", err)
	}
	if want := (AudioConfig{Device: "default", Volume: 0, VolumeExplicit: true, MuteAtNight: true}); act.Config.Audio == nil || *act.Config.Audio != want {
		t.Errorf("--audio-volume 0 = %+v, want %+v", act.Config.Audio, want)
	}

	act, err = runLoad(append(baseArgs, "--audio-mute-at-night", "false"), nil, nil)
	if err != nil {
		t.Fatalf("--audio-mute-at-night unexpected error: %v", err)
	}
	if want := (AudioConfig{Device: "default", Volume: 40, VolumeExplicit: false, MuteAtNight: false}); act.Config.Audio == nil || *act.Config.Audio != want {
		t.Errorf("--audio-mute-at-night = %+v, want %+v", act.Config.Audio, want)
	}

	act, err = runLoad(baseArgs, map[string]string{"HAPANEL_AUDIO_VOLUME": "75"}, nil)
	if err != nil {
		t.Fatalf("HAPANEL_AUDIO_VOLUME unexpected error: %v", err)
	}
	if want := (AudioConfig{Device: "default", Volume: 75, VolumeExplicit: true, MuteAtNight: true}); act.Config.Audio == nil || *act.Config.Audio != want {
		t.Errorf("HAPANEL_AUDIO_VOLUME = %+v, want %+v", act.Config.Audio, want)
	}

	act, err = runLoad(baseArgs, map[string]string{"HAPANEL_AUDIO_MUTE_AT_NIGHT": "off"}, nil)
	if err != nil {
		t.Fatalf("HAPANEL_AUDIO_MUTE_AT_NIGHT unexpected error: %v", err)
	}
	if want := (AudioConfig{Device: "default", Volume: 40, VolumeExplicit: false, MuteAtNight: false}); act.Config.Audio == nil || *act.Config.Audio != want {
		t.Errorf("HAPANEL_AUDIO_MUTE_AT_NIGHT = %+v, want %+v", act.Config.Audio, want)
	}

	// Audio precedence: CLI > Env > TOML.
	tomlAudio := `
url = "https://ha.local"
[audio]
device = "toml-dev"
volume = 25
mute_at_night = false
`
	act, err = runLoad([]string{"--token-file", "/t"}, nil, map[string]string{"/etc/hapanel/config.toml": tomlAudio})
	if err != nil {
		t.Fatalf("TOML audio unexpected error: %v", err)
	}
	if want := (AudioConfig{Device: "toml-dev", Volume: 25, VolumeExplicit: false, MuteAtNight: false}); act.Config.Audio == nil || *act.Config.Audio != want {
		t.Errorf("TOML audio = %+v, want %+v", act.Config.Audio, want)
	}

	act, err = runLoad(
		[]string{"--token-file", "/t"},
		map[string]string{
			"HAPANEL_AUDIO":               "env-dev",
			"HAPANEL_AUDIO_VOLUME":        "55",
			"HAPANEL_AUDIO_MUTE_AT_NIGHT": "true",
		},
		map[string]string{"/etc/hapanel/config.toml": tomlAudio},
	)
	if err != nil {
		t.Fatalf("env audio unexpected error: %v", err)
	}
	if want := (AudioConfig{Device: "env-dev", Volume: 55, VolumeExplicit: true, MuteAtNight: true}); act.Config.Audio == nil || *act.Config.Audio != want {
		t.Errorf("env audio = %+v, want %+v", act.Config.Audio, want)
	}

	act, err = runLoad(
		[]string{"--token-file", "/t", "--audio=cli-dev", "--audio-volume", "85", "--audio-mute-at-night=no"},
		map[string]string{
			"HAPANEL_AUDIO":               "env-dev",
			"HAPANEL_AUDIO_VOLUME":        "55",
			"HAPANEL_AUDIO_MUTE_AT_NIGHT": "true",
		},
		map[string]string{"/etc/hapanel/config.toml": tomlAudio},
	)
	if err != nil {
		t.Fatalf("CLI audio unexpected error: %v", err)
	}
	if want := (AudioConfig{Device: "cli-dev", Volume: 85, VolumeExplicit: true, MuteAtNight: false}); act.Config.Audio == nil || *act.Config.Audio != want {
		t.Errorf("CLI audio = %+v, want %+v", act.Config.Audio, want)
	}

	// Device "off" disables audio; CLI/env volume or mute flags emit a warning.
	tomlAudioOff := "url = \"https://ha.local\"\n[audio]\ndevice = \"off\"\nvolume = 50\n"
	act, err = runLoad([]string{"--token-file", "/t"}, nil, map[string]string{"/etc/hapanel/config.toml": tomlAudioOff})
	if err != nil {
		t.Fatalf("TOML audio off unexpected error: %v", err)
	}
	if act.Config.Audio != nil {
		t.Errorf("TOML audio off = %+v, want nil", act.Config.Audio)
	}
	if len(act.Config.Warnings) != 0 {
		t.Errorf("TOML audio off warnings = %v, want none", act.Config.Warnings)
	}

	for _, tc := range []struct {
		name string
		args []string
		env  map[string]string
	}{
		{"cli volume", []string{"--token-file", "/t", "--audio-volume", "60"}, nil},
		{"cli mute", []string{"--token-file", "/t", "--audio-mute-at-night", "false"}, nil},
		{"env volume", []string{"--token-file", "/t"}, map[string]string{"HAPANEL_AUDIO_VOLUME": "60"}},
		{"env mute", []string{"--token-file", "/t"}, map[string]string{"HAPANEL_AUDIO_MUTE_AT_NIGHT": "false"}},
	} {
		act, err := runLoad(tc.args, tc.env, map[string]string{"/etc/hapanel/config.toml": tomlAudioOff})
		if err != nil {
			t.Fatalf("%s unexpected error: %v", tc.name, err)
		}
		if act.Config.Audio != nil {
			t.Errorf("%s Audio = %+v, want nil", tc.name, act.Config.Audio)
		}
		if len(act.Config.Warnings) != 1 {
			t.Errorf("%s Warnings = %v, want 1 warning", tc.name, act.Config.Warnings)
		}
	}

	// CLI --audio off overrides enabled TOML [audio] without warning when no volume/mute set.
	act, err = runLoad(
		[]string{"--token-file", "/t", "--audio", "off"},
		nil,
		map[string]string{"/etc/hapanel/config.toml": tomlAudio},
	)
	if err != nil {
		t.Fatalf("CLI audio off unexpected error: %v", err)
	}
	if act.Config.Audio != nil {
		t.Errorf("CLI audio off = %+v, want nil", act.Config.Audio)
	}
	if len(act.Config.Warnings) != 0 {
		t.Errorf("CLI audio off warnings = %v, want none", act.Config.Warnings)
	}

	// CLI --audio default overrides TOML device = "off".
	act, err = runLoad(
		[]string{"--token-file", "/t", "--audio", "default"},
		nil,
		map[string]string{"/etc/hapanel/config.toml": tomlAudioOff},
	)
	if err != nil {
		t.Fatalf("CLI audio default override unexpected error: %v", err)
	}
	if want := (AudioConfig{Device: "default", Volume: 50, VolumeExplicit: false, MuteAtNight: true}); act.Config.Audio == nil || *act.Config.Audio != want {
		t.Errorf("CLI audio default override = %+v, want %+v", act.Config.Audio, want)
	}

	// Validation failures: empty devices, out-of-range volume, bad bool, unknown TOML key, missing flag values.
	badArgs := [][]string{
		append(append([]string{}, baseArgs...), "--haptics", ""),
		append(append([]string{}, baseArgs...), "--haptics", "   "),
		append(append([]string{}, baseArgs...), "--haptics"),
		append(append([]string{}, baseArgs...), "--audio", ""),
		append(append([]string{}, baseArgs...), "--audio", "   "),
		append(append([]string{}, baseArgs...), "--audio"),
		append(append([]string{}, baseArgs...), "--audio-volume", "-1"),
		append(append([]string{}, baseArgs...), "--audio-volume", "101"),
		append(append([]string{}, baseArgs...), "--audio-volume", "abc"),
		append(append([]string{}, baseArgs...), "--audio-volume"),
		append(append([]string{}, baseArgs...), "--audio-mute-at-night", "maybe"),
		append(append([]string{}, baseArgs...), "--audio-mute-at-night"),
	}
	for _, args := range badArgs {
		if _, err := runLoad(args, nil, nil); err == nil {
			t.Errorf("expected error for args %v", args)
		}
	}

	badEnvs := []map[string]string{
		{"HAPANEL_AUDIO_VOLUME": "-1"},
		{"HAPANEL_AUDIO_VOLUME": "101"},
		{"HAPANEL_AUDIO_VOLUME": "loud"},
		{"HAPANEL_AUDIO_MUTE_AT_NIGHT": "maybe"},
	}
	for _, env := range badEnvs {
		if _, err := runLoad(baseArgs, env, nil); err == nil {
			t.Errorf("expected error for env %v", env)
		}
	}

	badTOMLs := []string{
		"url = \"https://ha.local\"\nhaptics = \"\"\n",
		"url = \"https://ha.local\"\n[audio]\ndevice = \"\"\n",
		"url = \"https://ha.local\"\n[audio]\ndevice = \"  \"\n",
		"url = \"https://ha.local\"\n[audio]\nvolume = -1\n",
		"url = \"https://ha.local\"\n[audio]\nvolume = 101\n",
		"url = \"https://ha.local\"\n[audio]\nextra = 1\n",
	}
	for _, tomlText := range badTOMLs {
		if _, err := runLoad([]string{"--token-file", "/t"}, nil, map[string]string{"/etc/hapanel/config.toml": tomlText}); err == nil {
			t.Errorf("expected error for TOML %q", tomlText)
		}
	}
}

func TestReadTokenTrimsAndRejectsEmpty(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good")
	empty := filepath.Join(dir, "empty")
	if err := os.WriteFile(good, []byte("  abc123\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(empty, []byte("  \n"), 0o600); err != nil {
		t.Fatal(err)
	}

	tok, err := ReadToken(good)
	if err != nil || tok != "abc123" {
		t.Fatalf("ReadToken(good) = %q, %v; want abc123", tok, err)
	}
	_, err = ReadToken(empty)
	if err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("ReadToken(empty) err = %v, want empty error", err)
	}
}

func TestGPUPrecedenceAndValidation(t *testing.T) {
	baseArgs := []string{"--url", "https://ha.local", "--token-file", "/t"}

	// Default is false.
	act, err := runLoad(baseArgs, nil, nil)
	if err != nil {
		t.Fatalf("default load: %v", err)
	}
	if act.Config.GPU {
		t.Errorf("default GPU = true, want false")
	}

	// TOML enables GPU.
	tomlOn := map[string]string{"/etc/hapanel/config.toml": "url = \"https://ha.local\"\ngpu = true\n"}
	act, err = runLoad([]string{"--token-file", "/t"}, nil, tomlOn)
	if err != nil {
		t.Fatalf("TOML gpu=true: %v", err)
	}
	if !act.Config.GPU {
		t.Errorf("TOML gpu=true: GPU = false, want true")
	}

	// Env overrides TOML.
	act, err = runLoad([]string{"--token-file", "/t"}, map[string]string{"HAPANEL_GPU": "false"}, tomlOn)
	if err != nil {
		t.Fatalf("env HAPANEL_GPU=false: %v", err)
	}
	if act.Config.GPU {
		t.Errorf("env HAPANEL_GPU=false: GPU = true, want false")
	}

	// CLI --gpu overrides env and TOML.
	act, err = runLoad([]string{"--token-file", "/t", "--gpu"}, map[string]string{"HAPANEL_GPU": "0"}, tomlOn)
	if err != nil {
		t.Fatalf("CLI --gpu: %v", err)
	}
	if !act.Config.GPU {
		t.Errorf("CLI --gpu: GPU = false, want true")
	}

	// CLI --gpu=false overrides env HAPANEL_GPU=1.
	act, err = runLoad(append(baseArgs, "--gpu=false"), map[string]string{"HAPANEL_GPU": "1"}, nil)
	if err != nil {
		t.Fatalf("CLI --gpu=false: %v", err)
	}
	if act.Config.GPU {
		t.Errorf("CLI --gpu=false: GPU = true, want false")
	}

	// Reject invalid values in CLI and env.
	if _, err := runLoad(append(baseArgs, "--gpu=maybe"), nil, nil); err == nil {
		t.Errorf("expected error for --gpu=maybe")
	}
	if _, err := runLoad(baseArgs, map[string]string{"HAPANEL_GPU": "maybe"}, nil); err == nil {
		t.Errorf("expected error for HAPANEL_GPU=maybe")
	}
}
