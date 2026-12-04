package models

// User is the example application's session identity.
type User struct {
	ID            int64
	Email         string
	Password      string
	RememberToken *string
	TeamID        int64
	Admin         bool
}
