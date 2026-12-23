# Delegated Staff Profiles (`flint.StaffProfiles`)

`flint.StaffProfiles` provides an isolated, opt-in module for department managers and HR operators to view and update delegated fields of application employees without granting access to authentication credentials, MFA settings, roles, or the administrator directory.

## Registration

Install `flint.StaffProfiles` as an explicit module in `flint.New(cfg, ...)`:

```go
flint.StaffProfiles(flint.StaffProfileOptions{
    ID:     "flint.staff-profiles",
    Path:   "/staff",
    Title:  "Staff",
    Titles: map[string]string{"ru": "Сотрудники"},
    Fields: []flint.ProfileField{
        {Key: "job_title", Label: "Job title", Labels: map[string]string{"ru": "Должность"}, Required: true},
        {Key: "extension", Label: "Extension", Labels: map[string]string{"ru": "Внутренний номер"}},
    },
    List:      listManagedEmployees,
    Authorize: canEditEmployeeFields,
    Load:      loadEmployeeProfile,
    Validate:  validateEmployeeProfile,
    Save:      saveEmployeeProfile,
})
```

## Typed Fields, Sections, and `ProfileValues`

Both personal `flint.ProfileEditor` (under host login or `IndependentAuth`) and delegated `flint.StaffProfiles` share the typed profile schema:

- **Field kinds (`flint.ProfileFieldKind`)**:
  - `flint.ProfileText` (default when `Kind` is empty)
  - `flint.ProfileTextarea` (`Rows` optional)
  - `flint.ProfileSelect` (validated server-side against declared `Options []flint.ProfileOption`)
  - `flint.ProfileBoolean` (`bool`)
  - `flint.ProfileDate` (`go.laravel.com/date.Date`, wire format `YYYY-MM-DD`)
- **Sections (`flint.ProfileSection`)**: declare either flat `Fields` or grouped `Sections` (never both). Duplicate keys and reserved credential keys are rejected across all sections at startup.
- **Exact patch semantics (`flint.ProfileValues`)**:
  - `PATCH /settings/profile` (personal profile) and `PATCH <path>/{id}` (delegated staff profiles) preserve exact JSON patch semantics: omitted keys stay absent (`values.Has(k) == false`), JSON `null` clears (`values.IsNull(k) == true`), `false` stays `bool(false)`, and `""` stays empty `string`.
  - Native `POST /settings/profile` (`application/x-www-form-urlencoded`) remains supported for personal profiles alongside JSON `PATCH /settings/profile`.
- **Shared SDK v2 `<ProfileForm>`**: React and Vue both export `ProfileForm` from `@assurrussa/flint-react` / `@assurrussa/flint-vue` and `createProfileForm` (plus `diffProfileValues`, `formatProfileValue`, `groupProfileFields`) from `@assurrussa/flint-react/controllers` / `@assurrussa/flint-vue/controllers`, used by stock `ProfilePage`, `StaffProfilesPage`, and custom `ClientFS` bundles.

## Security & Audit Invariants

1. **Isolation from Personal Profile and Access Management**:
   - Lives in its own package (`internal/modules/staffprofiles/`) with its own Inertia page (`Flint/StaffProfiles`).
   - Removing the module removes all its routes, navigation links, and access.
   - A link to the administrator directory (`adminDirectoryUrl`) is exposed **only** when the administrator directory is installed and the current viewer passes `Access().CanManage`.
2. **Hard Credential & Access Denylist**:
   - Both startup validation and runtime `PATCH` handlers strictly reject identity, credential, MFA, session, and RBAC keys (`id`, `email`, `password`, `mfa`, `roles`, `owner`, `permissions`, `security_version`, `principal`, and `password_*`/`mfa_*`/`sso_*`/`token_*`/`recovery_*`/`role_*`/`permission_*` prefixes).
   - `List` and `Load` filter returned maps strictly to declared, authorized field keys.
3. **Per-Request Re-Authorization & CAS**:
   - `PATCH <path>/{id}` re-runs `Authorize(ctx, actor, targetID)` on every save. If the employee moved to another department, the actor lost permission, or `targetID` was swapped to another employee with the same version, the write is rejected (`403`/`404`) and nothing changes.
   - `Save` enforces optimistic compare-and-swap against `ExpectedVersion` (`flint.ErrStaffVersionConflict` → `409 Conflict` with fresh authorized values).
   - `RolePreview` forces all fields read-only and blocks `PATCH` with `403`.
4. **PII-Free Auditing & Events**:
   - When `Config.Journal` is configured, successful updates append a `staff_profile.updated` entry containing **only** `Actor`, `RecordID` (`TargetID`), `Revision`, and `Metadata["changed_keys"]` — `Before` and `After` snapshots are never populated.
   - Successful updates dispatch `flint.StaffProfileUpdated{ModuleID, Actor, TargetID, ChangedKeys}` via `go.laravel.com/event` with zero personal field values.
