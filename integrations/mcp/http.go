package flintmcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/ext"
	coremcp "github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
)

const (
	metadataPrefix = "/.well-known/oauth-protected-resource"
	readScope      = "flint.read"
	proposeScope   = "flint.propose"
	protocol       = "2026-07-28"
	maxRequests    = 120
	maxConcurrent  = 16
)

type remoteReader interface {
	reader
	RemoteGrantID() string
	DiscloseProposalTools()
	ProposalScopeRequired(operation, resourceKey string) bool
	CheckRemote(ctx context.Context) error
}

type httpSession struct {
	remoteReader
	propose bool
}

type endpoint struct {
	origin, resource, issuer, metadata string
	verify                             VerifyAccessToken
	open                               func(context.Context, Identity) (remoteReader, error)
	slots                              chan struct{}
	clients                            map[string]*clientLimit
}

// Only declared clients have counters. Untrusted subjects, tokens and network
// addresses cannot grow this map.
type clientLimit struct {
	mu    sync.Mutex
	until time.Time
	calls int
}

func (l *clientLimit) allow() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := time.Now(); !now.Before(l.until) {
		l.until, l.calls = now.Add(time.Minute), 0
	}
	if l.calls == maxRequests {
		return false
	}
	l.calls++
	return true
}

func newEndpoint(spec RemoteSpec, u *url.URL) *endpoint {
	origin := "https://" + u.Host
	clients := make(map[string]*clientLimit, len(spec.config.Clients))
	for _, c := range spec.config.Clients {
		clients[c.ID] = new(clientLimit)
	}
	return &endpoint{
		origin: origin, resource: spec.config.URL, issuer: spec.config.Issuer,
		metadata: origin + metadataPrefix + u.Path,
		verify:   spec.verify, clients: clients, slots: make(chan struct{}, maxConcurrent),
		open: func(ctx context.Context, id Identity) (remoteReader, error) {
			return ext.MCP(flint.From(ctx)).OpenRemote(ctx, id)
		},
	}
}

func (e *endpoint) challenge(scope string) string {
	return fmt.Sprintf("Bearer resource_metadata=%q, scope=%q", e.metadata, scope)
}

func (e *endpoint) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	if !boundRequestIO(ctx, w) {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if origins := r.Header.Values("Origin"); len(origins) > 1 || len(origins) == 1 && !strings.EqualFold(origins[0], e.origin) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	select {
	case e.slots <- struct{}{}:
		defer func() { <-e.slots }()
	default:
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	session, status := e.authorize(ctx, w.Header(), r.Header.Values("Authorization"))
	if status != 0 {
		w.WriteHeader(status)
		return
	}
	if !requestHeadersValid(r.Header) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	// Do not forward credentials into the SDK's RequestExtra.
	request := r.Clone(ctx)
	request.Header.Del("Authorization")
	request.Header.Del("Cookie")
	e.serveTools(w, request, session)
}

// Context cancellation alone cannot interrupt a blocked body read or write.
// Let net/http reset the deadlines after its final flush and body drain.
func boundRequestIO(ctx context.Context, w http.ResponseWriter) bool {
	if ctx.Value(http.LocalAddrContextKey) == nil {
		return true // In-process dispatch has no network connection.
	}
	deadline, _ := ctx.Deadline()
	controller := http.NewResponseController(w)
	return controller.SetReadDeadline(deadline) == nil && controller.SetWriteDeadline(deadline) == nil
}

func requestHeadersValid(header http.Header) bool {
	versions := header.Values("Mcp-Protocol-Version")
	if len(versions) != 1 || versions[0] != protocol || len(header.Values("Mcp-Method")) != 1 ||
		len(header.Values("Mcp-Name")) > 1 {
		return false
	}
	// Keep long-lived subscriptions out of this bounded JSON transport.
	// The SDK also checks the header against the actual JSON-RPC method.
	switch header.Get("Mcp-Method") {
	case "server/discover", "tools/list", "tools/call", "ping":
		return true
	}
	return false
}

var bearer = regexp.MustCompile(`(?i)^Bearer +([a-z0-9._~+/-]+=*)$`)

func (e *endpoint) authenticate(ctx context.Context, headers []string) (Identity, error) {
	if len(headers) != 1 || len(headers[0]) > maxInput {
		return Identity{}, ErrInvalidToken
	}
	match := bearer.FindStringSubmatch(headers[0])
	if match == nil || strings.HasPrefix(match[1], "flint_mcp_") {
		return Identity{}, ErrInvalidToken
	}
	id, err := e.verify(ctx, match[1])
	if err != nil {
		return Identity{}, err
	}
	now := time.Now()
	if id.Issuer != e.issuer || id.Subject == "" || id.ClientID == "" || !slices.Contains(id.Audience, e.resource) ||
		id.IssuedAt.IsZero() || id.IssuedAt.After(now) || !id.ExpiresAt.After(now) {
		return Identity{}, ErrInvalidToken
	}
	return id, nil
}

func (e *endpoint) authorize(ctx context.Context, h http.Header, credentials []string) (*httpSession, int) {
	id, err := e.authenticate(ctx, credentials)
	if errors.Is(err, ErrInvalidToken) {
		h.Set("WWW-Authenticate", e.challenge(readScope))
		return nil, http.StatusUnauthorized
	}
	if err != nil || ctx.Err() != nil {
		return nil, http.StatusServiceUnavailable
	}
	limit := e.clients[id.ClientID]
	if limit == nil {
		return nil, http.StatusForbidden
	}
	if !limit.allow() {
		return nil, http.StatusTooManyRequests
	}
	if !slices.Contains(id.Scopes, readScope) {
		h.Set("WWW-Authenticate", e.challenge(readScope)+`, error="insufficient_scope"`)
		return nil, http.StatusForbidden
	}
	r, err := e.open(ctx, id)
	if err != nil {
		return nil, e.accessStatus(h, err)
	}
	return &httpSession{remoteReader: r, propose: slices.Contains(id.Scopes, proposeScope)}, 0
}

func (e *endpoint) accessStatus(h http.Header, err error) int {
	switch {
	case errors.Is(err, flint.ErrUnauthenticated):
		h.Set("WWW-Authenticate", e.challenge(readScope))
		return http.StatusUnauthorized
	case errors.Is(err, flintaccess.ErrDenied), errors.Is(err, resource.ErrNotFound), errors.Is(err, resource.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, coremcp.ErrLimited):
		return http.StatusTooManyRequests
	default:
		return http.StatusServiceUnavailable
	}
}

// The SDK server, its guard and all registered tool closures live for exactly
// one request. A second user can never inherit a previous reader or context.
func (e *endpoint) serveTools(w http.ResponseWriter, r *http.Request, session *httpSession) {
	ctx := r.Context()
	logger := slog.Default().With("grant", session.RemoteGrantID())
	var stepUp atomic.Bool
	var access proposalAccess
	if session.propose {
		access.create, access.update = session.ProposalTools()
		access.listed = session.DiscloseProposalTools
	} else {
		access.missingScope = func(operation, key string) {
			if session.ProposalScopeRequired(operation, key) {
				stepUp.Store(true)
			}
		}
	}
	server := readServer(ctx, session, logger, access, mcp.ServerOptions{
		SupportedProtocolVersions: []string{protocol},
		Capabilities:              &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}},
		SetCacheable: func(_ context.Context, _ mcp.Request, c *mcp.Cacheable) {
			c.CacheScope, c.TTLMs = "private", 0
		},
	})
	addProposalTools(server, session, access, func(p coremcp.Proposal) coremcp.Proposal { return p })
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, PropagateRequestCancellation: true,
		MaxRequestBodyBytes: maxInput, Logger: slog.New(slog.DiscardHandler),
		// A trusted HTTPS proxy can connect over loopback. Only the exact
		// configured authority already checked by the Laravel gate qualifies.
		DisableLocalhostProtection: strings.EqualFold("https://"+r.Host, e.origin),
	})
	out := &replyBuffer{header: make(http.Header), status: http.StatusOK}
	handler.ServeHTTP(out, r)
	if ctx.Err() != nil || out.overflow {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	body := out.sanitized()
	if err := session.CheckRemote(ctx); err != nil {
		status := e.accessStatus(w.Header(), err)
		logger.InfoContext(ctx, "Flint MCP response withheld", "status", status)
		w.WriteHeader(status)
		return
	}
	if stepUp.Load() {
		w.Header().Set("WWW-Authenticate", e.challenge(readScope+" "+proposeScope)+`, error="insufficient_scope"`)
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if len(body) > 0 {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(out.status)
	if len(body) > 0 {
		_, _ = w.Write(body)
	}
}

// Delay all output, including headers, until the final grant check.
type replyBuffer struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	overflow bool
}

func (b *replyBuffer) Header() http.Header    { return b.header }
func (b *replyBuffer) WriteHeader(status int) { b.status = status }
func (b *replyBuffer) Write(p []byte) (int, error) {
	if b.overflow || len(p) > maxResult-b.body.Len() {
		b.overflow = true
		return 0, http.ErrContentLength
	}
	return b.body.Write(p)
}

// SDK protocol diagnostics can quote untrusted input. Preserve correlation
// and protocol error codes without sending diagnostic text or debug data.
func (b *replyBuffer) sanitized() []byte {
	if b.header.Get("Content-Type") != "application/json" {
		return nil
	}
	var wire struct {
		Version string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Error   *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(b.body.Bytes(), &wire) != nil {
		b.status = http.StatusServiceUnavailable
		return nil
	}
	if wire.Error == nil {
		return b.body.Bytes()
	}
	wire.Error.Message = "invalid_request"
	body, err := json.Marshal(wire)
	if err != nil {
		return nil
	}
	return body
}
