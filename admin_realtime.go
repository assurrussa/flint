package flint

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/session"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

// IndependentRealtimeSession is an observation of a server-side Flint session.
// SessionRef is for a trusted authorization service. Keep it out of browser responses.
type IndependentRealtimeSession struct {
	Principal  Principal
	SessionRef string
	ObservedAt time.Time
	ExpiresAt  time.Time
}

// IndependentSessionMiddleware loads the separate Flint cookie and checks its
// CSRF token on a bare HTTP route beneath BasePath, such as its broadcasting/auth route.
func (p *Panel) IndependentSessionMiddleware(r *web.Request, next web.Next) *web.Response {
	if !strings.HasPrefix(r.URL.EscapedPath(), strings.TrimSuffix(p.config.BasePath, "/")+"/") {
		return web.Abort(http.StatusNotFound)
	}
	ctx, err := p.independentRealtimeContext(r.Context())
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
func (p *Panel) IndependentRealtimeIdentity(r *web.Request) (IndependentRealtimeSession, error) {
	if !panelweb.HasServerSession(r) || !r.HasSession() || !session.ValidID(r.Session().ID()) {
		return IndependentRealtimeSession{}, resource.ErrForbidden
	}
	ctx, err := p.independentRealtimeContext(r.Context())
	if err != nil {
		return IndependentRealtimeSession{}, err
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
func (p *Panel) ReadIndependentRealtimeSession(
	ctx context.Context, reference string,
) (IndependentRealtimeSession, error) {
	ctx, err := p.independentRealtimeContext(ctx)
	if err != nil {
		return IndependentRealtimeSession{}, err
	}
	id, ok := strings.CutPrefix(reference, realtimeSessionRef(ctx, ""))
	if !ok || !session.ValidID(id) {
		return IndependentRealtimeSession{}, resource.ErrForbidden
	}
	return p.readIndependentRealtimeSession(ctx, id)
}

func (p *Panel) independentRealtimeContext(ctx context.Context) (context.Context, error) {
	if !p.config.IndependentAuth {
		return nil, resource.ErrForbidden
	}
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return nil, ErrPanelNotRegistered
	}
	ctx = panelstore.WithPrefix(ctx, ops.prefix)
	return adminauth.WithSessionCookie(ctx, ops.adminSessionCookie), nil
}

func realtimeSessionRef(ctx context.Context, id string) string {
	return "flint-session:" + panelstore.Table(ctx, panelstore.AdminSessions) + ":" + id
}

func (p *Panel) readIndependentRealtimeSession(ctx context.Context, id string) (IndependentRealtimeSession, error) {
	observed := date.Now(ctx)
	current, deadline, err := adminauth.ReadRealtimeSession(ctx, id)
	if errors.Is(err, adminauth.ErrInvalid) {
		return IndependentRealtimeSession{}, resource.ErrForbidden
	}
	if err != nil {
		return IndependentRealtimeSession{}, errors.Join(ErrAccessUnavailable, err)
	}
	account, err := realtimeSessionAccount(ctx, current)
	if err != nil {
		return IndependentRealtimeSession{}, err
	}
	mfa, _ := current.Value[bool](adminMFAKey)
	sso := current.Exists(ssoSessionKey)
	if err := p.checkRealtimeMFA(ctx, account, sso, mfa); err != nil {
		return IndependentRealtimeSession{}, err
	}
	if sso {
		deadline, err = p.realtimeSSODeadline(ctx, current, account, deadline)
		if err != nil {
			return IndependentRealtimeSession{}, err
		}
	}
	if !date.Now(ctx).Before(deadline) {
		return IndependentRealtimeSession{}, resource.ErrForbidden
	}
	return IndependentRealtimeSession{
		Principal:  Principal{Namespace: panel.AdminNamespace, Subject: strconv.FormatInt(account.ID, 10)},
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
		return adminauth.Account{}, errors.Join(ErrAccessUnavailable, err)
	}
	version, _ := current.Value[int64](adminVersionKey)
	if version != account.SecurityVersion {
		return adminauth.Account{}, resource.ErrForbidden
	}
	return account, nil
}

func (p *Panel) renewRealtimeSSO(r *web.Request, id string) (IndependentRealtimeSession, error) {
	renew := func(current *session.Session) (SSOProof, error) {
		account, err := realtimeSessionAccount(r.Context(), current)
		if err != nil {
			return SSOProof{}, err
		}
		binding, ok := current.Value[SSOProof](ssoSessionKey)
		if !ok {
			return SSOProof{}, resource.ErrForbidden
		}
		proof, allowed, err := verifySSOProof(r, p.config.AdminSSO, p.config.AdminSecurity.MFA, account.ID, binding)
		if err != nil {
			return SSOProof{}, err
		}
		if !allowed || !date.Now(r.Context()).Before(proof.Deadline) {
			return SSOProof{}, resource.ErrForbidden
		}
		return proof, nil
	}
	proof, err := adminauth.RefreshRealtimeBinding(r.Context(), id, ssoSessionKey, renew)
	if errors.Is(err, adminauth.ErrInvalid) || errors.Is(err, resource.ErrForbidden) {
		return IndependentRealtimeSession{}, resource.ErrForbidden
	}
	if err != nil {
		return IndependentRealtimeSession{}, errors.Join(ErrAccessUnavailable, err)
	}
	r.Session().Put(ssoSessionKey, proof)
	return p.readIndependentRealtimeSession(r.Context(), id)
}

func (p *Panel) checkRealtimeMFA(ctx context.Context, account adminauth.Account, sso, verified bool) error {
	if verified {
		return nil
	}
	needed := p.config.AdminSecurity.MFA == MFARequired
	if !sso {
		var err error
		needed, err = adminauth.RequiresSessionMFA(ctx, p.config.AdminSecurity, account.ID)
		if err != nil {
			return errors.Join(ErrAccessUnavailable, err)
		}
	}
	if needed {
		return resource.ErrForbidden
	}
	return nil
}

func (p *Panel) realtimeSSODeadline(
	ctx context.Context, current *session.Session, account adminauth.Account, deadline time.Time,
) (time.Time, error) {
	proof, ok := current.Value[SSOProof](ssoSessionKey)
	if !ok || p.config.AdminSSO == nil || proof.Deadline.IsZero() || !date.Now(ctx).Before(proof.Deadline) {
		return time.Time{}, resource.ErrForbidden
	}
	if err := p.config.AdminSSO.Check(ctx, proof); err != nil {
		if errors.Is(err, ErrSSOUnavailable) {
			return time.Time{}, errors.Join(ErrAccessUnavailable, err)
		}
		return time.Time{}, resource.ErrForbidden
	}
	link, err := adminauth.FindSSOLink(ctx, proof.Issuer, proof.Subject)
	if db.IsNotFound(err) || err == nil && link.AccountID != account.ID {
		return time.Time{}, resource.ErrForbidden
	}
	if err != nil {
		return time.Time{}, errors.Join(ErrAccessUnavailable, err)
	}
	if proof.Deadline.Before(deadline) {
		return proof.Deadline, nil
	}
	return deadline, nil
}
