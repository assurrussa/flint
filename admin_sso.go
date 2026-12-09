package flint

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/session"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
)

// AdminSSO is the explicit browser identity integration for IndependentAuth.
type AdminSSO interface {
	Validate(origin string, requireMFA bool) error
	Migrations() []db.Migration
	Ready(ctx context.Context) error
	FactorSettingsURL() string
	Prepare(w http.ResponseWriter, r *http.Request) string
	Begin(w http.ResponseWriter, r *http.Request, fresh bool)
	Callback(w http.ResponseWriter, r *http.Request) (SSOProof, error)
	Verify(r *http.Request) (SSOProof, error)
	Check(ctx context.Context, proof SSOProof) error
	Discard(ctx context.Context, proof SSOProof) error
}

// AdminSSOWithCallback is supported by providers that can move their browser
// callback route when the panel is mounted away from /admin.
type AdminSSOWithCallback interface {
	AdminSSO
	ValidateCallback(origin, callbackPath string, requireMFA bool) error
}

// AdminSSOCallbackPath returns the browser callback route for this panel.
func (p *Panel) AdminSSOCallbackPath() string { return p.URL(ssoCallbackRoute) }

// SSOProof contains verified identity and the provider session ownership fence.
// Transient carries provider-owned callback state and is excluded from sessions.
type SSOProof struct {
	Issuer, Subject, ReturnPath, Login, Binding string
	Transient                                   any `json:"-"`
	MFA                                         bool
	Deadline                                    time.Time
}

var (
	ErrSSOMFA         = errors.New("flint SSO: provider MFA required")
	ErrSSOUnavailable = errors.New("flint SSO: provider unavailable")
)

const (
	ssoIntentKey      = "flint.admin.sso_intent"
	ssoGuestNoticeKey = "flint.admin.sso_guest_notice"
	ssoSessionKey     = adminauth.SSOSessionKey
	ssoSignInFlow     = "sign-in"
	ssoCallbackRoute  = "/auth/sso/callback"
	AdminSSOCallback  = panelPath + ssoCallbackRoute
)

type ssoIntent struct {
	ID, StateHash string
	Account       adminauth.Account
	Expires       int64
}

type ssoGuestNotice struct {
	Status  int
	Attempt string
	Link    string
}

const ssoCSRFField = "csrf"

type ssoForm struct {
	CSRF       string `json:"csrf"`
	Fresh      string `json:"fresh"`
	Attempt    string `json:"attempt"`
	Flow       string `json:"flow"`
	LinkIntent string `json:"linkIntent"`
}

func (p *Panel) ReadyAdminSSO(ctx context.Context) error {
	if p.config.AdminSSO == nil {
		return nil
	}
	return p.config.AdminSSO.Ready(ctx)
}

func (h *panelHandler) registerAdminSSO(group *routing.Router) {
	if h.config.AdminSSO == nil {
		return
	}
	h.securityRoute(group, "sso", h.ssoPage, h.ssoBegin)
	group.Get(ssoCallbackRoute, h.ssoCallback).Name("flint.admin.sso.callback")
}

type ssoResponse struct {
	header http.Header
	body   bytes.Buffer
	status int
}

func newSSOResponse() *ssoResponse         { return &ssoResponse{header: make(http.Header)} }
func (w *ssoResponse) Header() http.Header { return w.header }
func (w *ssoResponse) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *ssoResponse) Write(p []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.body.Write(p)
}

func (w *ssoResponse) response(r *web.Response) *web.Response {
	if r == nil {
		status := w.status
		if status == 0 {
			status = http.StatusServiceUnavailable
		}
		r = web.Text(w.body.String()).WithStatus(status)
	}
	for _, key := range []string{
		"Set-Cookie", "Location", "Referrer-Policy",
		"Content-Security-Policy", "X-Content-Type-Options", "Retry-After",
	} {
		if value := w.header.Values(key); len(value) > 0 {
			r.Header[key] = value
		}
	}
	return r
}

func (w *ssoResponse) preparedPage(r *web.Response) *web.Response {
	// A successful prepare supplies the browser cookie to Flint's own page.
	// The provider's response policy applies when serving its own response.
	for _, cookie := range w.header.Values("Set-Cookie") {
		r.Header.Add("Set-Cookie", cookie)
	}
	return r
}

func (h *panelHandler) ssoPage(r *web.Request) *web.Response {
	if notice, ok := r.Session().Pull[ssoGuestNotice](ssoGuestNoticeKey); ok {
		return h.renderSSOGuestNotice(r, notice)
	}
	query := r.URL.Query()
	requestedLink := query.Get("linkIntent")
	intent := activeSSOLink(r, requestedLink)
	if requestedLink != "" && intent.ID == "" {
		return authRedirect(h.authPath("account"))
	}
	w := newSSOResponse()
	csrf := h.config.AdminSSO.Prepare(w, r.Request)
	if csrf == "" {
		return w.response(nil)
	}
	attempt := h.loadAttempt(r, query.Get(attemptQuery))
	return w.preparedPage(authPage(r, "Sign in with AuthHub", map[string]any{
		"SSO": true, "SSOAttempt": attempt.ID, viewAction: h.authPath("sso"), "SSOCSRF": csrf, "SSOFresh": query.Get("fresh") == "1",
		"SSOSettings": h.config.AdminSSO.FactorSettingsURL(), "SSOLinkIntent": intent.ID, viewLogin: true,
	}, http.StatusOK))
}

func (h *panelHandler) ssoBegin(r *web.Request) *web.Response {
	var f ssoForm
	if err := r.BindInto(&f); err != nil || f.CSRF == "" {
		return authFailure(r, adminauth.ErrInvalid)
	}
	intent := activeSSOLink(r, f.LinkIntent)
	target := "/"
	var attempt loginAttempt
	if f.LinkIntent != "" {
		if intent.ID == "" || f.Flow == ssoSignInFlow {
			return authFailure(r, adminauth.ErrInvalid)
		}
		target = ssoIntentReturn(intent.ID)
	} else {
		attempt = h.loadAttempt(r, f.Attempt)
		if attempt.ID != "" {
			target = ssoLoginReturn(attempt.ID)
		}
	}
	if err := closeRequestBody(r.Request); err != nil {
		return authFailure(r, err)
	}
	values := url.Values{ssoCSRFField: {f.CSRF}, "return": {target}}
	httpRequest := r.Clone(r.Context())
	httpRequest.Body = http.NoBody
	httpRequest.Form, httpRequest.PostForm = values, values
	w := newSSOResponse()
	h.config.AdminSSO.Begin(w, httpRequest, f.Fresh == "1")
	if w.status >= http.StatusMultipleChoices && w.status < http.StatusBadRequest {
		rememberSSORedirect(r, attempt.ID, intent, w.header.Get("Location"))
	}
	return w.response(nil)
}

func activeSSOLink(r *web.Request, id string) ssoIntent {
	intent, _ := r.Session().Value[ssoIntent](ssoIntentKey)
	if id != "" && id == intent.ID && intent.Expires > date.Now(r).Unix() {
		return intent
	}
	return ssoIntent{}
}

func rememberSSORedirect(r *web.Request, attempt string, intent ssoIntent, location string) {
	redirect, err := url.Parse(location)
	if err != nil {
		return
	}
	hash := loginStateHash(redirect.Query().Get("state"))
	if intent.ID != "" {
		intent.StateHash = hash
		r.Session().Put(ssoIntentKey, intent)
	} else {
		trackAttemptState(r, attempt, hash)
	}
}

func closeRequestBody(r *http.Request) error {
	if r.Body != nil {
		return r.Body.Close()
	}
	return nil
}

func (h *panelHandler) ssoCallback(r *web.Request) *web.Response {
	ctx := adminauth.WithOperation(r.Context())
	r = r.WithContext(ctx)
	provider := h.config.AdminSSO
	w := newSSOResponse()
	proof, err := provider.Callback(w, r.Request)
	intent, _ := r.Session().Value[ssoIntent](ssoIntentKey)
	if err != nil {
		outcome := "denied"
		if errors.Is(err, ErrSSOMFA) {
			outcome = "mfa_required"
		}
		h.auditSSO(ctx, r, 0, outcome)
		if errors.Is(err, ErrSSOMFA) {
			var linkIntent string
			if intent.StateHash != "" && intent.StateHash == loginStateHash(r.URL.Query().Get("state")) {
				linkIntent = activeSSOLink(r, intent.ID).ID
			}
			return h.ssoGuestFailure(r, w, ssoGuestNotice{
				Status: http.StatusUnauthorized, Attempt: h.ssoAttemptForState(r).ID, Link: linkIntent,
			})
		}
		return w.response(nil)
	}
	linking := intent.ID != "" && proof.ReturnPath == ssoIntentReturn(intent.ID)
	if h.config.AdminSecurity.MFA == MFARequired && !proof.MFA {
		h.discardCallback(ctx, r, 0, proof)
		h.auditSSO(ctx, r, 0, "mfa_required")
		var linkIntent string
		if linking {
			linkIntent = activeSSOLink(r, intent.ID).ID
		}
		return h.ssoGuestFailure(r, w, ssoGuestNotice{
			Status: http.StatusUnauthorized, Attempt: h.ssoAttemptForProof(r, proof).ID, Link: linkIntent,
		})
	}
	// Only a verified callback for this linking attempt can change its intent.
	// The provider consumes OIDC state, including on a rejected callback.
	if linking {
		r.Session().Forget(ssoIntentKey)
	}
	var attempt loginAttempt
	if strings.HasPrefix(proof.ReturnPath, "/?"+ssoLoginQuery+"=") {
		attempt = h.ssoAttemptForProof(r, proof)
		if attempt.ID == "" {
			return h.denySSOCallback(r, w, proof, http.StatusForbidden, "stale_login_attempt")
		}
	} else if proof.ReturnPath != "/" {
		id, err := h.completeSSOLink(r, intent, proof)
		switch {
		case errors.Is(err, adminauth.ErrInvalid):
			return h.denySSOCallback(r, w, proof, http.StatusForbidden, "link_denied")
		case err != nil:
			return h.denySSOCallback(r, w, proof, http.StatusServiceUnavailable, "unavailable")
		default:
			h.discardCallback(ctx, r, id, proof)
			h.auditSSO(ctx, r, id, "linked")
			return w.response(authRedirect(h.authPath("account")))
		}
	}

	if err := provider.Check(ctx, proof); err != nil {
		return h.denySSOCallback(r, w, proof, http.StatusForbidden, "stale_proof")
	}
	link, err := adminauth.FindSSOLink(ctx, proof.Issuer, proof.Subject)
	if db.IsNotFound(err) {
		return h.denySSOCallback(r, w, proof, http.StatusForbidden, "unlinked")
	}
	if err != nil {
		return h.denySSOCallback(r, w, proof, http.StatusServiceUnavailable, "unavailable")
	}
	account, err := adminauth.Find(ctx, link.AccountID)
	if db.IsNotFound(err) {
		return h.denySSOCallback(r, w, proof, http.StatusForbidden, "invalid_account")
	}
	if err != nil {
		return h.denySSOCallback(r, w, proof, http.StatusServiceUnavailable, "unavailable")
	}
	if err := h.independentAdmission(r, account.ID); err != nil {
		if adminAdmissionStatus(err) == http.StatusForbidden {
			return h.denySSOCallback(r, w, proof, http.StatusForbidden, "access_denied")
		}
		return h.denySSOCallback(r, w, proof, http.StatusServiceUnavailable, "unavailable")
	}
	if err := adminauth.Audit(ctx, account.ID, "sso_login", "accepted"); err != nil {
		return h.denySSOCallback(r, w, proof, http.StatusServiceUnavailable, "unavailable")
	}
	adminauth.LogSecurity(ctx, "sso_login", "accepted")
	target := h.finishLogin(r, account, proof.MFA, false, attempt)
	proof.Transient = nil
	r.Session().Put(ssoSessionKey, proof)
	return w.response(authRedirect(target))
}

func (h *panelHandler) denySSOCallback(r *web.Request, w *ssoResponse, proof SSOProof, status int, outcome string) *web.Response {
	ctx := r.Context()
	h.discardCallback(ctx, r, 0, proof)
	h.auditSSO(ctx, r, 0, outcome)
	return h.ssoGuestFailure(r, w, ssoGuestNotice{Status: status})
}

func (h *panelHandler) discardCallback(ctx context.Context, r *web.Request, id int64, proof SSOProof) {
	if err := h.config.AdminSSO.Discard(ctx, proof); err != nil {
		h.auditSSO(ctx, r, id, "cleanup_failed")
	}
}

func (h *panelHandler) completeSSOLink(r *web.Request, intent ssoIntent, proof SSOProof) (int64, error) {
	s, provider := h.config.AdminSecurity, h.config.AdminSSO
	_, account, ok, err := h.securityAccount(r)
	if adminAdmissionStatus(err) == http.StatusForbidden {
		return 0, adminauth.ErrInvalid
	}
	if err != nil {
		return 0, err
	}
	if !ok || account != intent.Account || intent.ID == "" || intent.Expires <= date.Now(r).Unix() ||
		proof.ReturnPath != ssoIntentReturn(intent.ID) {
		return 0, adminauth.ErrInvalid
	}
	revalidate := func(ctx context.Context) error {
		if date.Now(ctx).Unix() >= intent.Expires {
			return adminauth.ErrInvalid
		}
		if err := checkLinkSession(ctx, r.Session().ID(), intent); err != nil {
			return err
		}
		if err := provider.Check(ctx, proof); err != nil {
			return adminauth.ErrInvalid
		}
		return nil
	}
	err = adminauth.LinkSSO(r.Context(), s, account, intent.ID, proof.Issuer, proof.Subject, revalidate)
	if adminauth.IsDenied(err) {
		return 0, adminauth.ErrInvalid
	}
	return account.ID, err
}

func checkLinkSession(ctx context.Context, id string, intent ssoIntent) error {
	current, err := adminauth.LockLinkSession(ctx, id)
	if err != nil {
		return err
	}
	saved, ok := current.Value[ssoIntent](ssoIntentKey)
	subject, _ := current.Value[string](session.UserIDKey)
	version, _ := current.Value[int64](adminVersionKey)
	if !ok || saved != intent || subject != strconv.FormatInt(intent.Account.ID, 10) || version != intent.Account.SecurityVersion {
		return adminauth.ErrInvalid
	}
	return nil
}

func (h *panelHandler) ssoAttemptForProof(r *web.Request, proof SSOProof) loginAttempt {
	if id, ok := strings.CutPrefix(proof.ReturnPath, "/?"+ssoLoginQuery+"="); ok {
		attempt := h.loadAttempt(r, id)
		if attempt.ID != "" && proof.ReturnPath == ssoLoginReturn(attempt.ID) {
			return attempt
		}
	}
	return loginAttempt{}
}

// Keep the provider's callback policy on its response, not on the document
// that needs to boot Flint's guest client.
func (h *panelHandler) ssoGuestFailure(r *web.Request, w *ssoResponse, notice ssoGuestNotice) *web.Response {
	if w.header.Get("Content-Security-Policy") == "" {
		return w.response(h.renderSSOGuestNotice(r, notice))
	}
	r.Session().Flash(ssoGuestNoticeKey, notice)
	target := h.authPath("sso")
	return w.response(authRedirect(target)).WithHeader("Location", target)
}

func (h *panelHandler) renderSSOGuestNotice(r *web.Request, notice ssoGuestNotice) *web.Response {
	if notice.Status == http.StatusUnauthorized {
		return authPage(r, "AuthHub MFA required", map[string]any{
			"SSODenied": true, "SSOSettings": h.config.AdminSSO.FactorSettingsURL(),
			"SSORetryURL": h.ssoFormURL(notice.Attempt, notice.Link, true), viewLogin: true,
		}, notice.Status)
	}
	return authPage(r, "AuthHub access denied", map[string]any{
		viewMessage: "Return to Flint to link an account or start a fresh sign-in.", viewLogin: true,
	}, notice.Status)
}

func (h *panelHandler) auditSSO(ctx context.Context, r *web.Request, id int64, outcome string) {
	if err := adminauth.Audit(ctx, id, "sso_login", outcome); err != nil {
		r.Report(errors.New("flint SSO audit failed"))
		return
	}
	adminauth.LogSecurity(ctx, "sso_login", outcome)
}

func validateSSOSession(r *web.Request, provider AdminSSO, policy MFAPolicy, id int64) (bool, error) {
	binding, ok := r.Session().Value[SSOProof](ssoSessionKey)
	if !ok {
		return !r.Session().Exists(ssoSessionKey), nil
	}
	proof, valid, err := verifySSOProof(r, provider, policy, id, binding)
	if valid {
		r.Session().Put(ssoSessionKey, proof)
	}
	return valid, err
}

func verifySSOProof(r *web.Request, provider AdminSSO, policy MFAPolicy, id int64, binding SSOProof) (SSOProof, bool, error) {
	if provider == nil {
		return SSOProof{}, false, nil
	}
	p, err := provider.Verify(r.Request)
	switch {
	case errors.Is(err, ErrSSOUnavailable):
		return SSOProof{}, false, err
	case err != nil:
		return SSOProof{}, false, nil //nolint:nilerr // Provider denial is ordinary unauthenticated state.
	}
	if p.Login != binding.Login || p.Issuer != binding.Issuer || p.Subject != binding.Subject ||
		policy == MFARequired && !p.MFA {
		return SSOProof{}, false, nil
	}
	link, err := adminauth.FindSSOLink(r.Context(), p.Issuer, p.Subject)
	if db.IsNotFound(err) {
		return SSOProof{}, false, nil
	}
	if err == nil && link.AccountID == id {
		p.ReturnPath, p.Transient = "", nil
		return p, true, nil
	}
	return SSOProof{}, false, err
}

func (h *panelHandler) startSSOLink(r *web.Request, account adminauth.Account, f securityForm) *web.Response {
	if err := adminauth.AuthorizeLink(r.Context(), h.config.AdminSecurity, account, f.Current, f.Code); err != nil {
		return h.accountFailure(r, account, err)
	}
	intent := ssoIntent{ID: rand.Text(), Account: account, Expires: date.Now(r).Add(5 * time.Minute).Unix()}
	r.Session().Put(ssoIntentKey, intent)
	return authRedirect(h.ssoFormURL("", intent.ID, false))
}

// The SDK accepts only its root landing path. The query identifies the exact
// server-side intent and is never used as a response destination.
func ssoIntentReturn(id string) string {
	return "/?" + url.Values{"flint_sso_intent": {id}}.Encode()
}

func ssoLoginReturn(id string) string {
	return "/?" + url.Values{ssoLoginQuery: {id}}.Encode()
}
