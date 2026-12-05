package panelweb

import (
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
)

const (
	formIDHeader    = "X-Flint-Form-Id"
	formSessionKey  = "flint.pendingForms"
	maxPendingForms = 8
)

type FormResult struct {
	*MutationError
	FormID  string `json:"formId,omitempty"`
	Success bool   `json:"success,omitempty"`
}

// The session's ordinary next-page flash is shared by all open tabs. Keep
// correlated redirects until the initiating visit renders its destination.
type pendingForm struct {
	ID      string
	Target  string
	Expires int64
	Result  string
	Notice  *Notification
}

func RedirectForm(r *web.Request, target string, result FormResult, notice *Notification) *web.Response {
	result.FormID = r.Header.Get(formIDHeader)
	if len(result.FormID) > 128 {
		result.FormID = ""
	}
	redirect := web.Redirect(target).WithStatus(http.StatusSeeOther)
	if result.FormID == "" {
		if notice != nil {
			FlashNotice(r, notice)
		}
		inertia.Flash(r, "flintForm", result)
		if result.MutationError != nil {
			for name, message := range formValidationFields(result.Code, result.Errors, notice) {
				redirect.WithError(name, message)
			}
		}
		return redirect
	}

	// Keep the original JSON to preserve integer precision in conflict records
	// through session drivers that clone untyped values.
	body, err := json.Marshal(result)
	if err != nil {
		return web.Fail(err)
	}
	now := time.Now()
	pending, _ := r.Session().Value[[]pendingForm](formSessionKey)
	pending = slices.DeleteFunc(pending, func(p pendingForm) bool {
		return p.Expires <= now.Unix() || p.ID == result.FormID
	})
	pending = pending[max(0, len(pending)-maxPendingForms+1):]
	r.Session().Put(formSessionKey, append(pending, pendingForm{
		ID: result.FormID, Target: target, Expires: now.Add(5 * time.Minute).Unix(),
		Result: string(body), Notice: notice,
	}))
	return redirect
}

func DeliverFormFeedback(r *web.Request, props inertia.Props) {
	if !accesscheck.AllowsMutation(r.Context()) {
		return
	}
	id := r.Header.Get(formIDHeader)
	if id == "" || r.Method != http.MethodGet || r.Header.Get("X-Inertia") == "" || !r.HasSession() {
		return
	}
	pending, _ := r.Session().Value[[]pendingForm](formSessionKey)
	for i, p := range pending {
		if p.ID != id || p.Target != r.URL.EscapedPath() || p.Expires <= time.Now().Unix() {
			continue
		}
		r.Session().Put(formSessionKey, slices.Delete(pending, i, i+1))
		var fields struct {
			Code   string            `json:"code"`
			Errors map[string]string `json:"errors"`
		}
		if json.Unmarshal([]byte(p.Result), &fields) != nil {
			return
		}
		inertia.Flash(r, "flintForm", json.RawMessage(p.Result))
		if p.Notice != nil {
			FlashNotice(r, p.Notice)
		}
		if errors := formValidationFields(fields.Code, fields.Errors, p.Notice); len(errors) != 0 {
			if bag := r.Header.Get("X-Inertia-Error-Bag"); bag != "" {
				props["errors"] = inertia.Always(map[string]any{bag: errors})
			} else {
				props["errors"] = inertia.Always(errors)
			}
		}
		return
	}
}

func formValidationFields(code string, fields map[string]string, notice *Notification) map[string]string {
	if code != CheckFieldsCode {
		return nil
	}
	if len(fields) == 0 {
		return map[string]string{"_form": notice.Message}
	}
	return fields
}
