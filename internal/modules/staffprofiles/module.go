package staffprofiles

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	audit "github.com/assurrussa/laravel-go-audit"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/panelweb"
)

const (
	defaultPageSize = 25
	maxPageSize     = 100
)

// HostHooks connects the isolated staffprofiles module to optional panel services
// resolved during panel startup (audit journal and optional admin directory link).
type HostHooks struct {
	Journal           func() *audit.Journal
	AdminDirectoryURL func(r *web.Request) string
	BindCompile       func(module *panelweb.Module, validate func() error)
}

type handler struct {
	opts      Options
	id        string
	path      string
	title     string
	titles    map[string]string
	pageSize  int
	fields    []Field
	fieldByID map[string]Field
	hooks     HostHooks
}

// New constructs a panel module serving delegated staff profile viewing and editing.
func New(opts Options, hooks HostHooks) panelweb.Module {
	id := cmp.Or(strings.TrimSpace(opts.ID), DefaultID)
	path := cmp.Or(strings.TrimSpace(opts.Path), DefaultPath)
	title := cmp.Or(strings.TrimSpace(opts.Title), "Staff")
	titles := maps.Clone(opts.Titles)
	if titles == nil && title == "Staff" {
		titles = map[string]string{"ru": "Сотрудники"}
	}
	pageSize := opts.PageSize
	if pageSize <= 0 {
		pageSize = defaultPageSize
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}

	fields := slices.Clone(opts.Fields)
	fieldByID := make(map[string]Field, len(fields))
	for i := range fields {
		fields[i].Labels = maps.Clone(fields[i].Labels)
		fieldByID[fields[i].Key] = fields[i]
	}

	h := &handler{
		opts:      opts,
		id:        id,
		path:      path,
		title:     title,
		titles:    titles,
		pageSize:  pageSize,
		fields:    fields,
		fieldByID: fieldByID,
		hooks:     hooks,
	}

	module := panelweb.Module{
		ID:    id,
		Pages: []string{Page},
		Navigation: []panelweb.Navigation{{
			ID:        id,
			Title:     title,
			Titles:    titles,
			Path:      path,
			Parent:    cmp.Or(opts.Parent, panelweb.HomeDestination),
			Order:     cmp.Or(opts.Order, 780),
			Hidden:    opts.Hidden,
			Authorize: h.authorizeEntry,
		}},
		Routes: []panelweb.Route{
			{
				Method:       http.MethodGet,
				ReadOnlyView: true,
				Path:         path,
				Page:         Page,
				Destination:  id,
				Authorize:    h.authorizeEntry,
				Handler:      h.index,
			},
			{
				Method:       http.MethodGet,
				ReadOnlyView: true,
				Path:         path + "/{id}",
				Destination:  id,
				Authorize:    h.authorizeEntry,
				Handler:      h.load,
			},
			{
				Method:      http.MethodPatch,
				Path:        path + "/{id}",
				Destination: id,
				Authorize:   h.authorizeEntry,
				Handler:     h.save,
			},
		},
	}

	if hooks.BindCompile != nil {
		hooks.BindCompile(&module, h.validateConfig)
	} else {
		panelweb.SetCompileHooks(&module, func(any) error { return h.validateConfig() }, nil)
	}
	return module
}

func (h *handler) validateConfig() error {
	if !strings.HasPrefix(h.path, "/") || len(h.path) < 2 || strings.HasSuffix(h.path, "/") {
		return fmt.Errorf("flint: staff profiles path %q must be a clean panel-relative path", h.path)
	}
	if h.opts.List == nil || h.opts.Authorize == nil || h.opts.Load == nil || h.opts.Save == nil {
		return errors.New("flint: StaffProfiles requires List, Authorize, Load, and Save callbacks")
	}
	if len(h.fields) == 0 {
		return errors.New("flint: StaffProfiles requires at least one declared field")
	}
	seen := make(map[string]bool, len(h.fields))
	for _, f := range h.fields {
		if IsReservedField(f.Key) {
			return fmt.Errorf("flint: staff profile field %q is reserved and cannot be delegated", f.Key)
		}
		if !validFieldKey(f.Key) || strings.TrimSpace(f.Label) == "" {
			return fmt.Errorf("flint: staff profile field %q requires a valid snake_case key and label", f.Key)
		}
		if seen[f.Key] {
			return fmt.Errorf("flint: duplicate staff profile field %q", f.Key)
		}
		seen[f.Key] = true
	}
	return nil
}
