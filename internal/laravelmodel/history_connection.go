package laravelmodel

import (
	"context"
	"fmt"
	"regexp"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/db"
)

// HistoryDatabase identifies the pool used for built-in record history.
type HistoryDatabase interface {
	HistoryConnection() *db.DB
	HistoryConnectionName() string
}

var historyConnectionKey = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// ConnectionName assigns a diagnostic label. It never selects a database.
func (h *HistoryOptions[T]) ConnectionName(name string) *HistoryOptions[T] {
	h.connectionName = name
	return h
}

// When filters ordinary updates, link events and views. Lifecycle events and
// version restores always remain in the journal.
func (h *HistoryOptions[T]) When(include func(context.Context, string, string) bool) *HistoryOptions[T] {
	h.include = include
	return h
}

func (s *store[T]) HistoryConnection() *db.DB {
	if !s.HasJournalHistory() {
		return nil
	}
	return s.options.Connection
}

func (s *store[T]) HistoryConnectionName() string {
	if s.HasJournalHistory() && s.options.History.connectionName != "" {
		return s.options.History.connectionName
	}
	if s.HistoryConnection() != nil {
		return "resource-" + s.descriptor.Key
	}
	return "default"
}

func (s *store[T]) includeHistory(ctx context.Context, kind, action string) bool {
	include := s.options.History.include
	return include == nil || include(writeAuthorityContext(ctx), kind, action)
}

// HistoryError annotates storage failures without revealing connection strings.
func HistoryError(model Compiled, err error) error {
	if source, ok := model.(HistoryDatabase); ok && source.HistoryConnection() != nil && err != nil {
		return fmt.Errorf("resource %q history connection %q (check audit migrations): %w",
			model.Definition().Key, source.HistoryConnectionName(), err)
	}
	return err
}

func (s *store[T]) appendHistory(ctx context.Context, entry audit.Entry) error {
	return HistoryError(s, Journal(ctx).Append(ctx, entry))
}
