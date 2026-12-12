package laravelmodel

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/assurrussa/flint/resource"
)

func compilePresentation(d *resource.Descriptor, p resource.Presentation, overflow []resource.RowAction) error {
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
	d.Presentation = clonePresentation(&p)
	return validatePresentation(d.Presentation, d.Fields)
}

func clonePresentation(p *resource.Presentation) *resource.Presentation {
	if p == nil || (p.View == "" && p.Edit == "" && p.Create == "" &&
		p.TitleField == "" && p.PreviewField == "" && len(p.Tabs) == 0) {
		return nil
	}
	result := *p
	result.Tabs = slices.Clone(p.Tabs)
	for i := range result.Tabs {
		tab := &result.Tabs[i]
		tab.Fields = slices.Clone(tab.Fields)
		tab.Titles = maps.Clone(tab.Titles)
	}
	return &result
}

func validatePresentation(p *resource.Presentation, fields []resource.Field) error {
	if p == nil {
		return nil
	}
	switch p.View {
	case "", resource.Modal, resource.Drawer:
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
		if len(tab.Fields) == 0 {
			return fmt.Errorf("form tab %q requires at least one field", tab.Key)
		}
		for _, key := range tab.Fields {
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
