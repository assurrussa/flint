package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

func (s *store[T]) permissionKey(operation resource.Operation) string {
	return accesscheck.ResourcePermission(s.descriptor.Key, string(operation))
}

// displayPolicyError suppresses pure denials only for capability projection.
// A suppressed error means the action is hidden, never that it is authorized.
func displayPolicyError(err error) error {
	return accesscheck.PolicyFailure(err, func(cause error) bool {
		return errors.Is(cause, resource.ErrForbidden) || errors.Is(cause, resource.ErrNotFound)
	})
}

func (s *store[T]) resolvedAccessScopes(ctx context.Context, row T) ([]rbac.ScopeRef, error) {
	return s.options.AccessScopes(writeAuthorityContext(ctx), row)
}

func (s *store[T]) accessScopePredicate(ctx context.Context, grants []rbac.ScopeRef) (*db.Query, error) {
	return s.options.AccessScopeQuery(writeAuthorityContext(ctx), grants)
}

// exactScope returns the stored row's own partition, never an ancestor.
func (s *store[T]) exactScope(ctx context.Context, row T) (string, error) {
	scopes, err := s.resolvedAccessScopes(ctx, row)
	if err != nil {
		return "", err
	}
	if len(scopes) == 0 || scopes[0].Global() || !scopes[0].Valid() {
		return "", resource.ErrForbidden
	}
	return scopes[0].Kind + "/" + scopes[0].ID, nil
}

func (s *store[T]) authorize(ctx context.Context, operation resource.Operation, row *T) error {
	if err := s.authorizeResource(ctx, operation, row); err != nil {
		return err
	}
	if operation == resource.Update && row != nil && s.options.AuthorizeEdit != nil {
		return s.options.AuthorizeEdit(writeAuthorityContext(ctx), *row)
	}
	return nil
}

func (s *store[T]) authorizeResource(ctx context.Context, operation resource.Operation, row *T) error {
	if err := s.checkAccess(ctx, operation, row); err != nil {
		return err
	}
	return s.options.Authorize(writeAuthorityContext(ctx), operation, row)
}

func (s *store[T]) checkAccess(ctx context.Context, operation resource.Operation, row *T) error {
	decision := accesscheck.From(ctx)
	if decision == nil {
		return nil
	}
	key := s.permissionKey(operation)
	if row == nil {
		return s.checkOperationGrant(writeAuthorityContext(ctx), decision, operation)
	}
	return s.checkPermission(ctx, decision, key, row)
}

func (s *store[T]) checkPermission(ctx context.Context, decision accesscheck.Decision, key string, row *T) error {
	if s.options.AccessScopes == nil {
		return decision.Check(writeAuthorityContext(ctx), key)
	}
	scopes, err := s.resolvedAccessScopes(ctx, *row)
	if err != nil {
		return err
	}
	if len(scopes) == 0 {
		return resource.ErrForbidden
	}
	for _, scope := range scopes {
		if scope.Global() || !scope.Valid() {
			return fmt.Errorf("resource %s: invalid resolved scope", s.descriptor.Key)
		}
	}
	return decision.Check(writeAuthorityContext(ctx), key, scopes...)
}

func (s *store[T]) checkOperationGrant(ctx context.Context, decision accesscheck.Decision, op resource.Operation) error {
	grants, err := decision.Grants(ctx, s.permissionKey(op))
	if err != nil {
		return err
	}
	if s.options.AccessScopes != nil && len(grants) != 0 {
		return nil
	}
	if slices.ContainsFunc(grants, rbac.ScopeRef.Global) {
		return nil
	}
	return resource.ErrForbidden
}

func (s *store[T]) visible(ctx context.Context, query *model.Builder[T]) (*model.Builder[T], error) {
	decision := accesscheck.From(ctx)
	if decision == nil {
		return query, nil
	}
	grants, err := decision.Grants(writeAuthorityContext(ctx), s.permissionKey(resource.List))
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(grants, rbac.ScopeRef.Global) {
		return query, nil
	}
	if len(grants) == 0 || s.options.AccessScopeQuery == nil {
		return query.WhereRaw("1 = 0"), nil
	}
	predicate, err := s.accessScopePredicate(ctx, grants)
	if err != nil {
		return nil, err
	}
	if predicate == nil {
		return query.WhereRaw("1 = 0"), nil
	}
	return query.WhereExists(predicate), nil
}

func (s *store[T]) findWritten(ctx context.Context, id string, operation resource.Operation) (T, error) {
	query, err := s.writeScope(ctx, operation)
	if err != nil {
		var empty T
		return empty, err
	}
	requireVisible := accesscheck.From(ctx) == nil
	row, err := s.findOn(ctx, s.trashScope(query, false), id, false, requireVisible)
	if err != nil || requireVisible {
		return row, err
	}
	return row, s.checkAccess(ctx, operation, &row)
}

func (s *store[T]) checkVisibility(ctx context.Context, row *T) error {
	err := s.checkAccess(ctx, resource.List, row)
	if errors.Is(err, resource.ErrForbidden) {
		if failure := displayPolicyError(err); failure != nil {
			return failure
		}
		return resource.ErrNotFound
	}
	return err
}
