package crud_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func TestDetailPayload(t *testing.T) {
	const bodySize = 4096
	var baseline int
	for _, lazy := range []bool{false, true} {
		a := &articleActions{}
		def, options := a.definition(), a.options()
		def.Fields[0].HideOnIndex = true
		options.Actions = nil
		def.Presentation = resource.Presentation{LazyDetail: lazy}
		c := articleClient(t, flint.Model(withOptions(def, options)))
		for range 25 {
			if err := model.Create(c.Context(), &article{TeamID: 1, Name: strings.Repeat("x", bodySize), Revision: 1}); err != nil {
				t.Fatal(err)
			}
		}
		c.Get(articlesPath).AssertOK()
		times := make([]time.Duration, 9)
		for i := range times {
			start := time.Now()
			c.Get(articlesPath).AssertOK()
			times[i] = time.Since(start)
		}
		slices.Sort(times)
		page := c.Get(articlesPath).AssertOK().AssertPropCount("rows", 25)
		size := len(page.Body)
		t.Logf("lazy=%t rows=25 document=%d median=%v", lazy, size, times[len(times)/2])
		if !lazy {
			baseline = size
			page.AssertPropMissing("rows.0.detailUrl").AssertProp("rows.0.values.title", strings.Repeat("x", bodySize))
			continue
		}
		page.AssertPropMissing("rows.0.values.title")
		if baseline-size < 24*bodySize {
			t.Errorf("saved only %d bytes", baseline-size)
		}
		url := page.Prop[string]("rows.0.detailUrl")
		start := time.Now()
		detail := c.Get(url).AssertOK()
		t.Logf("single detail=%d elapsed=%v", len(detail.Body), time.Since(start))
		detail.AssertJSONPath("values.title", strings.Repeat("x", bodySize))
	}
}

func TestLazyDetailChecksCurrentAccessAndVersion(t *testing.T) {
	a := &articleActions{}
	def, opts := a.definition(), a.options()
	def.Presentation.LazyDetail = true
	def.Fields[0].HideOnIndex = true
	def.Fields[1].HideOnDetail = true
	def.DirectView = true
	opts.Actions = nil
	deny := false
	opts.Authorize = func(_ context.Context, op resource.Operation, _ *article) error {
		if deny || op != resource.List {
			return resource.ErrForbidden
		}
		return nil
	}
	actor := articleEditor()
	c := articlePanelAs(t, func() flint.Principal { return actor }, nil, flint.CRUD(flint.Model(withOptions(def, opts))))
	seedActionArticles(t, c)
	page := c.Get(articlesPath).AssertOK().AssertPropMissing("rows.0.values.title").AssertPropMissing("rows.0.editUrl")
	url := page.Prop[string]("rows.0.detailUrl")
	c.Get(articlesPath+"/1/view").AssertOK().AssertPropMissing("openRecord.values.title").AssertProp("openRecord.detailUrl", url)
	c.Get(url).AssertOK().AssertHeader("Cache-Control", "private, no-store").
		AssertJSONPath("values.title", "Draft").AssertJSONMissingPath("values.active").AssertJSONMissingPath("editUrl")
	c.Get(strings.Replace(url, "/1/", "/2/", 1)).AssertStatus(http.StatusConflict)
	c.Get(strings.Replace(url, "/1/", "/3/", 1)).AssertStatus(http.StatusNotFound)
	actor.Namespace = "second"
	c.Get(url).AssertStatus(http.StatusConflict)
	actor = articleEditor()
	deny = true
	c.Get(url).AssertStatus(http.StatusForbidden)
	deny = false
	if _, err := db.Exec(c.Context(), "UPDATE articles SET revision = 2, name = 'Changed' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	c.Get(url).AssertStatus(http.StatusConflict)
	next := c.Get(articlesPath).AssertOK().Prop[string]("rows.0.detailUrl")
	c.Get(next).AssertOK().AssertJSONPath("values.title", "Changed")
	if _, err := db.Exec(c.Context(), "DELETE FROM articles WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	c.Get(next).AssertStatus(http.StatusNotFound)
}
