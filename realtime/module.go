// Package realtime connects Flint access policies to a server that owns
// WebSocket subscriptions. Applications opt in by wiring one Module.
package realtime

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"go.laravel.com/broadcast"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
)

const (
	DefaultMaxRevocationDelay = 60 * time.Second
	// RenewalReserve covers the authorization round trip and scheduling.
	RenewalReserve = 5 * time.Second
)

// Identity comes from the authenticated browser request. SessionRef is an
// opaque revocable reference, not a login credential or a browser-supplied ID.
type Identity struct {
	Principal  flint.Principal
	SessionRef string
	// PresenceInfo is visible to the other members of an authorized channel.
	PresenceInfo map[string]any
}

// Session is a fresh observation of a single browser session, readable from
// any application replica. ObservedAt precedes the authoritative read.
type Session struct {
	Principal  flint.Principal
	ObservedAt time.Time
	ExpiresAt  time.Time
}

// ChannelAccess maps a validated wire channel to a registered permission and
// trusted scopes. CheckEvent enables an additional decision for each event.
type ChannelAccess struct {
	Permission string
	Scopes     []flintaccess.ScopeRef
	CheckEvent bool
	// MatchPrincipal is an optional hard boundary for this channel, including
	// panel owners. It receives the principal restored from the durable session.
	MatchPrincipal func(flint.Principal) bool
}

// Binding is a server-to-server association created before the browser gets
// its Pusher grant. The WebSocket server owns the association until disconnect.
type Binding struct {
	AppID          string `json:"appId"`
	SocketID       string `json:"socketId"`
	Channel        string `json:"channel"`
	Principal      string `json:"principal"`
	SessionRef     string `json:"sessionRef"`
	Generation     uint64 `json:"generation"`
	PresenceUserID string `json:"presenceUserId,omitempty"`
}

// Invalidation addresses a principal, a session, or an entire application.
type Invalidation struct {
	AppID         string `json:"appId"`
	Principal     string `json:"principal,omitempty"`
	SessionRef    string `json:"sessionRef,omitempty"`
	MinGeneration uint64 `json:"minGeneration"`
}

type Event struct {
	Name string `json:"name"`
	Data string `json:"data"`
}

type AccessRequest struct {
	AppID          string `json:"appId"`
	SocketID       string `json:"socketId"`
	Channel        string `json:"channel"`
	Principal      string `json:"principal"`
	SessionRef     string `json:"sessionRef"`
	PresenceUserID string `json:"presenceUserId,omitempty"`
	MinGeneration  uint64 `json:"minGeneration"`
	Event          *Event `json:"event,omitempty"`
}

// Decision.TTL is the remaining lifetime (nanoseconds on the wire). The
// sender adds it to the monotonic start of the check, at the latest.
type Decision struct {
	Allowed     bool          `json:"allowed"`
	Unavailable bool          `json:"unavailable,omitempty"`
	Generation  uint64        `json:"generation"`
	TTL         time.Duration `json:"ttl"`
	CheckEvent  bool          `json:"checkEvent,omitempty"`
}

type Config struct {
	Panel              *flint.Panel
	AppID              string
	MaxRevocationDelay time.Duration
	// Autonomous opts out of validation of RCU refresh timing. Both host
	// policies and the session source must supply bounded freshness evidence.
	Autonomous bool
	AppContext func(context.Context) context.Context
	Identity   func(*web.Request) (Identity, error)
	// ReadSession returns resource.ErrForbidden for an absent or revoked
	// session. Errors indicating temporary failure suspend the subscription.
	ReadSession        func(context.Context, string) (Session, error)
	Channel            func(context.Context, string) (ChannelAccess, error)
	RegisterBinding    func(context.Context, Binding) error
	NotifyInvalidation func(context.Context, Invalidation) error
	// DisableInvalidationSignals relies on lease renewal and expiry for
	// revocation. NotifyInvalidation is required when this option is false.
	DisableInvalidationSignals bool
}

type Module struct {
	cfg     Config
	running atomic.Bool
}

func New(cfg Config) (*Module, error) {
	if cfg.MaxRevocationDelay == 0 {
		cfg.MaxRevocationDelay = DefaultMaxRevocationDelay
	}
	if cfg.Panel == nil || !validAppID(cfg.AppID) || cfg.MaxRevocationDelay <= 0 ||
		cfg.AppContext == nil || cfg.Identity == nil || cfg.ReadSession == nil || cfg.Channel == nil ||
		cfg.RegisterBinding == nil || (!cfg.DisableInvalidationSignals && cfg.NotifyInvalidation == nil) {
		return nil, errors.New("flint realtime: invalid application, access window, or callbacks")
	}
	if !cfg.Autonomous {
		if err := cfg.Panel.Access().ValidateRevocationDelay(cfg.MaxRevocationDelay, RenewalReserve); err != nil {
			return nil, err
		}
	}
	return &Module{cfg: cfg}, nil
}

func validAppID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, ch := range id {
		if (ch < 'a' || ch > 'z') && (ch < 'A' || ch > 'Z') && (ch < '0' || ch > '9') && ch != '_' && ch != '-' {
			return false
		}
	}
	return true
}

// Private and Presence are callbacks for Laravel's registered channel
// patterns. The application chooses which patterns it owns.
func (m *Module) Private(r *web.Request) (bool, error) {
	_, err := m.bind(r, false)
	return err == nil, err
}

func (m *Module) Presence(r *web.Request) (*broadcast.Member, error) {
	return m.bind(r, true)
}

func (m *Module) RegisterPrivate(channels *routing.Channels, pattern string) {
	channels.PrivateRequest(pattern, m.Private)
}

func (m *Module) RegisterPresence(channels *routing.Channels, pattern string) {
	channels.PresenceRequest(pattern, m.Presence)
}

func (m *Module) bind(r *web.Request, presence bool) (*broadcast.Member, error) {
	var input struct {
		SocketID string `json:"socket_id"`    //nolint:tagliatelle // Pusher form fields.
		Channel  string `json:"channel_name"` //nolint:tagliatelle // Pusher form fields.
	}
	if err := r.BindInto(&input); err != nil {
		return nil, err
	}
	if err := broadcast.ValidateSocket(input.SocketID); err != nil {
		return nil, err
	}
	if (presence && !strings.HasPrefix(input.Channel, "presence-")) ||
		(!presence && !strings.HasPrefix(input.Channel, "private-")) {
		return nil, denied()
	}
	identity, err := m.cfg.Identity(r)
	switch {
	case errors.Is(err, flintaccess.ErrUnavailable):
		return nil, &web.Error{Status: http.StatusServiceUnavailable, Err: err}
	case isDenial(err):
		return nil, denied()
	case err != nil:
		return nil, err
	}
	if !identity.Principal.Valid() || identity.SessionRef == "" || len(identity.SessionRef) > 512 {
		return nil, denied()
	}
	key := PrincipalKey(identity.Principal)
	req := AccessRequest{
		AppID: m.cfg.AppID, SocketID: input.SocketID, Channel: input.Channel,
		Principal: key, SessionRef: identity.SessionRef,
	}
	if presence {
		req.PresenceUserID = key
	}
	decision := m.evaluate(r, req, make(map[string]sessionResult))
	if decision.Unavailable {
		return nil, &web.Error{Status: http.StatusServiceUnavailable, Err: flintaccess.ErrUnavailable}
	}
	if !decision.Allowed {
		return nil, denied()
	}
	binding := Binding{
		AppID: req.AppID, SocketID: req.SocketID, Channel: req.Channel, Principal: key,
		SessionRef: req.SessionRef, Generation: decision.Generation, PresenceUserID: req.PresenceUserID,
	}
	if err := m.cfg.RegisterBinding(r, binding); err != nil {
		return nil, &web.Error{Status: http.StatusServiceUnavailable, Err: err}
	}
	return &broadcast.Member{ID: key, Info: identity.PresenceInfo}, nil
}

func denied() error {
	return &web.Error{Status: http.StatusForbidden}
}

// PrincipalKey encodes both dimensions of Flint identity into a stable
// transport key without placing account IDs in presence rosters.
func PrincipalKey(p flint.Principal) string {
	h := sha256.Sum256([]byte(p.Namespace + "\x00" + p.Subject))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

type sessionResult struct {
	session Session
	err     error
}

// Authorize returns one decision per request, in order. It reuses a session
// observation within this call, including several tabs of the same session.
func (m *Module) Authorize(ctx context.Context, requests []AccessRequest) ([]Decision, error) {
	ctx = m.cfg.AppContext(ctx)
	if ctx == nil {
		return nil, errors.New("flint realtime: application context unavailable")
	}
	sessions := make(map[string]sessionResult)
	res := make([]Decision, len(requests))
	for i, request := range requests {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		res[i] = m.evaluate(ctx, request, sessions)
	}
	return res, nil
}

func (m *Module) evaluate(ctx context.Context, req AccessRequest, sessions map[string]sessionResult) Decision {
	if req.AppID != m.cfg.AppID || len(req.Principal) != 43 || req.SessionRef == "" || len(req.SessionRef) > 512 ||
		broadcast.ValidateSocket(req.SocketID) != nil {
		return Decision{}
	}

	channel, err := m.cfg.Channel(ctx, req.Channel)
	if err != nil || channel.Permission == "" {
		return Decision{Generation: req.MinGeneration, Unavailable: err != nil && !isDenial(err)}
	}
	result, cached := sessions[req.SessionRef]
	if !cached {
		result.session, result.err = m.cfg.ReadSession(ctx, req.SessionRef)
		sessions[req.SessionRef] = result
	}
	if result.err != nil {
		// The session is an independent source. Its authoritative denial
		// holds even when the requested Flint generation is newer.
		return Decision{Generation: req.MinGeneration, Unavailable: !isDenial(result.err)}
	}
	principal := result.session.Principal
	if !principal.Valid() || PrincipalKey(principal) != req.Principal ||
		(!result.session.ExpiresAt.IsZero() && !time.Now().Before(result.session.ExpiresAt)) ||
		(channel.MatchPrincipal != nil && !channel.MatchPrincipal(principal)) {
		return Decision{Generation: req.MinGeneration}
	}
	if result.session.ObservedAt.IsZero() || result.session.ObservedAt.After(time.Now()) {
		return Decision{Unavailable: true}
	}

	request := flintaccess.Request{
		Permission: channel.Permission, Scopes: channel.Scopes,
		Socket: &flintaccess.SocketAccess{
			Action: flintaccess.SocketSubscribe, AppID: req.AppID, SocketID: req.SocketID,
			Channel: req.Channel, SessionRef: req.SessionRef,
		},
	}
	if req.Event != nil {
		request.Socket.Action = flintaccess.SocketDeliver
		request.Socket.EventName = req.Event.Name
		request.Socket.EventData = req.Event.Data
	}
	observed, err := m.cfg.Panel.Access().Evaluate(flint.WithPrincipal(ctx, principal), request)
	if observed.Generation < req.MinGeneration || err != nil && !isDenial(err) {
		return Decision{Unavailable: true}
	}
	if err != nil {
		return Decision{Generation: observed.Generation}
	}
	now := time.Now()
	if observed.ObservedAt.IsZero() || observed.ObservedAt.After(now) {
		return Decision{Unavailable: true}
	}
	deadline := earlier(observed.ObservedAt, result.session.ObservedAt).Add(m.cfg.MaxRevocationDelay)
	if !observed.ValidUntil.IsZero() {
		deadline = earlier(deadline, observed.ValidUntil)
	}
	if !result.session.ExpiresAt.IsZero() {
		deadline = earlier(deadline, result.session.ExpiresAt)
	}
	ttl := deadline.Sub(now)
	if ttl <= 0 {
		return Decision{Unavailable: true}
	}
	return Decision{Allowed: true, Generation: observed.Generation, TTL: ttl, CheckEvent: channel.CheckEvent}
}

func earlier(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func isDenial(err error) bool {
	// A failed access check may carry a denial from its underlying source.
	if errors.Is(err, flintaccess.ErrUnavailable) {
		return false
	}
	return errors.Is(err, resource.ErrForbidden) || errors.Is(err, flintaccess.ErrDenied) ||
		errors.Is(err, flint.ErrUnauthenticated)
}

// RevokeSession sends a prompt signal for one session. Invoke it after
// invalidating that session in the source used by ReadSession.
// With DisableInvalidationSignals it only validates the session reference.
func (m *Module) RevokeSession(ctx context.Context, sessionRef string) error {
	if sessionRef == "" || len(sessionRef) > 512 {
		return errors.New("flint realtime: invalid session reference")
	}
	if m.cfg.DisableInvalidationSignals {
		return nil
	}
	return m.cfg.NotifyInvalidation(ctx, Invalidation{AppID: m.cfg.AppID, SessionRef: sessionRef})
}

// Run publishes applied RCU changes until ctx is canceled. Run once per
// application replica, after Access().Start. Delivery failures are retried as
// an application-wide invalidation so no partially sent event is lost.
// With DisableInvalidationSignals it returns immediately.
func (m *Module) Run(ctx context.Context) error {
	if m.cfg.DisableInvalidationSignals {
		return nil
	}
	if !m.running.CompareAndSwap(false, true) {
		return errors.New("flint realtime: invalidation worker is already running")
	}
	defer m.running.Store(false)
	for update := range m.cfg.Panel.Access().WatchChanges(ctx) {
		if ctx.Err() != nil {
			return nil
		}
		if err := m.notify(ctx, update); err != nil {
			return err
		}
	}
	return nil
}

func (m *Module) notify(ctx context.Context, update flintaccess.Invalidation) error {
	signal := Invalidation{AppID: m.cfg.AppID, MinGeneration: update.Generation}
	if len(update.Principals) == 0 {
		return m.retry(ctx, signal)
	}
	for _, principal := range update.Principals {
		signal.Principal = PrincipalKey(principal)
		if err := m.cfg.NotifyInvalidation(ctx, signal); err != nil {
			signal.Principal = ""
			return m.retry(ctx, signal)
		}
	}
	return nil
}

func (m *Module) retry(ctx context.Context, signal Invalidation) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if err := m.cfg.NotifyInvalidation(ctx, signal); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
