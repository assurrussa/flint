// Package history applies the resource's current read and edit policies to the
// application's journal. Both the web handlers and direct operations use it.
package history

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

// Entry contains only safe display data. Internal metadata and raw snapshots
// never cross the panel boundary.
type Entry struct {
	ID              string   `json:"id"`
	Kind            string   `json:"kind"`
	Action          string   `json:"action,omitempty"`
	Actor           string   `json:"actor"`
	Source          string   `json:"source"`
	Outcome         string   `json:"outcome"`
	ExportFormat    string   `json:"exportFormat,omitempty"`
	ExportMode      string   `json:"exportMode,omitempty"`
	ExportRequested int      `json:"exportRequested,omitempty"`
	ExportSkipped   int      `json:"exportSkipped,omitempty"`
	ExportColumns   int      `json:"exportColumns,omitempty"`
	ExportRows      *int     `json:"exportRows,omitempty"`
	Resource        string   `json:"resource"`
	RecordID        string   `json:"recordId"`
	Revision        string   `json:"revision,omitempty"`
	RestoredFrom    string   `json:"restoredFrom,omitempty"`
	GroupID         string   `json:"groupId,omitempty"`
	CreatedAt       string   `json:"createdAt"`
	Version         bool     `json:"version"`
	Changes         []Change `json:"changes,omitempty"`
}

type Page struct {
	Entries    []Entry  `json:"entries"`
	Revision   string   `json:"revision,omitempty"`
	Next       string   `json:"next,omitempty"`
	Restorable []string `json:"restorable,omitempty"`
	CompareURL string   `json:"compareUrl,omitempty"`
	RestoreURL string   `json:"restoreUrl,omitempty"`
}

type Change struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Before   string `json:"before"`
	After    string `json:"after"`
	Currency string `json:"currency,omitempty"`
}

type Preview struct {
	Revision string   `json:"revision"`
	Changes  []Change `json:"changes"`
}

type RestoreCommand struct {
	Version  string   `json:"version"`
	Revision string   `json:"revision"`
	Fields   []string `json:"fields"`
}

// Summaries links restores only to versions already visible to the caller.
// Never return raw metadata or reveal an inaccessible source event.
func Summaries(events []audit.Entry) []Entry {
	versions := make(map[string]audit.Entry, len(events))
	for _, e := range events {
		if e.HasVersion && e.Revision != "" {
			versions[strconv.FormatInt(e.ID, 10)] = e
		}
	}
	rows := make([]Entry, 0, len(events))
	for _, e := range events {
		row := summary(e)
		if e.Kind == exporting.Event && e.RecordID == "" {
			row.exportSummary(e)
		}
		if e.Kind == "record.version_restored" {
			id, _ := e.Metadata["source_event_id"].(string)
			if src, ok := versions[id]; ok && src.ID < e.ID && src.Resource == e.Resource && src.RecordID == e.RecordID &&
				src.Lifecycle == e.Lifecycle && src.Scope == e.Scope {
				row.RestoredFrom = src.Revision
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func (row *Entry) exportSummary(e audit.Entry) {
	if format, _ := e.Metadata["format"].(string); format == "csv" || format == "xlsx" {
		row.ExportFormat = format
	}
	if mode, _ := e.Metadata["mode"].(string); mode == "all" || mode == "selected" {
		row.ExportMode = mode
	}
	count := func(key string) (int, bool) {
		value, _ := e.Metadata[key].(json.Number)
		n, err := strconv.Atoi(value.String())
		if err != nil || n < 0 {
			return 0, false
		}
		return n, true
	}
	if row.ExportMode == "selected" {
		row.ExportRequested, _ = count("requested")
		row.ExportSkipped, _ = count("skipped")
	}
	row.ExportColumns, _ = count("columns")
	if n, ok := count("rows"); ok && e.Outcome == audit.Success {
		row.ExportRows = &n
	}
}

func summary(e audit.Entry) Entry {
	return Entry{
		ID: strconv.FormatInt(e.ID, 10), Kind: e.Kind, Actor: e.Actor.Namespace + "/" + e.Actor.Subject,
		Action: e.Action, Source: e.Source, Outcome: e.Outcome, Resource: e.Resource, RecordID: e.RecordID,
		GroupID: e.GroupID, Revision: e.Revision, CreatedAt: e.CreatedAt.UTC().Format(time.RFC3339Nano),
		Version: e.HasVersion,
	}
}

// View is scoped to one operation. It captures the active record's authorization
// and the current field definition, never the reader's authority on a later write.
type View struct {
	journal  *audit.Journal
	external laravelmodel.HistorySource
	finder   laravelmodel.HistoryVersionFinder
	model    laravelmodel.Compiled
	subject  audit.SubjectRef
	access   laravelmodel.HistoryAccess
	locale   string
}

func Open(ctx context.Context, model laravelmodel.Compiled, id, locale string) (View, error) {
	aud, ok := model.(laravelmodel.Auditable)
	if !ok || !aud.HasHistory() {
		return View{}, resource.ErrNotFound
	}
	ext := aud.ExternalHistorySource()
	j := laravelmodel.Journal(ctx)
	if ext == nil && j == nil {
		return View{}, resource.ErrNotFound
	}
	access, err := aud.HistoryAccess(db.Writer(ctx), id)
	if err != nil {
		return View{}, err
	}
	var finder laravelmodel.HistoryVersionFinder
	if ext != nil {
		finder, _ = ext.(laravelmodel.HistoryVersionFinder)
	}
	return View{
		journal:  j,
		external: ext,
		finder:   finder,
		model:    model,
		subject:  audit.Subject(model.Definition().Key, id),
		access:   access,
		locale:   locale,
	}, nil
}

// CanCompare reports whether version comparison is supported for this history view.
func (v View) CanCompare() bool {
	return v.external == nil || v.finder != nil
}

func (v View) journalContext(ctx context.Context) context.Context {
	if source, ok := v.model.(laravelmodel.HistoryDatabase); ok {
		if conn := source.HistoryConnection(); conn != nil {
			return conn.Within(ctx).Context(ctx)
		}
	}
	return ctx
}

func (v View) List(ctx context.Context, cursor int64) (Page, error) {
	if cursor < 0 {
		return Page{}, resource.ErrInvalidQuery
	}
	raw := ""
	if cursor > 0 {
		raw = strconv.FormatInt(cursor, 10)
	}
	return v.ListCursor(ctx, raw)
}

func (v View) ListCursor(ctx context.Context, rawCursor string) (Page, error) {
	if v.external != nil {
		return v.listExternal(ctx, rawCursor)
	}
	var cursor int64
	if rawCursor != "" {
		parsed, err := strconv.ParseInt(rawCursor, 10, 64)
		if err != nil || parsed <= 0 {
			return Page{}, resource.ErrInvalidQuery
		}
		cursor = parsed
	}
	page, err := v.journal.List(v.journalContext(ctx), audit.Filter{
		Resource: v.subject.Resource, RecordID: v.subject.RecordID, Current: true, Snapshots: true,
		Cursor: cursor, Limit: defaultHistoryPageLimit, Authorize: func(_ context.Context, e audit.Entry) error {
			if e.Scope != v.access.Scope {
				return audit.ErrForbidden
			}
			return nil
		},
	})
	if err != nil {
		return Page{}, readError(laravelmodel.HistoryError(v.model, err))
	}
	result := Page{Entries: Summaries(page.Entries), Revision: v.access.Revision}
	if page.Next != 0 {
		result.Next = strconv.FormatInt(page.Next, 10)
	}
	if accesscheck.AllowsMutation(ctx) {
		result.Restorable = slices.Clone(v.access.Restorable)
	}
	for i, e := range page.Entries {
		row := &result.Entries[i]
		if e.HasVersion {
			// A before-only snapshot describes the last value of a removed
			// record. It is not a target for comparison or restoration.
			row.Version = e.After != nil
			row.Changes = v.redacted(e).diff(ctx, e.Before, e.After)
		}
	}
	return result, nil
}

// A writer may have masked a field that is now readable and editable.
// Never offer its old placeholder as a value, even after a policy change.
func (v View) redacted(entries ...audit.Entry) View {
	for _, e := range entries {
		if len(e.Masked) > 0 {
			v.access.Masked = slices.Concat(v.access.Masked, e.Masked)
		}
	}
	return v
}

func readError(err error) error {
	switch {
	case errors.Is(err, audit.ErrNotFound):
		return resource.ErrNotFound
	case errors.Is(err, audit.ErrForbidden):
		return resource.ErrForbidden
	case errors.Is(err, audit.ErrInvalid):
		return resource.ErrInvalidQuery
	default:
		return err
	}
}

func (v View) version(ctx context.Context, key string) (audit.Entry, error) {
	id, err := strconv.ParseInt(key, 10, 64)
	if err != nil || id < 1 || strconv.FormatInt(id, 10) != key {
		return audit.Entry{}, resource.ErrInvalidQuery
	}
	e, err := v.journal.Find(v.journalContext(ctx), v.subject, id)
	if err != nil {
		return audit.Entry{}, readError(laravelmodel.HistoryError(v.model, err))
	}
	if e.Scope != v.access.Scope || !e.HasVersion || e.After == nil {
		return audit.Entry{}, resource.ErrNotFound
	}
	return e, nil
}

func (v View) Compare(ctx context.Context, from, to string) ([]Change, error) {
	if v.external != nil {
		return v.compareExternal(ctx, from, to)
	}
	a, err := v.version(ctx, from)
	if err != nil {
		return nil, err
	}
	b, err := v.version(ctx, to)
	if err != nil {
		return nil, err
	}
	if a.Lifecycle != b.Lifecycle {
		return nil, resource.ErrNotFound
	}
	return v.redacted(a, b).diff(ctx, a.After, b.After), nil
}

func (v View) target(ctx context.Context, key string) (audit.Entry, []Change, error) {
	if !accesscheck.AllowsMutation(ctx) || len(v.access.Restorable) == 0 || v.access.Revision == "" {
		return audit.Entry{}, nil, resource.ErrForbidden
	}
	e, err := v.version(ctx, key)
	if err != nil {
		return audit.Entry{}, nil, err
	}
	changes := v.redacted(e).diff(ctx, v.access.Current, e.After)
	changes = slices.DeleteFunc(changes, func(c Change) bool {
		_, exists := e.After[c.Key]
		return !exists || !slices.Contains(v.access.Restorable, c.Key)
	})
	return e, changes, nil
}

func (v View) Preview(ctx context.Context, key string) (Preview, error) {
	if v.external != nil {
		_, _, changes, err := v.targetExternal(ctx, key)
		if err != nil {
			return Preview{}, err
		}
		return Preview{Revision: v.access.Revision, Changes: changes}, nil
	}
	_, changes, err := v.target(ctx, key)
	if err != nil {
		return Preview{}, err
	}
	return Preview{Revision: v.access.Revision, Changes: changes}, nil
}

func (v View) Restore(ctx context.Context, cmd RestoreCommand) (resource.UpdateOutcome, error) {
	if v.external != nil {
		return v.restoreExternal(ctx, cmd)
	}
	if !accesscheck.AllowsMutation(ctx) || len(v.access.Restorable) == 0 {
		return resource.UpdateOutcome{}, resource.ErrForbidden
	}
	if cmd.Revision == "" || len(cmd.Fields) == 0 {
		return resource.UpdateOutcome{}, resource.ErrInvalidQuery
	}
	if cmd.Revision != v.access.Revision {
		return resource.UpdateOutcome{}, &resource.ConflictError{}
	}
	e, changes, err := v.target(ctx, cmd.Version)
	if err != nil {
		return resource.UpdateOutcome{}, err
	}
	patch := resource.Mutation{Revision: cmd.Revision, Values: make(map[string]json.RawMessage, len(cmd.Fields))}
	for _, key := range cmd.Fields {
		if _, duplicate := patch.Values[key]; duplicate || !slices.ContainsFunc(changes, func(c Change) bool { return c.Key == key }) {
			return resource.UpdateOutcome{}, resource.ErrInvalidQuery
		}
		value, err := json.Marshal(e.After[key])
		if err != nil {
			return resource.UpdateOutcome{}, err
		}
		patch.Values[key] = value
	}
	ctx = laravelmodel.WithHistoryRestore(ctx, e.ID, v.access.Scope)
	return v.model.UpdateWithOutcome(ctx, v.subject.RecordID, patch)
}
