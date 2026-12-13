package laravelmodel

import (
	"context"

	audit "github.com/assurrussa/laravel-go-audit"
)

type journalContext struct {
	journal *audit.Journal
	actor   audit.Actor
	source  string
}

type journalKey struct{}

// WithJournal binds a verified actor and the host's journal to one operation.
func WithJournal(ctx context.Context, journal *audit.Journal, actor audit.Actor, source string) context.Context {
	return context.WithValue(ctx, journalKey{}, journalContext{journal, actor, source})
}

func historyJournal(ctx context.Context) (*audit.Journal, audit.Actor, string) {
	j, _ := ctx.Value(journalKey{}).(journalContext)
	return j.journal, j.actor, j.source
}

// Journal returns the journal installed on this request, if any.
func Journal(ctx context.Context) *audit.Journal {
	j, _, _ := historyJournal(ctx)
	return j
}

// ExportJournal resolves the verified operation identity independently of record history.
func ExportJournal(ctx context.Context) (*audit.Journal, audit.Actor, string) {
	return historyJournal(ctx)
}
