package models

import (
	clock "time"

	"go.laravel.com/date"
	"go.laravel.com/numeric"
)

// Invoice exercises direct scalar columns, a custom column and an aliased import.
type Invoice struct {
	ID       int64
	Title    string `db:"subject"`
	Amount   numeric.Decimal
	Paid     bool
	IssuedOn date.Date
	PostedAt *clock.Time
	Rate     float64
	Seats    *int
	Internal string
	Secret   string `db:"-"`
	Version  int64  `db:"row_version"`
}
