package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"example.test/flint-consumer/bootstrap"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

// Keep the starter's administrator login, catalogue and existing cancellation
// action. The two desks share the application's primary database.
func runActionForms(env *config.Env) error {
	host, panel := bootstrap.BuildWithModules(env, func(modules []flint.Module) []flint.Module {
		return append(modules,
			flint.Module{ID: "support", Resources: []flint.Registration{tickets()}},
			actionDesk{"tickets", "move", "queue", "/ticket-desk", "TicketDesk", "Ticket desk", "Обращения"}.page(),
			actionDesk{"demo-orders", "cancel", "status", "/order-desk", "OrderDesk", "Order desk", "Заказы операторов"}.page(),
		)
	})
	host.Migrations = append(host.Migrations, db.Migration{Name: "2026_12_15_200000_create_tickets", Run: createTickets})
	host.Seeders = append(slices.Clone(host.Seeders), laravel.Seeder{Name: "tickets", Run: seedTickets})
	return panel.Run(host)
}

type Ticket struct {
	ID       int64
	Subject  string
	Queue    string
	Closed   bool
	Revision int64
}

func createTickets(ctx context.Context) error {
	return schema.Create(ctx, "tickets", func(table *schema.Blueprint) {
		table.ID()
		table.String("subject")
		table.String("queue")
		table.Boolean("closed")
		table.BigInteger("revision").Default(1)
	})
}

func seedTickets(ctx context.Context) error {
	subjects := []string{
		"Update billing address", "Delivery confirmed", "Refund request", "Change of plan", "Payment received",
		"Trial extension", "Account transfer", "Change payment method", "Download invoice", "Shipping date",
	}
	for i, subject := range subjects {
		row := Ticket{Subject: subject, Queue: "inbox", Revision: 1, Closed: i == 1 || i == 4 || i == 6 || i == 8}
		if err := model.Create(ctx, &row); err != nil {
			return err
		}
	}
	return nil
}

type MoveInput struct {
	Queue string
}

func tickets() flint.Registration {
	const closed = "Closed tickets cannot be moved."
	move := flint.FormAction[Ticket, MoveInput]("move", "Move").
		Labels(map[string]string{"ru": "Перенести"}).
		Permission("tickets.move").Authorize(func(context.Context, Ticket) error { return nil }).
		Available(func(_ context.Context, row Ticket) string {
			if row.Closed {
				return closed
			}
			return ""
		}).
		DisabledLabels(map[string]map[string]string{closed: {"ru": "Закрытые обращения переносить нельзя."}}).
		Fields(fields.Select("queue", "Queue", []resource.Choice{
			{Value: "support", Label: "Support"}, {Value: "billing", Label: "Billing"},
		}, fields.Required(), fields.Labels(map[string]string{"ru": "Очередь"}))).
		ChoiceLabels("queue", map[string]map[string]string{"support": {"ru": "Поддержка"}, "billing": {"ru": "Оплата"}}).
		Confirm("Move selected tickets?").ConfirmLabels(map[string]string{"ru": "Перенести выбранные обращения?"}).
		Writes("queue").AllowBulk().
		Handle(func(_ context.Context, _ Ticket, input MoveInput) (map[string]any, error) {
			return map[string]any{"queue": input.Queue}, nil
		})

	return flint.Model(flint.Resource[Ticket]{
		Key: "tickets", Title: "Tickets", Titles: map[string]string{"ru": "Заявки"},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Pagination:  datagrid.Pagination{DefaultSize: 5},
		Fields: []flint.Field{
			fields.Integer("id", "ID", fields.Sortable()),
			fields.Text("subject", "Subject"),
			fields.Text("queue", "Queue", fields.Filterable()),
			fields.Boolean("closed", "Closed"),
		},

		Scope: func(_ context.Context, q *model.Builder[Ticket]) *model.Builder[Ticket] { return q },
		Authorize: func(ctx context.Context, op resource.Operation, _ *Ticket) error {
			if _, ok := flint.PrincipalFrom(ctx); ok && (op == resource.List || op == resource.Update) {
				return nil
			}
			return resource.ErrForbidden
		},
		Actions: []flint.RecordAction[Ticket]{move},
	},
	)
}

type actionDesk struct {
	resource, action, filter, path, component, title, russian string
}

func (desk actionDesk) page() flint.Module {
	return flint.Page(flint.PageOptions{
		ID: desk.resource + ".desk", Path: desk.path, Title: desk.title, Titles: map[string]string{"ru": desk.russian},
		Component: desk.component,
		Authorize: func(r *web.Request) error {
			return flint.From(r).Access().Check(r, flint.ResourcePermission(desk.resource, resource.List))
		},
		Load: desk.load,
		API:  []flint.Route{{Method: http.MethodGet, Path: desk.path + "/rows", Handler: desk.refresh}},
	})
}

// ListRecords applies the registered list policy and scope on every load.
// Only the columns used by these tables leave the application.
func (desk actionDesk) load(r *web.Request) (any, error) {
	params := r.URL.Query()
	query := resource.Query{Page: 1, Sort: resource.Sort{Key: "id", Direction: resource.Ascending}}
	if page, err := strconv.Atoi(params.Get("page")); err == nil && page > 0 && page <= datagrid.MaxPageNumber {
		query.Page = page
	}
	if params.Get("sort") == "desc" {
		query.Sort.Direction = resource.Descending
	}
	if value := params.Get("filter"); value != "" {
		query.Filters = map[string]string{desk.filter: value}
	}
	page, err := flint.From(r).Records().List(r, desk.resource, query)
	if err != nil {
		return nil, err
	}
	rows := make([]map[string]any, 0, len(page.Records))
	refs := make([]resource.RevisionedID, 0, len(page.Records))
	for _, row := range page.Records {
		refs = append(refs, resource.RevisionedID{ID: row.ID, Revision: row.Revision})
		view := map[string]any{"id": row.ID, "state": row.Values[desk.filter]}
		if desk.resource == "tickets" {
			view["subject"], view["closed"] = row.Values["subject"], row.Values["closed"]
		} else {
			view["total"] = row.Values["total"]
		}
		rows = append(rows, view)
	}
	desc, err := flint.DescribeAction(r, desk.resource, desk.action, refs)
	if err != nil {
		return nil, err
	}
	selection := url.Values{"page": {strconv.Itoa(page.Page)}, "filter": {params.Get("filter")}, "sort": {params.Get("sort")}}
	return map[string]any{
		"rows": rows, "action": desc, "page": page.Page, "hasNext": page.Total > page.Page*page.PageSize,
		"filter": params.Get("filter"), "descending": query.Sort.Direction == resource.Descending,
		"url": flint.PanelURL(r, desk.path), "refreshUrl": flint.PanelURL(r, desk.path+"/rows") + "?" + selection.Encode(),
	}, nil
}

func (desk actionDesk) refresh(r *web.Request) *web.Response {
	data, err := desk.load(r)
	switch {
	case errors.Is(err, access.ErrUnavailable):
		return web.Abort(http.StatusServiceUnavailable)
	case errors.Is(err, resource.ErrForbidden):
		return web.Abort(http.StatusForbidden)
	case err != nil:
		return web.Fail(err)
	default:
		return web.JSON(data)
	}
}
