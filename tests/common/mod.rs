//! A scripted fake Home Assistant WebSocket server and helpers for driving `client::run`.

use std::future::Future;
use std::time::Duration;

use futures_util::{SinkExt, StreamExt};
use hapanel::client::{Command, ConnectionState, Timing, Update, run};
use hapanel::dashboard::parse_layout;
use hapanel::entities::EntityState;
use hapanel::history::Point;
use serde_json::{Map, Value, json};
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::{TcpListener, TcpStream};
use tokio::sync::mpsc;
use tokio::time::timeout;
use tokio_tungstenite::WebSocketStream;
use tokio_tungstenite::tungstenite::Message;

pub const WAIT: Duration = Duration::from_secs(5);
pub const TOKEN: &str = "secret-token";

pub fn quick() -> Timing {
    Timing {
        ping_every: Duration::from_secs(60),
        pong_timeout: Duration::from_secs(60),
        backoff_start: Duration::from_millis(10),
        backoff_max: Duration::from_millis(40),
        history_every: Duration::from_secs(600),
    }
}

pub fn config_a() -> Value {
    json!({"views": [{"title": "Home", "cards": [
        {"type": "tile", "entity": "light.desk"},
        {"type": "button", "entity": "script.movie", "tap_action": {
            "action": "perform-action", "perform_action": "scene.turn_on",
            "target": {"entity_id": "scene.movie"}, "data": {"transition": 2}}},
        {"type": "tile", "entity": "sensor.temp"}
    ]}]})
}

pub fn config_b() -> Value {
    json!({"views": [{"cards": [
        {"type": "tile", "entity": "switch.fan"},
        {"type": "tile", "entity": "light.desk"}
    ]}]})
}

pub fn state(value: &str, attributes: Value) -> Option<EntityState> {
    let attributes: Map<String, Value> = match attributes {
        Value::Object(map) => map,
        _ => Map::new(),
    };
    Some(EntityState {
        state: value.into(),
        attributes,
        last_changed: 0.0,
    })
}

pub fn point(time: f64, state: &str) -> Point {
    Point {
        time,
        state: state.into(),
    }
}

pub fn states(items: &[(&str, Option<EntityState>)]) -> Update {
    Update::States(
        items
            .iter()
            .map(|(id, s)| ((*id).to_owned(), s.clone()))
            .collect(),
    )
}

pub fn tap(generation: u64, page: usize, section: usize, card: usize) -> Command {
    Command::Tap {
        generation,
        page,
        section,
        card,
    }
}

pub fn connection(state: ConnectionState) -> Update {
    Update::Connection(state)
}

pub struct Fake {
    listener: TcpListener,
    pub url: String,
}

impl Fake {
    pub async fn new() -> Self {
        let listener = TcpListener::bind("127.0.0.1:0").await.unwrap();
        let url = format!("ws://{}/api/websocket", listener.local_addr().unwrap());
        Self { listener, url }
    }

    pub async fn accept(&self) -> Peer {
        let (stream, _) = timeout(WAIT, self.listener.accept())
            .await
            .expect("client did not connect")
            .unwrap();
        Peer(tokio_tungstenite::accept_async(stream).await.unwrap())
    }

    /// Takes a plain HTTP request on the same address, as an album-art fetch over `ws://`.
    pub async fn accept_http(&self) -> HttpPeer {
        let (mut stream, _) = timeout(WAIT, self.listener.accept())
            .await
            .expect("client did not fetch")
            .unwrap();
        let mut request = Vec::new();
        let mut buffer = [0; 1024];
        while !request.windows(4).any(|w| w == b"\r\n\r\n") {
            let read = timeout(WAIT, stream.read(&mut buffer))
                .await
                .expect("client sent no request")
                .unwrap();
            assert!(read > 0, "client closed before the end of its request");
            request.extend_from_slice(&buffer[..read]);
        }
        HttpPeer {
            stream,
            request: String::from_utf8(request).unwrap(),
        }
    }
}

pub struct HttpPeer {
    stream: TcpStream,
    pub request: String,
}

impl HttpPeer {
    pub fn request_line(&self) -> &str {
        self.request.lines().next().unwrap_or_default()
    }

    /// Sends `head` (status line and headers), a blank line and `body`, then closes. Write
    /// errors are ignored: the client may hang up first, as on an over-long body.
    pub async fn respond(mut self, head: &str, body: &[u8]) {
        let _ = self
            .stream
            .write_all(format!("{head}\r\n\r\n").as_bytes())
            .await;
        let _ = self.stream.write_all(body).await;
        let _ = self.stream.shutdown().await;
    }
}

pub struct Peer(pub WebSocketStream<TcpStream>);

impl Peer {
    pub async fn send(&mut self, message: Value) {
        self.send_raw(&message.to_string()).await;
    }

    pub async fn send_raw(&mut self, text: &str) {
        self.0.send(Message::text(text)).await.unwrap();
    }

    pub async fn recv(&mut self) -> Value {
        loop {
            let message = timeout(WAIT, self.0.next())
                .await
                .expect("client sent nothing")
                .expect("client closed the socket")
                .unwrap();
            if let Message::Text(text) = message {
                return serde_json::from_str(text.as_str()).unwrap();
            }
        }
    }

    pub async fn expect(&mut self, expected: Value) {
        assert_eq!(self.recv().await, expected);
    }

    pub async fn authenticate(&mut self) {
        self.send(json!({"type": "auth_required", "ha_version": "2026.11.0"}))
            .await;
        self.expect(json!({"type": "auth", "access_token": TOKEN}))
            .await;
        self.send(json!({"type": "auth_ok", "ha_version": "2026.11.0"}))
            .await;
    }

    pub async fn result(&mut self, id: u64, result: Value) {
        self.send(json!({"id": id, "type": "result", "success": true, "result": result}))
            .await;
    }

    /// Auth, `lovelace/config` (id 1), `subscribe_events` (id 2) and `subscribe_entities` (id 3).
    pub async fn handshake(&mut self, config: Value, entity_ids: Value) {
        self.authenticate().await;
        self.expect(json!({"id": 1, "type": "lovelace/config", "url_path": "panel"}))
            .await;
        self.expect(json!({"id": 2, "type": "subscribe_events", "event_type": "lovelace_updated"}))
            .await;
        self.result(2, Value::Null).await;
        self.result(1, config).await;
        self.expect(json!({"id": 3, "type": "subscribe_entities", "entity_ids": entity_ids}))
            .await;
        self.result(3, Value::Null).await;
    }

    pub async fn event(&mut self, id: u64, event: Value) {
        self.send(json!({"id": id, "type": "event", "event": event}))
            .await;
    }
}

pub struct Updates(pub mpsc::UnboundedReceiver<Update>);

impl Updates {
    pub async fn next(&mut self) -> Update {
        timeout(WAIT, self.0.recv())
            .await
            .expect("no update from the client")
            .expect("client dropped the update callback")
    }

    pub async fn expect(&mut self, expected: Update) {
        assert_eq!(self.next().await, expected);
    }

    pub async fn expect_start(&mut self, config: &Value) {
        self.expect(connection(ConnectionState::Connecting)).await;
        self.expect(connection(ConnectionState::Connected)).await;
        self.expect(Update::Layout(parse_layout(config))).await;
    }
}

pub struct Harness {
    pub fake: Fake,
    pub updates: Updates,
    pub commands: mpsc::Sender<Command>,
}

/// Runs the client against a fresh fake server until `script` finishes.
pub async fn with_client<S, F>(dashboard: Option<&str>, timing: Timing, script: S)
where
    S: FnOnce(Harness) -> F,
    F: Future<Output = ()>,
{
    let fake = Fake::new().await;
    let (update_tx, update_rx) = mpsc::unbounded_channel();
    let (command_tx, command_rx) = mpsc::channel(16);
    let client = run(
        fake.url.clone(),
        TOKEN.into(),
        dashboard.map(Into::into),
        timing,
        command_rx,
        move |update| {
            let _ = update_tx.send(update);
        },
    );
    // Scripts capture only the fields they use; this sender keeps `run` alive regardless.
    let _commands_open = command_tx.clone();
    let script = script(Harness {
        fake,
        updates: Updates(update_rx),
        commands: command_tx,
    });
    timeout(Duration::from_secs(20), async {
        tokio::select! {
            biased;
            () = script => {}
            () = client => panic!("run returned before the script finished"),
        }
    })
    .await
    .expect("test timed out");
}
