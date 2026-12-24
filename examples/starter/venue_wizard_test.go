package main_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/models"
)

const (
	venuePath       = "/admin/demo-venues"
	venueDraftPath  = venuePath + "/create/wizard/draft"
	venueDraftTable = "demo_venue_drafts"
)

type venueDraft struct {
	Revision string         `json:"revision"`
	Step     string         `json:"step,omitempty"`
	Values   map[string]any `json:"values,omitempty"`
}

func TestVenueDraftOptIn(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	env := map[string]string{
		"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "APP_BASE_PATH": dir,
		"DATABASE_URL": "sqlite:" + filepath.Join(dir, "venue.sqlite"), "SESSION_DRIVER": "cookie",
		"FLINT_INDEPENDENT_AUTH": "true", "FLINT_ACCESS": "true",
	}
	open := func() *laraveltest.Client {
		t.Helper()
		options, _ := bootstrap.Build(config.NewEnv(env), bootstrap.DemoVideo{})
		app := laraveltest.New(t, options)
		app.Command("migrate --force").AssertSuccessful()
		return app
	}

	defaults := open()
	assertTable(t, defaults, "demo_venues", true)
	assertTable(t, defaults, venueDraftTable, false)

	env["FLINT_DEMO_VENUE_DRAFTS"] = "true"
	storage := open()
	assertTable(t, storage, venueDraftTable, true)
	row := db.Values{"scope_key": "demo", "revision": "1", "payload": "saved", "expires_at": 0}
	if _, err := db.Table(venueDraftTable).InsertOrIgnore(storage.Context(), row); err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"false", "true"} {
		env["FLINT_DEMO_VENUE_DRAFTS"] = flag
		restarted := open()
		type entry struct{ Payload string }
		result, err := db.Table(venueDraftTable).Select("payload").WhereEq("scope_key", "demo").First[entry](restarted.Context())
		if err != nil || result.Payload != "saved" {
			t.Fatal("draft lost after configuration change", flag, err)
		}
	}
}

func readVenueDraft(t *testing.T, browser starterBrowser) venueDraft {
	t.Helper()
	response := browser.get(venueDraftPath)
	response.wantStatus(t, http.StatusOK)
	var draft venueDraft
	if err := json.Unmarshal([]byte(response.body), &draft); err != nil || draft.Revision == "" ||
		!strings.Contains(response.headers.Get("Cache-Control"), "no-store") {
		t.Fatalf("invalid draft reply: %s (%v)", response.body, err)
	}
	return draft
}

func checkVenueWizard(t *testing.T, app *laraveltest.Client, browser starterBrowser, h http.Header, seller models.DemoSeller) {
	t.Helper()
	start := readVenueDraft(t, browser)
	vals := map[string]any{
		"owner": strconv.FormatInt(seller.ID, 10), "name": "Market hall", "address": "9 High Street", "contacts": false,
	}
	input := venueDraft{Revision: start.Revision, Step: "venue", Values: vals}
	submit := func(path string, value any, want int) {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		response := browser.send(http.MethodPost, path, string(data), h)
		if response.status != want {
			t.Fatalf("%s: HTTP %d, wanted %d: %.400s", path, response.status, want, response.body)
		}
	}
	submit(venuePath+"/create/wizard/check", input, http.StatusOK)
	vals["secret"] = "never persist this"
	submit(venueDraftPath, input, http.StatusBadRequest)
	delete(vals, "secret")
	vals["website"] = map[string]string{"token": "not a website"}
	submit(venueDraftPath, input, http.StatusBadRequest)
	vals["website"] = "https://hidden.example.test"
	submit(venueDraftPath, input, http.StatusOK)
	submit(venueDraftPath, input, http.StatusConflict)
	saved := readVenueDraft(t, browser)
	if saved.Step != "venue" || saved.Revision == start.Revision || len(saved.Values) != 4 ||
		saved.Values["owner"] != vals["owner"] || saved.Values["website"] != nil {
		t.Fatalf("draft changed scope or retained a hidden value: %+v", saved)
	}
	if n, err := model.Query[models.DemoVenue]().Count(app.Context()); err != nil || n != 0 {
		t.Fatalf("step or draft created a record: %d %v", n, err)
	}
	checkVenueLifetime(t, app, browser, saved)
	fresh := readVenueDraft(t, browser)
	input.Revision = fresh.Revision
	delete(vals, "website")
	submit(venueDraftPath, input, http.StatusOK)
	pending := readVenueDraft(t, browser)
	command := map[string]any{"wizardRevision": pending.Revision, "values": vals}
	vals["address"] = ""
	submit(venuePath, command, http.StatusUnprocessableEntity)
	if readVenueDraft(t, browser).Revision != pending.Revision {
		t.Fatal("invalid create closed the draft")
	}
	vals["address"] = "10 High Street"
	submit(venuePath, command, http.StatusOK)
	vals["name"] = "Must not be written"
	submit(venuePath, command, http.StatusConflict)
	submit(venueDraftPath, pending, http.StatusConflict)
	done := readVenueDraft(t, browser)
	if done.Revision == pending.Revision || done.Step != "" || len(done.Values) != 0 {
		t.Fatal("draft not retired")
	}
	created, err := model.Query[models.DemoVenue]().First(app.Context())
	if err != nil || created.OwnerID == nil || *created.OwnerID != seller.ID ||
		created.Address != "10 High Street" || created.Website != "" {
		t.Fatalf("wrong venue: %+v (%v)", created, err)
	}
	if n, err := model.Query[models.DemoVenue]().Count(app.Context()); err != nil || n != 1 {
		t.Fatal("replayed create", n, err)
	}
}

func checkVenueLifetime(t *testing.T, app *laraveltest.Client, browser starterBrowser, saved venueDraft) {
	t.Helper()
	ctx := app.Context()
	type stored struct{ ScopeKey, Payload string }
	record, err := db.Table(venueDraftTable).Select("scope_key", "payload").First[stored](ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(record.Payload, "hidden.example.test") || strings.Contains(record.Payload, "token") ||
		strings.Contains(record.Payload, "never persist") || !strings.Contains(record.Payload, "Market hall") {
		t.Fatal("unexpected draft payload", record.Payload)
	}
	update := func(values db.Values) {
		t.Helper()
		if n, err := db.Table(venueDraftTable).WhereEq("scope_key", record.ScopeKey).Update(ctx, values); err != nil || n != 1 {
			t.Fatal("fixture update", n, err)
		}
	}
	old := strings.Replace(record.Payload, `"version":"1"`, `"version":"old"`, 1)
	update(db.Values{"payload": old})
	conflict := browser.get(venueDraftPath)
	conflict.wantStatus(t, http.StatusConflict)
	if strings.Contains(conflict.body, "Market hall") {
		t.Fatal("incompatible fields leaked")
	}
	update(db.Values{"payload": record.Payload, "expires_at": 1})
	if expired := readVenueDraft(t, browser); expired.Step != "" || expired.Revision == saved.Revision || len(expired.Values) > 0 {
		t.Fatal("expired draft still readable")
	}
	cleaned, err := db.Table(venueDraftTable).Select("scope_key", "payload").First[stored](ctx)
	if err != nil || cleaned.Payload != "" {
		t.Fatal("expired data retained", err)
	}
}
