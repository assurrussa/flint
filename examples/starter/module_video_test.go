package main

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type contributedClip struct {
	ID        int64
	StoredKey *string
	Revision  int64
}

func (contributedClip) TableName() string { return "contributed_clips" }

func TestContributedResourceUsesSharedVideoIntent(t *testing.T) {
	const key, field = "partner-clips", "media"
	root := t.TempDir()
	want := resource.UploadTarget{Resource: key, RecordID: "1", Field: field}
	env := config.NewEnv(map[string]string{
		"FLINT_BASE_PATH": "/panel", "FLINT_VIDEO_PROCESSING": "true",
		"FLINT_VIDEO_RESIZER_URL":   "http://127.0.0.1:12345/jobs",
		"FLINT_VIDEO_RESIZER_TOKEN": "fixture-token", "FLINT_VIDEO_PROCESSING_NAMESPACE": "module-test",
		"APP_BASE_PATH": root,
	})
	processor, err := configuredVideoProcessing(env)
	if err != nil {
		t.Fatal(err)
	}
	video, err := newVideoWithProcessing(env, processor)
	if err != nil {
		t.Fatal(err)
	}
	module := flint.Module{
		ID: "partner.clips",
		Resources: []flint.Registration{flint.Model(flint.Resource[contributedClip]{
			Key: key, Title: "Partner clips", Concurrency: flint.Concurrency{RevisionColumn: "revision"},
			Fields: []flint.Field{fields.FileFromProfile(field, "Media", "partner", fields.Column("stored_key"))},
		}, flint.ModelOptions[contributedClip]{
			Scope: func(_ context.Context, query *model.Builder[contributedClip]) *model.Builder[contributedClip] {
				return query
			},
			Authorize: func(ctx context.Context, action resource.Operation, _ *contributedClip) error {
				actor, _ := flint.PrincipalFrom(ctx)
				if action == resource.Update && actor.Subject == "2" {
					return resource.ErrForbidden
				}
				return nil
			},
		})},
	}
	video.externalWorker = true
	transport := video.options()
	profile := transport.Profile
	profile.MaxBytes, profile.Directory = 2<<20, "partner-media"
	video.panel = flint.New(flint.Config{
		BasePath: "/panel",
		ResolvePrincipal: func(r *web.Request) (flint.Principal, bool, error) {
			subject := r.Header.Get("X-Test-Actor")
			return flint.Principal{Namespace: "fixture-host", Subject: subject}, subject != "", nil
		},
		Authorize:      func(context.Context, flint.Principal) error { return nil },
		UploadProfiles: map[string]resource.Upload{"partner": profile},
	}, module, transport.Transport, flint.CRUD())
	options := laravel.Options{Packages: []laravel.Package{video.panel}, Drivers: []db.Driver{sqlite.Driver}}
	client := laraveltest.New(t, options, laraveltest.Env(map[string]string{
		"APP_BASE_PATH": root, "DATABASE_URL": "sqlite:" + filepath.Join(root, "module.sqlite"), "SESSION_DRIVER": "memory",
	}))
	client.Command("migrate --force").AssertSuccessful()
	ctx := client.Context()
	const table = "CREATE TABLE contributed_clips (id BIGINT PRIMARY KEY, stored_key TEXT, revision BIGINT NOT NULL DEFAULT 1)"
	if _, err := db.Exec(ctx, table); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO contributed_clips (id) VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	err = video.panel.RunServerRuntime(ctx, func(ctx context.Context) error {
		owner := flint.WithPrincipal(ctx, flint.Principal{Namespace: "flint-admin", Subject: "1"})
		intent, err := profile.Resumable.Prepare(owner, want)
		if err != nil || intent.Endpoint != "/panel/media/tus" || intent.Metadata["context"] != "starter-video" ||
			intent.ProcessingMetadata["context"] != processor.Strategy() {
			t.Fatalf("contributed upload did not use shared original and processing intent: %+v, %v", intent, err)
		}
		settings, err := ext.Media(video.panel).AuthorizeUpload(owner, want)
		if err != nil || settings.Directory != "partner-media" || settings.MaxBytes != 2<<20 {
			t.Fatalf("contributed field policy was not preserved: %+v, %v", settings, err)
		}
		denied := flint.WithPrincipal(ctx, flint.Principal{Namespace: "flint-admin", Subject: "2"})
		if _, err := profile.Resumable.Prepare(denied, want); !errors.Is(err, resource.ErrForbidden) {
			t.Fatalf("read-only actor could prepare upload: %v", err)
		}
		client.WithHeader("X-Test-Actor", "1").Get("/panel/partner-clips/1/edit").AssertOK().
			AssertInertia("Flint/Resources/Form")
		client.WithHeader("X-Test-Actor", "1").GetJSON("/panel/partner-clips/media/tus").AssertStatus(http.StatusNotFound)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
