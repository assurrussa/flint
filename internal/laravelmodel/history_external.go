package laravelmodel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"time"

	"github.com/assurrussa/flint/resource"
)

// HistoryQuery describes a bounded read-only page request to an external history backend.
type HistoryQuery struct {
	Resource string
	RecordID string
	Scope    string
	Cursor   string
	Limit    int
}

// ExternalHistoryEntry is one historical event supplied by a host-owned external history source.
// Flint filters Before/After through the resource's declared History.Fields allowlist and Mask list.
// CompleteSnapshot must be true before Flint will ever permit restoring fields from this event.
type ExternalHistoryEntry struct {
	ID               string
	Kind             string
	Action           string
	Actor            string
	Source           string
	Outcome          string
	Revision         string
	GroupID          string
	Scope            string
	CreatedAt        time.Time
	Before           map[string]any
	After            map[string]any
	Masked           []string
	CompleteSnapshot bool
}

// ExternalHistoryPage is one bounded page returned by an external HistorySource.
type ExternalHistoryPage struct {
	Entries []ExternalHistoryEntry
	Next    string
}

// HistorySource supplies read-only record history from a host-owned store (for example
// another database, event log, or archive) without requiring laravel-go-audit.
type HistorySource interface {
	List(ctx context.Context, query HistoryQuery) (ExternalHistoryPage, error)
}

// HistoryVersionFinder is optionally implemented by a HistorySource to support
// version comparison and—when AllowRestore is also declared and entries mark
// CompleteSnapshot—version restoration.
type HistoryVersionFinder interface {
	Find(ctx context.Context, resourceKey, recordID, versionID string) (ExternalHistoryEntry, error)
}

// ExternalSource binds a read-only external history source to this resource.
// Flint does not write mutations to an external source and does not require Config.Journal.
func (h *HistoryOptions[T]) ExternalSource(source HistorySource) *HistoryOptions[T] {
	h.external = source
	return h
}

// IsExternal reports whether history is served from a host-owned ExternalSource.
func (h *HistoryOptions[T]) IsExternal() bool {
	return h != nil && h.external != nil
}

// HasExternalHistory reports whether this resource serves history from an ExternalSource.
func (s *store[T]) HasExternalHistory() bool {
	return s.options.History != nil && s.options.History.external != nil
}

// HasJournalHistory reports whether this resource uses the built-in laravel-go-audit journal.
func (s *store[T]) HasJournalHistory() bool {
	return s.options.History != nil && s.options.History.external == nil
}

// ExternalHistorySource returns the configured read-only external source, or nil.
func (s *store[T]) ExternalHistorySource() HistorySource {
	if s.options.History == nil {
		return nil
	}
	return s.options.History.external
}

func (s *store[T]) historyReadable(ctx context.Context) bool {
	return s.HasExternalHistory() || s.historyEnabled(ctx)
}

// WithExternalHistoryRestore marks an ordinary patch after the server has verified
// an external complete-snapshot version and limited the selected fields.
func WithExternalHistoryRestore(ctx context.Context, versionID, scope string) context.Context {
	return context.WithValue(ctx, restoreKey{}, restoreVersion{externalID: versionID, scope: scope})
}

func validateExternalHistory[T any](h HistoryOptions[T]) error {
	if h.external == nil {
		return nil
	}
	if h.view == nil {
		return errors.New("external history requires AuthorizeView")
	}
	if h.views || h.actions {
		return errors.New("external history does not support TrackViews or TrackActions")
	}
	if h.restore {
		if _, ok := h.external.(HistoryVersionFinder); !ok {
			return errors.New("external history restore requires HistoryVersionFinder")
		}
	}
	return nil
}

func (s *store[T]) verifyExternalRestoreVersion(
	ctx context.Context, row T, input resource.Mutation, restore restoreVersion,
) error {
	finder, ok := s.options.History.external.(HistoryVersionFinder)
	if !ok || restore.externalID == "" {
		return resource.ErrForbidden
	}
	id, err := s.id(reflect.ValueOf(row))
	if err != nil {
		return err
	}
	entry, err := finder.Find(writeAuthorityContext(ctx), s.descriptor.Key, id, restore.externalID)
	if errors.Is(err, resource.ErrNotFound) || errors.Is(err, resource.ErrForbidden) {
		return err
	}
	if err != nil {
		return err
	}
	if entry.Scope != restore.scope || !entry.CompleteSnapshot || entry.After == nil {
		return resource.ErrForbidden
	}
	for key, raw := range input.Values {
		field, exists := entry.After[key]
		if !exists || slices.Contains(entry.Masked, key) || slices.Contains(s.options.History.mask, key) ||
			!slices.Contains(s.options.History.restorable, key) {
			return resource.ErrForbidden
		}
		expected, err := json.Marshal(field)
		if err != nil || !bytes.Equal(expected, raw) {
			return resource.ErrForbidden
		}
	}
	return nil
}
