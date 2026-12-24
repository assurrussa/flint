package laravelmodel

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/assurrussa/flint/resource"
)

// ErrProposalStale is a conflict detected before calling a business writer.
var ErrProposalStale = errors.New("proposal is stale")

// ProposalPlan compiles a host declaration. The caller also checks the key
// grant, partition, and deadline. Only Apply can invoke a model writer.
type ProposalPlan interface {
	TitleField() string
	Fields(op resource.Operation) []ReadField
	Authorize(ctx context.Context, op resource.Operation) error
	Prepare(ctx context.Context, op resource.Operation, id string, values map[string]any) (ProposalCandidate, error)
	Review(ctx context.Context, c ProposalCandidate, appliedID string) (title string, err error)
	Apply(ctx context.Context, c ProposalCandidate, proposalID string, beforeWrite func() error) (id string, err error)
}

// ProposalCandidate is server-only state. Never send this container to clients.
type ProposalCandidate struct {
	Operation resource.Operation           `json:"operation"`
	ID        string                       `json:"id,omitempty"`
	Revision  string                       `json:"revision,omitempty"`
	Scope     string                       `json:"scope,omitempty"`
	Changes   []ProposalChange             `json:"changes"`
	Relations map[string]ProposalReference `json:"relations,omitempty"`
}

// ProposalReference binds a displayed choice to its resource and partition.
type ProposalReference struct {
	Resource string `json:"resource"`
	Revision string `json:"revision,omitempty"`
	Scope    string `json:"scope,omitempty"`
}

// ProposalChange contains public scalar values only. Integers use decimal text.
type ProposalChange struct {
	Field          string            `json:"field"`
	Before         any               `json:"before"`
	After          any               `json:"after"`
	Label          string            `json:"label"`
	Labels         map[string]string `json:"labels,omitempty"`
	Currency       string            `json:"currency,omitempty"`
	FractionDigits *int              `json:"fractionDigits,omitempty"`
	DisplayAfter   string            `json:"displayAfter,omitempty"`
}

type proposalField struct {
	binding
	target Compiled
	lookup proposalLookup
}

type proposalPlan[T any] struct {
	store  *store[T]
	fields map[resource.Operation][]proposalField
	title  *binding
}

// CompileProposals checks field bindings against the original registered models.
// A read projection may intentionally omit relations needed by the write policy.
func CompileProposals(source Compiled, spec ReadSpec, resources map[string]Compiled, specs []ReadSpec) (ProposalPlan, error) {
	compiler, ok := source.(interface {
		compileProposals(spec ReadSpec, resources map[string]Compiled, specs []ReadSpec) (ProposalPlan, error)
	})
	if !ok || len(spec.ProposeCreate)+len(spec.ProposeUpdate) == 0 {
		return nil, errors.New("expected an explicit proposal declaration")
	}
	return compiler.compileProposals(spec, resources, specs)
}

func (s *store[T]) compileProposals(spec ReadSpec, resources map[string]Compiled, specs []ReadSpec) (ProposalPlan, error) {
	if s.options.Connection != nil || (s.HasJournalHistory() && s.options.History.include != nil) {
		return nil, errors.New("proposals require unconditional history on the application connection")
	}
	if spec.Key != s.descriptor.Key || !s.descriptor.Versioned || !s.HasJournalHistory() || s.HasReactiveForm() {
		return nil, errors.New("proposals require revisions and history without reactive fields or repeaters")
	}
	if spec.ProposeCreate != nil {
		for _, b := range s.fields {
			if b.field.Create && b.field.Required && !slices.Contains(spec.ProposeCreate, b.field.Key) {
				return nil, fmt.Errorf("missing required proposal field %q", b.field.Key)
			}
		}
	}
	p := &proposalPlan[T]{store: s, title: s.proposalTitle(spec), fields: make(map[resource.Operation][]proposalField)}
	keys := map[resource.Operation][]string{resource.Create: spec.ProposeCreate, resource.Update: spec.ProposeUpdate}
	for op, names := range keys {
		if names != nil && len(names) == 0 {
			return nil, fmt.Errorf("empty proposal field list for %s", op)
		}
		for i, key := range names {
			field, err := s.proposalField(op, key, spec, resources, specs)
			if err != nil {
				return nil, err
			}
			if slices.Contains(names[:i], key) {
				return nil, fmt.Errorf("duplicate proposal field %q", key)
			}
			p.fields[op] = append(p.fields[op], field)
		}
	}
	return p, nil
}

func (s *store[T]) proposalTitle(spec ReadSpec) *binding {
	d := s.descriptor.Presentation
	if d != nil && slices.Contains(spec.Detail, d.TitleField) {
		for _, b := range s.fields {
			if b.field.Key == d.TitleField && b.field.Kind == resource.Text && b.historyField() && len(b.index) == 1 &&
				!s.reservedActionColumns()[b.field.Column] {
				return &b
			}
		}
	}
	return nil
}

func (s *store[T]) proposalField(
	op resource.Operation, key string, spec ReadSpec, resources map[string]Compiled, specs []ReadSpec,
) (proposalField, error) {
	for _, b := range s.fields {
		if b.field.Key != key || !b.writable(op) || b.field.Nullable || len(b.index) != 1 || b.customInitialDecoder() {
			continue
		}
		if b.relation && op == resource.Create {
			return s.proposalRelation(b, resources, specs)
		}
		if !s.proposalScalar(b, spec) {
			break
		}
		return proposalField{binding: b}, nil
	}
	return proposalField{}, fmt.Errorf("unsupported %s proposal field %q", op, key)
}

func (s *store[T]) proposalScalar(b binding, spec ReadSpec) bool {
	f, h := b.field, s.options.History
	switch f.Kind {
	case resource.Integer, resource.Text, resource.Textarea, resource.Boolean:
	default:
		return false
	}
	if f.Currency != "" && b.readField().FractionDigits == nil {
		return false
	}
	return b.historyField() && !s.reservedActionColumns()[f.Column] && !s.actionWritesColumn(f.Column) &&
		slices.Contains(spec.Detail, f.Key) && slices.Contains(h.fields, f.Key) && !slices.Contains(h.mask, f.Key)
}

// ProposalFieldsFor returns the proposal fields allowed by the caller's dynamic field policy.
func ProposalFieldsFor(ctx context.Context, plan ProposalPlan, op resource.Operation) ([]ReadField, error) {
	if scoped, ok := plan.(interface {
		fieldsFor(ctx context.Context, op resource.Operation) ([]ReadField, error)
	}); ok {
		return scoped.fieldsFor(ctx, op)
	}
	return plan.Fields(op), nil
}

func (p *proposalPlan[T]) Fields(op resource.Operation) []ReadField {
	return proposalReadFields(p.fields[op])
}

func (p *proposalPlan[T]) fieldsFor(ctx context.Context, op resource.Operation) ([]ReadField, error) {
	fp, err := p.store.schemaFieldPolicy(ctx)
	if err != nil {
		return nil, err
	}
	return proposalReadFields(p.allowedFieldsFor(op, fp)), nil
}

func proposalReadFields(fields []proposalField) []ReadField {
	out := make([]ReadField, 0, len(fields))
	for _, f := range fields {
		desc := f.readField()
		if f.target != nil {
			desc.Target = f.target.Definition().Key
		}
		out = append(out, desc)
	}
	return out
}

func (p *proposalPlan[T]) allowedFieldsFor(op resource.Operation, fp resolvedFieldPolicy) []proposalField {
	fields := p.fields[op]
	if !fp.restricted {
		return fields
	}
	out := make([]proposalField, 0, len(fields))
	for _, f := range fields {
		if !fp.canWrite(f.field, op) {
			continue
		}
		if f.target == nil && !fp.canRead(f.field) {
			continue
		}
		out = append(out, f)
	}
	if op == resource.Create {
		for _, b := range p.store.fields {
			if b.field.Create && b.field.Required && !slices.ContainsFunc(out, func(f proposalField) bool {
				return f.field.Key == b.field.Key
			}) {
				return nil
			}
		}
	}
	return out
}

func (p *proposalPlan[T]) Authorize(ctx context.Context, op resource.Operation) error {
	if len(p.fields[op]) == 0 {
		return resource.ErrForbidden
	}
	s := p.store
	if err := s.Authorize(ctx, resource.List); err != nil {
		return err
	}
	fp, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return err
	}
	allowed := p.allowedFieldsFor(op, fp)
	if len(allowed) == 0 {
		return resource.ErrForbidden
	}
	if op == resource.Update {
		// The host update policy expects a real row, checked after resolution.
		return s.checkAccess(ctx, op, nil)
	}
	for _, f := range allowed {
		if f.target != nil {
			if err := f.target.Authorize(ctx, resource.List); err != nil {
				return err
			}
		}
	}
	return s.Authorize(ctx, op)
}

func (p *proposalPlan[T]) TitleField() string {
	if p.title == nil {
		return ""
	}
	return p.title.field.Key
}

func (p *proposalPlan[T]) rowTitleFor(row T, fp resolvedFieldPolicy) string {
	if p.title == nil || !fp.canRead(p.title.field) {
		return ""
	}
	return importValue(reflect.ValueOf(row), *p.title)
}
