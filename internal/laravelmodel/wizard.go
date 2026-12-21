package laravelmodel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/validation"

	"github.com/assurrussa/flint/resource"
)

// Wizard turns the tabs of CreateLayout into ordered steps followed by
// a review. A hidden step has no visible fields under the current Rules.
type Wizard[T any] struct {
	// Optional names the steps with a Skip action. Their inputs must be optional.
	Optional []string
	// ValidateStep checks an incomplete model on Next and again on Create.
	// This callback must not write. ValidateCreate still checks the final model.
	ValidateStep func(context.Context, string, T) (validation.Errors, error)
	// Drafts enables explicit saving using the application's private store.
	Drafts *WizardDrafts
}

// WizardDrafts declares an explicit allowlist of safe scalar form values.
// Scope returns the current access partition, independently of the browser.
type WizardDrafts struct {
	Version string
	Fields  []string
	Scope   func(context.Context) (string, error)
	Store   WizardStore
}

// WizardDraft contains public input values only. An empty Step with a
// nonempty Revision is a completed or expired draft with no saved data.
type WizardDraft struct {
	Revision string                     `json:"revision"`
	Version  string                     `json:"version,omitempty"`
	Step     string                     `json:"step,omitempty"`
	Values   map[string]json.RawMessage `json:"values,omitempty"`
}

// WizardStore uses the resource writer. Load returns the zero value for
// an unused key. CompareAndSwap must atomically match the current revision
// (empty means absent), use the supplied transaction and return false on
// conflict. Keep the final revision after expiry or completion.
type WizardStore interface {
	Load(ctx context.Context, key string) (WizardDraft, error)
	CompareAndSwap(ctx context.Context, key, expected string, next WizardDraft) (bool, error)
}

// WizardForm is the optional capability used by the built-in create page.
type WizardForm interface {
	WizardSettings() *WizardSettings
	CheckStep(ctx context.Context, input WizardInput) (map[string][]resource.Choice, error)
	LoadDraft(ctx context.Context) (WizardState, error)
	SaveDraft(ctx context.Context, input WizardInput) (WizardState, error)
}

type WizardSettings struct {
	Optional    []string `json:"optional,omitempty"`
	DraftFields []string `json:"draftFields,omitempty"`
}

type WizardInput struct {
	Step     string                     `json:"step"`
	Revision string                     `json:"revision,omitempty"`
	Values   map[string]json.RawMessage `json:"values"`
}

type WizardState struct {
	Revision    string                       `json:"revision"`
	Step        string                       `json:"step,omitempty"`
	Values      map[string]json.RawMessage   `json:"values,omitempty"`
	Unavailable []string                     `json:"unavailable,omitempty"`
	Choices     map[string][]resource.Choice `json:"choices,omitempty"`
}

const wizardReview = "__review"

var ErrDraftChanged = errors.New("wizard draft changed")

type wizardPlan struct {
	settings WizardSettings
	steps    []string
	order    map[string]int
	fields   []binding
	rules    map[string]resource.FieldRules
	drafts   *WizardDrafts
}

func (s *store[T]) compileWizard() error {
	w := s.options.Wizard
	if w == nil {
		return nil
	}
	if s.HasReactiveForm() || len(s.many) != 0 {
		return errors.New("wizard steps require ordinary fields and single selections")
	}
	plan, err := newWizardPlan(s.descriptor.Presentation, s.fields, w.Optional, w.Drafts)
	if err == nil {
		s.wizard = plan
	}
	return err
}

func newWizardPlan(p *resource.Presentation, fields []binding, optional []string, drafts *WizardDrafts) (*wizardPlan, error) {
	if p == nil || p.CreateLayout == nil || len(p.CreateLayout.Tabs) == 0 {
		return nil, errors.New("wizard requires tabs in CreateLayout")
	}
	plan := &wizardPlan{order: make(map[string]int), rules: p.Rules, drafts: drafts}
	for i, tab := range p.CreateLayout.Tabs {
		if tab.Key == "" || tab.Key == wizardReview || slices.Contains(plan.steps, tab.Key) {
			return nil, fmt.Errorf("invalid wizard step %q", tab.Key)
		}
		plan.steps = append(plan.steps, tab.Key)
		for _, key := range tab.Fields {
			plan.order[key] = i
		}
		for _, sec := range tab.Sections {
			for _, key := range sec.Fields {
				plan.order[key] = i
			}
		}
	}
	for i, key := range optional {
		if !slices.Contains(plan.steps, key) || slices.Contains(optional[:i], key) {
			return nil, fmt.Errorf("invalid optional wizard step %q", key)
		}
	}
	plan.settings.Optional = slices.Clone(optional)
	if err := plan.bindFields(fields); err != nil {
		return nil, err
	}
	if err := plan.bindDrafts(); err != nil {
		return nil, err
	}
	return plan, nil
}

func (p *wizardPlan) bindFields(fields []binding) error {
	used := make([]bool, len(p.steps))
	for _, b := range fields {
		f := b.field
		if !f.Create {
			continue
		}
		n, ok := p.order[f.Key]
		if !ok {
			return fmt.Errorf("wizard field %q needs a create step", f.Key)
		}
		if f.Upload != nil || f.Gallery != nil || f.RichTextUpload != nil {
			return fmt.Errorf("wizard field %q requires a saved record for files", f.Key)
		}
		rule := p.rules[f.Key]
		if slices.Contains(p.settings.Optional, p.steps[n]) && (f.Required || rule.RequiredWhen != nil) {
			return fmt.Errorf("optional wizard step %q contains required field %q", p.steps[n], f.Key)
		}
		if err := p.dependencies(f.Key, rule); err != nil {
			return err
		}
		p.fields = append(p.fields, b)
		used[n] = true
	}
	if n := slices.Index(used, false); n >= 0 {
		return fmt.Errorf("wizard step %q needs a create field", p.steps[n])
	}
	return nil
}

func (p *wizardPlan) dependencies(key string, rule resource.FieldRules) error {
	saved := p.drafts != nil && slices.Contains(p.drafts.Fields, key)
	for _, condition := range []*resource.When{rule.VisibleWhen, rule.EditableWhen, rule.RequiredWhen} {
		if condition == nil {
			continue
		}
		if err := walkCondition(condition, make(map[*resource.When]bool), func(driver string) error {
			if pos, ok := p.order[driver]; !ok || pos > p.order[key] {
				return fmt.Errorf("wizard field %q depends on later field %q", key, driver)
			}
			// Restore evaluates visibility and editability from the saved answers alone.
			if saved && (condition == rule.VisibleWhen || condition == rule.EditableWhen) && !slices.Contains(p.drafts.Fields, driver) {
				return fmt.Errorf("wizard draft field %q requires saving its controlling field %q", key, driver)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

func (p *wizardPlan) bindDrafts() error {
	d := p.drafts
	if d == nil {
		return nil
	}
	if strings.TrimSpace(d.Version) == "" || d.Store == nil || d.Scope == nil || len(d.Fields) == 0 {
		return errors.New("wizard draft requires a version, store, scope and field allowlist")
	}
	for i, key := range d.Fields {
		n := slices.IndexFunc(p.fields, func(b binding) bool { return b.field.Key == key })
		if n < 0 || slices.Contains(d.Fields[:i], key) || !draftField(p.fields[n]) {
			return fmt.Errorf("wizard cannot save draft field %q", key)
		}
	}
	p.settings.DraftFields = slices.Clone(d.Fields)
	return nil
}

func draftField(b binding) bool {
	f := b.field
	return f.Read && f.Component == "" && f.Upload == nil &&
		slices.Contains([]string{
			resource.Text, resource.Textarea, resource.Select, resource.Boolean, resource.Integer,
			resource.Decimal, resource.Float, resource.Date, resource.DateTime,
		}, f.Kind)
}

func (s *store[T]) WizardSettings() *WizardSettings {
	if s.wizard == nil {
		return nil
	}
	return &s.wizard.settings
}
