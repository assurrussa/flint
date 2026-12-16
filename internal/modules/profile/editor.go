package profile

import (
	"context"
	"errors"
	"regexp"

	"github.com/assurrussa/flint/internal/panel"
)

// Field declares one typed input field in display order.
// An empty Kind defaults to KindText.
type Field struct {
	Key          string            `json:"key"`
	Kind         FieldKind         `json:"kind,omitempty"`
	Label        string            `json:"label"`
	Labels       map[string]string `json:"labels,omitempty"`
	Options      []Option          `json:"options,omitempty"`
	Required     bool              `json:"required,omitempty"`
	Placeholder  string            `json:"placeholder,omitempty"`
	Placeholders map[string]string `json:"placeholders,omitempty"`
	Help         string            `json:"help,omitempty"`
	Helps        map[string]string `json:"helps,omitempty"`
	Rows         int               `json:"rows,omitempty"`
}

// Editor supplies typed application fields (flat or grouped into Sections) on the
// current user's profile. Only declared fields reach the browser. The built-in
// independent display name is managed separately.
type Editor struct {
	Fields   []Field
	Sections []Section
	// Load returns the current values keyed by public field names.
	Load func(context.Context, panel.Principal) (Values, error)
	// Validate can normalize submitted values in place. Return safe field
	// messages for invalid input or an error for infrastructure failures.
	Validate func(context.Context, panel.Principal, Values) (map[string]string, error)
	// Save receives only submitted fields. Absent keys are unchanged (Has == false),
	// explicit null clears (IsNull == true), and false/"" carry exact typed values.
	// Return true for a change. With IndependentAuth.Profile use the supplied
	// transaction context for all panel DB writes.
	Save func(context.Context, panel.Principal, Values) (bool, error)
}

const nameKey = "name"

var fieldKey = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

type editor struct {
	Editor
	account  accountLoader
	fields   []Field
	sections []Section
	byKey    map[string]Field
	initErr  error
}

func newEditor(spec Editor, account accountLoader) editor {
	e := editor{Editor: spec, account: account}
	flat, sections, err := ValidateFieldsAndSections(spec.Fields, spec.Sections, e.reserved)
	if err != nil {
		e.initErr = err
		return e
	}
	e.fields = flat
	e.sections = sections
	e.byKey = make(map[string]Field, len(flat))
	for _, f := range flat {
		e.byKey[f.Key] = f
	}
	return e
}

func (e editor) check(legacy bool) error {
	switch {
	case legacy:
		return errors.New("profile Editor and UpdateName cannot be combined")
	case e.Load == nil || e.Validate == nil || e.Save == nil:
		return errors.New("a profile editor requires fields, Load, Validate and Save")
	case e.initErr != nil:
		return e.initErr
	}
	return nil
}

func (e editor) reserved(key string) bool {
	switch key {
	case "id", "user_id", "admin_id", "account_id", "principal", "namespace", "subject",
		"email", "password", "password_confirmation", "role", "roles", "permissions", "security_version":
		return true
	case nameKey:
		return e.account != nil
	default:
		return false
	}
}
