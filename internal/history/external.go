package history

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

const (
	defaultHistoryPageLimit = 20
	maxExternalPageLimit    = 50
	maxExternalCursorBytes  = 256
	maxExternalEntryBytes   = 64 << 10
	maxExternalHeaderBytes  = 256
)

func validateOpaqueToken(raw string, allowEmpty bool) error {
	if raw == "" {
		if allowEmpty {
			return nil
		}
		return resource.ErrInvalidQuery
	}
	if len(raw) > maxExternalCursorBytes || !utf8.ValidString(raw) {
		return resource.ErrInvalidQuery
	}
	for i := range len(raw) {
		b := raw[i]
		if b < 0x20 || b == 0x7f {
			return resource.ErrInvalidQuery
		}
	}
	return nil
}

func boundedHeader(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxExternalHeaderBytes {
		return s
	}
	cut := maxExternalHeaderBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

func externalSnapshotTooLarge(entry laravelmodel.ExternalHistoryEntry) bool {
	if entry.Before == nil && entry.After == nil {
		return false
	}
	var total int
	if entry.Before != nil {
		raw, err := json.Marshal(entry.Before)
		if err != nil || len(raw) > maxExternalEntryBytes {
			return true
		}
		total += len(raw)
	}
	if entry.After != nil {
		raw, err := json.Marshal(entry.After)
		if err != nil || total+len(raw) > maxExternalEntryBytes {
			return true
		}
	}
	return false
}

func (v View) allowlistSnapshot(raw map[string]any) map[string]any {
	if raw == nil {
		return nil
	}
	filtered := make(map[string]any, len(v.access.Fields)+len(v.access.Groups))
	for _, key := range v.access.Fields {
		if val, ok := raw[key]; ok {
			filtered[key] = val
		}
	}
	for groupKey := range v.access.Groups {
		if val, ok := raw[groupKey]; ok {
			filtered[groupKey] = val
		}
	}
	return filtered
}

func (v View) redactedKeys(keys ...[]string) View {
	for _, list := range keys {
		if len(list) > 0 {
			v.access.Masked = slices.Concat(v.access.Masked, list)
		}
	}
	return v
}

func (v View) listExternal(ctx context.Context, rawCursor string) (Page, error) {
	if err := validateOpaqueToken(rawCursor, true); err != nil {
		return Page{}, err
	}
	extPage, err := v.external.List(ctx, laravelmodel.HistoryQuery{
		Resource: v.subject.Resource,
		RecordID: v.subject.RecordID,
		Scope:    v.access.Scope,
		Cursor:   rawCursor,
		Limit:    defaultHistoryPageLimit,
	})
	if err != nil {
		return Page{}, err
	}
	entries := extPage.Entries
	if len(entries) > maxExternalPageLimit {
		entries = entries[:maxExternalPageLimit]
	}

	result := Page{
		Entries:  make([]Entry, 0, len(entries)),
		Revision: v.access.Revision,
	}
	if validateOpaqueToken(extPage.Next, false) == nil {
		result.Next = extPage.Next
	}
	if accesscheck.AllowsMutation(ctx) && v.finder != nil {
		result.Restorable = slices.Clone(v.access.Restorable)
	}

	for _, e := range entries {
		if e.Scope != v.access.Scope {
			continue
		}
		if validateOpaqueToken(e.ID, false) != nil {
			continue
		}
		oversized := externalSnapshotTooLarge(e)
		var before, after map[string]any
		complete := e.CompleteSnapshot && !oversized
		if !oversized {
			before = v.allowlistSnapshot(e.Before)
			after = v.allowlistSnapshot(e.After)
		}
		row := Entry{
			ID:        e.ID,
			Kind:      boundedHeader(e.Kind),
			Action:    boundedHeader(e.Action),
			Actor:     boundedHeader(e.Actor),
			Source:    boundedHeader(e.Source),
			Outcome:   boundedHeader(e.Outcome),
			Resource:  v.subject.Resource,
			RecordID:  v.subject.RecordID,
			Revision:  boundedHeader(e.Revision),
			GroupID:   boundedHeader(e.GroupID),
			CreatedAt: e.CreatedAt.UTC().Format(time.RFC3339Nano),
			Version:   v.finder != nil && after != nil && (complete || len(v.access.Restorable) == 0),
		}
		if before != nil || after != nil {
			row.Changes = v.redactedKeys(e.Masked).diff(ctx, before, after)
		}
		result.Entries = append(result.Entries, row)
	}
	return result, nil
}

func (v View) findExternalVersion(
	ctx context.Context, id string, requireComplete bool,
) (laravelmodel.ExternalHistoryEntry, map[string]any, error) {
	if v.finder == nil {
		return laravelmodel.ExternalHistoryEntry{}, nil, resource.ErrNotFound
	}
	if err := validateOpaqueToken(id, false); err != nil {
		return laravelmodel.ExternalHistoryEntry{}, nil, err
	}
	e, err := v.finder.Find(ctx, v.subject.Resource, v.subject.RecordID, id)
	if errors.Is(err, resource.ErrNotFound) || errors.Is(err, resource.ErrForbidden) {
		return laravelmodel.ExternalHistoryEntry{}, nil, err
	}
	if err != nil {
		return laravelmodel.ExternalHistoryEntry{}, nil, err
	}
	if e.Scope != v.access.Scope || e.After == nil || externalSnapshotTooLarge(e) {
		if requireComplete {
			return laravelmodel.ExternalHistoryEntry{}, nil, resource.ErrForbidden
		}
		return laravelmodel.ExternalHistoryEntry{}, nil, resource.ErrNotFound
	}
	if requireComplete && !e.CompleteSnapshot {
		return laravelmodel.ExternalHistoryEntry{}, nil, resource.ErrForbidden
	}
	return e, v.allowlistSnapshot(e.After), nil
}

func (v View) compareExternal(ctx context.Context, from, to string) ([]Change, error) {
	a, afterA, err := v.findExternalVersion(ctx, from, false)
	if err != nil {
		return nil, err
	}
	b, afterB, err := v.findExternalVersion(ctx, to, false)
	if err != nil {
		return nil, err
	}
	return v.redactedKeys(a.Masked, b.Masked).diff(ctx, afterA, afterB), nil
}

func (v View) targetExternal(
	ctx context.Context, key string,
) (laravelmodel.ExternalHistoryEntry, map[string]any, []Change, error) {
	if !accesscheck.AllowsMutation(ctx) || len(v.access.Restorable) == 0 || v.access.Revision == "" || v.finder == nil {
		return laravelmodel.ExternalHistoryEntry{}, nil, nil, resource.ErrForbidden
	}
	e, after, err := v.findExternalVersion(ctx, key, true)
	if err != nil {
		return laravelmodel.ExternalHistoryEntry{}, nil, nil, err
	}
	changes := v.redactedKeys(e.Masked).diff(ctx, v.access.Current, after)
	changes = slices.DeleteFunc(changes, func(c Change) bool {
		_, exists := after[c.Key]
		return !exists || !slices.Contains(v.access.Restorable, c.Key)
	})
	return e, after, changes, nil
}

func (v View) restoreExternal(ctx context.Context, cmd RestoreCommand) (resource.UpdateOutcome, error) {
	if !accesscheck.AllowsMutation(ctx) || len(v.access.Restorable) == 0 || v.finder == nil {
		return resource.UpdateOutcome{}, resource.ErrForbidden
	}
	if cmd.Revision == "" || len(cmd.Fields) == 0 {
		return resource.UpdateOutcome{}, resource.ErrInvalidQuery
	}
	if cmd.Revision != v.access.Revision {
		return resource.UpdateOutcome{}, &resource.ConflictError{}
	}
	e, after, changes, err := v.targetExternal(ctx, cmd.Version)
	if err != nil {
		return resource.UpdateOutcome{}, err
	}
	patch := resource.Mutation{Revision: cmd.Revision, Values: make(map[string]json.RawMessage, len(cmd.Fields))}
	for _, key := range cmd.Fields {
		if _, duplicate := patch.Values[key]; duplicate || !slices.ContainsFunc(changes, func(c Change) bool { return c.Key == key }) {
			return resource.UpdateOutcome{}, resource.ErrInvalidQuery
		}
		value, err := json.Marshal(after[key])
		if err != nil {
			return resource.UpdateOutcome{}, err
		}
		patch.Values[key] = value
	}
	ctx = laravelmodel.WithExternalHistoryRestore(ctx, e.ID, v.access.Scope)
	return v.model.UpdateWithOutcome(ctx, v.subject.RecordID, patch)
}
