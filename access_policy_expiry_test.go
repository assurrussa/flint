//nolint:testpackage // Exercise the expiry window within a pinned policy view.
package flint

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbaccache"
	"github.com/assurrussa/flint/resource"
)

func TestSnapshotViewRejectsReadAtExpiry(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		view := freshPolicyView(t)
		time.Sleep(time.Second)
		if _, err := view.Member(); !errors.Is(err, ErrAccessUnavailable) {
			t.Fatalf("snapshot read at its deadline: got %v, want ErrAccessUnavailable", err)
		}
	})
}

func TestSnapshotBasedAdmissionCannotFinishAfterExpiry(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		view := freshPolicyView(t)
		panel := New(Config{}, Access(AccessConfig{Headless: true, Policies: &AccessPolicies{
			Admission: func(_ context.Context, _ AdmissionRequest, snapshot SnapshotView) (AdmissionDecision, error) {
				member, err := snapshot.Member()
				time.Sleep(time.Second)
				return AdmissionDecision{Allowed: member}, err
			},
		}}))
		if _, err := panel.authorizeAdmission(t.Context(), view, nil); !errors.Is(err, ErrAccessUnavailable) {
			t.Fatalf("snapshot-based admission after expiry: got %v, want ErrAccessUnavailable", err)
		}
	})
}

func TestSnapshotBasedGrantCannotFinishAfterExpiry(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		view := freshPolicyView(t)
		decision := accessDecision{view: view, principal: view.principal}
		policy := func(_ context.Context, _ AccessRequest, snapshot SnapshotView) (AccessDecision, error) {
			member, err := snapshot.Member()
			if err != nil || !member {
				return AccessDecision{}, err
			}
			time.Sleep(time.Second)
			return AccessDecision{Mode: AccessAll}, nil
		}
		_, _, err := decision.customGrant(t.Context(), policy, AccessRequest{Permission: "orders.view"})
		if !errors.Is(err, ErrAccessUnavailable) {
			t.Fatalf("snapshot-based grant after expiry: got %v, want ErrAccessUnavailable", err)
		}
		autonomous := func(context.Context, AccessRequest, SnapshotView) (AccessDecision, error) {
			return AccessDecision{Mode: AccessAll}, nil
		}
		grants, _, err := decision.customGrant(t.Context(), autonomous, AccessRequest{Permission: "orders.view"})
		if err != nil || len(grants) != 1 || !grants[0].Global() {
			t.Fatalf("autonomous grant with expired snapshot: got %v, %v; want a global grant", grants, err)
		}
	})
}

func TestPolicyDenialRequiresFreshSnapshotEvidence(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		useSnapshot bool
		policyErr   error
		wantErr     error
	}{
		{name: "snapshot denied", useSnapshot: true, wantErr: ErrAccessUnavailable},
		{name: "snapshot denied with error", useSnapshot: true, policyErr: resource.ErrForbidden, wantErr: ErrAccessUnavailable},
		{name: "snapshot unauthenticated", useSnapshot: true, policyErr: ErrUnauthenticated, wantErr: ErrAccessUnavailable},
		{name: "autonomous denied", wantErr: resource.ErrForbidden},
		{name: "autonomous denied with error", policyErr: resource.ErrForbidden, wantErr: resource.ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				view := freshPolicyView(t)
				matches := func(err error) bool {
					// The gateway must see an unavailable source without a denial cause.
					return errors.Is(err, tc.wantErr) && (!tc.useSnapshot || !errors.Is(err, tc.policyErr))
				}
				deny := func(snapshot SnapshotView) error {
					if tc.useSnapshot {
						if _, err := snapshot.Grants("orders.view"); err != nil {
							t.Fatal(err)
						}
					}
					time.Sleep(time.Second)
					return tc.policyErr
				}
				panel := New(Config{}, Access(AccessConfig{Headless: true, Policies: &AccessPolicies{
					Admission: func(_ context.Context, _ AdmissionRequest, snapshot SnapshotView) (AdmissionDecision, error) {
						return AdmissionDecision{}, deny(snapshot)
					},
				}}))
				if _, err := panel.authorizeAdmission(t.Context(), view, nil); !matches(err) {
					t.Errorf("admission denial: got %v, want %v", err, tc.wantErr)
				}

				view = freshPolicyView(t)
				decision := accessDecision{
					view: view, principal: view.principal,
					policies: &AccessPolicies{Default: func(_ context.Context, _ AccessRequest, snapshot SnapshotView) (AccessDecision, error) {
						return AccessDecision{}, deny(snapshot)
					}},
				}
				if err := decision.Check(t.Context(), "orders.view"); !matches(err) {
					t.Errorf("business denial: got %v, want %v", err, tc.wantErr)
				}
			})
		})
	}
}

func TestDelegatedGrantCannotFinishAfterMembershipExpires(t *testing.T) {
	t.Parallel()
	const permission = "orders.view"
	for _, operation := range []struct {
		name string
		call func(context.Context, accessDecision) error
	}{
		{name: "check", call: func(ctx context.Context, decision accessDecision) error {
			return decision.Check(ctx, permission)
		}},
		{name: "query", call: func(ctx context.Context, decision accessDecision) error {
			_, err := decision.Grants(ctx, permission)
			return err
		}},
	} {
		t.Run(operation.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				view := freshPolicyView(t)
				decision := accessDecision{view: view, principal: view.principal, delegated: map[string]AccessPolicy{
					permission: func(context.Context, Principal) ([]ScopeRef, error) {
						time.Sleep(time.Second)
						return []ScopeRef{{}}, nil
					},
				}}
				if err := operation.call(t.Context(), decision); !errors.Is(err, ErrAccessUnavailable) {
					t.Fatalf("delegated grant after membership expiry: got %v, want ErrAccessUnavailable", err)
				}
			})
		})
	}
}

func TestDelegatedDenialCannotFinishAfterMembershipExpires(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const permission = "orders.view"
		view := freshPolicyView(t)
		decision := accessDecision{view: view, principal: view.principal, delegated: map[string]AccessPolicy{
			permission: func(context.Context, Principal) ([]ScopeRef, error) {
				time.Sleep(time.Second)
				return nil, ErrAccessDenied
			},
		}}
		if _, err := decision.Grants(t.Context(), permission); !errors.Is(err, ErrAccessUnavailable) {
			t.Fatalf("delegated denial after membership expiry: got %v, want ErrAccessUnavailable", err)
		}
	})
}

type policyExpirySource AccessSnapshot

func (s policyExpirySource) Load(context.Context) (AccessSnapshot, error) {
	return AccessSnapshot(s), nil
}

func TestBusinessGrantPreservesAdmissionFreshness(t *testing.T) {
	t.Parallel()
	typedMember := func(_ context.Context, _ AdmissionRequest, view SnapshotView) (AdmissionDecision, error) {
		member, err := view.Member()
		return AdmissionDecision{Allowed: member}, err
	}
	autonomousAdmission := func(context.Context, AdmissionRequest, SnapshotView) (AdmissionDecision, error) {
		return AdmissionDecision{Allowed: true}, nil
	}
	cases := []struct {
		name      string
		admission func(context.Context, AdmissionRequest, SnapshotView) (AdmissionDecision, error)
		intent    AccessIntent
		wantErr   error
	}{
		{name: "default membership protects direct checks", intent: AccessCheck, wantErr: ErrAccessUnavailable},
		{
			name: "typed membership protects list scopes", admission: typedMember,
			intent: AccessQueryGrants, wantErr: ErrAccessUnavailable,
		},
		{name: "fully autonomous policy", admission: autonomousAdmission, intent: AccessQueryGrants},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				principal := Principal{Namespace: "staff", Subject: "operator"}
				const permission = "orders.view"
				panel := New(Config{}, Access(AccessConfig{Headless: true, Policies: &AccessPolicies{
					Admission: tc.admission,
					Default: func(context.Context, AccessRequest, SnapshotView) (AccessDecision, error) {
						time.Sleep(time.Second)
						return AccessDecision{Mode: AccessAll}, nil
					},
				}}))
				cache, err := rbaccache.Start(t.Context(), policyExpirySource{
					Generation: 2, Members: []Principal{principal},
				}, rbaccache.Options{RefreshInterval: time.Hour, MaxAge: time.Second})
				if err != nil {
					t.Fatal(err)
				}
				defer cache.Close()
				if err := cache.WaitReady(t.Context()); err != nil {
					t.Fatal(err)
				}
				operations := &panelOperations{}
				operations.access.Store(&accessRuntime{cache: cache, lifetime: t.Context().Done()})
				panel.operations.Store(operations)

				decision, err := panel.accessFor(t.Context(), principal, nil)
				if err != nil {
					t.Fatal(err)
				}
				switch tc.intent {
				case AccessCheck:
					err = decision.Check(t.Context(), permission)
				case AccessQueryGrants:
					_, err = decision.Grants(t.Context(), permission)
				}
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("policy completing at admission deadline: got %v, want %v", err, tc.wantErr)
				}
			})
		})
	}
}

func freshPolicyView(t *testing.T) SnapshotView {
	t.Helper()
	principal := Principal{Namespace: "staff", Subject: "operator"}
	index, err := rbac.NewIndex(AccessSnapshot{Generation: 2, Members: []Principal{principal}})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	return SnapshotView{
		index: index, principal: principal, available: true,
		observation: AccessObservation{Generation: index.Generation(), ObservedAt: now, ValidUntil: now.Add(time.Second)},
	}
}
