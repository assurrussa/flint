package crud

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

type attachmentProjectionResource struct {
	laravelmodel.Compiled
	fields      []resource.Field
	model       reflect.Type
	relation    reflect.Type
	denyListing bool
	denyCreate  bool
	processing  error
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

func (r attachmentProjectionResource) AuthorizeUploadRow(context.Context, string) error { return nil }

func (r attachmentProjectionResource) RichTextImageOptions(context.Context, string, string) ([]resource.RichTextImage, error) {
	return []resource.RichTextImage{{ID: "attachment-1", Label: "Clip", Kind: resource.RichTextVideo}}, nil
}

func (r attachmentProjectionResource) ProcessedRichTextVideo(
	context.Context, resource.UploadTarget, resource.RichTextImage,
) (resource.ProcessingResult, error) {
	return resource.ProcessingResult{State: resource.ProcessingReady}, r.processing
}

type projectionVideoProvider struct{ resource.RichTextVideoUpload }

type requiredProjectionVideoProvider struct{ projectionVideoProvider }

func (requiredProjectionVideoProvider) RequiresVideoProcessing() bool { return true }

func TestAutomaticProcessingProjectsVideoOnlyFieldWithoutMultipartChoices(t *testing.T) {
	upload := &resource.Upload{
		Mode: resource.Multipart, MediaTypes: []string{"video/mp4"}, InlineVideo: requiredProjectionVideoProvider{},
	}
	source := attachmentProjectionResource{fields: []resource.Field{{Key: "file", Upload: upload}}}
	handler := resourceHandler{resource: source}
	projected := handler.formDescriptor().Fields[0].Upload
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
