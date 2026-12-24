// Package orders shows how one resource adapts its fields by role and record state.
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
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/operations"
)

type Order struct {
	ID, OrganizationID, Revision int64
	Customer, Item, Note         string
	Cost, Margin                 int64
	Settled                      bool
}

type Membership struct {
	OrganizationID int64
	Role           string
}

func (m Membership) valid() bool {
	return m.OrganizationID > 0 && (m.Role == "manager" || m.Role == "accountant")
}

// Directory reads the current organization and role from trusted host storage.
// Return an empty membership and nil for a non-member. Return the source error
// when the lookup failed, even if the directory also returned a stale record.
type Directory func(context.Context, flint.Principal) (Membership, error)

func Panel(client flint.Client, lookup Directory) (*flint.Panel, *audit.Journal) {
	find := laravel.OnceFor(func(ctx context.Context, user flint.Principal) (Membership, error) {
		m, err := lookup(ctx, user)
		if err != nil {
			return Membership{}, errors.Join(access.ErrUnavailable, err)
		}
		if !m.valid() {
			return Membership{}, access.ErrDenied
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
	return flint.New(cfg, flint.Dashboard(), flint.Sidebar(), flint.CRUD(orders(current))), journal
}

func orders(current func(context.Context) Membership) flint.Registration {
	allow := func(ctx context.Context, op resource.Operation, row *Order) error {
		m := current(ctx)
		if !m.valid() || (row != nil && row.OrganizationID != m.OrganizationID) {
			return resource.ErrForbidden
		}
		if op == resource.List || op == resource.Export || (op == resource.Update && row != nil) {
			return nil
		}
		return resource.ErrForbidden
	}
	return flint.Model(flint.Resource[Order]{
		Key: "orders", Title: "Orders",
		Fields: []flint.Field{
			fields.Text("customer", "Customer", fields.Sortable(), fields.Searchable()),
			fields.Text("item", "Item"),
			fields.Text("note", "Note", fields.Editable(), fields.HideOnIndex()),
			fields.Integer("cost", "Cost", fields.Editable(), fields.Sortable()),
			fields.Integer("margin", "Margin"),
			fields.Boolean("settled", "Settled"),
		},
		Concurrency:  flint.Concurrency{RevisionColumn: "revision"},
		Presentation: resource.Presentation{LazyDetail: true},

		Scope: func(ctx context.Context, q *model.Builder[Order]) *model.Builder[Order] {
			m := current(ctx)
			if !m.valid() {
				return q.WhereRaw("1 = 0")
			}
			return q.WhereEq("organization_id", m.OrganizationID)
		},
		Authorize: allow,
		AuthorizeFields: func(ctx context.Context) (resource.FieldPolicy, error) {
			switch current(ctx).Role {
			case "accountant":
				return resource.AllFields(), nil
			case "manager":
				return resource.AllFields().Hide("cost", "margin"), nil
			default:
				return resource.NoFields(), resource.ErrForbidden
			}
		},
		AuthorizeRecordFields: func(_ context.Context, row Order) (resource.FieldPolicy, error) {
			if row.Settled {
				return resource.AllFields().ReadOnly("cost"), nil
			}
			return resource.AllFields(), nil
		},
		History: history.For[Order]().Fields("customer", "item", "note", "cost", "margin").
			AuthorizeView(func(ctx context.Context, row Order) error {
				return allow(ctx, resource.List, &row)
			}).Scope(func(_ context.Context, row Order) (string, error) {
			return scope(row.OrganizationID), nil
		}),
		Export: operations.Export[Order]().Fields("customer", "item", "cost", "margin").Formats(excel.CSV, excel.XLSX).
			Authorize(func(ctx context.Context) error {
				return allow(ctx, resource.Export, nil)
			})},
	)
}

func scope(id int64) string { return "organization/" + strconv.FormatInt(id, 10) }

// A direct journal read checks the original scope and current order ownership.
func orderJournal(current func(context.Context) Membership) *audit.Journal {
	type subject struct{ org, id int64 }
	visible := laravel.OnceFor(func(ctx context.Context, s subject) (bool, error) {
		return model.Query[Order]().WhereEq("organization_id", s.org).WhereEq("id", s.id).Exists(ctx)
	})
	return audit.New(audit.Config{Authorize: func(ctx context.Context, event audit.Entry) error {
		m := current(ctx)
		id, err := strconv.ParseInt(event.RecordID, 10, 64)
		if err != nil || !m.valid() || event.Resource != "orders" || event.Scope != scope(m.OrganizationID) {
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
