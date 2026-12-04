package echo_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"sync/atomic"
	"testing"
	"time"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/realtime"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/gowebsocket/pusher"
	"github.com/assurrussa/gowebsocket/pusher/control"
	"go.laravel.com/broadcast"
	"go.laravel.com/db"
)

const lostRevision = "before-restart"

type orderState struct {
	Revision string `json:"revision"`
}

func testStandaloneRestart(t *testing.T) {
	first, authorizer := listen(t), listen(t)
	old := startGateway(t, first.URL, authorizer.URL, gatewayAddresses{})
	socket := "http://" + old.public
	registry, err := realtime.NewControlClient("http://"+old.control, appID, controlToken)
	if err != nil {
		t.Fatal(err)
	}
	source := &accessSource{checkOrderEvents: true}
	// Anna has a valid fixture session and panel membership, but lacks the order grant.
	source.revoked.Store(true)
	store := buildReplica(t, source, first.URL, socket, registry.Register, registry.Invalidate, false)
	blocked := make(chan context.Context, 1)
	accepted := make(chan struct{}, 1)
	var blockOnce atomic.Bool
	policy, err := control.NewAuthorizationHandler(appID, authToken,
		func(ctx context.Context, requests []pusher.AccessRequest) ([]pusher.AccessDecision, error) {
			var order orderState
			if event := requests[0].Event; event != nil && json.Unmarshal([]byte(event.Data), &order) == nil &&
				order.Revision == lostRevision && blockOnce.CompareAndSwap(false, true) {
				blocked <- ctx
				<-ctx.Done()
				return nil, ctx.Err()
			}
			return authorize(ctx, store.module, requests)
		})
	if err != nil {
		t.Fatal(err)
	}
	authorizer.mount(policy)
	startOrderAPI(t, first, store, source, socket, accepted)

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	cmd := exec.CommandContext(ctx, "node", "restart.mjs", first.URL, socket)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 2 * time.Second
	browserDone := make(chan struct{})
	var browserErr error
	go func() {
		defer close(browserDone)
		output, err := cmd.CombinedOutput()
		if err != nil {
			browserErr = fmt.Errorf("Echo restart browser: %w\n%s", err, output)
		}
	}()
	defer func() {
		cancel()
		<-browserDone
	}()
	var policyContext context.Context
	select {
	case policyContext = <-blocked:
	case <-browserDone:
		t.Fatalf("browser exited before the event policy was blocked: %v", browserErr)
	case <-ctx.Done():
		t.Fatal("timed out waiting for the event policy")
	}
	select {
	case <-accepted:
	case <-policyContext.Done():
		t.Fatal("gateway did not return HTTP 200 while the event policy was blocked")
	case <-browserDone:
		t.Fatalf("browser exited before the publication was accepted: %v", browserErr)
	}
	if policyContext.Err() != nil {
		t.Fatal("event policy finished before the process was stopped")
	}
	if err := old.kill(); err != nil {
		t.Fatal(err)
	}
	replacement := startGateway(t, first.URL, authorizer.URL, old.gatewayAddresses)
	if replacement.gatewayAddresses != old.gatewayAddresses {
		t.Fatalf("gateway restarted with different listener addresses: %+v", replacement.gatewayAddresses)
	}
	<-browserDone
	if browserErr != nil {
		t.Fatal(browserErr)
	}
}

func startOrderAPI(t *testing.T, host *listener, store *replica, source *accessSource, socket string, accepted chan<- struct{}) {
	t.Helper()
	ctx := store.app.Context(t.Context())
	if _, err := db.Exec(ctx, "create table fixture_orders (id integer primary key, revision text not null)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "insert into fixture_orders (id, revision) values (42, 'initial')"); err != nil {
		t.Fatal(err)
	}
	publisher := &broadcast.Reverb{
		AppID: appID, Key: appKey, Secret: appSecret, URL: socket,
		Client: &http.Client{Transport: gatewayHTTP200{}},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/order-state", func(w http.ResponseWriter, r *http.Request) {
		ctx := store.app.Context(r.Context())
		session, err := source.readSession(ctx, r.Header.Get("X-Test-Session"))
		if err == nil {
			ctx = flint.WithPrincipal(ctx, session.Principal)
			err = store.panel.CheckAccess(ctx, "orders")
		}
		if err != nil {
			status := http.StatusServiceUnavailable
			if errors.Is(err, resource.ErrForbidden) || errors.Is(err, flint.ErrAccessDenied) {
				status = http.StatusForbidden
			}
			http.Error(w, http.StatusText(status), status)
			return
		}

		if r.Method == http.MethodGet {
			revision, err := db.SelectOne[string](ctx, "select revision from fixture_orders where id = 42")
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(orderState{Revision: revision})
			return
		}
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var state orderState
		if err := json.NewDecoder(r.Body).Decode(&state); err != nil || state.Revision == "" {
			http.Error(w, "invalid fixture order", http.StatusBadRequest)
			return
		}
		if _, err := db.Exec(ctx, "update fixture_orders set revision = ? where id = 42", state.Revision); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		payload, err := json.Marshal(state)
		if err == nil {
			err = publisher.Publish(ctx, broadcast.Message{
				Name: "OrderChanged", Channels: []broadcast.Channel{broadcast.Presence("order.42")}, Data: payload,
			})
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		if state.Revision == lostRevision {
			accepted <- struct{}{}
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("/", store.handler)
	host.mount(mux)
}

type gatewayHTTP200 struct{}

func (gatewayHTTP200) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		return nil, fmt.Errorf("gateway returned HTTP %d, wanted HTTP 200", res.StatusCode)
	}
	return res, nil
}
