package models

import (
	"time"

	"go.laravel.com/model"
)

// DemoOrder and its items are edited as one versioned document.
type DemoOrder struct {
	ID          int64
	SellerID    int64
	Fulfillment string
	Address     string
	Total       int64
	Revision    int64
	DeletedAt   *time.Time
	Seller      *DemoSeller     `model:"belongs_to,foreign_key=seller_id"`
	Items       []DemoOrderItem `model:"has_many,foreign_key=order_id"`
}

func (DemoOrder) TableName() string { return "demo_orders" }

func (DemoOrder) Active(q *model.Builder[DemoOrder]) *model.Builder[DemoOrder] {
	return q.WhereNull("demo_orders.deleted_at")
}

// DemoOrderItem keeps the unit price at purchase time. All amounts are in kopecks.
type DemoOrderItem struct {
	ID        int64
	OrderID   int64
	ProductID int64
	Quantity  int64
	Price     int64
	Amount    int64
	Position  int64
	Revision  int64
	Product   *DemoProduct `model:"belongs_to,foreign_key=product_id"`
}

func (DemoOrderItem) TableName() string { return "demo_order_items" }
