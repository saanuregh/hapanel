package ha

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/saanuregh/hapanel/internal/dashboard"
)

type (
	M = map[string]any
	A = []any
)

const testToken = "test-secret-token"

func TestEntitiesApplyAndDiffs(t *testing.T) {
	seeded := func() *Entities {
		e := NewEntities()
		e.Apply(M{"a": M{
			"light.desk": M{"s": "on", "a": M{"brightness": float64(100), "friendly_name": "Desk"}, "c": "x", "lc": 1.0},
			"switch.fan": M{"s": "off", "a": M{}, "c": M{"id": "y"}, "lu": 2.0},
		}}, true)
		return e
	}

	e := seeded()
	desk, ok := e.Get("light.desk")
	b, bok := desk.Number("brightness")
	if !ok || desk.State != "on" || desk.LastChanged != 1.0 || !bok || b != 100 {
		t.Fatalf("unexpected desk: %+v ok=%v b=%v/%v", desk, ok, b, bok)
	}

	changed := e.Apply(M{"c": M{"light.desk": M{"+": M{"s": "off", "lc": 9.5, "a": M{"brightness": float64(0), "color_mode": "hs"}}}}}, false)
	desk, _ = e.Get("light.desk")
	if !reflect.DeepEqual(changed, []string{"light.desk"}) || desk.State != "off" || desk.LastChanged != 9.5 ||
		desk.Attributes["friendly_name"] != "Desk" || desk.Attributes["color_mode"] != "hs" {
		t.Fatalf("unexpected merge: changed=%v desk=%+v", changed, desk)
	}
	if noop := e.Apply(M{"c": M{"light.desk": M{"+": M{"s": "off"}}}}, false); len(noop) != 0 {
		t.Fatalf("expected no-op suppressed, got %v", noop)
	}
	e.Apply(M{"c": M{"light.desk": M{"-": M{"a": A{"brightness"}}}}}, false)
	if desk, _ = e.Get("light.desk"); desk.Attributes["brightness"] != nil {
		t.Fatalf("brightness should be removed")
	}
	if rm := e.Apply(M{"r": A{"switch.fan"}}, false); !reflect.DeepEqual(rm, []string{"switch.fan"}) {
		t.Fatalf("rm = %v", rm)
	}
	if _, ok := e.Get("switch.fan"); ok {
		t.Fatalf("switch.fan should be gone")
	}
	if ghost := e.Apply(M{"c": M{"light.ghost": M{"+": M{"s": "on"}}}}, false); len(ghost) != 0 {
		t.Fatalf("ghost change should be ignored: %v", ghost)
	}
	e = seeded()
	if rep := e.Apply(M{"a": M{"sensor.temp": M{"s": "21", "a": M{}}}}, true); !reflect.DeepEqual(rep, []string{"light.desk", "sensor.temp", "switch.fan"}) {
		t.Fatalf("replace = %v", rep)
	}
	e = seeded()
	mixed := e.Apply(M{
		"a": M{"bad.one": "nope", "bad.two": M{"s": float64(5)}, "good.one": M{"s": "x"}},
		"r": A{float64(1), "light.desk"},
		"c": M{"switch.fan": M{"+": M{"s": float64(3), "a": A{}}, "-": M{"a": "x"}}},
	}, false)
	if !reflect.DeepEqual(mixed, []string{"good.one", "light.desk"}) || len(e.Apply("garbage", false)) != 0 {
		t.Fatalf("mixed = %v", mixed)
	}
}

func TestHistoryParseNumericSinceAndISOTime(t *testing.T) {
	parsed := ParseHistory(M{
		"sensor.t": A{M{"s": "26.2", "a": M{}, "lu": 10.5}, M{"s": "26.3", "lu": 20.0}, M{"lu": 3.0}, M{"s": "x"}},
		"light.a":  A{M{"s": "on", "lc": 5.0}},
		"junk":     float64(4),
	})
	want := []EntityHistory{
		{EntityID: "junk"},
		{EntityID: "light.a", Points: []Point{{Time: 5.0, State: "on"}}},
		{EntityID: "sensor.t", Points: []Point{{Time: 10.5, State: "26.2"}, {Time: 20.0, State: "26.3"}}},
	}
	if !reflect.DeepEqual(parsed, want) || ParseHistory(nil) != nil {
		t.Fatalf("ParseHistory = %#v, want %#v", parsed, want)
	}

	pts := []Point{{1.0, "5"}, {2.0, "7"}, {3.0, "unavailable"}, {4.0, "9"}, {5.0, "NaN"}}
	if got := NumericSince(pts, 2.5); !reflect.DeepEqual(got, []NumericPoint{{2.5, 7.0}, {4.0, 9.0}}) {
		t.Fatalf("NumericSince(2.5) = %v", got)
	}
	if got := NumericSince(pts, 0.0); !reflect.DeepEqual(got, []NumericPoint{{1.0, 5.0}, {2.0, 7.0}, {4.0, 9.0}}) {
		t.Fatalf("NumericSince(0.0) = %v", got)
	}
	if ISOTime(0) != "1970-01-01T00:00:00+00:00" || ISOTime(1_795_484_767) != "2026-11-24T01:46:07+00:00" {
		t.Fatalf("ISOTime mismatch: %s / %s", ISOTime(0), ISOTime(1_795_484_767))
	}
}

func TestControlsAllowlistAndDataGuards(t *testing.T) {
	if !Allowed("light.desk", "turn_on") || !Allowed("fan.purifier", "set_preset_mode") || !Allowed("remote.tv", "toggle") {
		t.Fatalf("expected allowed services")
	}
	for _, tc := range [][2]string{
		{"light.desk", "set_preset_mode"}, {"lock.door", "unlock"}, {"script.x", "turn_on"},
		{"nodot", "toggle"}, {"media_player.spotify", "volume_set"}, {"media_player.spotify", "toggle"},
		{"todo.list", "remove_item"}, {"todo.list", "add_item"},
	} {
		if Allowed(tc[0], tc[1]) {
			t.Fatalf("expected %s %s refused", tc[0], tc[1])
		}
	}
	if !CanToggle("switch.fan") || CanToggle("sensor.t") || CanToggle("media_player.spotify") || CanToggle("todo.list") {
		t.Fatalf("CanToggle mismatch")
	}
	for _, svc := range []string{"media_play_pause", "media_next_track", "media_previous_track"} {
		if !Allowed("media_player.spotify", svc) || !DataAllowed("media_player.spotify", svc, M{}) {
			t.Fatalf("media service %s should be allowed", svc)
		}
	}
	if !DataAllowed("todo.list", "update_item", M{"item": "uid-1", "status": "completed"}) {
		t.Fatalf("valid todo.update_item should be allowed")
	}
	for _, bad := range []M{
		nil, {"item": "uid-1", "status": "needs_action"}, {"item": "uid-1", "status": "completed", "rename": "x"},
		{"status": "completed"}, {"item": float64(4), "status": "completed"}, {"item": "uid-1", "status": "completed", "entity_id": "todo.other"},
	} {
		if DataAllowed("todo.list", "update_item", bad) {
			t.Fatalf("expected todo data %v refused", bad)
		}
	}
	for _, key := range []string{"entity_id", "device_id", "area_id", "floor_id", "label_id"} {
		if DataAllowed("light.desk", "turn_on", M{key: "x"}) {
			t.Fatalf("expected target key %s refused", key)
		}
	}
	if DataAllowed("light.desk", "turn_on", nil) || !DataAllowed("light.desk", "turn_on", M{"brightness_pct": float64(4)}) {
		t.Fatalf("light data check failed")
	}
}

func TestArtBaseAndFetchGuards(t *testing.T) {
	for _, tc := range []struct {
		url  string
		want ArtBase
	}{
		{"wss://ha.example.net/api/websocket", ArtBase{TLS: true, Host: "ha.example.net", Port: 443}},
		{"ws://192.168.1.5:8123/api/websocket", ArtBase{TLS: false, Host: "192.168.1.5", Port: 8123}},
		{"ws://ha.local", ArtBase{TLS: false, Host: "ha.local", Port: 80}},
		{"wss://ha.local:8443?x=1", ArtBase{TLS: true, Host: "ha.local", Port: 8443}},
		{"ws://[fd00::5]:8123/api", ArtBase{TLS: false, Host: "fd00::5", Port: 8123}},
		{"wss://[fd00::5]/api", ArtBase{TLS: true, Host: "fd00::5", Port: 443}},
	} {
		if got, ok := ParseArtBase(tc.url); !ok || got != tc.want {
			t.Fatalf("ParseArtBase(%q) = %+v, %v; want %+v", tc.url, got, ok, tc.want)
		}
	}
	for _, bad := range []string{
		"https://ha.local/api/websocket", "ha.local:8123", "ws://", "ws://:8123/api",
		"ws://ha.local:http/api", "ws://user@ha.local/api", "ws://[fd00::5/api",
		"wss://[::1]@evil.com/api", "wss://[::1]junk/api",
	} {
		if _, ok := ParseArtBase(bad); ok {
			t.Fatalf("ParseArtBase(%q) should fail", bad)
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "http://evil.example/cover.jpg", http.StatusFound)
		case "/huge":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(make([]byte, maxArtBody+1))
		case "/missing":
			http.NotFound(w, r)
		case "/ok":
			_, _ = w.Write([]byte("cover"))
		}
	}))
	defer srv.Close()
	base, ok := ParseArtBase("ws://" + strings.TrimPrefix(srv.URL, "http://") + "/api/websocket")
	if !ok {
		t.Fatalf("ParseArtBase failed for %s", srv.URL)
	}
	if _, err := FetchArt(context.Background(), base, "/missing?token=super-secret-value"); err == nil || strings.Contains(err.Error(), "super-secret-value") {
		t.Fatalf("expected error without token leak, got: %v", err)
	}
	for _, badPath := range []string{"https://evil.example/a", "//evil.example/a", "/bad path", "/bad\npath", "/redirect", "/huge"} {
		if _, err := FetchArt(context.Background(), base, badPath); err == nil {
			t.Fatalf("FetchArt(%q) should fail", badPath)
		}
	}
	if got, err := FetchArt(context.Background(), base, "/ok?token=t1"); err != nil || string(got) != "cover" {
		t.Fatalf("FetchArt(/ok) = %q, %v", got, err)
	}
}

// --- Behavioral client harness ---

type fakeHA struct {
	t      *testing.T
	srv    *httptest.Server
	wsURL  string
	accept chan *fakePeer
}

type fakePeer struct {
	t    *testing.T
	conn *websocket.Conn
	done chan struct{}
}

func newFakeHA(t *testing.T, artHandler func(http.ResponseWriter, *http.Request)) *fakeHA {
	t.Helper()
	f := &fakeHA{t: t, accept: make(chan *fakePeer, 4)}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/websocket" {
			c, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			c.SetReadLimit(maxWSReadBytes)
			p := &fakePeer{t: t, conn: c, done: make(chan struct{})}
			f.accept <- p
			<-p.done
			_ = c.CloseNow()
			return
		}
		if artHandler != nil {
			artHandler(w, r)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(f.srv.Close)
	f.wsURL = "ws://" + strings.TrimPrefix(f.srv.URL, "http://") + "/api/websocket"
	return f
}

func (f *fakeHA) nextPeer() *fakePeer {
	f.t.Helper()
	select {
	case p := <-f.accept:
		return p
	case <-time.After(3 * time.Second):
		f.t.Fatal("timed out waiting for client WS connection")
		return nil
	}
}

func (p *fakePeer) close() {
	select {
	case <-p.done:
	default:
		close(p.done)
	}
	_ = p.conn.CloseNow()
}

func (p *fakePeer) send(v any) {
	p.t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		p.t.Fatal(err)
	}
	p.sendRaw(string(b))
}

func (p *fakePeer) sendRaw(s string) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := p.conn.Write(ctx, websocket.MessageText, []byte(s)); err != nil {
		p.t.Fatalf("peer send: %v", err)
	}
}

func (p *fakePeer) recv() M {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, data, err := p.conn.Read(ctx)
	if err != nil {
		p.t.Fatalf("peer recv: %v", err)
	}
	var m M
	if err := json.Unmarshal(data, &m); err != nil {
		p.t.Fatalf("peer unmarshal: %v", err)
	}
	return m
}

func (p *fakePeer) expect(want M) {
	p.t.Helper()
	got := p.recv()
	wb, _ := json.Marshal(want)
	var norm M
	_ = json.Unmarshal(wb, &norm)
	if !reflect.DeepEqual(got, norm) {
		p.t.Fatalf("WS msg mismatch:\n got: %#v\nwant: %#v", got, norm)
	}
}

func (p *fakePeer) authenticate() {
	p.send(M{"type": "auth_required"})
	p.expect(M{"type": "auth", "access_token": testToken})
	p.send(M{"type": "auth_ok"})
}
func (p *fakePeer) result(id uint64, r any) {
	p.send(M{"id": id, "type": "result", "success": true, "result": r})
}
func (p *fakePeer) event(id uint64, ev any) { p.send(M{"id": id, "type": "event", "event": ev}) }

func (p *fakePeer) handshake(dash string, cfg M, entityIDs []string) {
	p.authenticate()
	wantCfg := M{"id": 1, "type": "lovelace/config"}
	if dash != "" {
		wantCfg["url_path"] = dash
	}
	p.expect(wantCfg)
	p.expect(M{"id": 2, "type": "subscribe_events", "event_type": "lovelace_updated"})
	p.result(1, cfg)
	p.result(2, nil)
	p.expect(M{"id": 3, "type": "subscribe_entities", "entity_ids": entityIDs})
	p.result(3, nil)
}

func quickTiming() Timing {
	return Timing{PingEvery: 10 * time.Second, PongTimeout: 2 * time.Second, BackoffStart: 20 * time.Millisecond, BackoffMax: 80 * time.Millisecond, HistoryEvery: 10 * time.Minute}
}

func nextUpdate(t *testing.T, ch <-chan Update) Update {
	t.Helper()
	select {
	case u := <-ch:
		return u
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Update")
		return Update{}
	}
}

func expectStart(t *testing.T, ch <-chan Update) {
	t.Helper()
	u1, u2, u3 := nextUpdate(t, ch), nextUpdate(t, ch), nextUpdate(t, ch)
	if u1.Kind != UpdateConnection || u1.Connection.Kind != ConnectionConnecting ||
		u2.Kind != UpdateConnection || u2.Connection.Kind != ConnectionConnected ||
		u3.Kind != UpdateLayout || u3.Layout == nil || u3.LayoutErr != nil {
		t.Fatalf("unexpected start sequence: %+v / %+v / %+v", u1, u2, u3)
	}
}

func waitDone(t *testing.T, done <-chan struct{}, label string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("Run did not exit: %s", label)
	}
}

func configA() M {
	return M{"views": A{M{"cards": A{
		M{"type": "tile", "entity": "light.desk"},
		M{"type": "tile", "entity": "script.movie", "tap_action": M{
			"action": "perform-action", "perform_action": "scene.turn_on",
			"target": M{"entity_id": "scene.movie"}, "data": M{"transition": 2},
		}},
		M{"type": "tile", "entity": "sensor.temp", "tap_action": M{"action": "none"}},
	}}}}
}

func configB() M {
	return M{"views": A{M{"cards": A{
		M{"type": "tile", "entity": "switch.fan"},
		M{"type": "tile", "entity": "light.desk"},
	}}}}
}

func startClient(t *testing.T, wsURL, dash string, timing Timing) (chan Command, chan Update, chan struct{}) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cmds := make(chan Command, 16)
	updates := make(chan Update, 64)
	done := make(chan struct{})
	go func() {
		defer close(done)
		Run(ctx, ClientConfig{URL: wsURL, Token: testToken, Dashboard: dash, Timing: timing}, cmds, func(u Update) {
			updates <- u
		})
	}()
	t.Cleanup(func() {
		cancel()
		waitDone(t, done, "cleanup")
	})
	return cmds, updates, done
}

func TestAuthOKLoadsLayoutStatesDiffsAndTaps(t *testing.T) {
	fake := newFakeHA(t, nil)
	cmds, updates, _ := startClient(t, fake.wsURL, "panel", quickTiming())
	cmds <- Command{Kind: CommandTap, Generation: 0}

	peer := fake.nextPeer()
	defer peer.close()
	peer.handshake("panel", configA(), []string{"light.desk", "script.movie", "sensor.temp"})
	expectStart(t, updates)

	peer.event(3, M{"a": M{
		"light.desk":  M{"s": "on", "a": M{"friendly_name": "Desk"}, "lc": 1.0},
		"sensor.temp": M{"s": "21", "a": M{}},
	}})
	if u := nextUpdate(t, updates); u.Kind != UpdateStates || len(u.States) != 2 || u.States[0].State.State != "on" {
		t.Fatalf("unexpected initial states: %+v", u)
	}

	peer.event(3, M{
		"c": M{"light.desk": M{"+": M{"s": "off", "a": M{"brightness": 0}}}},
		"r": A{"sensor.temp"},
	})
	if u := nextUpdate(t, updates); u.Kind != UpdateStates || len(u.States) != 2 || u.States[0].State.State != "off" || u.States[1].State != nil {
		t.Fatalf("unexpected diff states: %+v", u)
	}

	cmds <- Command{Kind: CommandTap, Generation: 1, Card: 0}
	peer.expect(M{"id": 4, "type": "call_service", "domain": "homeassistant", "service": "toggle", "target": M{"entity_id": "light.desk"}})
	cmds <- Command{Kind: CommandTap, Generation: 1, Card: 1}
	peer.expect(M{"id": 5, "type": "call_service", "domain": "scene", "service": "turn_on", "target": M{"entity_id": "scene.movie"}, "service_data": M{"transition": 2}})
	cmds <- Command{Kind: CommandTap, Generation: 1, Card: 2}
	cmds <- Command{Kind: CommandTap, Generation: 1, Card: 9}
	cmds <- Command{Kind: CommandTap, Generation: 1, Card: 0}
	peer.expect(M{"id": 6, "type": "call_service", "domain": "homeassistant", "service": "toggle", "target": M{"entity_id": "light.desk"}})
}

func TestAuthInvalidAndCommandChannelClose(t *testing.T) {
	fake := newFakeHA(t, nil)
	_, updates, done := startClient(t, fake.wsURL, "panel", quickTiming())
	peer := fake.nextPeer()
	peer.send(M{"type": "auth_required"})
	peer.expect(M{"type": "auth", "access_token": testToken})
	peer.send(M{"type": "auth_invalid", "message": "Invalid access token"})
	peer.close()
	waitDone(t, done, "auth_invalid")
	if u1, u2 := nextUpdate(t, updates), nextUpdate(t, updates); u1.Connection.Kind != ConnectionConnecting || u2.Connection.Kind != ConnectionAuthFailed {
		t.Fatalf("unexpected auth_invalid updates: %+v / %+v", u1, u2)
	}

	cmds2, _, done2 := startClient(t, fake.wsURL, "panel", quickTiming())
	peer2 := fake.nextPeer()
	peer2.authenticate()
	_ = peer2.recv()
	close(cmds2)
	waitDone(t, done2, "cmds closed")
	peer2.close()
}

func TestLovelaceReloadDefaultDashboardAndMalformedFrames(t *testing.T) {
	fake := newFakeHA(t, nil)
	cmds, updates, _ := startClient(t, fake.wsURL, "", quickTiming())
	peer := fake.nextPeer()
	defer peer.close()

	peer.handshake("", configA(), []string{"light.desk", "script.movie", "sensor.temp"})
	expectStart(t, updates)

	peer.sendRaw("{not json")
	peer.event(3, "not an object")
	peer.event(3, M{"a": M{"light.desk": M{"s": "on", "a": M{}}}})
	_ = nextUpdate(t, updates)

	peer.event(2, M{"event_type": "lovelace_updated", "data": M{"url_path": "other"}})
	peer.event(2, M{"event_type": "lovelace_updated", "data": M{}})
	peer.expect(M{"id": 4, "type": "lovelace/config"})
	peer.result(4, configB())
	if u := nextUpdate(t, updates); u.Kind != UpdateLayout || u.Layout == nil {
		t.Fatalf("expected reloaded Layout, got %+v", u)
	}
	peer.expect(M{"id": 5, "type": "unsubscribe_events", "subscription": 3})
	peer.expect(M{"id": 6, "type": "subscribe_entities", "entity_ids": []string{"light.desk", "switch.fan"}})

	cmds <- Command{Kind: CommandTap, Generation: 1, Card: 0}
	cmds <- Command{Kind: CommandTap, Generation: 2, Card: 0}
	peer.expect(M{"id": 7, "type": "call_service", "domain": "homeassistant", "service": "toggle", "target": M{"entity_id": "switch.fan"}})

	peer.event(2, M{"event_type": "lovelace_updated", "data": M{"url_path": nil}})
	peer.expect(M{"id": 8, "type": "lovelace/config"})
	peer.send(M{"id": 8, "type": "result", "success": false, "error": M{"code": "config_not_found", "message": "No config found."}})
	if u := nextUpdate(t, updates); u.Kind != UpdateLayout || u.LayoutErr == nil || u.LayoutErr.Kind != dashboard.LayoutErrorUnavailable {
		t.Fatalf("expected LayoutErrorUnavailable, got %+v", u)
	}
}

func TestReconnectPersistsEntitiesAndGenerationAndMissingPongRetries(t *testing.T) {
	fake := newFakeHA(t, nil)
	timing := Timing{
		PingEvery: 50 * time.Millisecond, PongTimeout: 50 * time.Millisecond,
		BackoffStart: 15 * time.Millisecond, BackoffMax: 60 * time.Millisecond, HistoryEvery: 10 * time.Minute,
	}
	cmds, updates, _ := startClient(t, fake.wsURL, "panel", timing)

	peer1 := fake.nextPeer()
	peer1.handshake("panel", configA(), []string{"light.desk", "script.movie", "sensor.temp"})
	expectStart(t, updates)
	peer1.event(3, M{"a": M{"light.desk": M{"s": "on", "a": M{}}, "sensor.temp": M{"s": "21", "a": M{}}}})
	_ = nextUpdate(t, updates)

	peer1.expect(M{"id": 4, "type": "ping"})
	peer1.send(M{"id": 4, "type": "pong"})
	peer1.expect(M{"id": 5, "type": "ping"})
	if u := nextUpdate(t, updates); u.Kind != UpdateConnection || u.Connection.Kind != ConnectionRetrying || u.Connection.Seconds != 1 {
		t.Fatalf("expected Retrying(1), got %+v", u)
	}
	peer1.close()

	peer2 := fake.nextPeer()
	defer peer2.close()
	peer2.handshake("panel", configA(), []string{"light.desk", "script.movie", "sensor.temp"})
	expectStart(t, updates)
	peer2.event(3, M{"a": M{"light.desk": M{"s": "off", "a": M{}}}})
	if u := nextUpdate(t, updates); u.Kind != UpdateStates || len(u.States) != 2 || u.States[1].EntityID != "sensor.temp" || u.States[1].State != nil {
		t.Fatalf("expected sensor.temp removed on reconnect, got %+v", u)
	}
	cmds <- Command{Kind: CommandTap, Generation: 1, Card: 1}
	cmds <- Command{Kind: CommandTap, Generation: 2, Card: 0}
	peer2.expect(M{"id": 4, "type": "call_service", "domain": "homeassistant", "service": "toggle", "target": M{"entity_id": "light.desk"}})
}

func TestForecastsTrendsControlsAndHistoryPadding(t *testing.T) {
	cfg := M{"views": A{M{"cards": A{
		M{"type": "weather-forecast", "entity": "weather.home"},
		M{"type": "tile", "entity": "sensor.temp", "features": A{M{"type": "trend-graph", "hours_to_show": 6}}},
		M{"type": "tile", "entity": "light.desk"},
	}}}}
	fake := newFakeHA(t, nil)
	cmds, updates, _ := startClient(t, fake.wsURL, "panel", quickTiming())
	peer := fake.nextPeer()
	defer peer.close()

	peer.handshake("panel", cfg, []string{"light.desk", "sensor.temp", "sun.sun", "weather.home"})
	expectStart(t, updates)

	peer.event(3, M{"a": M{
		"weather.home": M{"s": "sunny", "a": M{"supported_features": 1}},
		"sensor.temp":  M{"s": "21", "a": M{}},
		"light.desk":   M{"s": "on", "a": M{}},
	}})
	_ = nextUpdate(t, updates)

	if h := peer.recv(); h["id"] != float64(4) || h["type"] != "history/history_during_period" {
		t.Fatalf("unexpected history req: %+v", h)
	}
	peer.expect(M{"id": 5, "type": "weather/subscribe_forecast", "entity_id": "weather.home", "forecast_type": "daily"})
	peer.send(M{"id": 5, "type": "result", "success": false, "error": M{"code": "not_found", "message": "loading"}})
	peer.result(4, M{"sensor.temp": A{M{"s": "20", "lu": 1.0}}})
	if u := nextUpdate(t, updates); u.Kind != UpdateHistory || len(u.History) != 1 || u.History[0].EntityID != "sensor.temp" {
		t.Fatalf("unexpected history update: %+v", u)
	}

	peer.event(3, M{"c": M{"weather.home": M{"+": M{"s": "rainy"}}}})
	_ = nextUpdate(t, updates)
	peer.expect(M{"id": 6, "type": "weather/subscribe_forecast", "entity_id": "weather.home", "forecast_type": "daily"})
	peer.result(6, nil)
	peer.event(6, M{"type": "daily", "forecast": A{M{"datetime": "2026-11-23T18:30:00+00:00", "temperature": 27.0}}})
	if u := nextUpdate(t, updates); u.Kind != UpdateForecast || u.EntityID != "weather.home" || u.ForecastKind != dashboard.ForecastDaily {
		t.Fatalf("unexpected forecast update: %+v", u)
	}

	cmds <- Command{Kind: CommandCall, EntityID: "light.desk", Service: "lock", Data: M{}}
	cmds <- Command{Kind: CommandCall, EntityID: "light.attic", Service: "turn_on", Data: M{}}
	cmds <- Command{Kind: CommandCall, EntityID: "light.desk", Service: "turn_on", Data: M{"brightness_pct": 40}}
	peer.expect(M{"id": 7, "type": "call_service", "domain": "light", "service": "turn_on", "target": M{"entity_id": "light.desk"}, "service_data": M{"brightness_pct": 40}})

	cmds <- Command{Kind: CommandHistory, EntityID: "light.attic", Hours: 24}
	cmds <- Command{Kind: CommandHistory, EntityID: "light.desk", Hours: 24}
	if h2 := peer.recv(); h2["id"] != float64(8) {
		t.Fatalf("expected id 8 history, got %+v", h2)
	}
	peer.result(8, M{})
	if u := nextUpdate(t, updates); u.Kind != UpdateHistory || len(u.History) != 1 || u.History[0].EntityID != "light.desk" || len(u.History[0].Points) != 0 {
		t.Fatalf("expected padded empty history, got %+v", u)
	}
}

func TestTodosCalendarsAndAlbumArtDedupAndRetry(t *testing.T) {
	cfg := M{"views": A{M{"cards": A{
		M{"type": "media-control", "entity": "media_player.den"},
		M{"type": "calendar", "entities": A{"calendar.work", "calendar.family"}},
		M{"type": "todo-list", "entity": "todo.chores"},
		M{"type": "tile", "entity": "calendar.other"},
	}}}}
	attempts := 0
	fake := newFakeHA(t, func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte("cover-bytes"))
	})
	cmds, updates, _ := startClient(t, fake.wsURL, "panel", quickTiming())
	peer := fake.nextPeer()
	defer peer.close()

	peer.handshake("panel", cfg, []string{"calendar.family", "calendar.other", "calendar.work", "media_player.den", "todo.chores"})
	expectStart(t, updates)
	peer.expect(M{"id": 4, "type": "todo/item/subscribe", "entity_id": "todo.chores"})
	peer.result(4, nil)

	peer.event(4, M{"items": A{M{"uid": "1", "summary": "Water plants", "status": "needs_action"}}})
	if u := nextUpdate(t, updates); u.Kind != UpdateTodoItems || u.EntityID != "todo.chores" {
		t.Fatalf("unexpected todo update: %+v", u)
	}

	cmds <- Command{Kind: CommandCalendarWindow, Start: "2026-11-01T00:00:00Z", End: "2027-01-24T00:00:00Z"}
	peer.expect(M{"id": 5, "type": "calendar/event/subscribe", "entity_id": "calendar.family", "start": "2026-11-01T00:00:00Z", "end": "2027-01-24T00:00:00Z"})
	peer.expect(M{"id": 6, "type": "calendar/event/subscribe", "entity_id": "calendar.work", "start": "2026-11-01T00:00:00Z", "end": "2027-01-24T00:00:00Z"})
	peer.event(5, M{"events": A{}})
	if u := nextUpdate(t, updates); u.Kind != UpdateCalendarEvents || u.EntityID != "calendar.family" {
		t.Fatalf("unexpected calendar update: %+v", u)
	}

	path := "/api/media_player_proxy/media_player.den?token=t1"
	peer.event(3, M{"a": M{"media_player.den": M{"s": "playing", "a": M{"entity_picture": path}}}})
	_ = nextUpdate(t, updates)
	time.Sleep(50 * time.Millisecond)

	peer.event(3, M{"c": M{"media_player.den": M{"+": M{"s": "paused"}}}})
	_ = nextUpdate(t, updates)
	if u := nextUpdate(t, updates); u.Kind != UpdateArt || u.EntityID != "media_player.den" || u.ArtURL != path || string(u.ArtBytes) != "cover-bytes" {
		t.Fatalf("unexpected art update: %+v", u)
	}

	cmds <- Command{Kind: CommandCall, EntityID: "todo.chores", Service: "update_item", Data: M{"item": "1", "status": "needs_action"}}
	cmds <- Command{Kind: CommandCall, EntityID: "todo.chores", Service: "update_item", Data: M{"item": "1", "status": "completed"}}
	peer.expect(M{"id": 7, "type": "call_service", "domain": "todo", "service": "update_item", "target": M{"entity_id": "todo.chores"}, "service_data": M{"item": "1", "status": "completed"}})
}

func TestSessionActionResults(t *testing.T) {
	entities := NewEntities()
	var gen uint64
	s := newSession(testToken, "panel", entities, &gen)

	var got []Update
	collect := func(u Update) { got = append(got, u) }
	takeResults := func() []Update {
		var out []Update
		for _, u := range got {
			if u.Kind == UpdateActionResult {
				out = append(out, u)
			}
		}
		got = got[:0]
		return out
	}

	// Unauthenticated commands fail immediately when tracked and emit nothing when untracked.
	s.command(Command{Kind: CommandTap, Generation: 1, Card: 0, ActionID: 1}, collect)
	s.command(Command{Kind: CommandCall, EntityID: "light.desk", Service: "turn_on", Data: M{}, ActionID: 2}, collect)
	s.command(Command{Kind: CommandTap, Generation: 1, Card: 0}, collect)
	if res := takeResults(); !reflect.DeepEqual(res, []Update{
		{Kind: UpdateActionResult, ActionID: 1, ActionOK: false, ActionErr: "Offline"},
		{Kind: UpdateActionResult, ActionID: 2, ActionOK: false, ActionErr: "Offline"},
	}) {
		t.Fatalf("unauthenticated action results = %+v", res)
	}
	if len(s.outbox) != 0 {
		t.Fatalf("expected empty outbox before auth, got %+v", s.outbox)
	}

	// Authenticate and load a layout covering toggle, call, none, more-info, and non-tile cards.
	s.handle(M{"type": "auth_ok"}, collect)
	cfgID := s.configRequest
	cfg := M{"views": A{M{"cards": A{
		M{"type": "tile", "entity": "light.desk"},
		M{"type": "tile", "entity": "script.movie", "tap_action": M{
			"action": "perform-action", "perform_action": "scene.turn_on",
			"target": M{"entity_id": "scene.movie"}, "data": M{"transition": 2},
		}},
		M{"type": "tile", "entity": "sensor.temp", "tap_action": M{"action": "none"}},
		M{"type": "tile", "entity": "light.lamp", "tap_action": M{"action": "more-info"}},
		M{"type": "media-control", "entity": "media_player.den"},
	}}}}
	s.handle(M{"id": cfgID, "type": "result", "success": true, "result": cfg}, collect)
	s.outbox = nil
	got = nil

	lastOutID := func() uint64 {
		t.Helper()
		if len(s.outbox) == 0 {
			t.Fatal("expected outbox message")
		}
		id, ok := asUint64(s.outbox[len(s.outbox)-1]["id"])
		if !ok {
			t.Fatalf("missing outbox id in %+v", s.outbox[len(s.outbox)-1])
		}
		return id
	}

	// Tracked taps: toggle succeeds, custom call fails with HA error text.
	s.command(Command{Kind: CommandTap, Generation: gen, Card: 0, ActionID: 10}, collect)
	id10 := lastOutID()
	s.command(Command{Kind: CommandTap, Generation: gen, Card: 1, ActionID: 11}, collect)
	id11 := lastOutID()

	s.handle(M{"id": id10, "type": "result", "success": true, "result": nil}, collect)
	s.handle(M{"id": id11, "type": "result", "success": false, "error": M{"code": "home_assistant_error", "message": "Scene missing"}}, collect)
	if res := takeResults(); !reflect.DeepEqual(res, []Update{
		{Kind: UpdateActionResult, ActionID: 10, ActionOK: true, ActionErr: ""},
		{Kind: UpdateActionResult, ActionID: 11, ActionOK: false, ActionErr: "home_assistant_error (Scene missing)"},
	}) {
		t.Fatalf("tap action results = %+v", res)
	}

	// Stale generation, out-of-bounds, non-tile, none, and more-info taps fail immediately as Unavailable.
	s.command(Command{Kind: CommandTap, Generation: gen + 1, Card: 0, ActionID: 12}, collect)
	s.command(Command{Kind: CommandTap, Generation: gen, Page: 1, Card: 0, ActionID: 13}, collect)
	s.command(Command{Kind: CommandTap, Generation: gen, Section: 1, Card: 0, ActionID: 14}, collect)
	s.command(Command{Kind: CommandTap, Generation: gen, Card: 9, ActionID: 15}, collect)
	s.command(Command{Kind: CommandTap, Generation: gen, Card: 4, ActionID: 16}, collect)
	s.command(Command{Kind: CommandTap, Generation: gen, Card: 2, ActionID: 17}, collect)
	s.command(Command{Kind: CommandTap, Generation: gen, Card: 3, ActionID: 18}, collect)
	if res := takeResults(); !reflect.DeepEqual(res, []Update{
		{Kind: UpdateActionResult, ActionID: 12, ActionOK: false, ActionErr: "Unavailable"},
		{Kind: UpdateActionResult, ActionID: 13, ActionOK: false, ActionErr: "Unavailable"},
		{Kind: UpdateActionResult, ActionID: 14, ActionOK: false, ActionErr: "Unavailable"},
		{Kind: UpdateActionResult, ActionID: 15, ActionOK: false, ActionErr: "Unavailable"},
		{Kind: UpdateActionResult, ActionID: 16, ActionOK: false, ActionErr: "Unavailable"},
		{Kind: UpdateActionResult, ActionID: 17, ActionOK: false, ActionErr: "Unavailable"},
		{Kind: UpdateActionResult, ActionID: 18, ActionOK: false, ActionErr: "Unavailable"},
	}) {
		t.Fatalf("unavailable tap results = %+v", res)
	}

	// Tracked CommandCall: allowed succeeds/fails; disallowed service/data/entity fails as Refused.
	s.command(Command{Kind: CommandCall, EntityID: "light.desk", Service: "turn_on", Data: M{"brightness_pct": 50}, ActionID: 20}, collect)
	id20 := lastOutID()
	s.command(Command{Kind: CommandCall, EntityID: "light.desk", Service: "turn_off", Data: M{}, ActionID: 21}, collect)
	id21 := lastOutID()
	s.command(Command{Kind: CommandCall, EntityID: "light.desk", Service: "lock", Data: M{}, ActionID: 22}, collect)
	s.command(Command{Kind: CommandCall, EntityID: "light.desk", Service: "turn_on", Data: M{"entity_id": "light.other"}, ActionID: 23}, collect)
	s.command(Command{Kind: CommandCall, EntityID: "light.attic", Service: "turn_on", Data: M{}, ActionID: 24}, collect)

	s.handle(M{"id": id20, "type": "result", "success": true, "result": nil}, collect)
	s.handle(M{"id": id21, "type": "result", "success": false}, collect)
	if res := takeResults(); !reflect.DeepEqual(res, []Update{
		{Kind: UpdateActionResult, ActionID: 22, ActionOK: false, ActionErr: "Refused"},
		{Kind: UpdateActionResult, ActionID: 23, ActionOK: false, ActionErr: "Refused"},
		{Kind: UpdateActionResult, ActionID: 24, ActionOK: false, ActionErr: "Refused"},
		{Kind: UpdateActionResult, ActionID: 20, ActionOK: true, ActionErr: ""},
		{Kind: UpdateActionResult, ActionID: 21, ActionOK: false, ActionErr: "no code (no message)"},
	}) {
		t.Fatalf("call action results = %+v", res)
	}

	// Out-of-order resolution exercises swapRemove across multiple pending actions.
	s.command(Command{Kind: CommandTap, Generation: gen, Card: 0, ActionID: 30}, collect)
	id30 := lastOutID()
	s.command(Command{Kind: CommandTap, Generation: gen, Card: 0, ActionID: 31}, collect)
	id31 := lastOutID()
	s.command(Command{Kind: CommandTap, Generation: gen, Card: 0, ActionID: 32}, collect)
	id32 := lastOutID()

	s.handle(M{"id": id31, "type": "result", "success": true}, collect)
	s.handle(M{"id": id30, "type": "result", "success": false, "error": M{"code": "failed", "message": "boom"}}, collect)
	s.handle(M{"id": id32, "type": "result", "success": true}, collect)
	if res := takeResults(); !reflect.DeepEqual(res, []Update{
		{Kind: UpdateActionResult, ActionID: 31, ActionOK: true, ActionErr: ""},
		{Kind: UpdateActionResult, ActionID: 30, ActionOK: false, ActionErr: "failed (boom)"},
		{Kind: UpdateActionResult, ActionID: 32, ActionOK: true, ActionErr: ""},
	}) {
		t.Fatalf("out-of-order results = %+v", res)
	}

	// Untracked commands (ActionID == 0) emit zero UpdateActionResult updates.
	s.command(Command{Kind: CommandTap, Generation: gen, Card: 0}, collect)
	uID1 := lastOutID()
	s.command(Command{Kind: CommandTap, Generation: gen + 1, Card: 0}, collect)
	s.command(Command{Kind: CommandCall, EntityID: "light.desk", Service: "lock", Data: M{}}, collect)
	s.command(Command{Kind: CommandCall, EntityID: "light.desk", Service: "turn_on", Data: M{}}, collect)
	uID2 := lastOutID()
	s.handle(M{"id": uID1, "type": "result", "success": true}, collect)
	s.handle(M{"id": uID2, "type": "result", "success": false, "error": M{"code": "err", "message": "nope"}}, collect)
	if res := takeResults(); len(res) != 0 {
		t.Fatalf("expected zero UpdateActionResult for untracked commands, got %+v", res)
	}

	// failPendingActions flushes and clears all pending actions.
	s.command(Command{Kind: CommandTap, Generation: gen, Card: 0, ActionID: 40}, collect)
	s.command(Command{Kind: CommandCall, EntityID: "light.desk", Service: "turn_on", Data: M{}, ActionID: 41}, collect)
	s.failPendingActions("socket closed", collect)
	s.failPendingActions("second call", collect)
	if res := takeResults(); !reflect.DeepEqual(res, []Update{
		{Kind: UpdateActionResult, ActionID: 40, ActionOK: false, ActionErr: "socket closed"},
		{Kind: UpdateActionResult, ActionID: 41, ActionOK: false, ActionErr: "socket closed"},
	}) {
		t.Fatalf("failPendingActions results = %+v", res)
	}
	s.command(Command{Kind: CommandTap, Generation: gen, Card: 0, ActionID: 42}, collect)
	s.failPendingActions("", nil)
	if len(s.pendingActions) != 0 {
		t.Fatalf("expected pendingActions cleared after nil updates, got %+v", s.pendingActions)
	}
}

func TestClientOfflineAndDisconnectFailActions(t *testing.T) {
	fake := newFakeHA(t, nil)
	timing := Timing{
		PingEvery:    10 * time.Second,
		PongTimeout:  2 * time.Second,
		BackoffStart: 250 * time.Millisecond,
		BackoffMax:   500 * time.Millisecond,
		HistoryEvery: 10 * time.Minute,
	}
	cmds, updates, done := startClient(t, fake.wsURL, "panel", timing)

	// 1. In-flight actions fail immediately when the socket drops.
	peer1 := fake.nextPeer()
	peer1.handshake("panel", configA(), []string{"light.desk", "script.movie", "sensor.temp"})
	expectStart(t, updates)

	cmds <- Command{Kind: CommandTap, Generation: 1, Card: 0, ActionID: 101}
	cmds <- Command{Kind: CommandCall, EntityID: "light.desk", Service: "turn_on", Data: M{"brightness_pct": 50}, ActionID: 102}
	cmds <- Command{Kind: CommandTap, Generation: 1, Card: 0}
	peer1.expect(M{"id": 4, "type": "call_service", "domain": "homeassistant", "service": "toggle", "target": M{"entity_id": "light.desk"}})
	peer1.expect(M{"id": 5, "type": "call_service", "domain": "light", "service": "turn_on", "target": M{"entity_id": "light.desk"}, "service_data": M{"brightness_pct": 50}})
	peer1.expect(M{"id": 6, "type": "call_service", "domain": "homeassistant", "service": "toggle", "target": M{"entity_id": "light.desk"}})

	peer1.close()

	u1, u2, u3 := nextUpdate(t, updates), nextUpdate(t, updates), nextUpdate(t, updates)
	if u1.Kind != UpdateActionResult || u1.ActionID != 101 || u1.ActionOK || u1.ActionErr != "Disconnected" {
		t.Fatalf("expected Disconnected failure for action 101, got %+v", u1)
	}
	if u2.Kind != UpdateActionResult || u2.ActionID != 102 || u2.ActionOK || u2.ActionErr != "Disconnected" {
		t.Fatalf("expected Disconnected failure for action 102, got %+v", u2)
	}
	if u3.Kind != UpdateConnection || u3.Connection.Kind != ConnectionRetrying {
		t.Fatalf("expected ConnectionRetrying after disconnect failures, got %+v", u3)
	}

	// 2. Commands arriving during waitBackoff fail immediately with Offline (untracked emits nothing).
	cmds <- Command{Kind: CommandTap, Generation: 1, Card: 0, ActionID: 201}
	cmds <- Command{Kind: CommandCall, EntityID: "light.desk", Service: "turn_on", Data: M{}, ActionID: 202}
	cmds <- Command{Kind: CommandTap, Generation: 1, Card: 0}

	b1, b2 := nextUpdate(t, updates), nextUpdate(t, updates)
	if !reflect.DeepEqual(b1, Update{Kind: UpdateActionResult, ActionID: 201, ActionOK: false, ActionErr: "Offline"}) ||
		!reflect.DeepEqual(b2, Update{Kind: UpdateActionResult, ActionID: 202, ActionOK: false, ActionErr: "Offline"}) {
		t.Fatalf("expected Offline during waitBackoff, got %+v / %+v", b1, b2)
	}

	// 3. Pre-auth command on the reconnected socket fails immediately with Offline.
	peer2 := fake.nextPeer()
	defer peer2.close()
	if u := nextUpdate(t, updates); u.Kind != UpdateConnection || u.Connection.Kind != ConnectionConnecting {
		t.Fatalf("expected ConnectionConnecting, got %+v", u)
	}
	cmds <- Command{Kind: CommandCall, EntityID: "light.desk", Service: "turn_on", Data: M{}, ActionID: 250}
	if u := nextUpdate(t, updates); !reflect.DeepEqual(u, Update{Kind: UpdateActionResult, ActionID: 250, ActionOK: false, ActionErr: "Offline"}) {
		t.Fatalf("expected Offline before auth_ok, got %+v", u)
	}

	peer2.handshake("panel", configA(), []string{"light.desk", "script.movie", "sensor.temp"})
	if uConn, uLayout := nextUpdate(t, updates), nextUpdate(t, updates); uConn.Kind != UpdateConnection || uConn.Connection.Kind != ConnectionConnected || uLayout.Kind != UpdateLayout {
		t.Fatalf("expected Connected + Layout after reconnect, got %+v / %+v", uConn, uLayout)
	}

	// 4. Normal success round-trip, then closing cmds fails an in-flight action before Run exits.
	cmds <- Command{Kind: CommandTap, Generation: 2, Card: 0, ActionID: 301}
	peer2.expect(M{"id": 4, "type": "call_service", "domain": "homeassistant", "service": "toggle", "target": M{"entity_id": "light.desk"}})
	peer2.result(4, nil)
	if u := nextUpdate(t, updates); !reflect.DeepEqual(u, Update{Kind: UpdateActionResult, ActionID: 301, ActionOK: true, ActionErr: ""}) {
		t.Fatalf("expected success for action 301, got %+v", u)
	}

	cmds <- Command{Kind: CommandTap, Generation: 2, Card: 0, ActionID: 302}
	peer2.expect(M{"id": 5, "type": "call_service", "domain": "homeassistant", "service": "toggle", "target": M{"entity_id": "light.desk"}})
	close(cmds)
	if u := nextUpdate(t, updates); u.Kind != UpdateActionResult || u.ActionID != 302 || u.ActionOK || u.ActionErr != "Disconnected" {
		t.Fatalf("expected Disconnected failure for action 302 on cmds close, got %+v", u)
	}
	waitDone(t, done, "cmds closed")
}
