package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/featuregate"
	"github.com/assurrussa/flint/resource"
)

func validateBadges(field resource.Field) error {
	if len(field.Badges) == 0 {
		return nil
	}
	if (field.Kind != resource.Text && field.Kind != resource.Boolean) || field.Display != "" || field.Upload != nil {
		return errors.New("badges require a plain text or boolean field")
	}
	if field.Kind == resource.Boolean && field.ListText != nil {
		return errors.New("boolean badges require the original value, without DisplayUsing")
	}
	for value, badge := range field.Badges {
		if field.Kind == resource.Boolean {
			if value != "true" && value != "false" {
				return fmt.Errorf("unknown boolean badge %q, use true or false", value)
			}
			for language, label := range badge.Labels {
				if strings.TrimSpace(language) == "" || strings.TrimSpace(label) == "" {
					return fmt.Errorf("empty boolean badge language or label for %q", value)
				}
			}
		}
		if value == "" || strings.TrimSpace(badge.Label) == "" ||
			!slices.Contains([]string{"neutral", "info", "success", "warning", "danger"}, badge.Tone) {
			return fmt.Errorf("invalid status badge %q", value)
		}
	}
	return nil
}

func (s *store[T]) bindRecordActions() error {
	if len(s.options.Actions) == 0 {
		return nil
	}
	if !s.descriptor.Versioned || s.options.Update != nil {
		return errors.New("record actions require a versioned resource using the native model writer")
	}
	keys := map[string]bool{}
	for _, old := range s.bulkUpdates {
		keys[old.Key] = true
	}
	var primary string
	for _, spec := range s.options.Actions {
		if v := reflect.ValueOf(spec); !v.IsValid() || v.Kind() == reflect.Pointer && v.IsNil() {
			return errors.New("missing record action")
		}
		action, err := spec.bindAction(s)
		if err != nil {
			return err
		}
		if keys[action.info.Key] {
			return fmt.Errorf("duplicate record action %q", action.info.Key)
		}
		if action.info.Primary {
			if primary != "" {
				return fmt.Errorf("only one primary record action is allowed, got %q and %q", primary, action.info.Key)
			}
			primary = action.info.Key
		}
		keys[action.info.Key] = true
		if s.pagination.Style == datagrid.LoadMore {
			action.info.Bulk = false
		}
		s.recordActions = append(s.recordActions, action)
	}
	return nil
}

func (s *store[T]) recordAction(key string) *boundAction[T] {
	for i := range s.recordActions {
		if s.recordActions[i].info.Key == key {
			return &s.recordActions[i]
		}
	}
	return nil
}

func (s *store[T]) ActionPermissions() []string {
	var keys []string
	for _, action := range s.recordActions {
		if action.permission != "" {
			keys = append(keys, action.permission)
		}
	}
	return keys
}

func (s *store[T]) HasActions() bool { return len(s.recordActions) != 0 }

func (s *store[T]) HasBulkActions() bool {
	return slices.ContainsFunc(s.recordActions, func(a boundAction[T]) bool { return a.info.Bulk })
}

func (s *store[T]) HasActionChoiceLoaders() bool {
	return slices.ContainsFunc(s.recordActions, func(a boundAction[T]) bool { return len(a.choiceLoaders) > 0 })
}

func (s *store[T]) ActionChoices(ctx context.Context, actionKey, fieldKey, term string) ([]resource.Choice, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return nil, resource.ErrForbidden
	}
	a := s.recordAction(actionKey)
	if a == nil || !featuregate.Active(ctx, a.feature) {
		return nil, resource.ErrNotFound
	}
	if err := s.Authorize(ctx, resource.List); err != nil {
		return nil, err
	}
	if a.permission != "" {
		decision := accesscheck.From(ctx)
		if decision == nil {
			return nil, resource.ErrForbidden
		}
		if err := s.checkPermission(ctx, decision, a.permission, nil); err != nil {
			return nil, err
		}
	}
	loader := a.choiceLoaders[fieldKey]
	if loader == nil {
		return nil, resource.ErrNotFound
	}
	return loader(ctx, strings.TrimSpace(term))
}

func (s *store[T]) RecordActionInfo(key string) (resource.RecordActionInfo, bool) {
	action := s.recordAction(key)
	if action == nil {
		return resource.RecordActionInfo{}, false
	}
	return action.publicInfo(), true
}

func (s *store[T]) RecordActionActive(ctx context.Context, key string) bool {
	action := s.recordAction(key)
	return action != nil && featuregate.Active(ctx, action.feature)
}

// Listing filters authorization failures before evaluating state. An explanation
// for an unavailable operation must not reveal an action the viewer cannot use.
func (s *store[T]) availableRecordActions(ctx context.Context, row T, canEdit bool) ([]resource.RecordActionState, error) {
	if !accesscheck.AllowsMutation(ctx) {
		return nil, nil
	}
	if !canEdit {
		if s.options.AuthorizeEdit == nil {
			return nil, nil
		}
		if err := s.authorizeResource(ctx, resource.Update, &row); err != nil {
			return nil, displayPolicyError(err)
		}
	}
	var states []resource.RecordActionState
	for i := range s.recordActions {
		action := &s.recordActions[i]
		if !featuregate.Active(ctx, action.feature) {
			continue
		}
		if err := s.actionPolicy(ctx, action, &row); err != nil {
			if failure := displayPolicyError(err); failure != nil {
				return nil, failure
			}
			continue
		}
		states = append(states, action.state(ctx, row))
	}
	return states, nil
}

func (a *boundAction[T]) state(ctx context.Context, row T) resource.RecordActionState {
	state := resource.RecordActionState{Key: a.info.Key}
	if a.available != nil {
		state.Disabled = a.available(ctx, row)
		state.DisabledLabels = maps.Clone(a.disabledLabels[state.Disabled])
	}
	return state
}

func (s *store[T]) actionPolicy(ctx context.Context, a *boundAction[T], row *T) error {
	if err := s.actionGrant(ctx, a, row); err != nil {
		return err
	}
	return a.authorize(writeAuthorityContext(ctx), *row)
}

func (s *store[T]) actionGrant(ctx context.Context, a *boundAction[T], row *T) error {
	if a.permission == "" {
		return nil
	}
	decision := accesscheck.From(ctx)
	if decision == nil {
		return resource.ErrForbidden
	}
	return s.checkPermission(ctx, decision, a.permission, row)
}
