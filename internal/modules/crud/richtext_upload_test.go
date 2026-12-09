package crud

import (
	"testing"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
)

type attachmentTestResource struct {
	laravelmodel.Compiled
	fields []resource.Field
	parent string
}

func (r attachmentTestResource) Definition() resource.Descriptor {
	return resource.Descriptor{Fields: r.fields}
}

func (r attachmentTestResource) HasCreateRelation(key string) bool { return key == r.parent }

func TestRichTextAttachmentReusesRegisteredFile(t *testing.T) {
	source := attachmentTestResource{fields: []resource.Field{{Key: "description", RichTextUpload: &resource.RichTextAttachmentUpload{
		Resource: "assets", ParentField: "product", FileField: "asset", IDPrefix: "asset-",
	}}}}
	policy := &resource.Upload{Mode: resource.Multipart, MaxBytes: 12345, MediaTypes: []string{"image/png"}}
	target := attachmentTestResource{parent: "product", fields: []resource.Field{{Key: "asset", Create: true, Upload: policy}}}
	resources := map[string]laravelmodel.Compiled{"products": source, "assets": target}
	if err := validateRichTextUploads(resources); err != nil {
		t.Fatal(err)
	}
	if got := attachmentUpload(target, source.fields[0].RichTextUpload); got != policy {
		t.Fatalf("attachment field did not reuse its registered upload policy: %+v", got)
	}
	target.parent = "wrong-parent"
	resources["assets"] = target
	if err := validateRichTextUploads(resources); err == nil {
		t.Fatal("accepted a parent field that is not a createable Laravel relation")
	}
}
