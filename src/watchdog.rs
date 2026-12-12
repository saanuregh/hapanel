//! Minimal `sd_notify` client for systemd readiness and watchdog heartbeats.

use std::ffi::OsStr;
use std::os::linux::net::SocketAddrExt;
use std::os::unix::ffi::OsStrExt;
use std::os::unix::net::{SocketAddr, UnixDatagram};
use std::path::Path;
use std::time::Duration;

const MIN_WATCHDOG_INTERVAL: Duration = Duration::from_secs(1);

/// Sends a state string (such as `"READY=1"` or `"WATCHDOG=1"`) to `NOTIFY_SOCKET`.
/// No-op when `NOTIFY_SOCKET` is unset or empty.
pub fn notify(state: &str) {
    if let Some(addr) = std::env::var_os("NOTIFY_SOCKET") {
        notify_socket(&addr, state);
    }
}

fn notify_socket(addr: &OsStr, state: &str) {
    let bytes = addr.as_bytes();
    if bytes.is_empty() {
        return;
    }
    let Ok(socket) = UnixDatagram::unbound() else {
        return;
    };
    if let Some(abstract_name) = bytes.strip_prefix(b"@") {
        if let Ok(target) = SocketAddr::from_abstract_name(abstract_name) {
            let _ = socket.send_to_addr(state.as_bytes(), &target);
        }
    } else {
        let _ = socket.send_to(state.as_bytes(), Path::new(addr));
    }
}

/// Returns half of `WATCHDOG_USEC` (at least 1s) when the watchdog is enabled for this process.
pub fn watchdog_interval() -> Option<Duration> {
    let usec = std::env::var("WATCHDOG_USEC").ok();
    let pid = std::env::var("WATCHDOG_PID").ok();
    parse_watchdog_interval(usec.as_deref(), pid.as_deref(), std::process::id())
}

fn parse_watchdog_interval(
    usec: Option<&str>,
    pid: Option<&str>,
    current_pid: u32,
) -> Option<Duration> {
    if let Some(pid) = pid.filter(|p| !p.is_empty()) {
        let target: u32 = pid.parse().ok()?;
        if target != current_pid {
            return None;
        }
    }
    let usec: u64 = usec?.parse().ok()?;
    if usec == 0 {
        return None;
    }
    Some(Duration::from_micros(usec / 2).max(MIN_WATCHDOG_INTERVAL))
}

/// Starts a repeated Slint UI-loop timer that pings `"WATCHDOG=1"` when systemd enables a watchdog.
/// The caller must keep the returned timer alive for the lifetime of the event loop.
pub fn install_timer() -> Option<slint::Timer> {
    let interval = watchdog_interval()?;
    let timer = slint::Timer::default();
    timer.start(slint::TimerMode::Repeated, interval, || {
        notify("WATCHDOG=1");
    });
    Some(timer)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn sends_ready_and_watchdog_to_unix_socket() {
        let path =
            std::env::temp_dir().join(format!("panel-watchdog-test-{}.sock", std::process::id()));
        let _ = std::fs::remove_file(&path);
        let receiver = UnixDatagram::bind(&path).expect("bind temp unix datagram socket");
        receiver
            .set_read_timeout(Some(Duration::from_secs(1)))
            .expect("set timeout");

        notify_socket(path.as_os_str(), "READY=1");
        let mut buf = [0u8; 64];
        let n = receiver.recv(&mut buf).expect("receive READY=1");
        assert_eq!(&buf[..n], b"READY=1");

        notify_socket(path.as_os_str(), "WATCHDOG=1");
        let n = receiver.recv(&mut buf).expect("receive WATCHDOG=1");
        assert_eq!(&buf[..n], b"WATCHDOG=1");

        let _ = std::fs::remove_file(&path);
    }

    #[test]
    fn sends_to_abstract_unix_socket() {
        let name = format!("panel-watchdog-abstract-{}", std::process::id());
        let addr = SocketAddr::from_abstract_name(name.as_bytes()).expect("abstract addr");
        let receiver = UnixDatagram::bind_addr(&addr).expect("bind abstract socket");
        receiver
            .set_read_timeout(Some(Duration::from_secs(1)))
            .expect("set timeout");

        let env_val = format!("@{name}");
        notify_socket(OsStr::new(&env_val), "WATCHDOG=1");
        let mut buf = [0u8; 64];
        let n = receiver
            .recv(&mut buf)
            .expect("receive from abstract socket");
        assert_eq!(&buf[..n], b"WATCHDOG=1");
    }

    #[test]
    fn missing_or_empty_notify_socket_is_noop() {
        notify_socket(OsStr::new(""), "READY=1");
        if std::env::var_os("NOTIFY_SOCKET").is_none() {
            notify("READY=1");
        }
    }

    #[test]
    fn parses_watchdog_interval_cases() {
        assert_eq!(
            parse_watchdog_interval(Some("60000000"), None, 42),
            Some(Duration::from_secs(30))
        );
        assert_eq!(
            parse_watchdog_interval(Some("500000"), None, 42),
            Some(Duration::from_secs(1))
        );
        assert_eq!(
            parse_watchdog_interval(Some("60000000"), Some("42"), 42),
            Some(Duration::from_secs(30))
        );
        assert_eq!(parse_watchdog_interval(Some("0"), None, 42), None);
        assert_eq!(
            parse_watchdog_interval(Some("not-a-number"), None, 42),
            None
        );
        assert_eq!(parse_watchdog_interval(None, None, 42), None);
        assert_eq!(
            parse_watchdog_interval(Some("60000000"), Some("99"), 42),
            None
        );
        assert_eq!(
            parse_watchdog_interval(Some("60000000"), Some("bad"), 42),
            None
        );
    }
}
