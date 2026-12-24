package authhub //nolint:testpackage // Check the private SDK context's deadline and cancellation boundary.

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/assurrussa/flint/adminauth"
)

func TestVerificationHasABoundedLifetimeIndependentOfClientDisconnect(t *testing.T) {
	parent, disconnect := context.WithTimeout(t.Context(), time.Second)
	defer disconnect()
	ctx, cancel := verificationContext(parent)
	defer cancel()
	disconnect()
	if ctx.Err() != nil {
		t.Fatal("disconnect canceled a possible in-flight token rotation")
	}
	want, _ := parent.Deadline()
	if deadline, ok := ctx.Deadline(); !ok || !deadline.Equal(want) {
		t.Fatal("verification extended the host deadline")
	}
	before := time.Now()
	bounded, stop := verificationContext(t.Context())
	defer stop()
	if deadline, ok := bounded.Deadline(); !ok || !deadline.After(before) || deadline.After(time.Now().Add(12*time.Second)) {
		t.Fatal("missing SDK time limit")
	}
	r := httptest.NewRequestWithContext(parent, "GET", "https://panel.example.test/", nil)
	if _, err := New(Config{}).Verify(r); !errors.Is(err, adminauth.ErrSSOUnavailable) {
		t.Fatal("a canceled request must never be admitted")
	}
}
