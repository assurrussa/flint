package form

// LimitMode controls typing. Standalone form handlers still own validation.
type LimitMode uint8

const (
	SoftLimit LimitMode = iota
	StrictLimit
)

// Placeholder describes an empty input.
func (f Field) Placeholder(text string) Field {
	f.PlaceholderText = text
	return f
}

// Tooltip supplies optional plain text help.
func (f Field) Tooltip(text string) Field {
	f.TooltipText = text
	return f
}

// MaxLength counts Unicode code points in the editor.
func (f Field) MaxLength(n int, mode LimitMode) Field {
	f.Limit, f.Strict = n, mode == StrictLimit
	if n <= 0 || mode > StrictLimit {
		f.Limit = -1
	}
	return f
}

// Counter displays the current and maximum length.
func (f Field) Counter() Field {
	f.ShowCounter = true
	return f
}
