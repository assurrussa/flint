package access

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/pagination"

	"github.com/assurrussa/flint/internal/panelstore"
)

func listLocalAdministratorAccounts(ctx context.Context) ([]DirectoryAccount, error) {
	return localAdministratorQuery(ctx).WhereNull("deleted_at").OrderBy("id").Get[DirectoryAccount](ctx)
}

func localAdministratorQuery(ctx context.Context) *db.Query {
	return db.Table(panelstore.Table(ctx, panelstore.AdminAccounts)).On(db.From(ctx).Writer()).
		Select("id", "email", "display_name")
}

func pageLocalAdministratorAccounts(
	ctx context.Context, search string, trashed bool, page pagination.Page,
) (*pagination.Paginator[DirectoryAccount], error) {
	query := localAdministratorQuery(ctx).Reselect("id", "email", "display_name", "security_version")
	if trashed {
		query = query.WhereNotNull("deleted_at")
	} else {
		query = query.WhereNull("deleted_at")
	}
	if search != "" {
		// A person searches for an email/name substring, not a LIKE pattern.
		pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(search) + "%"
		query = query.WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereRaw("lower(email) like lower(?) escape '!'", pattern).
				OrWhereRaw("lower(display_name) like lower(?) escape '!'", pattern)
		})
	}
	return query.OrderBy("id").Paginate[DirectoryAccount](ctx, page)
}
