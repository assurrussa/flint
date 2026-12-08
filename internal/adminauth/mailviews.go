package adminauth

import (
	"context"
	"errors"
	"fmt"
	htmltemplate "html/template"
	"io"
	"io/fs"
	"path"
	"strings"
	texttemplate "text/template"

	"go.laravel.com/view"
)

// The message files are real package views. Only configured legacy overrides need
// adapting; Laravel can still publish and override the resulting .html/.txt files.
type mailCatalog struct {
	namespace string
	views     mailViews
}

type mailViews struct {
	fs.FS
	overrides map[string]string
}

func (v mailViews) Open(name string) (fs.File, error) {
	f, err := v.FS.Open(name)
	source, overridden := v.overrides[name]
	if err != nil || !overridden {
		return f, err
	}
	info, statErr := f.Stat()
	if err := errors.Join(statErr, f.Close()); err != nil {
		return nil, err
	}
	return &mailFile{Reader: strings.NewReader(source), info: info}, nil
}

type mailFile struct {
	*strings.Reader
	info fs.FileInfo
}

type mailFileInfo struct {
	fs.FileInfo
	size int64
}

func (i mailFileInfo) Size() int64             { return i.size }
func (f *mailFile) Stat() (fs.FileInfo, error) { return mailFileInfo{f.info, f.Size()}, nil }
func (*mailFile) Close() error                 { return nil }

func mailSamples(minutes int) map[string]MailData {
	return map[string]MailData{
		"code": {Code: "004567", Purpose: "contact"},
		"password_reset": {
			Code: "example-code", Link: "https://example.test" + PasswordResetPath + "#token=example",
			ManualLink: "https://example.test" + ManualPasswordResetPath, ValidMinutes: minutes,
		},
		"email_change_requested": {},
		"admin_invite":           {Link: "https://example.test/admin/auth/invitation/example#proof=example"},
		"security_changed":       {Change: "Your sign-in method changed."},
	}
}

const mailSubject = "subject"

type mailPart struct{ name, legacy string }

func newMailCatalog(namespace string, host fs.FS, minutes int) (*mailCatalog, error) {
	base, err := fs.Sub(embeddedMail, "mailtemplates")
	if err != nil {
		return nil, err
	}
	c := &mailCatalog{namespace: namespace, views: mailViews{FS: base, overrides: make(map[string]string)}}
	for _, lang := range []string{"en", "ru"} {
		for kind, sample := range mailSamples(minutes) {
			for _, part := range []mailPart{{"subject.txt", mailSubject}, {"body.txt", "txt"}, {"body.html", "html"}} {
				if err := c.preparePart(host, lang, kind, part, sample); err != nil {
					return nil, fmt.Errorf("flint mail template %s/%s/%s: %w", lang, kind, part.name, err)
				}
			}
		}
	}
	return c, nil
}

func (c *mailCatalog) preparePart(host fs.FS, lang, kind string, part mailPart, sample MailData) error {
	name := path.Join(lang, kind, part.name)
	raw, err := fs.ReadFile(c.views.FS, name)
	if err != nil {
		return err
	}
	source := string(raw)
	nativeHTML := part.name == "body.html"
	if host != nil {
		source, err = c.effectiveMailBody(host, lang, kind, part, source, nativeHTML)
		if err != nil {
			return err
		}
		if source != string(raw) {
			c.views.overrides[name] = source
		}
	}
	if nativeHTML && source == string(raw) {
		// Laravel registers component templates after package registration. Preflight our
		// blocks with the component inputs; actual mail uses the host's full components.
		const componentInputs = `{{define "mail::layout"}}{{template "content" .}}{{block "subcopy" .}}{{end}}{{end}}
{{define "mail::button"}}<a href="{{.URL}}">{{.Label}}</a>{{end}}`
		source += componentInputs
	}
	return validateMailSource(name, source, sample)
}

func (c *mailCatalog) effectiveMailBody(host fs.FS, lang, kind string, part mailPart, source string,
	nativeHTML bool,
) (string, error) {
	if !nativeHTML {
		return c.legacySource(host, lang, kind, part, source, source)
	}
	// Existing layout overrides expect the original fragment, not a complete email.
	fragment, err := fs.ReadFile(c.views.FS, path.Join(lang, kind, "legacy.html"))
	if err != nil {
		return "", err
	}
	return c.legacySource(host, lang, kind, part, source, string(fragment))
}

// Keep legacy per-message paths, named partials and locale layouts. Layouts
// receive exactly the body Laravel has already escaped (.Content) and .Data.
func (c *mailCatalog) legacySource(host fs.FS, lang, kind string, part mailPart, source, fallback string) (string, error) {
	override, err := fs.ReadFile(host, path.Join(lang, kind, part.legacy+".tmpl"))
	bodyOverride := err == nil
	if bodyOverride {
		source = string(override)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	partials, err := readLegacyPartials(host, path.Join(lang, "partials"), part.legacy)
	if err != nil {
		return "", err
	}
	var layout []byte
	if part.legacy != mailSubject {
		layout, err = fs.ReadFile(host, path.Join(lang, "layout."+part.legacy+".tmpl"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if err == nil && len(layout) == 0 {
			return "", errors.New("mail layout is empty")
		}
	}
	if !bodyOverride && len(partials) == 0 && layout == nil {
		return source, nil
	}
	if !bodyOverride {
		source = fallback
	}
	return legacyViewSource(partials, source, layout, part.legacy)
}

// Registrar runs before Laravel creates its application view service. Check the
// configured source with the same HTML/text engines and representative data here;
// real messages always use mail.Render and the host's registered Laravel views.
func validateMailSource(name, source string, sample MailData) error {
	var tmpl interface {
		ExecuteTemplate(w io.Writer, name string, data any) error
	}
	funcs := view.Funcs(context.Background())

	var err error
	if strings.HasSuffix(name, ".html") {
		funcs["render"] = func(n string, data any) (htmltemplate.HTML, error) {
			var b strings.Builder
			err := tmpl.ExecuteTemplate(&b, n, data)
			//nolint:gosec // This is startup sample data and the content was rendered by html/template.
			return htmltemplate.HTML(b.String()), err
		}
		tmpl, err = htmltemplate.New(name).Option("missingkey=error").Funcs(funcs).Parse(source)
	} else {
		funcs["render"] = func(n string, data any) (string, error) {
			var b strings.Builder
			err := tmpl.ExecuteTemplate(&b, n, data)
			return b.String(), err
		}
		tmpl, err = texttemplate.New(name).Option("missingkey=error").Funcs(funcs).Parse(source)
	}
	if err != nil {
		return err
	}
	sample.Brand = defaultBrand
	for _, display := range []string{"", "Example User"} {
		sample.Name = display
		var b strings.Builder
		if err := tmpl.ExecuteTemplate(&b, name, sample); err != nil {
			return err
		}
		if strings.TrimSpace(b.String()) == "" {
			return errors.New("mail template is empty")
		}
	}
	return nil
}
