//go:build linux && cgo

package feedback

/*
#include <errno.h>
#include <linux/input.h>
#include <stdint.h>
#include <string.h>
#include <sys/ioctl.h>
#include <unistd.h>

static int ff_max_effects(int fd, int *err_out) {
	int n = 0;
	if (ioctl(fd, EVIOCGEFFECTS, &n) < 0) {
		*err_out = errno;
		return -1;
	}
	return n;
}

static int ff_upload_rumble(int fd, int16_t id, uint16_t strong, uint16_t weak, uint16_t length_ms, int16_t *id_out, int *err_out) {
	struct ff_effect eff;
	memset(&eff, 0, sizeof(eff));
	eff.type = FF_RUMBLE;
	eff.id = id;
	eff.replay.length = length_ms;
	eff.replay.delay = 0;
	eff.u.rumble.strong_magnitude = strong;
	eff.u.rumble.weak_magnitude = weak;
	if (ioctl(fd, EVIOCSFF, &eff) < 0) {
		*err_out = errno;
		return -1;
	}
	*id_out = eff.id;
	return 0;
}

static int ff_write_event(int fd, int16_t id, int32_t value, int *err_out) {
	struct input_event ev;
	memset(&ev, 0, sizeof(ev));
	ev.type = EV_FF;
	ev.code = (uint16_t)id;
	ev.value = value;
	ssize_t n;
	do {
		n = write(fd, &ev, sizeof(ev));
	} while (n < 0 && errno == EINTR);
	if (n != (ssize_t)sizeof(ev)) {
		*err_out = (n < 0) ? errno : EIO;
		return -1;
	}
	return 0;
}

static int ff_remove(int fd, int16_t id, int *err_out) {
	if (ioctl(fd, EVIOCRMFF, (int)id) < 0) {
		*err_out = errno;
		return -1;
	}
	return 0;
}
*/
import "C"

import (
	"fmt"
	"syscall"
)

type linuxFFDevice struct {
	fd         C.int
	maxEffects int
}

func openLinuxFFDevice(path string) (*linuxFFDevice, error) {
	rawFD, err := syscall.Open(path, syscall.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("opening haptics device %s: %w", path, err)
	}
	fd := C.int(rawFD)

	var errCode C.int
	n := C.ff_max_effects(fd, &errCode)
	if n < 0 {
		_ = syscall.Close(rawFD)
		return nil, fmt.Errorf("querying haptics slots on %s: %w", path, syscall.Errno(errCode))
	}

	return &linuxFFDevice{
		fd:         fd,
		maxEffects: int(n),
	}, nil
}

func (d *linuxFFDevice) MaxEffects() int {
	return d.maxEffects
}

func (d *linuxFFDevice) UploadRumble(id int16, strong, weak, lengthMS uint16) (int16, error) {
	var outID C.int16_t
	var errCode C.int
	if C.ff_upload_rumble(d.fd, C.int16_t(id), C.uint16_t(strong), C.uint16_t(weak), C.uint16_t(lengthMS), &outID, &errCode) < 0 {
		return -1, syscall.Errno(errCode)
	}
	return int16(outID), nil
}

func (d *linuxFFDevice) Play(id int16) error {
	var errCode C.int
	if C.ff_write_event(d.fd, C.int16_t(id), 1, &errCode) < 0 {
		return syscall.Errno(errCode)
	}
	return nil
}

func (d *linuxFFDevice) Stop(id int16) error {
	var errCode C.int
	if C.ff_write_event(d.fd, C.int16_t(id), 0, &errCode) < 0 {
		return syscall.Errno(errCode)
	}
	return nil
}

func (d *linuxFFDevice) Remove(id int16) error {
	var errCode C.int
	if C.ff_remove(d.fd, C.int16_t(id), &errCode) < 0 {
		return syscall.Errno(errCode)
	}
	return nil
}

func (d *linuxFFDevice) Close() error {
	if d.fd < 0 {
		return nil
	}
	fd := int(d.fd)
	d.fd = -1
	return syscall.Close(fd)
}
