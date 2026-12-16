package panelstore

import (
	"context"

	"go.laravel.com/db"
)

// OperationWriter changes the request's shared write tracker. Isolate an
// operation lookup so ordinary list queries keep their replica routing.
func OperationWriter(ctx context.Context) context.Context {
	return db.ReadFromWriter(db.TrackWrites(ctx))
}
