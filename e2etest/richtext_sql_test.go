package e2etest_test

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type rtSQLNote struct {
	ID             int64   `db:"id,pk"`
	Subject        string  `db:"subject"`
	Body           string  `db:"body"`
	HTMLAnnotation *string `db:"html_annotation"`
	Revision       int64   `db:"revision"`
}

func (rtSQLNote) TableName() string { return "rt_sql_notes" }

type rtSQLAttachment struct {
	ID       int64      `db:"id,pk"`
	NoteID   int64      `db:"note_id"`
	Note     *rtSQLNote `model:"belongs_to,foreign_key=note_id"`
	Label    string     `db:"label"`
	FileKey  string     `db:"file_key"`
	Revision int64      `db:"revision"`
}

func (rtSQLAttachment) TableName() string { return "rt_sql_attachments" }

func TestRichTextSQLDialects(t *testing.T) {
	t.Parallel()
	for _, target := range []struct {
		dialect string
		driver  db.Driver
		env     string
	}{
		{"sqlite", nil, ""},
		{"postgres", postgres.Driver, "FLINT_TEST_RICHTEXT_POSTGRES_URL"},
		{"mysql", mysql.Driver, "FLINT_TEST_RICHTEXT_MYSQL_URL"},
	} {
		t.Run(target.dialect, func(t *testing.T) {
			t.Parallel()
			dsn := ""
			if target.env != "" {
				dsn = os.Getenv(target.env)
				if dsn == "" {
					t.Skip("set " + target.env + " to a disposable empty database")
				}
			}
			checkRichTextSQL(t, target.driver, dsn)
		})
	}
}

func checkRichTextSQL(t *testing.T, driver db.Driver, dsn string) {
	t.Helper()
	cfg := panelConfig()
	cfg.BasePath = "/admin"
	cfg.ClientFS = fstest.MapFS{
		"app.js":    {Data: []byte("// stub\n")},
		"style.css": {Data: []byte("/* stub */\n")},
		"flint-manifest.json": {Data: []byte(`{
			"client": "react", "contract": 9, "htmlEditor": true, "components": [],
			"pages": ["Flint/Root", "Flint/Error", "Flint/Dashboard", "Flint/Resources/Index", "Flint/Resources/Form",
				"Flint/Settings/Appearance", "Flint/Settings/Index", "Flint/Settings/Profile"],
			"slots": ["flint.breadcrumbs", "flint.inbox", "flint.operations", "flint.search", "flint.sidebar",
				"flint.theme", "flint.locale", "flint.profile", "flint.settings.appearance", "flint.settings.locale",
				"flint.settings.theme"]
		}`)},
	}
	cfg.ResolvePrincipal = func(r *web.Request) (flint.Principal, bool, error) {
		subject := r.Header.Get("X-Test-Subject")
		if subject == "" {
			return flint.Principal{}, false, nil
		}
		return flint.Principal{Namespace: "e2e", Subject: subject}, true, nil
	}
	allowOwner := func(ctx context.Context) error {
		actor, ok := flint.PrincipalFrom(ctx)
		if !ok || actor.Subject != "owner" {
			return resource.ErrForbidden
		}
		return nil
	}
	binding := resource.RichTextAttachmentUpload{
		Resource: "attachments", ParentField: "note", FileField: "file", IDPrefix: "att-",
	}
	noteScope := func(_ context.Context, q *model.Builder[rtSQLNote]) *model.Builder[rtSQLNote] {
		return q.WhereGt("id", 0)
	}
	richTextImages := func(_ context.Context, _ resource.UploadTarget) ([]resource.RichTextImage, error) {
		return nil, nil
	}
	notes := flint.Model(flint.Resource[rtSQLNote]{
		Key: "notes", Title: "Notes",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("subject", "Subject", fields.Editable(), fields.Required()),
			fields.RichText("body", "Body", fields.Editable(), fields.Required(),
				fields.WithRichTextPreset(resource.RichTextArticle),
				fields.WithRichTextImages(richTextImages),
				fields.WithRichTextAttachmentResource(binding)),
			fields.HTML("html_annotation", "Annotation", fields.Editable(), fields.Nullable(),
				fields.Column("html_annotation")),
		},
		Scope: noteScope,
		Authorize: func(ctx context.Context, _ resource.Operation, _ *rtSQLNote) error {
			return allowOwner(ctx)
		},
	})
	attachments := flint.Model(flint.Resource[rtSQLAttachment]{
		Key: "attachments", Title: "Attachments",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("label", "Label", fields.Editable(), fields.Required()),
			fields.File("file", "File", resource.Upload{
				Directory: "attachments", Disk: "local", MaxBytes: 64 * 1024, MediaTypes: []string{"image/png"},
			}, fields.Column("file_key")),
		},
		Relations: []flint.Relation[rtSQLAttachment]{
			flint.BelongsTo[rtSQLAttachment]("note", "Note", "note", noteScope,
				func(n rtSQLNote) string { return n.Subject }, fields.Editable(), fields.Required()),
		},
		Scope: func(_ context.Context, q *model.Builder[rtSQLAttachment]) *model.Builder[rtSQLAttachment] { return q },
		Authorize: func(ctx context.Context, _ resource.Operation, _ *rtSQLAttachment) error {
			return allowOwner(ctx)
		},
	})
	panel := flint.New(cfg, flint.CRUD(notes, attachments))
	options := appearanceAppOptions(t, panel, "rt_sql_")
	uploadRoot := t.TempDir()
	options.Configure = func(c *config.Config, _ *config.Env) {
		c.Filesystems.Disks["local"] = config.LocalDisk{Root: uploadRoot}
	}
	env := map[string]string{"SESSION_DRIVER": "memory"}
	if dsn == "" {
		env["DATABASE_URL"] = "sqlite:" + filepath.Join(t.TempDir(), "richtext.sqlite")
	} else {
		options.Drivers = []db.Driver{driver}
		env["DATABASE_URL"] = dsn
	}
	app := laraveltest.New(t, options, laraveltest.Env(env))
	app.Command("migrate --force").AssertSuccessful()
	ctx := app.Context()
	for _, table := range []string{"rt_sql_attachments", "rt_sql_notes"} {
		if err := schema.DropIfExists(ctx, table); err != nil {
			t.Fatal(err)
		}
	}
	if err := schema.Create(ctx, "rt_sql_notes", func(b *schema.Blueprint) {
		b.ID()
		b.String("subject")
		b.Text("body")
		b.Text("html_annotation").Nullable()
		b.BigInteger("revision").Default(1)
	}); err != nil {
		t.Fatal(err)
	}
	if err := schema.Create(ctx, "rt_sql_attachments", func(b *schema.Blueprint) {
		b.ID()
		b.BigInteger("note_id")
		b.String("label")
		b.String("file_key").Default("")
		b.BigInteger("revision").Default(1)
	}); err != nil {
		t.Fatal(err)
	}

	owner := app.WithHeader("X-Test-Subject", "owner")
	other := app.WithHeader("X-Test-Subject", "other")
	const validDoc = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Hello World",` +
		`"marks":[{"type":"bold"},{"type":"italic"}]}]}]}`
	const unsafeDoc = `{"type":"doc","content":[{"type":"paragraph","attrs":{"onclick":"alert(1)"}}]}`
	const duplicateDoc = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Hello World",` +
		`"marks":[{"type":"bold"},{"type":"bold"}]}]}]}`
	const annotation = "  <details><summary>Привет &amp; {\"key\": 1} &lt;x/&gt;</summary>\n<p>Keep verbatim.</p></details>\n"

	owner.PostJSON("/admin/notes", map[string]any{
		"values": map[string]string{"subject": "Unsafe", "body": unsafeDoc},
	}).AssertStatus(http.StatusUnprocessableEntity)
	owner.PostJSON("/admin/notes", map[string]any{
		"values": map[string]string{"subject": "Dup", "body": duplicateDoc},
	}).AssertStatus(http.StatusUnprocessableEntity)
	owner.PostJSON("/admin/notes", map[string]any{
		"values": map[string]string{"subject": "Formatted note", "body": validDoc, "html_annotation": annotation},
	}).AssertOK()

	note, err := model.Query[rtSQLNote]().WhereEq("subject", "Formatted note").First(ctx)
	if err != nil || note.Revision != 1 ||
		!strings.Contains(note.Body, `"type":"bold"`) || !strings.Contains(note.Body, `"type":"italic"`) {
		t.Fatalf("persisted note = %+v, %v", note, err)
	}
	if note.HTMLAnnotation == nil || *note.HTMLAnnotation != annotation {
		t.Fatalf("HTML annotation mismatch: got %v, want %q", note.HTMLAnnotation, annotation)
	}

	notePath := fmt.Sprintf("/admin/notes/%d", note.ID)
	listBody := owner.Get("/admin/notes").AssertOK().Body
	if !strings.Contains(listBody, "Hello World") || strings.Contains(listBody, `"type":"bold"`) {
		t.Fatal("index must expose text summary without raw rich text document marks")
	}
	owner.PatchJSON(notePath, map[string]any{
		"revision": "1", "values": map[string]string{"body": duplicateDoc},
	}).AssertStatus(http.StatusUnprocessableEntity)

	photo := encodeSQLTestPNG(t, 64)
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	mutation := fmt.Sprintf(`{"values":{"label":"Inline image","note":"%d"}}`, note.ID)
	if err := w.WriteField("mutation", mutation); err != nil {
		t.Fatal(err)
	}
	part, err := w.CreateFormFile("files[file]", "inline.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(photo)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/admin/attachments", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Test-Subject", "owner")
	rec := app.Do(req)
	if rec.Status != http.StatusOK {
		t.Fatalf("attachment upload status = %d (%s)", rec.Status, rec.Body)
	}
	att, err := model.Query[rtSQLAttachment]().WhereEq("label", "Inline image").First(ctx)
	if err != nil || att.FileKey == "" {
		t.Fatalf("persisted attachment = %+v, %v", att, err)
	}
	mediaID := fmt.Sprintf("att-%d", att.ID)
	imgURL := fmt.Sprintf("%s/richtext-images/body/%s", notePath, mediaID)
	if got := owner.Get(imgURL).AssertOK(); got.Body != photo || got.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("unexpected inline image response: len=%d cache=%q", len(got.Body), got.Header.Get("Cache-Control"))
	}
	other.Get(imgURL).AssertStatus(http.StatusForbidden)

	inlineDoc := fmt.Sprintf(`{"type":"doc","content":[{"type":"flintImage","attrs":{"id":%q}}]}`, mediaID)
	owner.PatchJSON(notePath, map[string]any{
		"revision": "1", "values": map[string]string{"body": inlineDoc},
	}).AssertOK()
	owner.PatchJSON(notePath, map[string]any{
		"revision": "1", "values": map[string]string{"body": validDoc},
	}).AssertStatus(http.StatusConflict)
	if edit := owner.Get(notePath + "/edit").AssertOK(); !strings.Contains(edit.Body, imgURL) {
		t.Fatalf("edit response missing authorized image URL %q", imgURL)
	}
	if err := model.Delete(ctx, &att); err != nil {
		t.Fatal(err)
	}
	owner.Get(imgURL).AssertStatus(http.StatusNotFound)
}
