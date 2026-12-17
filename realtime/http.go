package realtime

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ControlPrefix is shared by the standalone authorization and control APIs.
const ControlPrefix = "/_gowebsocket/v1/apps/"

const (
	maxBatch            = 128
	maxControlBody      = 2 << 20
	controlTimeout      = 3 * time.Second
	invalidationTimeout = 5 * time.Second
)

type checkBatch struct {
	Requests []AccessRequest `json:"requests"`
	Event    *Event          `json:"event,omitempty"`
}

func validToken(token string) bool {
	if len(token) < 32 || len(token) > 256 {
		return false
	}
	for _, ch := range token {
		if ch < 33 || ch > 126 {
			return false
		}
	}
	return true
}

// AuthorizationHandler is intended for a private service listener. Its
// credential is scoped to this application and separate from its Pusher key.
func (m *Module) AuthorizationHandler(token string) (http.Handler, error) {
	if !validToken(token) {
		return nil, errors.New("flint realtime: invalid authorization service token")
	}
	path := ControlPrefix + m.cfg.AppID + "/authorize"
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var input checkBatch
		body := http.MaxBytesReader(w, r.Body, maxControlBody)
		defer body.Close()
		decoder := json.NewDecoder(body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil || len(input.Requests) == 0 || len(input.Requests) > maxBatch ||
			decoder.Decode(new(json.RawMessage)) != io.EOF {
			http.Error(w, "invalid authorization batch", http.StatusBadRequest)
			return
		}
		for i := range input.Requests {
			request := &input.Requests[i]
			if request.AppID != m.cfg.AppID || request.Event != nil {
				http.Error(w, "invalid authorization batch", http.StatusBadRequest)
				return
			}
			request.Event = input.Event
		}
		ctx, cancel := context.WithTimeout(r.Context(), controlTimeout)
		defer cancel()
		decisions, err := m.Authorize(ctx, input.Requests)
		if err != nil {
			http.Error(w, "authorization unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		payload, err := json.Marshal(decisions)
		if err != nil {
			http.Error(w, "authorization unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(append(payload, '\n'))
	})
	return mux, nil
}

// ControlClient sends subscription bindings and invalidations to one
// standalone WebSocket server.
type ControlClient struct {
	base  string
	appID string
	token string
	http  *http.Client
}

// NewControlClient connects to an HTTPS or loopback HTTP gateway origin.
func NewControlClient(origin, appID, token string) (*ControlClient, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.RawQuery != "" ||
		strings.Contains(origin, "#") || u.RawPath != "" || (u.Path != "" && u.Path != "/") ||
		!validAppID(appID) || !validToken(token) {
		return nil, errors.New("flint realtime: invalid control origin, application or token")
	}
	ip := net.ParseIP(u.Hostname())
	loopbackHTTP := u.Scheme == "http" && (u.Hostname() == "localhost" || ip.IsLoopback())
	if u.Scheme != "https" && !loopbackHTTP {
		return nil, errors.New("flint realtime: control origin must use HTTPS or loopback HTTP")
	}
	return &ControlClient{
		base: strings.TrimSuffix(u.String(), "/"), appID: appID, token: token,
		http: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (c *ControlClient) Register(ctx context.Context, binding Binding) error {
	return c.post(ctx, binding.AppID, "bindings", binding, controlTimeout)
}

func (c *ControlClient) Invalidate(ctx context.Context, signal Invalidation) error {
	// The gateway can wait for a committed socket write before acknowledging.
	return c.post(ctx, signal.AppID, "invalidations", signal, invalidationTimeout)
}

func (c *ControlClient) post(ctx context.Context, appID, operation string, value any, timeout time.Duration) error {
	if appID != c.appID {
		return errors.New("flint realtime: control request for another application")
	}
	body, err := json.Marshal(value)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+ControlPrefix+appID+"/"+operation, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return fmt.Errorf("flint realtime: %s returned HTTP %d, expected HTTP 204", operation, response.StatusCode)
	}
	return nil
}
