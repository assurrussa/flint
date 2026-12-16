package adminauth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/identifier"
	"github.com/assurrussa/flint/internal/modules/workflowmonitor"
)

const (
	loginAttemptsKey = "flint.admin.login_attempts"
	firstReturnKey   = "flint.admin.first_return"
	ssoLoginQuery    = "flint_login_attempt"
)

type loginAttempt struct {
	ID, Target string
	Expires    int64
	SSOState   string
}

// A login form owns its destination. A second tab cannot change the first
// form's target by opening another protected page.
const (
	loginPathSegment = "login"
	setupPathSegment = "setup"
)

func (h *Handler) formAttempt(r *web.Request) loginAttempt {
	if r.Method == http.MethodGet {
		query := r.URL.Query()
		if values := query["return_to"]; len(values) == 1 {
			return h.newAttempt(r, values[0])
		}
		return h.loadAttempt(r, query.Get(attemptQuery))
	}
	var input struct {
		Attempt string `json:"attempt"`
	}
	if err := r.BindInto(&input); err != nil {
		return loginAttempt{}
	}
	return h.loadAttempt(r, input.Attempt)
}

func (h *Handler) newAttempt(r *web.Request, raw string) loginAttempt {
	target := h.Target(raw)
	if target == "" || target == h.url("/") {
		return loginAttempt{}
	}
	now := date.Now(r)
	attempt := loginAttempt{ID: rand.Text(), Target: target, Expires: now.Add(10 * time.Minute).Unix()}
	saved, _ := r.Session().Value[[]loginAttempt](loginAttemptsKey)
	saved = slices.DeleteFunc(saved, func(a loginAttempt) bool { return a.Expires <= now.Unix() })
	if len(saved) >= 8 {
		saved = saved[len(saved)-7:]
	}
	r.Session().Put(loginAttemptsKey, append(saved, attempt))
	return attempt
}

func (h *Handler) loadAttempt(r *web.Request, id string) loginAttempt {
	if id == "" {
		return loginAttempt{}
	}
	saved, _ := r.Session().Value[[]loginAttempt](loginAttemptsKey)
	for _, a := range saved {
		if a.ID == id && a.Expires > date.Now(r).Unix() && h.Target(a.Target) == a.Target {
			return a
		}
	}
	return loginAttempt{}
}

func (h *Handler) ssoFormURL(attempt, linkIntent string, fresh bool) string {
	query := url.Values{}
	if attempt != "" {
		query.Set(attemptQuery, attempt)
	}
	if fresh {
		query.Set("fresh", "1")
	}
	if linkIntent != "" {
		query.Set("linkIntent", linkIntent)
	}
	target := h.authPath("sso")
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	return target
}

// The SDK deliberately returns no callback outcome when the provider requires
// MFA. Keep just enough session-local correlation to render a fresh-login link
// for the exact validated attempt, without saving OAuth state as plaintext.
func trackAttemptState(r *web.Request, id, hash string) {
	if id == "" || hash == "" {
		return
	}
	saved, _ := r.Session().Value[[]loginAttempt](loginAttemptsKey)
	for i := range saved {
		if saved[i].ID == id {
			saved[i].SSOState = hash
			r.Session().Put(loginAttemptsKey, saved)
			return
		}
	}
}

func loginStateHash(state string) string {
	if len(state) < 16 || len(state) > 256 {
		return ""
	}
	sum := sha256.Sum256([]byte(state))
	return hex.EncodeToString(sum[:])
}

func (h *Handler) ssoAttemptForState(r *web.Request) loginAttempt {
	hash := loginStateHash(r.URL.Query().Get("state"))
	if hash != "" {
		saved, _ := r.Session().Value[[]loginAttempt](loginAttemptsKey)
		for _, attempt := range saved {
			if attempt.SSOState == hash {
				return h.loadAttempt(r, attempt.ID)
			}
		}
	}
	return loginAttempt{}
}

func (h *Handler) finishLogin(r *web.Request, account adminauth.Account, mfa, remember bool, attempt loginAttempt) string {
	setIndependentSession(r, account, mfa)
	if remember {
		adminauth.RememberLocal(r, h.config.Security.RememberDuration)
	}
	if attempt.Expires > date.Now(r).Unix() {
		if target := h.Target(attempt.Target); target != "" {
			r.Session().Put(firstReturnKey, attempt)
			return target
		}
	}
	return h.url("/")
}

// Only registered GET documents may be restored. Inspect route declarations,
// never dispatch a handler to discover its permissions or side effects.
func (h *ReturnValidator) Target(raw string) string {
	if raw == "" || len(raw) > 2048 || strings.ContainsAny(raw, "\\\r\n\t") {
		return ""
	}
	requestURI, fragment, hasFragment := strings.Cut(raw, "#")
	if hasFragment && (len(fragment) > 128 || !returnSegment.MatchString(fragment)) {
		return ""
	}
	u, err := url.ParseRequestURI(requestURI)
	if err != nil || u.IsAbs() || u.Host != "" || u.EscapedPath() != u.Path || path.Clean(u.Path) != u.Path {
		return ""
	}
	if !h.isReturnDocument(u.Path) {
		return ""
	}
	params, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(params) > 12 {
		return ""
	}
	for key, values := range params {
		if len(values) != 1 || !h.safeReturnParam(u.Path, key, values[0]) {
			return ""
		}
	}
	u.RawQuery = params.Encode()
	u.ForceQuery = false
	if hasFragment {
		return u.RequestURI() + "#" + fragment
	}
	return u.RequestURI()
}

var (
	returnSegment = regexp.MustCompile(`^[a-zA-Z0-9_.~-]+$`)
	returnSort    = regexp.MustCompile(`^-?[a-z][A-Za-z0-9_-]{0,63}$`)
)

func (h *ReturnValidator) isReturnDocument(target string) bool {
	if target == h.url("/") || target == h.authPath("account") {
		return true
	}
	subpath, ok := strings.CutPrefix(target, strings.TrimSuffix(h.basePath, "/")+"/")
	return ok && subpath != "" && h.returnDocument(strings.Split(subpath, "/"))
}

func (h *ReturnValidator) returnDocument(parts []string) bool {
	switch parts[0] {
	case "auth", "api", loginPathSegment, "logout", setupPathSegment, "broadcasting", "assets":
		return false
	}
	for _, part := range parts {
		if !returnSegment.MatchString(part) {
			return false
		}
	}
	document := false
	for _, route := range h.routes {
		if route.Method != http.MethodGet || !matchesReturnPath(route.Path, parts) {
			continue
		}
		if route.Page == "" {
			return false
		}
		document = true
	}
	return document
}

func matchesReturnPath(pattern string, parts []string) bool {
	fields := strings.Split(strings.TrimPrefix(pattern, "/"), "/")
	if len(fields) != len(parts) {
		return false
	}
	for i, field := range fields {
		if field == parts[i] {
			continue
		}
		if !strings.HasPrefix(field, "{") || !strings.HasSuffix(field, "}") || !identifier.Module.MatchString(field[1:len(field)-1]) {
			return false
		}
	}
	return true
}

func (h *ReturnValidator) safeReturnParam(route, key, value string) bool {
	if route == h.authPath("account") {
		return key == "section" && (value == AccountSectionName || value == securitySectionName)
	}
	if route == h.url(workflowmonitor.Path) && h.pages[workflowmonitor.Page] == workflowmonitor.ModuleID {
		switch key {
		case "view":
			return value == "summary"
		case "window":
			return value == workflowmonitor.WindowDay || value == workflowmonitor.WindowWeek
		case "scenario":
			// The monitor still checks the configured scenario and permission.
			return len(value) <= 128 && returnSegment.MatchString(value)
		}
	}
	if key == "page" {
		n, err := strconv.Atoi(value)
		return err == nil && n > 0 && strconv.Itoa(n) == value
	}
	if key == "sort" {
		// Only preserve the public key's shape here. The resource still authorizes the list and validates its sort.
		return returnSort.MatchString(value)
	}
	field, ok := strings.CutPrefix(key, "filter.")
	return ok && len(field) <= 64 && identifier.Module.MatchString(field) && len(value) <= 256 &&
		utf8.ValidString(value) && !strings.ContainsFunc(value, unicode.IsControl) && !strings.ContainsAny(value, "\\%")
}

func (h *Handler) FirstReturn(r *web.Request) bool {
	if !h.config.Enabled || !r.HasSession() || !adminauth.ForegroundNavigation(r) {
		return false
	}
	attempt, ok := r.Session().Value[loginAttempt](firstReturnKey)
	if !ok {
		return false
	}
	if attempt.Expires <= date.Now(r).Unix() {
		r.Session().Forget(firstReturnKey)
		return false
	}
	pathAndQuery, _, _ := strings.Cut(attempt.Target, "#")
	if h.Target(r.URL.RequestURI()) != pathAndQuery {
		return false
	}
	r.Session().Forget(firstReturnKey)
	return true
}

func (h *Handler) LoginReturningTo(raw string) string {
	login := h.config.LoginURL
	if target := h.Target(raw); target != "" && target != h.url("/") {
		login += "?" + url.Values{"return_to": {target}}.Encode()
	}
	return login
}
