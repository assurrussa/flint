package laravelmodel_test

import (
	"context"
	"strconv"
	"testing"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/history"
	"github.com/assurrussa/flint/internal/laravelmodel"
)

func TestHistoryCompareMaskedRepeater(t *testing.T) {
	t.Parallel()
	ctx, _, p := basketFixture(t)
	ctx, j := journalFixture(t, ctx)
	def, opts := p.definition()
	opts.History = laravelmodel.History[basket]().Repeaters("lines").
		AuthorizeView(func(context.Context, basket) error { return nil })
	compiled, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = compiled.Update(ctx, "1", basketEdit(basketItem("2", "3", "7"), basketItem("1", "1", "2"))); err != nil {
		t.Fatal(err)
	}
	change := historyEvents(t, ctx, j, 1)[0]
	err = db.Transaction(ctx, func(tx context.Context) error {
		return j.Append(tx, audit.Entry{
			Resource: change.Resource, RecordID: change.RecordID, Kind: audit.Updated,
			Actor: change.Actor, Scope: change.Scope, After: change.After, Masked: []string{"lines"},
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	view, err := history.Open(ctx, compiled, "1", "en")
	if err != nil {
		t.Fatal(err)
	}
	events := historyEvents(t, ctx, j, 2)
	id := func(i int) string { return strconv.FormatInt(events[i].ID, 10) }
	for _, pair := range [][2]int{{0, 1}, {1, 0}} {
		changes, err := view.Compare(ctx, id(pair[0]), id(pair[1]))
		if err != nil || len(changes) != 0 {
			t.Fatalf("redacted collection rendered as additions or deletions: %+v %v", changes, err)
		}
	}
}
