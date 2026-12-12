package resource

// PresentationMode selects the container for a single resource action.
type PresentationMode string

const (
	// FullPage opens the regular create or edit page.
	FullPage PresentationMode = "page"
	// Modal opens a centered dialog.
	Modal PresentationMode = "modal"
	// Drawer opens a side panel.
	Drawer PresentationMode = "drawer"
)

// Presentation configures the built-in resource UI. Direct form links always
// work as standalone pages. Omit a mode to retain that action's default.
type Presentation struct {
	// View accepts Modal (default) or Drawer.
	View PresentationMode `json:"view,omitempty"`
	// Create and Edit accept FullPage (default), Modal or Drawer.
	Create PresentationMode `json:"create,omitempty"`
	Edit   PresentationMode `json:"edit,omitempty"`
	// TitleField names a readable text field to use as a record heading.
	TitleField string `json:"titleField,omitempty"`
	// PreviewField identifies a readable image upload for the larger preview.
	PreviewField string `json:"previewField,omitempty"`
	// Tabs group existing form controls. Omit for a single uninterrupted form.
	Tabs []FormTab `json:"tabs,omitempty"`
}

// FormTab groups public field keys, including native relationship fields.
// The editor shows only the controls available for the current operation.
type FormTab struct {
	Key    string            `json:"key"`
	Title  string            `json:"title"`
	Titles map[string]string `json:"titles,omitempty"`
	Fields []string          `json:"fields"`
}
