package operations_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/modules/operations"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
)

func TestOperationJobWireCompatibility(t *testing.T) {
	for name, job := range map[string]interface{ JobName() string }{
		"github.com/assurrussa/flint.BackgroundJob":      operations.BackgroundJob{ID: "legacy-id"},
		"github.com/assurrussa/flint.OperationNoticeJob": operations.OperationNoticeJob{ID: "legacy-id"},
	} {
		if got := job.JobName(); got != name {
			t.Errorf("job name = %q, want %q", got, name)
		}
		payload, err := json.Marshal(job)
		if err != nil || string(payload) != `{"id":"legacy-id"}` {
			t.Errorf("%s payload %s, error %v", name, payload, err)
		}
	}
}

func TestPersistedOperationHash(t *testing.T) {
	// SHA-256 of "2:ab1:c0:4:тё". Lengths are byte counts.
	const want = "4c0ac043e20bf0a14ccd6a8ac24a93e7cc51add3e86217a2429de527da7636eb"
	if got := panel.OperationHash("ab", "c", "", "тё"); got != want {
		t.Errorf("operation hash = %q, want %q", got, want)
	}
}

func TestUnavailableImportValidationOrder(t *testing.T) {
	for _, unavailable := range []error{panel.ErrPanelNotRegistered, panel.ErrOperationUnavailable} {
		svc := operations.Unavailable(func(context.Context) bool { return errors.Is(unavailable, panel.ErrOperationUnavailable) })
		_, err := svc.QueueImportPreview(t.Context(), "posts", operations.QueueImportPreviewRequest{})
		if !errors.Is(err, resource.ErrInvalidQuery) {
			t.Fatalf("invalid preview: %v", err)
		}
		_, err = svc.QueueImportApply(t.Context(), "id", operations.QueueImportApplyRequest{})
		if !errors.Is(err, importing.ErrInvalid) {
			t.Fatalf("unconfirmed import: %v", err)
		}
		req := operations.QueueImportApplyRequest{IdempotencyKey: "retry", Confirmed: true}
		if _, err := svc.QueueImportApply(t.Context(), "id", req); !errors.Is(err, unavailable) {
			t.Fatalf("valid import: %v, want %v", err, unavailable)
		}
	}
}
