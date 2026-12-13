package sys

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNotifySendsReadyAndWatchdogToUnixSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notify.sock")
	receiver, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		t.Fatalf("bind unixgram socket: %v", err)
	}
	defer receiver.Close()
	if err := receiver.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}

	buf := make([]byte, 64)

	notifySocket(path, "READY=1")
	n, err := receiver.Read(buf)
	if err != nil {
		t.Fatalf("receive READY=1: %v", err)
	}
	if string(buf[:n]) != "READY=1" {
		t.Errorf("got %q, want READY=1", string(buf[:n]))
	}

	notifySocket(path, "WATCHDOG=1")
	n, err = receiver.Read(buf)
	if err != nil {
		t.Fatalf("receive WATCHDOG=1: %v", err)
	}
	if string(buf[:n]) != "WATCHDOG=1" {
		t.Errorf("got %q, want WATCHDOG=1", string(buf[:n]))
	}
}

func TestNotifySendsToAbstractUnixSocket(t *testing.T) {
	addr := fmt.Sprintf("@panel-watchdog-abstract-%d", os.Getpid())
	receiver, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: addr, Net: "unixgram"})
	if err != nil {
		t.Fatalf("bind abstract unixgram socket: %v", err)
	}
	defer receiver.Close()
	if err := receiver.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}

	notifySocket(addr, "WATCHDOG=1")
	buf := make([]byte, 64)
	n, err := receiver.Read(buf)
	if err != nil {
		t.Fatalf("receive from abstract socket: %v", err)
	}
	if string(buf[:n]) != "WATCHDOG=1" {
		t.Errorf("got %q, want WATCHDOG=1", string(buf[:n]))
	}
}

func TestMissingOrEmptyNotifySocketIsNoop(t *testing.T) {
	notifySocket("", "READY=1")
	if _, ok := os.LookupEnv("NOTIFY_SOCKET"); !ok {
		Notify("READY=1")
	}
}

func TestParseWatchdogIntervalCases(t *testing.T) {
	cases := []struct {
		usec    string
		hasUsec bool
		pid     string
		hasPID  bool
		curPID  int
		want    time.Duration
		wantOK  bool
	}{
		{"60000000", true, "", false, 42, 30 * time.Second, true},
		{"500000", true, "", false, 42, time.Second, true},
		{"60000000", true, "42", true, 42, 30 * time.Second, true},
		{"0", true, "", false, 42, 0, false},
		{"not-a-number", true, "", false, 42, 0, false},
		{"", false, "", false, 42, 0, false},
		{"60000000", true, "99", true, 42, 0, false},
		{"60000000", true, "bad", true, 42, 0, false},
	}
	for _, tc := range cases {
		got, ok := parseWatchdogInterval(tc.usec, tc.hasUsec, tc.pid, tc.hasPID, tc.curPID)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("parseWatchdogInterval(%q,%v,%q,%v,%d) = (%v,%v), want (%v,%v)",
				tc.usec, tc.hasUsec, tc.pid, tc.hasPID, tc.curPID, got, ok, tc.want, tc.wantOK)
		}
	}
}
