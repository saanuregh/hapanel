package sys

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const wirelessFixture = `Inter-| sta-|   Quality        |   Discarded packets               | Missed | WE
 face | tus | link level noise |  nwid  crypt   frag  retry   misc | beacon | 22
 wlan0: 0000   70.  -18.  -256        0      0      0      0     15        0`

func f32p(v float32) *float32 { return &v }
func u64p(v uint64) *uint64   { return &v }
func u8p(v uint8) *uint8      { return &v }

func findRow(t *testing.T, rows []Row, label string) Row {
	t.Helper()
	for _, r := range rows {
		if r.Label == label {
			return r
		}
	}
	t.Fatalf("row %q not found in %+v", label, rows)
	return Row{}
}

func TestCPUPercentNeedsTwoSamples(t *testing.T) {
	var sampler Sampler
	first := writeTree(t, map[string]string{
		"proc/stat": "cpu  7926 2 11242 2609431 660 3166 1178 0 0 0\ncpu0 1 2 3 4 5 6 7 8 0 0",
	})
	if got := sampler.Sample(first).CPUPercent; got != nil {
		t.Fatalf("first sample CPUPercent = %v, want nil", *got)
	}

	// +100 busy (user 50, system 30, irq 20), +300 idle/iowait, guest columns ignored.
	second := writeTree(t, map[string]string{
		"proc/stat": "cpu  7976 2 11272 2609631 760 3186 1178 0 999 999",
	})
	got := sampler.Sample(second).CPUPercent
	if got == nil || *got != 25.0 {
		t.Fatalf("second sample CPUPercent = %v, want 25.0", got)
	}
	if got := sampler.Sample(second).CPUPercent; got != nil {
		t.Fatalf("unchanged sample CPUPercent = %v, want nil", *got)
	}
}

func TestReadsMemoryTemperatureWiFiUptimeAndAppMemory(t *testing.T) {
	root := writeTree(t, map[string]string{
		"proc/meminfo":                           "MemTotal:        5658688 kB\nMemFree:          100000 kB\nMemAvailable:    4990440 kB",
		"sys/class/thermal/thermal_zone0/type":   "cpu0-thermal",
		"sys/class/thermal/thermal_zone0/temp":   "41100",
		"sys/class/thermal/thermal_zone1/type":   "cpu7-thermal",
		"sys/class/thermal/thermal_zone1/temp":   "59100",
		"sys/class/thermal/thermal_zone2/type":   "gpu-top-thermal",
		"sys/class/thermal/thermal_zone2/temp":   "86800",
		"sys/class/thermal/thermal_zone3/type":   "qcom-battery",
		"sys/class/thermal/thermal_zone3/temp":   "97500",
		"sys/class/thermal/cooling_device0/type": "cpu",
		"proc/net/wireless":                      wirelessFixture,
		"proc/uptime":                            "3294.75 26094.40",
		"proc/self/status":                       "Name:\tpanel\nVmRSS:\t   19876 kB\nThreads:\t4",
	})
	var sampler Sampler
	s := sampler.Sample(root)
	if s.MemoryTotalMiB == nil || *s.MemoryTotalMiB != 5526 {
		t.Errorf("MemoryTotalMiB = %v, want 5526", s.MemoryTotalMiB)
	}
	if s.MemoryUsedMiB == nil || *s.MemoryUsedMiB != 652 {
		t.Errorf("MemoryUsedMiB = %v, want 652", s.MemoryUsedMiB)
	}
	if s.CPUCelsius == nil || *s.CPUCelsius != 59.1 {
		t.Errorf("CPUCelsius = %v, want 59.1", s.CPUCelsius)
	}
	if s.WiFiPercent == nil || *s.WiFiPercent != 100 {
		t.Errorf("WiFiPercent = %v, want 100", s.WiFiPercent)
	}
	if s.UptimeSeconds == nil || *s.UptimeSeconds != 3294 {
		t.Errorf("UptimeSeconds = %v, want 3294", s.UptimeSeconds)
	}
	if s.AppMemoryMiB == nil || *s.AppMemoryMiB != 19 {
		t.Errorf("AppMemoryMiB = %v, want 19", s.AppMemoryMiB)
	}
}

func TestWiFiQualityScalesToSeventy(t *testing.T) {
	half := strings.Replace(wirelessFixture, "70.", "35.", 1)
	root := writeTree(t, map[string]string{"proc/net/wireless": half})
	var sampler Sampler
	if got := sampler.Sample(root).WiFiPercent; got == nil || *got != 50 {
		t.Errorf("WiFiPercent = %v, want 50", got)
	}

	lines := strings.Split(wirelessFixture, "\n")
	headerOnly := strings.Join(lines[:2], "\n")
	root2 := writeTree(t, map[string]string{"proc/net/wireless": headerOnly})
	var sampler2 Sampler
	if got := sampler2.Sample(root2).WiFiPercent; got != nil {
		t.Errorf("header-only WiFiPercent = %v, want nil", *got)
	}
}

func TestMissingOrMalformedFilesGiveNil(t *testing.T) {
	root := writeTree(t, map[string]string{
		"proc/stat":    "cpu  x y",
		"proc/uptime":  "soon",
		"proc/meminfo": "MemTotal: lots kB",
	})
	var sampler Sampler
	sampler.Sample(root)
	if got := sampler.Sample(root); !reflect.DeepEqual(got, Stats{}) {
		t.Errorf("malformed stats = %+v, want zero Stats", got)
	}
	var sampler2 Sampler
	if got := sampler2.Sample("/nonexistent/panel"); !reflect.DeepEqual(got, Stats{}) {
		t.Errorf("nonexistent stats = %+v, want zero Stats", got)
	}
}

func TestRowsFormatEachValue(t *testing.T) {
	stats := Stats{
		CPUPercent:     f32p(12.4),
		MemoryUsedMiB:  u64p(640),
		MemoryTotalMiB: u64p(5526),
		CPUCelsius:     f32p(43.4),
		WiFiPercent:    u8p(100),
		UptimeSeconds:  u64p(42*60 + 5),
		AppMemoryMiB:   u64p(19),
	}
	bat := &Battery{Percent: 79, Charging: true, Celsius: f32p(38.0)}
	rows := Rows(stats, bat, true)

	wantLabels := []string{"CPU", "Memory", "CPU temperature", "Wi-Fi", "Uptime", "Battery", "This app"}
	gotLabels := make([]string, len(rows))
	for i, r := range rows {
		gotLabels[i] = r.Label
	}
	if !reflect.DeepEqual(gotLabels, wantLabels) {
		t.Fatalf("labels = %v, want %v", gotLabels, wantLabels)
	}
	checks := map[string]string{
		"CPU":             "12%",
		"Memory":          "640 / 5,526 MiB",
		"CPU temperature": "43°C",
		"Wi-Fi":           "100%",
		"Uptime":          "42 min",
		"Battery":         BatteryText(bat),
		"This app":        "19 MiB",
	}
	for label, want := range checks {
		if got := findRow(t, rows, label).Value; got != want {
			t.Errorf("%s = %q, want %q", label, got, want)
		}
	}
}

func TestUptimeFormatsEachRange(t *testing.T) {
	cases := []struct {
		sec  uint64
		want string
	}{
		{59, "0 min"},
		{3294, "54 min"},
		{3600 + 23*60, "1 h 23 min"},
		{3*86400 + 4*3600 + 59, "3 d 4 h"},
	}
	for _, tc := range cases {
		rows := Rows(Stats{UptimeSeconds: u64p(tc.sec)}, nil, false)
		if got := findRow(t, rows, "Uptime").Value; got != tc.want {
			t.Errorf("uptime(%d) = %q, want %q", tc.sec, got, tc.want)
		}
	}
}

func TestRowsWithoutValuesShowDashAndOmitBatteryWhenAbsent(t *testing.T) {
	withBat := Rows(Stats{}, nil, true)
	if len(withBat) != 7 {
		t.Fatalf("len(withBat) = %d, want 7", len(withBat))
	}
	for _, r := range withBat {
		if r.Value != "\u2014" {
			t.Errorf("row %q value = %q, want em-dash", r.Label, r.Value)
		}
	}

	withoutBat := Rows(Stats{}, nil, false)
	if len(withoutBat) != 6 {
		t.Fatalf("len(withoutBat) = %d, want 6", len(withoutBat))
	}
	for _, r := range withoutBat {
		if r.Label == "Battery" {
			t.Errorf("unexpected Battery row when hasBattery=false")
		}
	}
}

func TestThermalDetectionFallsBackToSoCAndHwmon(t *testing.T) {
	tier2 := writeTree(t, map[string]string{
		"sys/class/thermal/thermal_zone0/type": "gpu-thermal",
		"sys/class/thermal/thermal_zone0/temp": "90000",
		"sys/class/thermal/thermal_zone1/type": "soc-thermal",
		"sys/class/thermal/thermal_zone1/temp": "51200",
	})
	var s2 Sampler
	if got := s2.Sample(tier2).CPUCelsius; got == nil || *got != 51.2 {
		t.Errorf("tier2 CPUCelsius = %v, want 51.2", got)
	}

	tier3 := writeTree(t, map[string]string{
		"sys/class/hwmon/hwmon0/name":        "nvme",
		"sys/class/hwmon/hwmon0/temp1_input": "80000",
		"sys/class/hwmon/hwmon1/name":        "k10temp",
		"sys/class/hwmon/hwmon1/temp1_input": "62500",
		"sys/class/hwmon/hwmon1/temp2_input": "64000",
	})
	var s3 Sampler
	if got := s3.Sample(tier3).CPUCelsius; got == nil || *got != 64.0 {
		t.Errorf("tier3 CPUCelsius = %v, want 64.0", got)
	}
}

func TestEveryIconIsInAssetsIconsTxt(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "assets", "icons.txt"))
	if err != nil {
		t.Fatalf("read assets/icons.txt: %v", err)
	}
	icons := make(map[string]struct{})
	for line := range strings.SplitSeq(string(data), "\n") {
		if name, _, ok := strings.Cut(line, " "); ok && name != "" {
			icons[name] = struct{}{}
		}
	}

	wifiVals := []*uint8{nil, u8p(0), u8p(15), u8p(40), u8p(60), u8p(90)}
	batVals := []*Battery{nil, {Percent: 10, Charging: false}, {Percent: 50, Charging: true}}
	for _, wifi := range wifiVals {
		for _, bat := range batVals {
			for _, r := range Rows(Stats{WiFiPercent: wifi, CPUCelsius: f32p(80.0)}, bat, true) {
				if _, ok := icons[r.Icon]; !ok {
					t.Errorf("icon %q not found in assets/icons.txt", r.Icon)
				}
			}
		}
	}
}

func TestReadingsWorthNoticingAreTinted(t *testing.T) {
	tone := func(s Stats, b *Battery, label string) StatTone {
		return findRow(t, Rows(s, b, true), label).Tone
	}
	if got := tone(Stats{CPUCelsius: f32p(65.0)}, nil, "CPU temperature"); got != StatTonePlain {
		t.Errorf("65C tone = %v, want Plain", got)
	}
	if got := tone(Stats{CPUCelsius: f32p(72.0)}, nil, "CPU temperature"); got != StatToneWarn {
		t.Errorf("72C tone = %v, want Warn", got)
	}
	if got := tone(Stats{CPUCelsius: f32p(88.0)}, nil, "CPU temperature"); got != StatToneBad {
		t.Errorf("88C tone = %v, want Bad", got)
	}
	if got := tone(Stats{}, &Battery{Percent: 15, Charging: true}, "Battery"); got != StatToneGood {
		t.Errorf("charging 15%% tone = %v, want Good", got)
	}
	if got := tone(Stats{}, &Battery{Percent: 15, Charging: false}, "Battery"); got != StatToneWarn {
		t.Errorf("discharging 15%% tone = %v, want Warn", got)
	}
	if got := tone(Stats{}, &Battery{Percent: 60, Charging: false}, "Battery"); got != StatTonePlain {
		t.Errorf("discharging 60%% tone = %v, want Plain", got)
	}
	if got := tone(Stats{WiFiPercent: u8p(20)}, nil, "Wi-Fi"); got != StatToneWarn {
		t.Errorf("wifi 20%% tone = %v, want Warn", got)
	}
	if got := tone(Stats{WiFiPercent: u8p(70)}, nil, "Wi-Fi"); got != StatTonePlain {
		t.Errorf("wifi 70%% tone = %v, want Plain", got)
	}
}

func TestBatteryTextAndDiscoveryAndReading(t *testing.T) {
	if got := BatteryText(&Battery{Percent: 64, Charging: true, Celsius: f32p(38.0)}); got != "64%  38°C" {
		t.Errorf("BatteryText = %q", got)
	}
	if got := BatteryText(&Battery{Percent: 100, Charging: false, Celsius: f32p(37.6)}); got != "100%  38°C" {
		t.Errorf("BatteryText = %q", got)
	}
	if got := BatteryText(&Battery{Percent: 7}); got != "7%" {
		t.Errorf("BatteryText = %q", got)
	}
	if got := BatteryText(nil); got != "" {
		t.Errorf("BatteryText(nil) = %q", got)
	}

	dir1 := writeTree(t, map[string]string{"capacity": "64", "status": "Charging", "temp": "380"})
	got1 := ReadBattery(dir1)
	if got1 == nil || got1.Percent != 64 || !got1.Charging || got1.Celsius == nil || *got1.Celsius != 38.0 {
		t.Errorf("ReadBattery(dir1) = %+v", got1)
	}

	dir2 := writeTree(t, map[string]string{"capacity": "81", "status": "Discharging"})
	got2 := ReadBattery(dir2)
	if got2 == nil || got2.Percent != 81 || got2.Charging || got2.Celsius != nil {
		t.Errorf("ReadBattery(dir2) = %+v", got2)
	}

	dir3 := writeTree(t, map[string]string{"status": "Full", "temp": "300"})
	if got := ReadBattery(dir3); got != nil {
		t.Errorf("ReadBattery(missing capacity) = %+v, want nil", got)
	}
	if got := ReadBattery("/nonexistent/panel"); got != nil {
		t.Errorf("ReadBattery(nonexistent) = %+v, want nil", got)
	}

	// Charging requires current_now > 0 when present.
	held := writeTree(t, map[string]string{"capacity": "79", "status": "Charging", "current_now": "-300000"})
	if got := ReadBattery(held); got == nil || got.Charging {
		t.Errorf("ReadBattery(held) = %+v, want Charging=false", got)
	}
	charging := writeTree(t, map[string]string{"capacity": "60", "status": "Charging", "current_now": "900000"})
	if got := ReadBattery(charging); got == nil || !got.Charging {
		t.Errorf("ReadBattery(charging) = %+v, want Charging=true", got)
	}

	// DiscoverBattery skips Mains and Device-scoped peripherals.
	root := writeTree(t, map[string]string{
		"sys/class/power_supply/AC/type":            "Mains",
		"sys/class/power_supply/hid-mouse/type":     "Battery",
		"sys/class/power_supply/hid-mouse/scope":    "Device",
		"sys/class/power_supply/hid-mouse/capacity": "90",
		"sys/class/power_supply/BAT0/type":          "Battery",
		"sys/class/power_supply/BAT0/scope":         "System",
		"sys/class/power_supply/BAT0/capacity":      "75",
	})
	want := filepath.Join(root, "sys/class/power_supply/BAT0")
	if got := DiscoverBattery(root); got != want {
		t.Errorf("DiscoverBattery = %q, want %q", got, want)
	}
	none := writeTree(t, map[string]string{"sys/class/power_supply/AC/type": "Mains"})
	if got := DiscoverBattery(none); got != "" {
		t.Errorf("DiscoverBattery(none) = %q, want empty", got)
	}
}
