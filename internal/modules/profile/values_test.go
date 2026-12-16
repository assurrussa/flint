package profile_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"go.laravel.com/date"

	"github.com/assurrussa/flint/internal/modules/profile"
)

func TestProfileValuesTypedGettersAndSemantics(t *testing.T) {
	d, err := date.Parse("2026-12-16")
	if err != nil {
		t.Fatal(err)
	}
	vals := profile.Values{
		"empty_text": "",
		"cleared":    nil,
		"flag_false": false,
		"start_date": d,
	}

	if vals.Has("omitted") || vals.IsNull("omitted") {
		t.Fatal("omitted key reported present")
	}
	if !vals.Has("empty_text") || vals.IsNull("empty_text") {
		t.Fatal("empty_text must be present and non-null")
	}
	if s, ok := vals.String("empty_text"); !ok || s != "" {
		t.Fatalf("String(empty_text) = %q, %v", s, ok)
	}
	if !vals.Has("cleared") || !vals.IsNull("cleared") {
		t.Fatal("cleared must be present and null")
	}
	if _, ok := vals.String("cleared"); ok {
		t.Fatal("null value must not return String ok=true")
	}
	if b, ok := vals.Bool("flag_false"); !ok || b {
		t.Fatalf("Bool(flag_false) = %v, %v", b, ok)
	}
	if gotDate, ok := vals.Date("start_date"); !ok || gotDate != d {
		t.Fatalf("Date(start_date) = %v, %v", gotDate, ok)
	}
}

func TestDecodeJSONPatchDistinguishesOmitNullFalseEmptyAndDate(t *testing.T) {
	allowed := map[string]profile.Field{
		"bio": {Key: "bio", Kind: profile.KindTextarea, Label: "Bio"},
		"department": {
			Key: "department", Kind: profile.KindSelect, Label: "Dept",
			Options: []profile.Option{{Value: "eng", Label: "Eng"}},
		},
		"on_call":    {Key: "on_call", Kind: profile.KindBoolean, Label: "On call"},
		"start_date": {Key: "start_date", Kind: profile.KindDate, Label: "Start"},
		"required":   {Key: "required", Kind: profile.KindText, Label: "Req", Required: true},
	}

	raw := map[string]json.RawMessage{
		"bio":        json.RawMessage(`""`),
		"department": json.RawMessage(`"eng"`),
		"on_call":    json.RawMessage(`false`),
		"start_date": json.RawMessage(`null`),
	}
	vals, problems, err := profile.DecodeJSONPatch(raw, allowed)
	if err != nil || len(problems) != 0 {
		t.Fatalf("DecodeJSONPatch: vals=%+v problems=%+v err=%v", vals, problems, err)
	}
	if vals.Has("required") {
		t.Fatal("omitted required field must not appear in sparse patch")
	}
	if s, ok := vals.String("bio"); !ok || s != "" || vals.IsNull("bio") {
		t.Fatalf("bio empty string lost: %+v", vals)
	}
	if b, ok := vals.Bool("on_call"); !ok || b {
		t.Fatalf("on_call false lost: %+v", vals)
	}
	if !vals.Has("start_date") || !vals.IsNull("start_date") {
		t.Fatalf("start_date explicit null lost: %+v", vals)
	}

	// Invalid select option, invalid calendar date, and null on required field return 422 problems.
	badRaw := map[string]json.RawMessage{
		"department": json.RawMessage(`"unknown"`),
		"start_date": json.RawMessage(`"2026-02-30"`),
		"required":   json.RawMessage(`null`),
	}
	_, problems, err = profile.DecodeJSONPatch(badRaw, allowed)
	if err != nil {
		t.Fatalf("expected validation problems, not bad request: %v", err)
	}
	for _, key := range []string{"department", "start_date", "required"} {
		if problems[key] == "" {
			t.Fatalf("expected problem for %q, got %+v", key, problems)
		}
	}

	// Wrong JSON type (number for boolean) returns hard error (400).
	if _, _, err := profile.DecodeJSONPatch(map[string]json.RawMessage{"on_call": json.RawMessage(`1`)}, allowed); err == nil {
		t.Fatal("expected error when number passed for boolean")
	}
}

func TestValidateFieldsAndSectionsAndFormDecoding(t *testing.T) {
	sections := []profile.Section{
		{
			Key:   "work",
			Title: "Work",
			Fields: []profile.Field{
				{Key: "work_mode", Kind: profile.KindSelect, Label: "Mode", Options: []profile.Option{{Value: "remote", Label: "Remote"}}},
				{Key: "on_call", Kind: profile.KindBoolean, Label: "On call"},
				{Key: "start_date", Kind: profile.KindDate, Label: "Start"},
			},
		},
	}
	flat, outSecs, err := profile.ValidateFieldsAndSections(nil, sections, func(k string) bool { return k == "email" })
	if err != nil || len(flat) != 3 || len(outSecs) != 1 {
		t.Fatalf("ValidateFieldsAndSections: flat=%d secs=%d err=%v", len(flat), len(outSecs), err)
	}

	// Combining Fields and Sections fails.
	if _, _, err := profile.ValidateFieldsAndSections(flat, sections, nil); err == nil {
		t.Fatal("expected error combining Fields and Sections")
	}

	// Reserved field inside section fails.
	badSecs := []profile.Section{{Key: "sec", Title: "Sec", Fields: []profile.Field{{Key: "email", Label: "Email"}}}}
	if _, _, err := profile.ValidateFieldsAndSections(nil, badSecs, func(k string) bool { return k == "email" }); err == nil {
		t.Fatal("expected error for reserved field inside section")
	}

	// Native form decoding handles checkbox hidden+checked ["false", "true"] and ISO date.
	allowed := map[string]profile.Field{
		"work_mode":  flat[0],
		"on_call":    flat[1],
		"start_date": flat[2],
	}
	vals, problems, ok := profile.DecodeFormValues(url.Values{
		"_token":     {"tok"},
		"work_mode":  {"remote"},
		"on_call":    {"false", "true"},
		"start_date": {"2026-05-01"},
	}, allowed)
	if !ok || len(problems) != 0 {
		t.Fatalf("DecodeFormValues: vals=%+v problems=%+v ok=%v", vals, problems, ok)
	}
	if b, ok := vals.Bool("on_call"); !ok || !b {
		t.Fatalf("expected on_call=true, got %+v", vals)
	}
	if d, ok := vals.Date("start_date"); !ok || d.String() != "2026-05-01" {
		t.Fatalf("expected start_date=2026-05-01, got %+v", vals)
	}
}
