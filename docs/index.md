# Flint documentation

Flint adds an admin panel to a Laravel Go application. Mount it under
`/admin` or your own prefix. Keep your login, models and request handlers.
The embedded React and Vue clients can render the same pages from Go.

| What are you building? | Start here |
| --- | --- |
| A back office for an existing site | [Mount a panel with your staff policy](host-application.md) |
| A new app without a login form | [Create the first administrator](installation.md#new-project-without-a-site-login) |
| A screen backed by your own commands | [List, edit, trash and restore posts](standalone-forms.md) |
| A standard editor for a Laravel Go model | [Declare a product resource](resources.md) |
| A custom layout or interactive page | [Extend the React or Vue client](custom-pages.md) |

## Getting started

- [Installation](installation.md)
- [Your first panel](first-panel.md)
- [Existing Laravel application](host-application.md)
- [Configuration](configuration.md)
- [Context7 and AI assistants](context7.md)
- [Minimal runnable panel](../examples/minimal/README.md)
- [Full starter](../examples/starter/README.md)

## Fundamentals

- [Architecture](architecture.md)
- [Routing](routing.md)
- [Menus and breadcrumbs](navigation.md)
- [Requests and validation](requests.md)
- [Authorization](authorization.md)
- [Modules](modules.md)
- [Laravel services](laravel-services.md)
- [Roles and permissions](access.md)

## Interface

- [Standalone grids](grids.md)
- [Standalone forms](forms.md)
- [Posts with your own handlers](standalone-forms.md)
- [DataGrid](datagrid.md)
- [Dashboards and search](dashboard.md)
- [Record navigation and widgets](navigation-dashboard.md)
- [Header shortcuts](header-links.md)
- [Personal workspace](workspace.md)
- [Notification center](notification-center.md)
- [Notification preferences](notification-preferences.md)
- [React and Vue components](components.md)
- [Custom React and Vue pages](custom-pages.md)

## Resources

- [Your first resource](resources.md)
- [Model-backed catalog](../examples/laravel-resource/README.md)
- [Resource feature map](datagrid-resource-map.md)
- [Model scopes as filters](native-scopes.md)
- [Filtered links](resource-links.md)
- [Form layouts and sections](resource-forms.md)
- [Live validation](precognition.md)
- [Reactive forms](reactive-forms.md)
- [Relationships](relation-forms.md)
- [Relation managers](relation-manager.md)
- [Tree picker](tree-picker.md)
- [Media gallery](gallery.md)
- [Record and bulk actions](resource-actions.md)
- [Command editor](command-editor.md)
- [Batch editing](batch-edit.md)
- [History and audit log](resource-history.md)
- [Import CSV and XLSX](resource-import.md)
- [Export CSV and XLSX](resource-export.md)
- [Background operations](background-operations.md)
- [Versioned resources](resource-modules.md)

## Authentication and security

- [Independent login, MFA and SSO](admin-auth.md)
- [Administrator invitations](admin-invitations.md)
- [Delegated staff profiles](staff-profiles.md)
- [One-time codes](otp.md)

## Integrations

- [Choosing an integration](integrations.md)
- [File uploads](../integrations/gouploads/README.md)
- [Photo and video in the starter](../examples/starter/VIDEO.md)
- [Media Resizer](../integrations/mediaresizer/README.md)
- [Notification delivery](../notifyhub/README.md)
- [Realtime updates](../realtime/README.md)
- [Queue monitor](queue-monitor.md)
- [Workflow monitor](workflow-monitor.md)
- [Developer MCP](developer-mcp.md)
- [Local record tools](mcp.md)
- [Remote MCP](remote-mcp.md)
- [MCP transport](../integrations/mcp/README.md)

## Recipes

- [Blog, CRM and shop](recipes.md)
- [A grid outside the panel](../examples/datagrid-crud/README.md)
- [A Laravel cache driver](../examples/laravel-driver/README.md)
- [Build an extension](extensions.md)
- [Share a catalog](catalog-package.md)
- [Share an entire panel](backoffice.md)

## API reference

- [Go API guide](go-api.md)
- [Go packages](../reference/packages.md)
- [Client SDK](sdk.md)
- [React exports](../reference/sdk/react.md)
- [Vue exports](../reference/sdk/vue.md)
- [Artisan commands](cli.md)

## Upgrading

- [Upgrading Flint](upgrading.md)
- [Compact panel migration](ux-upgrade.md)
- [Upgrade from an older host](upgrade-from-177.md)

Contributors can find the release procedure, historical notes and test
plans in the [contributor guide](../CONTRIBUTING.md#maintainer-notes).
