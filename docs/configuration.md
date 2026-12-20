# Configuration

Configure the panel in the host's Go bootstrap. The host chooses how to
load environment variables. Passing a `flint.Config` value and a list of
modules to `flint.New` keeps the configuration local to each application.

## Start with the defaults

This site has a staff policy, a login route at `/staff/sign-in` and a
[Support page](first-panel.md).

```go
cfg := flint.Config{
    LoginURL:  "/staff/sign-in",
    Authorize: authorizeStaff,
}
panel := flint.New(cfg, flint.Shell(support())...)
```

The dashboard is at `/admin`. It uses the embedded React client. This set
of modules needs no Flint tables. Change the configuration **before**
calling `flint.New` and restart the host to apply changes.

## Choose a mount and a client

The URL and the embedded renderer are independent settings. Switch one
without changing the other.

### Change the panel base path from /admin to /office

Set `BasePath` once on the host's `flint.Config`. All panel routes,
menu links and breadcrumbs use that mount. For example, in the bootstrap
above, make these changes before calling `flint.New`.

```go
cfg.BasePath = "/office"
cfg.Client = flint.Vue
```

The second line is optional. Keep `flint.Get("/support", help)` in the
module and open `/office/support`. Repeating the prefix on the module
would mount it at `/office/office/support`. The site still signs people in at
`/staff/sign-in`. When using [independent authentication](admin-auth.md)
the login follows the mount at `/office/login` and the separate session
cookie is scoped to the panel.

| Field | Default | When to set it |
| --- | --- | --- |
| `BasePath` | `/admin` | Pick a local mount such as `/staff/desk`. Keep module routes relative to it. |
| `HomeURL` | `/` | Point the site link at another local absolute path. |
| `LoginURL` | `/login` for a host session | Use the actual site login route. Independent login supplies its own URL. |
| `Client` | `flint.React` | Select `flint.Vue` for the same server contracts. |
| `ClientFS` | Embedded assets | Supply an `fs.FS` rooted at your built client directory, including the manifest. |
| `Vite` | Disabled | Use the host's development server in the local environment. |
| `ViteEntries` | `app.ts` | Match custom HMR entry points when Vite is active. |

The [installation example](installation.md) reads `FLINT_CLIENT` and
`FLINT_BASE_PATH` explicitly in Go. If the application never reads these
variables, setting them alone does not change the mount or client.

<details lang="ru">
<summary>Как перенести админку с /admin на /office</summary>

До вызова `flint.New` задайте `cfg.BasePath = "/office"`. Оставьте маршруты модулей
относительными, например `/posts`. После перезапуска проверьте `/office/posts` и отсутствие
прежнего маршрута `/admin/posts`. Адрес входа на сайт указывается отдельно.

</details>

## Set trust boundaries

| Field | Behavior |
| --- | --- |
| `ResolvePrincipal` | Defaults to the Laravel session. Supply a trusted resolver for a different identity source. Independent login provides its own resolver. |
| `Authorize` | Checks the verified principal. Supply a staff policy unless your login or Access module provides admission. |
| `DiagnoseError` | Optional request-scoped text for selected failures. Verify the viewer before returning a safe message. Keep private error details in logs. |
| `FeatureScope` | Supplies the subject for non-global Laravel feature flags. Global flags work without a custom scope. |

Choose one admission policy. Setting both `Config.Authorize` and
`AccessConfig.Policies.Admission` fails at startup. Review the [Access
migration](access.md#move-an-existing-site-to-access) before adding role
management to an existing site.

### Identify the panel account

To let people edit their own details in either login mode, add
[profile fields](admin-auth.md#add-fields-to-the-current-users-profile).
The host supplies the fields, validation and storage. Both embedded clients
render the form on the standard profile page.

Flint uses the authenticated Laravel user's ID by default. To use another identity provider, set `Config.ResolvePrincipal` to a function that returns the stable account identity from trusted authentication state. Flint resolves the principal once before panel authorization. Policies and profile callbacks can read it with `flint.PrincipalFrom(ctx)`. With a custom resolver, use that principal for panel authorization, resource scope, permissions and profile display. Laravel continues to expose the host session through its own authentication API.

```go
func resolvePanelPrincipal(r *web.Request) (flint.Principal, bool, error) {
    account, found, err := staffSessions.Account(r)
    if err != nil || !found {
        return flint.Principal{}, false, err
    }
    return flint.Principal{Namespace: "staff", Subject: account.ID}, true, nil
}
```

Use a stable namespace of up to 128 bytes from `a-z`, `0-9`, `.`, `_` and `-`. Flint reserves `laravel` for the host adapter and `flint-admin` for its own accounts. The subject can use up to 4096 bytes and must contain a non-whitespace character. Account IDs are case-sensitive. The resolver returns `found=false` for a guest and an error for a provider failure. The panel still checks admission after resolving the principal. The default adapter preserves existing language and appearance preferences.

## Configure storage only where needed

| Field | Behavior |
| --- | --- |
| `TablePrefix` | Overrides `FLINT_TABLE_PREFIX` for Flint tables. The default is `flint_`. Set it before migrating. |
| `Journal` | Connects an application audit journal to opted-in features. Register its migrations once with Laravel. |
| `UploadProfiles` | Named [file settings](resource-forms.md) shared between resources. The host configures the Laravel disks. |

For example, set `FLINT_TABLE_PREFIX=office_` before migrating to name the
workspace table `office_workspace`. Flint appends the suffix directly.
Include the underscore if you want a separator. Use up to 43 characters.
Start with a lowercase ASCII letter and use only lowercase ASCII letters,
digits and underscores. Avoid spaces even inside quotes. Flint validates
the value returned by Laravel Go or the exact string in `Config.TablePrefix`.

At registration Flint checks the length of generated table and index
names, including names reserved for disabled modules. The prefix applies
only to Flint tables. The application's models and Laravel framework
tables keep their own names.

Changing a table prefix never renames existing tables. Laravel already
recorded which migrations ran, so plan an explicit data migration before
switching prefixes. Removing a module stops its routes and contributions.
Existing data stays in the database.

## Check the deployed application

Start the host with the same options as the serving process. After applying
migrations run the following from the host's module.

```sh
go run . flint:doctor --strict --json
```

Check the exit status and the reported connection and check ID. If the
application cannot boot, fix the configuration or [rebuild an incompatible
client](installation.md#match-a-custom-client-to-the-registered-resources)
before running the command.

The command returns exit code 1 and a JSON report with `ok: false` if a
required check fails. Read the failed check's `connection` and `id`.

| Check | What to verify |
| --- | --- |
| `database.connection` | The writer is reachable and can read the migration ledger and schema metadata. |
| `database.migrations` | Run the missing migrations on the indicated writer. |
| `database.schema` | Inspect the reported table, its required columns and the configured prefix. Restore the intended settings before retrying. |

The strict check reads the actual tables of enabled built-in storage modules
under the resolved panel prefix. It also checks journal and business import
storage on their own connections. With a configured journal, resource exports
and staff profile edits require journal tables on the application writer even
when record history uses a separate database. A host-authenticated dashboard with no
storage modules needs no database. Application tables and external packages
with their own storage still need their own deployment checks. For custom
module migrations, Flint checks their registration in the migration ledger.

Doctor never runs migrations or repairs tables. Without `--strict`, the
existing diagnostic mode treats pending panel migrations as warnings and
does not require physical schema verification for the panel.

### Server error diagnostics

Server failures include a request ID that matches the server log. To enable technical details, set `Config.DiagnoseError` to a function that checks a dedicated permission on the current `*web.Request` and returns a `flint.Diagnostic{Code, Reason}` from a display-safe mapping of `flint.Failure.Err`. An empty diagnostic or a policy error keeps details from the response. Configuration is optional and works in production with application debug disabled. Error pages use session flash to keep details out of browser history. Without session middleware, pages show the request ID and JSON responses still use the policy. Keep SQL, credentials, submitted values, error chains, and stack traces out of the diagnostic description.
