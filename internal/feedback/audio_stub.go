//go:build !linux || mygo_drm

package feedback

import "errors"

type alsaPCMSink struct{}

func (alsaPCMSink) Open(device string) (pcmStream, error) {
	return nil, errors.New("ALSA audio is disabled in static mygo_drm builds (use hapanel-egl or default build)")
}
