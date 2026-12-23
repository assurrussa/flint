package laravelmodel

import (
	"context"

	"github.com/assurrussa/flint/resource"
)

func (s *store[T]) ListTitleAction(ctx context.Context, list resource.ListContext) (resource.ListTitleAction, error) {
	if s.options.TitleAction == nil {
		return resource.ListTitleAction{}, nil
	}
	filters, trashedMode, err := s.trashFilter(list.Filters)
	if err != nil {
		return resource.ListTitleAction{}, err
	}
	fp, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return resource.ListTitleAction{}, err
	}
	values, err := s.effectiveFiltersFor(filters, fp)
	if err != nil {
		return resource.ListTitleAction{}, err
	}
	list.Filters = values
	list.Trashed = trashedMode == resource.TrashedOnly
	list.TrashedMode = trashedMode
	return s.options.TitleAction(ctx, list)
}
