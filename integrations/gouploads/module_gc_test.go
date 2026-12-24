//go:build !flintfast

package gouploads_test

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/integrations/gouploads"
	"github.com/assurrussa/flint/resource"
)

func TestOwnedOriginalCleanupRetainsClaimedFilesAndRetriesInterruptedDeletion(t *testing.T) {
	dir := t.TempDir()
	dsn := "sqlite:" + filepath.Join(dir, "db.sqlite")
	if raw := os.Getenv("FLINT_GC_TEST_DB_URL"); raw != "" {
		assertFixtureURL(t, raw)
		dsn = raw
	}
	principal := flint.Principal{Namespace: "employees", Subject: "teacher"}
	local := config.LocalDisk{Root: filepath.Join(dir, "media")}
	opts := gouploads.Options{OwnUnclaimedOriginals: true, CleanupInterval: 50 * time.Millisecond}
	uploads, panel, client := newUploadHost(t, dir, dsn, local, principal, true, opts)
	ctx := client.Context()
	client.Command("migrate --force").AssertSuccessful()
	const create = "CREATE TABLE lessons (id VARCHAR(96) PRIMARY KEY, source TEXT, revision INTEGER DEFAULT 1)"
	if _, err := db.Exec(ctx, create); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO lessons(id) VALUES ('lesson-1')"); err != nil {
		t.Fatal(err)
	}
	slot := resource.UploadTarget{Resource: "lessons", Field: "video", RecordID: "lesson-1"}
	keys := make([]string, 3)
	err := panel.RunServerRuntime(ctx, func(ctx context.Context) error {
		actor := flint.WithPrincipal(ctx, principal)
		for i := range keys {
			keys[i] = finalizeTestOriginal(actor, t, uploads, client, slot, i+1)
		}
		// A blocked newest file must not shadow the previous usable pending file.
		files := db.Table("gouploads_files")
		if _, err := files.WhereEq("id", 3).Update(ctx, db.Values{"block_cause": "pending moderation"}); err != nil {
			t.Fatal(err)
		}
		pending, err := uploads.PendingReplacement(actor, slot)
		if err != nil || pending.Receipt != "2" {
			t.Fatalf("previous available replacement = %+v, %v", pending, err)
		}
		if err := db.Transaction(actor, func(tx context.Context) error {
			return uploads.ClaimReplacement(tx, slot, "1", keys[0])
		}); err != nil {
			t.Fatal(err)
		}
		// Replace only this disposable test file with a nonempty directory.
		// Under Local, delete now fails after the durable terminal claim.
		full := filepath.Join(local.Root, filepath.FromSlash(keys[1]))
		makeDeleteFail(t, full)
		if _, err := db.Table("flint_gouploads_replacements").WhereIn("file_id", []int{1, 2, 3}).
			Update(ctx, db.Values{"expires_at": time.Now().Add(-time.Minute).Unix()}); err != nil {
			t.Fatal(err)
		}
		waitGCState(ctx, t, 2, "deleting")
		if _, err := uploads.Resolve(actor, slot, "2"); !errors.Is(err, resource.ErrNotFound) {
			t.Fatalf("retiring original became usable: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// The source disk becomes writable again while the worker is stopped.
	full := filepath.Join(local.Root, filepath.FromSlash(keys[1]))
	if err := os.Remove(filepath.Join(full, "busy")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(full); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(full+".held", full); err != nil {
		t.Fatal(err)
	}
	_, restarted, replacement := newUploadHost(t, dir, dsn, local, principal, true, opts)
	err = restarted.RunServerRuntime(replacement.Context(), func(ctx context.Context) error {
		waitGCState(ctx, t, 2, "deleted")
		disk := storage.From(ctx).Disk("lessons")
		for index, key := range keys {
			exists, err := disk.Exists(ctx, key)
			if err != nil || exists != (index != 1) {
				t.Fatalf("file %d exists=%t: %v", index+1, exists, err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func makeDeleteFail(t *testing.T, full string) {
	t.Helper()
	if err := os.Rename(full, full+".held"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(full, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(full, "busy"), []byte("busy"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func finalizeTestOriginal(
	ctx context.Context, t *testing.T, uploads *gouploads.Uploads, client *laraveltest.Client, slot resource.UploadTarget, id int,
) string {
	t.Helper()
	desc, err := uploads.Prepare(ctx, slot)
	if err != nil {
		t.Fatal(err)
	}
	clip, err := base64.StdEncoding.DecodeString(strings.TrimSpace(clipBase64))
	if err != nil {
		t.Fatal(err)
	}
	desc.Metadata["filename"] = "lesson.mp4"
	res := client.WithHeader("Upload-Length", strconv.Itoa(len(clip))).
		WithHeader("Upload-Metadata", moduleMetadata(desc.Metadata)).Post(desc.Endpoint, nil)
	res.AssertStatus(http.StatusCreated)
	location, err := url.Parse(res.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	client.WithHeader("Upload-Offset", "0").PatchBody(location.Path, "application/offset+octet-stream", clip).
		AssertStatus(http.StatusNoContent)
	waitGCState(ctx, t, id, "owned")
	ready, err := uploads.Resolve(ctx, slot, strconv.Itoa(id))
	if err != nil {
		t.Fatal(err)
	}
	return ready.Key
}

func waitGCState(ctx context.Context, t *testing.T, id int, want string) {
	t.Helper()
	stop := time.Now().Add(8 * time.Second)
	for {
		got, err := db.Table("flint_gouploads_managed_originals").WhereEq("file_id", id).Value[string](ctx, "state")
		if got == want {
			return
		}
		if err != nil && !db.IsNotFound(err) || time.Now().After(stop) {
			t.Fatalf("file %d GC state = %q, %v; want %q", id, got, err, want)
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func TestOwnedOriginalCleanupOnS3(t *testing.T) {
	if os.Getenv("FLINT_MODULE_TEST_DISK") != "s3" {
		t.Skip("requires the disposable private S3 fixture")
	}
	dir := t.TempDir()
	principal := flint.Principal{Namespace: "employees", Subject: "teacher"}
	opts := gouploads.Options{OwnUnclaimedOriginals: true, CleanupInterval: 50 * time.Millisecond}
	uploads, panel, client := newUploadHost(t, dir, "sqlite:"+filepath.Join(dir, "app.sqlite"),
		fixtureFinalDisk(t, dir), principal, true, opts)
	client.Command("migrate --force").AssertSuccessful()
	ctx := client.Context()
	const lessons = "CREATE TABLE lessons (id VARCHAR(96) PRIMARY KEY, source TEXT, revision INTEGER DEFAULT 1)"
	if _, err := db.Exec(ctx, lessons); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO lessons(id) VALUES ('lesson-1')"); err != nil {
		t.Fatal(err)
	}
	slot := resource.UploadTarget{Resource: "lessons", Field: "video", RecordID: "lesson-1"}
	err := panel.RunServerRuntime(ctx, func(ctx context.Context) error {
		actor := flint.WithPrincipal(ctx, principal)
		key := finalizeTestOriginal(actor, t, uploads, client, slot, 1)
		disk := storage.From(ctx).Disk("lessons")
		if present, err := disk.Exists(ctx, key); err != nil || !present {
			t.Fatalf("original absent from private bucket: %t, %v", present, err)
		}
		if _, err := db.Table("flint_gouploads_replacements").WhereEq("file_id", 1).
			Update(ctx, db.Values{"expires_at": time.Now().Add(-time.Hour).Unix()}); err != nil {
			return err
		}
		waitGCState(ctx, t, 1, "deleted")
		if present, err := disk.Exists(ctx, key); err != nil || present {
			t.Fatalf("expired original remains in private bucket: %t, %v", present, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
