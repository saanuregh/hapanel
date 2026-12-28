//go:build linux

package feedback

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	// Linux input ioctl request numbers (<linux/input.h>).
	iocWrite = 1
	iocRead  = 2

	ioctlEVIOCGEFFECTS uintptr = (iocRead << 30) | (4 << 16) | ('E' << 8) | 0x84
	ioctlEVIOCRMFF     uintptr = (iocWrite << 30) | (4 << 16) | ('E' << 8) | 0x81
)

// ffEffect matches Linux's struct ff_effect (<linux/input.h>) with the
// ff_rumble_effect union payload. Offset of u is 16 on both 32-bit and 64-bit
// Linux; total size is 48 bytes on 64-bit (LP64) and 44 bytes on 32-bit (ILP32).
type ffEffect struct {
	Type            uint16
	ID              int16
	Direction       uint16
	TriggerButton   uint16
	TriggerInterval uint16
	ReplayLength    uint16
	ReplayDelay     uint16
	_               uint16 // aligns union u to offset 16
	StrongMagnitude uint16 // u.rumble.strong_magnitude
	WeakMagnitude   uint16 // u.rumble.weak_magnitude
	_               [20]byte
	_               uintptr // pads union u to 32 bytes (64-bit) / 28 bytes (32-bit)
}

var ioctlEVIOCSFF = (iocWrite << 30) | (uintptr(unsafe.Sizeof(ffEffect{})) << 16) | ('E' << 8) | 0x80

// inputEvent matches Linux's struct input_event (<linux/input.h>).
type inputEvent struct {
	Time  unix.Timeval
	Type  uint16
	Code  uint16
	Value int32
}

type linuxFFDevice struct {
	fd         int
	maxEffects int
}

func openLinuxFFDevice(path string) (*linuxFFDevice, error) {
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("opening haptics device %s: %w", path, err)
	}

	var n int32
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), ioctlEVIOCGEFFECTS, uintptr(unsafe.Pointer(&n))); errno != 0 {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("querying haptics slots on %s: %w", path, syscall.Errno(errno))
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
	eff := ffEffect{
		Type:            ffRumble,
		ID:              id,
		ReplayLength:    lengthMS,
		StrongMagnitude: strong,
		WeakMagnitude:   weak,
	}
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(d.fd), ioctlEVIOCSFF, uintptr(unsafe.Pointer(&eff))); errno != 0 {
		return -1, syscall.Errno(errno)
	}
	return eff.ID, nil
}

func (d *linuxFFDevice) writeEvent(id int16, value int32) error {
	ev := inputEvent{
		Type:  evFF,
		Code:  uint16(id),
		Value: value,
	}
	buf := unsafe.Slice((*byte)(unsafe.Pointer(&ev)), unsafe.Sizeof(ev))
	for {
		n, err := unix.Write(d.fd, buf)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		if n != len(buf) {
			return syscall.EIO
		}
		return nil
	}
}

func (d *linuxFFDevice) Play(id int16) error {
	return d.writeEvent(id, 1)
}

func (d *linuxFFDevice) Stop(id int16) error {
	return d.writeEvent(id, 0)
}

func (d *linuxFFDevice) Remove(id int16) error {
	// EVIOCRMFF passes the effect ID directly as the ioctl integer value (not a pointer).
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(d.fd), ioctlEVIOCRMFF, uintptr(int(id))); errno != 0 {
		return syscall.Errno(errno)
	}
	return nil
}

func (d *linuxFFDevice) Close() error {
	if d.fd < 0 {
		return nil
	}
	fd := d.fd
	d.fd = -1
	return unix.Close(fd)
}
