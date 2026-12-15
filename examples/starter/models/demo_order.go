package models

import (
	"context"
	"time"

	"go.laravel.com/model"
)

// The application owns order states. Only a draft can be edited directly.
const (
	OrderDraft      = "draft"
	OrderConfirmed  = "confirmed"
	OrderProcessing = "processing"
	OrderCompleted  = "completed"
	OrderCancelled  = "cancelled"
)

// DemoOrder and its items are edited as one versioned document.
type DemoOrder struct {
	ID             int64
	SellerID       int64
	Fulfillment    string
	Address        string
	BillingAddress string
	Status         string
	CancelReason   string
	CancelComment  *string
	Total          int64
	Revision       int64
	DeletedAt      *time.Time
	Seller         *DemoSeller     `model:"belongs_to,foreign_key=seller_id"`
	Items          []DemoOrderItem `model:"has_many,foreign_key=order_id"`
}

func (DemoOrder) TableName() string { return "demo_orders" }

// CanTransitionTo checks the order lifecycle independently of staff permissions.
func (order DemoOrder) CanTransitionTo(next string) bool {
	switch next {
	case OrderConfirmed:
		return order.Status == OrderDraft
	case OrderProcessing:
		return order.Status == OrderConfirmed
	case OrderCompleted:
		return order.Status == OrderProcessing
	case OrderCancelled:
		return order.Status == OrderDraft || order.Status == OrderConfirmed || order.Status == OrderProcessing
	default:
		return false
	}
}

// Creating initializes new orders regardless of the editor or seeder used.
func (order *DemoOrder) Creating(context.Context) error {
	if order.Status == "" {
		order.Status = OrderDraft
	}
	return nil
}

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
