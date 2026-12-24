package realtime_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/assurrussa/flint/realtime"
)

const (
	testAppID = "flint-test"
	testToken = "standalone-control-test-token-32bytes"
)

func TestNewControlClientRejectsNonOriginURLs(t *testing.T) {
	t.Parallel()
	const origin = "https://gateway.example"
	for _, suffix := range []string{"?", "?name=value", "#", "#/section", "/%2F", "/control"} {
		url := origin + suffix
		if _, err := realtime.NewControlClient(url, testAppID, testToken); err == nil {
			t.Errorf("accepted non-origin URL %q", url)
		}
	}
}

func TestControlClientRequiresNoContent(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("full suite")
	}
	operations := []struct {
		name string
		call func(*realtime.ControlClient, context.Context) error
	}{
		{"bindings", func(client *realtime.ControlClient, ctx context.Context) error {
			return client.Register(ctx, realtime.Binding{AppID: testAppID})
		}},
		{"invalidations", func(client *realtime.ControlClient, ctx context.Context) error {
			return client.Invalidate(ctx, realtime.Invalidation{AppID: testAppID})
		}},
	}
	for _, operation := range operations {
		for _, status := range []int{http.StatusNoContent, http.StatusOK, http.StatusAccepted, http.StatusConflict} {
			t.Run(fmt.Sprintf("%s/%d", operation.name, status), func(t *testing.T) {
				t.Parallel()
				mux := http.NewServeMux()
				mux.HandleFunc("POST "+realtime.ControlPrefix+testAppID+"/"+operation.name, func(w http.ResponseWriter, r *http.Request) {
					if r.Header.Get("Authorization") != "Bearer "+testToken {
						http.Error(w, "missing authorization", http.StatusUnauthorized)
						return
					}
					w.WriteHeader(status)
				})
				server := httptest.NewServer(mux)
				t.Cleanup(server.Close)
				client, err := realtime.NewControlClient(server.URL+"/", testAppID, testToken)
				if err != nil {
					t.Fatal(err)
				}
				err = operation.call(client, t.Context())
				if status == http.StatusNoContent {
					if err != nil {
						t.Fatal(err)
					}
				} else if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("returned HTTP %d", status)) {
					t.Fatalf("want an error for HTTP %d, got %v", status, err)
				}
			})
		}
	}
}
