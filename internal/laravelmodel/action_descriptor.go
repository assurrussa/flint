package laravelmodel

import (
	"context"
	"errors"
	"reflect"
	"strconv"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/featuregate"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

// DescribeAction checks just the requested action. Projecting complete list
// rows here would evaluate unrelated actions, links and display callbacks.
func (s *store[T]) DescribeAction(
	ctx context.Context, key string, refs []resource.RevisionedID,
) (*resource.ActionDescriptor, error) {
	if !accesscheck.AllowsMutation(ctx) || len(refs) == 0 {
		return nil, nil //nolint:nilnil // No visible action.
	}
	a := s.recordAction(key)
	if a == nil || !featuregate.Active(ctx, a.feature) {
		return nil, resource.ErrNotFound
	}
	if err := s.Authorize(ctx, resource.List); err != nil {
		return nil, err
	}
	rows, err := s.actionRows(ctx, refs)
	if err != nil {
		return nil, err
	}
	var targets []resource.ActionTarget
	for _, ref := range refs {
		row, ok := rows[ref.ID]
		if !ok {
			continue
		}
		if err := s.authorizeActionTarget(ctx, a, &row); err != nil {
			if !errors.Is(err, rbac.ErrUnavailable) && (errors.Is(err, resource.ErrForbidden) || errors.Is(err, resource.ErrNotFound)) {
				continue
			}
			return nil, err
		}
		rev, _ := s.version(row)
		target := resource.ActionTarget{RevisionedID: ref, Stale: strconv.FormatInt(rev, 10) != ref.Revision}
		if !target.Stale {
			state := a.state(ctx, row)
			target.Disabled, target.DisabledLabels = state.Disabled, state.DisabledLabels
		}
		targets = append(targets, target)
	}
	if len(targets) == 0 {
		return nil, nil //nolint:nilnil // No action metadata when every row is hidden.
	}
	return &resource.ActionDescriptor{Action: a.publicInfo(), Rows: targets}, nil
}

func (s *store[T]) authorizeActionTarget(ctx context.Context, a *boundAction[T], row *T) error {
	if err := s.checkAccess(ctx, resource.List, row); err != nil {
		return err
	}
	// As in actionOperations, a transition can remain available when ordinary
	// editing is disabled by AuthorizeEdit.
	if err := s.authorizeResource(ctx, resource.Update, row); err != nil {
		return err
	}
	return s.actionPolicy(ctx, a, row)
}

func (s *store[T]) actionRows(ctx context.Context, refs []resource.RevisionedID) (map[string]T, error) {
	ordered, err := s.validBatch(refs)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(ordered))
	for i, ref := range ordered {
		ids[i] = ref.ID
	}
	// These IDs came from the host's current page. Use direct record visibility,
	// without reapplying the default filters of the built-in list.
	q, err := s.filter(ctx, nil, false)
	if err != nil {
		return nil, err
	}
	found, err := s.rowsByID(ctx, q.WhereIn(s.key.field.Column, ids))
	if err != nil {
		return nil, err
	}
	// Match the exact stored ID even on databases with case-insensitive collation.
	rows := make(map[string]T, len(found))
	for _, row := range found {
		id, err := s.id(reflect.ValueOf(row))
		if err != nil {
			return nil, err
		}
		rows[id] = row
	}
	return rows, nil
}
