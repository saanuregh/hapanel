package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// State holds persisted runtime state written across hapanel restarts.
type State struct {
	AudioVolume       *uint8 `json:"audio_volume,omitempty"`
	AudioUnmuteVolume *uint8 `json:"audio_unmute_volume,omitempty"`
}

// StatePath resolves the path to state.json from STATE_DIRECTORY, XDG_STATE_HOME, or HOME.
func StatePath(getenv func(string) (string, bool)) string {
	if getenv == nil {
		return ""
	}
	if raw := nonEmptyEnv(getenv, "STATE_DIRECTORY"); raw != "" {
		if dir := strings.TrimSpace(strings.SplitN(raw, ":", 2)[0]); dir != "" {
			return filepath.Join(dir, "state.json")
		}
	}
	if xdg := nonEmptyEnv(getenv, "XDG_STATE_HOME"); xdg != "" {
		return filepath.Join(xdg, "hapanel", "state.json")
	}
	if home := nonEmptyEnv(getenv, "HOME"); home != "" {
		return filepath.Join(home, ".local", "state", "hapanel", "state.json")
	}
	return ""
}

// LoadState reads and clamps persisted state from path. Missing files return (State{}, false, nil).
func LoadState(path string) (State, bool, error) {
	if path == "" {
		return State{}, false, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return State{}, false, nil
		}
		return State{}, false, fmt.Errorf("reading state %s: %w", path, err)
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return State{}, false, fmt.Errorf("reading state %s: %w", path, err)
	}
	if st.AudioVolume != nil && *st.AudioVolume > 100 {
		*st.AudioVolume = 100
	}
	if st.AudioUnmuteVolume != nil {
		if *st.AudioUnmuteVolume == 0 {
			st.AudioUnmuteVolume = nil
		} else if *st.AudioUnmuteVolume > 100 {
			*st.AudioUnmuteVolume = 100
		}
	}
	return st, true, nil
}

// SaveState atomically writes st as JSON to path via a synced temp file and rename.
func SaveState(path string, st State) error {
	if path == "" {
		return nil
	}
	data, err := json.Marshal(st)
	if err != nil {
		return fmt.Errorf("marshaling state %s: %w", path, err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating state directory %s: %w", dir, err)
	}
	f, err := os.CreateTemp(dir, ".state-*.tmp")
	if err != nil {
		return fmt.Errorf("creating temp state file in %s: %w", dir, err)
	}
	tmpPath := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return fmt.Errorf("writing state %s: %w", path, err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return fmt.Errorf("syncing state %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("closing state %s: %w", path, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("renaming state %s: %w", path, err)
	}
	cleanup = false
	return nil
}
