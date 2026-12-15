//go:build linux && cgo

package feedback

/*
#cgo pkg-config: alsa
#include <alsa/asoundlib.h>
#include <errno.h>
#include <stdint.h>
#include <stdlib.h>

static int alsa_open_playback(const char *device, unsigned int rate, unsigned int latency_us, snd_pcm_t **out) {
	snd_pcm_t *pcm = NULL;
	int err = snd_pcm_open(&pcm, device, SND_PCM_STREAM_PLAYBACK, 0);
	if (err < 0) {
		return err;
	}
	err = snd_pcm_set_params(
		pcm,
		SND_PCM_FORMAT_S16_LE,
		SND_PCM_ACCESS_RW_INTERLEAVED,
		1,
		rate,
		1,
		latency_us
	);
	if (err < 0) {
		snd_pcm_close(pcm);
		return err;
	}
	*out = pcm;
	return 0;
}

static int alsa_write_all(snd_pcm_t *pcm, const int16_t *buf, size_t frames) {
	size_t written = 0;
	int recoveries = 0;
	while (written < frames) {
		snd_pcm_sframes_t n = snd_pcm_writei(pcm, buf + written, frames - written);
		if (n == -EINTR) {
			continue;
		}
		if (n < 0) {
			if (++recoveries > 3) {
				return (int)n;
			}
			int rerr = snd_pcm_recover(pcm, (int)n, 1);
			if (rerr < 0) {
				return rerr;
			}
			continue;
		}
		if (n == 0) {
			return -EIO;
		}
		written += (size_t)n;
	}
	return 0;
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

type alsaPCMSink struct{}

type alsaStream struct {
	pcm *C.snd_pcm_t
}

func alsaError(op string, code C.int) error {
	return fmt.Errorf("%s: %s (%d)", op, C.GoString(C.snd_strerror(code)), int(code))
}

func (alsaPCMSink) Open(device string) (pcmStream, error) {
	cDev := C.CString(device)
	defer C.free(unsafe.Pointer(cDev))

	var pcm *C.snd_pcm_t
	if err := C.alsa_open_playback(cDev, audioSampleRate, audioLatencyUS, &pcm); err < 0 {
		return nil, alsaError("alsa open", err)
	}
	return &alsaStream{pcm: pcm}, nil
}

func (s *alsaStream) Write(samples []int16) error {
	if len(samples) == 0 || s.pcm == nil {
		return nil
	}
	if err := C.alsa_write_all(s.pcm, (*C.int16_t)(unsafe.Pointer(&samples[0])), C.size_t(len(samples))); err < 0 {
		return alsaError("alsa write", err)
	}
	return nil
}

func (s *alsaStream) Drain() error {
	if s.pcm == nil {
		return nil
	}
	if err := C.snd_pcm_drain(s.pcm); err < 0 {
		return alsaError("alsa drain", err)
	}
	return nil
}

func (s *alsaStream) Drop() error {
	if s.pcm == nil {
		return nil
	}
	if err := C.snd_pcm_drop(s.pcm); err < 0 {
		return alsaError("alsa drop", err)
	}
	return nil
}

func (s *alsaStream) Close() error {
	if s.pcm == nil {
		return nil
	}
	pcm := s.pcm
	s.pcm = nil
	if err := C.snd_pcm_close(pcm); err < 0 {
		return alsaError("alsa close", err)
	}
	return nil
}
