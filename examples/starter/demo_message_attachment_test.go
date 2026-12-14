package main_test

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
)

const (
	demoAttachmentPath     = "/admin/demo-message-attachments"
	demoAttachmentFilename = "Shoreline note.txt"
)

func TestDemoPostAttachments(t *testing.T) {
	for _, engine := range []string{"SQLITE", "POSTGRES", "MYSQL"} {
		t.Run(engine, func(t *testing.T) {
			dsn := "sqlite:" + filepath.Join(t.TempDir(), "attachments.sqlite")
			if engine != "SQLITE" {
				dsn = os.Getenv("FLINT_TEST_STARTER_ATTACHMENT_" + engine + "_URL")
				if dsn == "" {
					t.Skip("provide a disposable database")
				}
			}
			checkDemoPostAttachments(t, dsn)
		})
	}
}

func checkDemoPostAttachments(t *testing.T, dsn string) {
	t.Helper()
	options, panel := bootstrap.Build(config.NewEnv(map[string]string{
		"APP_BASE_PATH": t.TempDir(), "APP_ENV": "testing", "APP_URL": "http://127.0.0.1",
		"APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "BCRYPT_ROUNDS": "4", "FLINT_DEMO_MESSAGES": "true",
		"DATABASE_URL": dsn, "SESSION_DRIVER": "cookie", "FLINT_INDEPENDENT_AUTH": "true",
	}), bootstrap.DemoVideo{})
	app := laraveltest.New(t, options)
	app.Command("migrate --force").AssertSuccessful()
	app.Command("migrate --force").AssertSuccessful()
	app.Command("db:seed demo-message --force").AssertSuccessful()
	const otherAddress = "no-attachment-access@example.test"
	for _, email := range []string{independentEmail, otherAddress} {
		app.Command("flint:admin:create "+email,
			laraveltest.Answer("Administrator password", independentSecret),
			laraveltest.Answer("Repeat the administrator password", independentSecret)).AssertSuccessful()
	}
	owner := openStarterBrowser(t, options, panel)
	owner.loginAdmin("")
	post, err := model.Query[models.DemoMessage]().WhereEq("seed_key", seeders.DemoMessageSeedKey).First(app.Context())
	if err != nil {
		t.Fatal(err)
	}
	checkInlineMediaRegistration(t, owner, post.ID)
	csrf, image, note := attachDemoFiles(t, owner, post.ID)
	checkDemoAttachmentIsolation(t, app, owner, post, image, note)
	checkDetailGallery(t, app, owner, post, image, note)
	checkTrashedDemoPostAttachments(t, app, owner, post, csrf, image)
	checkDemoAttachmentAccess(t, owner, image, csrf, otherAddress, app)
	checkInlineMediaOutsidePicker(t, app, owner, post.ID, csrf, image)
	checkAttachmentPostOutsidePicker(t, app, owner)
}

func checkAttachmentPostOutsidePicker(t *testing.T, app *laraveltest.Client, owner starterBrowser) {
	t.Helper()
	var last models.DemoMessage
	for i := range 51 {
		last = models.DemoMessage{Subject: fmt.Sprintf("Outside picker %d", i), Body: "{}", Revision: 1}
		if err := model.Create(app.Context(), &last); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"filter.post-id", "post"} {
		page := owner.get(fmt.Sprintf("%s/create?%s=%d", demoAttachmentPath, key, last.ID))
		page.wantStatus(t, http.StatusOK)
		if !strings.Contains(page.body, fmt.Sprintf(`"initialValues":{"post":"%d"}`, last.ID)) ||
			!strings.Contains(page.body, last.Subject) {
			t.Fatalf("missing selected post or label outside the first page via %s", key)
		}
	}
}

func checkInlineMediaRegistration(t *testing.T, owner starterBrowser, id int64) {
	t.Helper()
	page := owner.get(fmt.Sprintf("/admin/demo-messages/%d/edit", id))
	page.wantStatus(t, http.StatusOK)
	for _, value := range []string{
		"richTextUploads", demoAttachmentPath, fmt.Sprintf(`"post":"%d"`, id),
		"image/png", "video/mp4",
	} {
		if !strings.Contains(page.body, value) {
			t.Fatalf("editor did not project registered attachment settings: %q", value)
		}
	}
	if strings.Contains(page.body, `"filenameField"`) {
		t.Fatal("editor must leave filename defaults to the attachment resource")
	}
}

func checkInlineMediaOutsidePicker(
	t *testing.T, app *laraveltest.Client, owner starterBrowser, postID int64, csrf, image string,
) {
	t.Helper()
	mutation := fmt.Sprintf(`{"values":{"label":"Older inline photo","post":"%d"}}`, postID)
	demoAttachmentUpload(t, owner, csrf, mutation, image).wantStatus(t, http.StatusOK)
	ctx := app.Context()
	older, err := model.Query[models.DemoMessageAttachment]().WhereEq("label", "Older inline photo").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// A library can outgrow the chooser. Old protected references must still
	// load and save; no need to write 51 duplicate fixture objects.
	for range 51 {
		newer := models.DemoMessageAttachment{PostID: postID, Label: "Newer photo", FileKey: older.FileKey, Revision: 1}
		if err := model.Create(ctx, &newer); err != nil {
			t.Fatal(err)
		}
	}
	parent := fmt.Sprintf("/admin/demo-messages/%d", postID)
	list := parent + "/richtext-images/body"
	mediaID := fmt.Sprintf("attachment-%d", older.ID)
	options := owner.get(list)
	options.wantStatus(t, http.StatusOK)
	if strings.Contains(options.body, mediaID+`"`) {
		t.Fatal("expected old reference to be outside the finite picker")
	}
	single := owner.get(list + "?id=" + mediaID)
	single.wantStatus(t, http.StatusOK)
	if !strings.Contains(single.body, mediaID+`"`) {
		t.Fatal("direct lookup did not return the authorized old reference")
	}
	response := owner.get(list + "/" + mediaID)
	response.wantStatus(t, http.StatusOK)
	if response.body != image {
		t.Fatal("the old media preview did not return its original bytes")
	}
	post, err := model.Find[models.DemoMessage](ctx, postID)
	if err != nil {
		t.Fatal(err)
	}
	document := fmt.Sprintf(`{"type":"doc","content":[{"type":"flintImage","attrs":{"id":%q}}]}`, mediaID)
	body := fmt.Sprintf(`{"revision":"%d","values":{"body":%q}}`, post.Revision, document)
	owner.send(http.MethodPatch, parent, body, http.Header{
		"Content-Type": {"application/json"}, "Accept": {"application/json"}, "X-CSRF-TOKEN": {csrf},
	}).wantStatus(t, http.StatusOK)
	edit := owner.get(parent + "/edit")
	edit.wantStatus(t, http.StatusOK)
	if !strings.Contains(edit.body, list+"/"+mediaID) {
		t.Fatal("edit page did not expose the existing reference beyond the finite picker")
	}
}

func attachDemoFiles(t *testing.T, owner starterBrowser, postID int64) (csrf, image, note string) {
	t.Helper()
	postURL := fmt.Sprintf("/admin/demo-messages/%d/edit", postID)
	listURL := fmt.Sprintf("%s?filter.post-id=%d", demoAttachmentPath, postID)
	createURL := fmt.Sprintf("%s/create?filter.post-id=%d", demoAttachmentPath, postID)
	page := owner.get(postURL)
	page.wantStatus(t, http.StatusOK)
	if !strings.Contains(page.body, listURL) {
		t.Fatal("saved post has no attachment link")
	}
	list := owner.get(listURL)
	list.wantStatus(t, http.StatusOK)
	if !strings.Contains(list.body, createURL) {
		t.Fatal("scoped attachment list has no create action")
	}
	create := owner.get(createURL)
	create.wantStatus(t, http.StatusOK)
	if !strings.Contains(create.body, fmt.Sprintf(`"initialValues":{"post":"%d"}`, postID)) ||
		!strings.Contains(create.body, `"backUrl":"`+listURL+`"`) {
		t.Fatal("attachment create did not preselect its post")
	}
	legacy := owner.get(fmt.Sprintf("%s/create?post=%d", demoAttachmentPath, postID))
	legacy.wantStatus(t, http.StatusOK)
	if !strings.Contains(legacy.body, fmt.Sprintf(`"initialValues":{"post":"%d"}`, postID)) {
		t.Fatal("existing attachment bookmarks no longer select the post")
	}
	csrf = csrfMeta(t, create.body)
	image = fixturePhotoPNG(t, 73)
	note = "private shoreline note"
	explicit := fmt.Sprintf(`{"values":{"label":"Coastal picture","post":"%d"}}`, postID)
	demoAttachmentUpload(t, owner, csrf, explicit, image).wantStatus(t, http.StatusOK)
	unnamed := fmt.Sprintf(`{"values":{"post":"%d"}}`, postID)
	demoAttachmentUpload(t, owner, csrf, unnamed, note).wantStatus(t, http.StatusOK)
	demoAttachmentUpload(t, owner, csrf, `{"values":{"label":"Invalid post","post":"999999"}}`, note).
		wantStatus(t, http.StatusUnprocessableEntity)
	return csrf, image, note
}

func checkDemoAttachmentIsolation(
	t *testing.T, app *laraveltest.Client, owner starterBrowser, post models.DemoMessage, image, note string,
) {
	t.Helper()
	rows, err := model.Query[models.DemoMessageAttachment]().WhereEq("post_id", post.ID).OrderBy("id").Get(app.Context())
	if err != nil || len(rows) != 2 {
		t.Fatalf("want two linked attachment records, got %d: %v", len(rows), err)
	}
	if rows[0].Label != "Coastal picture" || rows[1].Label != demoAttachmentFilename {
		t.Fatalf("explicit label or filename default not saved: %q, %q", rows[0].Label, rows[1].Label)
	}
	postView := fmt.Sprintf("/admin/demo-messages/%d/view", post.ID)
	list := owner.get(demoAttachmentPath)
	list.wantStatus(t, http.StatusOK)
	if !strings.Contains(list.body, `"post":"`+postView+`"`) {
		t.Fatal("attachment list did not expose the parent read-only link")
	}
	for _, size := range []int{len(image), len(note)} {
		if !strings.Contains(list.body, fmt.Sprintf(`"size":%d`, size)) {
			t.Fatalf("attachment list missing byte size %d", size)
		}
	}
	opened := owner.get(postView)
	opened.wantStatus(t, http.StatusOK)
	if !strings.Contains(opened.body, `"openRecord"`) || !strings.Contains(opened.body, post.Subject) {
		t.Fatal("parent view did not open the publication")
	}
	urlFor := func(id int64) string { return fmt.Sprintf("%s/%d", demoAttachmentPath, id) }
	for i, data := range []string{image, note} {
		link := urlFor(rows[i].ID) + "/files/file"
		response := owner.get(link)
		response.wantStatus(t, http.StatusOK)
		if response.body != data || !strings.HasPrefix(response.headers.Get("Content-Disposition"), "attachment") {
			t.Fatal("protected attachment did not return exact bytes as a download")
		}
		metadata := owner.get(link + "?variant=metadata")
		metadata.wantStatus(t, http.StatusOK)
		if metadata.body != fmt.Sprintf(`{"size":%d}`, len(data)) || metadata.headers.Get("Cache-Control") != "private, no-store" {
			t.Fatal("protected metadata did not return the private file size")
		}
	}
	inline := owner.get(urlFor(rows[0].ID) + "/files/file?variant=preview")
	inline.wantStatus(t, http.StatusOK)
	if inline.body != image || inline.headers.Get("Content-Type") != "image/png" ||
		inline.headers.Get("X-Content-Type-Options") != "nosniff" || inline.headers.Get("Cache-Control") != "private, no-store" {
		t.Fatal("the Resource file route did not send the original safe image inline")
	}
	owner.get(urlFor(rows[1].ID)+"/files/file?variant=preview").wantStatus(t, http.StatusNotFound)
	preview := owner.get(urlFor(rows[0].ID) + "/preview")
	preview.wantStatus(t, http.StatusOK)
	if preview.body != image || preview.headers.Get("Content-Type") != "image/png" ||
		preview.headers.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("preview does not return the narrowly allowed inline image")
	}
	owner.get(urlFor(rows[1].ID)+"/preview").wantStatus(t, http.StatusNotFound)
	owner.get(urlFor(rows[0].ID)+"/files/other").wantStatus(t, http.StatusNotFound)
	unrelated := owner.get(demoAttachmentPath + "?filter.post-id=999999")
	unrelated.wantStatus(t, http.StatusOK)
	if strings.Contains(unrelated.body, "Coastal picture") || strings.Contains(unrelated.body, demoAttachmentFilename) {
		t.Fatal("post filter showed rows attached to a different record")
	}
	unchanged, err := model.Find[models.DemoMessage](app.Context(), post.ID)
	if err != nil || unchanged.Body != post.Body || unchanged.Revision != post.Revision {
		t.Fatal("attachment operations changed the message")
	}
}

func checkTrashedDemoPostAttachments(
	t *testing.T, app *laraveltest.Client, owner starterBrowser, post models.DemoMessage, csrf, image string,
) {
	t.Helper()
	ctx := app.Context()
	record, err := model.Query[models.DemoMessageAttachment]().WhereEq("label", "Coastal picture").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	parent := fmt.Sprintf("/admin/demo-messages/%d", post.ID)
	base := fmt.Sprintf("%s/%d", demoAttachmentPath, record.ID)
	list := fmt.Sprintf("%s?filter.post-id=%d", demoAttachmentPath, post.ID)
	h := http.Header{"Content-Type": {"application/json"}, "Accept": {"application/json"}, "X-CSRF-TOKEN": {csrf}}
	revision := func(n int64) string { return fmt.Sprintf(`{"revision":"%d"}`, n) }

	owner.send(http.MethodDelete, parent, revision(post.Revision+1), h).wantStatus(t, http.StatusConflict)
	owner.send(http.MethodDelete, parent, revision(post.Revision), h).wantStatus(t, http.StatusOK)
	owner.get(parent+"/edit").wantStatus(t, http.StatusNotFound)
	owner.get(parent+"/detail-attachments").wantStatus(t, http.StatusNotFound)
	owner.get(fmt.Sprintf("%s/detail-attachments/body/%d", parent, record.ID)).wantStatus(t, http.StatusNotFound)
	owner.get(base+"/edit").wantStatus(t, http.StatusNotFound)
	for _, file := range demoFileVariantURLs(base) {
		owner.get(file).wantStatus(t, http.StatusNotFound)
	}
	owner.get(base+"/preview").wantStatus(t, http.StatusNotFound)
	hidden := owner.get(list)
	hidden.wantStatus(t, http.StatusOK)
	if strings.Contains(hidden.body, record.Label) || strings.Contains(hidden.body, "Attach a file") {
		t.Fatal("attachments for a trashed post remain accessible")
	}
	for _, key := range []string{"filter.post-id", "post"} {
		create := owner.get(fmt.Sprintf("%s/create?%s=%d", demoAttachmentPath, key, post.ID))
		create.wantStatus(t, http.StatusOK)
		if strings.Contains(create.body, `"initialValues"`) {
			t.Fatal("trashed post preselected for a new attachment")
		}
	}
	demoAttachmentUpload(t, owner, csrf, fmt.Sprintf(`{"values":{"label":"Stale post","post":"%d"}}`, post.ID), image).
		wantStatus(t, http.StatusUnprocessableEntity)
	saved, err := storage.From(ctx).Disk(seeders.DemoMessageMediaDisk).Get(ctx, record.FileKey)
	if err != nil || string(saved) != image {
		t.Fatalf("trashing a post removed its underlying attachment: %v", err)
	}
	deleted, err := model.Find[models.DemoMessage](ctx, post.ID)
	if err != nil || deleted.DeletedAt == nil || deleted.Revision != post.Revision+1 {
		t.Fatalf("post was not reversibly trashed: %+v, %v", deleted, err)
	}
	owner.send(http.MethodPatch, parent+"/restore", revision(deleted.Revision), h).wantStatus(t, http.StatusOK)
	owner.get(parent+"/edit").wantStatus(t, http.StatusOK)
	owner.get(base+"/preview").wantStatus(t, http.StatusOK)
	download := owner.get(base + "/files/file")
	download.wantStatus(t, http.StatusOK)
	if download.body != image {
		t.Fatal("restore did not re-expose unchanged attachment bytes")
	}
}

func checkDemoAttachmentAccess(
	t *testing.T, owner starterBrowser, image, csrf, otherAddress string, app *laraveltest.Client,
) {
	t.Helper()
	record, err := model.Query[models.DemoMessageAttachment]().WhereEq("label", "Coastal picture").First(app.Context())
	if err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("%s/%d", demoAttachmentPath, record.ID)
	post := fmt.Sprintf("/admin/demo-messages/%d", record.PostID)
	inline := fmt.Sprintf("%s/richtext-images/body/attachment-%d", post, record.ID)
	inlineImage := owner.get(inline)
	inlineImage.wantStatus(t, http.StatusOK)
	if inlineImage.body != image {
		t.Fatal("inline attachment did not serve the original private image")
	}
	other := owner
	copyClient := *owner.client
	copyClient.Jar, err = cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	other.client = &copyClient
	for _, file := range demoFileVariantURLs(base) {
		other.get(file).wantRedirect(t, adminLoginPath)
	}
	other.get(base+"/preview").wantRedirect(t, adminLoginPath)
	other.get(post+"/view").wantRedirect(t, adminLoginPath+"?"+url.Values{"return_to": {post + "/view"}}.Encode())
	other.get(inline).wantRedirect(t, adminLoginPath)
	gallery := post + "/detail-attachments"
	galleryImage := fmt.Sprintf("%s/body/%d", gallery, record.ID)
	other.get(gallery).wantRedirect(t, adminLoginPath)
	other.get(galleryImage).wantRedirect(t, adminLoginPath)
	login := other.get(adminLoginPath)
	other.postForm(adminLoginPath, url.Values{
		"email": {otherAddress}, "password": {independentSecret}, "_token": {formToken(t, login.body)},
	}).wantRedirect(t, "/admin")
	for _, file := range demoFileVariantURLs(base) {
		other.get(file).wantStatus(t, http.StatusForbidden)
	}
	other.get(base+"/preview").wantStatus(t, http.StatusForbidden)
	other.get(post+"/view").wantStatus(t, http.StatusForbidden)
	other.get(inline).wantStatus(t, http.StatusForbidden)
	other.get(gallery).wantStatus(t, http.StatusForbidden)
	other.get(galleryImage).wantStatus(t, http.StatusForbidden)
	checkDetailGalleryReader(t, app, owner, other, otherAddress, detailGalleryURLs{gallery, galleryImage, inline}, image)
	readerList := other.get(demoAttachmentPath)
	readerList.wantStatus(t, http.StatusOK)
	if !strings.Contains(readerList.body, `"post":"`+post+`/view"`) {
		t.Fatal("list-only attachment reader could not navigate to the post")
	}
	other.get(post+"/view").wantStatus(t, http.StatusOK)
	other.get(post+"/edit").wantStatus(t, http.StatusForbidden)
	h := http.Header{"Content-Type": {"application/json"}, "Accept": {"application/json"}}
	h.Set("X-CSRF-TOKEN", csrfMeta(t, other.get("/admin").body))
	other.send(http.MethodDelete, base, `{"revision":"1"}`, h).wantStatus(t, http.StatusForbidden)
	h.Set("X-CSRF-TOKEN", csrf)
	owner.send(http.MethodPatch, base, `{"revision":"1","values":{"post":"999999"}}`, h).
		wantStatus(t, http.StatusUnprocessableEntity)
	owner.send(http.MethodDelete, base, `{"revision":"7"}`, h).wantStatus(t, http.StatusConflict)
	parent, err := model.Find[models.DemoMessage](app.Context(), record.PostID)
	if err != nil {
		t.Fatal(err)
	}
	owner.send(http.MethodDelete, base, `{"revision":"1"}`, h).wantStatus(t, http.StatusOK)
	stale := fmt.Sprintf(`{"revision":"%d","values":{"subject":"Stale editor"}}`, parent.Revision)
	owner.send(http.MethodPatch, post, stale, h).wantStatus(t, http.StatusConflict)
	owner.get(inline).wantStatus(t, http.StatusNotFound)
	owner.get(galleryImage).wantStatus(t, http.StatusNotFound)
	for _, file := range demoFileVariantURLs(base) {
		owner.get(file).wantStatus(t, http.StatusNotFound)
	}
	owner.get(base+"/preview").wantStatus(t, http.StatusNotFound)
	saved, err := storage.From(app.Context()).Disk(seeders.DemoMessageMediaDisk).Get(app.Context(), record.FileKey)
	if err != nil || string(saved) != image {
		t.Fatalf("detach removed the underlying disk object: %v", err)
	}
}

func demoFileVariantURLs(base string) [3]string {
	file := base + "/files/file"
	return [3]string{file, file + "?variant=preview", file + "?variant=metadata"}
}

func demoAttachmentUpload(t *testing.T, owner starterBrowser, csrf, mutation, contents string) starterResponse {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("mutation", mutation); err != nil {
		t.Fatal(err)
	}
	part, err := form.CreateFormFile("files[file]", demoAttachmentFilename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(contents)); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	return owner.send(http.MethodPost, demoAttachmentPath, body.String(), http.Header{
		"Content-Type": {form.FormDataContentType()}, "Accept": {"application/json"}, "X-CSRF-TOKEN": {csrf},
	})
}
