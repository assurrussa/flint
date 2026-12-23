package auditlog

import (
	"context"

	historyint "github.com/assurrussa/flint/internal/history"
	"github.com/assurrussa/flint/resource"
)

// FacadeService exposes authorized record history, version diffs, restores and audit log reads.
type FacadeService struct {
	open  func(ctx context.Context, key, id string, write bool) (context.Context, historyint.View, error)
	audit func(ctx context.Context, f AuditFilter) (historyint.Page, error)
}

// NewFacadeService binds panel-owned history and audit log operations to a value facade.
func NewFacadeService(
	open func(ctx context.Context, key, id string, write bool) (context.Context, historyint.View, error),
	audit func(ctx context.Context, f AuditFilter) (historyint.Page, error),
) FacadeService {
	return FacadeService{open: open, audit: audit}
}

// Read lists changes currently visible to this principal using an opaque cursor
// string (supported by both built-in journals and external HistorySource
// adapters). Start with an empty string.
func (s FacadeService) Read(ctx context.Context, key, id, cursor string) (historyint.Page, error) {
	ctx, view, err := s.open(ctx, key, id, false)
	if err != nil {
		return historyint.Page{}, err
	}
	return view.ListCursor(ctx, cursor)
}

// Compare compares two event IDs in the active lifetime of a record.
func (s FacadeService) Compare(ctx context.Context, key, id, from, to string) ([]historyint.Change, error) {
	ctx, view, err := s.open(ctx, key, id, false)
	if err != nil {
		return nil, err
	}
	return view.Compare(ctx, from, to)
}

// PreviewRestore returns the permitted changes and the expected current revision.
func (s FacadeService) PreviewRestore(ctx context.Context, key, id, version string) (historyint.Preview, error) {
	ctx, view, err := s.open(ctx, key, id, true)
	if err != nil {
		return historyint.Preview{}, err
	}
	return view.Preview(ctx, version)
}

// Restore applies only the selected fields through the regular update path.
func (s FacadeService) Restore(
	ctx context.Context, key, id string, command historyint.RestoreCommand,
) (resource.UpdateOutcome, error) {
	ctx, view, err := s.open(ctx, key, id, true)
	if err != nil {
		return resource.UpdateOutcome{}, err
	}
	return view.Restore(ctx, command)
}

// AuditEvents runs the same policy as the HTTP log and never returns
// snapshot contents, arbitrary metadata or counts of inaccessible events.
func (s FacadeService) AuditEvents(ctx context.Context, f AuditFilter) (historyint.Page, error) {
	return s.audit(ctx, f)
}
