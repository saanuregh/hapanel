package look

import "time"

// MediaPlayback holds the media card's display state for a player at a moment in time.
type MediaPlayback struct {
	Title       string
	Artist      string
	Playing     bool
	Active      bool
	Position    float32
	HasPosition bool
}

// Playback computes a media player's display state at now (seconds since Unix epoch).
func Playback(state *EntityInfo, now float64) MediaPlayback {
	if state == nil {
		return MediaPlayback{}
	}
	playing := state.State == "playing"
	artist, ok := state.Text("media_artist")
	if !ok {
		artist, _ = state.Text("media_album_name")
	}
	title, _ := state.Text("media_title")
	pos, hasPos := mediaPosition(state, playing, now)
	return MediaPlayback{
		Title:       title,
		Artist:      artist,
		Playing:     playing,
		Active:      playing || state.State == "paused",
		Position:    pos,
		HasPosition: hasPos,
	}
}

func mediaPosition(state *EntityInfo, playing bool, now float64) (float32, bool) {
	duration, ok := state.Number("media_duration")
	if !ok || duration <= 0 {
		return 0, false
	}
	seconds, _ := state.Number("media_position")
	if playing {
		if updatedText, ok := state.Text("media_position_updated_at"); ok {
			if updated, err := time.Parse(time.RFC3339Nano, updatedText); err == nil {
				seconds += now - float64(updated.UnixMilli())/1000.0
			}
		}
	}
	frac := min(max(seconds/duration, 0.0), 1.0)
	return float32(frac), true
}
