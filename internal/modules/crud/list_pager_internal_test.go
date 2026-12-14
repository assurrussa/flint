package crud

import (
	"testing"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/resource"
)

func TestListPagerKeepsEmptyFilters(t *testing.T) {
	const base = "/office/orders"
	const prefix = base + "?sort=-id&filter.seller.name=A%20B&page="
	const suffix = "&filter.code=&filter.status="
	query := resource.Query{Filters: map[string]string{"code": "", "status": "", "seller.name": "A B"}}
	nav := datagrid.Navigation{
		PreviousURL: prefix + "2", NextURL: prefix + "4", ResetURL: prefix + "1",
		Links: []datagrid.PageLink{{URL: prefix + "1"}, {}, {URL: prefix + "9&filter.code="}},
	}
	pager := listPager(base, query, nav, datagrid.Pagination{Style: datagrid.Links})
	if pager.Previous != prefix+"2"+suffix || pager.Next != prefix+"4"+suffix ||
		pager.Refresh != prefix+"1"+suffix || pager.First != "" {
		t.Fatalf("pager URLs = %+v", pager)
	}
	if len(pager.Links) != 3 || pager.Links[0].URL != prefix+"1"+suffix || pager.Links[1].URL != "" ||
		pager.Links[2].URL != prefix+"9"+suffix || nav.Links[0].URL != prefix+"1" {
		t.Fatalf("page links = %+v, original links = %+v", pager.Links, nav.Links)
	}
}

func TestLoadMoreKeepsEmptyFiltersOnRestart(t *testing.T) {
	const base = "/office/orders"
	const reset = base + "?filter.status="
	query := resource.Query{Filters: map[string]string{"status": ""}}
	for _, target := range []string{base, reset} {
		nav := datagrid.Navigation{ResetURL: target, Restart: true, PreviousURL: base + "?cursor=abc"}
		pager := listPager(base, query, nav, datagrid.Pagination{Style: datagrid.LoadMore})
		if pager.First != reset || pager.Refresh != reset || pager.Previous != "" || pager.Next != "" {
			t.Fatalf("load more pager for %q = %+v", target, pager)
		}
	}
}
