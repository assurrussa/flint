package adminauth

import (
	"html/template"
	"net/url"
	"strings"

	"github.com/assurrussa/flint/internal/locale"
)

const (
	guestAutocompleteOff = "off"
	guestTokenField      = "token"
)

type guestField struct {
	Name        string        `json:"name"`
	Label       string        `json:"label"`
	Hint        string        `json:"hint,omitempty"`
	Type        string        `json:"type,omitempty"`
	Auto        string        `json:"auto,omitempty"`
	Min         int           `json:"min,omitzero"`
	Max         int           `json:"max,omitzero"`
	Placeholder string        `json:"placeholder,omitempty"`
	Value       string        `json:"value,omitempty"`
	Concealed   bool          `json:"concealed,omitempty"`
	Choices     []guestChoice `json:"choices,omitempty"`
}

type guestChoice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type guestLink struct {
	URL    string `json:"url"`
	Label  string `json:"label"`
	Button bool   `json:"button,omitempty"`
}

type guestForm struct {
	Action    string            `json:"action"`
	Fields    []guestField      `json:"fields"`
	Hidden    map[string]string `json:"hidden"`
	Submit    string            `json:"submit"`
	Operation string            `json:"operation,omitempty"`
	Variant   string            `json:"variant,omitempty"`
	Remember  string            `json:"remember,omitempty"`
	Forgot    *guestLink        `json:"forgot,omitempty"`
}

type guestScreenView struct {
	Title     string          `json:"title"`
	Summary   string          `json:"summary,omitempty"`
	Notice    string          `json:"notice,omitempty"`
	Message   string          `json:"message,omitempty"`
	Info      string          `json:"info,omitempty"`
	Provider  *guestLink      `json:"provider,omitempty"`
	Forms     []guestForm     `json:"forms"`
	Links     []guestLink     `json:"links"`
	Codes     []string        `json:"codes"`
	Key       string          `json:"key,omitempty"`
	QR        string          `json:"qr,omitempty"`
	Manual    *guestLink      `json:"manual,omitempty"`
	Utilities *guestUtilities `json:"utilities,omitempty"`
}

type guestLocaleLink struct {
	Code       string `json:"code"`
	Label      string `json:"label"`
	ShortLabel string `json:"shortLabel,omitempty"`
	URL        string `json:"url"`
}

type guestUtilities struct {
	English    string            `json:"english,omitempty"`
	Russian    string            `json:"russian,omitempty"`
	Locales    []guestLocaleLink `json:"locales,omitempty"`
	Theme      string            `json:"theme"`
	ThemeLabel string            `json:"themeLabel"`
}

type guestScreenBuilder struct {
	guestScreenView
	data    map[string]any
	base    string
	lang    string
	mode    string
	locales locale.Options
}

func makeGuestScreen(
	screen, title, notice, base, lang, mode string, locales locale.Options, data map[string]any,
) guestScreenView {
	b := guestScreenBuilder{data: data, base: base, lang: lang, mode: mode, locales: locales}
	b.Title, b.Notice = b.text(title), b.text(notice)
	b.Forms, b.Links, b.Codes = []guestForm{}, []guestLink{}, []string{}
	switch screen {
	case guestLogin:
		b.login()
	case guestSetup:
		b.setup()
	case guestInvitation:
		b.invitation()
	case guestSecurity:
		b.security()
	}
	return b.guestScreenView
}

func (b guestScreenBuilder) text(s string) string { return Text(b.lang, s) }
func (b guestScreenBuilder) read(key string) string {
	switch v := b.data[key].(type) {
	case string:
		return v
	case template.URL:
		return string(v)
	default:
		return ""
	}
}
func (b guestScreenBuilder) flag(key string) bool { value, _ := b.data[key].(bool); return value }
func (b guestScreenBuilder) path(s string) string { return strings.TrimSuffix(b.base, "/") + s }
func (b guestScreenBuilder) link(target, label string) guestLink {
	return guestLink{URL: target, Label: b.text(label)}
}

func (b *guestScreenBuilder) add(action, submit string, fields ...guestField) *guestForm {
	b.Forms = append(b.Forms, guestForm{Action: action, Submit: b.text(submit), Fields: fields, Hidden: map[string]string{}})
	f := &b.Forms[len(b.Forms)-1]
	if f.Fields == nil {
		f.Fields = []guestField{}
	}
	return f
}

func (b guestScreenBuilder) email(label string) guestField {
	return guestField{Name: accountEmailField, Label: b.text(label), Type: accountEmailField, Auto: "username", Max: 254}
}

func (b guestScreenBuilder) password(name, label string) guestField {
	field := guestField{Name: name, Label: b.text(label), Type: accountPasswordField, Auto: securityNewPassword, Min: 12}
	if name == accountPasswordField {
		field.Hint = b.text(lengthRequirementHint)
	}
	return field
}

func (b *guestScreenBuilder) enableUtilities() {
	query := func(key, value string) string {
		q := url.Values{key: {value}}
		attempt := b.read(attemptQuery)
		if attempt == "" {
			attempt = b.read(ssoAttemptField)
		}
		if attempt != "" {
			q.Set(attemptQuery, attempt)
		}
		if b.flag("SSOFresh") {
			q.Set("fresh", "1")
		}
		if provider := b.read(ssoProviderField); provider != "" {
			q.Set(providerQuery, provider)
		}
		if link := b.read("SSOLinkIntent"); link != "" {
			q.Set("linkIntent", link)
		}
		return "?" + q.Encode()
	}
	current, next := "System", "Light"
	switch b.mode {
	case ThemeModeLight:
		current, next = "Light", "Dark"
	case ThemeModeDark:
		current, next = "Dark", "System"
	}
	supported := resolvedGuestLocales(b.locales)
	links := make([]guestLocaleLink, 0, len(supported))
	var english, russian string
	for _, spec := range supported {
		href := query("lang", spec.Code)
		links = append(links, guestLocaleLink{
			Code: spec.Code, Label: spec.Label, ShortLabel: spec.ShortLabel, URL: href,
		})
		switch strings.ToLower(spec.Code) {
		case "en":
			english = href
		case "ru":
			russian = href
		}
	}
	b.Utilities = &guestUtilities{
		English: english, Russian: russian, Locales: links, Theme: query("theme", strings.ToLower(next)),
		ThemeLabel: b.text("Theme") + " · " + b.text(current) + " → " + b.text(next),
	}
}

func (b *guestScreenBuilder) login() {
	b.enableUtilities()
	b.Summary, b.Message = b.text("Sign in to the administration panel."), b.text(b.read("message"))
	options, _ := b.data["providers"].([]ssoLoginOption)
	for _, option := range options {
		label := providerText(b.lang, "Sign in with {provider}", option.Label)
		if option.CSRF != "" {
			f := b.add(option.Action, label)
			f.Variant = "sso"
			f.Hidden = map[string]string{ssoCSRFField: option.CSRF, "flow": ssoSignInFlow, attemptQuery: b.read(attemptQuery)}
		} else {
			l := b.link(option.URL, label)
			if len(options) == 1 {
				b.Provider = &l
			} else {
				l.Button = true
				b.Links = append(b.Links, l)
			}
		}
	}
	email := b.email("Email")
	email.Placeholder = "admin@example.com"
	f := b.add(b.read("loginURL"), "Sign in to your account", email, guestField{
		Name: accountPasswordField, Label: b.text("Password"), Type: accountPasswordField, Auto: "current-password",
		Placeholder: b.text("Enter your password"),
	})
	f.Variant, f.Remember, f.Hidden = guestLogin, b.text("Remember me"), map[string]string{attemptQuery: b.read(attemptQuery)}
	if b.flag("mailEnabled") {
		l := b.link(b.path("/auth/forgot"), "Forgot your password?")
		f.Forgot = &l
	}
	if b.flag("recoveryAvailable") {
		b.Links = append(b.Links, b.link(b.path("/auth/recover"), "Recover administrator access"))
	}
	if b.flag("setupAvailable") {
		b.Links = append(b.Links, b.link(b.path("/auth/register"), "Set up the first administrator"))
	}
}

func (b *guestScreenBuilder) setup() {
	b.enableUtilities()
	b.Message = b.text(b.read("message"))
	b.add(b.read("setupURL"), "Create administrator", b.email("Email"), b.password(accountPasswordField, "Password"),
		b.password("confirmation", "Repeat password"), guestField{
			Name: guestTokenField, Label: b.text("Setup token"), Type: accountPasswordField, Auto: guestAutocompleteOff, Min: 64, Max: 64,
		})
	b.Links = append(b.Links, b.link(b.read("loginURL"), "Return to sign in"))
}

func (b *guestScreenBuilder) invitation() {
	b.Message = b.text(b.read("feedback"))
	proof := b.read("proof")
	b.add(b.read("action"), "Set password", guestField{
		Name: "proof", Label: b.text("Invitation code"), Value: proof, Concealed: proof != "", Max: 64, Auto: guestAutocompleteOff,
	}, b.password(accountPasswordField, "Password"), b.password("confirmation", "Repeat password"))
	b.Links = append(b.Links, b.link(b.read("back"), "Return to sign in"))
}

func (b *guestScreenBuilder) security() {
	b.Message = b.text(b.read(viewMessage))
	action := b.read(viewAction)
	if b.flag("Forgot") || b.flag("Recover") || b.flag("SSO") {
		b.enableUtilities()
	}
	if b.flag("SSODenied") {
		provider := b.read("SSOLabel")
		b.Info = providerText(b.lang, "{provider} needs to verify a second factor before you can sign in to Flint.", provider)
		if settings := b.read("SSOSettings"); settings != "" {
			b.Links = append(b.Links, b.link(settings, providerText(b.lang, "Set up two-step verification in {provider}", provider)))
		}
		b.Links = append(b.Links, b.link(b.read("SSORetryURL"), providerText(b.lang, "Start a fresh {provider} sign-in", provider)))
	}
	if b.flag("SSO") {
		b.sso(action)
	}
	if b.flag("Factor") {
		b.factor(action)
	}
	if codes, ok := b.data["Codes"].([]string); ok {
		b.Codes = codes
	}
	if b.flag("Forgot") {
		b.add(action, "Send reset link", b.email("Email"))
	}
	b.reset(action)
	if b.flag("Recover") {
		b.add(action, "Set up a replacement factor", b.email("Administrator email"), guestField{
			Name: guestTokenField, Label: b.text("Owner recovery token"), Type: accountPasswordField, Auto: guestAutocompleteOff, Max: 64,
		})
	}
	if target := b.read(viewContinue); target != "" {
		l := b.link(target, "Continue")
		l.Button = true
		b.Links = append(b.Links, l)
	}
	if b.flag(viewLogin) {
		target := b.path("/login")
		if attempt := b.read(ssoAttemptField); attempt != "" {
			target += "?" + attemptQuery + "=" + url.QueryEscape(attempt)
		}
		b.Links = append(b.Links, b.link(target, "Back to sign in"))
	} else if b.read(viewContinue) == "" {
		b.Links = append(b.Links, b.link(b.base, "Back to Flint"))
	}
}

func (b *guestScreenBuilder) sso(action string) {
	label := "Continue to {provider}"
	if b.read("SSOLinkIntent") != "" {
		label = "Link {provider} account"
	}
	f := b.add(action, providerText(b.lang, label, b.read("SSOLabel")))
	f.Variant = "sso"
	f.Hidden = map[string]string{
		ssoCSRFField: b.read("SSOCSRF"), attemptQuery: b.read(ssoAttemptField), "linkIntent": b.read("SSOLinkIntent"),
	}
	if b.flag("SSOFresh") {
		f.Hidden["fresh"] = "1"
	}
}

func (b *guestScreenBuilder) factor(action string) {
	if b.flag("SelectFactor") {
		choices := []guestChoice{{Value: "totp", Label: b.text("Authenticator app")}}
		if b.flag("ShowEmail") {
			choices = append(choices, guestChoice{Value: accountEmailField, Label: b.text("Email")})
		}
		field := guestField{Name: "kind", Label: b.text("Verification method"), Choices: choices}
		b.add(action, "Continue", field).Operation = factorSetupAction
		return
	}
	b.QR, b.Key = b.read("SetupQR"), b.read("Secret")
	if b.flag("RecoveryOnly") {
		b.Info = b.text("Email verification is unavailable. Use a saved recovery code to sign in.")
	}
	if b.flag("EmailCode") {
		f := b.add(action, "Send a new email code")
		f.Operation, f.Variant = sendCodeAction, "secondary"
	}
	label := "Verification code"
	if b.flag("RecoveryOnly") {
		label = "Recovery code"
	} else if b.read("Mode") == factorLoginMode {
		label = "Verification or recovery code"
	}
	field := guestField{Name: securityCodeField, Label: b.text(label), Auto: securityOTPAutocomplete, Max: 32}
	b.add(action, "Verify", field).Operation = factorConfirmAction
}

func (b *guestScreenBuilder) reset(action string) {
	manual := b.read(viewManualCodeURL)
	if !b.flag("Reset") {
		if manual != "" {
			b.Links = append(b.Links, b.link(manual, "Enter a reset code"))
		}
		return
	}
	b.add(action, "Save new password", guestField{
		Name: guestTokenField, Label: b.text("Reset code"), Auto: securityOTPAutocomplete, Max: 52, Concealed: b.flag("HasResetToken"),
	}, b.password(accountPasswordField, "New password"), b.password(securityConfirmField, "Confirm password"))
	if manual != "" {
		l := b.link(manual, "Enter a reset code")
		b.Manual = &l
	}
	b.Links = append(b.Links, b.link(b.path("/auth/forgot"), "Request a reset link"))
}
