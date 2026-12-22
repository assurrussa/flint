package notifprefs

import (
	"errors"
	"mime"
	"net/http"
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/locale"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	notificationDestination     = "flint.settings.notifications"
	notificationPath            = "/settings/notifications"
	preferencesFlash            = "flint.notifications.feedback"
	notificationPreferencesPage = "Flint/Settings/Notifications"
)

// Bind adds the preferences endpoints to the panel's private copy of the module.
func (c *Service) Bind(module panelweb.Module, base string) panelweb.Module {
	validate := module.Validate
	module.Validate = func() error {
		if err := c.Validate(); err != nil {
			return err
		}
		if validate != nil {
			return validate()
		}
		return nil
	}
	panelweb.SetRequiredTables(&module, map[string][]string{
		notifyTable: {notifyAccount, notifyEvent, notifyChannel},
	})
	module.Migrations = append(module.Migrations, Migration())
	if c.Headless {
		return module
	}
	identity := func(r *web.Request) error {
		p, ok := panel.PrincipalFrom(r)
		if !ok || !p.Valid() {
			return resource.ErrForbidden
		}
		return nil
	}
	routes := []panelweb.Route{
		(panelweb.Route{
			Method: http.MethodGet, Path: notificationPath,
			Authorize: identity, Handler: c.page, Page: notificationPreferencesPage,
		}).WithNavigation(panelweb.Navigation{
			ID: notificationDestination, Parent: panelweb.SettingsID, Hidden: true,
			Title: "Notifications", Titles: map[string]string{"ru": "Уведомления"},
		}),
		{Method: http.MethodPost, Path: notificationPath, Destination: notificationDestination, Authorize: identity, Handler: c.save},
	}
	if c.TelegramTest != nil {
		routes = append(routes, panelweb.Route{
			Method: http.MethodPost, Path: notificationPath + "/test", Destination: notificationDestination,
			Authorize: identity, Handler: c.testTelegram,
		})
	}
	module.Requires = append(module.Requires, panelweb.SettingsID)
	module.Routes = append(module.Routes, routes...)
	module.Settings = append(module.Settings, panelweb.Setting{
		ID: notificationDestination, Group: panelweb.SettingSecurity,
		Title: "Notifications", Titles: map[string]string{"ru": "Уведомления"},
		Order: 60, URL: panelweb.URL(base, notificationPath), Authorize: identity, SettingsPage: true,
	})
	return module
}

type notificationOption struct {
	Value       string `json:"value"`
	Label       string `json:"label"`
	Selected    bool   `json:"selected"`
	Unavailable bool   `json:"unavailable"`
}

type notificationRow struct {
	ID       string               `json:"id"`
	Title    string               `json:"title"`
	Required bool                 `json:"required"`
	Options  []notificationOption `json:"options"`
}

func notificationLabel(id string, ru bool) string {
	switch id {
	case Mail:
		if ru {
			return "Почта"
		}
		return "Email"
	case Telegram:
		return "Telegram"
	default:
		return id
	}
}

func (kind Kind) formRow(choice, lang string, contacts map[string]Contact) notificationRow {
	base := locale.Base(lang)
	ru := base == "ru"
	title := kind.Titles[lang]
	if title == "" {
		title = kind.Titles[base]
	}
	if title == "" {
		title = kind.Title
	}
	defaultLabel, offLabel, staleLabel := "Project default: ", "Off", "Unavailable"
	if ru {
		defaultLabel, offLabel, staleLabel = "По умолчанию: ", "Не отправлять", "Недоступно"
	}
	defaultLabel += notificationLabel(kind.Default, ru)
	if _, ok := verifiedContact(contacts, kind.Default); !ok {
		defaultLabel += " (" + staleLabel + ")"
	}
	defaultSelected := choice == "" || choice == Default || choice == Off && kind.Required
	options := []notificationOption{{Value: Default, Label: defaultLabel, Selected: defaultSelected}}
	for _, channel := range kind.Channels {
		if _, ok := verifiedContact(contacts, channel); ok {
			options = append(options, notificationOption{
				Value: channel, Label: notificationLabel(channel, ru), Selected: choice == channel,
			})
		}
	}
	if !kind.Required {
		options = append(options, notificationOption{Value: Off, Label: offLabel, Selected: choice == Off})
	}
	if !slices.ContainsFunc(options, func(o notificationOption) bool { return o.Selected }) {
		options = append(options, notificationOption{Label: staleLabel, Selected: true, Unavailable: true})
	}
	return notificationRow{ID: kind.ID, Title: title, Required: kind.Required, Options: options}
}

func (c *Service) page(r *web.Request) *web.Response {
	principal, _ := panel.PrincipalFrom(r)
	contacts, err := c.VerifiedContacts(r, principal)
	if err != nil {
		return web.Fail(err)
	}
	choices, err := readChoices(r, principal)
	if err != nil {
		return web.Fail(err)
	}
	lang := panelweb.NoticeLocale(r)
	rows := make([]notificationRow, 0, len(c.Kinds))
	for _, kind := range c.Kinds {
		rows = append(rows, kind.formRow(choices[kind.ID], lang, contacts))
	}
	_, telegram := c.probeContact(r, contacts)
	feedback, _ := r.Session().Value[string](preferencesFlash)
	if feedback != "" {
		inertia.Flash(r, "notificationFeedback", feedback)
	}
	items, _ := panelweb.RequestSettings(r)
	back, backLabel := panelweb.SettingsReturn(r)
	testURL := panelURL(r, notificationPath+"/test")
	return inertia.Render(notificationPreferencesPage, inertia.Props{
		panelweb.SettingsItemsProp: items,
		"settingsFormActions":      []string{testURL},
		"notificationPreferences": map[string]any{
			"rows": rows, "action": panelURL(r, notificationPath),
			"testAction": testURL, "canTest": telegram,
			"back": back, "backLabel": backLabel,
		},
	}).WithHeader("Cache-Control", "private, no-store")
}

// Only accept URL-encoded form bodies with whitelisted fields. In particular,
// browser input never controls the recipient, channel payload or principal.
func preferenceForm(r *web.Request, fields ...string) bool {
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/x-www-form-urlencoded" || r.URL.RawQuery != "" {
		return false
	}
	if err := r.ParseForm(); err != nil {
		return false
	}
	for key, values := range r.PostForm {
		if len(values) != 1 || key != "_token" && !slices.Contains(fields, key) {
			return false
		}
	}
	for _, key := range fields {
		if r.PostForm.Get(key) == "" {
			return false
		}
	}
	return true
}

func (c *Service) save(r *web.Request) *web.Response {
	if !preferenceForm(r, "event", notifyChannel) {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	principal, _ := panel.PrincipalFrom(r)
	err := c.Set(r, principal, r.PostForm.Get("event"), r.PostForm.Get(notifyChannel))
	switch {
	case errors.Is(err, ErrKind), errors.Is(err, ErrChoice), errors.Is(err, ErrNoRoute):
		return web.Abort(http.StatusUnprocessableEntity)
	case err != nil:
		return web.Fail(err)
	}
	r.Session().Flash(preferencesFlash, "saved")
	return redirect(panelURL(r, notificationPath))
}

func (c *Service) probeContact(
	r *web.Request, contacts map[string]Contact,
) (Contact, bool) {
	contact, ok := verifiedContact(contacts, Telegram)
	return contact, ok && c.TelegramTest != nil && c.TelegramTest.Ready(r, contact.Name, contact.Value)
}

func (c *Service) testTelegram(r *web.Request) *web.Response {
	if !preferenceForm(r) {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	principal, _ := panel.PrincipalFrom(r)
	contacts, err := c.VerifiedContacts(r, principal)
	if err != nil {
		return web.Fail(err)
	}
	contact, ok := c.probeContact(r, contacts)
	if !ok {
		return web.Abort(http.StatusForbidden)
	}
	key := "flint:notification-probe:" + panelstore.Table(r, notifyTable) + ":" + panel.PreferenceKey(principal)
	limit := rate.PerMinute(1)
	if _, err := rate.Attempt(r, key, limit); err != nil {
		return web.Fail(err)
	}
	// A discard cache acknowledges writes without retaining buckets. Confirm the
	// reservation before invoking a provider, even when using a custom cache.
	_, err = rate.Check(r, key, limit)
	if _, limited := errors.AsType[*rate.TooManyAttemptsError](err); !limited {
		return web.Abort(http.StatusServiceUnavailable)
	}
	if err := c.TelegramTest.Send(r, contact.Name, contact.Value); err != nil {
		return web.Fail(err)
	}
	r.Session().Flash(preferencesFlash, "accepted")
	return redirect(panelURL(r, notificationPath))
}

func panelURL(r *web.Request, path string) string {
	return panelweb.URL(panelweb.BasePath(r.Context()), path)
}

func redirect(target string) *web.Response {
	return web.Redirect(target).WithStatus(http.StatusSeeOther)
}
