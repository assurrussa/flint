package access

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/datagrid"
	gridlaravel "github.com/assurrussa/flint/datagrid/laravel"
	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

const (
	adminGroupID       = "flint.access.group"
	AdministratorsID   = "flint.access.administrators"
	AdministratorsPath = "/access/administrators"
	AdministratorsPage = "Flint/Access/Administrators"
	// AdministratorGridPage is a distinct page contract advertised by current SDKs.
	AdministratorGridPage   = "Flint/Access/AdministratorGrid"
	DirectoryPageSize       = 25
	directoryMaximumPage    = 100_000
	directorySearchFilter   = "search"
	directoryTrashFilter    = "deleted"
	directoryTrashActive    = "true"
	administratorRecordPath = AdministratorsPath + "/{administrator}"
)

// WithAdministrators adds a directory to the Access module.
func WithAdministrators() panelweb.Module {
	module := New()
	module.Pages = append(module.Pages, AdministratorsPage)
	module.Routes = append(module.Routes, panelweb.Route{
		Method: http.MethodGet, ReadOnlyView: true, Path: AdministratorsPath, Page: AdministratorsPage,
		Destination: AdministratorsID, Handler: readLegacyAdministrators,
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

// EnableAdministratorGrid selects the additive page contract for a client
// that advertises it. Existing SDKs receive the original page and complete list.
func EnableAdministratorGrid(module *panelweb.Module) {
	for i, route := range module.Routes {
		if route.Method != http.MethodGet || route.Page != AdministratorsPage || route.Destination != AdministratorsID {
			continue
		}
		module.Routes[i].Page = AdministratorGridPage
		module.Routes[i].Handler = readAdministrators
		for page, name := range module.Pages {
			if name == AdministratorsPage {
				module.Pages[page] = AdministratorGridPage
				module.Routes = append(module.Routes,
					panelweb.Route{
						Method: http.MethodDelete, Path: administratorRecordPath,
						Destination: AdministratorsID, Handler: trashAdministrator,
					},
					panelweb.Route{
						Method: http.MethodPatch, Path: administratorRecordPath + "/restore",
						Destination: AdministratorsID, Handler: restoreAdministrator,
					},
				)
				return
			}
		}
	}
}

func readLegacyAdministrators(r *web.Request) *web.Response {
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

// DirectoryAccount exposes only fields required by the local administrators page.
type DirectoryAccount struct {
	ID              int64  `json:"id,string"`
	Email           string `json:"email"`
	DisplayName     string `json:"displayName"`
	SecurityVersion int64  `json:"-"`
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

func directoryField(key, en, ru string) resource.Field {
	return resource.Field{Key: key, Label: en, Labels: map[string]string{"ru": ru}, Kind: resource.Text, Read: true}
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
		PageLocalAdministratorAccounts(
			ctx context.Context, search string, trashed bool, page pagination.Page,
		) (*pagination.Paginator[DirectoryAccount], error)
	})
	if !ok {
		return web.Abort(http.StatusServiceUnavailable)
	}
	ctx := r.Context()
	principal, authenticated := panel.PrincipalFrom(ctx)
	lifecycle, supported := ops.(administratorLifecycle)
	canManageTrash := authenticated && supported && lifecycle.AdministratorTrashEnabled() &&
		principal.Namespace == panel.AdminNamespace && slices.Contains(access.Superusers, principal) && accesscheck.AllowsMutation(ctx)
	page, search, trashed, err := directoryQuery(r.URL.RawQuery)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	if trashed && !canManageTrash {
		return accessResponseError(r, rbac.ErrDenied)
	}
	fields := []resource.Field{
		directoryField("id", "ID", "ID"),
		directoryField("identity", "Identity", "Идентификатор"),
		directoryField("email", "Email", "Почта"),
		directoryField("displayName", "Display name", "Имя"),
		directoryField("membership", "Access", "Доступ"),
		directoryField("roles", "Roles", "Роли"),
	}
	filters := map[string]string{}
	if search != "" {
		filters[directorySearchFilter] = search
	}
	view := panelweb.ResourcePage{
		Descriptor: resource.Descriptor{
			Key: AdministratorsID, Title: "Administrators", Titles: map[string]string{"ru": "Администраторы"},
			Fields: fields, SoftDelete: canManageTrash, Versioned: canManageTrash, Filters: []resource.Filter{{
				Key: directorySearchFilter, Label: "Email or name", Labels: map[string]string{"ru": "Почта или имя"}, Kind: resource.Text,
			}},
		},
		URL: panelweb.URL(panelweb.BasePath(r.Context()), AdministratorsPath),
	}
	if canManageTrash {
		view.Filters = append(view.Filters, resource.Filter{
			Key: directoryTrashFilter, Label: "Deleted", Labels: map[string]string{"ru": "Удалённые"}, Kind: resource.Toggle,
		})
	}
	if trashed {
		filters[directoryTrashFilter] = directoryTrashActive
	}
	pageURL := panelweb.ListPageURL(view.URL, resource.Query{Filters: filters}, 0)
	requestedPage := pagination.Page{Number: page, Size: DirectoryPageSize, URL: pageURL}
	accounts, err := directory.PageLocalAdministratorAccounts(r.Context(), search, trashed, requestedPage)
	if err != nil {
		return web.Fail(err)
	}
	projected := ProjectDirectory(accounts.Items(), access)
	rows := directoryTableRows(projected, panelweb.NoticeLocale(r) == "ru")
	if canManageTrash {
		for i, account := range projected {
			if account.Owner {
				continue
			}
			recordURL := view.URL + "/" + rows[i].ID
			if trashed {
				rows[i].RestoreURL = panelweb.MutationURL(ctx, recordURL+"/restore")
			} else {
				rows[i].DeleteURL = panelweb.MutationURL(ctx, recordURL)
			}
			rows[i].Revision = strconv.FormatInt(account.SecurityVersion, 10)
		}
	}
	props := panelweb.ResourceListProps(view,
		datagrid.Page[panelweb.ResourceListRow]{
			Rows: rows, Page: accounts.CurrentPage(), PageSize: accounts.PerPage(), Total: accounts.Total(),
		}, filters,
	)
	if accounts.LastPage() > directoryMaximumPage {
		// Cap navigation, without changing the advertised record count.
		accounts = pagination.New(accounts.Items(), directoryMaximumPage*DirectoryPageSize, requestedPage)
	}
	if issuer, ok := ops.(interface {
		AdministratorInvitationLink(r *web.Request) (string, bool)
	}); ok && !trashed {
		if link, show := issuer.AdministratorInvitationLink(r); show {
			action := panelweb.ListTitleAction{
				URL: link, Label: "Invite administrator", Labels: map[string]string{"ru": "Пригласить администратора"},
			}
			if link == "" {
				action.Label = "Administrator invitations are disabled. Enable invitations and configure an authentication mail sender."
				action.Labels["ru"] = "Приглашения отключены. Включите приглашения и настройте отправку почты."
			}
			props["titleAction"] = action
		}
	}
	navigation := gridlaravel.CountedNavigation(accounts)
	props["gridPager"] = panelweb.ResourcePager(navigation, datagrid.PreviousNext)
	// The rows contain server-localized labels. Keep the bounded page and
	// pagination metadata together when Inertia reloads just the locale.
	for _, key := range []string{"rows", "page", "pageSize", "total", "filters", "gridPager"} {
		props[key] = inertia.Always(props[key])
	}
	return inertia.Render(AdministratorGridPage, props)
}

func directoryQuery(raw string) (int, string, bool, error) {
	query, err := url.ParseQuery(raw)
	if err != nil {
		return 0, "", false, resource.ErrInvalidQuery
	}
	for key := range query {
		if strings.HasPrefix(key, "filter.") && key != "filter."+directorySearchFilter && key != "filter."+directoryTrashFilter {
			return 0, "", false, resource.ErrInvalidQuery
		}
	}
	page := 1
	if pages, exists := query["page"]; exists {
		if len(pages) != 1 {
			return 0, "", false, resource.ErrInvalidQuery
		}
		page, err = strconv.Atoi(pages[0])
		if err != nil || page < 1 || page > directoryMaximumPage {
			return 0, "", false, resource.ErrInvalidQuery
		}
	}
	search := strings.TrimSpace(query.Get("filter." + directorySearchFilter))
	if len(search) > 254 || len(query["filter."+directorySearchFilter]) > 1 {
		return 0, "", false, resource.ErrInvalidQuery
	}
	trashed := false
	if flags, present := query["filter."+directoryTrashFilter]; present {
		if len(flags) != 1 || flags[0] != "" && flags[0] != directoryTrashActive && flags[0] != "false" {
			return 0, "", false, resource.ErrInvalidQuery
		}
		trashed = flags[0] == directoryTrashActive
	}
	return page, search, trashed, nil
}

func directoryTableRows(projected []DirectoryRow, russian bool) []panelweb.ResourceListRow {
	owner, member, unassigned := "Owner", "RBAC member", "No RBAC membership"
	global, noRoles := "Entire panel", "No role assignments."
	if russian {
		owner, member, unassigned, global, noRoles = "Владелец", "Участник RBAC", "Нет доступа RBAC", "Вся панель", "Роли не назначены."
	}
	out := make([]panelweb.ResourceListRow, 0, len(projected))
	for _, account := range projected {
		membership := unassigned
		switch {
		case account.Owner:
			membership = owner
		case account.Member:
			membership = member
		}
		roles := make([]string, 0, len(account.Roles))
		for _, role := range account.Roles {
			scope := global
			if role.Scope.Kind != "" {
				scope = role.Scope.Kind + "/" + role.Scope.ID
			}
			name := role.Name
			if name == "" {
				name = role.ID
			}
			roles = append(roles, name+" · "+scope)
		}
		roleText := noRoles
		if len(roles) > 0 {
			roleText = strings.Join(roles, "; ")
		}
		id := strconv.FormatInt(account.ID, 10)
		out = append(out, panelweb.ResourceListRow{ID: id, Values: map[string]any{
			"id": id, "identity": panel.AdminNamespace + "/" + id, "email": account.Email,
			"displayName": account.DisplayName, "membership": membership, "roles": roleText,
		}})
	}
	return out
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
