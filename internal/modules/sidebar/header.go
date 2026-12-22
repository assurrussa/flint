package sidebar

import (
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/identifier"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

type headerItem struct {
	Tooltip string            `json:"tooltip,omitempty"`
	ID      string            `json:"id"`
	Label   string            `json:"label"`
	Labels  map[string]string `json:"labels,omitempty"`
	Icon    string            `json:"icon,omitempty"`
	Count   int               `json:"count,omitempty,omitzero"`
	URL     string            `json:"url"`
}

// ValidateHeaderLinks checks declarations after all modules have contributed
// their routes and resources. No policy or counter runs at registration time.
func ValidateHeaderLinks(items []panelweb.HeaderLink, navigation map[string]panelweb.Navigation,
	resources map[string]laravelmodel.Compiled,
) error {
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if !identifier.Module.MatchString(item.ID) || seen[item.ID] || strings.TrimSpace(item.Label) == "" {
			return fmt.Errorf("flint: invalid or duplicate header link %q", item.ID)
		}
		seen[item.ID] = true
		if item.Link.IsZero() {
			if target := navigation[item.Destination]; target.Path == "" || target.Group {
				return fmt.Errorf("flint: header link %q requires a navigation destination or resource link", item.ID)
			}
			continue
		}
		if item.Destination != "" {
			return fmt.Errorf("flint: header link %q cannot specify both Destination and Link", item.ID)
		}
		key := item.Link.ResourceKey()
		if resources[key] == nil {
			return fmt.Errorf("flint: header link %q targets unknown resource %q", item.ID, key)
		}
		if err := panelweb.ValidateResourceLink(item.Link, resources[key]); err != nil {
			return fmt.Errorf("flint: header link %q for resource %q: %w", item.ID, key, err)
		}
	}
	return nil
}

// ShareHeaderLinks publishes only display data for links available on this request.
func ShareHeaderLinks(r *web.Request, state *panelweb.PanelState, items []panelweb.HeaderLink) error {
	if len(items) == 0 {
		return nil
	}
	visible := make(map[string]string, len(state.Navigation))
	for _, entry := range state.Navigation {
		visible[entry.ID] = entry.URL
	}
	links := make([]headerItem, 0, len(items))
	for _, item := range items {
		link, err := resolveHeaderLink(r, item, visible[item.Destination])
		if accesscheck.IsPolicyDenial(err) || errors.Is(err, resource.ErrNotFound) {
			continue
		}
		if err != nil {
			return fmt.Errorf("flint: header link %q: %w", item.ID, err)
		}
		if link.URL != "" {
			links = append(links, link)
		}
	}
	// Replace previous shortcuts and counts even on an empty partial reload.
	state.Props["headerLinks"] = inertia.Always(links)
	return nil
}

func resolveHeaderLink(r *web.Request, item panelweb.HeaderLink, target string) (headerItem, error) {
	if !item.Link.IsZero() {
		url, err := item.Link.URL(r)
		if err != nil {
			return headerItem{}, err
		}
		target = url
	}
	if target == "" {
		return headerItem{}, nil
	}
	if err := panelweb.CheckAccess(r, "", item.Authorize); err != nil {
		return headerItem{}, err
	}
	link := headerItem{ID: item.ID, Tooltip: item.Tooltip, Label: item.Label, Labels: item.Labels, Icon: item.Icon, URL: target}
	if item.Count != nil {
		count, err := item.Count(r)
		if err != nil {
			return headerItem{}, err
		}
		link.Count = max(0, count)
	}
	return link, nil
}
