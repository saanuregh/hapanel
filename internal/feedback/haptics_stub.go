//go:build !linux || !cgo

package feedback

import "errors"

func openLinuxFFDevice(path string) (ffDevice, error) {
	return nil, errors.New("evdev haptics requires Linux with cgo")
}
