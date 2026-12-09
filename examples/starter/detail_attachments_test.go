package main_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/internal/adminauth"
	panelmodel "github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
)

func checkDetailGallery(
	t *testing.T, app *laraveltest.Client, owner starterBrowser, post models.DemoMessage, image, note string,
) {
	t.Helper()
	ctx := app.Context()
	other := models.DemoMessage{Subject: "Another post", Body: `{"type":"doc","content":[]}`, Revision: 1}
	if err := model.Create(ctx, &other); err != nil {
		t.Fatal(err)
	}
	const mp4Fixture = "synthetic bytes for HTTP range assertions"
	const mp4Key = "demo-message-media/attachments/private-video-key.mp4"
	if err := storage.From(ctx).Disk(seeders.DemoMessageMediaDisk).Put(ctx, mp4Key, []byte(mp4Fixture)); err != nil {
		t.Fatal(err)
	}
	for _, parent := range []int64{post.ID, other.ID} {
		row := models.DemoMessageAttachment{PostID: parent, Label: "A clip", FileKey: mp4Key, Revision: 1}
		if err := model.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
	}
	listPage := owner.get("/admin/demo-messages")
	listPage.wantStatus(t, http.StatusOK)
	if !strings.Contains(listPage.body, `"detailAttachments":true`) || strings.Contains(listPage.body, mp4Key) {
		t.Fatal("the list should only expose the detail-gallery opt-in, not lazy media data")
	}
	base := fmt.Sprintf("/admin/demo-messages/%d/detail-attachments", post.ID)
	gallery := owner.get(base)
	gallery.wantStatus(t, http.StatusOK)
	var data struct {
		Items []struct {
			URL   string `json:"url"`
			Label string `json:"label"`
			Kind  string `json:"kind"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(gallery.body), &data); err != nil || len(data.Items) != 3 {
		t.Fatalf("expected exactly the three related private objects: %v %s", err, gallery.body)
	}
	if strings.Contains(gallery.body, mp4Key) || strings.Contains(gallery.body, "demo-message-media") ||
		gallery.headers.Get("Cache-Control") != "private, no-store" {
		t.Fatal("gallery leaked disk data or was cacheable")
	}
	for _, item := range data.Items {
		switch item.Kind {
		case "video":
			resp := owner.send(http.MethodGet, item.URL, "", http.Header{"Range": {"bytes=0-8"}})
			resp.wantStatus(t, http.StatusPartialContent)
			if resp.body != mp4Fixture[:9] || resp.headers.Get("Content-Type") != "video/mp4" ||
				resp.headers.Get("Content-Range") != fmt.Sprintf("bytes 0-8/%d", len(mp4Fixture)) ||
				resp.headers.Get("Cache-Control") != "private, no-store" {
				t.Fatal("video preview did not stream the authorized byte range")
			}
			wrong := strings.Replace(item.URL, base, fmt.Sprintf("/admin/demo-messages/%d/detail-attachments", other.ID), 1)
			owner.get(wrong).wantStatus(t, http.StatusNotFound)
		case "file":
			resp := owner.get(item.URL)
			resp.wantStatus(t, http.StatusOK)
			if resp.body != note || item.Label != demoAttachmentFilename ||
				!strings.HasPrefix(resp.headers.Get("Content-Disposition"), "attachment") {
				t.Fatal("document should be downloadable, not rendered inline")
			}
		case "":
			resp := owner.get(item.URL)
			resp.wantStatus(t, http.StatusOK)
			if resp.body != image || resp.headers.Get("Content-Type") != "image/png" || item.Label != "Coastal picture" {
				t.Fatal("image preview did not return the linked photo")
			}
		default:
			t.Fatalf("unexpected gallery media kind %q", item.Kind)
		}
	}
}

type detailGalleryURLs struct{ gallery, photo, editor string }

func checkDetailGalleryReader(
	t *testing.T, app *laraveltest.Client, owner, reader starterBrowser,
	email string, urls detailGalleryURLs, image string,
) {
	t.Helper()
	account, err := adminauth.FindEmail(app.Context(), email)
	if err != nil {
		t.Fatal(err)
	}
	member := flint.Principal{Namespace: panelmodel.AdminNamespace, Subject: strconv.FormatInt(account.ID, 10)}
	const accessURL = "/admin/access"
	headers := http.Header{
		"Content-Type": {"application/json"}, "Accept": {"application/json"},
		"X-CSRF-TOKEN": {csrfMeta(t, owner.get(accessURL).body)},
	}
	type accessData struct {
		Snapshot flint.AccessSnapshot `json:"snapshot"`
	}
	resp := owner.send(http.MethodGet, accessURL, "", headers)
	resp.wantStatus(t, http.StatusOK)
	var data accessData
	if err := json.Unmarshal([]byte(resp.body), &data); err != nil {
		t.Fatal(err)
	}
	generation := data.Snapshot.Generation
	change := func(input flint.AccessChange) {
		t.Helper()
		input.ExpectedGeneration = generation
		raw, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		resp := owner.send(http.MethodPost, accessURL, string(raw), headers)
		resp.wantStatus(t, http.StatusOK)
		var result struct {
			Generation uint64 `json:"generation,string"`
		}
		if err := json.Unmarshal([]byte(resp.body), &result); err != nil {
			t.Fatal(err)
		}
		generation = result.Generation
	}
	if !slices.Contains(data.Snapshot.Members, member) {
		change(flint.AccessChange{Operation: flint.AccessAddMember, Principal: member})
	}
	grant := func(roleID, key string) {
		t.Helper()
		change(flint.AccessChange{Operation: flint.AccessCreateRole, Role: flint.AccessRole{
			ID: roleID, Name: roleID, Permissions: []string{flint.ResourcePermission(key, resource.List)},
		}})
		change(flint.AccessChange{Operation: flint.AccessAssignRole, Assignment: flint.AccessAssignment{
			Principal: member, RoleID: roleID,
		}})
	}
	grant("read-posts", "demo-messages")
	waitGalleryStatus(t, reader, urls.gallery, http.StatusOK)
	empty := reader.get(urls.gallery)
	if empty.body != `{"items":[]}` {
		t.Fatalf("reader without attachment listing saw attachment data: %s", empty.body)
	}
	reader.get(urls.photo).wantStatus(t, http.StatusForbidden)
	grant("read-attachments", "demo-message-attachments")
	preview := waitGalleryStatus(t, reader, urls.photo, http.StatusOK)
	if preview.body != image {
		t.Fatal("list-only member did not receive the original image")
	}
	reader.get(urls.editor).wantStatus(t, http.StatusForbidden)
}

func waitGalleryStatus(t *testing.T, browser starterBrowser, url string, status int) starterResponse {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		response := browser.get(url)
		if response.status == status {
			return response
		}
		if !time.Now().Before(deadline) {
			response.wantStatus(t, status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
