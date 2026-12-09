package bootstrap

import (
	"context"
	"io/fs"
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
	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const (
	demoMessageKey        = "demo-messages"
	demoAttachmentKey     = "demo-message-attachments"
	attachmentPostKey     = "post-id"
	attachmentPostField   = "post"
	attachmentDirectory   = "demo-message-media/attachments"
	attachmentPreviewPath = "/" + demoAttachmentKey + "/{id}/preview"
)

func demoMessageAttachments() flint.Registration {
	file := fields.File("file", "Attachment file", resource.Upload{
		Disk: seeders.DemoMessageMediaDisk, Directory: attachmentDirectory, MaxBytes: 8 << 20,
		MediaTypes: []string{"application/pdf", "text/plain", demoImageJPEG, demoImagePNG, demoImageWebP},
	}, fields.Column("file_key"), fields.Required(), fields.Labels(map[string]string{"ru": "Файл вложения"}))
	file.Update = false // An attachment is replaced by detaching it and adding another.
	definition := flint.Resource[models.DemoMessageAttachment]{
		Key: demoAttachmentKey, Title: "Post attachments",
		Titles:      map[string]string{"ru": "Вложения публикаций"},
		Concurrency: resource.Concurrency{RevisionColumn: starterRevisionColumn},
		Fields: []resource.Field{
			fields.Text("label", "Attachment name", fields.Editable(), fields.Required(),
				fields.Labels(map[string]string{"ru": "Название вложения"})),
			file,
		},
	}
	return flint.Model(definition, flint.ModelOptions[models.DemoMessageAttachment]{
		Scope:     demoCatalogScope[models.DemoMessageAttachment],
		Authorize: authorizeMessageAttachment,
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

func filterAttachmentPost(
	query *model.Builder[models.DemoMessageAttachment], id int64,
) *model.Builder[models.DemoMessageAttachment] {
	return query.WhereEq("post_id", id)
}

func demoAttachmentPosts(_ context.Context, query *model.Builder[models.DemoMessage]) *model.Builder[models.DemoMessage] {
	return query.WhereGt("id", 0)
}

func authorizeMessageAttachment(ctx context.Context, operation resource.Operation, _ *models.DemoMessageAttachment) error {
	if err := checkDemoResource(ctx, demoMessageKey, resource.List); err != nil {
		return err
	}
	switch operation {
	case resource.List:
		return nil
	case resource.Create, resource.Update, resource.Delete:
		return checkDemoResource(ctx, demoMessageKey, resource.Update)
	default:
		return resource.ErrForbidden
	}
}

func checkDemoResource(ctx context.Context, key string, operation resource.Operation) error {
	if decision := accesscheck.From(ctx); decision != nil {
		return decision.Check(ctx, flint.ResourcePermission(key, operation))
	}
	return resource.ErrForbidden
}

func demoMessageAttachmentLinks() flint.Module {
	return flint.Module{
		ID: "starter.message-attachment-links", Requires: []string{"flint.crud"}, Share: shareAttachmentLinks,
		Routes: []flint.Route{{Method: http.MethodGet, Path: attachmentPreviewPath, Handler: previewMessageAttachment}},
	}
}

func shareAttachmentLinks(r *web.Request, state *flint.PanelState) error {
	if r.Method != http.MethodGet {
		return nil
	}
	switch state.Destination {
	case panelweb.ResourceIDPrefix + demoMessageKey + ".edit":
		if id := positiveAttachmentPost(r.PathValue("id")); id != "" && canViewMessageAttachment(r) {
			state.Props["formLinks"] = []flint.NavigationItem{{
				Title: "Attachments", Titles: map[string]string{"ru": "Вложения"},
				URL: flint.PanelURL(r, "/"+demoAttachmentKey) + "?" + url.Values{"filter." + attachmentPostKey: {id}}.Encode(),
			}}
		}
	case panelweb.ResourceIDPrefix + demoAttachmentKey:
		shareAttachmentCreateLink(r, state)
	case panelweb.ResourceIDPrefix + demoAttachmentKey + ".create":
		if id := positiveAttachmentPost(r.URL.Query().Get("post")); id != "" && canCreateMessageAttachment(r) {
			state.Props["record"] = resource.Record{Values: map[string]any{attachmentPostField: id}}
		}
	case panelweb.ResourceIDPrefix + demoAttachmentKey + ".edit":
		return shareAttachmentEditLinks(r, state)
	}
	return nil
}

func canViewMessageAttachment(r *web.Request) bool {
	return checkDemoResource(r.Context(), demoAttachmentKey, resource.List) == nil &&
		authorizeMessageAttachment(r.Context(), resource.List, nil) == nil
}

func canCreateMessageAttachment(r *web.Request) bool {
	return accesscheck.AllowsMutation(r.Context()) &&
		checkDemoResource(r.Context(), demoAttachmentKey, resource.Create) == nil &&
		authorizeMessageAttachment(r.Context(), resource.Create, nil) == nil
}

func shareAttachmentCreateLink(r *web.Request, state *flint.PanelState) {
	if id := positiveAttachmentPost(r.URL.Query().Get("filter." + attachmentPostKey)); id != "" && canCreateMessageAttachment(r) {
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

func shareAttachmentEditLinks(r *web.Request, state *flint.PanelState) error {
	if !canViewMessageAttachment(r) {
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

// readDemoAttachment uses the same globally scoped demo policy as the Resource.
// The writer prevents a lagging replica from serving a detached record.
func readDemoAttachment(r *web.Request) (models.DemoMessageAttachment, bool, error) {
	id := positiveAttachmentPost(r.PathValue("id"))
	if id == "" {
		return models.DemoMessageAttachment{}, false, nil
	}
	row, err := model.Find[models.DemoMessageAttachment](db.Writer(r.Context()), id)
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

func previewMessageAttachment(r *web.Request) *web.Response {
	if !canViewMessageAttachment(r) {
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
