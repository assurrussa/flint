package adminauth

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/session"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

// RealtimeSession is an observation of a server-side Flint session.
// SessionRef is for a trusted authorization service. Keep it out of browser responses.
type RealtimeSession struct {
	Principal  panel.Principal
	SessionRef string
	ObservedAt time.Time
	ExpiresAt  time.Time
}

// IndependentSessionMiddleware loads the separate Flint cookie and checks its
// CSRF token on a bare HTTP route beneath BasePath, such as its broadcasting/auth route.
func (p *Service) IndependentSessionMiddleware(r *web.Request, next web.Next) *web.Response {
	if !strings.HasPrefix(r.URL.EscapedPath(), strings.TrimSuffix(p.config.BasePath, "/")+"/") {
		return web.Abort(http.StatusNotFound)
	}
	ctx, err := p.host.RealtimeContext(r.Context())
	if errors.Is(err, resource.ErrForbidden) {
		return web.Abort(http.StatusForbidden)
	}
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	r = r.WithContext(panelweb.WithBasePath(ctx, p.config.BasePath))
	return privateAdminResponse(r, func(request *web.Request) *web.Response {
		return adminauth.BackgroundSessions(request, func(current *web.Request) *web.Response {
			return adminauth.CSRF(current, next)
		})
	})
}

// IndependentRealtimeIdentity admits only durable sessions loaded by Flint's
// middleware. A pending MFA session and a Laravel host session both deny.
func (p *Service) IndependentRealtimeIdentity(r *web.Request) (RealtimeSession, error) {
	if !panelweb.HasServerSession(r) || !r.HasSession() || !session.ValidID(r.Session().ID()) {
		return RealtimeSession{}, resource.ErrForbidden
	}
	ctx, err := p.host.RealtimeContext(r.Context())
	if err != nil {
		return RealtimeSession{}, err
	}
	id := r.Session().ID()
	current, err := p.readIndependentRealtimeSession(ctx, id)
	if errors.Is(err, resource.ErrForbidden) && r.Session().Exists(ssoSessionKey) {
		// A valid browser has the provider cookie needed for renewal. Delivery
		// sees only the signed proof that was saved before granting the channel.
		return p.renewRealtimeSSO(r.WithContext(ctx), id)
	}
	return current, err
}

// ReadIndependentRealtimeSession checks a previous binding using the writer
// database and the caller's registered Laravel application context.
func (p *Service) ReadIndependentRealtimeSession(
	ctx context.Context, reference string,
) (RealtimeSession, error) {
	ctx, err := p.host.RealtimeContext(ctx)
	if err != nil {
		return RealtimeSession{}, err
	}
	id, ok := strings.CutPrefix(reference, realtimeSessionRef(ctx, ""))
	if !ok || !session.ValidID(id) {
		return RealtimeSession{}, resource.ErrForbidden
	}
	return p.readIndependentRealtimeSession(ctx, id)
}

func realtimeSessionRef(ctx context.Context, id string) string {
	return "flint-session:" + panelstore.Table(ctx, panelstore.AdminSessions) + ":" + id
}

func (p *Service) readIndependentRealtimeSession(ctx context.Context, id string) (RealtimeSession, error) {
	observed := date.Now(ctx)
	current, deadline, err := adminauth.ReadRealtimeSession(ctx, id)
	if errors.Is(err, adminauth.ErrInvalid) {
		return RealtimeSession{}, resource.ErrForbidden
	}
	if err != nil {
		return RealtimeSession{}, errors.Join(rbac.ErrUnavailable, err)
	}
	account, err := realtimeSessionAccount(ctx, current)
	if err != nil {
		return RealtimeSession{}, err
	}
	mfa, _ := current.Value[bool](adminMFAKey)
	sso := current.Exists(ssoSessionKey)
	binding, _ := current.Value[ssoSession](ssoSessionKey)
	if err := p.checkRealtimeMFA(ctx, account, sso && !binding.Social, mfa); err != nil {
		return RealtimeSession{}, err
	}
	if sso {
		deadline, err = p.realtimeSSODeadline(ctx, current, account, deadline)
		if err != nil {
			return RealtimeSession{}, err
		}
	}
	if !date.Now(ctx).Before(deadline) {
		return RealtimeSession{}, resource.ErrForbidden
	}
	return RealtimeSession{
		Principal:  panel.Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(account.ID, 10)},
		SessionRef: realtimeSessionRef(ctx, id), ObservedAt: observed, ExpiresAt: deadline,
	}, nil
}

func realtimeSessionAccount(ctx context.Context, current *session.Session) (adminauth.Account, error) {
	if current.Exists(pendingKey) {
		return adminauth.Account{}, resource.ErrForbidden
	}
	subject, _ := current.Value[string](session.UserIDKey)
	accountID, err := strconv.ParseInt(subject, 10, 64)
	if err != nil || accountID <= 0 {
		return adminauth.Account{}, resource.ErrForbidden
	}
	account, err := adminauth.Find(ctx, accountID)
	if db.IsNotFound(err) {
		return adminauth.Account{}, resource.ErrForbidden
	}
	if err != nil {
		return adminauth.Account{}, errors.Join(rbac.ErrUnavailable, err)
	}
	version, _ := current.Value[int64](adminVersionKey)
	if version != account.SecurityVersion {
		return adminauth.Account{}, resource.ErrForbidden
	}
	return account, nil
}

func (p *Service) renewRealtimeSSO(r *web.Request, id string) (RealtimeSession, error) {
	renew := func(current *session.Session) (ssoSession, error) {
		account, err := realtimeSessionAccount(r.Context(), current)
		if err != nil {
			return ssoSession{}, err
		}
		binding, ok := current.Value[ssoSession](ssoSessionKey)
		if !ok {
			return ssoSession{}, resource.ErrForbidden
		}
		proof, allowed, err := verifySSOProof(r, p.config.Providers, p.config.Security.MFA, account.ID, binding)
		if err != nil {
			return ssoSession{}, err
		}
		if !allowed || !date.Now(r.Context()).Before(proof.Deadline) {
			return ssoSession{}, resource.ErrForbidden
		}
		return proof, nil
	}
	proof, err := adminauth.RefreshRealtimeBinding(r.Context(), id, ssoSessionKey, renew)
	if errors.Is(err, adminauth.ErrInvalid) || errors.Is(err, resource.ErrForbidden) {
		return RealtimeSession{}, resource.ErrForbidden
	}
	if err != nil {
		return RealtimeSession{}, errors.Join(rbac.ErrUnavailable, err)
	}
	r.Session().Put(ssoSessionKey, proof)
	return p.readIndependentRealtimeSession(r.Context(), id)
}

func (p *Service) checkRealtimeMFA(ctx context.Context, account adminauth.Account, sso, verified bool) error {
	if account.NeedsEmail(p.config.Security) {
		return resource.ErrForbidden
	}
	if verified {
		return nil
	}
	needed := p.config.Security.MFA == MFARequired
	if !sso {
		var err error
		needed, err = adminauth.RequiresSessionMFA(ctx, p.config.Security, account.ID)
		if err != nil {
			return errors.Join(rbac.ErrUnavailable, err)
		}
	}
	if needed {
		return resource.ErrForbidden
	}
	return nil
}

func (p *Service) realtimeSSODeadline(
	ctx context.Context, current *session.Session, account adminauth.Account, deadline time.Time,
) (time.Time, error) {
	proof, ok := current.Value[ssoSession](ssoSessionKey)
	provider, enabled := p.config.Providers.lookup(proof.Provider)
	if !ok || !enabled || proof.Deadline.IsZero() || !date.Now(ctx).Before(proof.Deadline) {
		return time.Time{}, resource.ErrForbidden
	}
	active, err := adminauth.ActiveSSOEpoch(ctx, proof.Provider, proof.Epoch)
	if err != nil {
		return time.Time{}, errors.Join(rbac.ErrUnavailable, err)
	}
	if !active {
		return time.Time{}, resource.ErrForbidden
	}
	if proof.Social || provider.social != nil {
		ok, err := provider.socialValid(ctx, proof, account.ID)
		if err != nil {
			return time.Time{}, errors.Join(rbac.ErrUnavailable, err)
		}
		if !ok {
			return time.Time{}, resource.ErrForbidden
		}
		if proof.Deadline.Before(deadline) {
			deadline = proof.Deadline
		}
		return deadline, nil
	}
	if err := provider.Adapter.Check(ctx, proof.SSOProof); err != nil {
		if errors.Is(err, ErrSSOUnavailable) {
			return time.Time{}, errors.Join(rbac.ErrUnavailable, err)
		}
		return time.Time{}, resource.ErrForbidden
	}
	link, err := adminauth.FindSSOLink(ctx, proof.Issuer, proof.Subject)
	if db.IsNotFound(err) || err == nil && (link.AccountID != account.ID || link.ProviderKey != proof.Provider) {
		return time.Time{}, resource.ErrForbidden
	}
	if err != nil {
		return time.Time{}, errors.Join(rbac.ErrUnavailable, err)
	}
	if proof.Deadline.Before(deadline) {
		return proof.Deadline, nil
	}
	return deadline, nil
}
