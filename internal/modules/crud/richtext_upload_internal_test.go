package crud

import (
	"context"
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
}

func (r attachmentProjectionResource) Definition() resource.Descriptor {
	return resource.Descriptor{Fields: r.fields}
}

func (r attachmentProjectionResource) ModelType() reflect.Type { return r.model }

func (r attachmentProjectionResource) HasCreateRelation(key string, target reflect.Type) bool {
	return key == "post" && r.relation == target
}

func (r attachmentProjectionResource) Authorize(_ context.Context, op resource.Operation) error {
	if r.denyListing && op == resource.List {
		return resource.ErrForbidden
	}
	return nil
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
	handler.putRichTextUploads(request, visible, record)
	if visible["richTextUploads"] == nil {
		t.Fatal("editor did not offer an upload with read and create permissions")
	}
	target.denyListing = true
	resources["attachments"] = target
	hidden := inertia.Props{}
	handler.putRichTextUploads(request, hidden, record)
	if hidden["richTextUploads"] != nil {
		t.Fatal("create-only attachment access exposed an upload that cannot be inserted")
	}
	target.relation = reflect.TypeFor[struct{ Name string }]()
	resources["attachments"] = target
	if err := validateRichTextUploads(resources); err == nil {
		t.Fatal("an attachment relation to the wrong model passed startup checks")
	}
}
