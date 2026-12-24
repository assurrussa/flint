package laravelmodel

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/assurrussa/flint/resource"
)

const fieldReadOnlyCode = "field_readonly"

type resolvedFieldPolicy struct {
	restricted bool
	policy     resource.FieldPolicy
}

type fieldPolicyCtxKey struct{}

func withResolvedFieldPolicy(ctx context.Context, fp resolvedFieldPolicy) context.Context {
	if !fp.restricted {
		return ctx
	}
	return context.WithValue(ctx, fieldPolicyCtxKey{}, fp)
}

func resolvedFieldPolicyFrom(ctx context.Context) resolvedFieldPolicy {
	if fp, ok := ctx.Value(fieldPolicyCtxKey{}).(resolvedFieldPolicy); ok {
		return fp
	}
	return resolvedFieldPolicy{}
}

// HasFieldPolicy reports whether the resource declares dynamic field authorization.
func (s *store[T]) HasFieldPolicy() bool {
	return s.options.AuthorizeFields != nil || s.options.AuthorizeRecordFields != nil
}

func (s *store[T]) hasRecordFieldPolicy() bool {
	return s.options.AuthorizeRecordFields != nil
}

func (s *store[T]) validateFieldPolicyKeys(p resource.FieldPolicy) error {
	for _, key := range p.Keys() {
		if !s.knownFields[key] {
			return fmt.Errorf("resource %s: field policy references unknown field %q", s.descriptor.Key, key)
		}
	}
	return nil
}

func (s *store[T]) schemaFieldPolicy(ctx context.Context) (resolvedFieldPolicy, error) {
	if s.options.AuthorizeFields == nil {
		return resolvedFieldPolicy{}, nil
	}
	policy, err := s.options.AuthorizeFields(writeAuthorityContext(ctx))
	if err != nil {
		return resolvedFieldPolicy{}, err
	}
	if err := s.validateFieldPolicyKeys(policy); err != nil {
		return resolvedFieldPolicy{}, err
	}
	return resolvedFieldPolicy{restricted: true, policy: policy}, nil
}

func (s *store[T]) recordFieldPolicy(ctx context.Context, schema resolvedFieldPolicy, row T) (resolvedFieldPolicy, error) {
	if s.options.AuthorizeRecordFields == nil {
		return schema, nil
	}
	policy, err := s.options.AuthorizeRecordFields(writeAuthorityContext(ctx), row)
	if err != nil {
		return resolvedFieldPolicy{}, err
	}
	if err := s.validateFieldPolicyKeys(policy); err != nil {
		return resolvedFieldPolicy{}, err
	}
	if schema.restricted {
		policy = schema.policy.Intersect(policy)
	}
	return resolvedFieldPolicy{restricted: true, policy: policy}, nil
}

func (s *store[T]) effectiveFieldPolicy(ctx context.Context, row *T) (resolvedFieldPolicy, error) {
	schema, err := s.schemaFieldPolicy(ctx)
	if err != nil {
		return resolvedFieldPolicy{}, err
	}
	if row == nil {
		return schema, nil
	}
	return s.recordFieldPolicy(ctx, schema, *row)
}

func (fp resolvedFieldPolicy) canRead(f resource.Field) bool {
	if !f.Read {
		return false
	}
	if !fp.restricted {
		return true
	}
	return fp.policy.Access(f.Key).Read
}

func (fp resolvedFieldPolicy) canCreate(f resource.Field) bool {
	if !f.Create {
		return false
	}
	if !fp.restricted {
		return true
	}
	return fp.policy.Access(f.Key).Create
}

func (fp resolvedFieldPolicy) canUpdate(f resource.Field) bool {
	if !f.Update {
		return false
	}
	if !fp.restricted {
		return true
	}
	return fp.policy.Access(f.Key).Update
}

func (fp resolvedFieldPolicy) canWrite(f resource.Field, op resource.Operation) bool {
	switch op {
	case resource.Create:
		return fp.canCreate(f)
	case resource.Update:
		return fp.canUpdate(f)
	default:
		return false
	}
}

func (fp resolvedFieldPolicy) canAccess(f resource.Field, op resource.Operation) bool {
	switch op {
	case resource.List:
		return fp.canRead(f)
	case resource.Create:
		return fp.canCreate(f)
	case resource.Update:
		return fp.canUpdate(f)
	default:
		return false
	}
}

func (fp resolvedFieldPolicy) effectiveField(f resource.Field) (resource.Field, bool) {
	if !fp.restricted {
		return f, true
	}
	f.Read = fp.canRead(f)
	f.Create = fp.canCreate(f)
	f.Update = fp.canUpdate(f)
	if !f.Read {
		f.Filter = false
		f.Sortable = false
		f.Searchable = false
		f.ToggleFilter = resource.Filter{}
	}
	if !f.Create && !f.Update {
		f.Precognitive = false
		f.LiveRules = nil
		f.ChoiceSearchColumn = ""
		f.Tree = nil
		f.QuickCreate = nil
	}
	if len(f.PivotFields) > 0 {
		allowed := make([]resource.Field, 0, len(f.PivotFields))
		for _, pf := range f.PivotFields {
			scoped := pf
			scoped.Key = f.Key + "." + pf.Key
			pf.Read = f.Read && fp.canRead(scoped)
			pf.Create = f.Create && fp.canCreate(scoped)
			pf.Update = f.Update && fp.canUpdate(scoped)
			if pf.Read || pf.Create || pf.Update {
				allowed = append(allowed, pf)
			}
		}
		f.PivotFields = allowed
	}
	return f, f.Read || f.Create || f.Update
}

func (fp resolvedFieldPolicy) digest(fields []resource.Field) string {
	if !fp.restricted {
		return ""
	}
	buf := make([]byte, 0, len(fields))
	for _, f := range fields {
		buf = append(buf, fp.fieldBits(f))
		for _, pf := range f.PivotFields {
			scoped := pf
			scoped.Key = f.Key + "." + pf.Key
			buf = append(buf, fp.fieldBits(scoped))
		}
	}
	return string(buf)
}

func (fp resolvedFieldPolicy) fieldBits(f resource.Field) byte {
	var bits byte
	if fp.canRead(f) {
		bits |= 4
	}
	if fp.canCreate(f) {
		bits |= 2
	}
	if fp.canUpdate(f) {
		bits |= 1
	}
	return '0' + bits
}

func (s *store[T]) fieldByKey(key string) (resource.Field, bool) {
	for _, f := range s.descriptor.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return resource.Field{}, false
}

func (fp resolvedFieldPolicy) canReadKey(fields []binding, key string) bool {
	for _, b := range fields {
		if b.field.Key == key {
			return fp.canRead(b.field)
		}
	}
	return false
}

// DescriptorFor returns the resource descriptor narrowed by dynamic field policies
// for the current caller and, when id is non-empty, the specified record.
func (s *store[T]) DescriptorFor(ctx context.Context, id string, op resource.Operation) (resource.Descriptor, error) {
	if !s.HasFieldPolicy() {
		return s.Definition(), nil
	}
	var row *T
	if id != "" && op != resource.Create && s.hasRecordFieldPolicy() {
		found, err := s.find(ctx, id, false)
		if err != nil {
			return resource.Descriptor{}, err
		}
		row = &found
	}
	fp, err := s.effectiveFieldPolicy(ctx, row)
	if err != nil {
		return resource.Descriptor{}, err
	}
	return s.descriptorFor(fp, op, row), nil
}

// AuthorizeFieldAccess checks whether the current caller may perform op on fieldKey
// for the specified record (or at schema level when id is empty or op is Create).
func (s *store[T]) AuthorizeFieldAccess(ctx context.Context, id, fieldKey string, op resource.Operation) error {
	f, ok := s.fieldByKey(fieldKey)
	if !ok {
		return resource.ErrNotFound
	}
	if !s.HasFieldPolicy() {
		if !(resolvedFieldPolicy{}).canAccess(f, op) {
			return resource.ErrForbidden
		}
		return nil
	}
	var row *T
	if id != "" && op != resource.Create && s.hasRecordFieldPolicy() {
		found, err := s.find(ctx, id, false)
		if err != nil {
			return err
		}
		row = &found
	}
	fp, err := s.effectiveFieldPolicy(ctx, row)
	if err != nil {
		return err
	}
	if !fp.canAccess(f, op) {
		return resource.ErrForbidden
	}
	return nil
}

func (s *store[T]) descriptorFor(fp resolvedFieldPolicy, op resource.Operation, row *T) resource.Descriptor {
	desc := s.Definition()
	if !fp.restricted {
		return desc
	}
	var ruleVals map[string]any
	if s.hasFormRules() {
		if row != nil {
			ruleVals = s.ruleValues(*row)
		} else {
			var zero T
			ruleVals = s.ruleValues(zero)
			for key, value := range s.initialValues {
				ruleVals[key] = value
			}
		}
	}
	allowed := make(map[string]resource.Field, len(desc.Fields))
	fields := make([]resource.Field, 0, len(desc.Fields))
	hiddenRuleKeys := make(map[string]bool)
	for _, f := range desc.Fields {
		nf, keep := fp.effectiveField(f)
		if !keep {
			continue
		}
		if desc.Presentation != nil {
			if rule, hasRule := desc.Presentation.Rules[nf.Key]; hasRule && !s.ruleDriversReadable(rule, fp) {
				hiddenRuleKeys[nf.Key] = true
				nf, keep = resolveHiddenDriverRule(nf, rule, ruleVals, op)
				if !keep {
					continue
				}
			}
		}
		fields = append(fields, nf)
		allowed[nf.Key] = nf
	}
	desc.Fields = fields
	desc.Filters = s.filtersFor(desc.Filters, allowed, fp)
	if len(desc.BatchEdit) > 0 {
		desc.BatchEdit = slices.DeleteFunc(desc.BatchEdit, func(key string) bool {
			f, ok := allowed[key]
			return !ok || !f.Read || !f.Update
		})
	}
	if desc.Presentation != nil {
		prunePresentation(desc.Presentation, allowed, desc.Filters, hiddenRuleKeys)
	}
	return desc
}

func (s *store[T]) ruleDriversReadable(rule resource.FieldRules, fp resolvedFieldPolicy) bool {
	for _, cond := range []*resource.When{rule.VisibleWhen, rule.EditableWhen, rule.RequiredWhen} {
		if cond == nil {
			continue
		}
		readable := true
		_ = walkCondition(cond, make(map[*resource.When]bool), func(name string) error {
			if !fp.canReadKey(s.fields, name) {
				readable = false
			}
			return nil
		})
		if !readable {
			return false
		}
	}
	return true
}

func resolveHiddenDriverRule(
	f resource.Field, rule resource.FieldRules, values map[string]any, op resource.Operation,
) (resource.Field, bool) {
	visible := matchesWhen(rule.VisibleWhen, values)
	editable := visible && matchesWhen(rule.EditableWhen, values)
	if !visible {
		if op == resource.Create || op == resource.Update {
			return resource.Field{}, false
		}
		f.Create = false
		f.Update = false
		return f, f.Read
	}
	if !editable {
		f.Create = false
		f.Update = false
	} else if rule.RequiredWhen != nil && matchesWhen(rule.RequiredWhen, values) {
		f.Required = true
	}
	return f, f.Read || f.Create || f.Update
}

func (s *store[T]) filtersFor(
	declared []resource.Filter, allowed map[string]resource.Field, fp resolvedFieldPolicy,
) []resource.Filter {
	out := make([]resource.Filter, 0, len(declared))
	for _, f := range declared {
		if f.Key == trashKey && s.descriptor.SoftDelete {
			out = append(out, f)
			continue
		}
		fb, ok := s.filterBindingByKey(f.Key)
		if !ok || s.filterAllowed(fb, allowed, fp) {
			out = append(out, f)
		}
	}
	return out
}

func (s *store[T]) filterBindingByKey(key string) (filterBinding[T], bool) {
	for _, fb := range s.filters {
		if fb.descriptor.Key == key {
			return fb, true
		}
	}
	return filterBinding[T]{}, false
}

func (s *store[T]) filterAllowed(fb filterBinding[T], allowed map[string]resource.Field, fp resolvedFieldPolicy) bool {
	if fb.fieldKey != "" {
		if allowed != nil {
			return allowed[fb.fieldKey].Read
		}
		return fp.canReadKey(s.fields, fb.fieldKey)
	}
	if len(fb.searchFields) > 0 {
		for _, b := range fb.searchFields {
			if fp.canRead(b.field) {
				return true
			}
		}
		return false
	}
	return true
}

func prunePresentation(
	p *resource.Presentation,
	allowed map[string]resource.Field,
	filters []resource.Filter,
	hiddenRuleKeys map[string]bool,
) {
	if p.TitleField != "" && !allowed[p.TitleField].Read {
		p.TitleField = ""
	}
	if p.PreviewField != "" && !allowed[p.PreviewField].Read {
		p.PreviewField = ""
	}
	if len(p.Inline) > 0 {
		p.Inline = slices.DeleteFunc(p.Inline, func(key string) bool {
			f := allowed[key]
			return !f.Read || !f.Update
		})
	}
	if len(p.Duplicate) > 0 {
		p.Duplicate = slices.DeleteFunc(p.Duplicate, func(key string) bool {
			f := allowed[key]
			return !f.Read || !f.Create
		})
	}
	for key := range p.Rules {
		f, ok := allowed[key]
		if !ok || (!f.Create && !f.Update) || hiddenRuleKeys[key] {
			delete(p.Rules, key)
		}
	}
	p.Tabs = pruneFormTabs(p.Tabs, allowed, false)
	pruneFormLayout(p.ViewLayout, allowed, false)
	pruneFormLayout(p.CreateLayout, allowed, false)
	pruneFormLayout(p.EditLayout, allowed, true)
	if p.Grid != nil {
		pruneGridPresentation(p.Grid, allowed, filters)
	}
}

func pruneFormLayout(layout *resource.FormLayout, allowed map[string]resource.Field, edit bool) {
	if layout == nil {
		return
	}
	layout.Tabs = pruneFormTabs(layout.Tabs, allowed, edit)
}

func pruneFormTabs(tabs []resource.FormTab, allowed map[string]resource.Field, edit bool) []resource.FormTab {
	if len(tabs) == 0 {
		return tabs
	}
	out := make([]resource.FormTab, 0, len(tabs))
	for _, tab := range tabs {
		tab.Fields = keepAllowedKeys(tab.Fields, allowed)
		sections := make([]resource.FormSection, 0, len(tab.Sections))
		for _, section := range tab.Sections {
			section.Fields = keepAllowedKeys(section.Fields, allowed)
			if len(section.Fields) == 0 {
				continue
			}
			if edit && section.SaveIndependently && !hasUpdatableKey(section.Fields, allowed) {
				section.SaveIndependently = false
			}
			sections = append(sections, section)
		}
		tab.Sections = sections
		if len(tab.Fields) == 0 && len(tab.Sections) == 0 {
			continue
		}
		out = append(out, tab)
	}
	return out
}

func keepAllowedKeys(keys []string, allowed map[string]resource.Field) []string {
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		if _, ok := allowed[key]; ok {
			out = append(out, key)
		}
	}
	return out
}

func hasUpdatableKey(keys []string, allowed map[string]resource.Field) bool {
	for _, key := range keys {
		f := allowed[key]
		if f.Read && f.Update {
			return true
		}
	}
	return false
}

func pruneGridPresentation(grid *resource.GridPresentation, allowed map[string]resource.Field, filters []resource.Filter) {
	filterKeys := make(map[string]bool, len(filters))
	for _, f := range filters {
		filterKeys[f.Key] = true
	}
	if len(grid.SummaryFields) > 0 {
		grid.SummaryFields = slices.DeleteFunc(grid.SummaryFields, func(key string) bool {
			f := allowed[key]
			return !f.Read || f.HideOnIndex
		})
	}
	if grid.FilterLinks != nil {
		f := allowed[grid.FilterLinks.Key]
		if !f.Read || f.HideOnIndex || !filterKeys[grid.FilterLinks.Key] {
			grid.FilterLinks = nil
		}
	}
	grid.Layout.Columns = pruneGridColumns(grid.Layout.Columns, allowed)
	grid.Views = pruneGridViews(grid.Views, allowed, filterKeys)
}

func pruneGridViews(
	in []resource.GridView, allowed map[string]resource.Field, filterKeys map[string]bool,
) []resource.GridView {
	if len(in) == 0 {
		return in
	}
	views := make([]resource.GridView, 0, len(in))
	for _, view := range in {
		if !gridViewFiltersAllowed(view.Filters, filterKeys) {
			continue
		}
		if view.Sort != "" && !allowed[strings.TrimPrefix(view.Sort, "-")].Sortable {
			view.Sort = ""
		}
		if view.Layout != nil {
			view.Layout.Columns = pruneGridColumns(view.Layout.Columns, allowed)
		}
		views = append(views, view)
	}
	return views
}

func pruneGridColumns(cols []resource.GridColumn, allowed map[string]resource.Field) []resource.GridColumn {
	if len(cols) == 0 {
		return cols
	}
	out := make([]resource.GridColumn, 0, len(cols))
	for _, col := range cols {
		if f := allowed[col.Key]; f.Read && !f.HideOnIndex {
			out = append(out, col)
		}
	}
	return out
}

func gridViewFiltersAllowed(filters map[string]string, allowed map[string]bool) bool {
	for key := range filters {
		if !allowed[key] {
			return false
		}
	}
	return true
}
