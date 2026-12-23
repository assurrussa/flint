package e2etest_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	excel "github.com/assurrussa/laravel-go-excel"
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
)

func viewReports() auth.Ability[abilityUser] {
	return func(_ context.Context, u *abilityUser) error {
		return auth.Allow(u.CanView)
	}
}

func TestAuthorizeModelFor(t *testing.T) {
	t.Parallel()
	staff := flint.Principal{Namespace: "staff", Subject: "42"}
	user := &abilityUser{ID: staff.Subject, CanView: true}
	policy := flint.ModelPolicy[abilityUser, abilityRecord]{
		List:   viewReports,
		Create: func() auth.Ability[abilityUser] { return nil },
		Update: func(row *abilityRecord) auth.Ability[abilityUser] {
			return func(_ context.Context, u *abilityUser) error {
				if row.Secret {
					return auth.DenyAsNotFound()
				}
				return auth.Allow(u.CanEdit)
			}
		},
	}
	lookupErr := errors.New("directory unavailable")
	resolve := func(_ context.Context, p flint.Principal) (*abilityUser, error) {
		switch p {
		case staff:
			return user, nil
		case (flint.Principal{Namespace: "staff", Subject: "offline"}):
			return user, lookupErr
		default:
			return nil, nil //nolint:nilnil // No account matches this principal.
		}
	}
	authorize := flint.AuthorizeModelFor(policy, resolve)
	// An ambient user cannot override a missing principal or failed lookup.
	ctx := auth.WithUser(t.Context(), user)
	for _, tc := range []struct {
		principal flint.Principal
		want      error
	}{
		{staff, nil},
		{flint.Principal{}, resource.ErrForbidden},
		{flint.Principal{Namespace: "staff", Subject: " "}, resource.ErrForbidden},
		{flint.Principal{Namespace: "other", Subject: staff.Subject}, resource.ErrForbidden},
		{flint.Principal{Namespace: "staff", Subject: "deleted"}, resource.ErrForbidden},
		{flint.Principal{Namespace: "staff", Subject: "offline"}, lookupErr},
	} {
		err := authorize(flint.WithPrincipal(ctx, tc.principal), resource.List, nil)
		if !errors.Is(err, tc.want) {
			t.Errorf("%+v: %v, want %v", tc.principal, err, tc.want)
		}
	}
	ctx = flint.WithPrincipal(ctx, staff)
	if err := flint.AuthorizeModelFor(policy, nil)(ctx, resource.List, nil); !errors.Is(err, resource.ErrForbidden) {
		t.Errorf("nil resolver: %v", err)
	}
	for _, op := range []resource.Operation{resource.Create, resource.Restore, resource.Update} {
		if err := authorize(ctx, op, nil); !errors.Is(err, resource.ErrForbidden) {
			t.Errorf("%s: %v", op, err)
		}
	}
	if err := authorize(ctx, resource.Update, &abilityRecord{}); !errors.Is(err, resource.ErrForbidden) {
		t.Errorf("denied update: %v", err)
	}
	if err := authorize(ctx, resource.Update, &abilityRecord{Secret: true}); !errors.Is(err, resource.ErrNotFound) {
		t.Errorf("hidden update: %v", err)
	}
}

type otherAbilityUser struct{ abilityUser }

func TestAuthorizeModelForDenialCauses(t *testing.T) {
	t.Parallel()
	ctx := flint.WithPrincipal(t.Context(), flint.Principal{Namespace: "staff", Subject: "42"})
	var nilDenial *auth.Denial
	for _, tc := range []struct {
		name string
		err  error
		want error
	}{
		{"typed nil", nilDenial, resource.ErrForbidden},
		{"wrapped", fmt.Errorf("hidden: %w", auth.DenyAsNotFound()), resource.ErrNotFound},
		{"joined denials", errors.Join(auth.Allow(false), auth.Allow(false)), resource.ErrForbidden},
		{"mixed", errors.Join(auth.DenyAsNotFound(), context.DeadlineExceeded), context.DeadlineExceeded},
		{"nested", fmt.Errorf("policy: %w", errors.Join(context.Canceled, auth.Allow(false))), context.Canceled},
	} {
		for _, fromResolver := range []bool{true, false} {
			policy := flint.ModelPolicy[abilityUser, abilityRecord]{List: func() auth.Ability[abilityUser] {
				return func(context.Context, *abilityUser) error { return tc.err }
			}}
			authorize := flint.AuthorizeModelFor(policy, func(context.Context, flint.Principal) (*abilityUser, error) {
				if fromResolver {
					return nil, tc.err
				}
				return &abilityUser{ID: "42"}, nil
			})
			err := authorize(ctx, resource.List, nil)
			if !errors.Is(err, tc.want) {
				t.Errorf("%s (resolver %v): want %v", tc.name, fromResolver, tc.want)
			}
			if errors.Is(tc.err, context.DeadlineExceeded) || errors.Is(tc.err, context.Canceled) {
				if !errors.Is(err, access.ErrUnavailable) {
					t.Errorf("%s (resolver %v): missing unavailable status", tc.name, fromResolver)
				}
			}
		}
	}
}

func TestAuthorizeGuard(t *testing.T) {
	t.Parallel()
	authorize := flint.AuthorizeModel(flint.ModelPolicy[abilityUser, abilityRecord]{List: viewReports})
	guest := flint.AuthorizeAbility[abilityUser](auth.GuestAbility[abilityUser](func(_ context.Context, user *abilityUser) error {
		return auth.Allow(user == nil)
	}))
	request := func(ctx context.Context) *web.Request {
		return web.NewRequest(httptest.NewRequestWithContext(ctx, http.MethodGet, "/admin", nil))
	}
	ctx := flint.WithPrincipal(t.Context(), flint.Principal{Namespace: "staff", Subject: "42"})
	user := abilityUser{ID: "42", CanView: true}
	for _, bad := range []context.Context{ctx, auth.WithUser(ctx, &otherAbilityUser{user})} {
		if err := authorize(bad, resource.List, nil); !errors.Is(err, resource.ErrForbidden) {
			t.Errorf("missing or wrong guard: %v", err)
		}
		if err := guest(request(bad)); !errors.Is(err, resource.ErrForbidden) {
			t.Errorf("missing or wrong guest guard: %v", err)
		}
	}
	if err := guest(request(auth.WithUser[abilityUser](ctx, nil))); err != nil {
		t.Errorf("guest guard: %v", err)
	}
	if err := authorize(auth.WithUser(ctx, &user), resource.List, nil); err != nil {
		t.Errorf("matching guard: %v", err)
	}
}

func TestAuthorizeModelForHTTPGoAndWorker(t *testing.T) {
	t.Parallel()
	var revoked atomic.Bool
	policy := flint.ModelPolicy[abilityUser, historyProduct]{List: viewReports, Export: viewReports}
	authorize := flint.AuthorizeModelFor(policy, func(_ context.Context, principal flint.Principal) (*abilityUser, error) {
		if principal.Namespace != "staff" || principal.Subject != "staff" || revoked.Load() {
			return nil, resource.ErrForbidden
		}
		return &abilityUser{ID: principal.Subject, CanView: true}, nil
	})
	h := operationFixtureWithPolicy(t, nil, "", nil, authorize)
	ctx := h.actor()
	h.client.Get("/backoffice/reports").AssertOK().AssertProp("total", 3)
	page, err := h.panel.Records().List(ctx, exportKey, resource.Query{Page: 1})
	if err != nil || page.Total != 3 {
		t.Fatalf("list: %v, total %d", err, page.Total)
	}
	run := func(key string, revoke bool) operations.Operation {
		t.Helper()
		op, err := h.panel.Operations().QueueExport(ctx, exportKey, operations.QueueExportRequest{
			IdempotencyKey: key, Request: operations.ExportRequest{Format: excel.CSV, RecordIDs: []string{"1"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		revoked.Store(revoke)
		h.client.Command("queue:work --stop-when-empty").AssertSuccessful()
		result, err := h.panel.Operations().Read(ctx, op.ID)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if ready := run("authorized", false); ready.Status != operations.Ready || ready.Rows != 1 {
		t.Fatalf("authorized export: %+v", ready)
	}
	if denied := run("revoked", true); denied.Status != operations.Failed || denied.Code != "forbidden" || denied.Rows != 0 {
		t.Fatalf("revoked export: %+v", denied)
	}
	if _, err := h.panel.Records().List(ctx, exportKey, resource.Query{}); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("revoked list: %v", err)
	}
	h.client.Get("/backoffice/reports").AssertStatus(http.StatusForbidden)
}
