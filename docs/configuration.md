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
before running the command. See [deployment checks](installation.md#check-deployment-readiness)
for the tables covered by strict mode.
