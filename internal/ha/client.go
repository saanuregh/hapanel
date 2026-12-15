package ha

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/saanuregh/hapanel/internal/dashboard"
)

// CommandKind identifies the action sent from the UI/view to the HA client.
type CommandKind int

const (
	CommandTap CommandKind = iota
	CommandCall
	CommandHistory
	CommandCalendarWindow
)

// Command is an instruction sent from the view to the HA WebSocket loop.
type Command struct {
	Kind       CommandKind
	ActionID   uint64
	Generation uint64
	Page       int
	Section    int
	Card       int
	EntityID   string
	Service    string
	Data       map[string]any
	Hours      uint32
	Start      string
	End        string
}

// UpdateKind identifies the payload carried in an Update.
type UpdateKind int

const (
	UpdateConnection UpdateKind = iota
	UpdateLayout
	UpdateStates
	UpdateHistory
	UpdateForecast
	UpdateCalendarEvents
	UpdateTodoItems
	UpdateArt
	UpdateActionResult
)

// ConnectionKind describes the lifecycle state of the WebSocket connection.
type ConnectionKind int

const (
	ConnectionConnecting ConnectionKind = iota
	ConnectionConnected
	ConnectionAuthFailed
	ConnectionRetrying
)

// ConnectionState reports connection status and retry countdown.
type ConnectionState struct {
	Kind    ConnectionKind
	Seconds uint64
}

// EntityChange reports one entity's updated state, or nil when removed.
type EntityChange struct {
	EntityID string
	State    *EntityState
}

// Update is pushed from the HA client to the view.
type Update struct {
	Kind         UpdateKind
	Connection   ConnectionState
	Layout       *dashboard.Layout
	LayoutErr    *dashboard.LayoutError
	States       []EntityChange
	History      []EntityHistory
	EntityID     string
	ForecastKind dashboard.ForecastKind
	Forecast     map[string]any
	Events       map[string]any
	Items        map[string]any
	ArtURL       string
	ArtBytes     []byte
	ActionID     uint64
	ActionOK     bool
	ActionErr    string
}

// Timing controls heartbeat, reconnect backoff, and periodic history refresh intervals.
type Timing struct {
	PingEvery    time.Duration
	PongTimeout  time.Duration
	BackoffStart time.Duration
	BackoffMax   time.Duration
	HistoryEvery time.Duration
}

// DefaultTiming returns the production connection timing defaults.
func DefaultTiming() Timing {
	return Timing{
		PingEvery:    30 * time.Second,
		PongTimeout:  10 * time.Second,
		BackoffStart: 1 * time.Second,
		BackoffMax:   30 * time.Second,
		HistoryEvery: 15 * time.Minute,
	}
}

func (t Timing) withDefaults() Timing {
	d := DefaultTiming()
	if t.PingEvery <= 0 {
		t.PingEvery = d.PingEvery
	}
	if t.PongTimeout <= 0 {
		t.PongTimeout = d.PongTimeout
	}
	if t.BackoffStart <= 0 {
		t.BackoffStart = d.BackoffStart
	}
	if t.BackoffMax <= 0 {
		t.BackoffMax = d.BackoffMax
	}
	if t.HistoryEvery <= 0 {
		t.HistoryEvery = d.HistoryEvery
	}
	return t
}

// ClientConfig configures Run.
type ClientConfig struct {
	URL       string
	Token     string
	Dashboard string
	Timing    Timing
}

type connEndKind int

const (
	connEndAuthFailed connEndKind = iota
	connEndStopped
	connEndLost
)

type connEnd struct {
	kind   connEndKind
	reason string
}

type wsReadMsg struct {
	msgType websocket.MessageType
	data    []byte
	err     error
}

type artFetchResult struct {
	entityID string
	path     string
	bytes    []byte
	err      error
}

const maxWSReadBytes = 16 * 1024 * 1024

// Run connects to Home Assistant and reconnects with exponential backoff until
// HA rejects the token, cmds closes, or ctx is canceled.
func Run(ctx context.Context, cfg ClientConfig, cmds <-chan Command, onUpdate func(Update)) {
	if ctx == nil {
		ctx = context.Background()
	}
	if onUpdate == nil {
		onUpdate = func(Update) {}
	}
	timing := cfg.Timing.withDefaults()

	artBase, hasArtBase := ParseArtBase(cfg.URL)
	if !hasArtBase {
		fmt.Fprintln(os.Stderr, "hapanel: no album art: URL names no ws:// or wss:// host")
	}

	// Kept across connections so the first event after a reconnect reports removed entities
	// and stale taps from an older layout generation are dropped.
	entities := NewEntities()
	var layoutGeneration uint64
	backoff := timing.BackoffStart

	for {
		if ctx.Err() != nil {
			return
		}
		onUpdate(Update{
			Kind:       UpdateConnection,
			Connection: ConnectionState{Kind: ConnectionConnecting},
		})

		sess := newSession(cfg.Token, cfg.Dashboard, entities, &layoutGeneration)
		var basePtr *ArtBase
		if hasArtBase {
			basePtr = &artBase
		}
		end := runConnection(ctx, sess, cfg.URL, basePtr, timing, cmds, onUpdate, &backoff)

		switch end.kind {
		case connEndAuthFailed:
			onUpdate(Update{
				Kind:       UpdateConnection,
				Connection: ConnectionState{Kind: ConnectionAuthFailed},
			})
			return
		case connEndStopped:
			return
		case connEndLost:
			fmt.Fprintf(os.Stderr, "hapanel: connection lost: %s\n", end.reason)
		}

		seconds := uint64((backoff + time.Second - 1) / time.Second)
		onUpdate(Update{
			Kind:       UpdateConnection,
			Connection: ConnectionState{Kind: ConnectionRetrying, Seconds: seconds},
		})
		if !waitBackoff(ctx, backoff, cmds, onUpdate) {
			return
		}
		backoff = min(backoff*2, timing.BackoffMax)
	}
}

// waitBackoff sleeps for delay while draining commands, failing any tracked actions.
// Returns false if ctx is canceled or cmds closes.
func waitBackoff(ctx context.Context, delay time.Duration, cmds <-chan Command, onUpdate func(Update)) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-timer.C:
			return true
		case cmd, ok := <-cmds:
			if !ok {
				return false
			}
			fmt.Fprintf(os.Stderr, "hapanel: not connected, dropped command %v\n", cmd.Kind)
			emitActionResult(onUpdate, cmd.ActionID, false, "Offline")
		}
	}
}

func runConnection(
	ctx context.Context,
	sess *session,
	wsURL string,
	artBase *ArtBase,
	timing Timing,
	cmds <-chan Command,
	onUpdate func(Update),
	backoff *time.Duration,
) (res connEnd) {
	defer func() {
		reason := "Disconnected"
		if res.kind == connEndAuthFailed {
			reason = "Auth failed"
		}
		sess.failPendingActions(reason, onUpdate)
	}()
	// A server that accepts the socket but never finishes auth counts as dead, like a lost pong.
	handshakeDeadline := time.Now().Add(timing.PingEvery + timing.PongTimeout)
	dialCtx, dialCancel := context.WithDeadline(ctx, handshakeDeadline)
	conn, _, err := websocket.Dial(dialCtx, wsURL, nil)
	dialCancel()
	if err != nil {
		if ctx.Err() != nil {
			return connEnd{kind: connEndStopped}
		}
		if dialCtx.Err() != nil {
			return connEnd{kind: connEndLost, reason: "connect timed out"}
		}
		return connEnd{kind: connEndLost, reason: fmt.Sprintf("connect failed: %v", err)}
	}
	conn.SetReadLimit(maxWSReadBytes)

	connCtx, connCancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() {
		connCancel()
		_ = conn.CloseNow()
		wg.Wait()
	}()

	readCh := make(chan wsReadMsg, 1)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			msgType, data, rerr := conn.Read(connCtx)
			select {
			case readCh <- wsReadMsg{msgType: msgType, data: data, err: rerr}:
			case <-connCtx.Done():
				return
			}
			if rerr != nil {
				return
			}
		}
	}()

	artResults := make(chan artFetchResult, 8)
	pingTicker := time.NewTicker(timing.PingEvery)
	defer pingTicker.Stop()
	historyTicker := time.NewTicker(timing.HistoryEvery)
	defer historyTicker.Stop()

	deadlineTimer := time.NewTimer(time.Until(handshakeDeadline))
	defer deadlineTimer.Stop()
	deadlineActive := true

	resetDeadline := func(target *time.Time) {
		if !deadlineTimer.Stop() && deadlineActive {
			select {
			case <-deadlineTimer.C:
			default:
			}
		}
		if target == nil {
			deadlineActive = false
			return
		}
		d := time.Until(*target)
		if d < 0 {
			d = 0
		}
		deadlineTimer.Reset(d)
		deadlineActive = true
	}

	for {
		var deadlineCh <-chan time.Time
		if deadlineActive {
			deadlineCh = deadlineTimer.C
		}
		var pingCh <-chan time.Time
		if sess.authenticated && sess.pendingPing == nil {
			pingCh = pingTicker.C
		}
		var historyCh <-chan time.Time
		if sess.authenticated {
			historyCh = historyTicker.C
		}

		var end *connEnd
		select {
		case <-ctx.Done():
			return connEnd{kind: connEndStopped}

		case msg := <-readCh:
			if msg.err != nil {
				if ctx.Err() != nil {
					return connEnd{kind: connEndStopped}
				}
				return connEnd{kind: connEndLost, reason: msg.err.Error()}
			}
			if msg.msgType == websocket.MessageText {
				wasAuth := sess.authenticated
				hadPing := sess.pendingPing != nil
				end = sess.receive(msg.data, onUpdate)
				if !wasAuth && sess.authenticated {
					*backoff = timing.BackoffStart
					pingTicker.Reset(timing.PingEvery)
					resetDeadline(nil)
				} else if hadPing && sess.pendingPing == nil {
					resetDeadline(nil)
				}
			}

		case cmd, ok := <-cmds:
			if !ok {
				return connEnd{kind: connEndStopped}
			}
			sess.command(cmd, onUpdate)

		case <-historyCh:
			sess.requestTrends()
			sess.subscribeForecasts()

		case <-pingCh:
			now := time.Now()
			sess.ping(now)
			pongAt := now.Add(timing.PongTimeout)
			resetDeadline(&pongAt)

		case res := <-artResults:
			if res.err != nil {
				sess.artFailed(res.entityID, res.path)
				fmt.Fprintf(os.Stderr, "hapanel: album art for %s: %v\n", res.entityID, res.err)
			} else {
				onUpdate(Update{
					Kind:     UpdateArt,
					EntityID: res.entityID,
					ArtURL:   res.path,
					ArtBytes: res.bytes,
				})
			}

		case <-deadlineCh:
			deadlineActive = false
			if sess.authenticated {
				return connEnd{kind: connEndLost, reason: "no pong in time"}
			}
			return connEnd{kind: connEndLost, reason: "no auth in time"}
		}

		if end != nil {
			return *end
		}

		if len(sess.artWanted) > 0 {
			for _, req := range sess.artWanted {
				if artBase != nil {
					base := *artBase
					eid := req.entityID
					path := req.path
					wg.Add(1)
					go func() {
						defer wg.Done()
						bytes, ferr := FetchArt(connCtx, base, path)
						select {
						case artResults <- artFetchResult{
							entityID: eid,
							path:     path,
							bytes:    bytes,
							err:      ferr,
						}:
						case <-connCtx.Done():
						}
					}()
				}
			}
			sess.artWanted = sess.artWanted[:0]
		}

		if len(sess.outbox) > 0 {
			for _, outMsg := range sess.outbox {
				payload, merr := json.Marshal(outMsg)
				if merr != nil {
					return connEnd{kind: connEndLost, reason: fmt.Sprintf("marshal failed: %v", merr)}
				}
				writeCtx, writeCancel := context.WithTimeout(connCtx, timing.PongTimeout)
				werr := conn.Write(writeCtx, websocket.MessageText, payload)
				writeCancel()
				if werr != nil {
					if ctx.Err() != nil {
						return connEnd{kind: connEndStopped}
					}
					if writeCtx.Err() == context.DeadlineExceeded {
						return connEnd{kind: connEndLost, reason: "send timed out"}
					}
					return connEnd{kind: connEndLost, reason: fmt.Sprintf("send failed: %v", werr)}
				}
			}
			sess.outbox = sess.outbox[:0]
		}
	}
}
