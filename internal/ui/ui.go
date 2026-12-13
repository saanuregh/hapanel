package ui

/*
#cgo pkg-config: lvgl
#include "ui.h"
*/
import "C"

import "fmt"

// BackendName reports which compiled LVGL display backend is linked.
func BackendName() string {
	return C.GoString(C.hapanel_ui_backend_name())
}

// InitStub verifies LVGL linkage and initialization for Task 1 scaffolding.
func InitStub() error {
	if rc := C.hapanel_ui_init_stub(); rc != 0 {
		return fmt.Errorf("lvgl init failed (code %d)", int(rc))
	}
	return nil
}
