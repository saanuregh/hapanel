package sys

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// StatTone controls the accent color of a host stats tile.
type StatTone int

const (
	StatTonePlain StatTone = iota
	StatToneGood
	StatToneWarn
	StatToneBad
)

// Stats holds one host stats sample.
type Stats struct {
	CPUPercent     *float32
	MemoryUsedMiB  *uint64
	MemoryTotalMiB *uint64
	CPUCelsius     *float32
	WiFiPercent    *uint8
	UptimeSeconds  *uint64
	AppMemoryMiB   *uint64
}

// Row is a formatted tile for the "Panel stats" page.
type Row struct {
	Label string
	Value string
	// Icon is a name from assets/icons.txt.
	Icon string
	// Tone colors only readings worth noticing.
	Tone StatTone
}

// Sampler keeps the previous /proc/stat reading so CPU use covers the time
// between samples, and caches CPU thermal zone paths once discovered.
type Sampler struct {
	hasPrev      bool
	prevBusy     uint64
	prevTotal    uint64
	zonesScanned bool
	cpuZones     []string
}

// Sample reads host metrics under root ("/" in production; temp dir in tests).
func (s *Sampler) Sample(root string) Stats {
	memUsed, memTotal := readMemory(root)
	if !s.zonesScanned {
		s.cpuZones = discoverCPUZones(root)
		s.zonesScanned = true
	}
	return Stats{
		CPUPercent:     s.cpuPercent(root),
		MemoryUsedMiB:  memUsed,
		MemoryTotalMiB: memTotal,
		CPUCelsius:     readCPUCelsius(s.cpuZones),
		WiFiPercent:    readWiFiPercent(root),
		UptimeSeconds:  readUptimeSeconds(root),
		AppMemoryMiB:   readAppMemoryMiB(root),
	}
}

func (s *Sampler) cpuPercent(root string) *float32 {
	busy, total, ok := readCPUJiffies(root)
	oldHas, oldBusy, oldTotal := s.hasPrev, s.prevBusy, s.prevTotal
	s.hasPrev, s.prevBusy, s.prevTotal = ok, busy, total
	if !ok || !oldHas || total <= oldTotal {
		return nil
	}
	dt := total - oldTotal
	var db uint64
	if busy > oldBusy {
		db = busy - oldBusy
	}
	pct := 100.0 * float32(db) / float32(dt)
	return &pct
}

// readCPUJiffies returns busy and total jiffies; guest time is omitted because
// user and nice already include it.
func readCPUJiffies(root string) (busy, total uint64, ok bool) {
	text, ok := readSysFile(root, "proc/stat")
	if !ok {
		return 0, 0, false
	}
	for line := range strings.SplitSeq(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "cpu" {
			continue
		}
		rest := fields[1:]
		if len(rest) > 8 {
			rest = rest[:8]
		}
		if len(rest) < 5 {
			return 0, 0, false
		}
		var vals [8]uint64
		for i, f := range rest {
			v, err := strconv.ParseUint(f, 10, 64)
			if err != nil {
				return 0, 0, false
			}
			vals[i] = v
			total += v
		}
		return total - vals[3] - vals[4], total, true
	}
	return 0, 0, false
}

func kilobytes(text, key string) (uint64, bool) {
	prefix := key + ":"
	for line := range strings.SplitSeq(text, "\n") {
		rest, ok := strings.CutPrefix(line, prefix)
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			return 0, false
		}
		v, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			return 0, false
		}
		return v, true
	}
	return 0, false
}

func readMemory(root string) (usedMiB, totalMiB *uint64) {
	text, ok := readSysFile(root, "proc/meminfo")
	if !ok {
		return nil, nil
	}
	total, hasTotal := kilobytes(text, "MemTotal")
	avail, hasAvail := kilobytes(text, "MemAvailable")
	if hasTotal {
		t := total / 1024
		totalMiB = &t
		if hasAvail {
			var diff uint64
			if total > avail {
				diff = total - avail
			}
			u := diff / 1024
			usedMiB = &u
		}
	}
	return usedMiB, totalMiB
}

// discoverCPUZones finds CPU temperature files across thermal zones and hwmon
// in 3 priority tiers:
//  1. thermal_zone* whose type starts with "cpu" or equals "x86_pkg_temp" / "tcpu"
//  2. thermal_zone* with "soc-thermal", "soc_thermal", "pkg-temp-0", or "acpitz"
//  3. hwmon* named "coretemp", "k10temp", "zenpower", or "cpu_thermal" (temp*_input)
func discoverCPUZones(root string) []string {
	thermalDir := filepath.Join(root, "sys", "class", "thermal")
	if entries, err := os.ReadDir(thermalDir); err == nil {
		var tier1, tier2 []string
		for _, entry := range entries {
			if !strings.HasPrefix(entry.Name(), "thermal_zone") {
				continue
			}
			zone := filepath.Join(thermalDir, entry.Name())
			kindRaw, ok := readSysFile(zone, "type")
			if !ok {
				continue
			}
			kind := strings.ToLower(strings.TrimSpace(kindRaw))
			if strings.HasPrefix(kind, "cpu") || kind == "x86_pkg_temp" || kind == "tcpu" {
				tier1 = append(tier1, filepath.Join(zone, "temp"))
			} else if kind == "soc-thermal" || kind == "soc_thermal" || kind == "pkg-temp-0" || kind == "acpitz" {
				tier2 = append(tier2, filepath.Join(zone, "temp"))
			}
		}
		if len(tier1) > 0 {
			return tier1
		}
		if len(tier2) > 0 {
			return tier2
		}
	}

	hwmonDir := filepath.Join(root, "sys", "class", "hwmon")
	entries, err := os.ReadDir(hwmonDir)
	if err != nil {
		return nil
	}
	var hwmonTemps []string
	for _, entry := range entries {
		dir := filepath.Join(hwmonDir, entry.Name())
		nameRaw, ok := readSysFile(dir, "name")
		if !ok {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(nameRaw))
		if name != "coretemp" && name != "k10temp" && name != "zenpower" && name != "cpu_thermal" {
			continue
		}
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, f := range files {
			fname := f.Name()
			if strings.HasPrefix(fname, "temp") && strings.HasSuffix(fname, "_input") {
				hwmonTemps = append(hwmonTemps, filepath.Join(dir, fname))
			}
		}
	}
	return hwmonTemps
}

func readCPUCelsius(tempFiles []string) *float32 {
	hasMax := false
	var maxMilli int64
	for _, path := range tempFiles {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		v, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
		if err != nil {
			continue
		}
		if !hasMax || v > maxMilli {
			maxMilli = v
			hasMax = true
		}
	}
	if !hasMax {
		return nil
	}
	c := float32(maxMilli) / 1000.0
	return &c
}

func readWiFiPercent(root string) *uint8 {
	text, ok := readSysFile(root, "proc/net/wireless")
	if !ok {
		return nil
	}
	for line := range strings.SplitSeq(text, "\n") {
		name, rest, ok := strings.Cut(line, ":")
		if !ok || strings.ContainsRune(name, '|') || strings.TrimSpace(name) == "lo" {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) < 2 {
			return nil
		}
		q, err := strconv.ParseFloat(strings.TrimRight(fields[1], "."), 64)
		if err != nil {
			return nil
		}
		pct := q / 70.0 * 100.0
		if pct < 0 {
			pct = 0
		} else if pct > 100 {
			pct = 100
		}
		v := uint8(math.Round(pct))
		return &v
	}
	return nil
}

func readUptimeSeconds(root string) *uint64 {
	text, ok := readSysFile(root, "proc/uptime")
	if !ok {
		return nil
	}
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return nil
	}
	s, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || math.IsNaN(s) || math.IsInf(s, 0) || s < 0 {
		return nil
	}
	v := uint64(s)
	return &v
}

func readAppMemoryMiB(root string) *uint64 {
	text, ok := readSysFile(root, "proc/self/status")
	if !ok {
		return nil
	}
	kb, ok := kilobytes(text, "VmRSS")
	if !ok {
		return nil
	}
	mib := kb / 1024
	return &mib
}

func formatThousands(value uint64) string {
	digits := strconv.FormatUint(value, 10)
	var b strings.Builder
	b.Grow(len(digits) + len(digits)/3)
	for i := 0; i < len(digits); i++ {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteByte(digits[i])
	}
	return b.String()
}

func formatDuration(seconds uint64) string {
	days := seconds / 86400
	hours := (seconds / 3600) % 24
	minutes := (seconds / 60) % 60
	if days > 0 {
		return fmt.Sprintf("%d d %d h", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("%d h %d min", hours, minutes)
	}
	return fmt.Sprintf("%d min", minutes)
}

const (
	cpuWarm    float32 = 70.0
	cpuHot     float32 = 85.0
	batteryLow uint8   = 20
	wifiWeak   uint8   = 30
	emDash             = "\u2014"
)

// Rows formats sampled host stats and optional battery info into display tiles.
func Rows(stats Stats, battery *Battery, hasBattery bool) []Row {
	memValue := emDash
	if stats.MemoryUsedMiB != nil && stats.MemoryTotalMiB != nil {
		memValue = fmt.Sprintf("%s / %s MiB", formatThousands(*stats.MemoryUsedMiB), formatThousands(*stats.MemoryTotalMiB))
	}

	tempTone := StatTonePlain
	tempValue := emDash
	if stats.CPUCelsius != nil {
		c := *stats.CPUCelsius
		tempValue = fmt.Sprintf("%.0f°C", c)
		switch {
		case c >= cpuHot:
			tempTone = StatToneBad
		case c >= cpuWarm:
			tempTone = StatToneWarn
		}
	}
	tempIcon := "thermometer"
	if tempTone != StatTonePlain {
		tempIcon = "thermometer-alert"
	}

	batIcon := "battery"
	batTone := StatTonePlain
	if battery != nil {
		switch {
		case battery.Charging:
			batIcon = "battery-charging"
			batTone = StatToneGood
		case battery.Percent <= batteryLow:
			batIcon = "battery-alert-variant-outline"
			batTone = StatToneWarn
		}
	}

	wifiIcon := "wifi-off"
	wifiTone := StatTonePlain
	wifiValue := emDash
	if stats.WiFiPercent != nil {
		p := *stats.WiFiPercent
		wifiValue = fmt.Sprintf("%d%%", p)
		switch {
		case p >= 80:
			wifiIcon = "wifi-strength-4"
		case p >= 55:
			wifiIcon = "wifi-strength-3"
		case p >= wifiWeak:
			wifiIcon = "wifi-strength-2"
		case p >= 10:
			wifiIcon = "wifi-strength-1"
		default:
			wifiIcon = "wifi-strength-outline"
		}
		if p < wifiWeak {
			wifiTone = StatToneWarn
		}
	}

	cpuValue := emDash
	if stats.CPUPercent != nil {
		cpuValue = fmt.Sprintf("%.0f%%", *stats.CPUPercent)
	}

	uptimeValue := emDash
	if stats.UptimeSeconds != nil {
		uptimeValue = formatDuration(*stats.UptimeSeconds)
	}

	appMemValue := emDash
	if stats.AppMemoryMiB != nil {
		appMemValue = fmt.Sprintf("%s MiB", formatThousands(*stats.AppMemoryMiB))
	}

	rows := make([]Row, 0, 7)
	rows = append(rows,
		Row{Label: "CPU", Value: cpuValue, Icon: "gauge", Tone: StatTonePlain},
		Row{Label: "Memory", Value: memValue, Icon: "memory", Tone: StatTonePlain},
		Row{Label: "CPU temperature", Value: tempValue, Icon: tempIcon, Tone: tempTone},
		Row{Label: "Wi-Fi", Value: wifiValue, Icon: wifiIcon, Tone: wifiTone},
		Row{Label: "Uptime", Value: uptimeValue, Icon: "timer-outline", Tone: StatTonePlain},
	)
	if hasBattery {
		batValue := BatteryText(battery)
		if batValue == "" {
			batValue = emDash
		}
		rows = append(rows, Row{Label: "Battery", Value: batValue, Icon: batIcon, Tone: batTone})
	}
	rows = append(rows, Row{Label: "This app", Value: appMemValue, Icon: "application-outline", Tone: StatTonePlain})
	return rows
}
