package crud_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func legacyRename(policy func(context.Context, article) error) resource.Action[article] {
	return resource.Action[article]{
		Key: "rename", Label: "Rename", Authorize: policy,
		Changes: func(context.Context, article) (map[string]any, error) {
			return map[string]any{"title": "Changed"}, nil
		},
	}
}

func TestActionVisibility(t *testing.T) {
	var legacyErr, recordErr error
	a := &articleActions{}
	def, opts := a.definition(), a.options()
	def.Actions = []resource.Action[article]{legacyRename(func(_ context.Context, row article) error {
		if row.ID == 1 {
			return legacyErr
		}
		return nil
	})}
	opts.RecordActions = []flint.RecordAction[article]{
		flint.Action[article]("activate", "Activate").Authorize(func(_ context.Context, row article) error {
			if row.ID == 1 {
				return recordErr
			}
			return nil
		}).Writes("active").Handle(a.activate),
	}
	c := articleClient(t, flint.Model(def, opts))
	seedActionArticles(t, c)
	for _, tc := range []struct {
		denial error
		status int
	}{
		{resource.ErrForbidden, http.StatusForbidden},
		{resource.ErrNotFound, http.StatusNotFound},
	} {
		legacyErr = fmt.Errorf("legacy: %w", tc.denial)
		recordErr = fmt.Errorf("record: %w", tc.denial)
		c.Get(articlesPath).AssertOK().AssertPropMissing("rows.0.rowActions").
			AssertPropMissing("rows.0.recordActions").
			AssertProp("rows.1.rowActions.0.url", articlesPath+"/2/actions/rename").
			AssertProp("rows.1.recordActions.0.url", articlesPath+"/2/actions/activate")
		for _, key := range []string{"rename", "activate"} {
			c.PostJSON(articlesPath+"/1/actions/"+key, map[string]string{"revision": "1"}).AssertStatus(tc.status)
		}
	}
	for _, err := range []error{
		errors.Join(flint.ErrAccessUnavailable, resource.ErrForbidden),
		errors.Join(flint.ErrAccessUnavailable, resource.ErrNotFound),
		errors.Join(resource.ErrForbidden, context.DeadlineExceeded),
		fmt.Errorf("nested: %w", errors.Join(resource.ErrNotFound, context.Canceled)),
	} {
		legacyErr, recordErr = err, nil
		c.Get(articlesPath).AssertStatus(http.StatusServiceUnavailable)
		legacyErr, recordErr = nil, err
		c.Get(articlesPath).AssertStatus(http.StatusServiceUnavailable)
	}
}
