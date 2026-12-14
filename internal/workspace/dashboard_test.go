package workspace_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/assurrussa/flint/internal/workspace"
)

func TestNormalizeDashboardWidths(t *testing.T) {
	const original = `{"order":["count"],"hidden":[]`
	for _, suffix := range []string{
		`}`,
		`,"spans":{}}`,
		`,"spans":{"__proto__":1,"constructor":12,"count":3,"temporarily-unavailable":4}}`,
	} {
		input := workspace.Entry{Revision: "7", Value: json.RawMessage(original + suffix)}
		got, ok := workspace.Normalize(workspace.DashboardKey, input)
		if !ok || got.Revision != input.Revision || string(got.Value) != string(input.Value) {
			t.Fatalf("normalize %s = %s, valid=%v", input.Value, got.Value, ok)
		}
		legacy, err := workspace.LegacyDashboard(got)
		if err != nil || legacy.Revision != input.Revision || string(legacy.Value) != original+"}" {
			t.Fatalf("legacy view of %s = %s, err=%v", input.Value, legacy.Value, err)
		}
		if string(got.Value) != original+suffix {
			t.Fatal("legacy view modified the stored dashboard")
		}
	}
}

func TestRejectInvalidDashboardWidths(t *testing.T) {
	for _, spans := range []string{
		`{"orders\ud800":6}`, `{"orders\udc00":6}`, `{"a":2,"\u0061":3}`,
		`null`, `[]`, `3`, `true`, `"object"`, `{"a":0}`, `{"a":-1}`, `{"a":13}`, `{"a":1.5}`,
		`{"a":null}`, `{"a":"3"}`, `{"a":true}`, `{"a":{}}`, `{"a":1,"a":2}`, `{},"Spans":{}`,
		`{"":3}`, `{"  ":3}`, `{"a\nb":3}`, `{"` + strings.Repeat("я", 129) + `":3}`, `{},"extra":1`,
	} {
		input := workspace.Entry{Revision: "0", Value: json.RawMessage(`{"spans":` + spans + `}`)}
		if _, ok := workspace.Normalize(workspace.DashboardKey, input); ok {
			t.Errorf("accepted invalid dashboard %s", input.Value)
		}
	}
}

func TestDashboardFieldAliases(t *testing.T) {
	for _, value := range []string{
		`{"order":["a"],"Order":["b"],"spans":{"a":3}}`,
		`{"Hidden":null,"hidden":["a"]}`,
		`{"spans":{"a":3},"Spans":{"a":6}}`,
		`{"o-rder":[]}`,
	} {
		input := workspace.Entry{Revision: "1", Value: json.RawMessage(value)}
		if _, ok := workspace.Normalize(workspace.DashboardKey, input); ok {
			t.Errorf("accepted ambiguous or unknown dashboard field in %s", value)
		}
	}
	// A legacy client can use a single mixed-case name. Widget keys are case-sensitive.
	input := workspace.Entry{Revision: "1", Value: json.RawMessage(`{"Order":["A","a"],"Hidden":[],"Spans":{"A":1,"a":6}}`)}
	got, ok := workspace.Normalize(workspace.DashboardKey, input)
	if !ok || string(got.Value) != `{"order":["A","a"],"hidden":[],"spans":{"A":1,"a":6}}` {
		t.Fatalf("legacy fields or distinct widget keys rejected: %s", got.Value)
	}
}

func TestDashboardUnicodeKeys(t *testing.T) {
	const data = `{"order":[],"hidden":[],"spans":{"\ufffd":1,"\ud83d\ude00":12}}`
	got, ok := workspace.Normalize(workspace.DashboardKey, workspace.Entry{Revision: "0", Value: json.RawMessage(data)})
	if !ok || string(got.Value) != `{"order":[],"hidden":[],"spans":{"�":1,"😀":12}}` {
		t.Fatalf("Unicode keys were not preserved: %s", got.Value)
	}
}

func TestDashboardWidthLimits(t *testing.T) {
	keys := make([]string, 0, 101)
	for i := range 101 {
		keys = append(keys, `"`+strconv.Itoa(i)+`":3`)
	}
	// HTML escaping expands the normalized representation beyond 65,535 bytes.
	expanded := strings.ReplaceAll(strings.Join(keys[:50], ","), `":3`, strings.Repeat("<", 240)+`":3`)
	const empty = `{"spans":{}}`
	for _, tc := range []struct {
		value string
		valid bool
	}{
		{`{"spans":{` + strings.Join(keys[:100], ",") + `}}`, true},
		{`{"spans":{` + strings.Join(keys, ",") + `}}`, false},
		{`{"spans":{` + expanded + `}}`, false},
		{empty + strings.Repeat(" ", 65535-len(empty)), true},
		{empty + strings.Repeat(" ", 65536-len(empty)), false},
	} {
		input := workspace.Entry{Revision: "0", Value: json.RawMessage(tc.value)}
		if _, ok := workspace.Normalize(workspace.DashboardKey, input); ok != tc.valid {
			t.Errorf("dashboard with %d bytes: valid=%v, want %v", len(input.Value), ok, tc.valid)
		}
	}
}
