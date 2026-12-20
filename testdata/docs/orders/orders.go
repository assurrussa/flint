// Package orders shows how a host can present the same table to two audiences.
package orders

import (
	"context"
	"errors"
	"strconv"

	audit "github.com/assurrussa/laravel-go-audit"
	excel "github.com/assurrussa/laravel-go-excel"
	laravel "go.laravel.com"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type Order struct {
	ID, OrganizationID, Revision int64
	Customer, Item, Note         string
	Cost, Margin                 int64
}

type Membership struct {
	OrganizationID int64
	Role           string
}

const (
	managerOrders    = "orders"
	accountingOrders = "accounting-orders"
)

func (m Membership) resource() string {
	switch m.Role {
	case "manager":
		return managerOrders
	case "accountant":
		return accountingOrders
	}
	return ""
}

// Directory reads the current organization and role from trusted host storage.
// Return an empty membership and nil for a non-member. Return the source error
// when the lookup failed, even if the directory also returned a stale record.
type Directory func(context.Context, flint.Principal) (Membership, error)

func Panel(client flint.Client, lookup Directory) (*flint.Panel, *audit.Journal) {
	find := laravel.OnceFor(func(ctx context.Context, user flint.Principal) (Membership, error) {
		m, err := lookup(ctx, user)
		if err != nil {
			return Membership{}, errors.Join(flint.ErrAccessUnavailable, err)
		}
		if m.OrganizationID <= 0 || m.resource() == "" {
			return Membership{}, flint.ErrAccessDenied
		}
		return m, nil
	})
	admit := func(ctx context.Context, user flint.Principal) error {
		_, err := find(ctx, user)
		return err
	}
	current := func(ctx context.Context) Membership {
		user, ok := flint.PrincipalFrom(ctx)
		if !ok {
			return Membership{}
		}
		m, _ := find(ctx, user) // A failed lookup always returns the empty membership.
		return m
	}
	journal := orderJournal(current)
	cfg := flint.Config{Client: client, BasePath: "/office", Authorize: admit, Journal: journal}
	return flint.New(cfg, flint.Dashboard(), flint.Sidebar(), flint.CRUD(
		orders(managerOrders, "Orders", current),
		orders(accountingOrders, "Accounting", current),
	)), journal
}

func orders(key, title string, current func(context.Context) Membership) flint.Registration {
	columns := []flint.Field{
		fields.Text("customer", "Customer"),
		fields.Text("item", "Item"),
		fields.Text("note", "Note", fields.Editable(), fields.HideOnIndex()),
	}
	download := []string{"customer", "item"}
	if key == accountingOrders {
		columns = append(columns,
			fields.Integer("cost", "Cost", fields.Editable()),
			fields.Integer("margin", "Margin"),
		)
		download = append(download, "cost", "margin")
	}
	allow := func(ctx context.Context, op resource.Operation, row *Order) error {
		m := current(ctx)
		if m.resource() != key || (row != nil && row.OrganizationID != m.OrganizationID) {
			return resource.ErrForbidden
		}
		if op == resource.List || op == resource.Export || (op == resource.Update && row != nil) {
			return nil
		}
		return resource.ErrForbidden
	}
	return flint.Model(flint.Resource[Order]{
		Key: key, Title: title, Fields: columns,
		Concurrency:  flint.Concurrency{RevisionColumn: "revision"},
		Presentation: resource.Presentation{LazyDetail: true},
	}, flint.ModelOptions[Order]{
		Scope: func(ctx context.Context, q *model.Builder[Order]) *model.Builder[Order] {
			m := current(ctx)
			if m.resource() != key {
				return q.WhereRaw("1 = 0")
			}
			return q.WhereEq("organization_id", m.OrganizationID)
		},
		Authorize: allow,
		History: flint.History[Order]().Fields(append(download, "note")...).
			AuthorizeView(func(ctx context.Context, row Order) error {
				return allow(ctx, resource.List, &row)
			}).Scope(func(_ context.Context, row Order) (string, error) {
			return scope(row.OrganizationID), nil
		}),
		Export: flint.Export[Order]().Fields(download...).Formats(excel.CSV, excel.XLSX).
			Authorize(func(ctx context.Context) error {
				return allow(ctx, resource.Export, nil)
			}),
	})
}

func scope(id int64) string { return "organization/" + strconv.FormatInt(id, 10) }

// A direct journal read also checks the original scope and current order.
func orderJournal(current func(context.Context) Membership) *audit.Journal {
	type subject struct{ org, id int64 }
	visible := laravel.OnceFor(func(ctx context.Context, s subject) (bool, error) {
		return model.Query[Order]().WhereEq("organization_id", s.org).WhereEq("id", s.id).Exists(ctx)
	})
	return audit.New(audit.Config{Authorize: func(ctx context.Context, event audit.Entry) error {
		m := current(ctx)
		id, err := strconv.ParseInt(event.RecordID, 10, 64)
		if err != nil || m.resource() == "" || event.Resource != m.resource() || event.Scope != scope(m.OrganizationID) {
			return audit.ErrForbidden
		}
		ok, err := visible(ctx, subject{m.OrganizationID, id})
		if err != nil {
			return err
		}
		if !ok {
			return audit.ErrForbidden
		}
		return nil
	}})
}
