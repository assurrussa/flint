package adminauth

import (
	"context"
	"crypto/rand"
	"net/http"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
)

// Match Laravel's single pending exchange per driver. The link intent must
// survive separately until its transaction checks the durable session.
func (h ssoHandler) socialKey() string { return "flint.admin.social." + h.provider.Key }

func (h ssoHandler) socialPath() string { return h.authPath("social/" + h.provider.Key + "/callback") }

func (h ssoHandler) socialBegin(r *web.Request) *web.Response {
	q := r.URL.Query()
	pending := ssoAttempt{Provider: h.provider.Key, Login: q.Get(attemptQuery), Link: q.Get("linkIntent")}
	if pending.Link != "" && (pending.Login != "" || h.activeSSOLink(r, pending.Link).ID == "") ||
		pending.Login != "" && h.loadAttempt(r, pending.Login).ID == "" {
		return web.Abort(http.StatusForbidden)
	}
	epoch, err := adminauth.SSOEpoch(r.Context(), h.provider.Key)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	pending.Epoch = epoch
	r.Session().Put(h.socialKey(), pending)
	return h.provider.social.Begin(r, h.socialPath())
}

func (h ssoHandler) socialCallback(r *web.Request) *web.Response {
	ctx := r.Context()
	pending, ok := r.Session().Value[ssoAttempt](h.socialKey())
	if !ok || pending.Provider != h.provider.Key || !adminauth.GuardSocialExchange(ctx, pending.Provider, pending.Epoch) {
		return web.Abort(http.StatusForbidden)
	}
	active, err := adminauth.ActiveSSOEpoch(ctx, h.provider.Key, pending.Epoch)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	if !active {
		return web.Abort(http.StatusForbidden)
	}
	identity, err := h.provider.social.Finish(r, h.socialPath())
	if err != nil {
		h.auditSSO(ctx, r, 0, "denied")
		return web.Abort(http.StatusForbidden)
	}
	r.Session().Forget(h.socialKey())
	proof := SSOProof{
		Issuer: identity.Source, Subject: identity.Subject, MFA: identity.MFA, Login: rand.Text(),
		Deadline: date.Now(r).Add(2 * time.Hour),
	}
	if pending.Link != "" {
		intent := h.activeSSOLink(r, pending.Link)
		if intent.ID == "" {
			return web.Abort(http.StatusForbidden)
		}
		proof.ReturnPath = pending.target()
		r.Session().Forget(h.intentKey())
		if _, err := h.completeSSOLink(r, intent, proof); err != nil {
			return web.Abort(http.StatusForbidden)
		}
		return Redirect(h.authPath("account"))
	}
	attempt := h.loadAttempt(r, pending.Login)
	if pending.Login != "" && attempt.ID == "" {
		return web.Abort(http.StatusForbidden)
	}
	binding := ssoSession{SSOProof: proof, Provider: h.provider.Key, Epoch: pending.Epoch, Social: true}
	return h.socialSignIn(r, binding, attempt)
}

func (h ssoHandler) socialSignIn(r *web.Request, binding ssoSession, attempt loginAttempt) *web.Response {
	ctx := r.Context()
	link, err := adminauth.FindSSOLink(ctx, binding.Issuer, binding.Subject)
	if db.IsNotFound(err) || err == nil && link.ProviderKey != binding.Provider {
		h.auditSSO(ctx, r, 0, "unlinked")
		return web.Abort(http.StatusForbidden)
	}
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	a, err := adminauth.Find(ctx, link.AccountID)
	if err != nil {
		return authFailure(r, err)
	}
	if err := h.independentAdmission(r, a.ID); err != nil {
		return web.Abort(adminAdmissionStatus(err))
	}
	if !binding.MFA && h.config.Security.MFAOn() {
		if response := h.socialFactor(r, a, binding, attempt); response != nil {
			return response
		}
	}
	if err := adminauth.Audit(ctx, a.ID, "social_login", "identified"); err != nil {
		return authFailure(r, err)
	}
	target := h.finishLogin(r, a, binding.MFA, false, attempt)
	r.Session().Put(ssoSessionKey, binding)
	return Redirect(target)
}

func (p method) socialValid(ctx context.Context, b ssoSession, id int64) (bool, error) {
	if !b.Social || p.social == nil || b.Provider != p.Key || !date.Now(ctx).Before(b.Deadline) {
		return false, nil
	}
	_, source := p.social.Settings(ctx, "")
	if b.Issuer != source {
		return false, nil
	}
	link, err := adminauth.FindSSOLink(ctx, b.Issuer, b.Subject)
	if db.IsNotFound(err) {
		return false, nil
	}
	return err == nil && link.AccountID == id && link.ProviderKey == p.Key, err
}

func (h *Handler) pendingSocialValid(r *web.Request, p pendingFactor) bool {
	b := *p.Social
	method, ok := h.config.Providers.lookup(b.Provider)
	if !ok {
		return false
	}
	ctx := r.Context()
	active, err := adminauth.ActiveSSOEpoch(ctx, b.Provider, b.Epoch)
	if !active || err != nil {
		return false
	}
	valid, err := method.socialValid(ctx, b, p.Account.ID)
	return valid && err == nil && h.independentAdmission(r, p.Account.ID) == nil
}

func (h ssoHandler) socialFactor(r *web.Request, a adminauth.Account, binding ssoSession, attempt loginAttempt) *web.Response {
	s := h.config.Security
	ctx := r.Context()
	factor, err := adminauth.ReadFactor(ctx, a.ID)
	if err != nil {
		return authFailure(r, err)
	}
	if factor.NeedsVerification(s) {
		if !factor.Allowed(s) {
			return h.adminLoginPage(r, "Sign in with your password and set up a second factor.", http.StatusForbidden)
		}
		p, err := startPending(r, a, factorLoginMode)
		if err != nil {
			return authFailure(r, err)
		}
		p.Social, p.Kind, p.ReturnAttempt = &binding, factor.Kind, attempt
		r.Session().Put(pendingKey, p)
		return Redirect(h.authPath("factor"))
	}
	return nil
}
