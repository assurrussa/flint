package crud

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

type attachmentProjectionResource struct {
	laravelmodel.Compiled
	laravelmodel.MediaResource
	fields            []resource.Field
	model             reflect.Type
	relation          reflect.Type
	denyListing       bool
	denyCreate        bool
	denyUpdateID      string
	media             resource.RichTextImage
	processing        error
	processingState   string
	managedProcessing bool
}

func (r attachmentProjectionResource) Definition() resource.Descriptor {
	return resource.Descriptor{Fields: r.fields}
}

func (r attachmentProjectionResource) ModelType() reflect.Type { return r.model }

func (r attachmentProjectionResource) HasCreateRelation(key string, target reflect.Type) bool {
	return key == "post" && r.relation == target
}

func (r attachmentProjectionResource) Authorize(_ context.Context, op resource.Operation) error {
	if r.denyListing && op == resource.List || r.denyCreate && op == resource.Create {
		return resource.ErrForbidden
	}
	return nil
}

func (r attachmentProjectionResource) AuthorizeEditRow(_ context.Context, id string) error {
	if r.denyUpdateID != "" && id == r.denyUpdateID {
		return resource.ErrForbidden
	}
	return nil
}

func (r attachmentProjectionResource) RichTextImage(_ context.Context, _, _, id string) (resource.RichTextImage, error) {
	if id != r.media.ID || id == "" {
		return resource.RichTextImage{}, resource.ErrNotFound
	}
	return r.media, nil
}

func (r attachmentProjectionResource) RichTextImageOptions(context.Context, string, string) ([]resource.RichTextImage, error) {
	return []resource.RichTextImage{{ID: "attachment-1", Label: "Clip", Kind: resource.RichTextVideo}}, nil
}

func (r attachmentProjectionResource) ProcessedRichTextVideo(
	context.Context, resource.UploadTarget, resource.RichTextImage,
) (resource.ProcessingResult, bool, error) {
	state := r.processingState
	if state == "" {
		state = resource.ProcessingReady
	}
	return resource.ProcessingResult{State: state}, r.managedProcessing, r.processing
}

type projectionVideoProvider struct{ resource.RichTextVideoUpload }

type requiredProjectionVideoProvider struct{ projectionVideoProvider }

func (requiredProjectionVideoProvider) RequiresVideoProcessing() bool { return true }

type retryableLegacyVideo struct {
	projectionVideoProvider
	target resource.UploadTarget
	key    string
}

func (p *retryableLegacyVideo) RetryProcessing(_ context.Context, target resource.UploadTarget, key string) error {
	p.target, p.key = target, key
	return nil
}

func TestAutomaticProcessingProjectsVideoOnlyFieldWithoutMultipartChoices(t *testing.T) {
	upload := &resource.Upload{
		Mode: resource.Multipart, MediaTypes: []string{"video/mp4"}, InlineVideo: requiredProjectionVideoProvider{},
	}
	source := attachmentProjectionResource{fields: []resource.Field{{Key: "file", Upload: upload}}}
	handler := resourceHandler{resource: source}
	desc, err := handler.formDescriptorFor(t.Context(), "", resource.Create)
	if err != nil {
		t.Fatal(err)
	}
	projected := desc.Fields[0].Upload
	if projected.MediaTypes == nil || len(projected.MediaTypes) != 0 {
		t.Fatalf("unexpected multipart choices: %#v", projected.MediaTypes)
	}
	if len(upload.MediaTypes) != 1 || upload.MediaTypes[0] != "video/mp4" {
		t.Fatalf("form projection changed the declared editor policy: %#v", upload.MediaTypes)
	}
}

func TestRichTextVideoReaderCanChooseReadyCopyWithoutAttachmentCreate(t *testing.T) {
	field := resource.Field{Key: "body", Read: true, Update: true, RichTextUpload: &resource.RichTextAttachmentUpload{
		Resource: "attachments", ParentField: "post", FileField: "file", IDPrefix: "attachment-",
	}}
	source := attachmentProjectionResource{model: reflect.TypeFor[struct{ Title string }](), fields: []resource.Field{field}}
	target := attachmentProjectionResource{relation: source.model, denyCreate: true, fields: []resource.Field{{
		Key: "file", Create: true, Read: true,
		Upload: &resource.Upload{Mode: resource.Multipart, MediaTypes: []string{"video/mp4"}, InlineVideo: projectionVideoProvider{}},
	}}}
	resources := map[string]laravelmodel.Compiled{"posts": source, "attachments": target}
	handler := resourceHandler{resource: source, base: "/posts", resources: resources}
	r := &web.Request{Request: httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/admin/posts/42/edit", nil)}
	r.SetPathValue("id", "42")
	r.SetPathValue("field", "body")
	record := resource.Record{ID: "42", RichTextImages: map[string][]resource.RichTextImage{"body": nil}}
	props := inertia.Props{"submitUrl": "/admin/posts/42"}
	handler.putRichTextImages(r, props, record)
	if err := handler.putRichTextUploads(r, props, record); err != nil {
		t.Fatal(err)
	}
	if props["richTextVideoChoices"] == nil || props["richTextUploads"] != nil {
		t.Fatalf("edit form did not separate read and create: %v", props)
	}
	slot := handler.uploadTarget("42", "body")
	if err := AuthorizeRichTextVideo(r, resources, slot, field); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("upload admission = %v", err)
	}
	for _, expected := range []string{resource.ProcessingReady, "unavailable"} {
		response := handler.richTextImageOptions(r)
		var data struct {
			Items   []richTextImageOption `json:"items"`
			Pending json.RawMessage       `json:"pending"`
		}
		if err := json.Unmarshal(response.Body, &data); err != nil || response.Status != http.StatusOK ||
			len(data.Pending) != 0 || len(data.Items) != 1 || data.Items[0].Processing != expected || data.Items[0].RetryURL != "" {
			t.Fatalf("read-only video choices = %s, %v", response.Body, err)
		}
		source.processing = errors.New("status unavailable")
		handler.resource = source
	}
}

func TestRichTextUploadRequiresAttachmentReadAndMatchingParent(t *testing.T) {
	source := attachmentProjectionResource{
		model: reflect.TypeFor[struct{ Title string }](),
		fields: []resource.Field{{Key: "body", RichTextUpload: &resource.RichTextAttachmentUpload{
			Resource: "attachments", ParentField: "post", FileField: "file", IDPrefix: "attachment-",
		}}},
	}
	target := attachmentProjectionResource{relation: source.model, fields: []resource.Field{{
		Key: "file", Create: true,
		Upload: &resource.Upload{Mode: resource.Multipart, MediaTypes: []string{"image/png"}},
	}}}
	record := resource.Record{ID: "42", RichTextImages: map[string][]resource.RichTextImage{"body": nil}}
	resources := map[string]laravelmodel.Compiled{"posts": source, "attachments": target}
	handler := resourceHandler{resource: source, base: "/posts", resources: resources}
	request := &web.Request{Request: httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/admin/posts/42/edit", nil)}

	visible := inertia.Props{}
	if err := handler.putRichTextUploads(request, visible, record); err != nil {
		t.Fatal(err)
	}
	if visible["richTextUploads"] == nil {
		t.Fatal("editor did not offer an upload with read and create permissions")
	}
	target.denyListing = true
	resources["attachments"] = target
	hidden := inertia.Props{}
	if err := handler.putRichTextUploads(request, hidden, record); err != nil {
		t.Fatal(err)
	}
	if hidden["richTextUploads"] != nil {
		t.Fatal("create-only attachment access exposed an upload that cannot be inserted")
	}
	target.relation = reflect.TypeFor[struct{ Name string }]()
	resources["attachments"] = target
	if err := validateRichTextUploads(resources); err == nil {
		t.Fatal("an attachment relation to the wrong model passed startup checks")
	}
}

func TestRichTextVideoRetryChecksTheManagedAttachmentRow(t *testing.T) {
	writer, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	for _, tc := range []struct {
		name, deniedID string
		managed        bool
		status         int
	}{
		{name: "row policy denies managed retry", deniedID: "17", managed: true, status: http.StatusForbidden},
		{name: "row policy permits an immutable file", deniedID: "18", managed: true, status: http.StatusAccepted},
		{name: "legacy derivative on a managed field", deniedID: "17", status: http.StatusAccepted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			media := resource.RichTextImage{ID: "attachment-17", Key: "uploads/clip.mp4", Kind: resource.RichTextVideo, Managed: true}
			source := attachmentProjectionResource{
				model: reflect.TypeFor[struct{ Title string }](), media: media,
				processingState: resource.ProcessingFailed, managedProcessing: tc.managed,
				fields: []resource.Field{{Key: "body", Read: true, Update: true, RichTextUpload: &resource.RichTextAttachmentUpload{
					Resource: "attachments", ParentField: "post", FileField: "file", IDPrefix: "attachment-",
				}}},
			}
			managed, legacy := new(retryableFileProcessor), new(retryableLegacyVideo)
			target := attachmentProjectionResource{relation: source.model, denyUpdateID: tc.deniedID, fields: []resource.Field{{
				Key: "file", Read: true, Create: true,
				Upload: &resource.Upload{Mode: resource.Multipart, InlineVideo: legacy, Processing: managed},
			}}}
			handler := resourceHandler{
				resource: source, base: "/posts",
				resources: map[string]laravelmodel.Compiled{"posts": source, "attachments": target},
			}
			kernel := &web.Kernel{Handler: func(r *web.Request) *web.Response {
				r.SetPathValue("id", "42")
				r.SetPathValue("field", "body")
				r.SetPathValue("image", media.ID)
				if r.Method == http.MethodGet {
					return handler.richTextImageOptions(r)
				}
				return handler.retryRichTextVideo(r)
			}}
			ctx := writer.Context(t.Context())
			options := httptest.NewRecorder()
			kernel.ServeHTTP(options, httptest.NewRequestWithContext(ctx, http.MethodGet, "/choices?id="+media.ID, nil))
			var body struct {
				Items []richTextImageOption `json:"items"`
			}
			allowed := tc.status == http.StatusAccepted
			if err := json.Unmarshal(options.Body.Bytes(), &body); err != nil || options.Code != http.StatusOK ||
				len(body.Items) != 1 || (body.Items[0].RetryURL != "") != allowed {
				t.Fatalf("choices = %d %s, want retry action %v, decode error %v", options.Code, options.Body, allowed, err)
			}
			r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/retry", nil)
			r.Header.Set("Accept", "application/json")
			response := httptest.NewRecorder()
			kernel.ServeHTTP(response, r)
			if response.Code != tc.status {
				t.Fatalf("retry = %d %s, want %d", response.Code, response.Body, tc.status)
			}
			switch {
			case allowed && tc.managed:
				want := resource.UploadTarget{Resource: "attachments", RecordID: "17", Field: "file"}
				if managed.target != want || managed.key != media.Key || legacy.key != "" {
					t.Fatalf("managed retry did not use the authorized attachment: %#v / %#v", managed, legacy)
				}
			case allowed:
				want := resource.UploadTarget{Resource: "posts", RecordID: "42", Field: "body"}
				if legacy.target != want || legacy.key != media.Key || managed.key != "" {
					t.Fatalf("legacy retry did not use the parent slot: %#v / %#v", legacy, managed)
				}
			case managed.key != "" || legacy.key != "":
				t.Fatal("denied request queued a retry")
			}
		})
	}
}
