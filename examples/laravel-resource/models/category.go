package models

import "time"

// Category belongs to the host application, not to the Flint resource.
type Category struct {
	ID        int64
	Name      string
	DeletedAt *time.Time
	Products  []Product `model:"has_many"`
}
