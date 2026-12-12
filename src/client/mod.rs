//! The connection loop: talks to Home Assistant over its WebSocket API, reports layout, entity
//! states and connection state through `updates`, and turns taps into service calls.

use std::future::pending;
use std::time::Duration;

use futures_util::{SinkExt, StreamExt};
use serde_json::Value;
use tokio::sync::mpsc::Receiver;
use tokio::task::JoinSet;
use tokio::time::{
    Instant, MissedTickBehavior, interval_at, sleep, sleep_until, timeout, timeout_at,
};
use tokio_tungstenite::connect_async;
use tokio_tungstenite::tungstenite::Message;

use crate::dashboard::{ForecastKind, Layout, LayoutError};
use crate::entities::{Entities, EntityState};
use crate::history::Point;
use crate::weather::Forecast;

pub mod art;
mod session;
use session::Session;

#[derive(Debug, Clone, PartialEq)]
pub enum Command {
    /// `generation` is how many `Update::Layout`s the sender had applied, so a tap aimed at a
    /// layout the client has already replaced is dropped instead of hitting another card.
    Tap {
        generation: u64,
        page: usize,
        section: usize,
        card: usize,
    },
    /// A detail-sheet control; dropped unless `controls::allowed` and the entity is in the layout.
    Call {
        entity_id: String,
        service: String,
        data: Value,
    },
    /// History for a detail sheet; dropped unless the entity is in the layout.
    History { entity_id: String, hours: u32 },
    /// The days the calendar cards show, as RFC 3339 times; replaces every calendar
    /// subscription with one per calendar in the layout.
    CalendarWindow { start: String, end: String },
}

#[derive(Debug, Clone, PartialEq)]
pub enum Update {
    Connection(ConnectionState),
    Layout(Result<Layout, LayoutError>),
    /// Entities whose state changed; `None` means the entity is gone.
    States(Vec<(String, Option<EntityState>)>),
    History(Vec<(String, Vec<Point>)>),
    Forecast {
        entity_id: String,
        kind: ForecastKind,
        entries: Vec<Forecast>,
    },
    /// HA's `calendar/event/subscribe` event body, `{"events": [...]}`, for the current window.
    CalendarEvents {
        entity_id: String,
        events: Value,
    },
    /// HA's `todo/item/subscribe` event body, `{"items": [...]}`.
    TodoItems {
        entity_id: String,
        items: Value,
    },
    /// The encoded picture at `url`, a media player's `entity_picture`; the view shows it only
    /// while the player still names that `url`, so a slow fetch can't replace newer art.
    Art {
        entity_id: String,
        url: String,
        bytes: Vec<u8>,
    },
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ConnectionState {
    Connecting,
    Connected,
    AuthFailed,
    Retrying { seconds: u64 },
}

#[derive(Debug, Clone, Copy)]
pub struct Timing {
    pub ping_every: Duration,
    pub pong_timeout: Duration,
    pub backoff_start: Duration,
    pub backoff_max: Duration,
    /// How often trend graphs reload their history; live states extend them in between.
    pub history_every: Duration,
}

impl Default for Timing {
    fn default() -> Self {
        Self {
            ping_every: Duration::from_secs(30),
            pong_timeout: Duration::from_secs(10),
            backoff_start: Duration::from_secs(1),
            backoff_max: Duration::from_secs(30),
            history_every: Duration::from_secs(15 * 60),
        }
    }
}

/// Connects, and reconnects with backoff, until HA rejects the token or `commands` closes.
pub async fn run(
    url: String,
    token: String,
    dashboard: Option<String>,
    timing: Timing,
    mut commands: Receiver<Command>,
    updates: impl Fn(Update),
) {
    // An error only means a provider is already installed.
    let _ = rustls::crypto::ring::default_provider().install_default();
    let art_base = art::base(&url);
    if art_base.is_none() {
        eprintln!("hapanel: no album art: URL names no ws:// or wss:// host");
    }
    // Kept across connections so the first event after a reconnect can report stale ids.
    let mut entities = Entities::new();
    let mut layout_generation = 0;
    let mut backoff = timing.backoff_start;
    loop {
        updates(Update::Connection(ConnectionState::Connecting));
        let end = connection(
            Session::new(
                &token,
                dashboard.as_deref(),
                &mut entities,
                &mut layout_generation,
            ),
            &url,
            art_base.as_ref(),
            &timing,
            &mut commands,
            &updates,
            &mut backoff,
        )
        .await;
        match end {
            ConnectionEnd::AuthFailed => {
                updates(Update::Connection(ConnectionState::AuthFailed));
                return;
            }
            ConnectionEnd::CommandsClosed => return,
            ConnectionEnd::Lost(reason) => eprintln!("hapanel: connection lost: {reason}"),
        }
        let seconds = backoff.as_secs() + u64::from(backoff.subsec_nanos() > 0);
        updates(Update::Connection(ConnectionState::Retrying { seconds }));
        if !wait(backoff, &mut commands).await {
            return;
        }
        backoff = backoff.saturating_mul(2).min(timing.backoff_max);
    }
}

enum ConnectionEnd {
    AuthFailed,
    CommandsClosed,
    Lost(String),
}

/// Sleeps for `delay`, dropping taps meanwhile; false when `commands` closed.
async fn wait(delay: Duration, commands: &mut Receiver<Command>) -> bool {
    let deadline = sleep(delay);
    tokio::pin!(deadline);
    loop {
        tokio::select! {
            () = &mut deadline => return true,
            command = commands.recv() => match command {
                None => return false,
                Some(command) => eprintln!("hapanel: not connected, dropped {command:?}"),
            },
        }
    }
}

async fn connection<F: Fn(Update)>(
    mut session: Session<'_>,
    url: &str,
    art_base: Option<&art::Base>,
    timing: &Timing,
    commands: &mut Receiver<Command>,
    updates: &F,
    backoff: &mut Duration,
) -> ConnectionEnd {
    // A server that accepts the socket but never finishes auth counts as dead, like a lost pong.
    let handshake_deadline = Instant::now() + timing.ping_every + timing.pong_timeout;
    let mut socket = match timeout_at(handshake_deadline, connect_async(url)).await {
        Err(_) => return ConnectionEnd::Lost("connect timed out".into()),
        Ok(Err(error)) => return ConnectionEnd::Lost(format!("connect failed: {error}")),
        Ok(Ok((socket, _response))) => socket,
    };
    let mut ping = interval_at(Instant::now() + timing.ping_every, timing.ping_every);
    ping.set_missed_tick_behavior(MissedTickBehavior::Delay);
    let mut history_refresh =
        interval_at(Instant::now() + timing.history_every, timing.history_every);
    history_refresh.set_missed_tick_behavior(MissedTickBehavior::Delay);
    // Art downloads run beside the socket; returning drops the set, which aborts them.
    let mut art_fetches = JoinSet::new();

    loop {
        let deadline = match session.pending_ping {
            Some((_, sent)) => Some(sent + timing.pong_timeout),
            None if !session.authenticated => Some(handshake_deadline),
            None => None,
        };
        let end = tokio::select! {
            message = socket.next() => match message {
                None => Some(ConnectionEnd::Lost("closed by the server".into())),
                Some(Err(error)) => Some(ConnectionEnd::Lost(error.to_string())),
                Some(Ok(Message::Text(text))) => {
                    let was_authenticated = session.authenticated;
                    let result = session.receive(text.as_str(), updates);
                    if !was_authenticated && session.authenticated {
                        *backoff = timing.backoff_start;
                        ping.reset();
                    }
                    result.err()
                }
                Some(Ok(Message::Close(frame))) => {
                    Some(ConnectionEnd::Lost(format!("closed by the server: {frame:?}")))
                }
                Some(Ok(_)) => None,
            },
            command = commands.recv() => match command {
                None => Some(ConnectionEnd::CommandsClosed),
                Some(command) => {
                    session.command(command);
                    None
                }
            },
            _ = history_refresh.tick(), if session.authenticated => {
                session.request_trends();
                session.subscribe_forecasts();
                None
            }
            _ = ping.tick(), if session.authenticated && session.pending_ping.is_none() => {
                session.ping(Instant::now());
                None
            }
            Some(fetched) = art_fetches.join_next(), if !art_fetches.is_empty() => {
                match fetched {
                    Ok((entity_id, url, Ok(bytes))) => {
                        updates(Update::Art { entity_id, url, bytes });
                    }
                    Ok((entity_id, path, Err(error))) => {
                        session.art_failed(&entity_id, &path);
                        eprintln!("hapanel: album art for {entity_id}: {error}");
                    }
                    Err(error) => eprintln!("hapanel: album art task failed: {error}"),
                }
                None
            }
            () = until(deadline) => Some(ConnectionEnd::Lost(if session.authenticated {
                "no pong in time".into()
            } else {
                "no auth in time".into()
            })),
        };
        if let Some(end) = end {
            return end;
        }
        for (entity_id, path) in session.art_wanted.drain(..) {
            if let Some(base) = art_base.cloned() {
                art_fetches.spawn(async move {
                    let result = art::fetch(&base, &path).await;
                    (entity_id, path, result)
                });
            }
        }
        for message in session.outbox.drain(..) {
            match timeout(
                timing.pong_timeout,
                socket.send(Message::text(message.to_string())),
            )
            .await
            {
                Ok(Ok(())) => {}
                Ok(Err(error)) => return ConnectionEnd::Lost(format!("send failed: {error}")),
                Err(_) => return ConnectionEnd::Lost("send timed out".into()),
            }
        }
    }
}

async fn until(deadline: Option<Instant>) {
    match deadline {
        Some(deadline) => sleep_until(deadline).await,
        None => pending().await,
    }
}
