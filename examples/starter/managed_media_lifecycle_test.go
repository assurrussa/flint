package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/assurrussa/gouploads/host"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
)

func TestStarterTrashedPostRevokesManagedSource(t *testing.T) {
	t.Parallel()
	processor := newManagedTestProcessor(t)
	defer processor.releaseDisplay()
	engine := httptest.NewServer(http.HandlerFunc(processor.handler))
	t.Cleanup(engine.Close)
	app, browser := startManagedMedia(t, engine.URL+"/jobs", processor.token)
	ctx := app.Context(t.Context())
	post, err := model.Query[models.DemoMessage]().WhereEq("seed_key", seeders.DemoMessageSeedKey).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	parent := fmt.Sprintf("/admin/demo-messages/%d", post.ID)
	csrf := browser.csrf(ctx, t, parent+"/edit")
	source := managedPNG(t, 7, 50)
	browser.upload(ctx, t, "/admin/demo-message-attachments", csrf,
		fmt.Sprintf(`{"values":{"label":"Pending attachment","post":%q}}`, strconv.FormatInt(post.ID, 10)), "file", source)
	attachment, err := model.Query[models.DemoMessageAttachment]().WhereEq("label", "Pending attachment").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	job := processor.nextJob(t, browser.origin)
	consumer := managedTestBrowser{http: &http.Client{Timeout: 5 * time.Second}}
	managedImageBytes(ctx, t, consumer, job.input.Source.URL, source)

	browser.request(ctx, t, http.MethodDelete, parent, postRevision(post.Revision), "application/json", csrf, http.StatusOK)
	consumer.request(ctx, t, http.MethodHead, job.input.Source.URL, nil, "", "", http.StatusNotFound)
	consumer.request(ctx, t, http.MethodGet, job.input.Source.URL, nil, "", "", http.StatusNotFound)
	processor.finish(ctx, t, job, "done", false)
	waitManagedMedia(t, "worker did not stop processing a hidden attachment", func() bool {
		state, err := db.Table("gouploads_media_operations").WhereEq("attempt_id", job.input.ID).Select("state").First[struct {
			State string `db:"state"`
		}](ctx)
		return err == nil && state.State == "failed"
	})

	browser.request(ctx, t, http.MethodPatch, parent+"/restore", postRevision(post.Revision+1),
		"application/json", csrf, http.StatusOK)
	current, err := model.Find[models.DemoMessageAttachment](ctx, attachment.ID)
	if err != nil || current.FileKey != attachment.FileKey || current.Revision != attachment.Revision {
		t.Fatalf("restored attachment changed during processing: %+v, %v", current, err)
	}
	link := fmt.Sprintf("%s/richtext-images/body/attachment-%d", parent, current.ID)
	managedImageBytes(ctx, t, browser, link, source)
	consumer.request(ctx, t, http.MethodGet, job.input.Source.URL, nil, "", "", http.StatusNotFound)
	checkManagedPartialCleanup(ctx, t, browser, processor, post.ID, parent, csrf, source)
}

func postRevision(revision int64) *strings.Reader {
	return strings.NewReader(fmt.Sprintf(`{"revision":"%d"}`, revision))
}

func checkManagedPartialCleanup(
	ctx context.Context, t *testing.T, browser managedTestBrowser, processor *managedTestProcessor,
	postID int64, parent, csrf string, source []byte,
) {
	t.Helper()
	post, err := model.Find[models.DemoMessage](ctx, postID)
	if err != nil {
		t.Fatal(err)
	}
	browser.upload(ctx, t, "/admin/demo-message-attachments", csrf,
		fmt.Sprintf(`{"values":{"label":"Partial attachment","post":%q}}`, strconv.FormatInt(post.ID, 10)), "file", source)
	attachment, err := model.Query[models.DemoMessageAttachment]().WhereEq("label", "Partial attachment").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	job := processor.nextJob(t, browser.origin)
	processor.finish(ctx, t, job, "done", true)
	select {
	case <-processor.previewDone:
	case <-time.After(10 * time.Second):
		t.Fatal("worker did not store the first rendition")
	}
	partial := managedPartialKey(ctx, t, attachment.ID)
	disk := storage.From(ctx).Disk(seeders.DemoMessageMediaDisk)
	if exists, err := disk.Exists(ctx, partial); err != nil || !exists {
		t.Fatalf("expected a stored partial rendition: %v", err)
	}
	browser.request(ctx, t, http.MethodDelete, parent, postRevision(post.Revision), "application/json", csrf, http.StatusOK)
	processor.releaseDisplay()
	waitManagedMedia(t, "worker did not reclaim the partial rendition", func() bool {
		exists, err := disk.Exists(ctx, partial)
		return err == nil && !exists
	})
	browser.request(ctx, t, http.MethodPatch, parent+"/restore", postRevision(post.Revision+1),
		"application/json", csrf, http.StatusOK)
	link := fmt.Sprintf("%s/richtext-images/body/attachment-%d", parent, attachment.ID)
	managedImageBytes(ctx, t, browser, link, source)
}

func managedPartialKey(ctx context.Context, t *testing.T, attachmentID int64) string {
	t.Helper()
	row, err := db.Table("flint_media_files").WhereEq("resource_key", "demo-message-attachments").
		WhereEq("record_key", strconv.FormatInt(attachmentID, 10)).Select("file_data").First[struct {
		Data string `db:"file_data"`
	}](ctx)
	if err != nil {
		t.Fatal(err)
	}
	var data host.FileData
	if err := json.Unmarshal([]byte(row.Data), &data); err != nil {
		t.Fatal(err)
	}
	for name, preset := range data.Presets {
		if name != "main" && preset.Size > 0 {
			return preset.RelativePath
		}
	}
	t.Fatal("expected a committed partial rendition in the manifest")
	return ""
}
