package crud

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const detailPath = "/detail-values"

// Bind a list snapshot to its viewer without putting account identifiers in
// links. This is a consistency check only. FocusedRecord enforces access.
func detailVersion(actor panel.Principal, key string, record resource.Record) string {
	sum := sha256.Sum256([]byte(panel.PreferenceKey(actor) + "\x00" + key + "\x00" + record.ID + "\x00" + record.Revision))
	return hex.EncodeToString(sum[:])
}

func trashFilterOnly(filters map[string]string) bool {
	raw := strings.ToLower(strings.TrimSpace(filters["deleted"]))
	switch raw {
	case "", string(resource.TrashedWithout), string(resource.TrashedWith):
		return false
	case string(resource.TrashedOnly):
		return true
	default:
		deleted, _ := strconv.ParseBool(raw)
		return deleted
	}
}

// The focused-record lookup excludes trash, so trashed rows use the eager projection.
func lazyDetailEnabled(def resource.Descriptor, filters map[string]string) bool {
	if def.Presentation == nil || !def.Presentation.LazyDetail {
		return false
	}
	return !def.SoftDelete || !trashFilterOnly(filters)
}

// Keep the normal Go record intact. Only the HTTP list omits detail values.
func (h resourceHandler) deferDetail(
	r *web.Request, row *panelweb.ResourceListRow, definition resource.Descriptor, record resource.Record,
) {
	actor, _ := panel.PrincipalFrom(r)
	row.Values = maps.Clone(row.Values)
	row.FieldLinks = maps.Clone(row.FieldLinks)
	row.FieldTooltips = maps.Clone(row.FieldTooltips)
	row.DetailURL = h.recordURL(r, row.ID) + detailPath + "?v=" + detailVersion(actor, definition.Key, record)
	for _, f := range definition.Fields {
		if index, detail := laravelmodel.BrowserVisibility(definition.Fields, &f); !index && detail {
			delete(row.Values, f.Key)
			delete(row.FieldLinks, f.Key)
			delete(row.FieldTooltips, f.Key)
			delete(row.FileInfo, f.Key)
		}
	}
}

func (h resourceHandler) detailValues(r *web.Request) *web.Response {
	actor, ok := panel.PrincipalFrom(r)
	if !ok || !actor.Valid() {
		return web.Abort(http.StatusForbidden)
	}
	record, err := h.resource.FocusedRecord(db.Writer(r), r.PathValue("id"))
	if err != nil {
		return h.resourceError(r, err)
	}
	def, err := h.descriptorFor(db.Writer(r), record.ID, resource.List)
	if err != nil {
		return h.resourceError(r, err)
	}
	if r.URL.Query().Get("v") != detailVersion(actor, def.Key, record) {
		return web.Abort(http.StatusConflict).WithHeader("Cache-Control", "private, no-store")
	}
	files := h.fileLinks(r, &record, true)
	values := make(map[string]any)
	var richTextDocs map[string]string
	for _, f := range def.Fields {
		if _, detail := laravelmodel.BrowserVisibility(def.Fields, &f); !detail {
			delete(files, f.Key)
			delete(record.FieldLinks, f.Key)
			delete(record.FieldTooltips, f.Key)
			continue
		}
		if value, exists := record.Values[f.Key]; exists {
			values[f.Key] = value
		}
		if doc, exists := record.RichTextDocs[f.Key]; exists {
			if richTextDocs == nil {
				richTextDocs = make(map[string]string)
			}
			richTextDocs[f.Key] = doc
		}
	}
	detail := panelweb.ResourceListRow{
		ID: record.ID, Values: values, FileInfo: files, FieldLinks: record.FieldLinks,
		FieldTooltips: record.FieldTooltips, RichTextDocs: richTextDocs,
	}
	return web.JSON(detail).WithHeader("Cache-Control", "private, no-store")
}
