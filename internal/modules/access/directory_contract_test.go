//nolint:testpackage // Verify selection of an internal client page contract.
package access

import (
	"net/http"
	"slices"
	"testing"

	"github.com/assurrussa/flint/internal/panelweb"
)

func TestAdministratorDirectoryNegotiatesAdditivePageContract(t *testing.T) {
	directory := WithAdministrators()
	for _, test := range []struct {
		name      string
		bundle    []string
		page      string
		mutations int
	}{
		{
			name:   "base directory only",
			bundle: []string{AdministratorsPage},
			page:   AdministratorsPage,
		},
		{
			name:   "new directory page",
			bundle: []string{AdministratorsPage, AdministratorGridPage},
			page:   AdministratorGridPage, mutations: 2,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			module := WithAdministratorGrid(directory, test.bundle)
			if !slices.Contains(module.Pages, test.page) || len(module.Pages) != len(directory.Pages) {
				t.Fatalf("incorrect registered pages: %v", module.Pages)
			}
			checkAdministratorDirectoryRoutes(t, module, test.page, test.mutations)
		})
	}
	if !slices.Contains(directory.Pages, AdministratorsPage) || slices.Contains(directory.Pages, AdministratorGridPage) {
		t.Fatalf("a client registration mutated the reusable module: %v", directory.Pages)
	}
}

func checkAdministratorDirectoryRoutes(t *testing.T, module panelweb.Module, page string, expectedMutations int) {
	t.Helper()
	var reads, mutations int
	for _, route := range module.Routes {
		if route.Destination != AdministratorsID {
			continue
		}
		if route.Method == http.MethodGet {
			if route.Page != page || route.Path != AdministratorsPath || !route.ReadOnlyView {
				t.Fatalf("directory route changed its access boundary: %+v", route)
			}
			reads++
			continue
		}
		if route.ReadOnlyView || route.Method != http.MethodDelete && route.Method != http.MethodPatch {
			t.Fatalf("unexpected directory mutation boundary: %+v", route)
		}
		mutations++
	}
	if reads != 1 || mutations != expectedMutations {
		t.Fatalf("incorrect directory routing: %d view and %d mutation routes", reads, mutations)
	}
}
