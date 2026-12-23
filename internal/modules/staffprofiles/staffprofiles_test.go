//go:build !flintfast

package staffprofiles_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	audit "github.com/assurrussa/laravel-go-audit"
	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

type employeeRecord struct {
	ID         string
	Department string
	Name       string
	JobTitle   string
	Extension  string
	Version    int
}

type hrDirectory struct {
	mu           sync.Mutex
	employees    map[string]*employeeRecord
	managerDept  string
	revoked      bool
	editableOnly []string
}

func newHRDirectory() *hrDirectory {
	return &hrDirectory{
		managerDept: "engineering",
		employees: map[string]*employeeRecord{
			"emp-a": {ID: "emp-a", Department: "engineering", Name: "Alice Chen", JobTitle: "Engineer", Extension: "101", Version: 1},
			"emp-b": {ID: "emp-b", Department: "finance", Name: "Bob Novak", JobTitle: "Analyst", Extension: "202", Version: 1},
		},
	}
}

var reservedCredentialFields = []string{
	"email", "password", "mfa", "roles", "owner",
	"permissions", "security_version", "principal", "id",
}

func (d *hrDirectory) options() flint.StaffProfileOptions {
	return flint.StaffProfileOptions{
		ID:     "flint.staff-profiles",
		Path:   "/staff",
		Title:  "Staff",
		Titles: map[string]string{"ru": "Сотрудники"},
		Fields: []flint.ProfileField{
			{Key: "job_title", Label: "Job title", Labels: map[string]string{"ru": "Должность"}, Required: true},
			{Key: "extension", Label: "Extension", Labels: map[string]string{"ru": "Внутренний номер"}},
		},
		List:      d.list,
		Authorize: d.authorize,
		Load:      d.load,
		Validate:  d.validate,
		Save:      d.save,
	}
}

func (d *hrDirectory) list(_ context.Context, _ flint.Principal, q flint.StaffListQuery) (flint.StaffListPage, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var items []flint.StaffListItem
	for _, emp := range d.employees {
		if d.revoked || emp.Department != d.managerDept {
			continue
		}
		if q.Search != "" && !strings.Contains(strings.ToLower(emp.Name), strings.ToLower(q.Search)) {
			continue
		}
		items = append(items, flint.StaffListItem{
			ID:       emp.ID,
			Name:     emp.Name,
			Subtitle: emp.Department,
			Values: flint.ProfileValues{
				"job_title": emp.JobTitle,
				"extension": emp.Extension,
				"email":     "secret@example.test", // Must be stripped by Flint!
			},
			Editable: true,
		})
	}
	slices.SortFunc(items, func(a, b flint.StaffListItem) int { return strings.Compare(a.ID, b.ID) })
	return flint.StaffListPage{Items: items, Page: q.Page, PageSize: q.PageSize, Total: len(items)}, nil
}

func (d *hrDirectory) authorize(_ context.Context, _ flint.Principal, targetID string) (flint.StaffFieldGrants, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.revoked {
		return flint.StaffFieldGrants{}, resource.ErrForbidden
	}
	emp, ok := d.employees[targetID]
	if !ok {
		return flint.StaffFieldGrants{}, resource.ErrNotFound
	}
	if emp.Department != d.managerDept {
		return flint.StaffFieldGrants{}, resource.ErrForbidden
	}
	editable := []string{"job_title", "extension"}
	if len(d.editableOnly) > 0 {
		editable = slices.Clone(d.editableOnly)
	}
	return flint.StaffFieldGrants{
		Readable: []string{"job_title", "extension"},
		Editable: editable,
	}, nil
}

func (d *hrDirectory) load(_ context.Context, _ flint.Principal, targetID string, allowed []string) (flint.StaffRecord, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	emp, ok := d.employees[targetID]
	if !ok {
		return flint.StaffRecord{}, resource.ErrNotFound
	}
	vals := flint.ProfileValues{
		"job_title": emp.JobTitle,
		"extension": emp.Extension,
		"password":  "never-leak-this",
	}
	filtered := make(flint.ProfileValues, len(allowed))
	for _, k := range allowed {
		filtered[k] = vals[k]
	}
	return flint.StaffRecord{
		ID:       emp.ID,
		Version:  strconv.Itoa(emp.Version),
		Name:     emp.Name,
		Subtitle: emp.Department,
		Values:   filtered,
	}, nil
}

func (d *hrDirectory) validate(
	_ context.Context, _ flint.Principal, _ string, values flint.ProfileValues,
) (map[string]string, error) {
	errs := map[string]string{}
	if ext, ok := values.String("extension"); ok && ext != "" && len(ext) > 10 {
		errs["extension"] = "Extension must be 10 characters or fewer."
	}
	return errs, nil
}

func (d *hrDirectory) save(
	_ context.Context, _ flint.Principal, targetID string, in flint.StaffSaveInput,
) (flint.StaffSaveResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	emp, ok := d.employees[targetID]
	if !ok {
		return flint.StaffSaveResult{}, resource.ErrNotFound
	}
	if strconv.Itoa(emp.Version) != in.ExpectedVersion {
		return flint.StaffSaveResult{}, flint.ErrStaffVersionConflict
	}
	changed := false
	if v, ok := in.Values.String("job_title"); ok && v != emp.JobTitle {
		emp.JobTitle = v
		changed = true
	}
	if v, ok := in.Values.String("extension"); ok && v != emp.Extension {
		emp.Extension = v
		changed = true
	}
	if changed {
		emp.Version++
	}
	return flint.StaffSaveResult{Version: strconv.Itoa(emp.Version), Changed: changed}, nil
}

func startStaffPanel(
	t *testing.T,
	dir *hrDirectory,
	withJournal bool,
	onEvent func(flint.StaffProfileUpdated),
) (*laraveltest.Client, *audit.Journal) {
	t.Helper()
	var journal *audit.Journal
	if withJournal {
		journal = audit.New(audit.Config{
			Prefix:    "staff_audit_",
			Authorize: func(context.Context, audit.Entry) error { return nil },
		})
	}
	cfg := flint.Config{
		BasePath: "/office",
		Journal:  journal,
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "staff", Subject: "mgr-1"}, true, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}
	panel := flint.New(cfg, flint.StaffProfiles(dir.options()))
	var listeners []laravel.Listener
	if onEvent != nil {
		listeners = append(listeners, laravel.Listen(func(_ context.Context, ev flint.StaffProfileUpdated) error {
			onEvent(ev)
			return nil
		}))
	}
	app := laraveltest.New(t, laravel.Options{
		Drivers:   []db.Driver{sqlite.Driver},
		Packages:  []laravel.Package{panel},
		Listeners: listeners,
	}, laraveltest.Env(map[string]string{
		"APP_KEY":        crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL":   "sqlite:" + filepath.Join(t.TempDir(), "staff.sqlite"),
		"SESSION_DRIVER": "memory",
	}))
	if journal != nil {
		for _, m := range journal.Migrations() {
			if err := m.Run(app.Context()); err != nil {
				t.Fatalf("journal migration: %v", err)
			}
		}
	}
	return app, journal
}

// Mandatory first test for P2.4:
//  1. Transferring employee A or revoking manager permission between open and save
//     rejects PATCH (403/404), leaves DB unchanged, and writes zero PII in audit.
//  2. Swapping targetID from A to B with identical version is rejected (403/404).
//  3. Submitting an unpermitted or reserved credential field is rejected (403/422).
//  4. Valid CAS save logs PII-free audit entry & dispatches PII-free StaffProfileUpdated event; stale version returns 409.
func TestStaffProfilesSecurityInvariantsAndPIIFreeAudit(t *testing.T) {
	dir := newHRDirectory()
	var events []flint.StaffProfileUpdated
	app, journal := startStaffPanel(t, dir, true, func(ev flint.StaffProfileUpdated) {
		events = append(events, ev)
	})

	// List strips non-declared/denied keys (email must never appear) and omits adminDirectoryUrl when Access is absent.
	app.Get("/office/staff").AssertOK().
		AssertProp("staff.items.0.id", "emp-a").
		AssertProp("staff.items.0.values.job_title", "Engineer").
		AssertPropMissing("staff.items.0.values.email").
		AssertPropMissing("adminDirectoryUrl")

	// Open employee A -> version "1", password stripped.
	loadResp := app.Get("/office/staff/emp-a").AssertOK()
	if strings.Contains(loadResp.Body, "never-leak-this") {
		t.Fatalf("Load leaked denied credential field: %s", loadResp.Body)
	}

	// Invariant #2: targetID swap from emp-a to emp-b with identical version "1" -> 403, emp-b untouched!
	app.PatchJSON("/office/staff/emp-b", map[string]any{
		"expectedVersion": "1",
		"values":          map[string]string{"job_title": "Hacked Finance"},
	}).AssertStatus(http.StatusForbidden)
	if dir.employees["emp-b"].JobTitle != "Analyst" || dir.employees["emp-b"].Version != 1 {
		t.Fatalf("emp-b was mutated across department boundary: %+v", dir.employees["emp-b"])
	}

	// Invariant #3a: Reserved credential fields rejected with 403.
	for _, reserved := range reservedCredentialFields {
		app.PatchJSON("/office/staff/emp-a", map[string]any{
			"expectedVersion": "1",
			"values":          map[string]string{reserved: "injected"},
		}).AssertStatus(http.StatusForbidden)
	}

	// Invariant #3b: Unknown undeclared field rejected with 422.
	app.PatchJSON("/office/staff/emp-a", map[string]any{
		"expectedVersion": "1",
		"values":          map[string]string{"salary_bonus": "999999"},
	}).AssertStatus(http.StatusUnprocessableEntity)

	// Invariant #3c: Unpermitted field (when manager only has job_title editable, not extension) -> 403.
	dir.mu.Lock()
	dir.editableOnly = []string{"job_title"}
	dir.mu.Unlock()
	app.PatchJSON("/office/staff/emp-a", map[string]any{
		"expectedVersion": "1",
		"values":          map[string]string{"extension": "999"},
	}).AssertStatus(http.StatusForbidden)
	dir.mu.Lock()
	dir.editableOnly = nil
	dir.mu.Unlock()

	// Invariant #1a: Employee A transferred to finance between open and save -> 403, DB unchanged, 0 audit entries.
	dir.mu.Lock()
	dir.employees["emp-a"].Department = "finance"
	dir.mu.Unlock()
	app.PatchJSON("/office/staff/emp-a", map[string]any{
		"expectedVersion": "1",
		"values":          map[string]string{"job_title": "Transferred Attempt"},
	}).AssertStatus(http.StatusForbidden)
	if dir.employees["emp-a"].JobTitle != "Engineer" || dir.employees["emp-a"].Version != 1 {
		t.Fatalf("transferred employee was mutated: %+v", dir.employees["emp-a"])
	}

	// Invariant #1b: Manager permission revoked between open and save -> 403, DB unchanged.
	dir.mu.Lock()
	dir.employees["emp-a"].Department = "engineering"
	dir.revoked = true
	dir.mu.Unlock()
	app.PatchJSON("/office/staff/emp-a", map[string]any{
		"expectedVersion": "1",
		"values":          map[string]string{"job_title": "Revoked Attempt"},
	}).AssertStatus(http.StatusForbidden)
	dir.mu.Lock()
	dir.revoked = false
	dir.mu.Unlock()

	// Zero audit entries before any valid save.
	page, err := journal.List(app.Context(), audit.Filter{Snapshots: true})
	if err != nil || len(page.Entries) != 0 {
		t.Fatalf("rejected mutations wrote audit entries: %+v, err=%v", page.Entries, err)
	}

	// Validation error (422) from host Validate callback.
	app.PatchJSON("/office/staff/emp-a", map[string]any{
		"expectedVersion": "1",
		"values":          map[string]string{"extension": "123456789012345"},
	}).AssertStatus(http.StatusUnprocessableEntity)

	// Invariant #4: Valid CAS edit succeeds, logs PII-free audit entry, dispatches PII-free StaffProfileUpdated.
	const sensitiveTitle = "Lead-Secret-Title-9481"
	const sensitiveExt = "7742"
	okResp := app.PatchJSON("/office/staff/emp-a", map[string]any{
		"expectedVersion": "1",
		"values": map[string]string{
			"job_title": sensitiveTitle,
			"extension": sensitiveExt,
		},
	}).AssertOK()
	var saved struct {
		Changed bool              `json:"changed"`
		Record  flint.StaffRecord `json:"record"`
	}
	if err := json.Unmarshal([]byte(okResp.Body), &saved); err != nil {
		t.Fatalf("decode save response: %v", err)
	}
	if !saved.Changed || saved.Record.Version != "2" || saved.Record.Values["job_title"] != sensitiveTitle {
		t.Fatalf("unexpected saved response: %+v", saved)
	}

	// Verify PII-free audit entry in Config.Journal!
	page, err = journal.List(app.Context(), audit.Filter{Snapshots: true})
	if err != nil || len(page.Entries) != 1 {
		t.Fatalf("want 1 audit entry, got %+v, err=%v", page.Entries, err)
	}
	rawAudit, err := json.Marshal(page.Entries[0])
	if err != nil {
		t.Fatalf("marshal audit entry: %v", err)
	}
	if strings.Contains(string(rawAudit), sensitiveTitle) || strings.Contains(string(rawAudit), sensitiveExt) {
		t.Fatalf("PII leaked into audit journal: %s", string(rawAudit))
	}
	if page.Entries[0].RecordID != "emp-a" || page.Entries[0].Actor.Subject != "mgr-1" ||
		page.Entries[0].Before != nil || page.Entries[0].After != nil ||
		page.Entries[0].Metadata["changed_keys"] != "extension,job_title" {
		t.Fatalf("audit entry metadata/snapshots mismatch: %+v", page.Entries[0])
	}

	// Verify PII-free StaffProfileUpdated event!
	if len(events) != 1 || events[0].TargetID != "emp-a" || events[0].Actor.Subject != "mgr-1" ||
		!slices.Equal(events[0].ChangedKeys, []string{"extension", "job_title"}) {
		t.Fatalf("unexpected StaffProfileUpdated events: %+v", events)
	}

	// Stale version -> 409 Conflict with fresh authorized values.
	conflictResp := app.PatchJSON("/office/staff/emp-a", map[string]any{
		"expectedVersion": "1",
		"values":          map[string]string{"job_title": "Stale Edit"},
	}).AssertStatus(http.StatusConflict)
	var conflictBody struct {
		Code    string            `json:"code"`
		Current flint.StaffRecord `json:"current"`
	}
	if err := json.Unmarshal([]byte(conflictResp.Body), &conflictBody); err != nil {
		t.Fatalf("decode conflict: %v", err)
	}
	if conflictBody.Code != "record_changed" || conflictBody.Current.Version != "2" {
		t.Fatalf("unexpected conflict response: %+v", conflictBody)
	}
}

func TestStaffProfilesStartupRejectsReservedCredentialFields(t *testing.T) {
	for _, reserved := range reservedCredentialFields {
		t.Run(reserved, func(t *testing.T) {
			dir := newHRDirectory()
			opts := dir.options()
			opts.Fields = append(opts.Fields, flint.ProfileField{Key: reserved, Label: "Forbidden"})
			panel := flint.New(flint.Config{
				Authorize: func(context.Context, flint.Principal) error { return nil },
			}, flint.StaffProfiles(opts))
			app, err := laravel.New(laravel.Options{
				Drivers:  []db.Driver{sqlite.Driver},
				Packages: []laravel.Package{panel},
			})
			if err == nil {
				_ = app.Close()
				t.Fatalf("expected startup error for reserved field %q", reserved)
			}
			if !strings.Contains(strings.ToLower(err.Error()), "reserved") {
				t.Fatalf("unexpected error for %q: %v", reserved, err)
			}
		})
	}
	_ = errors.New
}

func TestStaffProfilesTypedFieldsAndSections(t *testing.T) {
	var saved flint.StaffSaveInput
	opts := flint.StaffProfileOptions{
		Path: "/staff",
		Sections: []flint.ProfileSection{
			{
				Key:   "role",
				Title: "Role",
				Fields: []flint.ProfileField{
					{Key: "work_mode", Kind: flint.ProfileSelect, Label: "Mode", Options: []flint.ProfileOption{
						{Value: "remote", Label: "Remote"},
						{Value: "onsite", Label: "Onsite"},
					}},
					{Key: "on_call", Kind: flint.ProfileBoolean, Label: "On call"},
				},
			},
			{
				Key:   "schedule",
				Title: "Schedule",
				Fields: []flint.ProfileField{
					{Key: "start_date", Kind: flint.ProfileDate, Label: "Start date"},
					{Key: "notes", Kind: flint.ProfileTextarea, Label: "Notes"},
				},
			},
		},
		List: func(context.Context, flint.Principal, flint.StaffListQuery) (flint.StaffListPage, error) {
			return flint.StaffListPage{
				Items: []flint.StaffListItem{{
					ID: "emp-1", Name: "Alice", Editable: true,
					Values: flint.ProfileValues{"work_mode": "remote", "on_call": true, "start_date": "2026-03-01"},
				}},
				Page: 1, PageSize: 25, Total: 1,
			}, nil
		},
		Authorize: func(context.Context, flint.Principal, string) (flint.StaffFieldGrants, error) {
			return flint.StaffFieldGrants{
				Readable: []string{"work_mode", "on_call", "start_date", "notes"},
				Editable: []string{"work_mode", "on_call", "start_date", "notes"},
			}, nil
		},
		Load: func(context.Context, flint.Principal, string, []string) (flint.StaffRecord, error) {
			return flint.StaffRecord{
				ID: "emp-1", Version: "1", Name: "Alice",
				Values: flint.ProfileValues{"work_mode": "remote", "on_call": true, "start_date": "2026-03-01", "notes": "hi"},
			}, nil
		},
		Save: func(_ context.Context, _ flint.Principal, _ string, in flint.StaffSaveInput) (flint.StaffSaveResult, error) {
			saved = in
			return flint.StaffSaveResult{Version: "2", Changed: true}, nil
		},
	}
	cfg := flint.Config{
		BasePath: "/office",
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) {
			return flint.Principal{Namespace: "staff", Subject: "mgr-1"}, true, nil
		},
		Authorize: func(context.Context, flint.Principal) error { return nil },
	}
	panel := flint.New(cfg, flint.StaffProfiles(opts))
	app := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{panel},
	}, laraveltest.Env(map[string]string{
		"APP_KEY":        crypt.GenerateKey(crypt.AES256CBC),
		"DATABASE_URL":   "sqlite:" + filepath.Join(t.TempDir(), "staff-typed.sqlite"),
		"SESSION_DRIVER": "memory",
	}))

	app.Get("/office/staff").AssertOK().
		AssertProp("sections.0.key", "role").
		AssertProp("sections.1.key", "schedule").
		AssertProp("staff.items.0.values.on_call", true)

	// Invalid select option -> 422.
	app.PatchJSON("/office/staff/emp-1", map[string]any{
		"expectedVersion": "1",
		"values":          map[string]any{"work_mode": "invalid"},
	}).AssertStatus(http.StatusUnprocessableEntity)

	// Sparse typed PATCH: omit work_mode, false for on_call, null for start_date, "" for notes.
	app.PatchJSON("/office/staff/emp-1", map[string]any{
		"expectedVersion": "1",
		"values": map[string]any{
			"on_call":    false,
			"start_date": nil,
			"notes":      "",
		},
	}).AssertOK()
	if saved.Values.Has("work_mode") {
		t.Fatal("omitted work_mode must not be sent to Save")
	}
	if b, ok := saved.Values.Bool("on_call"); !ok || b {
		t.Fatalf("expected on_call=false, got %+v", saved.Values)
	}
	if !saved.Values.Has("start_date") || !saved.Values.IsNull("start_date") {
		t.Fatalf("expected start_date explicit null, got %+v", saved.Values)
	}
	if s, ok := saved.Values.String("notes"); !ok || s != "" || saved.Values.IsNull("notes") {
		t.Fatalf("expected notes empty string, got %+v", saved.Values)
	}
}
