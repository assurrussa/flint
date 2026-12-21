package adminauth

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
	"go.laravel.com/session"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/panelweb"
)

// SSOProvider is the explicit browser identity integration for IndependentAuth.
type SSOProvider interface {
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

// SSOWithCallback is supported by providers that can move their browser
// callback route when the panel is mounted away from /admin.
type SSOWithCallback interface {
	SSOProvider
	ValidateCallback(origin, callbackPath string, requireMFA bool) error
}

// AdminSSOCallbackPath returns the browser callback route for this panel.
func (p *Service) AdminSSOCallbackPath() string {
	return panelweb.URL(p.config.BasePath, ssoCallbackRoute)
}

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
	AdminSSOCallback  = panelweb.PanelPath + ssoCallbackRoute
)

type ssoIntent struct {
	ID      string
	Account adminauth.Account
	Expires int64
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

func (h ssoHandler) ssoPage(r *web.Request) *web.Response {
	if notice, ok := r.Session().Pull[ssoGuestNotice](h.noticeKey()); ok {
		return h.renderSSOGuestNotice(r, notice)
	}
	query := r.URL.Query()
	requestedLink := query.Get("linkIntent")
	intent := h.activeSSOLink(r, requestedLink)
	if requestedLink != "" && intent.ID == "" {
		return Redirect(h.authPath("account"))
	}
	w := newSSOResponse()
	attempt := h.loadAttempt(r, query.Get(attemptQuery))
	csrf := h.provider.Adapter.Prepare(w, r.Request)
	if csrf == "" {
		if w.status == http.StatusServiceUnavailable {
			return h.ssoGuestFailure(r, w, ssoGuestNotice{Status: w.status, Attempt: attempt.ID})
		}
		return w.response(nil)
	}
	return w.preparedPage(authPage(r, providerText(GuestLanguage(r), "Sign in with {provider}", h.provider.Label), map[string]any{
		ssoProviderField: h.provider.Key, "SSOLabel": h.provider.Label,
		"SSO": true, ssoAttemptField: attempt.ID,
		viewAction: h.ssoFormURL("", "", false), "SSOCSRF": csrf, "SSOFresh": query.Get("fresh") == "1",
		"SSOSettings": h.provider.Adapter.FactorSettingsURL(), "SSOLinkIntent": intent.ID, viewLogin: true,
	}, http.StatusOK))
}

func (h ssoHandler) ssoBegin(r *web.Request) *web.Response {
	var f ssoForm
	if err := r.BindInto(&f); err != nil || f.CSRF == "" {
		return authFailure(r, adminauth.ErrInvalid)
	}
	intent := h.activeSSOLink(r, f.LinkIntent)
	epoch, err := adminauth.SSOEpoch(r.Context(), h.provider.Key)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	pending := ssoAttempt{Provider: h.provider.Key, Epoch: epoch}
	var attempt loginAttempt
	if f.LinkIntent != "" {
		if intent.ID == "" || f.Flow == ssoSignInFlow || f.Attempt != "" {
			return authFailure(r, adminauth.ErrInvalid)
		}
		pending.Link = intent.ID
	} else {
		attempt = h.loadAttempt(r, f.Attempt)
		if f.Attempt != "" && attempt.ID == "" {
			return authFailure(r, adminauth.ErrInvalid)
		}
		pending.Login = attempt.ID
	}
	if err := closeRequestBody(r.Request); err != nil {
		return authFailure(r, err)
	}
	values := url.Values{ssoCSRFField: {f.CSRF}, "return": {pending.target()}}
	httpRequest := r.Clone(r.Context())
	httpRequest.Body = http.NoBody
	httpRequest.Form, httpRequest.PostForm = values, values
	w := newSSOResponse()
	h.provider.Adapter.Begin(w, httpRequest, f.Fresh == "1")
	if w.status == http.StatusServiceUnavailable {
		return h.ssoGuestFailure(r, w, ssoGuestNotice{Status: w.status, Attempt: attempt.ID})
	}
	if w.status >= http.StatusMultipleChoices && w.status < http.StatusBadRequest {
		if !h.rememberRedirect(r, pending, w.header.Get("Location")) {
			return web.Abort(http.StatusBadGateway)
		}
	}
	return w.response(nil)
}

func (h ssoHandler) activeSSOLink(r *web.Request, id string) ssoIntent {
	intent, _ := r.Session().Value[ssoIntent](h.intentKey())
	if id != "" && id == intent.ID && intent.Expires > date.Now(r).Unix() {
		return intent
	}
	return ssoIntent{}
}

func closeRequestBody(r *http.Request) error {
	if r.Body != nil {
		return r.Body.Close()
	}
	return nil
}

func (h ssoHandler) ssoCallback(r *web.Request) *web.Response {
	ctx := adminauth.WithOperation(r.Context())
	r = r.WithContext(ctx)
	provider := h.provider.Adapter
	w := newSSOResponse()
	pending, err := h.takeAttempt(r)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	if pending.Provider == "" && !h.singleDefaultSSO() {
		return web.Abort(http.StatusForbidden)
	}
	proof, err := provider.Callback(w, r.Request)
	intent, _ := r.Session().Value[ssoIntent](h.intentKey())
	if err != nil {
		return h.callbackError(r, w, pending, err)
	}
	if pending.Provider == "" || proof.ReturnPath != pending.target() ||
		proof.Issuer == "" || proof.Subject == "" || proof.Login == "" ||
		!proof.Deadline.IsZero() && !date.Now(r).Before(proof.Deadline) {
		return h.denySSOCallback(r, w, proof, http.StatusForbidden, "stale_login_attempt")
	}
	linking := intent.ID != "" && proof.ReturnPath == ssoIntentReturn(intent.ID)
	if h.config.Security.MFA == MFARequired && !proof.MFA {
		h.discardCallback(ctx, r, 0, proof)
		h.auditSSO(ctx, r, 0, "mfa_required")
		var linkIntent string
		if linking {
			linkIntent = h.activeSSOLink(r, intent.ID).ID
		}
		return h.ssoGuestFailure(r, w, ssoGuestNotice{
			Status: http.StatusUnauthorized, Attempt: h.ssoAttemptForProof(r, proof).ID, Link: linkIntent,
		})
	}
	// Only a verified callback for this linking attempt can change its intent.
	// The provider consumes OIDC state, including on a rejected callback.
	if linking {
		r.Session().Forget(h.intentKey())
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
			return w.response(Redirect(h.authPath("account")))
		}
	}

	return h.admitSSO(r, w, proof, attempt, pending.Epoch)
}

func (h ssoHandler) callbackError(r *web.Request, w *ssoResponse, pending ssoAttempt, err error) *web.Response {
	notice := ssoGuestNotice{Attempt: h.loadAttempt(r, pending.Login).ID}
	switch {
	case errors.Is(err, ErrSSOMFA):
		h.auditSSO(r.Context(), r, 0, "mfa_required")
		notice.Status = http.StatusUnauthorized
		notice.Link = h.activeSSOLink(r, pending.Link).ID
	case errors.Is(err, ErrSSOUnavailable) || w.status == http.StatusServiceUnavailable:
		h.auditSSO(r.Context(), r, 0, "unavailable")
		notice.Status = http.StatusServiceUnavailable
	default:
		h.auditSSO(r.Context(), r, 0, "denied")
		return w.response(nil)
	}
	return h.ssoGuestFailure(r, w, notice)
}

func (h ssoHandler) admitSSO(r *web.Request, w *ssoResponse, proof SSOProof, attempt loginAttempt, epoch string) *web.Response {
	ctx := r.Context()
	if err := h.provider.Adapter.Check(ctx, proof); err != nil {
		if errors.Is(err, ErrSSOUnavailable) {
			return h.denySSOCallback(r, w, proof, http.StatusServiceUnavailable, "unavailable")
		}
		return h.denySSOCallback(r, w, proof, http.StatusForbidden, "stale_proof")
	}
	link, err := adminauth.FindSSOLink(ctx, proof.Issuer, proof.Subject)
	if db.IsNotFound(err) || err == nil && link.ProviderKey != h.provider.Key {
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
	r.Session().Put(ssoSessionKey, ssoSession{SSOProof: proof, Provider: h.provider.Key, Epoch: epoch})
	return w.response(Redirect(target))
}

func (h ssoHandler) denySSOCallback(r *web.Request, w *ssoResponse, proof SSOProof, status int, outcome string) *web.Response {
	ctx := r.Context()
	h.discardCallback(ctx, r, 0, proof)
	h.auditSSO(ctx, r, 0, outcome)
	return h.ssoGuestFailure(r, w, ssoGuestNotice{Status: status})
}

func (h ssoHandler) discardCallback(ctx context.Context, r *web.Request, id int64, proof SSOProof) {
	if err := h.provider.Adapter.Discard(ctx, proof); err != nil {
		h.auditSSO(ctx, r, id, "cleanup_failed")
	}
}

func (h ssoHandler) completeSSOLink(r *web.Request, intent ssoIntent, proof SSOProof) (int64, error) {
	s, provider := h.config.Security, h.provider.Adapter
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
		if err := h.checkLinkSession(ctx, r.Session().ID(), intent); err != nil {
			return err
		}
		if h.provider.social != nil {
			return nil
		}
		if err := provider.Check(ctx, proof); err != nil {
			if errors.Is(err, ErrSSOUnavailable) {
				return ErrSSOUnavailable
			}
			return adminauth.ErrInvalid
		}
		return nil
	}
	err = adminauth.LinkSSO(r.Context(), s, account, intent.ID, h.provider.Key, proof.Issuer, proof.Subject, revalidate)
	if adminauth.IsDenied(err) {
		return 0, adminauth.ErrInvalid
	}
	return account.ID, err
}

func (h ssoHandler) checkLinkSession(ctx context.Context, id string, intent ssoIntent) error {
	current, err := adminauth.LockLinkSession(ctx, id)
	if err != nil {
		return err
	}
	saved, ok := current.Value[ssoIntent](h.intentKey())
	subject, _ := current.Value[string](session.UserIDKey)
	version, _ := current.Value[int64](adminVersionKey)
	if !ok || saved != intent || subject != strconv.FormatInt(intent.Account.ID, 10) || version != intent.Account.SecurityVersion {
		return adminauth.ErrInvalid
	}
	return nil
}

func (h ssoHandler) ssoAttemptForProof(r *web.Request, proof SSOProof) loginAttempt {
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
func (h ssoHandler) ssoGuestFailure(r *web.Request, w *ssoResponse, notice ssoGuestNotice) *web.Response {
	if w.header.Get("Content-Security-Policy") == "" {
		return w.response(h.renderSSOGuestNotice(r, notice))
	}
	r.Session().Flash(h.noticeKey(), notice)
	target := h.ssoFormURL("", "", false)
	return w.response(Redirect(target)).WithHeader("Location", target)
}

func (h ssoHandler) renderSSOGuestNotice(r *web.Request, notice ssoGuestNotice) *web.Response {
	if notice.Status == http.StatusServiceUnavailable {
		title := providerText(GuestLanguage(r), "{provider} sign-in is unavailable", h.provider.Label)
		return authPage(r, title, map[string]any{
			viewMessage: "Try again later or choose another sign-in method.",
			viewLogin:   true, ssoAttemptField: notice.Attempt,
		}, notice.Status)
	}
	if notice.Status == http.StatusUnauthorized {
		return authPage(r, providerText(GuestLanguage(r), "{provider} MFA required", h.provider.Label), map[string]any{
			"SSOLabel": h.provider.Label, ssoProviderField: h.provider.Key,
			"SSODenied": true, "SSOSettings": h.provider.Adapter.FactorSettingsURL(),
			"SSORetryURL": h.ssoFormURL(notice.Attempt, notice.Link, true), viewLogin: true,
		}, notice.Status)
	}
	return authPage(r, providerText(GuestLanguage(r), "{provider} access denied", h.provider.Label), map[string]any{
		viewMessage: "Return to Flint to link an account or start a fresh sign-in.", viewLogin: true,
	}, notice.Status)
}

func (h ssoHandler) auditSSO(ctx context.Context, r *web.Request, id int64, outcome string) {
	if err := adminauth.Audit(ctx, id, "sso_login", outcome); err != nil {
		r.Report(errors.New("flint SSO audit failed"))
		return
	}
	adminauth.LogSecurity(ctx, "sso_login", outcome)
}

type ssoSession struct {
	SSOProof
	Provider, Epoch string
	Social          bool
}

func validateSSOSession(r *web.Request, providers Providers, policy MFAPolicy, id int64) (bool, error) {
	binding, ok := r.Session().Value[ssoSession](ssoSessionKey)
	if !ok {
		return !r.Session().Exists(ssoSessionKey), nil
	}
	proof, valid, err := verifySSOProof(r, providers, policy, id, binding)
	if valid {
		r.Session().Put(ssoSessionKey, proof)
	}
	return valid, err
}

func verifySSOProof(
	r *web.Request, providers Providers, policy MFAPolicy, id int64, binding ssoSession,
) (ssoSession, bool, error) {
	provider, ok := providers.lookup(binding.Provider)
	if !ok {
		return ssoSession{}, false, nil
	}
	active, err := adminauth.ActiveSSOEpoch(r.Context(), binding.Provider, binding.Epoch)
	if err != nil || !active {
		return ssoSession{}, false, err
	}
	if binding.Social || provider.social != nil {
		valid, err := provider.socialValid(r.Context(), binding, id)
		return binding, valid, err
	}
	p, err := provider.Adapter.Verify(r.Request)
	switch {
	case errors.Is(err, ErrSSOUnavailable):
		return ssoSession{}, false, err
	case err != nil:
		return ssoSession{}, false, nil //nolint:nilerr // Provider denial is ordinary unauthenticated state.
	}
	if p.Login != binding.Login || p.Issuer != binding.Issuer || p.Subject != binding.Subject ||
		policy == MFARequired && !p.MFA || !p.Deadline.IsZero() && !date.Now(r).Before(p.Deadline) {
		return ssoSession{}, false, nil
	}
	link, err := adminauth.FindSSOLink(r.Context(), p.Issuer, p.Subject)
	if db.IsNotFound(err) {
		return ssoSession{}, false, nil
	}
	if err == nil && link.AccountID == id && link.ProviderKey == binding.Provider {
		p.ReturnPath, p.Transient = "", nil
		binding.SSOProof = p
		return binding, true, nil
	}
	return ssoSession{}, false, err
}

func (h ssoHandler) startSSOLink(r *web.Request, account adminauth.Account, f securityForm) *web.Response {
	if err := adminauth.AuthorizeLink(r.Context(), h.config.Security, account, f.Current, f.Code); err != nil {
		return h.accountFailure(r, account, err)
	}
	intent := ssoIntent{ID: rand.Text(), Account: account, Expires: date.Now(r).Add(5 * time.Minute).Unix()}
	r.Session().Put(h.intentKey(), intent)
	return Redirect(h.ssoFormURL("", intent.ID, false))
}

// The SDK accepts only its root landing path. The query identifies the exact
// server-side intent and is never used as a response destination.
func ssoIntentReturn(id string) string {
	return "/?" + url.Values{"flint_sso_intent": {id}}.Encode()
}

func ssoLoginReturn(id string) string {
	return "/?" + url.Values{ssoLoginQuery: {id}}.Encode()
}
