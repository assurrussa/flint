package flint

import (
	"errors"
	"mime"
	"net/http"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/appearance"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	notificationPath = "/settings/notifications"
	notificationURL  = panelPath + notificationPath
	preferencesFlash = "flint.notifications.feedback"
)

func (c *NotificationPreferencesConfig) module() Module {
	identity := func(r *web.Request) error {
		p, ok := PrincipalFrom(r)
		if !ok || !p.Valid() {
			return resource.ErrForbidden
		}
		return nil
	}
	routes := []Route{
		{Method: http.MethodGet, Path: notificationPath, Authorize: identity, Handler: c.page},
		{Method: http.MethodPost, Path: notificationPath, Authorize: identity, Handler: c.save},
	}
	if c.TelegramTest != nil {
		routes = append(routes, Route{
			Method: http.MethodPost, Path: notificationPath + "/test", Authorize: identity, Handler: c.testTelegram,
		})
	}
	return Module{
		ID: "flint.notifications", Requires: []string{panelweb.SettingsID}, Validate: c.validate,
		Migrations: []db.Migration{notificationMigration()}, Routes: routes,
		Settings: []Setting{{
			ID: "flint.settings.notifications", Group: SettingSecurity,
			Title: "Notifications", Titles: map[string]string{"ru": "Уведомления"},
			Order: 60, URL: notificationURL, Authorize: identity,
		}},
	}
}

type notificationOption struct {
	Value       string
	Label       string
	Selected    bool
	Unavailable bool
}

type notificationRow struct {
	ID       string
	Title    string
	Required bool
	Options  []notificationOption
}

func notificationLabel(id string, ru bool) string {
	switch id {
	case NotificationMail:
		if ru {
			return "Почта"
		}
		return "Email"
	case NotificationTelegram:
		return "Telegram"
	default:
		return id
	}
}

func (kind NotificationKind) formRow(choice, lang string, contacts map[string]NotificationContact) notificationRow {
	ru := lang == "ru"
	title := kind.Titles[lang]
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
	defaultSelected := choice == "" || choice == preferenceDefault || choice == preferenceOff && kind.Required
	options := []notificationOption{{Value: preferenceDefault, Label: defaultLabel, Selected: defaultSelected}}
	for _, channel := range kind.Channels {
		if _, ok := verifiedContact(contacts, channel); ok {
			options = append(options, notificationOption{
				Value: channel, Label: notificationLabel(channel, ru), Selected: choice == channel,
			})
		}
	}
	if !kind.Required {
		options = append(options, notificationOption{Value: preferenceOff, Label: offLabel, Selected: choice == preferenceOff})
	}
	if !slices.ContainsFunc(options, func(o notificationOption) bool { return o.Selected }) {
		options = append(options, notificationOption{Label: staleLabel, Selected: true, Unavailable: true})
	}
	return notificationRow{ID: kind.ID, Title: title, Required: kind.Required, Options: options}
}

// Native forms are reached by a full visit from either shell. Keep the host's
// palette/mode, session binding and server-side CSRF rather than shipping a second client.
func notificationView(r *web.Request, state *PanelState) *web.Request {
	theme := panelweb.StateData(state).Appearance
	return view.Share(r, "flintPreferenceTheme", map[string]any{
		"Mode": theme.Mode, "Palette": theme.Project.Palette, "Style": appearance.AuthStyle(theme.Project),
		"Profile": state.HasModule(panelweb.ProfileID),
	})
}

func (c *NotificationPreferencesConfig) page(r *web.Request) *web.Response {
	if r.Header.Get("X-Inertia") != "" {
		return inertia.Location(notificationURL)
	}
	principal, _ := PrincipalFrom(r)
	contacts, err := c.VerifiedContacts(r, principal)
	if err != nil {
		return web.Fail(err)
	}
	choices, err := readNotificationChoices(r, principal)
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
	return web.View("flint::notification-preferences", map[string]any{
		"Rows": rows, "Lang": lang, "Russian": lang == "ru", "Action": notificationURL,
		"TelegramTest": telegram, "Feedback": feedback,
	})
}

// Only accept the native form's whitelisted POST body fields. In particular,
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

func (c *NotificationPreferencesConfig) save(r *web.Request) *web.Response {
	if !preferenceForm(r, "event", notifyChannel) {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	kind, err := c.kind(r.PostForm.Get("event"))
	if err != nil {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	principal, _ := PrincipalFrom(r)
	choice := r.PostForm.Get(notifyChannel)
	switch choice {
	case preferenceDefault:
	case preferenceOff:
		if kind.Required {
			return web.Abort(http.StatusUnprocessableEntity)
		}
	default:
		if !slices.Contains(kind.Channels, choice) {
			return web.Abort(http.StatusUnprocessableEntity)
		}
		contacts, err := c.VerifiedContacts(r, principal)
		if err != nil {
			return web.Fail(err)
		}
		if _, ok := verifiedContact(contacts, choice); !ok {
			return web.Abort(http.StatusUnprocessableEntity)
		}
	}
	if err := saveNotificationChoice(r, principal, kind.ID, choice); err != nil {
		return web.Fail(err)
	}
	r.Session().Flash(preferencesFlash, "saved")
	return authRedirect(notificationURL)
}

func (c *NotificationPreferencesConfig) probeContact(
	r *web.Request, contacts map[string]NotificationContact,
) (NotificationContact, bool) {
	contact, ok := verifiedContact(contacts, NotificationTelegram)
	return contact, ok && c.TelegramTest != nil && c.TelegramTest.Ready(r, contact.Name, contact.Value)
}

func (c *NotificationPreferencesConfig) testTelegram(r *web.Request) *web.Response {
	if !preferenceForm(r) {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	principal, _ := PrincipalFrom(r)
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
	return authRedirect(notificationURL)
}
