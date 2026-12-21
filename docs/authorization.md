# Authorization

Start with one question. Which signed-in people may open the panel? For
a Laravel site with an existing staff directory, a function on
`flint.Config` can answer it. Add the [Access module](access.md) when
administrators need to manage roles and grants in the panel.

## Admit employees from the host

Laravel authenticates the session. Flint resolves a `Principal`, a stable
namespace and subject. The host then checks admission. Keep the namespace
with the subject, since `laravel/42` and `flint-admin/42` are separate identities.

The [first-login application](../testdata/first-login/host/main.go) stores
verified users in `users` and has two application columns, `is_staff` and
`can_manage_access`. It uses the writer to verify eligibility. Adapt the
query to your own IDs and directory. Add `IsStaff bool` and `CanManageAccess bool` to `models.User` with the corresponding columns. Mark both fields `json:"-"` to exclude them from serialized users. This file imports `context`, `strconv`,
`app/models`, `go.laravel.com/model`, `go.laravel.com/db`, `github.com/assurrussa/flint` and its `resource` package.

<!-- source: testdata/first-login/host/main.go | func authorizeStaff | func eligible -->
```go
func authorizeStaff(ctx context.Context, p flint.Principal) error {
    ok, err := eligible(ctx, p, false)
    if err != nil {
        return err
    }
    if !ok {
        return resource.ErrForbidden
    }
    return nil
}

func eligible(ctx context.Context, p flint.Principal, manager bool) (bool, error) {
    id, err := strconv.ParseInt(p.Subject, 10, 64)
    if p.Namespace != "laravel" || err != nil || id <= 0 || strconv.FormatInt(id, 10) != p.Subject {
        return false, nil
    }
    users := model.Query[models.User]().On(db.From(ctx).Writer()).WhereEq("id", id).
        WhereNotNull("email_verified_at").WhereEq("is_staff", true)
    if manager {
        users = users.WhereEq("can_manage_access", true)
    }
    return users.Exists(ctx)
}
```

Pass the function as `Config.Authorize`. A guest goes to the host login.
A customer receives 403 and a staff member can open the dashboard.
Propagate a directory error so the application can report an outage.

## Authorize a section

A sales report might be visible to managers alone. Attach
`.Policy(viewSales)` to a [route group](routing.md#check-the-entire-group).
The callback receives a `*web.Request`. Read the authenticated principal
with `flint.PrincipalFrom(r)`. Flint evaluates the policy for direct access
and for links to the page. A single employee lookup can serve several checks
in one request with [Laravel OnceFor](access.md#share-one-employee-lookup-per-http-request).

## Let administrators assign roles

Suppose a manager needs to give an employee read-only access to posts.
Keep the site's login. Add `flint.Access` to the modules alongside the
[posts module](../examples/starter/bootstrap/posts.go). In this example
`cfg` already points to the site's login and `posts` is the host's module.

```go
access := flint.Access(flint.AccessConfig{
    Policies:              &flint.AccessPolicies{Admission: admitStaff},
    VerifyBootstrapTarget: verifyManager,
})
panel := flint.New(cfg, flint.Shell(posts, access)...)
```

[Move the staff gate](access.md#move-an-existing-site-to-access) from
`cfg.Authorize` to `admitStaff`. Use `verifyManager` to check the first
manager against your directory. Migrate and grant that account
`access.manage` with `flint:admin:access:bootstrap`. With independent
login the first Flint owner can already manage the catalog after migration.

A permission names a capability. A role groups permissions. An assignment
connects a principal to that role globally or within a scope. The posts
module gives each operation its own key.

| Operation | Permission | Suggested author | Suggested reader |
| --- | --- | --- | --- |
| Open the list | `posts.view` | Yes | Yes |
| Open the creation form and submit it | `posts.create` | Yes | No |
| Edit an active post | `posts.update` | Yes | No |
| Move a post to the trash | `posts.delete` | Yes | No |
| Restore it | `posts.restore` | Yes | No |

1. Register the routes with `.Can(...)`. After installing `flint.Access`,
   open **Access → Roles** as a manager. Create a reader role with
   `posts.view` as its only permission.
2. Find the employee under **Members**. In **Assignments**, grant the
   reader role globally. Route-level `Can` checks a global grant.
3. Sign in as the reader. Open the list and try a direct request to the
   creation form. Expect the list to load and the creation form to return 403.
4. Assign the author role and retry. Revoke it and repeat the direct check.

For tenant-specific actions use the [scoped APIs](access.md#bind-permissions-to-operations)
and trusted tenant identifiers. Check [role preview](access.md#optional-role-preview)
for inspecting safe read-only pages without impersonating a user.

## Scope the actual data

Visibility and permission answer different questions. An author can have
`posts.update` and still be unable to edit another author's post. The
example limits the list by author and looks up the target under the same
author again during the write. The application chooses the tenant and user
from trusted server state.

| Boundary | Enforce it here |
| --- | --- |
| Entering the panel | `Config.Authorize` or Access admission |
| Discovering and opening a page | Route `Policy` or `Can` |
| Offering an action | Server check such as `flint.Can(r, "posts.update")` |
| Applying an edit | Host handler and scoped use case, or resource scope and operation policy |
| Preventing a stale write | Compare the expected revision with the locked record |

Check unauthorized IDs, a revoked grant, a stale edit and a second tenant.
Hiding the action in React or Vue alone cannot protect the endpoint.
See [requests and validation](requests.md) for the write path.
