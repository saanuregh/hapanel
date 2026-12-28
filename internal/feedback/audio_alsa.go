//go:build linux && !mygo_drm

package feedback

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	// Stable ALSA PCM enum values (<alsa/pcm.h>).
	sndPCMStreamPlayback      int32 = 0
	sndPCMFormatS16LE         int32 = 2
	sndPCMAccessRWInterleaved int32 = 3
)

type alsaLib struct {
	pcmOpen      func(pcm *uintptr, name string, stream int32, mode int32) int32
	pcmSetParams func(pcm uintptr, format int32, access int32, channels uint32, rate uint32, softResample int32, latency uint32) int32
	pcmWritei    func(pcm uintptr, buf unsafe.Pointer, size uintptr) int
	pcmRecover   func(pcm uintptr, err int32, silent int32) int32
	pcmDrain     func(pcm uintptr) int32
	pcmDrop      func(pcm uintptr) int32
	pcmClose     func(pcm uintptr) int32
	strerror     func(errnum int32) string
}

var (
	alsaOnce sync.Once
	alsaAPI  *alsaLib
	alsaErr  error
)

func loadALSA() (*alsaLib, error) {
	alsaOnce.Do(func() {
		var handle uintptr
		var lastErr error
		for _, name := range []string{"libasound.so.2", "libasound.so"} {
			h, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_LOCAL)
			if err == nil {
				handle = h
				break
			}
			lastErr = err
		}
		if handle == 0 {
			alsaErr = fmt.Errorf("loading libasound.so.2: %w", lastErr)
			return
		}

		api := &alsaLib{}
		register := func(fn any, sym string) error {
			ptr, err := purego.Dlsym(handle, sym)
			if err != nil {
				return fmt.Errorf("resolving %s: %w", sym, err)
			}
			purego.RegisterFunc(fn, ptr)
			return nil
		}
		for _, binding := range []struct {
			fn  any
			sym string
		}{
			{&api.pcmOpen, "snd_pcm_open"},
			{&api.pcmSetParams, "snd_pcm_set_params"},
			{&api.pcmWritei, "snd_pcm_writei"},
			{&api.pcmRecover, "snd_pcm_recover"},
			{&api.pcmDrain, "snd_pcm_drain"},
			{&api.pcmDrop, "snd_pcm_drop"},
			{&api.pcmClose, "snd_pcm_close"},
			{&api.strerror, "snd_strerror"},
		} {
			if err := register(binding.fn, binding.sym); err != nil {
				alsaErr = err
				return
			}
		}
		alsaAPI = api
	})
	return alsaAPI, alsaErr
}

type alsaPCMSink struct{}

type alsaStream struct {
	api *alsaLib
	pcm uintptr
}

func (a *alsaLib) formatErr(op string, code int32) error {
	return fmt.Errorf("%s: %s (%d)", op, a.strerror(code), code)
}

func (alsaPCMSink) Open(device string) (pcmStream, error) {
	api, err := loadALSA()
	if err != nil {
		return nil, err
	}

	var pcm uintptr
	if code := api.pcmOpen(&pcm, device, sndPCMStreamPlayback, 0); code < 0 {
		return nil, api.formatErr("alsa open", code)
	}
	if code := api.pcmSetParams(
		pcm,
		sndPCMFormatS16LE,
		sndPCMAccessRWInterleaved,
		1,
		audioSampleRate,
		1,
		audioLatencyUS,
	); code < 0 {
		api.pcmClose(pcm)
		return nil, api.formatErr("alsa open", code)
	}
	return &alsaStream{api: api, pcm: pcm}, nil
}

func (s *alsaStream) Write(samples []int16) error {
	if len(samples) == 0 || s.pcm == 0 {
		return nil
	}
	written := 0
	recoveries := 0
	for written < len(samples) {
		n := s.api.pcmWritei(s.pcm, unsafe.Pointer(&samples[written]), uintptr(len(samples)-written))
		runtime.KeepAlive(samples)
		if n == -int(syscall.EINTR) {
			continue
		}
		if n < 0 {
			recoveries++
			if recoveries > 3 {
				return s.api.formatErr("alsa write", int32(n))
			}
			if rerr := s.api.pcmRecover(s.pcm, int32(n), 1); rerr < 0 {
				return s.api.formatErr("alsa write", rerr)
			}
			continue
		}
		if n == 0 {
			return s.api.formatErr("alsa write", -int32(syscall.EIO))
		}
		written += n
	}
	return nil
}

func (s *alsaStream) Drain() error {
	if s.pcm == 0 {
		return nil
	}
	if code := s.api.pcmDrain(s.pcm); code < 0 {
		return s.api.formatErr("alsa drain", code)
	}
	return nil
}

func (s *alsaStream) Drop() error {
	if s.pcm == 0 {
		return nil
	}
	if code := s.api.pcmDrop(s.pcm); code < 0 {
		return s.api.formatErr("alsa drop", code)
	}
	return nil
}

func (s *alsaStream) Close() error {
	if s.pcm == 0 {
		return nil
	}
	pcm := s.pcm
	s.pcm = 0
	if code := s.api.pcmClose(pcm); code < 0 {
		return s.api.formatErr("alsa close", code)
	}
	return nil
}
