// The shop reserves catalog access for its owner.
package main

import (
	"log"

	catalog "example.test/flint-catalog"
	"example.test/flint-consumer/catalog-hosts/host"
	"example.test/flint-consumer/policies"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

type Product struct {
	ID        int64
	SKU       string `db:"sku"`
	Title     string
	Tags      db.JSON[[]string] `db:",default"`
	Price     int64
	Published bool
	Enabled   bool `db:"active,default"`
	Revision  int64
}

func (Product) Active(q *model.Builder[Product]) *model.Builder[Product] {
	return q.WhereEq("active", true)
}

func main() {
	err := host.Run("/shop", "SHOP-001", "Shop product", catalog.Config[Product, host.Supplier]{
		ProductScope: (Product{}).Active,
		Authorize:    policies.AppearancePrincipal,
		Published:    func(row Product) bool { return row.Published },
	})
	if err != nil {
		log.Fatal(err)
	}
}
