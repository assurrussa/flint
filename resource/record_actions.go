package resource

// RecordActionInfo is shared by the rows that grant the action.
// RecordActionState carries any restriction specific to one row.
type RecordActionInfo struct {
	Key           string            `json:"key"`
	Label         string            `json:"label"`
	Labels        map[string]string `json:"labels,omitempty"`
	Icon          string            `json:"icon,omitempty"`
	Confirm       string            `json:"confirm,omitempty"`
	ConfirmLabels map[string]string `json:"confirmLabels,omitempty"`
	Danger        bool              `json:"danger,omitempty"`
	Bulk          bool              `json:"bulk,omitempty"`
	Form          *ActionForm       `json:"form,omitempty"`
}

// ActionForm describes the input shared by every selected record. Neither
// model bindings nor the action's output columns are client input.
type ActionForm struct {
	Fields        []Field                   `json:"fields"`
	Rules         map[string]FieldRules     `json:"rules,omitempty"`
	InitialValues map[string]any            `json:"initialValues,omitempty"`
	Choices       map[string][]ActionChoice `json:"choices,omitempty"`
}

// ActionChoice adds optional translations to a static action form choice.
type ActionChoice struct {
	Value  string            `json:"value"`
	Label  string            `json:"label"`
	Labels map[string]string `json:"labels,omitempty"`
}
