//go:build !linux || !cgo

package feedback

import "errors"

type alsaPCMSink struct{}

func (alsaPCMSink) Open(device string) (pcmStream, error) {
	return nil, errors.New("ALSA audio requires Linux with cgo")
}
