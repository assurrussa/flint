package profile

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/assurrussa/flint/internal/panel"
)

// Field declares one single-line text field in display order.
type Field struct {
	Key      string            `json:"key"`
	Label    string            `json:"label"`
	Labels   map[string]string `json:"labels,omitempty"`
	Required bool              `json:"required,omitempty"`
}

// Editor supplies application fields on the current user's profile. Only declared
// fields reach the browser. The built-in independent name is managed separately.
type Editor struct {
	Fields []Field
	// Load returns the current values keyed by public field names.
	Load func(context.Context, panel.Principal) (map[string]string, error)
	// Validate can normalize submitted values in place. Return safe field
	// messages for invalid input or an error for infrastructure failures.
	Validate func(context.Context, panel.Principal, map[string]string) (map[string]string, error)
	// Save receives only submitted fields. An absent field is unchanged and
	// an empty value is an explicit clear. Return true for a change. With
	// AdminProfile use the supplied transaction context for all panel DB writes.
	// With a host profile the application owns the write transaction.
	Save func(context.Context, panel.Principal, map[string]string) (bool, error)
}

const nameKey = "name"

var fieldKey = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

type editor struct {
	Editor
	account accountLoader
	keys    map[string]bool
}

func newEditor(spec Editor, account accountLoader) editor {
	spec.Fields = slices.Clone(spec.Fields)
	keys := make(map[string]bool, len(spec.Fields))
	for i, field := range spec.Fields {
		spec.Fields[i].Labels = maps.Clone(field.Labels)
		keys[field.Key] = true
	}
	return editor{Editor: spec, account: account, keys: keys}
}

func (e editor) check(legacy bool) error {
	switch {
	case legacy:
		return errors.New("profile Editor and UpdateName cannot be combined")
	case e.Load == nil || e.Validate == nil || e.Save == nil || len(e.Fields) == 0:
		return errors.New("a profile editor requires fields, Load, Validate and Save")
	case len(e.keys) != len(e.Fields):
		return errors.New("duplicate profile field")
	}
	for _, field := range e.Fields {
		if !fieldKey.MatchString(field.Key) || strings.TrimSpace(field.Label) == "" || e.reserved(field.Key) {
			return fmt.Errorf("invalid or reserved profile field %q", field.Key)
		}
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
