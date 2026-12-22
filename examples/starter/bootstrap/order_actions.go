package bootstrap

import (
	"context"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const (
	orderStatusKey   = "status"
	cancelReasonKey  = "cancel_reason"
	cancelCommentKey = "cancel_comment"
	otherReason      = "other"
	onlyDraft        = "Only draft orders can be confirmed."
	onlyConfirmed    = "Only confirmed orders can start processing."
	onlyProcessing   = "Only orders in processing can be completed."
	onlyOpen         = "Only open orders can be cancelled."
)

func orderStatusBadges() map[string]resource.Badge {
	return map[string]resource.Badge{
		models.OrderDraft:      {Label: "Draft", Tooltip: "Awaiting confirmation", Labels: orderRU("Черновик"), Tone: neutralBadgeTone},
		models.OrderConfirmed:  {Label: "Confirmed", Labels: orderRU("Подтверждён"), Tone: "info"},
		models.OrderProcessing: {Label: "Processing", Labels: orderRU("В обработке"), Tone: "warning"},
		models.OrderCompleted:  {Label: "Completed", Labels: orderRU("Выполнен"), Tone: "success"},
		models.OrderCancelled:  {Label: "Cancelled", Labels: orderRU("Отменён"), Tone: "danger"},
	}
}

func orderRU(s string) map[string]string { return map[string]string{"ru": s} }

func cancellationReasons() []resource.Choice {
	return []resource.Choice{
		{Value: "customer", Label: "Customer request"},
		{Value: "stock", Label: "Out of stock"},
		{Value: "mistake", Label: "Order error"},
		{Value: otherReason, Label: "Other"},
	}
}

func cancellationLabels() map[string]map[string]string {
	return map[string]map[string]string{
		"customer":  orderRU("Отказ покупателя"),
		"stock":     orderRU("Отсутствие товара"),
		"mistake":   orderRU("Ошибка оформления"),
		otherReason: orderRU("Другое"),
	}
}

func orderReasonBadges() map[string]resource.Badge {
	badges := make(map[string]resource.Badge)
	labels := cancellationLabels()
	for _, reason := range cancellationReasons() {
		badges[reason.Value] = resource.Badge{Label: reason.Label, Labels: labels[reason.Value], Tone: neutralBadgeTone}
	}
	return badges
}

func canEditDemoOrder(_ context.Context, order models.DemoOrder) error {
	if order.Status != models.OrderDraft {
		return resource.ErrForbidden
	}
	return nil
}

func authorizeOrderAction(ctx context.Context, order models.DemoOrder) error {
	if order.DeletedAt != nil {
		return resource.ErrForbidden
	}
	return demoCatalogPermission(ctx, resource.Update, &order)
}

func orderAvailable(next, reason string) func(context.Context, models.DemoOrder) string {
	return func(_ context.Context, order models.DemoOrder) string {
		if order.CanTransitionTo(next) {
			return ""
		}
		return reason
	}
}

func demoOrderActions() []flint.RecordAction[models.DemoOrder] {
	return []flint.RecordAction[models.DemoOrder]{
		flint.Action[models.DemoOrder]("confirm", "Confirm order").
			Icon("check").Labels(orderRU("Подтвердить заказ")).
			Confirm("Confirm selected orders?").ConfirmLabels(orderRU("Подтвердить выбранные заказы?")).
			Writes(orderStatusKey).Authorize(authorizeOrderAction).
			Available(orderAvailable(models.OrderConfirmed, onlyDraft)).
			DisabledLabels(map[string]map[string]string{onlyDraft: orderRU("Подтвердить можно только черновик.")}).
			AllowBulk().Handle(confirmDemoOrder),
		flint.Action[models.DemoOrder]("process", "Start processing").
			Icon("workflow").Labels(orderRU("Начать обработку")).
			Confirm("Start processing selected orders?").ConfirmLabels(orderRU("Начать обработку выбранных заказов?")).
			Writes(orderStatusKey).Authorize(authorizeOrderAction).
			Available(orderAvailable(models.OrderProcessing, onlyConfirmed)).
			DisabledLabels(map[string]map[string]string{
				onlyConfirmed: orderRU("В обработку можно взять только подтверждённый заказ."),
			}).
			AllowBulk().Handle(setOrderStatus(models.OrderProcessing)),
		flint.Action[models.DemoOrder]("complete", "Complete order").
			Icon("package").Labels(orderRU("Завершить заказ")).
			Confirm("Complete selected orders?").ConfirmLabels(orderRU("Завершить выбранные заказы?")).
			Writes(orderStatusKey).Authorize(authorizeOrderAction).
			Available(orderAvailable(models.OrderCompleted, onlyProcessing)).
			DisabledLabels(map[string]map[string]string{onlyProcessing: orderRU("Завершить можно только заказ в обработке.")}).
			AllowBulk().Handle(setOrderStatus(models.OrderCompleted)),
		cancelOrderAction(),
	}
}

func setOrderStatus(status string) func(context.Context, models.DemoOrder) (map[string]any, error) {
	return func(context.Context, models.DemoOrder) (map[string]any, error) {
		return map[string]any{orderStatusKey: status}, nil
	}
}

// Check availability under the action's transaction without repricing stored lines.
// All subsequent transitions use the snapshot, even if a product is archived.
func confirmDemoOrder(ctx context.Context, order models.DemoOrder) (map[string]any, error) {
	items, err := model.Related[models.DemoOrderItem](&order, orderItemsKey).OrderBy("id").LockForUpdate().Get(ctx)
	if err != nil {
		return nil, err
	}
	ids := make(map[int64]struct{}, len(items))
	for _, item := range items {
		ids[item.ProductID] = struct{}{}
	}
	if len(ids) == 0 {
		return nil, orderActionError(ctx, "_form", "Add an item before confirming the order.",
			"Добавьте хотя бы одну позицию перед подтверждением заказа.")
	}
	active, err := orderProducts(ctx, model.Query[models.DemoProduct]()).
		WhereEq("seller_id", order.SellerID).WhereIn("id", slices.Collect(maps.Keys(ids))).OrderBy("id").LockForUpdate().Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(active) != len(ids) {
		return nil, orderActionError(ctx, "_form", "A product is no longer available from this seller. Review the order items.",
			"У продавца больше нет одного из товаров. Проверьте состав заказа.")
	}
	return map[string]any{orderStatusKey: models.OrderConfirmed}, nil
}

func orderActionError(ctx context.Context, field, message, ru string) error {
	if flint.ActionLocale(ctx) == "ru" {
		message = ru
	}
	return &resource.ValidationError{Fields: map[string]string{field: message}}
}

type cancelOrderInput struct {
	Reason  string
	Comment string
}

func cancelOrderAction() flint.RecordAction[models.DemoOrder] {
	other := resource.Equal("reason", otherReason)
	return flint.FormAction[models.DemoOrder, cancelOrderInput]("cancel", "Cancel order").
		Icon("circle-x").Danger().Labels(orderRU("Отменить заказ")).
		Confirm("Cancel selected orders?").ConfirmLabels(orderRU("Отменить выбранные заказы?")).
		Fields(
			fields.Select("reason", "Reason", cancellationReasons(), fields.Required(), fields.Labels(orderRU("Причина"))),
			fields.Textarea("comment", "Comment", fields.Labels(orderRU("Комментарий"))),
		).
		Rules(map[string]resource.FieldRules{"comment": {VisibleWhen: other, RequiredWhen: other}}).
		ChoiceLabels("reason", cancellationLabels()).
		Writes(orderStatusKey, cancelReasonKey, cancelCommentKey).
		Permission("orders.cancel").Authorize(authorizeOrderAction).
		Available(orderAvailable(models.OrderCancelled, onlyOpen)).
		DisabledLabels(map[string]map[string]string{onlyOpen: orderRU("Отменить можно только открытый заказ.")}).
		AllowBulk().Handle(cancelDemoOrder)
}

func cancelDemoOrder(ctx context.Context, _ models.DemoOrder, input cancelOrderInput) (map[string]any, error) {
	values := map[string]any{orderStatusKey: models.OrderCancelled, cancelReasonKey: input.Reason}
	if input.Reason == otherReason {
		comment := strings.TrimSpace(input.Comment)
		// A cancellation must fit MySQL TEXT and contain valid PostgreSQL text.
		switch {
		case comment == "":
			return nil, orderActionError(ctx, "comment", "Explain why you are cancelling the order.", "Уточните причину отмены.")
		case !utf8.ValidString(comment) || strings.ContainsRune(comment, '\x00'):
			return nil, orderActionError(ctx, "comment", "Remove unsupported characters from the comment.",
				"Удалите недопустимые символы из комментария.")
		case len(comment) > 65535:
			return nil, orderActionError(ctx, "comment", "Keep the comment within 65,535 bytes.",
				"Сократите комментарий до 65 535 байт.")
		}
		values[cancelCommentKey] = comment
	}
	return values, nil
}
