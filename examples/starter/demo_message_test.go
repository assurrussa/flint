package main_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/database/migrations"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
)

func TestStarterFormattedMessages(t *testing.T) {
	for _, engine := range []string{"SQLITE", "POSTGRES", "MYSQL"} {
		t.Run(engine, func(t *testing.T) {
			dsn := "sqlite:" + filepath.Join(t.TempDir(), "messages.sqlite")
			if engine != "SQLITE" {
				dsn = os.Getenv("FLINT_TEST_STARTER_MESSAGE_" + engine + "_URL")
				if dsn == "" {
					t.Skip("provide a disposable database")
				}
			}
			checkStarterFormattedMessages(t, dsn)
		})
	}
}

const legacyHTML = "  <p>Unchanged &amp; retained</p>  "

func checkStarterFormattedMessages(t *testing.T, dsn string) {
	t.Helper()
	options, panel := bootstrap.Build(config.NewEnv(map[string]string{
		"APP_BASE_PATH": t.TempDir(), "APP_ENV": "testing", "APP_URL": "http://127.0.0.1",
		"APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "BCRYPT_ROUNDS": "4",
		"DATABASE_URL": dsn, "SESSION_DRIVER": "cookie", "FLINT_INDEPENDENT_AUTH": "true",
	}), bootstrap.DemoVideo{})
	// Start with an existing nullable TEXT column, as on the original starter.
	original := options
	original.Migrations = slices.DeleteFunc(slices.Clone(options.Migrations), func(m db.Migration) bool {
		return m.Name == migrations.WidenDemoMessageHTMLAnnotation().Name
	})
	legacy := laraveltest.New(t, original)
	legacy.Command("migrate --force").AssertSuccessful()
	count, err := model.Query[models.DemoMessage]().Count(legacy.Context())
	if err != nil || count != 0 {
		t.Fatalf("default demo migration must not seed posts: %d, %v", count, err)
	}
	legacy.Command("db:seed demo-message --force").AssertSuccessful()
	if _, err := db.Table("demo_messages").WhereEq("seed_key", seeders.DemoMessageSeedKey).
		Update(legacy.Context(), db.Values{"html_annotation": legacyHTML}); err != nil {
		t.Fatal(err)
	}
	app := laraveltest.New(t, options)
	app.Command("migrate --force").AssertSuccessful()
	app.Command("migrate --force").AssertSuccessful()
	app.Command("flint:admin:create "+independentEmail,
		laraveltest.Answer("Administrator password", independentSecret),
		laraveltest.Answer("Repeat the administrator password", independentSecret)).AssertSuccessful()
	browser := openStarterBrowser(t, options, panel)
	const messages = "/admin/demo-messages"
	browser.get(messages).wantRedirect(t, adminLoginPath+"?return_to=%2Fadmin%2Fdemo-messages")
	browser.loginAdmin("")
	checkSeededDemoMessage(t, app, browser, messages)
	create := browser.get(messages + "/create")
	create.wantStatus(t, http.StatusOK)
	headers := http.Header{
		"Content-Type": {"application/json"}, "Accept": {"application/json"}, "X-CSRF-TOKEN": {csrfMeta(t, create.body)},
	}
	const valid = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Hello World",
		"marks":[{"type":"bold"},{"type":"italic"}]}]}]}`
	const unsafe = `{"type":"doc","content":[{"type":"paragraph","attrs":{"onclick":"alert(1)"}}]}`
	const empty = `{"type":"doc","content":[{"type":"paragraph"}]}`
	const annotation = `  <details><summary>Привет &amp; {"key": 1} &lt;x/&gt;</summary>
<p>Keep this source as entered.</p></details>
`
	createMessage := func(raw string, status int) {
		t.Helper()
		payload, err := json.Marshal(map[string]any{"values": map[string]string{
			"subject": "Formatted note", "body": raw, "html_annotation": annotation,
		}})
		if err != nil {
			t.Fatal(err)
		}
		browser.send(http.MethodPost, messages, string(payload), headers).wantStatus(t, status)
	}
	createMessage(unsafe, http.StatusUnprocessableEntity)
	createMessage(empty, http.StatusUnprocessableEntity)
	duplicate := strings.Replace(valid, `{"type":"italic"}`, `{"type":"bold"}`, 1)
	createMessage(duplicate, http.StatusUnprocessableEntity)
	createMessage(valid, http.StatusOK)
	message, err := model.Query[models.DemoMessage]().WhereEq("subject", "Formatted note").First(app.Context())
	if err != nil || message.Revision != 1 ||
		!strings.Contains(message.Body, `"type":"bold"`) || !strings.Contains(message.Body, `"type":"italic"`) {
		t.Fatalf("formatted message was not persisted: %+v, %v", message, err)
	}
	if message.HTMLAnnotation == nil || *message.HTMLAnnotation != annotation {
		t.Fatalf("HTML annotation did not preserve its source: %v", message.HTMLAnnotation)
	}
	list := browser.get(messages)
	list.wantStatus(t, http.StatusOK)
	if !strings.Contains(list.body, "Hello World") || strings.Contains(list.body, "bold") {
		t.Fatal("index must only send the text summary")
	}
	path := fmt.Sprintf("%s/%d", messages, message.ID)
	edit := browser.get(path + "/edit")
	edit.wantStatus(t, http.StatusOK)
	if !strings.Contains(edit.body, "bold") {
		t.Fatal("edit document lost its bold mark")
	}
	payload, err := json.Marshal(map[string]any{"revision": "1", "values": map[string]string{"body": duplicate}})
	if err != nil {
		t.Fatal(err)
	}
	failed := browser.send(http.MethodPatch, path, string(payload), headers)
	failed.wantStatus(t, http.StatusUnprocessableEntity)
	if !strings.Contains(failed.body, "invalid_richtext") {
		t.Fatal("invalid update did not return the rich text field error code")
	}
	checkPrivateMessageImages(t, app, browser, messages, path, headers)
	unchanged, err := model.Find[models.DemoMessage](app.Context(), message.ID)
	if err != nil || unchanged.Body != message.Body || unchanged.Revision != message.Revision {
		t.Fatalf("invalid update changed the message: %+v, %v", unchanged, err)
	}
	checkStarterHTMLSize(t, app, browser, message.ID, headers, valid)
	checkStarterMessageBulkTrash(t, app, browser, messages, headers)
}

func checkStarterHTMLSize(
	t *testing.T, app *laraveltest.Client, browser starterBrowser, id int64, headers http.Header, body string,
) {
	t.Helper()
	const messages = "/admin/demo-messages"
	path := fmt.Sprintf("%s/%d", messages, id)
	send := func(method, html string, revision int) starterResponse {
		t.Helper()
		target := messages
		request := map[string]any{"values": map[string]string{
			"subject": "Formatted note", "body": body, "html_annotation": html,
		}}
		if method == http.MethodPatch {
			target = path
			request["revision"] = strconv.Itoa(revision)
		}
		payload, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		return browser.send(method, target, string(payload), headers)
	}
	checkStored := func(html string, revision int64) {
		t.Helper()
		row, err := model.Find[models.DemoMessage](app.Context(), id)
		if err != nil || row.HTMLAnnotation == nil || *row.HTMLAnnotation != html || row.Revision != revision {
			t.Fatalf("expected %d bytes of HTML at revision %d: %v", len(html), revision, err)
		}
	}

	// MySQL TEXT used to turn this ordinary 70,007-byte update into HTTP 500.
	large := "<p>" + strings.Repeat("X", 70_000) + "</p>"
	send(http.MethodPatch, large, 1).wantStatus(t, http.StatusOK)
	checkStored(large, 2)
	atLimit := strings.Repeat("я", 65_536)
	send(http.MethodPatch, atLimit, 2).wantStatus(t, http.StatusOK)
	checkStored(atLimit, 3)
	for _, method := range []string{http.MethodPost, http.MethodPatch} {
		response := send(method, atLimit+"!", 3)
		response.wantStatus(t, http.StatusUnprocessableEntity)
		var failure struct {
			Errors map[string]string `json:"errors"`
		}
		if err := json.Unmarshal([]byte(response.body), &failure); err != nil ||
			!strings.Contains(failure.Errors["html_annotation"], "128 KiB") {
			t.Fatalf("%s did not report the HTML size limit on its field: %v", method, err)
		}
	}
	checkStored(atLimit, 3)
}

func checkStarterMessageBulkTrash(
	t *testing.T, app *laraveltest.Client, owner starterBrowser, messages string, headers http.Header,
) {
	t.Helper()
	list := owner.get(messages)
	if !strings.Contains(list.body, messages+"/bulk-trash") || !strings.Contains(list.body, `"key":"id","label":"ID"`) {
		t.Fatal("owner grid must include ID and the bulk trash action")
	}
	ctx := app.Context()
	rows, err := model.Query[models.DemoMessage]().OrderBy("id").Get(ctx)
	if err != nil || len(rows) != 2 {
		t.Fatalf("expected two records for batch selection, got %d: %v", len(rows), err)
	}
	payload := func(lastRevision int64) string {
		return fmt.Sprintf(`{"records":[{"id":"%d","revision":"%d"},{"id":"%d","revision":"%d"}]}`,
			rows[1].ID, rows[1].Revision, rows[0].ID, lastRevision)
	}
	assertStored := func(trashed bool) {
		t.Helper()
		for _, old := range rows {
			want := old.Revision
			if trashed {
				want++
			}
			current, err := model.Find[models.DemoMessage](ctx, old.ID)
			if err != nil || current.Revision != want || (current.DeletedAt != nil) != trashed {
				t.Fatalf("record %d: wanted revision %d and trashed=%v; got %+v (%v)",
					old.ID, want, trashed, current, err)
			}
		}
	}
	const unprivilegedEmail = "message-bulk-reader@example.test"
	app.Command("flint:admin:create "+unprivilegedEmail,
		laraveltest.Answer("Administrator password", independentSecret),
		laraveltest.Answer("Repeat the administrator password", independentSecret)).AssertSuccessful()
	other := owner
	copied := *other.client
	copied.Jar, err = cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	other.client = &copied
	guest := other.get(adminLoginPath)
	other.postForm(adminLoginPath, url.Values{
		"email": {unprivilegedEmail}, "password": {independentSecret}, "_token": {formToken(t, guest.body)},
	}).wantRedirect(t, "/admin")
	blockedHeaders := http.Header{
		"Content-Type": {"application/json"}, "Accept": {"application/json"},
		"X-CSRF-TOKEN": {csrfMeta(t, other.get("/admin").body)},
	}
	blocked := other.send(http.MethodPost, messages+"/bulk-trash", payload(rows[0].Revision), blockedHeaders)
	if blocked.status != http.StatusForbidden {
		t.Fatalf("unprivileged bulk trash returned %d, want 403: %s", blocked.status, blocked.body)
	}
	owner.send(http.MethodPost, messages+"/bulk-trash", payload(rows[0].Revision+1), headers).
		wantStatus(t, http.StatusConflict)
	assertStored(false)
	owner.send(http.MethodPost, messages+"/bulk-trash", payload(rows[0].Revision), headers).
		wantStatus(t, http.StatusOK)
	assertStored(true)
	if strings.Contains(owner.get(messages).body, messages+"/bulk-trash") {
		t.Fatal("without live rows the owner must not receive a bulk trash action")
	}
}

func checkSeededDemoMessage(t *testing.T, app *laraveltest.Client, browser starterBrowser, messages string) {
	t.Helper()
	ctx := app.Context()
	fixture, err := model.Query[models.DemoMessage]().WhereEq("seed_key", seeders.DemoMessageSeedKey).First(ctx)
	if err != nil || fixture.Subject != seeders.DemoMessageSubject || fixture.Revision != 1 {
		t.Fatalf("starter edit fixture unavailable: %+v, %v", fixture, err)
	}

	if fixture.HTMLAnnotation == nil || *fixture.HTMLAnnotation != legacyHTML {
		t.Fatal("upgrading the starter changed existing HTML")
	}

	path := fmt.Sprintf("%s/%d", messages, fixture.ID)
	edit := browser.get(path + "/edit")
	edit.wantStatus(t, http.StatusOK)
	headers := http.Header{
		"Content-Type": {"application/json"}, "Accept": {"application/json"}, "X-CSRF-TOKEN": {csrfMeta(t, edit.body)},
	}
	browser.send(http.MethodPatch, path, `{"revision":"1","values":{"subject":"Edited demo subject"}}`, headers).
		wantStatus(t, http.StatusOK)

	disk := storage.From(ctx).Disk(seeders.DemoMessageMediaDisk)
	for _, filename := range []string{"landscape.png", "details.png"} {
		key := seeders.DemoMessageMediaPath(fixture.ID, filename)
		payload, err := disk.Get(ctx, key)
		if err != nil || http.DetectContentType(payload) != "image/png" {
			t.Fatalf("seed did not write the private image %s: %v", key, err)
		}
	}
	existing := seeders.DemoMessageMediaPath(fixture.ID, "landscape.png")
	if err := disk.Put(ctx, existing, []byte("existing host file")); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		app.Command("db:seed demo-message --force").AssertSuccessful()
	}

	got, err := model.Find[models.DemoMessage](ctx, fixture.ID)
	if err != nil || got.Subject != "Edited demo subject" || got.Revision != 2 || got.Body != fixture.Body {
		t.Fatalf("repeat seed overwrote the edited record: %+v, %v", got, err)
	}
	if count, err := model.Query[models.DemoMessage]().Count(ctx); err != nil || count != 1 {
		t.Fatalf("repeat seed must leave exactly one example: %d, %v", count, err)
	}
	if payload, err := disk.Get(ctx, existing); err != nil || string(payload) != "existing host file" {
		t.Fatalf("repeat seed replaced the existing media: %v", err)
	}
}

func checkPrivateMessageImages(
	t *testing.T, app *laraveltest.Client, browser starterBrowser, messages, otherPath string, headers http.Header,
) {
	t.Helper()
	ctx := app.Context()
	fixture, err := model.Query[models.DemoMessage]().WhereEq("seed_key", seeders.DemoMessageSeedKey).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("%s/%d", messages, fixture.ID)
	imageID := fmt.Sprintf("%d-details", fixture.ID)
	const imageRoute = "/richtext-images/body/"
	imagePath := base + imageRoute + imageID
	rendered := browser.get(base + "/edit")
	rendered.wantStatus(t, http.StatusOK)
	if !strings.Contains(rendered.body, imagePath) || strings.Contains(rendered.body, "demo-message-media/") {
		t.Fatal("form should contain the guarded preview, never the disk path")
	}
	image := browser.get(imagePath)
	image.wantStatus(t, http.StatusOK)
	if image.headers.Get("Cache-Control") != "private, no-store" || http.DetectContentType([]byte(image.body)) != "image/png" {
		t.Fatal("preview was not served as a private image")
	}
	browser.get(otherPath+imageRoute+imageID).wantStatus(t, http.StatusNotFound)
	guest := browser
	guest.client = &http.Client{CheckRedirect: refuseRedirect}
	if guest.get(imagePath).status == http.StatusOK {
		t.Fatal("unauthenticated browser received the private image")
	}

	body := fmt.Sprintf(`{"type":"doc","content":[{"type":"flintImage","attrs":{"id":%q,"alt":"Coast"}}]}`, imageID)
	patchImage := func(target, revision string, expected int) {
		t.Helper()
		payload, err := json.Marshal(map[string]any{"revision": revision, "values": map[string]string{"body": body}})
		if err != nil {
			t.Fatal(err)
		}
		browser.send(http.MethodPatch, target, string(payload), headers).wantStatus(t, expected)
	}
	patchImage(otherPath, "1", http.StatusUnprocessableEntity)
	patchImage(base, "2", http.StatusOK)
	saved, err := model.Find[models.DemoMessage](ctx, fixture.ID)
	if err != nil || !strings.Contains(saved.Body, imageID) || strings.Contains(saved.Body, imageRoute) {
		t.Fatalf("document should persist an ID, not a preview URL: %q, %v", saved.Body, err)
	}
}
