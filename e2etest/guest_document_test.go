package e2etest_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

type testGuestDocument struct {
	Mode     string        `json:"mode"`
	Language string        `json:"language"`
	View     testGuestView `json:"view"`
}
type testGuestView struct {
	Notice    string          `json:"notice"`
	Forms     []testGuestForm `json:"forms"`
	Links     []testGuestLink `json:"links"`
	Provider  testGuestLink   `json:"provider"`
	Key       string          `json:"key"`
	QR        string          `json:"qr"`
	Codes     []string        `json:"codes"`
	Utilities struct {
		English string `json:"english"`
		Theme   string `json:"theme"`
	} `json:"utilities"`
}
type testGuestForm struct {
	Action    string            `json:"action"`
	Variant   string            `json:"variant"`
	Operation string            `json:"operation"`
	Hidden    map[string]string `json:"hidden"`
	Fields    []testGuestField  `json:"fields"`
}
type testGuestField struct {
	Name      string `json:"name"`
	Concealed bool   `json:"concealed"`
}
type testGuestLink struct {
	URL   string `json:"url"`
	Label string `json:"label"`
}

func guestDocumentData(t *testing.T, body string) testGuestDocument {
	t.Helper()
	const marker = `<script type="application/json" id="flint-document-data">`
	_, rest, ok := strings.Cut(body, marker)
	data, _, closed := strings.Cut(rest, "</script>")
	var doc testGuestDocument
	if !ok || !closed || json.Unmarshal([]byte(data), &doc) != nil {
		t.Fatal("missing or invalid private guest document data")
	}
	return doc
}

func (v testGuestView) form(variant string) testGuestForm {
	for _, form := range v.Forms {
		if form.Variant == variant {
			return form
		}
	}
	return testGuestForm{}
}

func (v testGuestView) linksTo(url string) bool {
	return slices.ContainsFunc(v.Links, func(link testGuestLink) bool { return link.URL == url })
}

func (f testGuestForm) field(name string) testGuestField {
	for _, field := range f.Fields {
		if field.Name == name {
			return field
		}
	}
	return testGuestField{}
}
