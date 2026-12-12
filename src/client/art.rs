//! Album art: one HTTP GET of a media player's `entity_picture` from HA's web server, which
//! serves it on the WebSocket's host and port and authorises it by the path's `token` query.

use std::sync::{Arc, OnceLock};
use std::time::Duration;

use rustls::pki_types::ServerName;
use rustls::{ClientConfig, RootCertStore};
use tokio::io::{AsyncRead, AsyncReadExt, AsyncWrite, AsyncWriteExt};
use tokio::net::TcpStream;
use tokio::time::timeout;
use tokio_rustls::TlsConnector;

const TIMEOUT: Duration = Duration::from_secs(10);
const MAX_BODY: usize = 2 * 1024 * 1024;
/// Room for the status line and headers on top of the body.
const MAX_HEAD: usize = 16 * 1024;

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Base {
    tls: bool,
    /// Without the brackets of an IPv6 literal.
    host: String,
    port: u16,
}

/// HA's web server from its WebSocket URL: `wss://` is HTTPS, `ws://` plain HTTP; the path goes.
pub fn base(ha_url: &str) -> Option<Base> {
    let (tls, rest) = if let Some(rest) = ha_url.strip_prefix("wss://") {
        (true, rest)
    } else {
        (false, ha_url.strip_prefix("ws://")?)
    };
    let authority = rest.split(['/', '?', '#']).next().unwrap_or_default();
    let (host, port) = if let Some(literal) = authority.strip_prefix('[') {
        let (host, after) = literal.split_once(']')?;
        let port = if after.is_empty() {
            None
        } else {
            Some(after.strip_prefix(':')?)
        };
        (host, port)
    } else {
        match authority.rsplit_once(':') {
            Some((host, port)) => (host, Some(port)),
            None => (authority, None),
        }
    };
    if host.is_empty() || host.contains('@') {
        return None;
    }
    let port = match port {
        Some(port) => port.parse().ok()?,
        None if tls => 443,
        None => 80,
    };
    Some(Base {
        tls,
        host: host.to_owned(),
        port,
    })
}

/// The body of `GET path`, where `path` is relative to HA, like `/api/media_player_proxy/…`.
pub(super) async fn fetch(base: &Base, path: &str) -> Result<Vec<u8>, String> {
    if !path.starts_with('/') || path.chars().any(|c| c.is_whitespace() || c.is_control()) {
        // The path carries an access token, so it is not logged.
        return Err("entity_picture is not a plain path on HA".into());
    }
    timeout(TIMEOUT, get(base, path))
        .await
        .map_err(|_| format!("no answer in {} s", TIMEOUT.as_secs()))?
}

async fn get(base: &Base, path: &str) -> Result<Vec<u8>, String> {
    let socket = TcpStream::connect((base.host.as_str(), base.port))
        .await
        .map_err(|error| format!("connect to {}:{} failed: {error}", base.host, base.port))?;
    let (response, clean_end) = if base.tls {
        let name = ServerName::try_from(base.host.clone())
            .map_err(|error| format!("{} is not a TLS server name: {error}", base.host))?;
        let stream = TlsConnector::from(tls_config()?)
            .connect(name, socket)
            .await
            .map_err(|error| format!("TLS with {} failed: {error}", base.host))?;
        exchange(stream, base, path).await?
    } else {
        exchange(socket, base, path).await?
    };
    body(&response, clean_end)
}

/// The platform's root certificates, as tokio-tungstenite loads them for the WebSocket; read once,
/// and again only if that failed.
fn tls_config() -> Result<Arc<ClientConfig>, String> {
    static CONFIG: OnceLock<Arc<ClientConfig>> = OnceLock::new();
    if let Some(config) = CONFIG.get() {
        return Ok(config.clone());
    }
    let found = rustls_native_certs::load_native_certs();
    if found.certs.is_empty() {
        return Err(format!(
            "no native root CA certificates found (errors: {:?})",
            found.errors
        ));
    }
    let mut roots = RootCertStore::empty();
    roots.add_parsable_certificates(found.certs);
    let config = Arc::new(
        ClientConfig::builder()
            .with_root_certificates(roots)
            .with_no_client_auth(),
    );
    Ok(CONFIG.get_or_init(|| config).clone())
}

/// The whole answer, and whether the server ended it cleanly.
async fn exchange(
    mut stream: impl AsyncRead + AsyncWrite + Unpin,
    base: &Base,
    path: &str,
) -> Result<(Vec<u8>, bool), String> {
    let host = if base.host.contains(':') {
        format!("[{}]", base.host)
    } else {
        base.host.clone()
    };
    let host = match (base.tls, base.port) {
        (true, 443) | (false, 80) => host,
        (_, port) => format!("{host}:{port}"),
    };
    let request = format!("GET {path} HTTP/1.0\r\nHost: {host}\r\nConnection: close\r\n\r\n");
    stream
        .write_all(request.as_bytes())
        .await
        .map_err(|error| format!("send failed: {error}"))?;
    let limit = MAX_HEAD + MAX_BODY;
    let mut response = Vec::new();
    // One byte past the limit tells an over-long answer from one exactly at it.
    let read = (&mut stream)
        .take(limit as u64 + 1)
        .read_to_end(&mut response)
        .await;
    if response.len() > limit {
        return Err(format!("answer over {} MiB", MAX_BODY / (1024 * 1024)));
    }
    match read {
        Ok(_) => Ok((response, true)),
        // A TLS server closing without close_notify; `body` then needs `Content-Length`.
        Err(error) if error.kind() == std::io::ErrorKind::UnexpectedEof => Ok((response, false)),
        Err(error) => Err(format!("read failed: {error}")),
    }
}

/// The body of a complete `200` answer; one that ended uncleanly counts only with its length.
fn body(response: &[u8], clean_end: bool) -> Result<Vec<u8>, String> {
    let split = response
        .windows(4)
        .position(|w| w == b"\r\n\r\n")
        .ok_or("answer ended inside its headers")?;
    let head = std::str::from_utf8(&response[..split]).map_err(|_| "headers are not UTF-8")?;
    let body = &response[split + 4..];
    let mut lines = head.split("\r\n");
    let status = lines.next().unwrap_or_default();
    if status.split(' ').nth(1) != Some("200") {
        return Err(format!("answered {status:?}"));
    }
    let mut length = None;
    for line in lines {
        let Some((name, value)) = line.split_once(':') else {
            continue;
        };
        let value = value.trim();
        if name.eq_ignore_ascii_case("transfer-encoding") && value != "identity" {
            return Err(format!("unsupported transfer encoding {value:?}"));
        }
        if name.eq_ignore_ascii_case("content-length") {
            length = Some(
                value
                    .parse::<usize>()
                    .map_err(|_| format!("bad content length {value:?}"))?,
            );
        }
    }
    if body.len() > MAX_BODY {
        return Err(format!("picture over {} MiB", MAX_BODY / (1024 * 1024)));
    }
    match length {
        Some(length) if length != body.len() => Err(format!(
            "got {} of {length} bytes the answer announced",
            body.len()
        )),
        None if !clean_end => Err("connection cut without a content length".into()),
        _ => Ok(body.to_vec()),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn at(tls: bool, host: &str, port: u16) -> Option<Base> {
        Some(Base {
            tls,
            host: host.into(),
            port,
        })
    }

    #[test]
    fn base_follows_the_websocket_url() {
        assert_eq!(
            base("wss://ha.example.net/api/websocket"),
            at(true, "ha.example.net", 443)
        );
        assert_eq!(
            base("ws://192.168.1.5:8123/api/websocket"),
            at(false, "192.168.1.5", 8123)
        );
        assert_eq!(base("ws://ha.local"), at(false, "ha.local", 80));
        assert_eq!(base("wss://ha.local:8443?x=1"), at(true, "ha.local", 8443));
        assert_eq!(base("ws://[fd00::5]:8123/api"), at(false, "fd00::5", 8123));
        assert_eq!(base("wss://[fd00::5]/api"), at(true, "fd00::5", 443));
    }

    #[test]
    fn base_refuses_other_urls() {
        for url in [
            "https://ha.local/api/websocket",
            "ha.local:8123",
            "ws://",
            "ws://:8123/api",
            "ws://ha.local:http/api",
            "ws://user@ha.local/api",
            "ws://[fd00::5/api",
            "wss://[::1]@evil.com/api",
            "wss://[::1]junk/api",
        ] {
            assert_eq!(base(url), None, "{url}");
        }
    }

    #[test]
    fn body_checks_status_length_and_encoding() {
        let sized = b"HTTP/1.1 200 OK\r\nContent-Length: 3\r\n\r\nabc";
        assert_eq!(body(sized, true), Ok(b"abc".to_vec()));
        assert_eq!(body(sized, false), Ok(b"abc".to_vec()));
        let unsized_ = b"HTTP/1.1 200 OK\r\n\r\nabc";
        assert_eq!(body(unsized_, true), Ok(b"abc".to_vec()));
        assert!(body(unsized_, false).is_err());
        for refused in [
            &b"HTTP/1.1 404 Not Found\r\n\r\n"[..],
            b"HTTP/1.1 200 OK\r\nContent-Length: 4\r\n\r\nabc",
            b"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n3\r\nabc",
            b"HTTP/1.1 200 OK\r\nContent-Length: 3",
        ] {
            assert!(body(refused, true).is_err());
        }
    }
}
