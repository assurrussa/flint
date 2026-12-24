package flint

import (
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/form"
	"github.com/assurrussa/flint/internal/listquery"
)

const searchFilter = "search"

// ReadQuery fills Query from the standard list controls. Pass a panel-relative
// list URL containing only fixed parameters the host wants to carry forward.
// Set Query.Strategy first for simple or cursor pagination. The host still
// chooses how to scope, filter and order its data. A custom handler may set
// Query directly instead of calling this helper.
func (g *Grid) ReadQuery(r *web.Request, listURL string) error {
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return listquery.ErrInvalid
	}
	q, err := listquery.Parse(params)
	if err != nil {
		return err
	}
	paging, err := (datagrid.Pagination{Strategy: g.Query.Strategy, Sizes: g.PageSizes}).Normalize()
	if err != nil {
		return err
	}
	q.Page, q.PageSize, err = paging.Resolve(q.Page, q.PageSize, q.Cursor)
	if err != nil {
		return err
	}
	q.Strategy = paging.Strategy
	q.Search = strings.TrimSpace(q.Filters[searchFilter])
	delete(q.Filters, searchFilter)
	if err := g.checkControls(q); err != nil {
		return err
	}
	q.PageURL, err = listAddress(listURL, q, params.Has("perPage"))
	if err == nil {
		g.Query = q
	}
	return err
}

// Rebuild the selection from a host-supplied base, never the full browser URL.
func listAddress(base string, q datagrid.Query, includeSize bool) (*url.URL, error) {
	u, err := url.ParseRequestURI(base)
	if err != nil || !viewPath(base) {
		return nil, listquery.ErrInvalid
	}
	params, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, listquery.ErrInvalid
	}
	for key := range params {
		if key == "page" || key == "cursor" || key == "sort" || key == "perPage" || strings.HasPrefix(key, "filter.") {
			params.Del(key)
		}
	}
	if q.Sort != "" {
		key := q.Sort
		if q.Desc {
			key = "-" + key
		}
		params.Set("sort", key)
	}
	if q.Search != "" {
		params.Set("filter.search", q.Search)
	}
	if includeSize && q.PageSize > 0 {
		params.Set("perPage", strconv.Itoa(q.PageSize))
	}
	for key, value := range q.Filters {
		if value != "" {
			params.Set("filter."+key, value)
		}
	}
	u.RawQuery, u.ForceQuery = params.Encode(), false
	return u, nil
}

func (g Grid) checkControls(q datagrid.Query) error {
	if q.Search != "" && !g.Searchable {
		return listquery.ErrInvalid
	}
	if q.Sort != "" && (strings.HasPrefix(q.Sort, "-") || !slices.ContainsFunc(g.Columns, func(c GridColumn) bool {
		return c.Sortable && c.Key == q.Sort
	})) {
		return listquery.ErrInvalid
	}
	if _, err := (form.Form{Fields: g.Filters}).Prepare(); err != nil {
		return err
	}
	for _, field := range g.Filters {
		if err := validateGridFilter(field, q.Filters[field.Key]); err != nil {
			return err
		}
	}
	for key := range q.Filters {
		if !slices.ContainsFunc(g.Filters, func(f form.Field) bool { return f.Key == key }) {
			return listquery.ErrInvalid
		}
	}
	return nil
}

func validateGridFilter(field form.Field, value string) error {
	if field.Key == searchFilter || field.IsReadOnly {
		return listquery.ErrInvalid
	}
	switch {
	case field.Kind == "text" && field.InputType == "":
		return nil
	case field.Kind == "text" && field.InputType == "date":
		return validateGridDateFilter(value)
	case field.Kind == "select" && field.InputType == "":
		if value != "" && !slices.ContainsFunc(field.Choices, func(c form.Choice) bool { return c.Value == value }) {
			return listquery.ErrInvalid
		}
		return nil
	case field.Kind == "checkbox" && field.InputType == "":
		if value != "" && value != "true" && value != "false" {
			return listquery.ErrInvalid
		}
		return nil
	case field.Kind == "multiselect" && field.InputType == "":
		return validateGridMultiFilter(field.Choices, value)
	default:
		return listquery.ErrInvalid
	}
}

func validateGridDateFilter(value string) error {
	if value == "" {
		return nil
	}
	if len(value) != len(time.DateOnly) {
		return listquery.ErrInvalid
	}
	if _, err := time.Parse(time.DateOnly, value); err != nil {
		return listquery.ErrInvalid
	}
	return nil
}

func validateGridMultiFilter(choices []form.Choice, value string) error {
	if value == "" {
		return nil
	}
	var allowed map[string]struct{}
	if len(choices) > 0 {
		allowed = make(map[string]struct{}, len(choices))
		for _, c := range choices {
			allowed[c.Value] = struct{}{}
		}
	}
	items, err := crud.ParseMultiValues(value, allowed)
	if err != nil || len(items) == 0 {
		return listquery.ErrInvalid
	}
	return nil
}

type gridSelection struct {
	URL      string            `json:"url"`
	Search   string            `json:"search,omitempty"`
	Sort     string            `json:"sort,omitempty"`
	Desc     bool              `json:"desc,omitempty"`
	Filters  map[string]string `json:"filters,omitempty"`
	PageSize int               `json:"pageSize,omitempty"`
}

func (g Grid) selection(r *web.Request) (gridSelection, error) {
	q := g.Query
	if err := g.checkControls(q); err != nil {
		return gridSelection{}, err
	}
	sortable := slices.ContainsFunc(g.Columns, func(c GridColumn) bool { return c.Sortable })
	if !g.Searchable && !sortable && len(g.Filters) == 0 && len(g.PageSizes) == 0 {
		return gridSelection{}, nil
	}
	if len(g.PageSizes) > 0 {
		paging, err := (datagrid.Pagination{Sizes: g.PageSizes, DefaultSize: q.PageSize}).Normalize()
		if err != nil {
			return gridSelection{}, err
		}
		q.PageSize = paging.DefaultSize
	}
	base := r.URL.EscapedPath()
	includeSize := len(g.PageSizes) > 0 && q.PageSize != g.PageSizes[0]
	if q.PageURL != nil {
		if !viewPath(q.PageURL.String()) {
			return gridSelection{}, listquery.ErrInvalid
		}
		base = PanelURL(r, q.PageURL.String())
		includeSize = includeSize || q.PageURL.Query().Has("perPage")
	}
	u, err := listAddress(base, q, includeSize)
	if err != nil {
		return gridSelection{}, err
	}
	return gridSelection{
		URL: u.String(), Search: q.Search, Sort: q.Sort, Desc: q.Desc, Filters: q.Filters, PageSize: q.PageSize,
	}, nil
}

func (g *Grid) prepareNavigation(r *web.Request) error {
	nav := &g.Navigation
	if g.Previous == "" {
		g.Previous = nav.PreviousURL
	}
	if g.Next == "" {
		g.Next = nav.NextURL
	}
	nav.Links = slices.Clone(nav.Links)
	links := make([]*string, 0, 3+len(nav.Links))
	links = append(links, &g.Previous, &g.Next, &nav.ResetURL)
	for i := range nav.Links {
		links = append(links, &nav.Links[i].URL)
	}
	for _, link := range links {
		if *link != "" {
			if !viewPath(*link) {
				return errors.New("flint: invalid grid pagination path")
			}
			*link = PanelURL(r, *link)
		}
	}
	if nav.ResetURL != "" {
		u, _ := url.ParseRequestURI(nav.ResetURL)
		if len(g.Rows) > 0 || u.EscapedPath() != r.URL.EscapedPath() || u.Query().Encode() == r.URL.Query().Encode() {
			nav.ResetURL = ""
		}
	}
	return nil
}
