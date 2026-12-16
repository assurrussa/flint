package flint

import (
	"context"

	audit "github.com/assurrussa/laravel-go-audit"

	"github.com/assurrussa/flint/internal/history"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

// HistoryOptions controls the projection and policies of one resource.
type HistoryOptions[T any] = laravelmodel.HistoryOptions[T]

// External history contracts allow reading record history from a host-owned store.
type (
	HistoryQuery         = laravelmodel.HistoryQuery
	ExternalHistoryEntry = laravelmodel.ExternalHistoryEntry
	ExternalHistoryPage  = laravelmodel.ExternalHistoryPage
	HistorySource        = laravelmodel.HistorySource
	HistoryVersionFinder = laravelmodel.HistoryVersionFinder
)

// History opts into event metadata. Fields explicitly enables value snapshots.
func History[T any]() *HistoryOptions[T] { return laravelmodel.History[T]() }

// HistoryPage contains authorized events in descending order and an exclusive cursor.
type (
	HistoryPage           = history.Page
	HistoryEntry          = history.Entry
	HistoryChange         = history.Change
	RestorePreview        = history.Preview
	RestoreVersionCommand = history.RestoreCommand
)

func (p *Panel) withJournal(ctx context.Context, principal Principal, browser bool) context.Context {
	if p.config.Journal == nil {
		return ctx
	}
	actor := audit.Actor{Namespace: principal.Namespace, Subject: principal.Subject, Kind: "user"}
	if principal.Namespace == panel.AdminNamespace {
		actor.Kind = "admin"
	}
	source := audit.API
	if browser {
		source = audit.Panel
	}
	return laravelmodel.WithJournal(ctx, p.config.Journal, actor, source)
}

func (p *Panel) historyView(ctx context.Context, key, id string, write bool) (context.Context, history.View, error) {
	bind := p.readOperationContext
	if write {
		bind = p.operationContext
	}
	ctx, model, err := p.resourceOperation(ctx, key, bind)
	if err != nil {
		return nil, history.View{}, err
	}
	aud, ok := model.(laravelmodel.Auditable)
	if !ok || !aud.HasHistory() || (!aud.HasExternalHistory() && p.config.Journal == nil) {
		return nil, history.View{}, ErrOperationUnavailable
	}
	view, err := history.Open(ctx, model, id, panelweb.ContextLocale(ctx))
	return ctx, view, err
}

// ReadRecordHistory lists changes currently visible to this principal. Start at cursor zero.
func (p *Panel) ReadRecordHistory(ctx context.Context, key, id string, cursor int64) (HistoryPage, error) {
	ctx, view, err := p.historyView(ctx, key, id, false)
	if err != nil {
		return HistoryPage{}, err
	}
	return view.List(ctx, cursor)
}

// ReadRecordHistoryCursor lists changes using an opaque cursor string (supported by both
// built-in journals and external HistorySource adapters). Start with an empty string.
func (p *Panel) ReadRecordHistoryCursor(ctx context.Context, key, id, cursor string) (HistoryPage, error) {
	ctx, view, err := p.historyView(ctx, key, id, false)
	if err != nil {
		return HistoryPage{}, err
	}
	return view.ListCursor(ctx, cursor)
}

// CompareRecordVersions compares two event IDs in the active lifetime of a record.
func (p *Panel) CompareRecordVersions(ctx context.Context, key, id, from, to string) ([]HistoryChange, error) {
	ctx, view, err := p.historyView(ctx, key, id, false)
	if err != nil {
		return nil, err
	}
	return view.Compare(ctx, from, to)
}

// PreviewRecordRestore returns the permitted changes and the expected current revision.
func (p *Panel) PreviewRecordRestore(ctx context.Context, key, id, version string) (RestorePreview, error) {
	ctx, view, err := p.historyView(ctx, key, id, true)
	if err != nil {
		return RestorePreview{}, err
	}
	return view.Preview(ctx, version)
}

// RestoreRecordVersion applies only the selected fields through the regular update path.
func (p *Panel) RestoreRecordVersion(
	ctx context.Context, key, id string, command RestoreVersionCommand,
) (resource.UpdateOutcome, error) {
	ctx, view, err := p.historyView(ctx, key, id, true)
	if err != nil {
		return resource.UpdateOutcome{}, err
	}
	return view.Restore(ctx, command)
}
