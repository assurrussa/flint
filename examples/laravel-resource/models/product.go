// Package models contains the host application's Laravel Go models.
package models

import (
	"time"

	"go.laravel.com/db"
)

// Product is a plain Laravel Go model. It has no dependency on Flint or DataGrid.
type Product struct {
	ID         int64
	Name       string
	Price      int64
	Active     bool
	Revision   int64
	DeletedAt  *time.Time
	ImageURL   *string
	PhotoKey   *string
	Size       *string
	Sizes      *db.JSON[[]string]
	CategoryID *int64
	Category   *Category `json:"category,omitzero" model:"belongs_to"`
}

// NameWithCategory combines the product name and its already loaded category.
func (p Product) NameWithCategory() string {
	if p.Category == nil {
		return p.Name
	}
	return p.Name + " · " + p.Category.Name
}
