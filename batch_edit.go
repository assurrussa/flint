package flint

import (
	"go.laravel.com/web"

	admincrud "github.com/assurrussa/flint/internal/modules/crud"
	"github.com/assurrussa/flint/resource"
)

// DescribeBatchEdit returns batch-editable columns, authorized row baselines, and mutation URLs
// for a custom admin page showing rows of the named resource. A nil descriptor with no error
// indicates that batch editing is disabled or no supplied row is editable by the viewer.
func DescribeBatchEdit(
	r *web.Request, resourceKey string, refs []resource.RevisionedID,
) (*resource.BatchEditDescriptor, error) {
	ops, err := verifiedPageOperations(r)
	if err != nil {
		return nil, err
	}
	return admincrud.DescribeBatchEdit(r, ops.resources[resourceKey], refs)
}
