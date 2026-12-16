//nolint:testpackage // Verify selection of an internal client page contract.
package flint

import (
	"net/http"
	"slices"
	"testing"

	"github.com/assurrussa/flint/internal/clientbundle"
	"github.com/assurrussa/flint/internal/modules/access"
)

func TestAdministratorDirectoryNegotiatesAdditivePageContract(t *testing.T) {
	directory := Access(AccessConfig{Administrators: true})
	for _, test := range []struct {
		name      string
		bundle    clientBundle
		page      string
		mutations int
	}{
		{
			name:   "base directory only",
			bundle: clientBundle{Manifest: clientbundle.Manifest{Pages: []string{accessAdministratorsPage}}},
			page:   accessAdministratorsPage,
		},
		{
			name:   "new directory page",
			bundle: clientBundle{Manifest: clientbundle.Manifest{Pages: []string{accessAdministratorsPage, accessAdministratorGridPage}}},
			page:   accessAdministratorGridPage, mutations: 2,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			module := withAdministratorGrid(directory, test.bundle)
			if !slices.Contains(module.Pages, test.page) || len(module.Pages) != len(directory.Pages) {
				t.Fatalf("incorrect registered pages: %v", module.Pages)
			}
			checkAdministratorDirectoryRoutes(t, module, test.page, test.mutations)
		})
	}
	if !slices.Contains(directory.Pages, accessAdministratorsPage) || slices.Contains(directory.Pages, accessAdministratorGridPage) {
		t.Fatalf("a client registration mutated the reusable module: %v", directory.Pages)
	}
}

func checkAdministratorDirectoryRoutes(t *testing.T, module Module, page string, expectedMutations int) {
	t.Helper()
	var reads, mutations int
	for _, route := range module.Routes {
		if route.Destination != access.AdministratorsID {
			continue
		}
		if route.Method == http.MethodGet {
			if route.Page != page || route.Path != access.AdministratorsPath || !route.ReadOnlyView {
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
