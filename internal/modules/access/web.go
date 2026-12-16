package access

import (
	"context"
	"net/http"
	"time"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panelweb"
)

func (p *Service) BindWebAccess(r *web.Request, management bool, permission string) (*web.Request, error) {
	ctx := r.Context()
	principal, err := panelweb.VerifiedPrincipal(ctx)
	if err != nil {
		return r, err
	}
	if !management {
		bound, err := p.BindAccess(ctx, principal)
		return r.WithContext(bound), err
	}

	cfg := p.Config
	customAdmission := p.HasCustomAdmission()
	var admission admissionEvidence
	if customAdmission {
		admission, err = p.authorizeAdmission(ctx, p.snapshotView(principal), nil)
		if err != nil {
			return r, err
		}
	}
	// Management checks membership and access.manage on the authoritative source.
	ctx = context.WithValue(ctx, verifiedWebAccess{}, accessIdentity{p.State, principal})
	if r.Method == http.MethodPost && permission == "" {
		return r.WithContext(ctx), nil
	}
	observedAt := time.Now()
	snapshot, index, err := p.readAccess(ctx)
	if err != nil {
		return r, err
	}
	ctx = context.WithValue(ctx, authorizedAccessRead{}, snapshot)
	observation := Observation{Generation: index.Generation(), ObservedAt: observedAt}
	if cfg.MaxAge > 0 {
		observation.ValidUntil = observedAt.Add(cfg.MaxAge)
	}
	switch {
	case !customAdmission:
		admission = admissionEvidence{observation: observation, usedSnapshot: true}
	case admission.usedSnapshot:
		// Navigation may rely on both the admission snapshot and the
		// authoritative generation read for the management page.
		observation.ValidUntil = earlierTime(observation.ValidUntil, admission.observation.ValidUntil)
	}
	decision := Decision{
		owner: p.State, principal: principal,
		view: SnapshotView{
			index: index, registered: p.State.permissions, ownerPermissions: p.State.ownerPermissions,
			principal: principal, available: true, observation: observation,
		},
		admission: admission.observation, admissionUsedSnapshot: admission.usedSnapshot,
		policies: cfg.Policies, delegated: cfg.Delegated,
	}
	return r.WithContext(accesscheck.Bind(ctx, decision)), nil
}

func IsRoute(installed bool, route panelweb.Route) bool {
	if !installed {
		return false
	}
	if route.Destination == ID && route.Path == Path {
		return true
	}
	return route.Destination == AdministratorsID &&
		route.Path == AdministratorsPath &&
		(route.Page == AdministratorsPage || route.Page == AdministratorGridPage)
}
