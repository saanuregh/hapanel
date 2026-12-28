//go:build !linux

package feedback

import "errors"

func openLinuxFFDevice(path string) (ffDevice, error) {
	return nil, errors.New("evdev haptics requires Linux")
}
