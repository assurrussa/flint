package resource

// ActionDescriptor describes one registered action for the visible rows of a
// custom page. Each POST independently checks the supplied IDs and revisions.
type ActionDescriptor struct {
	Action        RecordActionInfo `json:"action"`
	CollectionURL string           `json:"collectionUrl"`
	BulkURL       string           `json:"bulkUrl,omitempty"`
	Rows          []ActionTarget   `json:"rows"`
}

// ActionTarget retains the revision displayed by the page. Stale rows have no
// action URL and require a fresh read before they can be confirmed.
type ActionTarget struct {
	RevisionedID
	URL            string            `json:"url,omitempty"`
	Disabled       string            `json:"disabled,omitempty"`
	DisabledLabels map[string]string `json:"disabledLabels,omitempty"`
	Stale          bool              `json:"stale,omitempty"`
}

// RecordActionInfo is shared by the rows that grant the action.
// RecordActionState carries any restriction specific to one row.
type RecordActionInfo struct {
	Tooltip       string            `json:"tooltip,omitempty"`
	Key           string            `json:"key"`
	Label         string            `json:"label"`
	Labels        map[string]string `json:"labels,omitempty"`
	Icon          string            `json:"icon,omitempty"`
	Confirm       string            `json:"confirm,omitempty"`
	ConfirmLabels map[string]string `json:"confirmLabels,omitempty"`
	Danger        bool              `json:"danger,omitempty"`
	// Primary shows this command beside the row when the server grants it.
	Primary bool `json:"primary,omitempty"`
	Bulk    bool `json:"bulk,omitempty"`
	// SideEffectOnly marks Effect actions that do not write scalar model columns
	// and must never run during dry-run proposal previews.
	SideEffectOnly bool        `json:"sideEffectOnly,omitempty"`
	Form           *ActionForm `json:"form,omitempty"`
}

// ActionForm describes the input shared by every selected record. Neither
// model bindings nor the action's output columns are client input.
type ActionForm struct {
	Fields        []Field                   `json:"fields"`
	Rules         map[string]FieldRules     `json:"rules,omitempty"`
	InitialValues map[string]any            `json:"initialValues,omitempty"`
	Choices       map[string][]ActionChoice `json:"choices,omitempty"`
	ChoiceSearch  []string                  `json:"choiceSearch,omitempty"`
	ChoicesURL    string                    `json:"choicesUrl,omitempty"`
}

// ActionChoice adds optional translations to a static action form choice.
type ActionChoice struct {
	Value  string            `json:"value"`
	Label  string            `json:"label"`
	Labels map[string]string `json:"labels,omitempty"`
}
