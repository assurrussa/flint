package laravelmodel

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/resource"
)

// CloneGridPresentation snapshots the host's grid options for deferred registration and descriptors.
func CloneGridPresentation(src *resource.GridPresentation) *resource.GridPresentation {
	if src == nil {
		return nil
	}
	grid := *src
	grid.SummaryFields = slices.Clone(src.SummaryFields)
	if links := src.FilterLinks; links != nil {
		labels := maps.Clone(links.Labels)
		for value, translations := range labels {
			labels[value] = maps.Clone(translations)
		}
		grid.FilterLinks = &resource.GridFilterLinks{Key: links.Key, Values: slices.Clone(links.Values), Labels: labels}
	}
	if empty := src.EmptyState; empty != nil {
		grid.EmptyState = &resource.GridEmptyState{Text: empty.Text, Translations: maps.Clone(empty.Translations)}
	}
	grid.Layout.Columns = slices.Clone(src.Layout.Columns)
	grid.Views = slices.Clone(src.Views)
	for i := range grid.Views {
		view := &grid.Views[i]
		view.Names = maps.Clone(view.Names)
		view.Filters = maps.Clone(view.Filters)
		if view.Layout != nil {
			layout := *view.Layout
			layout.Columns = slices.Clone(layout.Columns)
			view.Layout = &layout
		}
	}
	return &grid
}

func validateGridPresentation(grid *resource.GridPresentation, fields []resource.Field) error {
	if grid == nil {
		return nil
	}
	if grid.EmptyState != nil && strings.TrimSpace(grid.EmptyState.Text) == "" {
		return errors.New("grid empty state requires text")
	}
	available := make(map[string]resource.Field)
	for _, f := range fields {
		if f.Read && !f.HideOnIndex {
			available[f.Key] = f
		}
	}
	summary := make(map[string]bool)
	for _, key := range grid.SummaryFields {
		if _, ok := available[key]; !ok || summary[key] {
			return fmt.Errorf("invalid grid summary field %q", key)
		}
		summary[key] = true
	}
	if err := checkGridLayout(grid.Layout, available); err != nil {
		return err
	}
	if err := checkGridFilterLinks(grid.FilterLinks, available); err != nil {
		return err
	}
	ids := make(map[string]bool)
	for _, view := range grid.Views {
		if strings.TrimSpace(view.ID) == "" || view.ID == "~" || len(view.ID) > 128 || ids[view.ID] ||
			strings.TrimSpace(view.Name) == "" ||
			strings.HasPrefix(view.ID, "user:") {
			return fmt.Errorf("invalid grid view %q", view.ID)
		}
		ids[view.ID] = true
		if view.Sort != "" && !available[strings.TrimPrefix(view.Sort, "-")].Sortable {
			return fmt.Errorf("invalid sort in grid view %q", view.ID)
		}
		if view.Layout != nil {
			if err := checkGridLayout(*view.Layout, available); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkGridFilterLinks(links *resource.GridFilterLinks, available map[string]resource.Field) error {
	if links == nil {
		return nil
	}
	field, ok := available[links.Key]
	if !ok || !field.Filter || (field.Kind != resource.Text && field.Kind != resource.Boolean) || len(links.Values) == 0 {
		return fmt.Errorf("grid filter links for %q require a visible filterable text or boolean column with badges", links.Key)
	}
	seen := make(map[string]bool, len(links.Values))
	for _, value := range links.Values {
		if _, ok := field.Badges[value]; value == "" || !ok || seen[value] {
			return fmt.Errorf("unknown or repeated grid filter value %q for %q", value, links.Key)
		}
		seen[value] = true
	}
	for value, translations := range links.Labels {
		if !seen[value] || len(translations) == 0 {
			return fmt.Errorf("invalid grid filter link labels for %q on %q", value, links.Key)
		}
		for language, label := range translations {
			if strings.TrimSpace(language) == "" || strings.TrimSpace(label) == "" {
				return fmt.Errorf("empty grid filter link language or label for %q on %q", value, links.Key)
			}
		}
	}
	return nil
}

func checkGridLayout(layout resource.GridLayout, fields map[string]resource.Field) error {
	if !slices.Contains([]string{"", "standard", "compact", "spacious"}, layout.Density) {
		return fmt.Errorf("invalid grid density %q", layout.Density)
	}
	seen := make(map[string]bool)
	hidden := 0
	for _, c := range layout.Columns {
		_, available := fields[c.Key]
		if !available || seen[c.Key] || (c.Width != 0 && (c.Width < 64 || c.Width > 960)) ||
			(c.Pin != "" && c.Pin != "left" && c.Pin != "right") {
			return fmt.Errorf("invalid grid column %q", c.Key)
		}
		seen[c.Key] = true
		if c.Hidden {
			hidden++
		}
	}
	if hidden > 0 && hidden == len(fields) {
		return errors.New("grid requires a visible column")
	}
	return nil
}

func validateGridQueries(d resource.Descriptor, paging datagrid.Pagination) error {
	if d.Presentation == nil || d.Presentation.Grid == nil {
		return nil
	}
	for _, view := range d.Presentation.Grid.Views {
		if _, _, err := paging.Resolve(1, view.PageSize, ""); err != nil {
			return fmt.Errorf("invalid page size in grid view %q: %w", view.ID, err)
		}
		for key := range view.Filters {
			if !slices.ContainsFunc(d.Filters, func(filter resource.Filter) bool { return filter.Key == key }) {
				return fmt.Errorf("grid view %q refers to unknown filter %q", view.ID, key)
			}
		}
	}
	return nil
}
