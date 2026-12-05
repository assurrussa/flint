package adminauth

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/assurrussa/gonotify/templates"
)

//go:embed mailtemplates
var embeddedMail embed.FS

const defaultBrand = "Flint"

type (
	mailContextKey   struct{}
	mailPresentation struct{ language, brand string }
)

func WithMailPresentation(ctx context.Context, language, brand string) context.Context {
	return context.WithValue(ctx, mailContextKey{}, mailPresentation{language, brand})
}

type MailData struct {
	Brand, Name, Code, Link, ManualLink, Change, Purpose string
	ValidMinutes                                         int
}

type mailCatalog struct{ en, ru templates.PreloadableRenderer }

var defaultCatalog = newMailCatalog(nil)

func newMailCatalog(overrides fs.FS) mailCatalog {
	return mailCatalog{mailRenderer(overrides, "en"), mailRenderer(overrides, "ru")}
}

func mailRenderer(overrides fs.FS, language string) templates.PreloadableRenderer {
	base, _ := fs.Sub(embeddedMail, "mailtemplates/"+language)
	if overrides == nil {
		return templates.NewCached(base)
	}
	return templates.NewCached(mailOverlay{base: base, host: overrides, language: language})
}

type mailOverlay struct {
	base, host fs.FS
	language   string
}

func (o mailOverlay) Open(name string) (fs.File, error) {
	if f, err := o.host.Open(path.Join(o.language, name)); !errors.Is(err, fs.ErrNotExist) {
		return f, err
	}
	return o.base.Open(name)
}

func (o mailOverlay) ReadDir(name string) ([]fs.DirEntry, error) {
	base, baseErr := fs.ReadDir(o.base, name)
	host, hostErr := fs.ReadDir(o.host, path.Join(o.language, name))
	if hostErr != nil && !errors.Is(hostErr, fs.ErrNotExist) {
		return nil, hostErr
	}
	if baseErr != nil && hostErr != nil {
		return nil, baseErr
	}
	merged := make(map[string]fs.DirEntry, len(base)+len(host))
	for _, entry := range base {
		merged[entry.Name()] = entry
	}
	for _, entry := range host {
		merged[entry.Name()] = entry
	}
	entries := make([]fs.DirEntry, 0, len(merged))
	for _, entry := range merged {
		entries = append(entries, entry)
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, nil
}

func (catalog mailCatalog) validate(resetMinutes int) error {
	samples := [...]struct {
		kind string
		data MailData
	}{
		{"code", MailData{Code: "004567", Purpose: "contact"}},
		{"password_reset", MailData{
			Code: "example-reset-code", Link: "https://example.test" + PasswordResetPath + "#token=example",
			ManualLink: "https://example.test" + ManualPasswordResetPath, ValidMinutes: resetMinutes,
		}},
		{"email_change_requested", MailData{}},
		{"security_changed", MailData{Change: "Your sign-in method changed."}},
	}
	for _, language := range []struct {
		name     string
		renderer templates.PreloadableRenderer
	}{{"en", catalog.en}, {"ru", catalog.ru}} {
		if err := language.renderer.Preload(); err != nil {
			return fmt.Errorf("flint mail templates (%s): %w", language.name, err)
		}
		for _, sample := range samples {
			sample.data.Brand = defaultBrand
			// Pre-existing accounts and host-owned OTP messages can omit a name.
			for _, name := range []string{"", "Example User"} {
				sample.data.Name = name
				if _, err := renderMail(language.renderer, sample.kind, sample.data); err != nil {
					return fmt.Errorf("flint mail template %s/%s: %w", language.name, sample.kind, err)
				}
			}
		}
	}
	return nil
}

func renderMail(renderer templates.Renderer, kind string, data MailData) (templates.RenderedContent, error) {
	message, err := renderer.Render(kind, data)
	if err != nil {
		return message, err
	}
	message.Subject = strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(message.Subject))
	message.Text = strings.TrimSpace(message.Text)
	message.HTML = strings.TrimSpace(message.HTML)
	if message.Subject == "" || message.Text == "" || message.HTML == "" {
		return message, errors.New("subject, plain text and HTML are required")
	}
	return message, nil
}

// PrepareTemplates validates the built-in and any host-provided mail templates.
func (s Settings) PrepareTemplates() (Settings, error) {
	if s.Mail == nil && s.Templates == nil {
		return s, nil
	}
	catalog := newMailCatalog(s.Templates)
	if err := catalog.validate(s.passwordResetMinutes()); err != nil {
		return s, err
	}
	s.mailCatalog = &catalog
	return s, nil
}

func EnqueueTemplate(
	ctx context.Context, s Settings, to, event, kind string, data MailData, secret bool, expiresAt time.Time,
) (string, error) {
	if s.Mail == nil {
		return "", nil
	}
	presentation, _ := ctx.Value(mailContextKey{}).(mailPresentation)
	if data.Brand == "" {
		data.Brand = presentation.brand
	}
	if data.Brand == "" {
		data.Brand = defaultBrand
	}
	catalog := s.mailCatalog
	if catalog == nil {
		catalog = &defaultCatalog
	}
	renderer := catalog.en
	if presentation.language == "ru" {
		renderer = catalog.ru
	}
	if kind == "security_changed" {
		data.Change = securityChangeText(presentation.language, event)
	}
	message, err := renderMail(renderer, kind, data)
	if err != nil {
		return "", err
	}
	return EnqueueDelivery(ctx, Delivery{
		To: to, Event: event, Subject: message.Subject, Text: message.Text, HTML: message.HTML,
		Secret: secret, ExpiresAt: expiresAt,
	})
}

func securityChangeText(language, event string) string {
	translations := map[string][2]string{
		"factor_changed":           {"Your two-factor sign-in method changed.", "Изменён способ двухфакторного входа."},
		"factor_disabled":          {"Two-factor sign-in was disabled.", "Двухфакторный вход отключён."},
		"password_changed":         {"Your password changed.", "Ваш пароль изменён."},
		"password_reset_completed": {"Your password was reset.", "Ваш пароль сброшен."},
		"email_changed":            {"Your email address changed.", "Ваш адрес электронной почты изменён."},
		"sso_linked":               {"An AuthHub identity was linked.", "Привязана учётная запись AuthHub."},
		"sso_unlinked":             {"An AuthHub identity was unlinked.", "Учётная запись AuthHub отвязана."},
	}
	text, ok := translations[event]
	if !ok {
		text = [2]string{"Your account security settings changed.", "Изменены настройки безопасности аккаунта."}
	}
	if language == "ru" {
		return text[1]
	}
	return text[0]
}
