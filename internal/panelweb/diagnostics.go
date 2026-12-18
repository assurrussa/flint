package panelweb

import (
	"net/http"
	"strings"

	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/appearance"
)

const diagnosticFlash = "flintDiagnostic"

// Failure describes the server error offered to Config.DiagnoseError. Operation
// uses the registered route pattern and HTTP method, without path values or query data.
type Failure struct {
	Operation string
	Err       error
}

// Diagnostic is the browser-safe code and reason approved by the host.
// Both are required to expose the diagnostic.
type Diagnostic struct {
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

type failureDetails struct {
	Operation string `json:"operation"`
	Diagnostic
}

type failureResponse struct {
	Status       int             `json:"status"`
	Message      string          `json:"message"`
	RequestID    string          `json:"requestId"`
	LoginURL     string          `json:"loginUrl,omitempty"`
	RetryURL     string          `json:"retryUrl,omitempty"`
	Diagnostic   *failureDetails `json:"diagnostic,omitempty"`
	Notification *Notification   `json:"notification,omitempty"`
}

// FailureHandler renders a sanitized failure using the current panel document.
type FailureHandler struct {
	HomeURL       string
	Inertia       inertia.Middleware
	DiagnoseError func(*web.Request, Failure) (Diagnostic, error)
}

// SSOFailure is a pre-admission failure. Do not consult the diagnostic
// policy or expose the provider's response to an unverified visitor.
func (h FailureHandler) SSOFailure(r *web.Request, loginURL, retryURL string) *web.Response {
	// Inertia would otherwise copy the original query, flashed form data
	// and validation errors into the page before authentication completes.
	request := r.Clone(r.Context())
	request.RequestURI = retryURL
	if request.RequestURI == "" {
		request.RequestURI = request.URL.EscapedPath()
	}
	r = r.WithHTTP(request)
	if r.HasSession() {
		session := r.Session()
		r.SetSession(nil)
		defer r.SetSession(session)
	}
	return h.failureResponse(r, failureResponse{
		Status: http.StatusServiceUnavailable, Message: "SSO verification is temporarily unavailable.",
		RequestID: r.ID(), LoginURL: loginURL, RetryURL: retryURL,
	})
}

func (h FailureHandler) ServerFailure(r *web.Request, failed *web.Response, authorized bool) *web.Response {
	data := failureResponse{
		Status: failed.Status, Message: "Server Error", RequestID: r.ID(),
	}
	if authorized && accesscheck.AllowsMutation(r.Context()) && failed.Cause() != nil {
		data.Diagnostic = h.diagnose(r, Failure{
			Operation: r.Method + " " + r.Route().URI,
			Err:       failed.Cause(),
		})
	}
	res := h.failureResponse(r, data)
	if retry := failed.Header.Get("Retry-After"); retry != "" {
		res.WithHeader("Retry-After", retry)
	}
	for _, cookie := range failed.Cookies() {
		res.WithCookie(cookie)
	}

	return res
}

func (h FailureHandler) diagnose(r *web.Request, failure Failure) (details *failureDetails) {
	if h.DiagnoseError == nil {
		return nil
	}
	// The optional host policy must fail closed even if it panics.
	defer func() {
		if recover() != nil {
			details = nil
		}
	}()
	diagnostic, err := h.DiagnoseError(r, failure)
	if err != nil || strings.TrimSpace(diagnostic.Code) == "" || strings.TrimSpace(diagnostic.Reason) == "" {
		return nil
	}

	return &failureDetails{Operation: failure.Operation, Diagnostic: diagnostic}
}

func (h FailureHandler) failureResponse(r *web.Request, data failureResponse) *web.Response {
	if r.Header.Get("X-Inertia") == "" && r.ExpectsJSON() {
		data.Notification = Notice(r, "error", data.Message)
		return web.JSON(data).WithStatus(data.Status)
	}

	return h.Inertia.Handle(r, func(r *web.Request) *web.Response {
		inertia.WithoutSSR(r)
		head.ErrorPage(r, data.Status)
		project, preference := appearance.DefaultProject(), appearance.DefaultPreference()
		inertia.ViewData(r, "locale", NoticeLocale(r))
		inertia.ViewData(r, "palette", project.Palette)
		inertia.ViewData(r, "mode", preference.Mode)

		// Inertia flash is delivered to this page without entering its browser
		// history state. The status and request ID remain ordinary props.
		hasDiagnostic := data.Diagnostic != nil && r.HasSession()
		if hasDiagnostic {
			inertia.Flash(r, diagnosticFlash, data.Diagnostic)
		}
		hasRefreshNotice := accesscheck.AllowsMutation(r.Context()) && r.Header.Get("X-Flint-Refresh") == "1" && r.HasSession()
		if hasRefreshNotice {
			FlashNotice(r, Notice(r, "error", RefreshFailed))
		}
		data.Diagnostic = nil
		rendered := false
		page := web.Handler(func(r *web.Request) *web.Response {
			props := inertia.Props{"error": data, "homeUrl": h.HomeURL}
			if data.LoginURL != "" {
				props["locale"] = NoticeLocale(r)
				props["feedbackMessages"] = FeedbackMessages(NoticeLocale(r))
			}
			if presentation := CurrentPresentation(r.Context()); presentation.Props != nil {
				presentation.Props(NoticeLocale(r), props)
			}
			return inertia.Render(ErrorPage, props).WithStatus(data.Status).Then(func(*web.Request, *web.Response) error {
				rendered = true
				return nil
			})
		}).Respond(r)
		if !rendered {
			if hasDiagnostic {
				// Replace any pending data if the renderer failed before it
				// could consume the flash. Preserve unrelated flash entries.
				inertia.Flash(r, diagnosticFlash, nil)
			}
			if hasRefreshNotice {
				inertia.Flash(r, NoticeFlash, nil)
			}
			return web.Text(data.Message).WithStatus(data.Status)
		}

		return page
	})
}
