//nolint:testpackage // Verify selection of an internal client page contract.
package flint

import (
	"net/http"
	"slices"
	"testing"

	"github.com/assurrussa/flint/internal/modules/access"
)

func TestAdministratorDirectoryNegotiatesAdditivePageContract(t *testing.T) {
	directory := AccessWithAdministrators()
	for _, test := range []struct {
		name   string
		bundle clientBundle
		page   string
	}{
		{"existing contract 4", clientBundle{pages: []string{accessAdministratorsPage}}, accessAdministratorsPage},
		{
			name:   "new directory page",
			bundle: clientBundle{pages: []string{accessAdministratorsPage, accessAdministratorGridPage}},
			page:   accessAdministratorGridPage,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			module := withAdministratorGrid(directory, test.bundle)
			if !slices.Contains(module.Pages, test.page) || len(module.Pages) != len(directory.Pages) {
				t.Fatalf("incorrect registered pages: %v", module.Pages)
			}
			for _, route := range module.Routes {
				if route.Destination != access.AdministratorsID {
					continue
				}
				if route.Page != test.page || route.Path != access.AdministratorsPath ||
					!route.ReadOnlyView || route.Method != http.MethodGet {
					t.Fatalf("directory route changed its access boundary: %+v", route)
				}
				return
			}
			t.Fatal("directory route is missing")
		})
	}
	if !slices.Contains(directory.Pages, accessAdministratorsPage) || slices.Contains(directory.Pages, accessAdministratorGridPage) {
		t.Fatalf("a client registration mutated the reusable module: %v", directory.Pages)
	}
}
