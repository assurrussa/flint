package laravelmodel //nolint:testpackage // Exercise the private action compiler and input decoder.

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type specRecord struct {
	ID, Revision, AccountID, AssignedID int64
	Status, Message, DeletedAt          string
	Owner                               *specAccount `model:"belongs_to,foreign_key=assigned_id"`
	Account                             *specAccount `model:"belongs_to"`
}

type specAccount struct{ ID int64 }

type cancelInput struct {
	Reason     string
	Details    string
	Notify     bool
	Quantity   *int16
	Recipients db.JSON[[]string]
}

func actionSpecStore(t *testing.T, more ...resource.Field) *store[specRecord] {
	t.Helper()
	def := resource.Definition[specRecord]{
		Key: "records", Title: "Records",
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: append([]resource.Field{
			fields.Text("status", "Status"),
			fields.Text("notes", "Message", fields.Column("message"), fields.Editable()),
		}, more...),
	}
	s, err := compileModel(def, Options[specRecord]{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func specPolicy(context.Context, specRecord) error { return nil }

func specConfirm() ActionSpec[specRecord] {
	return Action[specRecord]("confirm", "Confirm").Authorize(specPolicy).Writes("status").
		Handle(func(context.Context, specRecord) (map[string]any, error) {
			return map[string]any{"status": "confirmed"}, nil
		})
}

func specCancel() FormActionSpec[specRecord, cancelInput] {
	other := resource.Equal("reason", "other")
	return FormAction[specRecord, cancelInput]("cancel", "Cancel").Authorize(specPolicy).
		Writes("status", "notes").Danger().AllowBulk().Icon("stop").
		Permission("records.cancel").Labels(map[string]string{"ru": "Отмена"}).
		Confirm("Cancel?").ConfirmLabels(map[string]string{"ru": "Отменить?"}).
		Available(func(context.Context, specRecord) string { return "Closed" }).
		DisabledLabels(map[string]map[string]string{"Closed": {"ru": "Закрыт"}}).
		Fields(
			fields.Select("reason", "Reason", []resource.Choice{
				{Value: "request", Label: "Request"},
				{Value: "other", Label: "Other"},
			}, fields.Required(), fields.Labels(map[string]string{"ru": "Причина"})),
			fields.Textarea("comment", "Comment", fields.Column("details")),
			fields.Boolean("notify", "Notify"),
			fields.Integer("quantity", "Quantity"),
			fields.MultiSelect("recipients", "Recipients", []resource.Choice{
				{Value: "customer", Label: "Customer"},
			}, fields.Initial([]string{"customer"})),
		).
		ChoiceLabels("reason", map[string]map[string]string{"other": {"ru": "Другое"}}).
		Rules(map[string]resource.FieldRules{"comment": {VisibleWhen: other, RequiredWhen: other}}).
		Handle(func(_ context.Context, _ specRecord, input cancelInput) (map[string]any, error) {
			return map[string]any{"status": input.Reason, "notes": input.Details}, nil
		})
}

func TestActionSpecPrivateOutputs(t *testing.T) {
	t.Parallel()
	s := actionSpecStore(t)
	action, err := specConfirm().bindAction(s)
	if err != nil {
		t.Fatal(err)
	}
	s.recordActions = []boundAction[specRecord]{action}
	if !s.actionWritesColumn("status") || s.actionWritesColumn("message") || action.info.Form != nil {
		t.Fatal("unexpected action columns or form")
	}
	if _, err := action.prepare(map[string]any{"status": "foo"}, nil); err == nil {
		t.Fatal("accepted undeclared action input")
	}
	run, err := action.prepare(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	patch, err := run(t.Context(), specRecord{})
	if err != nil {
		t.Fatal(err)
	}
	values, err := validateValues(action.outputs, resource.Update, patch, binding.decodeValue)
	if err != nil || values["status"] != "confirmed" {
		t.Fatalf("action output = %v, %v", values, err)
	}
	if _, err := validateValues(s.fields, resource.Update, patch, binding.decodeValue); err == nil {
		t.Fatal("action output became editable on the resource")
	}
	outside := map[string]any{"notes": "changed"}
	if _, err := validateValues(action.outputs, resource.Update, outside, binding.decodeValue); err == nil {
		t.Fatal("accepted an editable field outside Writes")
	}
}

func TestActionSpecInput(t *testing.T) {
	action, err := specCancel().bindAction(actionSpecStore(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, key string
		values    map[string]any
	}{
		{"missing reason", "reason", nil},
		{"unknown reason", "reason", map[string]any{"reason": "unknown"}},
		{"missing details", "comment", map[string]any{"reason": "other"}},
		{"blank details", "comment", map[string]any{"reason": "other", "comment": "   "}},
		{"hidden details", "comment", map[string]any{"reason": "request", "comment": "hidden"}},
		{"private key", "_form", map[string]any{"reason": "request", "details": "unexpected"}},
		{"record field", "_form", map[string]any{"reason": "request", "status": "approved"}},
		{"overflow", "quantity", map[string]any{"reason": "request", "quantity": 40000}},
		{"unknown list item", "recipients", map[string]any{"reason": "request", "recipients": []string{"extra"}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := action.prepare(tt.values, nil)
			if invalid, ok := errors.AsType[*resource.ValidationError](err); !ok || invalid.Fields[tt.key] == "" {
				t.Fatalf("expected validation error for %q, got %v", tt.key, err)
			}
		})
	}
	run, err := action.prepare(map[string]any{"reason": "other", "comment": "later"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	patch, err := run(t.Context(), specRecord{})
	if err != nil || patch["notes"] != "later" || patch["status"] != "other" {
		t.Fatalf("patch = %v, %v", patch, err)
	}
	values, err := validateValues(action.outputs, resource.Update, patch, binding.decodeValue)
	if err != nil || values["message"] != "later" {
		t.Fatalf("columns = %v, %v", values, err)
	}
	if _, err := action.prepare(map[string]any{}, map[string]json.RawMessage{}); !errors.Is(err, resource.ErrInvalidQuery) {
		t.Fatalf("mixed typed and JSON inputs: %v", err)
	}
}

func TestActionSpecBulkInput(t *testing.T) {
	t.Parallel()
	action, err := specCancel().Handle(func(_ context.Context, _ specRecord, in cancelInput) (map[string]any, error) {
		if in.Reason != "request" || !in.Notify || in.Quantity == nil || *in.Quantity != 4 ||
			!slices.Equal(in.Recipients.V, []string{"customer"}) {
			t.Fatalf("unexpected input: %+v", in)
		}
		*in.Quantity = 8
		in.Recipients.V[0] = "changed"
		return map[string]any{"status": "cancelled"}, nil
	}).bindAction(actionSpecStore(t))
	if err != nil {
		t.Fatal(err)
	}
	raw := map[string]json.RawMessage{
		"reason": json.RawMessage(`"request"`), "quantity": json.RawMessage(`"4"`),
		"notify": json.RawMessage("true"), "recipients": json.RawMessage(`["customer"]`),
	}
	run, err := action.prepare(nil, raw)
	if err != nil {
		t.Fatal(err)
	}
	for id := range 2 {
		if _, err := run(t.Context(), specRecord{ID: int64(id + 1)}); err != nil {
			t.Fatal(err)
		}
	}
	raw["notify"] = json.RawMessage(`"not-boolean"`)
	if _, err := action.prepare(nil, raw); err == nil {
		t.Fatal("accepted invalid JSON boolean")
	}
}

func TestActionSpecPublicMetadata(t *testing.T) {
	t.Parallel()
	spec := specCancel()
	action, err := spec.bindAction(actionSpecStore(t))
	if err != nil {
		t.Fatal(err)
	}
	info := action.publicInfo()
	if !info.Bulk || !info.Danger || info.Icon != "stop" || action.permission != "records.cancel" ||
		action.disabledLabels[action.available(t.Context(), specRecord{})]["ru"] != "Закрыт" || info.Form == nil {
		t.Fatalf("incomplete metadata: %+v", info)
	}
	if f := info.Form.Fields[0]; !f.Create || f.Update || f.Column != "" || len(f.Options) > 0 || !f.Required {
		t.Fatalf("invalid action input flags: %+v", f)
	}
	info.Labels["ru"] = "modified"
	info.ConfirmLabels["ru"] = "modified"
	info.Form.Fields[0].Labels["ru"] = "modified"
	info.Form.Choices["reason"][1].Labels["ru"] = "modified"
	info.Form.Rules["comment"].VisibleWhen.Equals = "modified"
	recipients, ok := info.Form.InitialValues["recipients"].([]string)
	if !ok || len(recipients) != 1 {
		t.Fatalf("invalid default recipients: %v", recipients)
	}
	recipients[0] = "modified"
	fresh := action.publicInfo()
	recipients, ok = fresh.Form.InitialValues["recipients"].([]string)
	if fresh.Labels["ru"] != "Отмена" || fresh.ConfirmLabels["ru"] != "Отменить?" ||
		fresh.Form.Fields[0].Labels["ru"] != "Причина" || fresh.Form.Choices["reason"][1].Labels["ru"] != "Другое" ||
		fresh.Form.Rules["comment"].VisibleWhen.Equals != "other" ||
		!ok || !slices.Equal(recipients, []string{"customer"}) {
		t.Fatal("mutating public metadata changed compiled form")
	}
}

func TestActionSpecInvalidDeclaration(t *testing.T) {
	s := actionSpecStore(t)
	plain := specConfirm()
	form := specCancel()
	form.choiceLabels = nil
	control := fields.Text("reason", "Reason")
	badKey, badLabel := plain, plain
	badKey.info.Key, badLabel.info.Label = "unsafe/path", "   "
	for name, spec := range map[string]RecordAction[specRecord]{
		"key":              badKey,
		"label":            badLabel,
		"policy":           plain.Authorize(nil),
		"handler":          plain.Handle(nil),
		"permission":       plain.Permission("bad key"),
		"empty permission": plain.Permission(""),
		"prompt":           plain.ConfirmLabels(map[string]string{"ru": "Разрешить?"}),
		"no writes":        plain.Writes(),
		"unknown":          plain.Writes("missing"),
		"raw column":       plain.Writes("message"),
		"duplicate":        plain.Writes("status", "status"),
		"unexpected form":  plain.Fields(control),
		"no form":          form.Fields(),
		"unknown input":    form.Rules(nil).Fields(fields.Text("unknown", "Unknown")),
		"duplicate input":  form.Rules(nil).Fields(control, control),
		"dynamic":          form.Rules(nil).Fields(fields.DynamicSelect("reason", "Reason")),
		"custom component": form.Rules(nil).Fields(fields.Text("reason", "Reason", fields.Component("Custom"))),
		"file":             form.Rules(nil).Fields(fields.FileFromProfile("reason", "Reason", "uploads")),
		"rich text":        form.Rules(nil).Fields(fields.RichText("reason", "Reason")),
		"missing select":   form.ChoiceLabels("missing", nil),
		"non-select":       form.ChoiceLabels("comment", nil),
		"missing option":   form.ChoiceLabels("reason", map[string]map[string]string{"unknown": {"ru": "Нет"}}),
		"unknown driver": form.Rules(map[string]resource.FieldRules{
			"comment": {VisibleWhen: resource.Equal("status", "cancelled")},
		}),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := spec.bindAction(s); err == nil {
				t.Fatal("accepted invalid declaration")
			}
		})
	}
}

func TestActionSpecProtectedColumns(t *testing.T) {
	t.Parallel()
	s := actionSpecStore(t,
		fields.Integer("id", "ID"),
		fields.Integer("revision", "Revision"),
		fields.Text("deleted_at", "Deleted"),
		fields.Integer("account_id", "Account"),
		fields.Integer("assigned_id", "Owner"),
		fields.Text("alias", "Same status", fields.Column("status")),
	)
	for _, key := range []string{"id", "revision", "deleted_at", "account_id", "assigned_id", "alias", "status"} {
		if _, err := specConfirm().Writes(key).bindAction(s); err == nil {
			t.Errorf("accepted protected column %q", key)
		}
	}
}

func TestActionSpecDependentFields(t *testing.T) {
	t.Parallel()
	s := actionSpecStore(t)
	deny := func(key string) {
		t.Helper()
		if _, err := specConfirm().Writes(key).bindAction(s); err == nil {
			t.Errorf("accepted dependent field %q", key)
		}
	}
	s.reactive = &reactivePlan[specRecord]{steps: []formStep[specRecord]{{key: "notes", deps: []string{"status"}}}}
	deny("status")
	deny("notes")
	s.reactive = &reactivePlan[specRecord]{manyDeps: map[string][]string{"items": {"status"}}}
	deny("status")
	s.reactive = nil
	s.groups = []boundGroup[specRecord]{&groupBinding[specRecord, specAccount]{
		child: &store[specAccount]{reactive: &reactivePlan[specAccount]{parentDeps: []string{"status"}}},
	}}
	deny("status")
	s.groups = nil
	s.fields[0].field.Create, s.fields[0].field.Update = true, true
	s.descriptor.Presentation = &resource.Presentation{Rules: map[string]resource.FieldRules{
		"notes": {VisibleWhen: resource.Equal("status", "draft")},
	}}
	if err := validateFormFeatures(s.descriptor, s.fields); err != nil {
		t.Fatal(err)
	}
	deny("status")
	deny("notes")
}
