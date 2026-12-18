# Flint documentation

Flint adds an admin panel to an existing Laravel Go application. Your app
keeps its own models, authentication, and policies. Start with the embedded
client, then install only the panel features you need.

## Getting started

- [Add Flint to an existing application](host-application.md) starts with host login and one protected page, then adds a dashboard shortcut and application endpoints.
- [Adopt the compact panel](ux-upgrade.md) covers summary fields, personal preferences, SDK components and the migration checklist.
- [Interface checks](ux-review.md) explains the layout fixtures and browser scenarios.
- [Upgrade a host from #177](upgrade-from-177.md) lists framework renames, behavior changes and SDK rebuild steps.
- [Build and verify a panel extension](extensions.md) covers a generated field, a work page and an optional review module.
- [Share a Catalog package between applications](catalog-package.md) shows existing models, host policies, two clients and independent section forms.
- [Laravel Go 0.4 services](laravel-services.md) explains invitation locks and the host lifecycle.

- [Installation](installation.md): try Flint locally or add it to a Laravel Go application.
- [My posts](standalone-forms.md) connects a standalone grid and forms to ordinary Laravel handlers in both embedded clients.
- [Custom pages](custom-pages.md) shows how to build your own React or Vue screens with initial data, protected API calls and shared navigation.
- [Notification center](notification-center.md) covers the header bell, personal history and delivery from Go.
- [Modules](modules.md): learn how routes, menu items, permissions, and optional services fit together.
- [Admin migration roadmap](admin-roadmap.md) maps existing back-office tasks to Flint features and acceptance checks.
- [A Laravel cache driver](../examples/laravel-driver) shows how to switch a named store independently of a panel page.

## Resources and forms

- [Live validation](precognition.md) shares Laravel rules between text inputs and model writes.

- [DataGrid and Resources](datagrid.md): display records, filter and sort them, and build forms.
- [Personal workspace](workspace.md) covers saved views, display preferences and project appearance.
- [Local MCP](mcp.md) covers personal keys, selected model fields and reviewed proposals over stdio.
- [Remote MCP](remote-mcp.md) explains how to grant an OAuth client read access and review its proposed changes in Flint.
- [Related records](relation-forms.md) covers many-to-many selectors, snapshots and the React and Vue picker.
- [Resource forms](resource-forms.md) describes layouts, conditional controls and inline editing.
- [Record actions](resource-actions.md) shows how to add a command, ask for input and update a selection atomically.
- [Record history and audit log](resource-history.md) covers external writes, permissions, comparison and restoration.
- [Record navigation and dashboard](navigation-dashboard.md) covers shortcuts, live badges and widgets.
- [Resource examples](datagrid-resource-map.md): map common tasks to runnable examples and checked behavior.
- [File uploads](../integrations/gouploads/README.md): use Laravel disks for final files and add resumable uploads when needed.

## Access and authentication

- [Roles and permissions](access.md): grant access and scope actions in the panel.
- [Administrator authentication](admin-auth.md): choose host login or separate Flint accounts, and configure MFA or SSO.
- [Administrator invitations](admin-invitations.md) and [one-time codes](otp.md).

## Operations

- [Queue monitor](queue-monitor.md) and [workflow monitor](workflow-monitor.md).
- [Notification preferences](notification-preferences.md): control which Laravel notifications reach an administrator.
- [Architecture](architecture.md): see what the host owns and what Flint adds.
