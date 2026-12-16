package search

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	admincrud "github.com/assurrussa/flint/internal/modules/crud"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/workspace"
	"github.com/assurrussa/flint/resource"
)

const (
	navigationPath   = "/navigation/records"
	ProvidersPath    = "/search/items"
	searchItemsKey   = "items"
	URLKey           = "url"
	maxSearchResults = 25
)

// RecordNavigationOptions selects resources for the command palette. A zero
// interval leaves badge refresh under host control.
type RecordNavigationOptions struct {
	Resources     []string
	BadgeInterval time.Duration
}

// Sources are the resources and providers of one registered panel.
type Sources struct {
	Resources map[string]laravelmodel.Compiled
	Providers []panelweb.SearchProvider
}

// RecordNavigation adds server-side search and direct record previews. Only
// explicitly selected resources participate. Role preview keeps page search.
func RecordNavigation(options RecordNavigationOptions, resolve func(*web.Request) Sources) panelweb.Module {
	keys := slices.Clone(options.Resources)
	module := panelweb.Module{
		ID: "flint.record-navigation", Requires: []string{"flint.search", "flint.crud"},
		Validate: func() error {
			if options.BadgeInterval != 0 && (options.BadgeInterval < 5*time.Second || options.BadgeInterval > 24*time.Hour) {
				return errors.New("flint: badge interval must be between five seconds and one day")
			}
			for i, key := range keys {
				if strings.TrimSpace(key) == "" || slices.Contains(keys[:i], key) {
					return errors.New("flint: record navigation requires distinct resource keys")
				}
			}
			return nil
		},
		Share: func(r *web.Request, state *panelweb.PanelState) error {
			state.Props["recordNavigation"] = map[string]any{
				URLKey:      panelweb.URL(panelweb.BasePath(r), navigationPath),
				"resources": keys, "badgeSeconds": int(options.BadgeInterval / time.Second),
			}
			return nil
		},
		Routes: []panelweb.Route{
			{Method: http.MethodGet, Path: navigationPath, Handler: func(r *web.Request) *web.Response {
				return navigationMatches(r, keys, resolve(r))
			}},
		},
	}
	// Keep the index's page registration, active navigation and admission
	// policy. An optional resource can be absent in a smaller installation.
	panelweb.SetRouteExtension(&module, func(sources []panelweb.RouteSource) ([]panelweb.DerivedRoute, error) {
		var routes []panelweb.DerivedRoute
		for _, source := range sources {
			key, ok := strings.CutPrefix(source.Destination, panelweb.ResourceIDPrefix)
			if !ok || !slices.Contains(keys, key) || source.Method != http.MethodGet || source.Path != "/"+key {
				continue
			}
			path := navigationPath + "/" + key + "/{id}"
			routes = append(routes, source.DeriveDocument(path, func(r *web.Request) *web.Response {
				return admincrud.OpenRecord(r, resolve(r).Resources, key, r.PathValue("id"))
			}))
		}
		return routes, nil
	})
	return module
}

type navigationResult struct {
	ID     string            `json:"id"`
	Title  string            `json:"title"`
	Titles map[string]string `json:"titles,omitempty"`
	URL    string            `json:"url"`
	Group  string            `json:"group"`
	Groups map[string]string `json:"groups,omitempty"`
}

func recentRecords(r *web.Request) ([]workspace.RecordRef, error) {
	if !workspace.Enabled(r) {
		return nil, nil
	}
	entry, err := workspace.Read(r, workspace.NavigationKey)
	if err != nil || len(entry.Value) == 0 {
		return nil, err
	}
	var prefs workspace.Navigation
	if err = json.Unmarshal(entry.Value, &prefs); err != nil {
		return nil, err
	}
	return prefs.Recent, nil
}

func navigationMatches(r *web.Request, keys []string, sources Sources) *web.Response {
	term := strings.TrimSpace(r.URL.Query().Get("q"))
	if !utf8.ValidString(term) || len(term) > 256 {
		return web.Abort(http.StatusBadRequest)
	}
	var recent []workspace.RecordRef
	if term == "" {
		var err error
		recent, err = recentRecords(r)
		if err != nil {
			return web.Abort(http.StatusInternalServerError)
		}
	}
	matched, err := collectResourceMatches(r, keys, term, recent, sources.Resources)
	if err != nil {
		return web.Abort(http.StatusInternalServerError)
	}
	if term != "" && len(matched) < maxSearchResults {
		extra, err := querySearchProviders(r, term, sources.Providers, maxSearchResults-len(matched))
		if err != nil {
			return web.Abort(http.StatusInternalServerError)
		}
		matched = append(matched, extra...)
	}
	return web.JSON(map[string]any{searchItemsKey: matched}).WithHeader("Cache-Control", "private, no-store")
}

func collectResourceMatches(
	r *web.Request, keys []string, term string, recent []workspace.RecordRef,
	resources map[string]laravelmodel.Compiled,
) ([]navigationResult, error) {
	recentByKey := make(map[string][]string)
	for _, item := range recent {
		recentByKey[item.Resource] = append(recentByKey[item.Resource], item.ID)
	}
	records := make(map[workspace.RecordRef]navigationResult)
	matched := []navigationResult{}
	for _, key := range keys {
		source := resources[key]
		if source == nil {
			continue
		}
		ids := recentByKey[key]
		if term == "" && len(ids) == 0 {
			continue
		}
		rows, err := laravelmodel.NavigationRecords(r, source, term, ids)
		if errors.Is(err, resource.ErrForbidden) || errors.Is(err, resource.ErrInvalidQuery) {
			continue
		}
		if err != nil {
			return nil, err
		}
		definition := source.Definition()
		for _, row := range rows {
			item := navigationLink(r, definition, row)
			if term == "" {
				records[workspace.RecordRef{Resource: key, ID: row.ID}] = item
			} else {
				matched = append(matched, item)
			}
		}
		if len(matched) >= maxSearchResults {
			matched = matched[:maxSearchResults]
			break
		}
	}
	for _, ref := range recent {
		if item, ok := records[ref]; ok {
			matched = append(matched, item)
		}
	}
	return matched, nil
}

func ServeProviders(r *web.Request, providers []panelweb.SearchProvider) *web.Response {
	term := strings.TrimSpace(r.URL.Query().Get("q"))
	if !utf8.ValidString(term) || len(term) > 256 {
		return web.Abort(http.StatusBadRequest)
	}
	matched, err := querySearchProviders(r, term, providers, maxSearchResults)
	if err != nil {
		return web.Abort(http.StatusInternalServerError)
	}
	return web.JSON(map[string]any{searchItemsKey: matched}).WithHeader("Cache-Control", "private, no-store")
}

func querySearchProviders(
	r *web.Request, term string, providers []panelweb.SearchProvider, limit int,
) ([]navigationResult, error) {
	if term == "" || len(providers) == 0 || limit <= 0 {
		return []navigationResult{}, nil
	}
	results := make([]navigationResult, 0, min(limit, 8))
	for pIdx, provider := range providers {
		items, err := provider(r, term)
		if errors.Is(err, resource.ErrForbidden) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for i, item := range items {
			if len(results) >= limit {
				return results, nil
			}
			normalized, ok := normalizeSearchItem(item, pIdx, i)
			if !ok {
				continue
			}
			results = append(results, normalized)
		}
	}
	return results, nil
}

func normalizeSearchItem(item panelweb.SearchItem, providerIndex, itemIndex int) (navigationResult, bool) {
	title := strings.TrimSpace(item.Title)
	if title == "" || !isSafeSearchURL(item.URL) {
		return navigationResult{}, false
	}
	if chars := []rune(title); len(chars) > 120 {
		title = string(chars[:120]) + "…"
	}
	id := strings.TrimSpace(item.ID)
	if id == "" {
		id = "search:" + strconv.Itoa(providerIndex) + ":" + strconv.Itoa(itemIndex)
	}
	group := strings.TrimSpace(item.Group)
	if group == "" {
		group = "Search"
	}
	return navigationResult{
		ID:     id,
		Title:  title,
		Titles: maps.Clone(item.Titles),
		URL:    item.URL,
		Group:  group,
		Groups: maps.Clone(item.Groups),
	}, true
}

func isSafeSearchURL(raw string) bool {
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return false
	}
	return !strings.ContainsAny(raw, "\\\r\n\t\x00")
}

func navigationLink(r *web.Request, def resource.Descriptor, row resource.Record) navigationResult {
	field := ""
	if def.Presentation != nil {
		field = def.Presentation.TitleField
	}
	title := ""
	for _, f := range def.Fields {
		if (field == "" || field == f.Key) && f.Read && !f.HideOnDetail && f.Kind == resource.Text && f.Upload == nil {
			title = navigationTitle(row.Values[f.Key])
			break
		}
	}
	if title == "" {
		title = "#" + row.ID
	}
	if chars := []rune(title); len(chars) > 120 {
		title = string(chars[:120]) + "…"
	}
	return navigationResult{
		ID: "record:" + def.Key + ":" + row.ID, Title: title, Group: def.Title, Groups: def.Titles,
		URL: panelweb.URL(panelweb.BasePath(r), navigationPath+"/"+url.PathEscape(def.Key)+"/"+url.PathEscape(row.ID)),
	}
}

// Match the text sent to the record viewer, including custom JSON encodings.
func navigationTitle(value any) string {
	if title, ok := value.(string); ok {
		return strings.TrimSpace(title)
	}
	data, err := json.Marshal(value)
	var title string
	if err != nil || json.Unmarshal(data, &title) != nil {
		return ""
	}
	return strings.TrimSpace(title)
}
