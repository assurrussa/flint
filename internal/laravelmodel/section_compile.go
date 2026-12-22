package laravelmodel

import (
	"errors"
	"fmt"
	"slices"

	"github.com/assurrussa/flint/resource"
)

type editSection struct {
	fields    []binding
	drivers   map[string]binding
	layout    resource.FormSection
	relations map[string][]string
}

func (s *store[T]) HasSections() bool { return len(s.sections) != 0 }

func (s *store[T]) HasSectionChoices() bool {
	for _, section := range s.sections {
		if len(section.relations) != 0 {
			return true
		}
	}
	return false
}

// HasIndependentSections reports whether the client needs the section editor.
func HasIndependentSections(p *resource.Presentation) bool {
	if p == nil || p.EditLayout == nil {
		return false
	}
	for _, tab := range p.EditLayout.Tabs {
		for _, section := range tab.Sections {
			if section.SaveIndependently {
				return true
			}
		}
	}
	return false
}

func (s *store[T]) compileSections() error {
	p := s.descriptor.Presentation
	if p == nil {
		return nil
	}
	seen := make(map[string]bool)
	for _, layout := range []*resource.FormLayout{{Tabs: p.Tabs}, p.CreateLayout, p.ViewLayout, p.EditLayout} {
		if layout == nil {
			continue
		}
		for _, tab := range layout.Tabs {
			for _, section := range tab.Sections {
				if err := s.addSection(section, layout == p.EditLayout, seen); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (s *store[T]) addSection(section resource.FormSection, edit bool, seen map[string]bool) error {
	if section.Inline && !section.SaveIndependently {
		return errors.New("inline editing requires independent section saves")
	}
	if section.Key == "" && !section.SaveIndependently {
		return nil
	}
	if !publicKey.MatchString(section.Key) || seen[section.Key] {
		return fmt.Errorf("form section %q requires a unique public key", section.Key)
	}
	seen[section.Key] = true
	if !section.SaveIndependently {
		return nil
	}
	if !edit || !s.descriptor.Versioned && !s.descriptor.Snapshot {
		return fmt.Errorf("independent section %q requires EditLayout and a revision column or snapshot", section.Key)
	}
	byKey := make(map[string]binding, len(s.fields))
	for _, b := range s.fields {
		byKey[b.field.Key] = b
	}
	group := editSection{drivers: make(map[string]binding), layout: section}
	deps := s.formDependencies()
	for _, key := range section.Fields {
		f := byKey[key]
		if f.relation && f.field.Update && reactiveScalar(f) && f.field.Tree == nil && f.field.Component == "" &&
			f.field.Rating == nil && f.field.ChoiceSearchColumn != "" {
			if group.relations == nil {
				group.relations = make(map[string][]string)
			}
			group.relations[key] = []string{}
		} else if !sectionScalar(f) || slices.Contains(deps, key) {
			return fmt.Errorf("section %q requires an independent, readable, editable scalar field: %q", section.Key, key)
		}
		group.fields = append(group.fields, f)
		if err := group.addDrivers(s.descriptor.Presentation.Rules[key], byKey); err != nil {
			return fmt.Errorf("section %q field %q: %w", section.Key, key, err)
		}
	}
	if err := s.bindSectionRelations(group); err != nil {
		return fmt.Errorf("section %q: %w", section.Key, err)
	}
	if s.sections == nil {
		s.sections = make(map[string]editSection)
	}
	s.sections[section.Key] = group
	return nil
}

func sectionScalar(f binding) bool {
	// A text editor changes the presentation only. Check the underlying
	// scalar on a copy so all wire, decoder and disclosure checks still apply.
	if f.field.Kind == resource.Text {
		f.field.Component = ""
	}
	if f.field.Kind == resource.Textarea {
		return f.field.Update && f.readablePrimitive() && !f.customInitialDecoder()
	}
	return f.field.Update && scalarControl(f) && f.readablePrimitive() && !f.customInitialDecoder() &&
		(f.field.Kind != resource.Select || f.choices != nil)
}

func (g editSection) addDrivers(rule resource.FieldRules, byKey map[string]binding) error {
	for _, cond := range []*resource.When{rule.VisibleWhen, rule.EditableWhen, rule.RequiredWhen} {
		if cond == nil {
			continue
		}
		err := walkCondition(cond, make(map[*resource.When]bool), func(name string) error {
			if !sectionScalar(byKey[name]) {
				return errors.New("conditional driver must be an editable scalar")
			}
			g.drivers[name] = byKey[name]
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}
