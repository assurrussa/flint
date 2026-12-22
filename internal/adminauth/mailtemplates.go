package adminauth

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/mail"

	"github.com/assurrussa/flint/internal/locale"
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

// MailAction holds the values passed to Laravel's mail button template.
type MailAction struct {
	Label, URL, Align string
	Secondary         bool
}

// PrimaryAction supplies the native Laravel button with the private action URL.
func (d MailData) PrimaryAction(label string) MailAction {
	return MailAction{Label: label, URL: d.Link}
}

// WithRenderedBody supplies a legacy layout with the already-rendered body
// and the original message. HTML remains html/template's safe, escaped value.
func (d MailData) WithRenderedBody(content any) map[string]any {
	return map[string]any{"Content": content, "Data": d}
}

const panelMailViews = "flint-auth-mail"

// PrepareTemplates preflights both locales with the configured lifetime before serving requests.
func (s Settings) PrepareTemplates() (Settings, error) {
	return s.prepareTemplates(panelMailViews)
}

// PrepareOTPTemplates keeps a standalone OTP adapter's overrides independent of panel mail.
func (s Settings) PrepareOTPTemplates(prefix string) (Settings, error) {
	return s.prepareTemplates("flint-otp-mail-" + prefix)
}

func (s Settings) prepareTemplates(namespace string) (Settings, error) {
	if s.Mail == nil && s.Templates == nil {
		return s, nil
	}
	catalog, err := newMailCatalog(namespace, s.Templates, s.passwordResetMinutes())
	if err != nil {
		return s, err
	}
	s.mailCatalog = catalog
	return s, nil
}

// RegisterMailViews installs the effective mail files in the host application's native view registry.
func (s Settings) RegisterMailViews(registrar *laravel.Registrar) {
	if catalog := s.mailCatalog; catalog != nil {
		registrar.Views(catalog.namespace, catalog.views)
		return
	}
	// Keep published package views valid even when delivery is disabled later.
	base, _ := fs.Sub(embeddedMail, "mailtemplates")
	registrar.Views(panelMailViews, base)
}

type renderedMail struct{ Subject, Text, HTML string }

// Render the subject as a plain Laravel view, then supply it as the native Message.Subject.
// This is content preparation only. Laravel's preview sender and generated email ID are
// never persisted or sent; the worker owns the transport envelope and idempotency key.
func renderMail(ctx context.Context, namespace, language, kind string, data MailData) (renderedMail, error) {
	name := namespace + "::" + language + "." + kind
	preview := mail.Message{From: mail.Addr("preview@flint.invalid"), Data: data, TextView: name + ".subject"}
	subject, err := mail.Render(ctx, preview)
	if err != nil {
		return renderedMail{}, err
	}
	preview.Subject = cleanSubject(subject.Text)
	preview.View, preview.TextView = name+".body", name+".body"
	body, err := mail.Render(ctx, preview)
	if err != nil {
		return renderedMail{}, err
	}
	content := renderedMail{Subject: body.Subject, Text: strings.TrimSpace(body.Text), HTML: strings.TrimSpace(body.HTML)}
	if content.Subject == "" || content.Text == "" || content.HTML == "" {
		return renderedMail{}, errors.New("subject, plain text and HTML are required")
	}
	return content, nil
}

func cleanSubject(value string) string {
	return strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(value))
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
	namespace, language := panelMailViews, "en"
	if s.mailCatalog != nil {
		namespace = s.mailCatalog.namespace
	}
	if locale.Base(presentation.language) == "ru" {
		language = "ru"
	}
	if kind == "security_changed" {
		data.Change = securityChangeText(presentation.language, event)
	}
	message, err := renderMail(ctx, namespace, language, kind, data)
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
		"sso_linked":               {"An SSO identity was linked.", "Привязана учётная запись SSO."},
		"sso_unlinked":             {"An SSO identity was unlinked.", "Учётная запись SSO отвязана."},
	}
	text, ok := translations[event]
	if !ok {
		text = [2]string{"Your account security settings changed.", "Изменены настройки безопасности аккаунта."}
	}
	if locale.Base(language) == "ru" {
		return text[1]
	}
	return text[0]
}
