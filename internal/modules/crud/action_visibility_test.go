package crud_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/resource"
)

func renameAction(policy func(context.Context, article) error) flint.RecordAction[article] {
	return flint.Action[article]("rename", "Rename").Authorize(policy).Writes("title").
		Handle(func(context.Context, article) (map[string]any, error) {
			return map[string]any{"title": "Changed"}, nil
		})
}

func TestActionVisibility(t *testing.T) {
	var renameErr, recordErr error
	a := &articleActions{}
	def, opts := a.definition(), a.options()
	opts.Actions = []flint.RecordAction[article]{
		renameAction(func(_ context.Context, row article) error {
			if row.ID == 1 {
				return renameErr
			}
			return nil
		}),
		flint.Action[article]("activate", "Activate").Authorize(func(_ context.Context, row article) error {
			if row.ID == 1 {
				return recordErr
			}
			return nil
		}).Writes("active").Handle(a.activate),
	}
	c := articleClient(t, flint.Model(withOptions(def, opts)))
	seedActionArticles(t, c)
	for _, tc := range []struct {
		denial error
		status int
	}{
		{resource.ErrForbidden, http.StatusForbidden},
		{resource.ErrNotFound, http.StatusNotFound},
	} {
		renameErr = fmt.Errorf("rename: %w", tc.denial)
		recordErr = fmt.Errorf("record: %w", tc.denial)
		c.Get(articlesPath).AssertOK().
			AssertPropMissing("rows.0.recordActions").
			AssertProp("rows.1.recordActions.0.url", articlesPath+"/2/actions/rename").
			AssertProp("rows.1.recordActions.1.url", articlesPath+"/2/actions/activate")
		for _, key := range []string{"rename", "activate"} {
			c.PostJSON(articlesPath+"/1/actions/"+key, map[string]string{"revision": "1"}).AssertStatus(tc.status)
		}
	}
	for _, err := range []error{
		errors.Join(access.ErrUnavailable, resource.ErrForbidden),
		errors.Join(access.ErrUnavailable, resource.ErrNotFound),
		errors.Join(resource.ErrForbidden, context.DeadlineExceeded),
		fmt.Errorf("nested: %w", errors.Join(resource.ErrNotFound, context.Canceled)),
	} {
		renameErr, recordErr = err, nil
		c.Get(articlesPath).AssertStatus(http.StatusServiceUnavailable)
		renameErr, recordErr = nil, err
		c.Get(articlesPath).AssertStatus(http.StatusServiceUnavailable)
	}
}
