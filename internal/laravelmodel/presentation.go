package laravelmodel

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/assurrussa/flint/resource"
)

func compilePresentation(d *resource.Descriptor, p resource.Presentation, overflow []resource.RowAction) error {
	if p.LazyDetail && !d.Versioned {
		return errors.New("lazy detail requires a revision column")
	}
	if overflow != nil {
		placement := slices.Clone(overflow)
		for _, action := range placement {
			switch action {
			case resource.RowView, resource.RowEdit, resource.RowRestore, resource.RowDelete:
			default:
				return fmt.Errorf("unknown overflow action %q", action)
			}
		}
		d.OverflowActions = &placement
	}
	d.Presentation = ClonePresentation(&p)
	return validatePresentation(d.Presentation, d.Fields)
}

func clonePresentation(p *resource.Presentation) *resource.Presentation { return ClonePresentation(p) }

// ClonePresentation returns a deep copy of p, or nil when p is empty.
func ClonePresentation(p *resource.Presentation) *resource.Presentation {
	if p == nil || (!p.LazyDetail && p.Tooltip == "" && len(p.RowActionTooltips) == 0 &&
		p.View == "" && p.Edit == "" && p.Create == "" &&
		p.TitleField == "" && p.PreviewField == "" && len(p.Tabs) == 0 &&
		p.Grid == nil && p.ViewLayout == nil && p.CreateLayout == nil && p.EditLayout == nil &&
		len(p.Rules) == 0 && len(p.Duplicate) == 0 && len(p.Inline) == 0) {
		return nil
	}
	result := *p
	result.RowActionTooltips = maps.Clone(p.RowActionTooltips)
	result.Tabs = cloneTabs(p.Tabs)
	result.Grid = CloneGridPresentation(p.Grid)
	result.Inline = slices.Clone(p.Inline)
	result.Duplicate = slices.Clone(p.Duplicate)
	result.ViewLayout = cloneLayout(p.ViewLayout)
	result.CreateLayout = cloneLayout(p.CreateLayout)
	result.EditLayout = cloneLayout(p.EditLayout)
	result.Rules = maps.Clone(p.Rules)
	for key, rule := range result.Rules {
		result.Rules[key] = resource.FieldRules{
			VisibleWhen:  cloneWhen(rule.VisibleWhen),
			EditableWhen: cloneWhen(rule.EditableWhen),
			RequiredWhen: cloneWhen(rule.RequiredWhen),
		}
	}
	return &result
}

func cloneWhen(test *resource.When) *resource.When {
	return copyCondition(test, make(map[*resource.When]*resource.When))
}

func copyCondition(test *resource.When, seen map[*resource.When]*resource.When) *resource.When {
	if test == nil {
		return nil
	}
	if previous, ok := seen[test]; ok {
		return previous
	}
	result := *test
	seen[test] = &result
	result.All, result.Any = slices.Clone(test.All), slices.Clone(test.Any)
	for i, child := range result.All {
		result.All[i] = copyCondition(child, seen)
	}
	for i, child := range result.Any {
		result.Any[i] = copyCondition(child, seen)
	}
	return &result
}

func cloneLayout(layout *resource.FormLayout) *resource.FormLayout {
	if layout == nil {
		return nil
	}
	result := *layout
	result.Tabs = cloneTabs(layout.Tabs)
	return &result
}

func cloneTabs(tabs []resource.FormTab) []resource.FormTab {
	result := slices.Clone(tabs)
	for i := range result {
		tab := &result[i]
		// Older clients still iterate the common tab's direct fields.
		// A tab containing only sections must serialize that array as [].
		tab.Fields = append([]string{}, tab.Fields...)
		tab.Titles = maps.Clone(tab.Titles)
		tab.Sections = slices.Clone(tab.Sections)
		for j := range tab.Sections {
			group := &tab.Sections[j]
			group.Fields = slices.Clone(group.Fields)
			group.Titles = maps.Clone(group.Titles)
		}
	}
	return result
}

func validatePresentation(p *resource.Presentation, fields []resource.Field) error {
	if p == nil {
		return nil
	}
	for key := range p.RowActionTooltips {
		switch key {
		case resource.RowView, resource.RowEdit, resource.RowDelete, resource.RowRestore:
		default:
			return fmt.Errorf("unknown row action tooltip %q", key)
		}
	}
	switch p.View {
	case "", resource.Modal, resource.Drawer, resource.FullPage:
	default:
		return fmt.Errorf("invalid view presentation %q", p.View)
	}
	for _, mode := range []resource.PresentationMode{p.Create, p.Edit} {
		switch mode {
		case "", resource.Modal, resource.Drawer, resource.FullPage:
		default:
			return fmt.Errorf("invalid form presentation %q", mode)
		}
	}
	byKey := make(map[string]*resource.Field, len(fields))
	for i := range fields {
		byKey[fields[i].Key] = &fields[i]
	}
	if key := p.TitleField; key != "" {
		field := byKey[key]
		if field == nil || !field.Read || field.HideOnDetail || field.Kind != resource.Text || field.Upload != nil {
			return fmt.Errorf("title field %q must be readable text visible on the record", key)
		}
	}
	if key := p.PreviewField; key != "" {
		field := byKey[key]
		if field == nil || !field.Read || field.HideOnDetail || field.Upload == nil || field.Upload.Preview != resource.Image {
			return fmt.Errorf("preview field %q must be a readable image upload visible on the record", key)
		}
	}
	if err := validateGridPresentation(p.Grid, fields); err != nil {
		return err
	}
	for _, layout := range []*resource.FormLayout{p.ViewLayout, p.CreateLayout, p.EditLayout} {
		if layout == nil {
			continue
		}
		if !slices.Contains([]string{"", "sm", "md", "lg", "xl", "full"}, layout.Size) ||
			layout.Columns < 0 || layout.Columns > 3 {
			return fmt.Errorf("invalid form size %q or columns %d", layout.Size, layout.Columns)
		}
		if err := validateFormTabs(layout.Tabs, byKey); err != nil {
			return err
		}
	}
	return validateFormTabs(p.Tabs, byKey)
}

func validateFormTabs(tabs []resource.FormTab, fields map[string]*resource.Field) error {
	seen := make(map[string]bool, len(tabs))
	placed := make(map[string]string, len(fields))
	for _, tab := range tabs {
		if !publicKey.MatchString(tab.Key) || seen[tab.Key] || strings.TrimSpace(tab.Title) == "" {
			return fmt.Errorf("form tab %q requires a unique public key and a title", tab.Key)
		}
		seen[tab.Key] = true
		keys := slices.Clone(tab.Fields)
		for _, section := range tab.Sections {
			if strings.TrimSpace(section.Title) == "" || len(section.Fields) == 0 || section.Columns < 0 || section.Columns > 3 ||
				(section.Collapsed && !section.Collapsible) {
				return fmt.Errorf("invalid section in tab %q", tab.Key)
			}
			keys = append(keys, section.Fields...)
		}
		if len(keys) == 0 {
			return fmt.Errorf("form tab %q requires at least one field", tab.Key)
		}
		for _, key := range keys {
			if fields[key] == nil {
				return fmt.Errorf("form tab %q references unknown field %q", tab.Key, key)
			}
			if previous, exists := placed[key]; exists {
				return fmt.Errorf("form tab %q repeats field %q already assigned to %q", tab.Key, key, previous)
			}
			placed[key] = tab.Key
		}
	}
	return nil
}
