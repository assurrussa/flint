package form

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
)

const (
	multiKind = "multiselect"
	listMode  = "list"
)

// TagCreation advertises an authorized option creator. The host owns these URLs
// and checks the caller again for each request, including the final submission.
type TagCreation struct {
	Mode  string `json:"mode"`
	Field string `json:"field"`
	URL   string `json:"url,omitempty"`
	Draft string `json:"draft,omitempty"`
}

// MultiSelect submits an array of string keys. It starts with a plain list.
func MultiSelect(key, label string, choices ...Choice) Field {
	return Field{Kind: multiKind, Key: key, Label: label, Choices: choices, ChoiceMode: listMode}
}

// LocalChoices filters the supplied choices in the browser.
func (f Field) LocalChoices() Field {
	f.ChoiceMode = "local"
	f.SearchURL = ""
	return f
}

// SearchChoicesAt searches a same-origin GET endpoint returning {choices}.
func (f Field) SearchChoicesAt(path string) Field {
	f.ChoiceMode = "remote"
	f.SearchURL = path
	return f
}

// CreateTags enables the selected creation mode on a searchable selector.
func (f Field) CreateTags(mode, path, draft string) Field {
	f.TagCreate = &TagCreation{Mode: mode, Field: f.Key, URL: path, Draft: draft}
	return f
}

func (f Form) multiKey(key string) bool {
	return slices.ContainsFunc(f.Fields, func(field Field) bool { return field.Key == key && field.Kind == multiKind })
}

func choicePath(path string) bool {
	u, err := url.Parse(path)
	return err == nil && strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "//") &&
		!strings.Contains(path, "\\") && u.Host == "" && u.Scheme == ""
}

func (f Field) prepareMulti(values map[string]any) error {
	invalid := fmt.Errorf("form: invalid multiselect %q", f.Key)
	switch f.ChoiceMode {
	case "remote":
		if !choicePath(f.SearchURL) {
			return invalid
		}
	case listMode, "local":
		if f.SearchURL != "" {
			return invalid
		}
	default:
		return invalid
	}
	if len(f.Choices) > 0 {
		if err := f.checkChoices(); err != nil {
			return err
		}
		for _, c := range f.Choices {
			if strings.TrimSpace(c.Value) == "" {
				return invalid
			}
		}
	}
	if f.TagCreate != nil && !f.validCreation() {
		return invalid
	}
	var list []string
	if f.initial != nil {
		var ok bool
		list, ok = f.initial.([]string)
		if !ok {
			return invalid
		}
	}
	if val, found := values[f.Key]; found {
		var ok bool
		list, ok = val.([]string)
		if !ok {
			return invalid
		}
	}
	if f.MaxItems < 0 || f.MaxItems > 0 && len(list) > f.MaxItems {
		return invalid
	}
	values[f.Key] = append([]string{}, list...)
	return nil
}

func (f Field) validCreation() bool {
	c := f.TagCreate
	if f.ChoiceMode == listMode || c.Field != f.Key || f.IsReadOnly {
		return false
	}
	switch c.Mode {
	case "save":
		return c.URL == "" && c.Draft == ""
	case "enter", "temporary":
		return choicePath(c.URL) && (c.Mode == "temporary") == (c.Draft != "")
	default:
		return false
	}
}
