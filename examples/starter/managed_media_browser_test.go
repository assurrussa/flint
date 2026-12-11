package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
)

func TestStarterBrowserRetriesImmutableAttachment(t *testing.T) {
	playwright := os.Getenv("FLINT_PLAYWRIGHT_PACKAGE")
	if playwright == "" {
		t.Skip("set FLINT_PLAYWRIGHT_PACKAGE to the test Playwright module")
	}
	for _, client := range []string{"react", "vue"} {
		t.Run(client, func(t *testing.T) {
			checkBrowserRetryAttachment(t, playwright, client)
		})
	}
}

func checkBrowserRetryAttachment(t *testing.T, playwright, client string) {
	t.Helper()
	processor := newManagedTestProcessor(t)
	engine := httptest.NewServer(http.HandlerFunc(processor.handler))
	t.Cleanup(engine.Close)
	app, browser := startManagedMediaForClient(t, engine.URL+"/jobs", processor.token, client)
	ctx := app.Context(t.Context())
	post, err := model.Query[models.DemoMessage]().WhereEq("seed_key", seeders.DemoMessageSeedKey).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	parent := fmt.Sprintf("/admin/demo-messages/%d", post.ID)
	source := managedPNG(t, 9, 70)
	browser.upload(ctx, t, "/admin/demo-message-attachments", browser.csrf(ctx, t, parent+"/edit"),
		fmt.Sprintf(`{"values":{"label":"Retry photo","post":%q}}`, strconv.FormatInt(post.ID, 10)), "file", source)
	attachment, err := model.Query[models.DemoMessageAttachment]().WhereEq("label", "Retry photo").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	job := processor.nextJob(t, browser.origin)
	processor.finish(ctx, t, job, "failed", false)
	waitManagedMedia(t, "worker did not reconcile the failed attachment", func() bool {
		state, err := db.Table("gouploads_media_operations").WhereEq("attempt_id", job.input.ID).Select("state").First[struct {
			State string `db:"state"`
		}](ctx)
		return err == nil && state.State == "failed"
	})
	link := fmt.Sprintf("%s/richtext-images/body/attachment-%d", parent, attachment.ID)
	managedImageBytes(ctx, t, browser, link, source)
	edit := fmt.Sprintf("/admin/demo-message-attachments/%d/edit", attachment.ID)
	csrf := browser.csrf(ctx, t, edit)
	browser.request(ctx, t, http.MethodPatch, strings.TrimSuffix(edit, "/edit"),
		strings.NewReader(fmt.Sprintf(`{"revision":"%d","values":{"file":"replacement.png"}}`, attachment.Revision)),
		"application/json", csrf, http.StatusUnprocessableEntity)
	runBrowserRetryAttachment(t, processor, playwright, browser.origin, edit, job)
	managedImageBytes(ctx, t, browser, link, processor.artifacts["display"])
	current, err := model.Find[models.DemoMessage](ctx, post.ID)
	if err != nil || current.Body != post.Body || current.Revision != post.Revision {
		t.Fatalf("retry changed the parent publication: %v", err)
	}
}

func runBrowserRetryAttachment(
	t *testing.T, processor *managedTestProcessor, playwright, origin, edit string, first managedTestJob,
) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	//nolint:gosec // Fixed Node invocation of the repository browser test.
	command := exec.CommandContext(ctx, "node", "testdata/managed-photo-retry.mjs", playwright, origin, edit)
	command.Env = append(os.Environ(), "FLINT_VIDEO_TEST_PASSWORD="+browserPassword)
	type result struct {
		output []byte
		err    error
	}
	done := make(chan result, 1)
	go func() {
		output, err := command.CombinedOutput()
		done <- result{output: output, err: err}
	}()
	select {
	case retry := <-processor.submitted:
		if retry.input.ID == first.input.ID {
			t.Fatal("the browser retry did not create a fresh Media Resizer job")
		}
		processor.finish(ctx, t, retry, "done", false)
	case browser := <-done:
		t.Fatalf("browser did not retry a failed attachment: %v\n%s", browser.err, browser.output)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	browser := <-done
	if browser.err != nil {
		t.Fatalf("browser did not observe the completed retry: %v\n%s", browser.err, browser.output)
	}
}
