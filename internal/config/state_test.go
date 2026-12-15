package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func uint8Ptr(v uint8) *uint8 {
	return &v
}

func TestStatePathAndRoundTrip(t *testing.T) {
	envFunc := func(m map[string]string) func(string) (string, bool) {
		return func(k string) (string, bool) {
			v, ok := m[k]
			return v, ok
		}
	}

	// StatePath precedence: STATE_DIRECTORY (first colon entry) > XDG_STATE_HOME > HOME > "".
	pathCases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "STATE_DIRECTORY single",
			env: map[string]string{
				"STATE_DIRECTORY": "/var/lib/hapanel",
				"XDG_STATE_HOME":  "/xdg/state",
				"HOME":            "/home/u",
			},
			want: "/var/lib/hapanel/state.json",
		},
		{
			name: "STATE_DIRECTORY colon-separated",
			env: map[string]string{
				"STATE_DIRECTORY": " /var/lib/first : /var/lib/second ",
				"XDG_STATE_HOME":  "/xdg/state",
			},
			want: "/var/lib/first/state.json",
		},
		{
			name: "STATE_DIRECTORY empty first entry falls back to XDG_STATE_HOME",
			env: map[string]string{
				"STATE_DIRECTORY": ":/var/lib/second",
				"XDG_STATE_HOME":  "/xdg/state",
				"HOME":            "/home/u",
			},
			want: "/xdg/state/hapanel/state.json",
		},
		{
			name: "XDG_STATE_HOME over HOME",
			env: map[string]string{
				"STATE_DIRECTORY": "   ",
				"XDG_STATE_HOME":  "/xdg/state",
				"HOME":            "/home/u",
			},
			want: "/xdg/state/hapanel/state.json",
		},
		{
			name: "HOME fallback",
			env: map[string]string{
				"HOME": "/home/u",
			},
			want: "/home/u/.local/state/hapanel/state.json",
		},
		{
			name: "none set",
			env:  map[string]string{},
			want: "",
		},
	}
	for _, tc := range pathCases {
		if got := StatePath(envFunc(tc.env)); got != tc.want {
			t.Errorf("%s: StatePath() = %q, want %q", tc.name, got, tc.want)
		}
	}

	// Empty path and missing file return (State{}, false, nil).
	if st, ok, err := LoadState(""); err != nil || ok || st.AudioVolume != nil || st.AudioUnmuteVolume != nil {
		t.Fatalf("LoadState(\"\") = (%+v, %v, %v), want (zero, false, nil)", st, ok, err)
	}
	if err := SaveState("", State{AudioVolume: uint8Ptr(50)}); err != nil {
		t.Fatalf("SaveState(\"\") unexpected error: %v", err)
	}

	tmpDir := t.TempDir()
	stateFile := filepath.Join(tmpDir, "nested", "dir", "state.json")
	if st, ok, err := LoadState(stateFile); err != nil || ok || st.AudioVolume != nil || st.AudioUnmuteVolume != nil {
		t.Fatalf("LoadState(missing) = (%+v, %v, %v), want (zero, false, nil)", st, ok, err)
	}

	// Save creates parent directories, writes trailing newline, leaves no temp files, and round-trips.
	want := State{AudioVolume: uint8Ptr(65), AudioUnmuteVolume: uint8Ptr(65)}
	if err := SaveState(stateFile, want); err != nil {
		t.Fatalf("SaveState() unexpected error: %v", err)
	}
	raw, err := os.ReadFile(stateFile)
	if err != nil {
		t.Fatalf("reading saved state file: %v", err)
	}
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		t.Errorf("saved state file %q does not end with newline", string(raw))
	}
	entries, err := os.ReadDir(filepath.Dir(stateFile))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "state.json" {
		t.Errorf("unexpected directory entries after SaveState: %v", entries)
	}
	got, ok, err := LoadState(stateFile)
	if err != nil || !ok {
		t.Fatalf("LoadState() = (%+v, %v, %v), want ok=true, err=nil", got, ok, err)
	}
	if got.AudioVolume == nil || *got.AudioVolume != 65 || got.AudioUnmuteVolume == nil || *got.AudioUnmuteVolume != 65 {
		t.Errorf("LoadState() = (%v, %v), want (65, 65)", got.AudioVolume, got.AudioUnmuteVolume)
	}

	// Atomic overwrite preserves muted 0 volume and separate unmute volume.
	muted := State{AudioVolume: uint8Ptr(0), AudioUnmuteVolume: uint8Ptr(65)}
	if err := SaveState(stateFile, muted); err != nil {
		t.Fatalf("SaveState(muted) unexpected error: %v", err)
	}
	got, ok, err = LoadState(stateFile)
	if err != nil || !ok {
		t.Fatalf("LoadState(muted) = (%+v, %v, %v), want ok=true, err=nil", got, ok, err)
	}
	if got.AudioVolume == nil || *got.AudioVolume != 0 || got.AudioUnmuteVolume == nil || *got.AudioUnmuteVolume != 65 {
		t.Errorf("LoadState(muted) = (%v, %v), want (0, 65)", got.AudioVolume, got.AudioUnmuteVolume)
	}

	// Clamping > 100 and clearing AudioUnmuteVolume == 0 to nil.
	clampedFile := filepath.Join(tmpDir, "clamped.json")
	if err := os.WriteFile(clampedFile, []byte(`{"audio_volume":150,"audio_unmute_volume":200}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, ok, err = LoadState(clampedFile)
	if err != nil || !ok {
		t.Fatalf("LoadState(clamped) = (%+v, %v, %v), want ok=true, err=nil", got, ok, err)
	}
	if got.AudioVolume == nil || *got.AudioVolume != 100 || got.AudioUnmuteVolume == nil || *got.AudioUnmuteVolume != 100 {
		t.Errorf("LoadState(clamped) = (%v, %v), want (100, 100)", got.AudioVolume, got.AudioUnmuteVolume)
	}

	zeroUnmuteFile := filepath.Join(tmpDir, "zero-unmute.json")
	if err := os.WriteFile(zeroUnmuteFile, []byte(`{"audio_volume":0,"audio_unmute_volume":0}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, ok, err = LoadState(zeroUnmuteFile)
	if err != nil || !ok {
		t.Fatalf("LoadState(zero-unmute) = (%+v, %v, %v), want ok=true, err=nil", got, ok, err)
	}
	if got.AudioVolume == nil || *got.AudioVolume != 0 || got.AudioUnmuteVolume != nil {
		t.Errorf("LoadState(zero-unmute) = (%v, %v), want (0, nil)", got.AudioVolume, got.AudioUnmuteVolume)
	}

	// Corrupt JSON and unreadable path return wrapped error with path.
	badFile := filepath.Join(tmpDir, "corrupt.json")
	if err := os.WriteFile(badFile, []byte(`{not json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := LoadState(badFile); err == nil || ok || !strings.Contains(err.Error(), badFile) {
		t.Errorf("LoadState(corrupt) = (ok=%v, err=%v), want ok=false and path in error", ok, err)
	}
	if _, ok, err := LoadState(tmpDir); err == nil || ok || !strings.Contains(err.Error(), tmpDir) {
		t.Errorf("LoadState(dir) = (ok=%v, err=%v), want ok=false and path in error", ok, err)
	}
}
