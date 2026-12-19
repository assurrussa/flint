package models

import "time"

type Post struct {
	ID        int64
	Title     string
	Published bool
	Revision  int64
	DeletedAt *time.Time
}
