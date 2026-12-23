package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

const (
	consumerAlpha = "consumer.alpha"
	consumerBeta  = "consumer.beta"
)

type websocketAccessSource struct {
	mu       sync.Mutex
	snapshot flint.AccessSnapshot
	failed   bool
}

func (s *websocketAccessSource) Load(context.Context) (flint.AccessSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed {
		return flint.AccessSnapshot{}, errors.New("catalogue unavailable")
	}
	return s.snapshot, nil
}

func (s *websocketAccessSource) replace(snapshot flint.AccessSnapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapshot = snapshot
	s.failed = false
}

func (s *websocketAccessSource) setFailed(failed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failed = failed
}

type websocketAccessFrame struct {
	Type  string `json:"type"`
	Topic string `json:"topic,omitempty"`
	ID    string `json:"id,omitempty"`
}

type websocketAccessCommand struct {
	Action string `json:"action"`
	Topic  string `json:"topic"`
}

type websocketAccessEvent struct {
	Topic string
	ID    string
}

type websocketAccessFixture struct {
	panel     *flint.Panel
	source    *websocketAccessSource
	appCtx    context.Context
	principal flint.Principal
	events    chan websocketAccessEvent
	conn      *websocket.Conn
}

func newWebsocketAccessFixture(t *testing.T, maxAge time.Duration) *websocketAccessFixture {
	t.Helper()
	principal := flint.Principal{Namespace: "consumer", Subject: "member"}
	source := &websocketAccessSource{snapshot: flint.AccessSnapshot{
		Generation: 1,
		Members:    []flint.Principal{principal},
		Roles: []flint.AccessRole{
			{ID: "alpha", Name: "Alpha", Permissions: []string{consumerAlpha}},
			{ID: "beta", Name: "Beta", Permissions: []string{consumerBeta}},
		},
		Assignments: []flint.AccessAssignment{
			{Principal: principal, RoleID: "alpha"},
			{Principal: principal, RoleID: "beta"},
		},
	}}
	panel := flint.New(flint.Config{ClientFS: consumerClientFS(flint.React)}, flint.Access(flint.AccessConfig{
		Headless: true, Source: source, Permissions: []string{consumerAlpha, consumerBeta},
		RefreshInterval: time.Hour, MaxAge: maxAge,
	}))
	client := openConsumer(t, panel, nil)
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	ready, cancel := context.WithTimeout(client.Context(), 3*time.Second)
	defer cancel()
	if err := panel.Access().WaitReady(ready); err != nil {
		t.Fatal(err)
	}

	fixture := &websocketAccessFixture{
		panel: panel, source: source, appCtx: client.Context(), principal: principal,
		events: make(chan websocketAccessEvent),
	}
	server := httptest.NewServer(http.HandlerFunc(fixture.serveWebsocket))
	t.Cleanup(server.Close)
	requestHeader := http.Header{"X-Test-Session": []string{"active"}}
	conn, response, err := websocket.DefaultDialer.DialContext(
		t.Context(), "ws"+strings.TrimPrefix(server.URL, "http")+"/events", requestHeader,
	)
	if err != nil {
		t.Fatalf("open WebSocket: %v, response: %v", err, response)
	}
	fixture.conn = conn
	t.Cleanup(func() { _ = conn.Close() })
	return fixture
}

func (f *websocketAccessFixture) serveWebsocket(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Test-Session") != "active" {
		http.Error(w, "invalid session", http.StatusUnauthorized)
		return
	}
	conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	baseCtx, cancel := context.WithCancel(f.appCtx)
	stopRequest := context.AfterFunc(r.Context(), cancel)
	readerDone := make(chan struct{})
	defer func() {
		stopRequest()
		cancel()
		_ = conn.Close()
		<-readerDone
	}()

	commands := make(chan websocketAccessCommand)
	go func() {
		defer close(readerDone)
		defer close(commands)
		for {
			var command websocketAccessCommand
			if err := conn.ReadJSON(&command); err != nil {
				return
			}
			select {
			case commands <- command:
			case <-baseCtx.Done():
				return
			}
		}
	}()

	ctx := flint.WithPrincipal(baseCtx, f.principal)
	updates := f.panel.Access().Watch(baseCtx)
	subscribed := make(map[string]bool)
	for {
		select {
		case command, ok := <-commands:
			if !ok {
				return
			}
			if command.Action != "subscribe" {
				return
			}
			if err := f.panel.Access().Check(ctx, command.Topic); err != nil {
				_ = conn.WriteJSON(websocketAccessFrame{Type: "denied", Topic: command.Topic})
				continue
			}
			subscribed[command.Topic] = true
			if err := conn.WriteJSON(websocketAccessFrame{Type: "subscribed", Topic: command.Topic}); err != nil {
				return
			}
		case _, ok := <-updates:
			if !ok {
				return
			}
			member, err := f.panel.Access().Membership(f.principal)
			if err != nil {
				continue
			}
			if !member {
				_ = conn.WriteControl(websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "membership revoked"),
					time.Now().Add(time.Second))
				return
			}
			for topic := range subscribed {
				if errors.Is(f.panel.Access().Check(ctx, topic), resource.ErrForbidden) {
					delete(subscribed, topic)
					if err := conn.WriteJSON(websocketAccessFrame{Type: "ended", Topic: topic}); err != nil {
						return
					}
				}
			}
		case event := <-f.events:
			member, err := f.panel.Access().Membership(f.principal)
			if err == nil && member && subscribed[event.Topic] && f.panel.Access().Check(ctx, event.Topic) == nil {
				if err := conn.WriteJSON(websocketAccessFrame{Type: "event", Topic: event.Topic, ID: event.ID}); err != nil {
					return
				}
			}
			if err := conn.WriteJSON(websocketAccessFrame{Type: "processed", ID: event.ID}); err != nil {
				return
			}
		}
	}
}

func (f *websocketAccessFixture) read(t *testing.T) websocketAccessFrame {
	t.Helper()
	if err := f.conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var frame websocketAccessFrame
	if err := f.conn.ReadJSON(&frame); err != nil {
		t.Fatal(err)
	}
	return frame
}

func (f *websocketAccessFixture) subscribe(t *testing.T, topic string) {
	t.Helper()
	if err := f.conn.WriteJSON(websocketAccessCommand{Action: "subscribe", Topic: topic}); err != nil {
		t.Fatal(err)
	}
	if got := f.read(t); got.Type != "subscribed" || got.Topic != topic {
		t.Fatalf("subscription reply = %+v", got)
	}
}

func (f *websocketAccessFixture) publishAndRead(t *testing.T, topic, id string, wantEvent bool) {
	t.Helper()
	select {
	case f.events <- websocketAccessEvent{Topic: topic, ID: id}:
	case <-time.After(3 * time.Second):
		t.Fatal("WebSocket adapter did not accept event")
	}
	if wantEvent {
		if got := f.read(t); got.Type != "event" || got.Topic != topic || got.ID != id {
			t.Fatalf("protected delivery = %+v", got)
		}
	}
	if got := f.read(t); got.Type != "processed" || got.ID != id {
		t.Fatalf("event processing fence = %+v", got)
	}
}

func (f *websocketAccessFixture) publishSnapshot(t *testing.T, snapshot flint.AccessSnapshot) {
	t.Helper()
	f.source.replace(snapshot)
	if err := f.panel.Access().NotifyChange(t.Context(), snapshot.Generation); err != nil {
		t.Fatal(err)
	}
	f.waitFor(t, func() bool { return f.panel.Access().Status().Generation == snapshot.Generation })
}

func (f *websocketAccessFixture) waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for !condition() {
		select {
		case <-deadline.C:
			t.Fatal("timed out waiting for access state")
		case <-ticker.C:
		}
	}
}

func TestConsumerWebSocketMembershipRevocation(t *testing.T) {
	t.Parallel()
	f := newWebsocketAccessFixture(t, 0)
	f.subscribe(t, consumerAlpha)
	f.publishAndRead(t, consumerAlpha, "before-revoke", true)
	f.publishSnapshot(t, flint.AccessSnapshot{Generation: 2})
	if err := f.conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	_, _, err := f.conn.ReadMessage()
	if !websocket.IsCloseError(err, websocket.ClosePolicyViolation) {
		t.Fatalf("silent client close = %v, want WebSocket 1008", err)
	}
}

func TestConsumerWebSocketPermissionRevocation(t *testing.T) {
	t.Parallel()
	f := newWebsocketAccessFixture(t, 0)
	f.subscribe(t, consumerAlpha)
	f.subscribe(t, consumerBeta)
	f.publishAndRead(t, consumerAlpha, "alpha-before", true)
	f.publishAndRead(t, consumerBeta, "beta-before", true)
	f.publishSnapshot(t, flint.AccessSnapshot{
		Generation: 2,
		Members:    []flint.Principal{f.principal},
		Roles: []flint.AccessRole{
			{ID: "alpha", Name: "Alpha", Permissions: []string{consumerAlpha}},
			{ID: "beta", Name: "Beta", Permissions: []string{consumerBeta}},
		},
		Assignments: []flint.AccessAssignment{{Principal: f.principal, RoleID: "beta"}},
	})
	if got := f.read(t); got.Type != "ended" || got.Topic != consumerAlpha {
		t.Fatalf("revoked subscription = %+v", got)
	}
	f.publishAndRead(t, consumerAlpha, "alpha-after", false)
	f.publishAndRead(t, consumerBeta, "beta-after", true)
}

func TestConsumerWebSocketUnavailableSnapshot(t *testing.T) {
	t.Parallel()
	const maxAge = 3 * time.Second
	f := newWebsocketAccessFixture(t, maxAge)
	f.subscribe(t, consumerAlpha)
	f.publishAndRead(t, consumerAlpha, "before-outage", true)
	f.source.setFailed(true)
	if err := f.panel.Access().NotifyChange(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	f.waitFor(t, func() bool { return f.panel.Access().Status().LastError != "" })
	// A failed refresh leaves the last snapshot usable until its observation
	// expires. Polling for that boundary races the three-second poll deadline.
	observed := f.panel.Access().Status().ObservedAt
	if observed.IsZero() || observed.After(time.Now()) {
		t.Fatalf("invalid access snapshot observation time: %v", observed)
	}
	time.Sleep(time.Until(observed.Add(maxAge)))
	if f.panel.Access().Ready() {
		t.Fatal("expired access snapshot still reports ready")
	}
	f.publishAndRead(t, consumerAlpha, "during-outage", false)
	f.publishSnapshot(t, flint.AccessSnapshot{
		Generation: 2,
		Members:    []flint.Principal{f.principal},
		Roles: []flint.AccessRole{
			{ID: "alpha", Name: "Alpha", Permissions: []string{consumerAlpha}},
			{ID: "beta", Name: "Beta", Permissions: []string{consumerBeta}},
		},
		Assignments: []flint.AccessAssignment{
			{Principal: f.principal, RoleID: "alpha"},
			{Principal: f.principal, RoleID: "beta"},
		},
	})
	f.waitFor(t, f.panel.Access().Ready)
	f.publishAndRead(t, consumerAlpha, "after-recovery", true)
}
