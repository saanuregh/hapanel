package sys

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Battery holds a Linux power_supply battery reading.
type Battery struct {
	Percent  uint8
	Charging bool
	Celsius  *float32
}

// DiscoverBattery scans <root>/sys/class/power_supply/* sorted by name for the
// first system battery (type == "Battery", scope != "Device" to ignore
// Bluetooth peripherals, readable capacity). Returns "" when none is found.
func DiscoverBattery(root string) string {
	dir := filepath.Join(root, "sys", "class", "power_supply")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		p := filepath.Join(dir, entry.Name())
		kind, ok := readSysFile(p, "type")
		if !ok || strings.TrimSpace(kind) != "Battery" {
			continue
		}
		if scope, ok := readSysFile(p, "scope"); ok && strings.TrimSpace(scope) == "Device" {
			continue
		}
		capRaw, ok := readSysFile(p, "capacity")
		if !ok {
			continue
		}
		if _, err := strconv.ParseUint(strings.TrimSpace(capRaw), 10, 8); err != nil {
			continue
		}
		return p
	}
	return ""
}

// ReadBattery reads a Linux power-supply directory; returns nil when capacity
// cannot be read.
func ReadBattery(dir string) *Battery {
	capRaw, ok := readSysFile(dir, "capacity")
	if !ok {
		return nil
	}
	pct, err := strconv.ParseUint(strings.TrimSpace(capRaw), 10, 8)
	if err != nil {
		return nil
	}

	// A battery's current is negative while discharging. Some fuel gauges still
	// report "Charging" while a charge limit has switched USB input off, so
	// current decides when present.
	flowingIn := true
	if curRaw, ok := readSysFile(dir, "current_now"); ok {
		if cur, err := strconv.ParseInt(strings.TrimSpace(curRaw), 10, 64); err == nil {
			flowingIn = cur > 0
		}
	}
	status, _ := readSysFile(dir, "status")
	charging := flowingIn && strings.TrimSpace(status) == "Charging"

	// The kernel reports tenths of a degree.
	var celsius *float32
	if tempRaw, ok := readSysFile(dir, "temp"); ok {
		if tenths, err := strconv.ParseFloat(strings.TrimSpace(tempRaw), 32); err == nil {
			c := float32(tenths) / 10.0
			celsius = &c
		}
	}

	return &Battery{
		Percent:  uint8(pct),
		Charging: charging,
		Celsius:  celsius,
	}
}

// BatteryText formats a battery reading; empty when battery is nil.
func BatteryText(battery *Battery) string {
	if battery == nil {
		return ""
	}
	text := fmt.Sprintf("%d%%", battery.Percent)
	if battery.Celsius != nil {
		text += fmt.Sprintf("  %.0f°C", *battery.Celsius)
	}
	return text
}
