package profile

import (
	"context"
	"crypto/subtle"
	"errors"
	"maps"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

type formField struct {
	Field
	Value string `json:"value"`
	Error string `json:"error,omitempty"`
}

type form struct {
	URL    string      `json:"url"`
	Fields []formField `json:"fields"`
}

type owner struct {
	principal panel.Principal
	account   adminauth.Account
}

func (e editor) current(r *web.Request) (owner, error) {
	p, ok := panel.PrincipalFrom(r.Context())
	if !ok || !p.Valid() || !r.HasSession() || !accesscheck.AllowsMutation(r.Context()) {
		return owner{}, resource.ErrForbidden
	}
	if e.account == nil {
		return owner{principal: p}, nil
	}
	a, err := e.account(r)
	if errors.Is(err, adminauth.ErrInvalid) {
		return owner{}, resource.ErrForbidden
	}
	if err != nil {
		return owner{}, err
	}
	if p.Namespace != panel.AdminNamespace || p.Subject != strconv.FormatInt(a.ID, 10) {
		return owner{}, resource.ErrForbidden
	}
	return owner{principal: p, account: a}, nil
}

func failure(err error) *web.Response {
	switch {
	case errors.Is(err, resource.ErrForbidden):
		return web.Abort(http.StatusForbidden)
	case errors.Is(err, adminauth.ErrInvalid):
		return web.Abort(http.StatusConflict)
	default:
		return web.Fail(err)
	}
}

func (e editor) show(r *web.Request) *web.Response {
	user, err := e.current(r)
	if err != nil {
		return failure(err)
	}
	return e.render(r, user, nil, nil)
}

func (e editor) render(r *web.Request, user owner, input, problems map[string]string) *web.Response {
	values, err := e.Load(r.Context(), user.principal)
	if err != nil {
		return failure(err)
	}
	view := form{URL: profileURL(r), Fields: make([]formField, 0, len(e.Fields)+1)}
	add := func(field Field, value string) {
		if raw, ok := input[field.Key]; ok {
			value = raw
		}
		view.Fields = append(view.Fields, formField{Field: field, Value: value, Error: problems[field.Key]})
	}
	if e.account != nil {
		add(Field{
			Key: nameKey, Label: "Display name", Labels: map[string]string{"ru": "Отображаемое имя"},
			Required: user.account.DisplayName != "",
		}, user.account.DisplayName)
	}
	for _, field := range e.Fields {
		add(field, values[field.Key])
	}
	response := inertia.Render(page, inertia.Props{"profileForm": view})
	if len(problems) > 0 {
		return response.WithStatus(http.StatusUnprocessableEntity)
	}
	return response
}

func profileURL(r *web.Request) string {
	return panelweb.URL(panelweb.BasePath(r.Context()), panelweb.ProfilePath)
}

func (e editor) submitted(r *web.Request) (map[string]string, bool) {
	// A validation error redisplays the full profile. JSON mutations skip
	// Inertia and enhanced forms can omit the shared account props.
	if r.ExpectsJSON() || r.IsAJAX() || !r.Accepts("text/html") ||
		r.Header.Get("X-Inertia") != "" || r.Header.Get("X-Flint-Form") != "" {
		return nil, false
	}
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/x-www-form-urlencoded" || r.URL.RawQuery != "" || r.ParseForm() != nil {
		return nil, false
	}
	values := make(map[string]string, len(r.PostForm))
	for key, parts := range r.PostForm {
		if len(parts) != 1 || !utf8.ValidString(parts[0]) {
			return nil, false
		}
		if key == "_token" {
			continue
		}
		if !e.keys[key] && (e.account == nil || key != nameKey) {
			return nil, false
		}
		values[key] = parts[0]
	}
	return values, len(values) > 0
}

func (e editor) save(r *web.Request) *web.Response {
	user, err := e.current(r)
	if err != nil {
		return failure(err)
	}
	input, ok := e.submitted(r)
	if !ok {
		return web.Abort(http.StatusBadRequest)
	}
	// Laravel accepts same-origin requests without a token check. A form
	// opened before another account signed in still belongs to the old session.
	token := r.PostForm.Get("_token")
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(r.Session().Token())) != 1 {
		return web.Text("CSRF token mismatch.").WithStatus(419).WithHeader(adminauth.CSRFMismatchHeader, "1")
	}
	values := maps.Clone(input)
	name := user.account.DisplayName
	if raw, present := values[nameKey]; e.account != nil && present {
		name = strings.TrimSpace(raw)
		delete(values, nameKey)
	}
	problems, err := e.validate(r, user, name, values)
	if err != nil {
		return failure(err)
	}
	if len(problems) != 0 {
		return e.render(r, user, input, problems)
	}
	changed, err := e.persist(r.Context(), user, name, values)
	if err != nil {
		return failure(err)
	}
	if changed {
		panelweb.FlashNotice(r, panelweb.Notice(r, "success", message(r, "Profile updated.", "Профиль обновлён.")))
	}
	return web.Redirect(profileURL(r)).WithStatus(http.StatusSeeOther)
}

func message(r *web.Request, en, ru string) string {
	if panelweb.NoticeLocale(r) == "ru" {
		return ru
	}
	return en
}

func (e editor) validate(r *web.Request, user owner, name string, values map[string]string) (map[string]string, error) {
	problems := make(map[string]string)
	if len(values) != 0 {
		count := len(values)
		messages, err := e.Validate(r.Context(), user.principal, values)
		if err != nil {
			return nil, err
		}
		if len(values) != count || !e.submittedKeysOnly(r, values) {
			return nil, errors.New("profile validation changed the submitted fields")
		}
		for key, text := range messages {
			if !e.keys[key] || strings.TrimSpace(text) == "" {
				return nil, errors.New("invalid profile validation response")
			}
			problems[key] = text
		}
	}
	if name != user.account.DisplayName && !appearance.ValidDisplayName(name) {
		problems[nameKey] = message(r, "Enter a display name of up to 120 characters.", "Укажите имя длиной до 120 символов.")
	}
	for _, field := range e.Fields {
		if value, ok := values[field.Key]; ok && field.Required && strings.TrimSpace(value) == "" && problems[field.Key] == "" {
			problems[field.Key] = message(r, "This field is required.", "Это обязательное поле.")
		}
	}
	return problems, nil
}

func (e editor) submittedKeysOnly(r *web.Request, values map[string]string) bool {
	for key := range values {
		if !e.keys[key] || r.PostForm[key] == nil {
			return false
		}
	}
	return true
}

func (e editor) persist(ctx context.Context, user owner, name string, values map[string]string) (bool, error) {
	if e.account == nil {
		return e.Save(ctx, user.principal, values)
	}
	var changed bool
	err := adminauth.UpdateProfile(ctx, user.account, name, func(tx context.Context) error {
		if len(values) == 0 {
			return nil
		}
		var err error
		changed, err = e.Save(tx, user.principal, values)
		return err
	})
	return changed || user.account.DisplayName != name, err
}
