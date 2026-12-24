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

	"github.com/assurrussa/gowebsocket/pusher"
	"github.com/assurrussa/gowebsocket/pusher/control"
	"go.laravel.com/auth"
	"go.laravel.com/broadcast"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/realtime"
	"github.com/assurrussa/flint/resource"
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
	blocked := make(chan context.Context, 1)
	accepted := make(chan struct{}, 1)
	order := orderStateAPI{accepted: accepted, publisher: &broadcast.Reverb{
		AppID: appID, Key: appKey, Secret: appSecret, URL: socket,
		Client: &http.Client{Transport: gatewayHTTP200{}},
	}}
	store := buildReplica(t, source, newFixtureSessions(t), first.URL, socket, registry.Register, registry.Invalidate, true, order.routes)
	order.panel = store.panel
	seedOrderState(t, store.app.Context(t.Context()))
	first.mount(store.handler)
	var blockOnce atomic.Bool
	policy, err := control.NewAuthorizationHandler(appID, authToken,
		func(ctx context.Context, requests []pusher.AccessRequest) ([]pusher.AccessDecision, error) {
			var state orderState
			if event := requests[0].Event; event != nil && json.Unmarshal([]byte(event.Data), &state) == nil &&
				state.Revision == lostRevision && blockOnce.CompareAndSwap(false, true) {
				blocked <- ctx
				<-ctx.Done()
				return nil, ctx.Err()
			}
			decisions, err := authorize(ctx, store.module, requests)
			if err != nil {
				return nil, err
			}
			for i, request := range requests {
				if request.Event == nil && request.Channel == "presence-order.42" && decisions[i].Allowed &&
					order.refuseNextSubscription.CompareAndSwap(true, false) {
					decisions[i] = pusher.AccessDecision{Generation: decisions[i].Generation}
				}
			}
			return decisions, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	authorizer.mount(policy)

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

func seedOrderState(t *testing.T, ctx context.Context) {
	t.Helper()
	if _, err := db.Exec(ctx, "create table fixture_orders (id integer primary key, revision text not null)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "insert into fixture_orders (id, revision) values (42, 'initial')"); err != nil {
		t.Fatal(err)
	}
}

type orderStateAPI struct {
	panel                  *flint.Panel
	publisher              *broadcast.Reverb
	accepted               chan<- struct{}
	failNextRead           atomic.Bool
	refuseNextSubscription atomic.Bool
}

func (api *orderStateAPI) routes(r *routing.Router) {
	r.Get("/order-state", api.allow(api.read))
	r.Post("/order-state", api.allow(api.save))
	r.Post("/refuse-order-subscription", api.allow(func(*web.Request) *web.Response {
		api.refuseNextSubscription.Store(true)
		return web.NoContent()
	}))
}

func (api *orderStateAPI) allow(next func(*web.Request) *web.Response) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response {
		user := auth.ID(r)
		if user == "" {
			return web.Abort(http.StatusUnauthorized)
		}
		ctx := flint.WithPrincipal(r, who(user))
		if err := api.panel.Access().Check(ctx, "orders"); err != nil {
			switch {
			case errors.Is(err, access.ErrUnavailable):
				return web.Abort(http.StatusServiceUnavailable)
			case errors.Is(err, resource.ErrForbidden), errors.Is(err, access.ErrDenied):
				return web.Abort(http.StatusForbidden)
			default:
				return web.Abort(http.StatusServiceUnavailable)
			}
		}
		return next(r)
	}
}

func (api *orderStateAPI) read(r *web.Request) *web.Response {
	if api.failNextRead.CompareAndSwap(true, false) {
		return web.Abort(http.StatusServiceUnavailable)
	}
	revision, err := db.SelectOne[string](r, "select revision from fixture_orders where id = 42")
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(orderState{Revision: revision}).WithHeader("Cache-Control", "no-store")
}

func (api *orderStateAPI) save(r *web.Request) *web.Response {
	var state orderState
	if err := json.NewDecoder(r.Body).Decode(&state); err != nil || state.Revision == "" {
		return web.Abort(http.StatusBadRequest)
	}
	if _, err := db.Exec(r, "update fixture_orders set revision = ? where id = 42", state.Revision); err != nil {
		return web.Fail(err)
	}
	payload, err := json.Marshal(state)
	if err == nil {
		err = api.publisher.Publish(r, broadcast.Message{
			Name: "OrderChanged", Channels: []broadcast.Channel{broadcast.Presence("order.42")}, Data: payload,
		})
	}
	if err != nil {
		return web.Fail(&web.Error{Status: http.StatusBadGateway, Err: err})
	}
	if state.Revision == lostRevision {
		api.failNextRead.Store(true)
		api.accepted <- struct{}{}
	}
	return web.NoContent()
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
