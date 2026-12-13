package sys

import (
	"net"
	"os"
	"strconv"
	"time"
)

const minWatchdogInterval = time.Second

// Notify sends a state string (such as "READY=1" or "WATCHDOG=1") to
// NOTIFY_SOCKET. No-op when NOTIFY_SOCKET is unset or empty.
func Notify(state string) {
	if addr := os.Getenv("NOTIFY_SOCKET"); addr != "" {
		notifySocket(addr, state)
	}
}

func notifySocket(addr, state string) {
	if addr == "" {
		return
	}
	// On Linux, Go's net.UnixAddr translates a leading "@" to the abstract
	// Unix socket namespace (\x00 prefix) automatically.
	conn, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: addr, Net: "unixgram"})
	if err != nil {
		return
	}
	defer conn.Close()
	_, _ = conn.Write([]byte(state))
}

// WatchdogInterval returns half of WATCHDOG_USEC (at least 1s) when systemd
// has enabled a watchdog for this process.
func WatchdogInterval() (time.Duration, bool) {
	usec, hasUsec := os.LookupEnv("WATCHDOG_USEC")
	pid, hasPID := os.LookupEnv("WATCHDOG_PID")
	return parseWatchdogInterval(usec, hasUsec, pid, hasPID, os.Getpid())
}

func parseWatchdogInterval(usec string, hasUsec bool, pid string, hasPID bool, currentPID int) (time.Duration, bool) {
	if hasPID && pid != "" {
		target, err := strconv.Atoi(pid)
		if err != nil || target != currentPID {
			return 0, false
		}
	}
	if !hasUsec {
		return 0, false
	}
	v, err := strconv.ParseUint(usec, 10, 64)
	if err != nil || v == 0 {
		return 0, false
	}
	d := time.Duration(v/2) * time.Microsecond
	if d < minWatchdogInterval {
		d = minWatchdogInterval
	}
	return d, true
}
