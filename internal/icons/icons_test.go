package icons

import "testing"

func TestEveryListedIconIsPrivateUseGlyph(t *testing.T) {
	load()
	if len(table) <= 7000 {
		t.Fatalf("got %d icons, want > 7000", len(table))
	}
	for _, e := range table {
		if e.r < 0xF0000 || e.r > 0xFFFFD {
			t.Fatalf("icon %q has out-of-range rune U+%X", e.name, e.r)
		}
	}
	if g, ok := Glyph("mdi:fan"); !ok || g != "\U000F0210" {
		t.Fatalf("Glyph(mdi:fan) = (%q, %v), want U+F0210", g, ok)
	}
	if g, ok := Glyph("fan"); !ok || g != "\U000F0210" {
		t.Fatalf("Glyph(fan) = (%q, %v), want U+F0210", g, ok)
	}
	if g, ok := Glyph("mdi:not-an-icon"); ok || g != "" {
		t.Fatalf("Glyph(mdi:not-an-icon) = (%q, %v), want false", g, ok)
	}
}

func TestForEntityFallbackChain(t *testing.T) {
	if got := ForEntity("sensor.t", "", "21", "", "temperature"); got != Named("thermometer") {
		t.Fatalf("temp sensor = %q, want thermometer", got)
	}
	if got := ForEntity("sensor.t", "mdi:leaf", "21", "", "temperature"); got != Named("leaf") {
		t.Fatalf("configured leaf = %q, want leaf", got)
	}
	if got := ForEntity("sensor.t", "mdi:unknown-thing", "21", "", "temperature"); got != Named("thermometer") {
		t.Fatalf("unknown configured = %q, want thermometer", got)
	}
	if got := ForEntity("switch.x", "", "on", "mdi:fire", ""); got != Named("fire") {
		t.Fatalf("entity attr icon = %q, want fire", got)
	}
	if got := ForEntity("light.a", "", "on", "", ""); got != Named("lightbulb") {
		t.Fatalf("light = %q, want lightbulb", got)
	}
	if got := ForEntity("light.a", "", "", "", ""); got != Named("lightbulb") {
		t.Fatalf("light empty state = %q, want lightbulb", got)
	}
	if got := ForEntity("fan.a", "", "off", "", ""); got != Named("fan-off") {
		t.Fatalf("fan off = %q, want fan-off", got)
	}
	if got := ForEntity("binary_sensor.d", "", "on", "", "door"); got != Named("door-open") {
		t.Fatalf("door open = %q, want door-open", got)
	}
	if got := ForEntity("weather.home", "", "rainy", "", ""); got != Named("weather-rainy") {
		t.Fatalf("weather = %q, want weather-rainy", got)
	}
	if got := Condition("partlycloudy", true); got != Named("weather-night-partly-cloudy") {
		t.Fatalf("partlycloudy night = %q", got)
	}
	if got := Condition("bogus", false); got != Named("alert-circle-outline") {
		t.Fatalf("bogus condition = %q", got)
	}
}
