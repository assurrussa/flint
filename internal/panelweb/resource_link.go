package panelweb

import (
	"context"
	"slices"
	"sync"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
)

// ResourceListLink describes a list selection. Its methods return independent
// values and never retain a request or a resolved URL.
type ResourceListLink struct {
	key        string
	args       []crud.Argument
	sort       resource.Sort
	page, size int
	cursor     string
	invalid    bool
}

func ResourceLink(key string) ResourceListLink {
	return ResourceListLink{key: key, invalid: key == ""}
}

// ResourceKey identifies the target resource.
func (l ResourceListLink) ResourceKey() string { return l.key }

// IsZero reports whether a link was omitted entirely.
func (l ResourceListLink) IsZero() bool {
	return l.key == "" && !l.invalid && len(l.args) == 0 && l.sort == (resource.Sort{}) &&
		l.page == 0 && l.size == 0 && l.cursor == ""
}

// Filters adds typed conditions and restarts pagination. Repeated keys are invalid.
func (l ResourceListLink) Filters(args ...crud.Argument) ResourceListLink {
	if len(args) > 0 {
		l.args = slices.Concat(l.args, args)
		l.page, l.cursor = 0, ""
	}
	return l
}

// Sort selects a registered sort key and restarts pagination.
func (l ResourceListLink) Sort(order resource.Sort) ResourceListLink {
	l.sort = order
	l.page, l.cursor = 0, ""
	return l
}

// Page selects a one-based numbered page.
func (l ResourceListLink) Page(page int) ResourceListLink {
	l.invalid = l.invalid || page < 1 || l.cursor != ""
	l.page = page
	return l
}

// Cursor selects a position in a cursor-paginated list.
func (l ResourceListLink) Cursor(cursor string) ResourceListLink {
	l.invalid = l.invalid || cursor == "" || l.page != 0
	l.cursor = cursor
	return l
}

// PerPage chooses a configured size and restarts pagination.
func (l ResourceListLink) PerPage(size int) ResourceListLink {
	l.invalid = l.invalid || size < 1
	l.size = size
	l.page, l.cursor = 0, ""
	return l
}

type listTarget struct {
	path       string
	compiled   laravelmodel.Compiled
	definition resource.Descriptor
}

// ValidateResourceLink checks a static declaration without resolving a principal or loading rows.
func ValidateResourceLink(l ResourceListLink, compiled laravelmodel.Compiled) error {
	if compiled == nil {
		return resource.ErrNotFound
	}
	_, err := l.query(listTarget{compiled: compiled, definition: compiled.Definition()})
	return err
}

func (l ResourceListLink) query(to listTarget) (resource.Query, error) {
	if l.invalid || l.key == "" || l.key != to.definition.Key {
		return resource.Query{}, resource.ErrInvalidQuery
	}
	q := resource.Query{Sort: l.sort, Page: l.page, PageSize: l.size, Cursor: l.cursor}
	q.Filters = make(map[string]string, len(l.args))
	for _, arg := range l.args {
		key, raw, err := arg.Encode()
		if err != nil {
			return resource.Query{}, err
		}
		if _, duplicate := q.Filters[key]; duplicate || !matchesLinkFilter(to.definition, key, arg.Kind()) {
			return resource.Query{}, resource.ErrInvalidQuery
		}
		q.Filters[key] = raw
	}
	return q, to.compiled.ValidateListQuery(q)
}

func matchesLinkFilter(definition resource.Descriptor, key, kind string) bool {
	for _, filter := range definition.Filters {
		if filter.Key != key {
			continue
		}
		switch filter.Kind {
		case resource.Toggle:
			return kind == resource.Boolean
		case resource.Search, resource.Select, resource.IntRange, resource.DateRange, resource.DecimalRange, resource.NumberRange:
			return kind == resource.Text
		default:
			return kind == filter.Kind
		}
	}
	return false
}

type (
	listLinksKey struct{}
	listLinks    struct {
		principal panel.Principal
		resolve   func(string) (string, laravelmodel.Compiled, error)
		targets   sync.Map
	}
)

// WithListLinks binds the destination policy to this request. A table of
// links checks the target once, but validates every row's arguments.
func WithListLinks(ctx context.Context, resolve func(string) (string, laravelmodel.Compiled, error)) context.Context {
	principal, _ := VerifiedPrincipal(ctx)
	return context.WithValue(ctx, listLinksKey{}, &listLinks{principal: principal, resolve: resolve})
}

func (s *listLinks) target(key string) (listTarget, error) {
	load, _ := s.targets.LoadOrStore(key, sync.OnceValues(func() (listTarget, error) {
		path, compiled, err := s.resolve(key)
		if err != nil {
			return listTarget{}, err
		}
		return listTarget{path: path, compiled: compiled, definition: compiled.Definition()}, nil
	}))
	resolve, ok := load.(func() (listTarget, error))
	if !ok {
		return listTarget{}, resource.ErrNotFound
	}
	return resolve()
}

// URL resolves a panel-relative link for a verified request. Invalid or
// inaccessible selections return an error and never an unfiltered fallback.
func (l ResourceListLink) URL(ctx context.Context) (string, error) {
	if ctx == nil {
		return "", resource.ErrForbidden
	}
	links, ok := ctx.Value(listLinksKey{}).(*listLinks)
	principal, err := VerifiedPrincipal(ctx)
	if !ok || err != nil || links.principal != principal {
		return "", resource.ErrForbidden
	}
	if l.invalid || l.key == "" {
		return "", resource.ErrInvalidQuery
	}
	to, err := links.target(l.key)
	if err != nil {
		return "", err
	}
	q, err := l.query(to)
	if err != nil {
		return "", err
	}
	return ListLocation(to.path, q), nil
}
