package bootstrap

import (
	"context"
	"unicode/utf8"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const (
	demoQuantityKey    = "quantity"
	demoOrdersKey      = "demo-orders"
	fulfillmentKey     = "fulfillment"
	shippingAddressKey = "address"
	billingAddressKey  = "billing_address"
	orderItemsKey      = "items"
	orderTotalKey      = "total"
	demoCurrency       = "RUB"
	maxDemoQuantity    = 10_000
)

func validateDemoPrice(_ context.Context, product models.DemoProduct) (validation.Errors, error) {
	var invalid validation.Errors
	if utf8.RuneCountInString(product.Name) > 255 {
		invalid.Add(demoCatalogNameKey, "Enter a product name of at most 255 characters.")
	}
	if product.Price < 0 || product.Price > models.MaxDemoPrice {
		invalid.Add(demoPriceKey, "Enter a price from 0 to 1,000,000,000 kopecks.")
	}
	return invalid, nil
}

func validateBillingAddress(_ context.Context, order models.DemoOrder) (validation.Errors, error) {
	var invalid validation.Errors
	if utf8.RuneCountInString(order.BillingAddress) > 255 {
		invalid.Add(billingAddressKey, "Enter a billing address of at most 255 characters.")
	}
	return invalid, nil
}

func orderStatuses() []string {
	return []string{models.OrderDraft, models.OrderConfirmed, models.OrderProcessing, models.OrderCompleted, models.OrderCancelled}
}

func demoOrders(editable, lazyDetail bool) flint.Registration {
	delivery := resource.Equal(fulfillmentKey, "delivery")
	definition := flint.Resource[models.DemoOrder]{
		Key: demoOrdersKey, Title: "Demo orders", Titles: map[string]string{"ru": "Заказы"},
		Navigation:  resource.Navigation{Icon: documentIcon},
		Concurrency: resource.Concurrency{RevisionColumn: starterRevisionColumn}, SoftDelete: editable,
		Fields: []flint.Field{
			fields.Integer("id", "ID", fields.Sortable()),
			fields.Text(orderStatusKey, "Status", fields.Sortable(), fields.Filterable(),
				fields.Badges(orderStatusBadges()), fields.Labels(map[string]string{"ru": "Статус"})),
			fields.Text("seller.name", "Seller", fields.Filterable(), fields.Labels(map[string]string{"ru": demoSellerRU})),
			fields.Select(fulfillmentKey, "Fulfillment", []resource.Choice{
				{Value: "pickup", Label: "Pickup"}, {Value: "delivery", Label: "Delivery"},
			}, fields.Editable(), fields.Initial("pickup"), fields.Required(), fields.Labels(map[string]string{"ru": "Получение"})),
			fields.Text(shippingAddressKey, "Address", fields.Editable(), fields.HideOnIndex(),
				fields.Labels(map[string]string{"ru": "Адрес"})),
			fields.Text(billingAddressKey, "Billing address", fields.Editable(), fields.HideOnIndex(),
				fields.Labels(map[string]string{"ru": "Адрес для счёта"})),
			fields.Integer(orderTotalKey, "Total", fields.Currency(demoCurrency), fields.Sortable(),
				fields.Labels(map[string]string{"ru": "Итого"})),
			fields.Text(cancelReasonKey, "Cancellation reason", fields.HideOnIndex(), fields.Badges(orderReasonBadges()),
				fields.Labels(map[string]string{"ru": "Причина отмены"})),
			fields.Textarea(cancelCommentKey, "Cancellation comment", fields.HideOnIndex(),
				fields.Labels(map[string]string{"ru": "Комментарий к отмене"})),
		},
		Presentation: resource.Presentation{
			LazyDetail: lazyDetail,
			View:       resource.Drawer, Edit: resource.Drawer,
			Grid: &resource.GridPresentation{
				SummaryFields: []string{"id", orderStatusKey, orderTotalKey},
				FilterLinks:   &resource.GridFilterLinks{Key: orderStatusKey, Values: orderStatuses()},
			},
			CreateLayout: &resource.FormLayout{Size: "xl"}, EditLayout: &resource.FormLayout{Size: "xl"},
			Tabs: []resource.FormTab{{
				Key: "order", Title: "Order", Titles: map[string]string{"ru": "Заказ"},
				Fields: []string{demoSellerKey, orderItemsKey, orderTotalKey, fulfillmentKey, shippingAddressKey, billingAddressKey},
			}},
			Rules: map[string]resource.FieldRules{shippingAddressKey: {VisibleWhen: delivery, RequiredWhen: delivery}},
		},
	}
	options := flint.ModelOptions[models.DemoOrder]{
		Scope:     crud.ModelScope((models.DemoOrder{}).Active),
		Authorize: demoCatalogRead[models.DemoOrder],
		Relations: []flint.Relation[models.DemoOrder]{
			flint.BelongsTo[models.DemoOrder](demoSellerKey, "Seller", demoSellerKey, availableDemoSellers,
				func(s models.DemoSeller) string { return s.Name }, fields.Editable(), fields.Required(),
				fields.SearchChoicesBy("name"), fields.HideOnIndex(), fields.HideOnDetail(),
				fields.Labels(map[string]string{"ru": demoSellerRU})),
		},
		Filters:   demoOrderFilters(),
		Repeaters: []flint.Group[models.DemoOrder]{demoOrderItems(editable)},
		Reactive: []flint.Reaction[models.DemoOrder]{
			flint.Computed(orderTotalKey, []string{orderItemsKey}, demoOrderTotal).Persist(),
		},
	}
	if editable {
		definition.Presentation.EditLayout.Tabs = []resource.FormTab{{
			Key: "order", Title: "Order", Titles: map[string]string{"ru": "Заказ"},
			Fields: []string{demoSellerKey, orderItemsKey, orderTotalKey},
			Sections: []resource.FormSection{
				{
					Key: "shipping", Title: "Shipping", Titles: map[string]string{"ru": "Доставка"},
					Fields: []string{fulfillmentKey, shippingAddressKey}, SaveIndependently: true,
				},
				{
					Key: "billing", Title: "Billing", Titles: map[string]string{"ru": "Оплата"},
					Fields: []string{billingAddressKey}, SaveIndependently: true,
				},
			},
		}}
		options.ValidateCreate, options.ValidateUpdate = validateBillingAddress, validateBillingAddress
		options.Scope = demoCatalogScope[models.DemoOrder]
		options.Authorize = authorizeDemoOrder
		options.AuthorizeEdit = canEditDemoOrder
		options.RecordActions = demoOrderActions()
		options.Export = flint.Export[models.DemoOrder]().
			Fields("id", orderStatusKey, fulfillmentKey, orderTotalKey).Formats(excel.CSV, excel.XLSX).AllowQueue()
		options.History = flint.History[models.DemoOrder]().
			Fields(orderStatusKey, fulfillmentKey, orderTotalKey, cancelReasonKey).
			Repeaters(orderItemsKey).AuthorizeArchivedRow(archivedOrderItem).TrackActions().AuthorizeView(viewHistory[models.DemoOrder]).
			AllowRestore().AuthorizeRestore(restoreHistory[models.DemoOrder])
	}
	return flint.Model(definition, options)
}

func demoOrderFilters() []crud.Option[models.DemoOrder] {
	return []crud.Option[models.DemoOrder]{crud.WithFilters(
		crud.Search(func(q *model.Builder[models.DemoOrder], term string) *model.Builder[models.DemoOrder] {
			pattern := "%" + term + "%"
			return q.WhereRelation(demoSellerKey, "name", "like", pattern).OrWhereLike(fulfillmentKey, pattern, false)
		}),
		crud.Scope(fulfillmentKey, "Fulfillment", func(
			q *model.Builder[models.DemoOrder], method string,
		) *model.Builder[models.DemoOrder] {
			return q.WhereEq(fulfillmentKey, method)
		}).WithLabels(map[string]string{"ru": "Получение"}),
	)}
}

func authorizeDemoOrder(ctx context.Context, op resource.Operation, order *models.DemoOrder) error {
	if op == resource.Delete && order != nil && order.Status != models.OrderDraft {
		return resource.ErrForbidden
	}
	if err := demoCatalogPermission(ctx, op, order); err != nil {
		return err
	}
	return checkCatalogChoices(ctx)
}

func demoOrderItems(editable bool) flint.Group[models.DemoOrder] {
	return flint.Repeater[models.DemoOrder, models.DemoOrderItem](orderItemsKey, "Order items").
		Labels(map[string]string{"ru": "Позиции заказа"}).
		Fields(
			fields.Integer(demoQuantityKey, "Quantity", fields.Editable(), fields.Initial(int64(1)), fields.Required(),
				fields.Labels(map[string]string{"ru": "Количество"})),
			fields.Integer(demoPriceKey, "Unit price", fields.Currency(demoCurrency), fields.Labels(map[string]string{"ru": demoPriceRU})),
			fields.Integer("amount", "Amount", fields.Currency(demoCurrency), fields.Labels(map[string]string{"ru": "Сумма"})),
		).
		Relations(flint.BelongsTo[models.DemoOrderItem](demoProductKey, "Product", demoProductKey, orderProducts,
			func(p models.DemoProduct) string { return p.Name }, fields.Editable(), fields.Required(),
			fields.SearchChoicesBy("name"), fields.Labels(map[string]string{"ru": demoProductRU}))).
		Reactive(
			flint.DependentRelation(demoProductKey, []string{"parent.seller"}, productsForSeller),
			flint.Computed(demoPriceKey, []string{demoProductKey}, demoItemPrice).Persist().Confirm(),
			flint.Computed("amount", []string{demoQuantityKey, demoPriceKey}, demoItemAmount).Persist(),
		).
		MinItems(1).MaxItems(100).Reorderable("position").Revision(starterRevisionColumn).
		Authorize(func(ctx context.Context, op resource.Operation, _ models.DemoOrder, line *models.DemoOrderItem) error {
			if !editable {
				return demoCatalogRead(ctx, op, line)
			}
			return demoCatalogPermission(ctx, op, line)
		})
}

func orderProducts(_ context.Context, q *model.Builder[models.DemoProduct]) *model.Builder[models.DemoProduct] {
	return (models.DemoProduct{}).Active(q)
}

func productsForSeller(
	_ context.Context, d flint.Draft[models.DemoOrderItem], q *model.Builder[models.DemoProduct],
) *model.Builder[models.DemoProduct] {
	order, _ := d.Parent.(models.DemoOrder)
	return q.WhereGt("seller_id", 0).WhereEq("seller_id", order.SellerID)
}

func demoItemPrice(ctx context.Context, d flint.Draft[models.DemoOrderItem]) (int64, error) {
	// An existing line keeps its captured price, including on quantity changes.
	if d.Original != nil && d.Original.ProductID == d.Current.ProductID {
		return d.Original.Price, nil
	}
	q := productsForSeller(ctx, d, orderProducts(ctx, model.Query[models.DemoProduct]()))
	if d.Saving {
		q = q.LockForUpdate()
	}
	product, err := q.Find(ctx, d.Current.ProductID)
	if db.IsNotFound(err) {
		return 0, &resource.ValidationError{Fields: map[string]string{demoProductKey: "Select an available option."}}
	}
	if err != nil {
		return 0, err
	}
	return product.Price, nil
}

func demoItemAmount(_ context.Context, d flint.Draft[models.DemoOrderItem]) (int64, error) {
	if d.Current.Quantity < 1 || d.Current.Quantity > maxDemoQuantity {
		return 0, &resource.ValidationError{Fields: map[string]string{demoQuantityKey: "Quantity must be between 1 and 10,000."}}
	}
	if d.Current.Price < 0 || d.Current.Price > models.MaxDemoPrice {
		return 0, &resource.ValidationError{Fields: map[string]string{demoProductKey: "Select an available option."}}
	}
	return d.Current.Quantity * d.Current.Price, nil
}

func demoOrderTotal(_ context.Context, d flint.Draft[models.DemoOrder]) (int64, error) {
	var total int64
	for _, item := range d.Current.Items {
		total += item.Amount
	}
	return total, nil
}

func archivedOrderItem(ctx context.Context, order models.DemoOrder, group, _ string) error {
	if group != orderItemsKey {
		return resource.ErrForbidden
	}
	return viewHistory(ctx, order)
}
