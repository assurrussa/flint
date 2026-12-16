package access

// AdministratorTrashed is dispatched after the built-in administrator directory
// commits moving an account to the trash. IDs refer to local Flint accounts.
type AdministratorTrashed struct {
	AdministratorID int64
	ActorID         int64
}

// AdministratorRestored is dispatched after the built-in administrator directory
// commits restoring an account. IDs refer to local Flint accounts.
type AdministratorRestored struct {
	AdministratorID int64
	ActorID         int64
}
