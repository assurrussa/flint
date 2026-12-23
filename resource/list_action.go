package resource

// ListContext contains the effective filters, including server defaults.
// CreateURL preserves the user selection. It is empty when creation is unavailable.
type ListContext struct {
	Filters   map[string]string
	CreateURL string
	// Trashed is true only for the trash-only view of a soft-deletable resource.
	Trashed bool
	// TrashedMode reports the exact soft-delete filter mode (without, with, or only).
	TrashedMode TrashedMode
}

// ListTitleAction is a server-authorized native link or an explanation when
// that action is unavailable. Empty URL means no interactive control.
type ListTitleAction struct {
	Tooltip string            `json:"tooltip,omitempty"`
	URL     string            `json:"url,omitempty"`
	Label   string            `json:"label"`
	Labels  map[string]string `json:"labels,omitempty"`
}
