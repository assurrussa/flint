package models_test

import (
	"slices"
	"testing"

	"github.com/assurrussa/flint/examples/starter/models"
)

func TestDemoOrderTransitions(t *testing.T) {
	for _, state := range []struct {
		name string
		next []string
	}{
		{models.OrderDraft, []string{models.OrderConfirmed, models.OrderCancelled}},
		{models.OrderConfirmed, []string{models.OrderProcessing, models.OrderCancelled}},
		{models.OrderProcessing, []string{models.OrderCompleted, models.OrderCancelled}},
		{models.OrderCompleted, nil},
		{models.OrderCancelled, nil},
		{"unknown", nil},
	} {
		order := models.DemoOrder{Status: state.name}
		for _, next := range []string{models.OrderConfirmed, models.OrderProcessing, models.OrderCompleted, models.OrderCancelled} {
			available := order.CanTransitionTo(next)
			if available != slices.Contains(state.next, next) {
				t.Errorf("transition %q to %q allowed=%v", state.name, next, available)
			}
		}
	}
}
