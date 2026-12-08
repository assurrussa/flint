package main_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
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

func checkStarterFormattedMessages(t *testing.T, dsn string) {
	t.Helper()
	options := bootstrap.Options(config.NewEnv(map[string]string{
		"APP_BASE_PATH": t.TempDir(), "APP_ENV": "testing", "APP_URL": "http://127.0.0.1",
		"APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "BCRYPT_ROUNDS": "4", "FLINT_DEMO_MESSAGES": "true",
		"DATABASE_URL": dsn, "SESSION_DRIVER": "cookie", "FLINT_INDEPENDENT_AUTH": "true",
	}))
	app := laraveltest.New(t, options)
	app.Command("migrate --force").AssertSuccessful()
	app.Command("migrate --force").AssertSuccessful()
	app.Command("flint:admin:create "+independentEmail,
		laraveltest.Answer("Administrator password", independentSecret),
		laraveltest.Answer("Repeat the administrator password", independentSecret)).AssertSuccessful()
	panel, ok := options.Packages[0].(*flint.Panel)
	if !ok {
		t.Fatal("missing Flint panel")
	}
	browser := openStarterBrowser(t, options, panel)
	const messages = "/admin/demo-messages"
	browser.get(messages).wantRedirect(t, adminLoginPath+"?return_to=%2Fadmin%2Fdemo-messages")
	browser.loginAdmin("")
	create := browser.get(messages + "/create")
	create.wantStatus(t, http.StatusOK)
	headers := http.Header{
		"Content-Type": {"application/json"}, "Accept": {"application/json"}, "X-CSRF-TOKEN": {csrfMeta(t, create.body)},
	}
	const valid = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Hello World",
		"marks":[{"type":"bold"},{"type":"italic"}]}]}]}`
	const unsafe = `{"type":"doc","content":[{"type":"paragraph","attrs":{"onclick":"alert(1)"}}]}`
	const empty = `{"type":"doc","content":[{"type":"paragraph"}]}`
	createMessage := func(raw string, status int) {
		t.Helper()
		payload, err := json.Marshal(map[string]any{"values": map[string]string{"subject": "Formatted note", "body": raw}})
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
	message, err := model.Query[models.DemoMessage]().First(app.Context())
	if err != nil || message.Revision != 1 ||
		!strings.Contains(message.Body, `"type":"bold"`) || !strings.Contains(message.Body, `"type":"italic"`) {
		t.Fatalf("formatted message was not persisted: %+v, %v", message, err)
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
	unchanged, err := model.Find[models.DemoMessage](app.Context(), message.ID)
	if err != nil || unchanged.Body != message.Body || unchanged.Revision != message.Revision {
		t.Fatalf("invalid update changed the message: %+v, %v", unchanged, err)
	}
}
