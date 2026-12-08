package models

import "strconv"

// User is the example application's session identity.
type User struct {
	ID            int64
	Email         string
	Password      string
	RememberToken *string
	TeamID        int64
	Admin         bool
}

// Preserve the existing decimal session ID when moving to Laravel's typed auth.
func (u User) AuthIdentifier() string { return strconv.FormatInt(u.ID, 10) }
func (u User) AuthPassword() string   { return u.Password }
func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}
