package access

import (
	"context"
	"net/http"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
)

const (
	adminGroupID       = "flint.access.group"
	AdministratorsID   = "flint.access.administrators"
	AdministratorsPath = "/access/administrators"
	AdministratorsPage = "Flint/Access/Administrators"
)

// WithAdministrators adds a read-only directory to the Access module.
func WithAdministrators() panelweb.Module {
	module := New()
	module.Pages = append(module.Pages, AdministratorsPage)
	module.Routes = append(module.Routes, panelweb.Route{
		Method: http.MethodGet, ReadOnlyView: true, Path: AdministratorsPath, Page: AdministratorsPage,
		Destination: AdministratorsID, Handler: readAdministrators,
	})
	roleDestination := &module.Navigation[0]
	roleDestination.Title, roleDestination.Titles = "Roles", map[string]string{"ru": "Роли"}
	parent, authorize := roleDestination.Parent, roleDestination.Authorize
	roleDestination.Parent, roleDestination.Order = adminGroupID, 952
	module.Navigation = append(module.Navigation,
		panelweb.Navigation{
			ID: adminGroupID, Title: "Access", Titles: map[string]string{"ru": "Доступ"},
			Parent: parent, Order: 950, Group: true,
		},
		panelweb.Navigation{
			ID: AdministratorsID, Title: "Administrators", Titles: map[string]string{"ru": "Администраторы"},
			Path: AdministratorsPath, Parent: adminGroupID, Order: 951, Authorize: authorize,
		},
	)
	return module
}

// DirectoryAccount exposes only fields required by the local administrators page.
type DirectoryAccount struct {
	ID          int64  `json:"id,string"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
}

type directoryRole struct {
	ID    string        `json:"id"`
	Name  string        `json:"name"`
	Scope rbac.ScopeRef `json:"scope"`
}

// DirectoryRow is a local account with role assignments from the access catalogue.
type DirectoryRow struct {
	DirectoryAccount
	Member bool            `json:"member"`
	Owner  bool            `json:"owner"`
	Roles  []directoryRole `json:"roles"`
}

func readAdministrators(r *web.Request) *web.Response {
	ops := requestOperations(r.Context())
	if ops == nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	access, err := ops.ReadAccess(r.Context())
	if err != nil {
		return accessResponseError(r, err)
	}
	directory, ok := ops.(interface {
		ListLocalAdministratorAccounts(ctx context.Context) ([]DirectoryAccount, error)
	})
	if !ok {
		return web.Abort(http.StatusServiceUnavailable)
	}
	accounts, err := directory.ListLocalAdministratorAccounts(r.Context())
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render(AdministratorsPage, inertia.Props{"administrators": ProjectDirectory(accounts, access)})
}

// ProjectDirectory matches role assignments by the exact local administrator identity.
func ProjectDirectory(accounts []DirectoryAccount, access rbac.Snapshot) []DirectoryRow {
	members := make(map[panel.Principal]bool, len(access.Members))
	owners := make(map[panel.Principal]bool, len(access.Superusers))
	names := make(map[string]string, len(access.Roles))
	roles := make(map[panel.Principal][]directoryRole)
	for _, member := range access.Members {
		members[member] = true
	}
	for _, owner := range access.Superusers {
		owners[owner] = true
	}
	for _, role := range access.Roles {
		names[role.ID] = role.Name
	}
	for _, assignment := range access.Assignments {
		if assignment.Principal.Namespace == panel.AdminNamespace {
			roles[assignment.Principal] = append(roles[assignment.Principal], directoryRole{
				ID: assignment.RoleID, Name: names[assignment.RoleID], Scope: assignment.Scope,
			})
		}
	}
	rows := make([]DirectoryRow, 0, len(accounts))
	for _, account := range accounts {
		identity := panel.Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(account.ID, 10)}
		rows = append(rows, DirectoryRow{
			DirectoryAccount: account, Member: members[identity], Owner: owners[identity], Roles: roles[identity],
		})
	}
	return rows
}
