package guides

import (
	"context"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/dashboard"
	"github.com/assurrussa/flint/form"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

// StaffAccount represents an authenticated host user for RC4 policy examples.
type StaffAccount struct {
	ID    int64
	Admin bool
}

// RC4LineItem is a child record aggregated on [RC4Order].
type RC4LineItem struct {
	ID      int64
	OrderID int64
	Amount  int64
}

// RC4Order demonstrates Eloquent relation aggregates, operation-scoped fields,
// full-page Show presentation, and 4-layer CRUD lifecycle hooks.
type RC4Order struct {
	ID         int64
	Code       string        `json:"code"`
	Note       string        `json:"note"`
	Total      int64         `json:"total"`
	Locked     bool          `json:"locked"`
	CreatedAt  time.Time     `json:"created_at"`
	Revision   int64
	Items      []RC4LineItem `model:"has_many,foreign_key=order_id"`
	ItemsCount int64         `model:"count"`
	ItemsSum   float64       `model:"sum=items.amount"`
}

// RC4OrderForm validates full create/update payloads with go.laravel.com/validation.
type RC4OrderForm struct {
	Code string `json:"code"`
	Note string `json:"note"`
}

// Rules returns validation rules for [RC4OrderForm].
func (f *RC4OrderForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code, rule.Required),
	)
}

// RC4OrderResource declares a model resource using the RC4 APIs.
func RC4OrderResource(policy flint.ModelPolicy[StaffAccount, RC4Order]) flint.Registration {
	return flint.Model(flint.Resource[RC4Order]{
		Key:   "rc4-orders",
		Title: "Orders",
		Presentation: flint.Presentation{
			View: flint.ModeFullPage,
		},
		Fields: []flint.Field{
			fields.Text("code", "Code", fields.CreateOnly(), fields.Required(), fields.Sortable()),
			fields.Text("note", "Note", fields.UpdateOnly()),
			fields.Integer("total", "Total", fields.Sortable()),
			fields.Integer("items_count", "Items count"),
			fields.Float("items_sum", "Items sum"),
		},
		Concurrency: flint.Revision("revision"),
		Scope:       flint.AllRows[RC4Order],
		Authorize:   flint.AuthorizeModel(policy),
		ValidateCreate: flint.ValidateForm(func(row RC4Order) RC4OrderForm {
			return RC4OrderForm{Code: row.Code, Note: row.Note}
		}),
		ValidateUpdateWith: flint.ValidatePatchRules(func(check flint.UpdateCheck[RC4Order], row *RC4Order) ([]validation.FieldRules, error) {
			if check.Original.Locked && check.Touched("note") {
				return nil, flint.DeleteDenied("Locked orders cannot be edited.")
			}
			return []validation.FieldRules{
				rule.Field(&row.Code, rule.Required),
			}, nil
		}),
		ValidateDelete: func(_ context.Context, _ resource.Operation, row RC4Order) error {
			if row.Locked {
				return flint.DeleteDenied("Locked orders cannot be deleted.")
			}
			return nil
		},
	})
}

// RC4OperationsResource demonstrates [flint.AuthorizeOperations] for Host Auth apps.
func RC4OperationsResource() flint.Registration {
	return flint.Model(flint.Resource[RC4Order]{
		Key:         "rc4-readonly-orders",
		Title:       "Read-only orders",
		Concurrency: flint.Revision("revision"),
		Fields: []flint.Field{
			fields.Text("code", "Code", fields.Sortable()),
		},
		Scope:     flint.AllRows[RC4Order],
		Authorize: flint.AuthorizeOperations[RC4Order]([]resource.Operation{flint.OpList}),
	})
}

// RC4OrderPolicy returns a typed [flint.ModelPolicy] matching Laravel Go policies/* (*T).
func RC4OrderPolicy() flint.ModelPolicy[StaffAccount, RC4Order] {
	allow := func(_ context.Context, u *StaffAccount) error {
		if u == nil || !u.Admin {
			return auth.Deny("forbidden")
		}
		return nil
	}
	return flint.ModelPolicy[StaffAccount, RC4Order]{
		ViewAny:     func() auth.Ability[StaffAccount] { return allow },
		View:        func(*RC4Order) auth.Ability[StaffAccount] { return allow },
		Create:      func() auth.Ability[StaffAccount] { return allow },
		Update:      func(*RC4Order) auth.Ability[StaffAccount] { return allow },
		Delete:      func(*RC4Order) auth.Ability[StaffAccount] { return allow },
		ForceDelete: func(*RC4Order) auth.Ability[StaffAccount] { return allow },
	}
}

// RC4DashboardWidgets declares declarative metrics and trends over model.Builder[RC4Order].
func RC4DashboardWidgets() []dashboard.Widget {
	scope := func(_ *web.Request, q *model.Builder[RC4Order]) (*model.Builder[RC4Order], error) {
		return q, nil
	}
	period := dashboard.Last30Days()
	return []dashboard.Widget{
		dashboard.CountModel(dashboard.Metric("orders-count", "Orders"), "created_at", period, scope),
		dashboard.SumModel(dashboard.Metric("orders-revenue", "Revenue"), "total", "created_at", period, nil, scope),
		dashboard.TrendCount(dashboard.Chart("orders-trend", "Order trend"), "Orders", "created_at", dashboard.LastNDays(7), scope),
	}
}

// RC4FilterGrid builds a standalone [flint.Grid] using Date, Checkbox, and MultiSelect filters.
func RC4FilterGrid() flint.Grid {
	return flint.Grid{
		Title: "Order report",
		Columns: []flint.GridColumn{
			{Key: "code", Label: "Code", Sortable: true},
		},
		Filters: []form.Field{
			form.Date("issued_on", "Issued on"),
			form.Checkbox("locked", "Locked"),
			form.MultiSelect("status", "Status",
				form.Choice{Value: "draft", Label: "Draft"},
				form.Choice{Value: "paid", Label: "Paid"},
			),
		},
		Rows: []flint.GridRow{},
	}
}
