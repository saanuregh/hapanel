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
	if err != nil || act.Kind != ActionHelp || !strings.Contains(act.Text, "--scale") || !strings.Contains(act.Text, "HAPANEL_SCALE_FACTOR") {
		t.Errorf("help action = %+v, err = %v", act, err)
	}
	act, err = runLoad([]string{"-V"}, nil, nil)
	if err != nil || act.Kind != ActionVersion || !strings.HasPrefix(act.Text, "hapanel ") {
		t.Errorf("version action = %+v, err = %v", act, err)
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
