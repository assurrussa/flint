package crud

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

func attachmentUpload(
	source, target laravelmodel.Compiled, binding *resource.RichTextAttachmentUpload,
) *resource.Upload {
	targetMedia, ok := target.(laravelmodel.MediaResource)
	if !ok || !resource.ValidRichTextImageID(binding.IDPrefix+"1") ||
		!targetMedia.HasCreateRelation(binding.ParentField, source.ModelType()) {
		return nil
	}
	for _, field := range target.Definition().Fields {
		if field.Key == binding.FileField && field.Create && field.Upload != nil && field.Upload.Mode == resource.Multipart {
			return field.Upload
		}
	}
	return nil
}

func validateRichTextUploads(resources map[string]laravelmodel.Compiled) error {
	for key, compiled := range resources {
		for _, field := range compiled.Definition().Fields {
			binding := field.RichTextUpload
			if binding == nil {
				continue
			}
			target := resources[binding.Resource]
			if target == nil {
				return fmt.Errorf("resource %q field %q requires RichText attachment resource %q", key, field.Key, binding.Resource)
			}
			upload := attachmentUpload(compiled, target, binding)
			if upload == nil {
				return fmt.Errorf("resource %q field %q: invalid RichText attachment resource, parent or file field", key, field.Key)
			}
			sourceMedia, ok := compiled.(laravelmodel.MediaResource)
			if !ok {
				return fmt.Errorf("resource %q field %q requires media capability", key, field.Key)
			}
			sourceMedia.BindRichTextVideo(field.Key, *upload)
			if field.RichTextMedia == nil {
				sourceMedia.BindRichTextAttachmentResource(field.Key, target)
			}
		}
	}
	return nil
}

type richTextVideoProps struct {
	resource.TusClient
	StatusURL  string `json:"statusUrl"`
	ConfirmURL string `json:"confirmUrl"`
	MaxBytes   int64  `json:"maxBytes"`
}
type richTextUploadProps struct {
	Video      *richTextVideoProps `json:"video,omitempty"`
	CreateURL  string              `json:"createUrl"`
	ChoicesURL string              `json:"choicesUrl"`
	Values     map[string]string   `json:"values"`
	FileField  string              `json:"fileField"`
	IDPrefix   string              `json:"idPrefix"`
	ImageTypes []string            `json:"imageTypes"`
	VideoTypes []string            `json:"videoTypes"`
}

func (p *richTextUploadProps) setMediaTypes(mediaTypes []string) {
	for _, mediaType := range mediaTypes {
		if !resource.SupportsRichTextMedia(mediaType) {
			continue
		}
		if strings.HasPrefix(mediaType, "video/") {
			p.VideoTypes = append(p.VideoTypes, mediaType)
		} else {
			p.ImageTypes = append(p.ImageTypes, mediaType)
		}
	}
	if p.Video != nil && p.Video.ProcessingRequired {
		p.VideoTypes = []string{"video/mp4"}
	}
}

func (h resourceHandler) putRichTextUploads(r *web.Request, props inertia.Props, record resource.Record) error {
	uploads := make(map[string]richTextUploadProps)
	for _, field := range h.resource.Definition().Fields {
		binding := field.RichTextUpload
		if _, allowed := record.RichTextImages[field.Key]; binding == nil || !allowed {
			continue
		}
		target := h.resources[binding.Resource]
		upload := attachmentUpload(h.resource, target, binding)
		if upload == nil || target.Authorize(r, resource.List) != nil || target.Authorize(r, resource.Create) != nil {
			continue
		}
		urlPath := panelweb.URL(panelweb.BasePath(r.Context()), "/"+binding.Resource)
		create := panelweb.MutationURL(r.Context(), urlPath)
		if create == "" {
			continue
		}
		entry := richTextUploadProps{
			CreateURL: create, ChoicesURL: h.recordURL(r, record.ID) + "/richtext-images/" + url.PathEscape(field.Key),
			Values: map[string]string{binding.ParentField: record.ID}, FileField: binding.FileField, IDPrefix: binding.IDPrefix,
		}
		if upload.InlineVideo != nil {
			client, err := upload.InlineVideo.Prepare(r, h.uploadTarget(record.ID, field.Key))
			if err != nil {
				return err
			}
			if !safeTusEndpoint(client.Endpoint) || client.ChunkSize <= 0 {
				return errors.New("invalid RichText video upload configuration")
			}
			base := entry.ChoicesURL + "/video"
			entry.Video = &richTextVideoProps{
				TusClient: client, StatusURL: base + "/status", ConfirmURL: base + "/confirm", MaxBytes: upload.MaxBytes,
			}
		}
		entry.setMediaTypes(upload.MediaTypes)
		if len(entry.ImageTypes)+len(entry.VideoTypes) != 0 {
			uploads[field.Key] = entry
		}
	}
	if len(uploads) != 0 {
		props["richTextUploads"] = uploads
	}
	return nil
}
