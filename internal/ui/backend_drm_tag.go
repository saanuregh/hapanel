//go:build mygo_drm

package ui

// BackendName reports which display backend build mode is compiled.
func BackendName() string {
	return "mygo-drm"
}
