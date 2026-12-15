package resource

// Created is dispatched after the database transaction creating a record commits.
type Created[T any] struct {
	Resource string
	ID       string
	Record   T
}

// Updated is dispatched after the database transaction updating a record commits.
type Updated[T any] struct {
	Resource string
	ID       string
	Record   T
}

// Deleted is dispatched after the database transaction deleting or soft-deleting a record commits.
type Deleted[T any] struct {
	Resource string
	ID       string
	Record   T
	Soft     bool
}

// Restored is dispatched after the database transaction restoring a soft-deleted record commits.
type Restored[T any] struct {
	Resource string
	ID       string
	Record   T
}

// RecordActionExecuted is dispatched after the database transaction executing a record action commits.
type RecordActionExecuted[T any] struct {
	Resource string
	Action   string
	ID       string
	Record   T
}
