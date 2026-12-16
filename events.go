package flint

import "github.com/assurrussa/flint/resource"

type (
	// ResourceCreated is dispatched via go.laravel.com/event after a create transaction commits.
	ResourceCreated[T any] = resource.Created[T]
	// ResourceUpdated is dispatched via go.laravel.com/event after an update transaction commits.
	ResourceUpdated[T any] = resource.Updated[T]
	// ResourceDeleted is dispatched via go.laravel.com/event after a delete or trash transaction commits.
	ResourceDeleted[T any] = resource.Deleted[T]
	// ResourceRestored is dispatched via go.laravel.com/event after a restore transaction commits.
	ResourceRestored[T any] = resource.Restored[T]
	// RecordActionExecuted is dispatched via go.laravel.com/event after a record action transaction commits.
	RecordActionExecuted[T any] = resource.RecordActionExecuted[T]
	// BatchEdited is dispatched via go.laravel.com/event after an atomic batch edit transaction commits.
	BatchEdited[T any] = resource.BatchEdited[T]
)
