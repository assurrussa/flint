package datagrid_test

import (
	"testing"

	"github.com/assurrussa/flint/datagrid"
)

func TestPaginationConfig(t *testing.T) {
	paging, err := (datagrid.Pagination{}).Normalize()
	if err != nil || paging.DefaultSize != 25 || paging.Style != datagrid.PreviousNext || paging.Strategy != datagrid.Counted {
		t.Fatalf("legacy defaults: %+v %v", paging, err)
	}
	config := datagrid.Pagination{Strategy: datagrid.Cursor, Style: datagrid.LoadMore, Sizes: []int{10, 20}, AutoLoad: true}
	paging, err = config.Normalize()
	if err != nil || !paging.AutoLoad {
		t.Fatalf("LoadMore auto config: %+v %v", paging, err)
	}
	config.Sizes[0] = 50
	if page, size, err := paging.Resolve(0, 0, "cursor"); page != 1 || size != 10 || err != nil {
		t.Fatalf("resolve: %d, %d, %v", page, size, err)
	}
	if _, _, err := paging.Resolve(2, 20, ""); err == nil {
		t.Fatal("cursor queries cannot jump by number")
	}
	if _, _, err := paging.Resolve(0, 50, ""); err == nil {
		t.Fatal("unconfigured page size accepted")
	}
	for _, config := range []datagrid.Pagination{
		{Strategy: datagrid.Simple, Style: datagrid.Links},
		{Strategy: datagrid.Cursor, Style: datagrid.Links},
		{Sizes: []int{20, 20}},
		{Sizes: []int{101}},
		{DefaultSize: 5, Sizes: []int{10}},
		{Style: "unknown"},
		{Style: datagrid.PreviousNext, AutoLoad: true},
	} {
		if _, err := config.Normalize(); err == nil {
			t.Fatalf("accepted %+v", config)
		}
	}
}
