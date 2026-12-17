// The warehouse admits all authorized staff and maps its own model names.
package main

import (
	"log"

	catalog "example.test/flint-catalog"
	"example.test/flint-consumer/catalog-hosts/host"
	"example.test/flint-consumer/policies"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

type StockItem struct {
	ID          int64
	Code        string            `db:"sku"`
	Description string            `db:"title"`
	Tags        db.JSON[[]string] `db:",default"`
	Price       int64
	Listed      bool `db:"published"`
	InStock     bool `db:"active,default"`
	Revision    int64
}

func (StockItem) TableName() string { return "products" }

func (StockItem) Active(q *model.Builder[StockItem]) *model.Builder[StockItem] {
	return q.WhereEq("active", true)
}

func main() {
	err := host.Run("/warehouse", "WH-001", "Warehouse item", catalog.Config[StockItem, host.Supplier]{
		ProductScope: (StockItem{}).Active,
		Authorize:    policies.PanelPrincipal,
		Published:    func(row StockItem) bool { return row.Listed },
	})
	if err != nil {
		log.Fatal(err)
	}
}
