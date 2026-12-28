//go:build linux

package feedback

import (
	"math/bits"
	"testing"
	"unsafe"
)

func TestLinuxFFABIConstants(t *testing.T) {
	var eff ffEffect
	if bits.UintSize == 64 {
		if got := unsafe.Sizeof(eff); got != 48 {
			t.Fatalf("sizeof(ffEffect) = %d, want 48", got)
		}
		if ioctlEVIOCSFF != 0x40304580 {
			t.Fatalf("ioctlEVIOCSFF = 0x%x, want 0x40304580", ioctlEVIOCSFF)
		}
	} else {
		if got := unsafe.Sizeof(eff); got != 44 {
			t.Fatalf("sizeof(ffEffect) = %d, want 44", got)
		}
		if ioctlEVIOCSFF != 0x402c4580 {
			t.Fatalf("ioctlEVIOCSFF = 0x%x, want 0x402c4580", ioctlEVIOCSFF)
		}
	}
	if ioctlEVIOCGEFFECTS != 0x80044584 {
		t.Fatalf("ioctlEVIOCGEFFECTS = 0x%x, want 0x80044584", ioctlEVIOCGEFFECTS)
	}
	if ioctlEVIOCRMFF != 0x40044581 {
		t.Fatalf("ioctlEVIOCRMFF = 0x%x, want 0x40044581", ioctlEVIOCRMFF)
	}

	// Verify exact field offsets matching <linux/input.h>.
	if got := unsafe.Offsetof(eff.Type); got != 0 {
		t.Errorf("offsetof(Type) = %d, want 0", got)
	}
	if got := unsafe.Offsetof(eff.ID); got != 2 {
		t.Errorf("offsetof(ID) = %d, want 2", got)
	}
	if got := unsafe.Offsetof(eff.ReplayLength); got != 10 {
		t.Errorf("offsetof(ReplayLength) = %d, want 10", got)
	}
	if got := unsafe.Offsetof(eff.StrongMagnitude); got != 16 {
		t.Errorf("offsetof(StrongMagnitude) = %d, want 16", got)
	}
	if got := unsafe.Offsetof(eff.WeakMagnitude); got != 18 {
		t.Errorf("offsetof(WeakMagnitude) = %d, want 18", got)
	}

	var ev inputEvent
	if bits.UintSize == 64 {
		if got := unsafe.Sizeof(ev); got != 24 {
			t.Errorf("sizeof(inputEvent) = %d, want 24", got)
		}
		if got := unsafe.Offsetof(ev.Type); got != 16 {
			t.Errorf("offsetof(inputEvent.Type) = %d, want 16", got)
		}
		if got := unsafe.Offsetof(ev.Code); got != 18 {
			t.Errorf("offsetof(inputEvent.Code) = %d, want 18", got)
		}
		if got := unsafe.Offsetof(ev.Value); got != 20 {
			t.Errorf("offsetof(inputEvent.Value) = %d, want 20", got)
		}
	}
}
