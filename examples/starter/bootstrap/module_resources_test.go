//go:build !flintfast

package bootstrap //nolint:testpackage // Uses the starter's private message and attachment registrations.

import (
	"context"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"

	"github.com/assurrussa/flint"
)

func TestRichTextAttachmentAcrossModules(t *testing.T) {
	access := demoAttachmentAccess{}
	messages := flint.Module{ID: "demo.messages", Resources: []flint.Registration{demoMessageResource(false)}}
	attachments := flint.Module{ID: "demo.attachments", Resources: []flint.Registration{access.registration()}}
	crud := flint.CRUD()
	for _, tc := range []struct {
		name    string
		modules []flint.Module
		wantErr string
	}{
		{name: "attachment declared later", modules: []flint.Module{messages, crud, attachments}},
		{name: "attachment declared first", modules: []flint.Module{attachments, crud, messages}},
		{
			name: "attachment missing", modules: []flint.Module{messages, crud},
			wantErr: `resource "demo-messages" field "body" requires RichText attachment resource "demo-message-attachments"`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			panel := flint.New(flint.Config{Authorize: func(context.Context, flint.Principal) error { return nil }}, tc.modules...)
			app, err := laravel.New(laravel.Options{
				Env: config.NewEnv(map[string]string{
					"APP_ENV": "testing", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
				}),
				Packages: []laravel.Package{panel},
			})
			if app != nil {
				t.Cleanup(func() { _ = app.Close() })
			}
			if tc.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("startup error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}
