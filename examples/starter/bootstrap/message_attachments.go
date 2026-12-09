package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const (
	demoMessageKey        = "demo-messages"
	demoAttachmentKey     = "demo-message-attachments"
	attachmentPostKey     = "post-id"
	attachmentPostField   = "post"
	attachmentLabelField  = "label"
	demoVideoMP4          = "video/mp4"
	demoVideoWebM         = "video/webm"
	attachmentDirectory   = "demo-message-media/attachments"
	attachmentPreviewPath = "/" + demoAttachmentKey + "/{id}/preview"
)

type demoAttachmentAccess struct {
	panel func() *flint.Panel
}

func (a demoAttachmentAccess) registration() flint.Registration {
	file := fields.File("file", "Attachment file", resource.Upload{
		Disk: seeders.DemoMessageMediaDisk, Directory: attachmentDirectory, MaxBytes: 8 << 20, FilenameField: attachmentLabelField,
		MediaTypes: []string{"application/pdf", "text/plain", demoImageJPEG, demoImagePNG, demoImageWebP, demoVideoMP4, demoVideoWebM},
	}, fields.Column("file_key"), fields.Required(), fields.Labels(map[string]string{"ru": "Файл вложения"}))
	file.Update = false // An attachment is replaced by detaching it and adding another.
	definition := flint.Resource[models.DemoMessageAttachment]{
		Key: demoAttachmentKey, Title: "Post attachments",
		Titles:      map[string]string{"ru": "Вложения публикаций"},
		Concurrency: resource.Concurrency{RevisionColumn: starterRevisionColumn},
		Fields: []resource.Field{
			fields.Text(attachmentLabelField, "Attachment name", fields.Editable(),
				fields.Labels(map[string]string{"ru": "Название вложения"})),
			file,
		},
	}
	return flint.Model(definition, flint.ModelOptions[models.DemoMessageAttachment]{
		Scope:     demoAttachmentScope,
		Create:    createDemoMessageAttachment,
		Delete:    detachDemoMessageAttachment,
		Authorize: a.authorizeMessageAttachment,
		Filters: []crud.Option[models.DemoMessageAttachment]{crud.WithFilters(
			crud.Scope(attachmentPostKey, "Post ID", filterAttachmentPost).WithLabels(map[string]string{"ru": "ID публикации"}),
		)},
		Relations: []flint.Relation[models.DemoMessageAttachment]{
			flint.BelongsTo[models.DemoMessageAttachment](attachmentPostField, "Post", "post", demoAttachmentPosts,
				func(post models.DemoMessage) string { return post.Subject },
				func(field *resource.Field) { field.Create = true }, fields.Required(),
				fields.Labels(map[string]string{"ru": "Публикация"})),
		},
	})
}

func createDemoMessageAttachment(ctx context.Context, attachment *models.DemoMessageAttachment) error {
	if strings.TrimSpace(attachment.Label) == "" {
		attachment.Label = path.Base(attachment.FileKey)
	}
	return model.Create(ctx, attachment)
}

func detachDemoMessageAttachment(ctx context.Context, attachment *models.DemoMessageAttachment) error {
	if attachmentInlineMIME(attachment.FileKey) == "" {
		return model.Delete(ctx, attachment)
	}
	// The Resource delete already holds the attachment lock. Only detach locks
	// the parent as well; the editor reads attachment options without row locks.
	post, err := activeDemoPosts(model.Query[models.DemoMessage]()).LockForUpdate().Find(ctx, attachment.PostID)
	if err != nil {
		if db.IsNotFound(err) {
			return resource.ErrNotFound
		}
		return err
	}
	var body struct {
		Content []struct {
			Type  string `json:"type"`
			Attrs struct {
				ID string `json:"id"`
			} `json:"attrs"`
		} `json:"content"`
	}
	if err := json.Unmarshal([]byte(post.Body), &body); err != nil {
		return err
	}
	for _, block := range body.Content {
		if (block.Type == "flintImage" || block.Type == "flintVideo") && block.Attrs.ID == demoAttachmentImageID(attachment.ID) {
			message := "Remove this image from the post text before detaching it."
			if block.Type == "flintVideo" {
				message = "Remove this video from the post text before detaching it."
			}
			return &resource.ValidationError{Fields: map[string]string{"file": message}}
		}
	}
	if post.Revision == math.MaxInt64 {
		return errors.New("post revision exhausted")
	}
	if err := model.Delete(ctx, attachment); err != nil {
		return err
	}
	// Invalidate an open editor's prior image set. This does not change its body,
	// and the Resource delete transaction commits both changes together.
	return model.Update(ctx, &post, db.Values{"revision": post.Revision + 1})
}

func filterAttachmentPost(
	query *model.Builder[models.DemoMessageAttachment], id int64,
) *model.Builder[models.DemoMessageAttachment] {
	return query.WhereEq("post_id", id)
}

func demoAttachmentScope(
	_ context.Context, query *model.Builder[models.DemoMessageAttachment],
) *model.Builder[models.DemoMessageAttachment] {
	return query.WhereHas(attachmentPostField, activeDemoPosts)
}

func activeDemoPosts(query *model.Builder[models.DemoMessage]) *model.Builder[models.DemoMessage] {
	return query.WhereNull("deleted_at")
}

func demoAttachmentPosts(_ context.Context, query *model.Builder[models.DemoMessage]) *model.Builder[models.DemoMessage] {
	return activeDemoPosts(query)
}

func activeDemoAttachmentPost(ctx context.Context, rawID string) (bool, error) {
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err == nil && id > 0 {
		return activeDemoPosts(model.Query[models.DemoMessage]()).WhereEq("id", id).Exists(db.Writer(ctx))
	}
	return false, nil
}

func (a demoAttachmentAccess) authorizeMessageAttachment(
	ctx context.Context, operation resource.Operation, _ *models.DemoMessageAttachment,
) error {
	if err := a.checkDemoResource(ctx, demoMessageKey, resource.List); err != nil {
		return err
	}
	switch operation {
	case resource.List:
		return nil
	case resource.Create, resource.Update, resource.Delete:
		return a.checkDemoResource(ctx, demoMessageKey, resource.Update)
	default:
		return resource.ErrForbidden
	}
}

func (a demoAttachmentAccess) checkDemoResource(ctx context.Context, key string, operation resource.Operation) error {
	if panel := a.panel(); panel != nil {
		return panel.CheckAccess(ctx, flint.ResourcePermission(key, operation))
	}
	return resource.ErrForbidden
}

func (a demoAttachmentAccess) links() flint.Module {
	return flint.Module{
		ID: "starter.message-attachment-links", Requires: []string{"flint.crud"}, Share: a.shareAttachmentLinks,
		Routes: []flint.Route{{Method: http.MethodGet, Path: attachmentPreviewPath, Handler: a.previewMessageAttachment}},
	}
}

func (a demoAttachmentAccess) shareAttachmentLinks(r *web.Request, state *flint.PanelState) error {
	if r.Method != http.MethodGet {
		return nil
	}
	id := positiveAttachmentPost(r.PathValue("id"))
	switch r.URL.Path {
	case flint.PanelURL(r, "/"+demoMessageKey+"/"+id+"/edit"):
		if id != "" && a.canViewMessageAttachment(r) {
			if a.canCreateMessageAttachment(r) {
				createURL := flint.PanelMutationURL(r, "/"+demoAttachmentKey)
				if createURL != "" {
					state.Props["richTextUploads"] = map[string]any{"body": map[string]any{
						"createUrl":     createURL,
						"choicesUrl":    flint.PanelURL(r, "/"+demoMessageKey+"/"+id+"/richtext-images/body"),
						"values":        map[string]string{attachmentPostField: id},
						"fileField":     "file",
						"filenameField": attachmentLabelField,
						"idPrefix":      "attachment-",
						"imageTypes":    []string{demoImageJPEG, demoImagePNG, demoImageWebP},
						"videoTypes":    []string{demoVideoMP4, demoVideoWebM},
					}}
				}
			}
			state.Props["formLinks"] = []flint.NavigationItem{{
				Title: "Attachments", Titles: map[string]string{"ru": "Вложения"},
				URL: flint.PanelURL(r, "/"+demoAttachmentKey) + "?" + url.Values{"filter." + attachmentPostKey: {id}}.Encode(),
			}}
		}
	case flint.PanelURL(r, "/"+demoAttachmentKey):
		return a.shareAttachmentCreateLink(r, state)
	case flint.PanelURL(r, "/"+demoAttachmentKey+"/create"):
		if id := positiveAttachmentPost(r.URL.Query().Get("post")); id != "" && a.canCreateMessageAttachment(r) {
			active, err := activeDemoAttachmentPost(r.Context(), id)
			if active && err == nil {
				state.Props["record"] = resource.Record{Values: map[string]any{attachmentPostField: id}}
			}
			return err
		}
	case flint.PanelURL(r, "/"+demoAttachmentKey+"/"+id+"/edit"):
		if id != "" {
			return a.shareAttachmentEditLinks(r, state)
		}
	}
	return nil
}

func (a demoAttachmentAccess) canViewMessageAttachment(r *web.Request) bool {
	return a.checkDemoResource(r.Context(), demoAttachmentKey, resource.List) == nil &&
		a.authorizeMessageAttachment(r.Context(), resource.List, nil) == nil
}

func (a demoAttachmentAccess) canCreateMessageAttachment(r *web.Request) bool {
	return flint.PanelMutationURL(r, "/"+demoAttachmentKey+"/create") != "" &&
		a.checkDemoResource(r.Context(), demoAttachmentKey, resource.Create) == nil &&
		a.authorizeMessageAttachment(r.Context(), resource.Create, nil) == nil
}

func (a demoAttachmentAccess) shareAttachmentCreateLink(r *web.Request, state *flint.PanelState) error {
	if id := positiveAttachmentPost(r.URL.Query().Get("filter." + attachmentPostKey)); id != "" && a.canCreateMessageAttachment(r) {
		active, err := activeDemoAttachmentPost(r.Context(), id)
		if !active || err != nil {
			return err
		}
		state.Props["titleAction"] = struct {
			URL    string            `json:"url"`
			Label  string            `json:"label"`
			Labels map[string]string `json:"labels"`
		}{
			flint.PanelURL(r, "/"+demoAttachmentKey+"/create") + "?" + url.Values{"post": {id}}.Encode(),
			"Attach a file",
			map[string]string{"ru": "Прикрепить файл"},
		}
	}
	return nil
}

func positiveAttachmentPost(raw string) string {
	if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 && strconv.FormatInt(id, 10) == raw {
		return raw
	}
	return ""
}

type attachmentFormLink struct {
	flint.NavigationItem
	NewTab bool `json:"newTab,omitempty"`
}

func (a demoAttachmentAccess) shareAttachmentEditLinks(r *web.Request, state *flint.PanelState) error {
	if !a.canViewMessageAttachment(r) {
		return nil
	}
	row, found, err := readDemoAttachment(r)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	links := []attachmentFormLink{{NavigationItem: flint.NavigationItem{
		Title: "Back to post", Titles: map[string]string{"ru": "К публикации"},
		URL: flint.PanelURL(r, "/"+demoMessageKey+"/"+strconv.FormatInt(row.PostID, 10)+"/edit"),
	}}}
	if attachmentImageMIME(row.FileKey) != "" {
		links = append(links, attachmentFormLink{NavigationItem: flint.NavigationItem{
			Title: "Preview image", Titles: map[string]string{"ru": "Посмотреть изображение"},
			URL: flint.PanelURL(r, "/"+demoAttachmentKey+"/"+strconv.FormatInt(row.ID, 10)+"/preview"),
		}, NewTab: true})
	}
	state.Props["formLinks"] = links
	return nil
}

// readDemoAttachment uses the same active-parent scope as the Resource.
// The writer prevents a lagging replica from serving a detached record.
func readDemoAttachment(r *web.Request) (models.DemoMessageAttachment, bool, error) {
	id := positiveAttachmentPost(r.PathValue("id"))
	if id == "" {
		return models.DemoMessageAttachment{}, false, nil
	}
	ctx := db.Writer(r.Context())
	row, err := demoAttachmentScope(ctx, model.Query[models.DemoMessageAttachment]()).Find(ctx, id)
	if db.IsNotFound(err) {
		return row, false, nil // No record is a normal outcome for a stale form link.
	}
	return row, err == nil, err
}

func attachmentImageMIME(key string) string {
	if !fs.ValidPath(key) || strings.Contains(key, "\\") || path.Dir(key) != attachmentDirectory {
		return ""
	}
	switch path.Ext(key) {
	case ".png":
		return demoImagePNG
	case ".jpg", ".jpeg":
		return demoImageJPEG
	case ".webp":
		return demoImageWebP
	default:
		return ""
	}
}

func attachmentInlineMIME(key string) string {
	if image := attachmentImageMIME(key); image != "" {
		return image
	}
	if !fs.ValidPath(key) || strings.Contains(key, "\\") || path.Dir(key) != attachmentDirectory {
		return ""
	}
	switch path.Ext(key) {
	case ".mp4":
		return demoVideoMP4
	case ".webm":
		return demoVideoWebM
	default:
		return ""
	}
}

func (a demoAttachmentAccess) previewMessageAttachment(r *web.Request) *web.Response {
	if !a.canViewMessageAttachment(r) {
		return web.Abort(http.StatusForbidden)
	}
	row, found, err := readDemoAttachment(r)
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}
	mediaType := attachmentImageMIME(row.FileKey)
	if mediaType == "" {
		return web.Abort(http.StatusNotFound)
	}
	return web.DiskFile(storage.From(r).Disk(seeders.DemoMessageMediaDisk), row.FileKey).
		WithHeader("Content-Type", mediaType).WithHeader("Content-Disposition", "inline").
		WithHeader("X-Content-Type-Options", "nosniff").WithHeader("Cache-Control", "private, no-store")
}
