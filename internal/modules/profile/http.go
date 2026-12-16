package profile

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"maps"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"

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
	Value any    `json:"value"`
	Error string `json:"error,omitempty"`
}

type formSection struct {
	Key          string            `json:"key"`
	Title        string            `json:"title"`
	Titles       map[string]string `json:"titles,omitempty"`
	Description  string            `json:"description,omitempty"`
	Descriptions map[string]string `json:"descriptions,omitempty"`
	Fields       []formField       `json:"fields"`
}

type form struct {
	URL      string        `json:"url"`
	PatchURL string        `json:"patchUrl,omitempty"`
	Fields   []formField   `json:"fields"`
	Sections []formSection `json:"sections,omitempty"`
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

func (e editor) buildForm(r *web.Request, user owner, input Values, problems map[string]string) (form, error) {
	values, err := e.Load(r.Context(), user.principal)
	if err != nil {
		return form{}, err
	}
	url := profileURL(r)
	view := form{
		URL:      url,
		PatchURL: panelweb.MutationURL(r.Context(), url),
		Fields:   make([]formField, 0, len(e.fields)+1),
	}
	makeItem := func(field Field, raw any) formField {
		if input != nil && input.Has(field.Key) {
			raw = input[field.Key]
		}
		return formField{
			Field: field,
			Value: NormalizeWireValue(field, raw),
			Error: problems[field.Key],
		}
	}
	var nameItem *formField
	if e.account != nil {
		item := makeItem(Field{
			Key:      nameKey,
			Kind:     KindText,
			Label:    "Display name",
			Labels:   map[string]string{"ru": "Отображаемое имя"},
			Required: user.account.DisplayName != "",
		}, user.account.DisplayName)
		nameItem = &item
		view.Fields = append(view.Fields, item)
	}
	byKey := make(map[string]formField, len(e.fields))
	for _, field := range e.fields {
		item := makeItem(field, values[field.Key])
		byKey[field.Key] = item
		view.Fields = append(view.Fields, item)
	}
	if len(e.sections) > 0 {
		view.Sections = make([]formSection, 0, len(e.sections))
		for idx, sec := range e.sections {
			fs := formSection{
				Key:          sec.Key,
				Title:        sec.Title,
				Titles:       maps.Clone(sec.Titles),
				Description:  sec.Description,
				Descriptions: maps.Clone(sec.Descriptions),
				Fields:       make([]formField, 0, len(sec.Fields)+1),
			}
			if idx == 0 && nameItem != nil {
				fs.Fields = append(fs.Fields, *nameItem)
			}
			for _, f := range sec.Fields {
				fs.Fields = append(fs.Fields, byKey[f.Key])
			}
			view.Sections = append(view.Sections, fs)
		}
	}
	return view, nil
}

func (e editor) render(r *web.Request, user owner, input Values, problems map[string]string) *web.Response {
	view, err := e.buildForm(r, user, input, problems)
	if err != nil {
		return failure(err)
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

func (e editor) allowedFields(user owner) map[string]Field {
	allowed := make(map[string]Field, len(e.byKey)+1)
	maps.Copy(allowed, e.byKey)
	if e.account != nil {
		allowed[nameKey] = Field{
			Key:      nameKey,
			Kind:     KindText,
			Label:    "Display name",
			Required: user.account.DisplayName != "",
		}
	}
	return allowed
}

func (e editor) submitted(r *web.Request, user owner) (Values, map[string]string, bool) {
	// A validation error redisplays the full profile. JSON mutations skip
	// Inertia and enhanced forms can omit the shared account props.
	if r.ExpectsJSON() || r.IsAJAX() || !r.Accepts("text/html") ||
		r.Header.Get("X-Inertia") != "" || r.Header.Get("X-Flint-Form") != "" {
		return nil, nil, false
	}
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/x-www-form-urlencoded" || r.URL.RawQuery != "" || r.ParseForm() != nil {
		return nil, nil, false
	}
	return DecodeFormValues(r.PostForm, e.allowedFields(user))
}

func (e editor) save(r *web.Request) *web.Response {
	user, err := e.current(r)
	if err != nil {
		return failure(err)
	}
	input, decodeProblems, ok := e.submitted(r, user)
	if !ok {
		return web.Abort(http.StatusBadRequest)
	}
	// Laravel accepts same-origin requests without a token check. A form
	// opened before another account signed in still belongs to the old session.
	token := r.PostForm.Get("_token")
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(r.Session().Token())) != 1 {
		return web.Text("CSRF token mismatch.").WithStatus(419).WithHeader(adminauth.CSRFMismatchHeader, "1")
	}
	values := input.Clone()
	name := user.account.DisplayName
	if e.account != nil && values.Has(nameKey) {
		rawName, _ := values.String(nameKey)
		name = strings.TrimSpace(rawName)
		delete(values, nameKey)
	}
	problems, err := e.validate(r, user, name, values, decodeProblems)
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

func (e editor) patchJSON(r *web.Request) *web.Response {
	user, err := e.current(r)
	if err != nil {
		return panelweb.PanelRejection(r, http.StatusForbidden, "Access denied.")
	}
	cmd, invalid := panelweb.ReadJSON[struct {
		Values map[string]json.RawMessage `json:"values"`
	}](r)
	if invalid != nil {
		return invalid
	}
	if len(cmd.Values) == 0 {
		return panelweb.CodedResponseError(r, http.StatusBadRequest, "invalid_profile_update",
			"Provide at least one field to update.")
	}
	allowed := e.allowedFields(user)
	unknown := make(map[string]string)
	for key := range cmd.Values {
		if e.reserved(key) && (e.account == nil || key != nameKey) {
			return panelweb.CodedResponseError(r, http.StatusForbidden, "reserved_field",
				"Credential and access fields cannot be edited here.")
		}
		if _, ok := allowed[key]; !ok {
			unknown[key] = "Unknown field."
		}
	}
	if len(unknown) > 0 {
		return profileValidationJSON(r, unknown)
	}

	values, decodeProblems, decodeErr := DecodeJSONPatch(cmd.Values, allowed)
	if decodeErr != nil {
		return panelweb.CodedResponseError(r, http.StatusBadRequest, "invalid_profile_update",
			"Invalid field value type.")
	}
	name := user.account.DisplayName
	if e.account != nil && values.Has(nameKey) {
		if values.IsNull(nameKey) {
			name = ""
		} else {
			rawName, _ := values.String(nameKey)
			name = strings.TrimSpace(rawName)
		}
		delete(values, nameKey)
	}
	problems, err := e.validate(r, user, name, values, decodeProblems)
	if err != nil {
		return failure(err)
	}
	if len(problems) != 0 {
		return profileValidationJSON(r, problems)
	}

	changed, err := e.persist(r.Context(), user, name, values)
	if err != nil {
		var conflict *resource.ConflictError
		if errors.Is(err, adminauth.ErrInvalid) || errors.As(err, &conflict) {
			notice := panelweb.Notice(r, "warning", message(r,
				"This profile changed since you opened it.",
				"Профиль изменился с момента открытия.",
			))
			return web.JSON(struct {
				Code         string                 `json:"code"`
				Message      string                 `json:"message"`
				Notification *panelweb.Notification `json:"notification,omitempty"`
			}{Code: "record_changed", Message: notice.Message, Notification: notice}).WithStatus(http.StatusConflict)
		}
		return failure(err)
	}
	freshUser := user
	if e.account != nil {
		if reloaded, reloadErr := e.account(r); reloadErr == nil {
			freshUser.account = reloaded
		}
	}
	freshForm, err := e.buildForm(r, freshUser, nil, nil)
	if err != nil {
		return failure(err)
	}
	var notice *panelweb.Notification
	if changed {
		notice = panelweb.Notice(r, "success", message(r, "Profile updated.", "Профиль обновлён."))
	}
	return web.JSON(struct {
		Changed      bool                   `json:"changed"`
		Form         form                   `json:"form"`
		Notification *panelweb.Notification `json:"notification,omitempty"`
	}{
		Changed:      changed,
		Form:         freshForm,
		Notification: notice,
	}).WithHeader("Cache-Control", "private, no-store")
}

func profileValidationJSON(r *web.Request, problems map[string]string) *web.Response {
	notice := panelweb.Notice(r, "warning", panelweb.CheckFieldsMessage)
	return web.JSON(struct {
		Code         string                 `json:"code"`
		Message      string                 `json:"message"`
		Errors       map[string]string      `json:"errors"`
		Notification *panelweb.Notification `json:"notification,omitempty"`
	}{
		Code:         panelweb.CheckFieldsCode,
		Message:      notice.Message,
		Errors:       problems,
		Notification: notice,
	}).WithStatus(http.StatusUnprocessableEntity)
}

func message(r *web.Request, en, ru string) string {
	if panelweb.NoticeLocale(r) == "ru" {
		return ru
	}
	return en
}

func (e editor) validate(
	r *web.Request, user owner, name string, values Values, decodeProblems map[string]string,
) (map[string]string, error) {
	problems := make(map[string]string, len(decodeProblems))
	for k, msg := range decodeProblems {
		problems[k] = localizeProblem(r, msg)
	}
	if len(values) != 0 {
		beforeKeys := slices.Sorted(maps.Keys(values))
		messages, err := e.Validate(r.Context(), user.principal, values)
		if err != nil {
			return nil, err
		}
		if !slices.Equal(beforeKeys, slices.Sorted(maps.Keys(values))) {
			return nil, errors.New("profile validation changed the submitted fields")
		}
		for key, text := range messages {
			if _, ok := e.byKey[key]; !ok || strings.TrimSpace(text) == "" {
				return nil, errors.New("invalid profile validation response")
			}
			problems[key] = text
		}
	}
	if e.account != nil && name != user.account.DisplayName && !appearance.ValidDisplayName(name) {
		problems[nameKey] = message(r, "Enter a display name of up to 120 characters.", "Укажите имя длиной до 120 символов.")
	}
	for _, field := range e.fields {
		if !values.Has(field.Key) || !field.Required || problems[field.Key] != "" {
			continue
		}
		if isMissingRequiredValue(field, values) {
			problems[field.Key] = message(r, "This field is required.", "Это обязательное поле.")
		}
	}
	return problems, nil
}

func isMissingRequiredValue(field Field, values Values) bool {
	if values.IsNull(field.Key) {
		return true
	}
	switch field.EffectiveKind() {
	case KindBoolean:
		b, ok := values.Bool(field.Key)
		return !ok || !b
	case KindDate:
		_, ok := values.Date(field.Key)
		return !ok
	default:
		s, ok := values.String(field.Key)
		return !ok || strings.TrimSpace(s) == ""
	}
}

func localizeProblem(r *web.Request, msg string) string {
	switch msg {
	case "This field is required.":
		return message(r, "This field is required.", "Это обязательное поле.")
	case "Choose a valid option.":
		return message(r, "Choose a valid option.", "Выберите допустимое значение.")
	case "Enter a valid date (YYYY-MM-DD).":
		return message(r, "Enter a valid date (YYYY-MM-DD).", "Укажите корректную дату (ГГГГ-ММ-ДД).")
	default:
		return msg
	}
}

func (e editor) persist(ctx context.Context, user owner, name string, values Values) (bool, error) {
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
