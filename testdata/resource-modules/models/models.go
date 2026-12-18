// Package models contains the two hosts' existing Laravel model mappings.
package models

type Product struct {
	ID       int64
	Title    string
	Team     int64
	Revision int64
}

func (Product) TableName() string { return "products" }

type Stock struct {
	ID        int64
	Caption   string
	Warehouse int64
	Version   int64
}

func (Stock) TableName() string { return "inventory" }
