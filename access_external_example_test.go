package flint_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
)

// These are attributes from the host's employee directory.
type staffRecord struct {
	active, canReadReports bool
}

func staffPolicies(load func(context.Context, flint.Principal) (staffRecord, error)) *flint.AccessPolicies {
	// Share the lookup, but evaluate admission and each permission separately.
	find := laravel.OnceFor(load)
	return &flint.AccessPolicies{
		Admission: func(ctx context.Context, req flint.AdmissionRequest, _ flint.SnapshotView) (flint.AdmissionDecision, error) {
			if req.Socket != nil {
				return flint.AdmissionDecision{}, nil
			}
			staff, err := find(ctx, req.Principal)
			return flint.AdmissionDecision{Allowed: err == nil && staff.active}, err
		},
		ByPermission: map[string]flint.BusinessAccessPolicy{
			"reports.view": func(ctx context.Context, req flint.AccessRequest, _ flint.SnapshotView) (flint.AccessDecision, error) {
				if req.Socket != nil {
					return flint.AccessDecision{}, nil
				}
				staff, err := find(ctx, req.Principal)
				if err != nil || !staff.active || !staff.canReadReports {
					return flint.AccessDecision{}, err
				}
				return flint.AccessDecision{Mode: flint.AccessAll}, nil
			},
		},
	}
}

func ExampleAccessPolicies_externalStaff() {
	account := flint.Principal{Namespace: "staff", Subject: "42"}
	directory := map[flint.Principal]staffRecord{account: {active: true, canReadReports: true}}
	reads := 0
	access := flint.AccessConfig{
		Permissions: []string{"reports.view"},
		Policies: staffPolicies(func(_ context.Context, account flint.Principal) (staffRecord, error) {
			reads++
			return directory[account], nil
		}),
	}

	// HTTP handlers already receive a scoped context. Here we create one per request.
	app, err := laravel.New(laravel.Options{Env: config.NewEnv(map[string]string{
		"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "SESSION_DRIVER": "cookie",
	})})
	if err != nil {
		panic(err)
	}
	defer app.Close()
	check := func() {
		ctx := app.Context(context.Background())
		admission, err := access.Policies.Admission(ctx, flint.AdmissionRequest{Principal: account}, flint.SnapshotView{})
		if err != nil {
			panic(err)
		}
		req := flint.AccessRequest{Principal: account, Permission: "reports.view"}
		reports, err := access.Policies.ByPermission[req.Permission](ctx, req, flint.SnapshotView{})
		if err != nil {
			panic(err)
		}
		fmt.Println(admission.Allowed, reports.Mode == flint.AccessAll, reads)
	}
	check()
	directory[account] = staffRecord{active: true}
	check()
	// Output:
	// true true 1
	// true false 2
}

func TestStaffPoliciesReadOncePerRequest(t *testing.T) {
	actor := flint.Principal{Namespace: "staff", Subject: "42"}
	record := staffRecord{active: true, canReadReports: true}
	var directoryErr error
	reads := 0
	policies := staffPolicies(func(_ context.Context, key flint.Principal) (staffRecord, error) {
		reads++
		if key == actor {
			return record, directoryErr
		}
		return staffRecord{}, nil
	})
	panel := flint.NewWithModules(flint.Config{
		ResolvePrincipal: func(*web.Request) (flint.Principal, bool, error) { return actor, true, nil },
		Access: &flint.AccessConfig{
			Source:      &accessFixtureSource{snapshot: flint.AccessSnapshot{Generation: 1}},
			Permissions: []string{"reports.view"}, Policies: policies,
		},
	}, flint.Access(), flint.Module{ID: "reports", Routes: []flint.Route{{
		Method: http.MethodGet, Path: "/reports", Permission: "reports.view",
		Handler: func(*web.Request) *web.Response { return web.NoContent() },
	}}})
	client := laraveltest.New(t, appearanceAppOptions(t, panel, "external_staff_"))
	if err := panel.StartAccess(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.StopAccess)
	waitForAccess(t, panel)
	client.GetJSON("/admin/reports").AssertStatus(http.StatusNoContent)
	if reads != 1 {
		t.Fatalf("admission and reports.view performed %d lookups, want one", reads)
	}
	record.canReadReports = false
	client.GetJSON("/admin/reports").AssertStatus(http.StatusForbidden)
	record = staffRecord{canReadReports: true}
	client.GetJSON("/admin/reports").AssertStatus(http.StatusForbidden)
	if reads != 3 {
		t.Fatalf("three requests performed %d lookups, want three", reads)
	}
	record.active = true
	directoryErr = flint.ErrAccessUnavailable
	client.GetJSON("/admin/reports").AssertStatus(http.StatusServiceUnavailable)
	directoryErr = nil
	client.GetJSON("/admin/reports").AssertStatus(http.StatusNoContent)

	// The same subject in a different namespace must miss the first lookup.
	ctx := client.Context()
	for _, principal := range []flint.Principal{actor, {Namespace: "partners", Subject: actor.Subject}} {
		decision, err := policies.Admission(ctx, flint.AdmissionRequest{Principal: principal}, flint.SnapshotView{})
		if err != nil || decision.Allowed != (principal == actor) {
			t.Fatalf("admission for %+v = %+v, %v", principal, decision, err)
		}
	}
}
