// Package guides holds compilable Go snippets referenced by English and Russian documentation.
package guides

import (
	"context"
	"io/fs"

	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/adminauth"
)

// Seller is the parent relation model used by [Product].
type Seller struct {
	ID   int64
	Name string
}

// Product is the tenant-scoped catalog model used in the Russian resources guide.
type Product struct {
	ID       int64
	TenantID int64
	SKU      string
	Name     string
	SellerID int64
	Seller   *Seller `model:"belongs_to,foreign_key=seller_id"`
	Status   string
	Revision int64
}

// Order is the organization-scoped model used in the Russian field-policy guide.
type Order struct {
	ID             int64
	OrganizationID int64
	Customer       string
	Note           string
	Cost           int64
	Margin         int64
	Settled        bool
	Revision       int64
}

// StorePrice is the versioned scalar model used in the batch-edit guide.
type StorePrice struct {
	ID      int64
	SKU     string
	Price   int64
	Active  bool
	Version int64
}

// StorePricePolicy supplies the host query scope and authorization callback for [StorePriceBatchEdit].
type StorePricePolicy struct {
	Visible   func(context.Context, *model.Builder[StorePrice]) *model.Builder[StorePrice]
	Authorize func(context.Context, resource.Operation, *StorePrice) error
}

// ProductResource declares the tenant-scoped product resource from the Russian resources guide.
func ProductResource() flint.Registration {
	return flint.Model(flint.Resource[Product]{
		Key:   "products",
		Title: "Товары",
		Fields: []flint.Field{
			fields.Text("sku", "Артикул", fields.Sortable(), fields.Searchable(), fields.Editable(), fields.Required()),
			fields.Text("name", "Название", fields.Sortable(), fields.Searchable(), fields.Editable(), fields.Required()),
			fields.Text("seller.name", "Продавец"),
			fields.Select("status", "Статус", []resource.Choice{
				{Value: "draft", Label: "Черновик"},
				{Value: "active", Label: "Активен"},
			}, fields.Editable()),
		},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Scope: func(ctx context.Context, q *model.Builder[Product]) *model.Builder[Product] {
			return q.WhereEq("tenant_id", currentTenantID(ctx))
		},
		Authorize: func(ctx context.Context, op resource.Operation, row *Product) error {
			if !canManageProducts(ctx, op, row) {
				return resource.ErrForbidden
			}
			return nil
		},
	})
}

// OrderFieldsResource declares the role-aware order resource from the Russian field-policy guide.
func OrderFieldsResource() flint.Registration {
	return flint.Model(flint.Resource[Order]{
		Key:   "orders",
		Title: "Заказы",
		Fields: []flint.Field{
			fields.Text("customer", "Клиент", fields.Sortable(), fields.Searchable()),
			fields.Text("note", "Комментарий", fields.Editable(), fields.HideOnIndex()),
			fields.Integer("cost", "Себестоимость", fields.Editable(), fields.Sortable()),
			fields.Integer("margin", "Маржа"),
			fields.Boolean("settled", "Закрыт"),
		},
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Scope:       scopeByOrganization,
		Authorize:   allowOrderOperation,
		AuthorizeFields: func(ctx context.Context) (resource.FieldPolicy, error) {
			switch currentRole(ctx) {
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
	})
}

// StorePriceBatchEdit declares the batch-editable store price resource from the batch-edit guide.
func StorePriceBatchEdit(policy StorePricePolicy) flint.Registration {
	return flint.Model(flint.Resource[StorePrice]{
		Key:         "store-prices",
		Title:       "Store prices",
		Concurrency: flint.Concurrency{RevisionColumn: "version"},
		Fields: []flint.Field{
			fields.Integer("id", "ID", fields.Sortable()),
			fields.Text("sku", "SKU"),
			fields.Integer("price", "Price", fields.Currency("RUB"), fields.Editable(), fields.Required()),
			fields.Boolean("active", "Active", fields.Editable()),
		},
		BatchEdit:      []string{"price", "active"},
		Scope:          policy.Visible,
		Authorize:      policy.Authorize,
		AuthorizeEdit:  canEditPrice,
		ValidateUpdate: validatePrice,
	})
}

// AccessPanel constructs the panel snippet from the Russian access guide.
func AccessPanel(cfg flint.Config) *flint.Panel {
	return flint.New(cfg, flint.Shell(
		adminauth.Module(),
		access.Module(access.Config{Administrators: true}),
		flint.RolePreview(),
	)...)
}

// IndependentAuthPanel constructs the panel snippet from the Russian independent-auth guide.
func IndependentAuthPanel(clientFS fs.FS) *flint.Panel {
	return flint.New(flint.Config{
		Client:   flint.React,
		ClientFS: clientFS,
		BasePath: "/admin",
	}, flint.Shell(
		adminauth.Module(adminauth.Config{
			Security: adminauth.SecurityConfig{
				MFA: adminauth.MFARequired,
			},
		}),
		access.Module(access.Config{Administrators: true}),
	)...)
}

// WorkspacePanel constructs the panel snippet from the Russian advanced DataGrid guide.
func WorkspacePanel(cfg flint.Config, modules ...flint.Module) *flint.Panel {
	all := append([]flint.Module{
		flint.Workspace(flint.WorkspaceOptions{
			DashboardWidths: true,
			Grids:           map[string]string{"sales-report": "reports.sales"},
		}),
	}, modules...)
	return flint.New(cfg, flint.Shell(all...)...)
}

// HostPanel constructs the panel snippet from the Russian host-application guide.
func HostPanel(clientFS fs.FS, admit func(context.Context, flint.Principal) error, modules ...flint.Module) *flint.Panel {
	return flint.New(flint.Config{
		Client:    flint.React,
		ClientFS:  clientFS,
		BasePath:  "/office",
		LoginURL:  "/staff/sign-in",
		Authorize: admit,
	}, flint.Shell(modules...)...)
}

func currentTenantID(ctx context.Context) int64 {
	principal, ok := flint.PrincipalFrom(ctx)
	if !ok || principal.Subject == "" {
		return 0
	}
	return 1
}

func canManageProducts(ctx context.Context, op resource.Operation, row *Product) bool {
	tenantID := currentTenantID(ctx)
	if tenantID == 0 {
		return false
	}
	if row != nil && row.TenantID != tenantID {
		return false
	}
	switch op {
	case resource.List, resource.Create, resource.Update:
		return true
	case resource.Delete, resource.Restore, resource.ForceDelete, resource.Export, resource.Import:
		return false
	default:
		return false
	}
}

func currentRole(ctx context.Context) string {
	principal, ok := flint.PrincipalFrom(ctx)
	if !ok {
		return ""
	}
	return principal.Subject
}

func scopeByOrganization(ctx context.Context, q *model.Builder[Order]) *model.Builder[Order] {
	if currentRole(ctx) == "" {
		return q.WhereRaw("1 = 0")
	}
	return q.WhereEq("organization_id", int64(1))
}

func allowOrderOperation(ctx context.Context, op resource.Operation, row *Order) error {
	role := currentRole(ctx)
	if role != "manager" && role != "accountant" {
		return resource.ErrForbidden
	}
	if row != nil && row.OrganizationID != 1 {
		return resource.ErrForbidden
	}
	switch op {
	case resource.List, resource.Update:
		return nil
	case resource.Create, resource.Delete, resource.Restore, resource.ForceDelete, resource.Export, resource.Import:
		return resource.ErrForbidden
	default:
		return resource.ErrForbidden
	}
}

func canEditPrice(ctx context.Context, _ StorePrice) error {
	if _, ok := flint.PrincipalFrom(ctx); !ok {
		return resource.ErrForbidden
	}
	return nil
}

func validatePrice(_ context.Context, row StorePrice) (validation.Errors, error) {
	var invalid validation.Errors
	if row.Price < 0 {
		invalid.Add("price", "Price must be non-negative.")
	}
	return invalid, nil
}
