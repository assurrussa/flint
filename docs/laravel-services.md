# Laravel Go services in Flint

## Invitation recovery

Run `flint:invitations:recover --isolated` to skip a second isolated run for the
same Flint table prefix. Use `--isolated=12` if automation needs a distinct
exit code for a skipped run. Laravel releases the lock on return and applies
its default one-hour expiry if the process dies.

For coordination across processes, use a shared lock store such as Redis or
the database cache with the same cache prefix. Memory locks are local to one
application instance. Plain invocations run independently. The scheduler
keeps its existing `WithoutOverlapping` guard. Invitation state and workflow
reconciliation still handle retries and late deliveries.
`TestInvitationRecoveryIsolation` exercises overlap and lock release.

## Resource queries and transactions

- A filtered `WithWhere` eager load keeps a parent visible when its related
  record is hidden. A host scope can explicitly require a matching record
  with `WithRequiredWhere`. `TestNativeRelationProjectionPreservesScopedPreload`
  covers both cases.
- In `TestResourceConnectionWrites`, the write hook captures a
  `db.TransactionObserver` from the business connection. The test reads its
  outcome after the request returns, including rollback on hook failure.
  Production callbacks that require a commit continue to use `db.AfterCommit`.

## Authentication and jobs

- Host login and logout already emit Laravel's typed authentication events.
  `TestIndependentAdminAndHostSessions` checks that independent administrator
  sign-in and sign-out leave those event counts unchanged.
- The administrator commands require an explicit email or a verified
  namespace and subject. A `console.Search` prompt would require an account
  directory that the host may never expose.
- Background operations can redispatch a job after an interrupted handoff.
  The database claim decides which worker can proceed. A queue uniqueness
  lock could suppress that recovery attempt, so these jobs keep their
  existing retry and claim logic.

## Integration audit

Initial audit baseline `1009a76b`, upgraded to Laravel Go `v0.5.0` for Flint `v1.0.0`
(including native `go.laravel.com/lang` JSON translations and `go.laravel.com/ai`
prompt/agent adapters while keeping the boundaries below). Plain module names in the first
column refer to `internal/modules/`. Full-stack E2E tests live under `e2etest/`; unit and contract tests remain in the root package. Code paths and test files are relative
to the repository root. The numbers in parentheses identify the stages
in the upgrade order below. Regression evidence includes the tests added
after the baseline.

| Module or source | Laravel service | Reason to keep the boundary or change | Regression evidence |
| --- | --- | --- | --- |
| Root `panel.go`, `internal/panelregistry`, `internal/panelweb` | packages, routing, web, Inertia | Compose enabled routes under one prefix and validate client pages before serving | module_test.go, panel_run_test.go, middleware_test.go |
| Root `auth_adapter.go`, `testdata/first-login/host` | auth guard, model, writer | Site owns staff admission and session. Use typed queries (2), native reset (3) and social identity (5) | make test-first-login, examples/starter/independent_login_test.go |
| access, `internal/rbacsql`, `internal/rbacredis` | transactions, Redis, event | Keep generation, owner protection and request snapshot across independent policy checks | e2etest/access_replica_test.go, e2etest/access_dormant_test.go |
| rolepreview | web, Inertia | Narrow one snapshot, never impersonate or dispatch arbitrary GETs | role_preview_boundary_test.go, e2etest/role_preview_test.go |
| adminauth, `internal/adminauth` | session, cookie, hash, crypt | Keep a separate principal, path-scoped session and versioned proofs (3–6). A reset keyed only by user ID could affect the other guard | internal/adminauth/reset_isolation_test.go, internal/adminauth/clock_test.go, e2etest/admin_mfa_browser_test.go |
| `internal/adminauth/verification.go`, `internal/modules/adminauth/verification.go` | mail, migrations, transactions | Bind confirmation to the current address and enforce the creation policy across account restoration and policy changes (4) | internal/adminauth/verification_test.go, e2etest/admin_account_recovery_test.go, e2etest/admin_trash_auth_test.go |
| `authhub`, `oidc`, `internal/modules/adminauth/sso.go` | database, encrypted state | Preserve provider proof, revalidation and multi-tab SSO (5) | e2etest/admin_sso_browser_test.go, e2etest/admin_sso_providers_test.go, make test-sso |
| `sociallogin`, `internal/modules/adminauth/social.go` | auth/social, session | Laravel manages OAuth state and PKCE. The site and panel separately check the trusted source, stable subject and MFA (5) | sociallogin/login_test.go, e2etest/admin_social_test.go, examples/starter/bootstrap/independent_test.go, make test-first-login |
| `internal/invitations`, `workflows/admininvite` | queue, schedule, workflow | The transaction accepting a live invitation decides membership and address proof (4). A wake cannot grant access | e2etest/admin_invitations_test.go, e2etest/admin_invitation_resend_test.go |
| profile, staffprofiles | web, event, date | Keep identity-specific editable fields and denylist | e2etest/admin_profile_editor_test.go, e2etest/staff_profiles_access_test.go |
| settings, modelfields | Inertia | Present only configured sections and model metadata | e2etest/settings_test.go, e2etest/model_fields_test.go |
| dashboard, sidebar, breadcrumbs, version | web, Inertia | Resolve permitted widgets, badges and return paths on the server and display the installed version | e2etest/dashboard_widgets_test.go, navigation_badges_test.go, page_navigation_test.go, internal/buildversion/version_test.go, module_test.go |
| search | routing, model | Preserve record policy and apply the resource list scope to recent records | [Navigation and policy](../internal/modules/search/record_navigation_test.go), [recent records](../examples/starter/record_navigation_test.go) |
| personaltheme, locale, projectappearance, workspace | db, schema | Keep per-principal settings separate from project appearance across opt-out and reactivation | examples/starter/modules_test.go, locale_options_test.go, examples/starter/appearance_test.go, e2etest/workspace_test.go |
| crud, `internal/laravelmodel`, `resource`, `form` | model, validation, storage, event | Keep scopes, live rules on the business connection, row authorization and after-commit events (6) | e2etest/resource_connection_test.go, internal/modules/crud/precognition_test.go, e2etest/events_test.go, internal/laravelmodel |
| `datagrid`, `datagrid/laravel`, standalone forms | optional model source, pagination | Preserve independent renderers and host submission | datagrid/laravel, standalone_test.go, make test-datagrid |
| auditlog, `internal/history` | db, transactions | Combine authorized audit sources and preserve versioned snapshots | e2etest/audit_sources_test.go, e2etest/resource_connection_history_test.go |
| operations, `internal/importing`, `internal/exporting` | queue, private disk, crypt, notification | Keep attempt fence, writer claim and fresh policy on retries (6) | e2etest/background_restart_test.go, e2etest/background_import_restart_test.go, e2etest/background_access_test.go |
| inbox, notifprefs, `notifyhub` | notification, mail, rate | Resolve personal channel choices independently of transports | e2etest/inbox_test.go, e2etest/notification_preferences_test.go, notifyhub |
| `authmail`, `otp` | mail, crypt, schema | Transport and challenge ownership remain independent of the site guard | e2etest/auth_mail_laravel_test.go, otp |
| monitor, workflowmonitor | queue, workflow journal | Read counts without run bodies, hide aggregate under opaque policy (6) | e2etest/queue_monitor_test.go, e2etest/workflow_summary_test.go |
| mcp, `integrations/mcp` | console, web, crypt, rate | Filter tools, bind keys and require explicit proposal approval | e2etest/mcp_remote_policy_test.go, e2etest/mcp_proposal_test.go |
| `integrations/analytics` | schedule, queue, cache, crypt, date | Separate GA4 grants from login. Use the same application clock and site time zone on the connection and report pages (6) | [TestConnectionSharesReportClock](../integrations/analytics/connections_internal_test.go) in `make test`, browser flows in `make test-analytics` |
| `integrations/gouploads`, `integrations/mediaresizer` | storage, schema, HTTP services | Resumable spool and processor remain optional. Check resource and field again at completion | integrations/gouploads/module_test.go, integrations/mediaresizer/processor_test.go, make test-starter-video |
| `realtime`, `internal/modules/adminauth/realtime.go` | broadcast, routing | Recheck the session and linked identity outside the page handler (4–5) | e2etest/admin_realtime_test.go, e2etest/admin_social_test.go, e2etest/realtime_access_test.go |
| `inspector`, `telemetry`, `locks`, `internal/featuregate` | db, queue, Redis, feature | Keep redaction, optional tracing, lease ownership and rollout policy | e2etest/inspector_test.go, telemetry, locks, e2etest/feature_flags_test.go |
| `internal/commands`, `internal/modules/adminauth/bootstrap.go` | console, migrations | Host verifies explicit bootstrap targets. Independent creation records the active requirement (4) | panel_commands_test.go, e2etest/admin_bootstrap_test.go, internal/rbacsql/admin_setup_test.go, make test-first-login |

### Upgrade order and state transitions

1. High priority (2–3). Add flags to the site's User alongside its columns.
   A revoked employee must fail on the next request. Keep recovery stores
   separate. A new email code supersedes the old one. A queued reset
   keeps its proof across retries. A failed write rolls back consumption
   and concurrent code and link submissions have one winner.
2. High priority (4). Apply additive migrations in the default off mode.
   Upgrade every account writer before enabling verification. Existing
   accounts keep their unverified status. Record the creation requirement
   separately. Only a successful proof for the current address, a confirmed
   replacement or acceptance of its invitation verifies it. Restore and
   mode changes preserve the recorded state.
3. High priority (5), after (4). Explicitly register social providers.
   Bind a stable subject to a trusted source after reauthentication. A new
   attempt replaces the previous one for that provider. Cancellation,
   stale state, missing proof and revoked links cannot confer access.
   Keep existing SSO routes and bindings.
4. Compatibility (6). Exercise retry, commit and visibility boundaries
   before changing code. A rehash must compare the original credentials
   and active version. Align proof expiry and reporting with the application
   clock. No queue payload, table rename or bulk password rewrite is needed.

For opt-out, restart against the same tables without the module. Check
direct routes and worker admission, then enable again and read the saved
state. See TestInboxRestartAndDisable, TestOperationWorkersRejectDisabledModule,
TestNotificationPreferencesDisabled and the removed-resource phase of
`make test-first-login`. Removing a module never runs a down migration.
