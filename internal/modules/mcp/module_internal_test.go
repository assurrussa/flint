package mcp

import (
	"context"
	"errors"
	"testing"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
)

// The scope callback may outlive the registration that admitted the key.
// No tenant or access policy may run against the replacement registration.
type replacedRegistration struct {
	Host
	active bool
}

func (h *replacedRegistration) Active(_ context.Context) (string, bool) {
	return "original", h.active
}

func (h *replacedRegistration) Restore(ctx context.Context, _ panel.Principal, _ string) (context.Context, error) {
	h.active = false
	return ctx, nil
}

func (*replacedRegistration) Current(context.Context, panel.Principal) (string, error) {
	return "", errors.New("unexpected partition lookup after registration changed")
}

func TestReaderRechecksRegistrationAfterRestore(t *testing.T) {
	host := &replacedRegistration{active: true}
	reader := Reader{service: &Service{host: host, scope: host}}
	actor := panel.Principal{Namespace: panel.AdminNamespace, Subject: "1"}
	if _, _, err := reader.bind(t.Context(), actor, "tenant"); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("bind after replacement returned %v", err)
	}
}
