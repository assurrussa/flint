// Package models contains the application-owned database models.
package models

import (
	"context"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/crud"
)

// Category is a simple catalogue entry owned by a team.
type Category struct {
	ID          int64
	TeamID      int64
	Name        string `db:"display_name"`
	Description string
	Enabled     bool
	Revision    int64
	SearchName  string
	Locked      bool
}

// FlintFilters defines the default filter for category resources.
func (*Category) FlintFilters() []crud.Filter[Category] {
	return []crud.Filter[Category]{crud.Exact[Category]("name")}
}

// Creating assigns the application-owned team and maintains the search column.
func (c *Category) Creating(ctx context.Context) error {
	if c.TeamID == 0 {
		user := auth.User[User](ctx)
		if user == nil {
			return auth.ErrUnauthenticated
		}
		c.TeamID = user.TeamID
	}
	c.SearchName = strings.ToLower(c.Name)

	return nil
}

// Updating keeps the search column in sync with the displayed name.
func (*Category) Updating(_ context.Context, values db.Values) error {
	if name, ok := values["display_name"].(string); ok {
		values["search_name"] = strings.ToLower(name)
	}

	return nil
}

// CategoryChange is an example transaction participant, with no product audit API.
type CategoryChange struct {
	ID         int64
	CategoryID int64
	Operation  string
}
