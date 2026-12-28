//go:build linux && !mygo_drm

package feedback

import (
	"strings"
	"testing"
)

func TestALSAPuregoBinding(t *testing.T) {
	if _, err := loadALSA(); err != nil {
		t.Skipf("libasound.so.2 unavailable in test environment: %v", err)
	}

	// Nonexistent ALSA PCM name should return a formatted snd_strerror error.
	if stream, err := (alsaPCMSink{}).Open("hapanel_nonexistent_device_xyz"); err == nil {
		_ = stream.Close()
		t.Fatal("expected error opening nonexistent ALSA device, got nil")
	} else if !strings.HasPrefix(err.Error(), "alsa open:") {
		t.Fatalf("unexpected error format: %v", err)
	}

	// If the ALSA "null" PCM plugin is available, exercise write/drain/close end-to-end.
	stream, err := (alsaPCMSink{}).Open("null")
	if err != nil {
		return
	}
	samples := make([]int16, 480)
	if err := stream.Write(samples); err != nil {
		_ = stream.Close()
		t.Fatalf("alsa null Write failed: %v", err)
	}
	if err := stream.Drain(); err != nil {
		_ = stream.Close()
		t.Fatalf("alsa null Drain failed: %v", err)
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("alsa null Close failed: %v", err)
	}
}
