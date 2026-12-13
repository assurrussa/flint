package laravelmodel

import (
	"cmp"
	"slices"

	"github.com/assurrussa/flint/resource"
)

// DeveloperPresentation describes the default surfaces and static order of controls.
type DeveloperPresentation struct {
	View         resource.PresentationMode `json:"view"`
	Create       resource.PresentationMode `json:"create"`
	Edit         resource.PresentationMode `json:"edit"`
	TitleField   string                    `json:"titleField,omitempty"`
	PreviewField string                    `json:"previewField,omitempty"`
	ViewLayout   DeveloperLayout           `json:"viewLayout"`
	CreateLayout DeveloperLayout           `json:"createLayout"`
	EditLayout   DeveloperLayout           `json:"editLayout"`
}

// DeveloperLayout lists only controls available in one operation.
type DeveloperLayout struct {
	Size    string         `json:"size,omitempty"`
	Columns int            `json:"columns"`
	Tabs    []DeveloperTab `json:"tabs"`
}

// DeveloperTab contains ungrouped fields followed by any populated sections.
type DeveloperTab struct {
	Key      string             `json:"key"`
	Title    string             `json:"title"`
	Fields   []string           `json:"fields"`
	Sections []DeveloperSection `json:"sections,omitempty"`
}

// DeveloperSection describes the presentation of one field group.
type DeveloperSection struct {
	Title       string   `json:"title"`
	Columns     int      `json:"columns"`
	Collapsible bool     `json:"collapsible,omitempty"`
	Collapsed   bool     `json:"collapsed,omitempty"`
	Fields      []string `json:"fields"`
}

func developerPresentation(p *resource.Presentation) DeveloperPresentation {
	if p == nil {
		p = &resource.Presentation{}
	}
	return DeveloperPresentation{
		View: cmp.Or(p.View, resource.Modal), Create: cmp.Or(p.Create, resource.FullPage), Edit: cmp.Or(p.Edit, resource.FullPage),
		TitleField: p.TitleField, PreviewField: p.PreviewField,
		ViewLayout:   developerLayout(p.ViewLayout, nil),
		CreateLayout: developerLayout(p.CreateLayout, p.Tabs),
		EditLayout:   developerLayout(p.EditLayout, p.Tabs),
	}
}

func developerLayout(layout *resource.FormLayout, tabs []resource.FormTab) DeveloperLayout {
	if layout == nil {
		layout = &resource.FormLayout{}
	}
	if len(layout.Tabs) > 0 {
		tabs = layout.Tabs
	}
	out := DeveloperLayout{Size: layout.Size, Columns: cmp.Or(layout.Columns, 1)}
	for _, tab := range tabs {
		t := DeveloperTab{Key: tab.Key, Title: tab.Title, Fields: slices.Clone(tab.Fields)}
		for _, section := range tab.Sections {
			t.Sections = append(t.Sections, DeveloperSection{
				Title: section.Title, Columns: cmp.Or(section.Columns, out.Columns), Fields: slices.Clone(section.Fields),
				Collapsible: section.Collapsible, Collapsed: section.Collapsed,
			})
		}
		out.Tabs = append(out.Tabs, t)
	}
	return out
}

// Follow the shared React/Vue editor order: writable controls, repeaters, computed fields.
// A layout may place controls but can never grant access to a field.
func (d DeveloperResource) arrange() DeveloperPresentation {
	var view, create, edit, computed []string
	for _, field := range d.Fields {
		if !field.HideOnDetail {
			view = append(view, field.Key)
		}
		if field.Create {
			create = append(create, field.Key)
		}
		// An existing file may show its processing status even when it cannot be replaced.
		if field.Update || field.SavedFileStatus {
			edit = append(edit, field.Key)
		}
		if field.Computed {
			computed = append(computed, field.Key)
		}
	}
	for _, group := range d.Repeaters {
		create = append(create, group.Key)
		edit = append(edit, group.Key)
	}
	p := d.Presentation
	if !slices.Contains(view, p.TitleField) {
		p.TitleField = ""
	}
	if !slices.Contains(view, p.PreviewField) {
		p.PreviewField = ""
	}
	p.ViewLayout = p.ViewLayout.arrange(view)
	p.CreateLayout = p.CreateLayout.arrange(append(create, computed...))
	p.EditLayout = p.EditLayout.arrange(append(edit, computed...))
	return p
}

func (l DeveloperLayout) arrange(keys []string) DeveloperLayout {
	remaining := make(map[string]bool, len(keys))
	for _, key := range keys {
		remaining[key] = true
	}
	take := func(fields []string) []string {
		out := make([]string, 0, len(fields))
		for _, key := range fields {
			if remaining[key] {
				out = append(out, key)
				delete(remaining, key)
			}
		}
		return out
	}
	tabs := make([]DeveloperTab, 0, len(l.Tabs)+1)
	for _, source := range l.Tabs {
		tab := DeveloperTab{Key: source.Key, Title: source.Title, Fields: take(source.Fields)}
		for _, section := range source.Sections {
			section.Fields = take(section.Fields)
			if len(section.Fields) > 0 {
				tab.Sections = append(tab.Sections, section)
			}
		}
		if len(tab.Fields)+len(tab.Sections) > 0 {
			tabs = append(tabs, tab)
		}
	}
	if len(remaining) > 0 || len(tabs) == 0 {
		tabs = slices.Insert(tabs, 0, DeveloperTab{Title: "General", Fields: take(keys)})
	}
	l.Tabs = tabs
	return l
}
