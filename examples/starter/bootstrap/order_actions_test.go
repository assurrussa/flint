package bootstrap //nolint:testpackage // JSON encoding replaces invalid UTF-8 before it can reach the Go handler.

import (
	"errors"
	"strings"
	"testing"

	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
)

func TestDemoOrderCancellationComment(t *testing.T) {
	input := cancelOrderInput{Reason: otherReason, Comment: "bad\xfftext"}
	_, err := cancelDemoOrder(t.Context(), models.DemoOrder{}, input)
	var invalid *resource.ValidationError
	if !errors.As(err, &invalid) || invalid.Fields["comment"] == "" {
		t.Fatalf("expected field error for malformed UTF-8, got %v", err)
	}

	limit := strings.Repeat("я", 32767) + "a"
	input.Comment = "  " + limit + "  "
	values, err := cancelDemoOrder(t.Context(), models.DemoOrder{}, input)
	if err != nil || values[cancelCommentKey] != limit {
		t.Fatalf("expected 65535 bytes after trimming, got error %v", err)
	}
}
