package models

import (
	"time"

	"go.laravel.com/model"
)

// MaxDemoPrice leaves enough room for 100 lines of 10,000 units each.
const MaxDemoPrice = 1_000_000_000

// DemoProduct demonstrates native Laravel Go relationships. The application
// model has no dependency on the Flint resource that presents it.
type DemoProduct struct {
	NameEnglish string
	ID          int64
	Name        string
	SellerID    int64
	SKU         *string
	Price       int64 // kopecks
	PhotoKey    string
	VideoKey    string
	Revision    int64
	DeletedAt   *time.Time
	Seller      *DemoSeller        `model:"belongs_to,foreign_key=seller_id"`
	Detail      *DemoProductDetail `model:"has_one,foreign_key=product_id"`

	//nolint:lll // The native join keys and the active scope belong on the same field.
	Stores []DemoStore `model:"belongs_to_many,table=demo_product_stores,parent_column=product_id,related_column=store_id,scope=Active"`
	//nolint:lll // The self-reference needs both pivot directions explicitly.
	RelatedProducts []DemoProduct `model:"belongs_to_many,table=demo_product_relations,parent_column=product_id,related_column=related_product_id,scope=Active"`
}

// TableName returns the example table for products.
func (DemoProduct) TableName() string { return "demo_products" }

// Active keeps soft-deleted products out of ordinary model relationships.
func (DemoProduct) Active(q *model.Builder[DemoProduct]) *model.Builder[DemoProduct] {
	return q.WhereNull("demo_products.deleted_at")
}

// DemoSeller is the owner of products in the example catalog.
type DemoSeller struct {
	ClipKey  *string
	Slug     *string
	Revision int64
	ID       int64
	Name     string
	Products []DemoProduct `model:"has_many,foreign_key=seller_id,scope=Active"`
	Orders   []DemoOrder   `model:"has_many,foreign_key=seller_id,scope=Active"`
}

// TableName returns the example table for sellers.
func (DemoSeller) TableName() string { return "demo_sellers" }

// DemoProductDetail reads the SKU projection for a catalog product.
// Its ID is the product ID. All writes go through DemoProduct.
type DemoProductDetail struct {
	ID        int64
	ProductID int64
	SKU       string
}

// TableName returns the example table for product details.
func (DemoProductDetail) TableName() string { return "demo_product_details" }

// DemoStore is a store that carries one or more catalog products.
type DemoStore struct {
	ID        int64
	Name      string
	Revision  int64
	DeletedAt *time.Time
	//nolint:lll // The inverse uses the same pivot, with the keys reversed.
	Products []DemoProduct `model:"belongs_to_many,table=demo_product_stores,parent_column=store_id,related_column=product_id,scope=Active"`
}

// TableName returns the example table for stores.
func (DemoStore) TableName() string { return "demo_stores" }

// Active keeps a store's product links intact while it is in the trash.
func (DemoStore) Active(q *model.Builder[DemoStore]) *model.Builder[DemoStore] {
	return q.WhereNull("demo_stores.deleted_at")
}

// DemoCollection groups products offered by a single seller.
type DemoCollection struct {
	ID       int64
	Name     string
	SellerID int64
	Revision int64
	Seller   *DemoSeller `model:"belongs_to,foreign_key=seller_id"`
	//nolint:lll // Keep the association and its pivot keys on the model.
	Products []DemoProduct `model:"belongs_to_many,table=demo_collection_products,parent_column=collection_id,related_column=product_id"`
}

func (DemoCollection) TableName() string { return "demo_collections" }
