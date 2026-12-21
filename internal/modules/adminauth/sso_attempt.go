package adminauth

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/adminauth"
)

// OAuth state never goes into Inertia. Multiple tabs can have separate
// outstanding requests, including two sign-ins at the same provider.
type ssoAttempt struct {
	StateHash, Provider, Epoch string
	Login, Link                string
	Expires                    int64
}

const ssoAttemptsKey = "flint.admin.sso_attempts"

func (a ssoAttempt) target() string {
	if a.Link != "" {
		return ssoIntentReturn(a.Link)
	}
	if a.Login != "" {
		return ssoLoginReturn(a.Login)
	}
	return "/"
}

// Social drivers have their own state, route and callback. They do not
// participate in dispatching a legacy adapter's state-less response.
func (h ssoHandler) singleDefaultSSO() bool {
	if h.provider.Key != adminauth.DefaultSSOProvider {
		return false
	}
	for _, method := range h.config.Providers {
		if method.social == nil && method.Key != adminauth.DefaultSSOProvider {
			return false
		}
	}
	return true
}

func (h ssoHandler) rememberRedirect(r *web.Request, a ssoAttempt, location string) bool {
	u, err := url.Parse(location)
	if err != nil {
		return false
	}
	states := u.Query()["state"]
	if len(states) == 1 {
		a.StateHash = loginStateHash(states[0])
	}
	// Only the original single-provider contract may use an adapter that
	// correlates the browser exchange without an OAuth state in the redirect.
	if a.StateHash == "" && (len(states) != 0 || !h.singleDefaultSSO()) {
		return false
	}
	now := date.Now(r)
	a.Expires = now.Add(5 * time.Minute).Unix()
	pending, _ := r.Session().Value[[]ssoAttempt](ssoAttemptsKey)
	pending = slices.DeleteFunc(pending, func(saved ssoAttempt) bool {
		return saved.Expires <= now.Unix() || saved.Provider == a.Provider && saved.StateHash == a.StateHash
	})
	if len(pending) >= 8 {
		pending = pending[len(pending)-7:]
	}
	r.Session().Put(ssoAttemptsKey, append(pending, a))
	return true
}

func (h ssoHandler) takeAttempt(r *web.Request) (ssoAttempt, error) {
	states := r.URL.Query()["state"]
	var hash string
	if len(states) > 0 {
		if len(states) != 1 {
			return ssoAttempt{}, nil
		}
		hash = loginStateHash(states[0])
		if hash == "" {
			return ssoAttempt{}, nil
		}
	}
	pending, _ := r.Session().Value[[]ssoAttempt](ssoAttemptsKey)
	for i, a := range pending {
		if a.Provider != h.provider.Key || a.StateHash != hash {
			continue
		}
		r.Session().Put(ssoAttemptsKey, slices.Delete(pending, i, i+1))
		if a.Expires <= date.Now(r).Unix() {
			return ssoAttempt{}, nil
		}
		active, err := adminauth.ActiveSSOEpoch(r.Context(), a.Provider, a.Epoch)
		if err != nil || !active {
			return ssoAttempt{}, err
		}
		return a, nil
	}
	return ssoAttempt{}, nil
}

type ssoLoginOption struct {
	Label, Action, URL, CSRF string
}

func (h ssoHandler) loginOption(r *web.Request, attempt string, cookies *ssoResponse) ssoLoginOption {
	item := ssoLoginOption{Label: h.provider.Label, URL: h.ssoFormURL(attempt, "", false), Action: h.ssoFormURL("", "", false)}
	if h.provider.social != nil {
		return item
	}
	request := r.Clone(r.Context())
	request.Method, request.Body, request.GetBody, request.ContentLength = http.MethodGet, http.NoBody, nil, 0
	request.Form, request.PostForm, request.MultipartForm = nil, nil, nil
	w := newSSOResponse()
	item.CSRF = h.provider.Adapter.Prepare(w, request)
	if item.CSRF != "" {
		for _, value := range w.header.Values("Set-Cookie") {
			cookies.header.Add("Set-Cookie", value)
		}
	}
	return item
}

func providerText(locale, message, label string) string {
	return strings.ReplaceAll(Text(locale, message), "{provider}", label)
}
