// Package models is the existing application model for the Artisan generator test.
package models

type Product struct {
	ID          int64
	DisplayName string
	Version     int64
}

func (Product) TableName() string { return "stock" }
