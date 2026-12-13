package sys

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestFadeMovesEvenlyAndEndsOnTarget(t *testing.T) {
	if got := Fade(400, 160, 4); !reflect.DeepEqual(got, []uint32{340, 280, 220, 160}) {
		t.Errorf("Fade(400, 160, 4) = %v", got)
	}
	if got := Fade(160, 410, 2); !reflect.DeepEqual(got, []uint32{285, 410}) {
		t.Errorf("Fade(160, 410, 2) = %v", got)
	}
	if got := Fade(300, 300, 3); !reflect.DeepEqual(got, []uint32{300, 300, 300}) {
		t.Errorf("Fade(300, 300, 3) = %v", got)
	}
}

func TestTargetLevelClampsNonzeroToAtLeastOne(t *testing.T) {
	cases := []struct {
		max     uint32
		percent uint8
		want    uint32
	}{
		{4095, 10, 410},
		{4095, 4, 164},
		{10, 4, 1},
		{10, 0, 0},
		{31, 100, 31},
	}
	for _, tc := range cases {
		if got := TargetLevel(tc.max, tc.percent); got != tc.want {
			t.Errorf("TargetLevel(%d, %d) = %d, want %d", tc.max, tc.percent, got, tc.want)
		}
	}
}

func TestOpenBacklightRequiresPositiveMax(t *testing.T) {
	good := writeTree(t, map[string]string{"max_brightness": "4095"})
	if bl := OpenBacklight(good); bl == nil || bl.Max() != 4095 {
		t.Errorf("OpenBacklight(good) = %+v, want max 4095", bl)
	}
	zero := writeTree(t, map[string]string{"max_brightness": "0"})
	if bl := OpenBacklight(zero); bl != nil {
		t.Errorf("OpenBacklight(zero) = %+v, want nil", bl)
	}
	empty := t.TempDir()
	if bl := OpenBacklight(empty); bl != nil {
		t.Errorf("OpenBacklight(empty) = %+v, want nil", bl)
	}
}

func TestDiscoverBacklightPicksFirstWritableSortedAndHintsWhenUnwritable(t *testing.T) {
	tree := writeTree(t, map[string]string{
		"sys/class/backlight/a_zero/max_brightness":  "0",
		"sys/class/backlight/a_zero/brightness":      "0",
		"sys/class/backlight/b_panel/max_brightness": "100",
		"sys/class/backlight/b_panel/brightness":     "50",
		"sys/class/backlight/c_other/max_brightness": "255",
		"sys/class/backlight/c_other/brightness":     "100",
	})
	got, err := DiscoverBacklight(tree)
	if err != nil {
		t.Fatalf("DiscoverBacklight unexpected error: %v", err)
	}
	want := filepath.Join(tree, "sys/class/backlight/b_panel")
	if got != want {
		t.Errorf("DiscoverBacklight = %q, want %q", got, want)
	}

	ro := writeTree(t, map[string]string{
		"sys/class/backlight/panel/max_brightness": "100",
		"sys/class/backlight/panel/brightness":     "50",
	})
	bfile := filepath.Join(ro, "sys/class/backlight/panel/brightness")
	if err := os.Chmod(bfile, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(bfile, 0o644) })

	if os.Geteuid() == 0 {
		t.Skip("root ignores 0444 permissions")
	}
	_, err = DiscoverBacklight(ro)
	if err == nil || !strings.Contains(err.Error(), "video") || !strings.Contains(err.Error(), "contrib/99-hapanel-backlight.rules") {
		t.Errorf("DiscoverBacklight(ro) err = %v, want video + rules hint", err)
	}
}

func TestBacklightFadeToWritesTargetAndCancelsCleanly(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"max_brightness": "100",
		"brightness":     "100",
	})
	bl := OpenBacklight(dir)
	if bl == nil {
		t.Fatal("OpenBacklight returned nil")
	}
	bl.stepInterval = time.Millisecond
	defer bl.Close()

	bl.FadeTo(20)
	// Wait for the 20-step fade at 1ms/step to finish.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		raw, _ := os.ReadFile(filepath.Join(dir, "brightness"))
		if strings.TrimSpace(string(raw)) == "20" {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "brightness"))
	t.Fatalf("brightness = %q, want 20", string(raw))
}
