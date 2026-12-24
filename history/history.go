// Package history exposes per-record history options, external history source contracts,
// version diff/restore types, and the read-only audit log module.
package history

import (
	"slices"

	historyint "github.com/assurrussa/flint/internal/history"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/modules/auditlog"
	"github.com/assurrussa/flint/internal/panelweb"
)

// AuditView permits reading event headers within explicitly granted scopes.
const AuditView = auditlog.AuditView

type (
	// Service exposes authorized record history, version diffs, restores and audit log reads.
	Service = auditlog.FacadeService
	// Options controls the history projection and policies of one resource.
	Options[T any] = laravelmodel.HistoryOptions[T]
	// Query selects a page of history events from an external source.
	Query = laravelmodel.HistoryQuery
	// ExternalEntry represents one event returned by a host-owned HistorySource.
	ExternalEntry = laravelmodel.ExternalHistoryEntry
	// ExternalPage represents one paginated response from a host-owned HistorySource.
	ExternalPage = laravelmodel.ExternalHistoryPage
	// Source allows reading record history from a host-owned store.
	Source = laravelmodel.HistorySource
	// VersionFinder resolves a specific version from an external history store.
	VersionFinder = laravelmodel.HistoryVersionFinder
	// Page contains authorized events in descending order and an exclusive cursor.
	Page = historyint.Page
	// Entry describes one authorized history event.
	Entry = historyint.Entry
	// Change describes one field-level delta inside a history event or diff.
	Change = historyint.Change
	// RestorePreview returns the permitted changes and expected current revision.
	RestorePreview = historyint.Preview
	// RestoreCommand applies selected fields from an earlier record version.
	RestoreCommand = historyint.RestoreCommand
	// AuditFilter selects a page of event headers. Until is an exclusive bound.
	AuditFilter = auditlog.AuditFilter
	// AuditSource describes a server-owned journal database. A nil connection uses the application pool.
	AuditSource = auditlog.Source
)

// For opts a resource into event metadata. Fields explicitly enables value snapshots.
func For[T any]() *Options[T] { return laravelmodel.History[T]() }

// AuditModule adds a read-only, scoped event list over the panel's default journal.
func AuditModule() panelweb.Module { return AuditFrom() }

// AuditFrom exposes one selected journal at a time. Sources are checked on every request.
func AuditFrom(sources ...AuditSource) panelweb.Module {
	cloned := slices.Clone(sources)
	module := auditlog.Module(nil)
	panelweb.SetModuleFeature(&module, &auditlog.ServiceSlot{Sources: cloned})
	return module
}
