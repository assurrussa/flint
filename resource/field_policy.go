package resource

import (
	"maps"
	"slices"
)

// FieldAccess describes the dynamic permissions granted for a single declared field.
// Dynamic policies can only narrow static Field.Read, Field.Create and Field.Update flags;
// a statically unreadable or non-editable field never becomes readable or writable.
type FieldAccess struct {
	Read   bool
	Create bool
	Update bool
}

func intersectFieldAccess(a, b FieldAccess) FieldAccess {
	return FieldAccess{
		Read:   a.Read && b.Read,
		Create: a.Create && b.Create,
		Update: a.Update && b.Update,
	}
}

// FieldPolicy narrows static field visibility and editability for a request or record.
// It is an immutable value type that can be safely shared across concurrent requests.
//
// The zero value denies all fields (fail-closed), matching [NoFields].
// Use [NoFields] to build an explicit allowlist or [AllFields] to start from the
// resource's static declarations and hide or lock specific fields.
type FieldPolicy struct {
	base   FieldAccess
	fields map[string]FieldAccess
}

// NoFields returns a closed policy that denies read, create and update on every field.
// Chain Read, Edit, Create, Update or Allow to grant access to specific fields.
func NoFields() FieldPolicy {
	return FieldPolicy{}
}

// AllFields returns a policy that preserves every field's static Read, Create and Update flags.
// Chain Hide, ReadOnly, DenyCreate, DenyUpdate or Allow to narrow specific fields.
func AllFields() FieldPolicy {
	return FieldPolicy{base: FieldAccess{Read: true, Create: true, Update: true}}
}

// Access reports the policy's effective permissions for key before intersecting
// with the resource's static field declaration.
func (p FieldPolicy) Access(key string) FieldAccess {
	if access, ok := p.fields[key]; ok {
		return access
	}
	return p.base
}

// Keys returns the sorted list of field keys explicitly referenced by this policy.
func (p FieldPolicy) Keys() []string {
	if len(p.fields) == 0 {
		return nil
	}
	keys := slices.Collect(maps.Keys(p.fields))
	slices.Sort(keys)
	return keys
}

func (p FieldPolicy) withUpdates(keys []string, update func(FieldAccess) FieldAccess) FieldPolicy {
	if len(keys) == 0 {
		return p
	}
	next := FieldPolicy{base: p.base, fields: maps.Clone(p.fields)}
	if next.fields == nil {
		next.fields = make(map[string]FieldAccess, len(keys))
	}
	for _, key := range keys {
		next.fields[key] = update(next.Access(key))
	}
	return next
}

// Read permits reading the named fields while preserving any existing write grants on them.
func (p FieldPolicy) Read(keys ...string) FieldPolicy {
	return p.withUpdates(keys, func(a FieldAccess) FieldAccess {
		a.Read = true
		return a
	})
}

// Create permits creating the named fields while preserving any existing read or update grants.
func (p FieldPolicy) Create(keys ...string) FieldPolicy {
	return p.withUpdates(keys, func(a FieldAccess) FieldAccess {
		a.Create = true
		return a
	})
}

// Update permits updating the named fields while preserving any existing read or create grants.
func (p FieldPolicy) Update(keys ...string) FieldPolicy {
	return p.withUpdates(keys, func(a FieldAccess) FieldAccess {
		a.Update = true
		return a
	})
}

// Edit permits reading, creating and updating the named fields, bounded by each
// field's static declaration.
func (p FieldPolicy) Edit(keys ...string) FieldPolicy {
	return p.withUpdates(keys, func(FieldAccess) FieldAccess {
		return FieldAccess{Read: true, Create: true, Update: true}
	})
}

// Allow sets explicit read, create and update flags for one field key.
func (p FieldPolicy) Allow(key string, access FieldAccess) FieldPolicy {
	return p.withUpdates([]string{key}, func(FieldAccess) FieldAccess {
		return access
	})
}

// Hide denies reading, creating and updating the named fields.
func (p FieldPolicy) Hide(keys ...string) FieldPolicy {
	return p.withUpdates(keys, func(FieldAccess) FieldAccess {
		return FieldAccess{}
	})
}

// ReadOnly denies creating and updating the named fields without widening Read.
func (p FieldPolicy) ReadOnly(keys ...string) FieldPolicy {
	return p.withUpdates(keys, func(a FieldAccess) FieldAccess {
		a.Create = false
		a.Update = false
		return a
	})
}

// DenyCreate denies creating the named fields while preserving their read and update flags.
func (p FieldPolicy) DenyCreate(keys ...string) FieldPolicy {
	return p.withUpdates(keys, func(a FieldAccess) FieldAccess {
		a.Create = false
		return a
	})
}

// DenyUpdate denies updating the named fields while preserving their read and create flags.
func (p FieldPolicy) DenyUpdate(keys ...string) FieldPolicy {
	return p.withUpdates(keys, func(a FieldAccess) FieldAccess {
		a.Update = false
		return a
	})
}

// Intersect returns a policy granting an operation on a field only when both p and other grant it.
func (p FieldPolicy) Intersect(other FieldPolicy) FieldPolicy {
	out := FieldPolicy{base: intersectFieldAccess(p.base, other.base)}
	if len(p.fields) == 0 && len(other.fields) == 0 {
		return out
	}
	out.fields = make(map[string]FieldAccess, len(p.fields)+len(other.fields))
	for key := range p.fields {
		out.fields[key] = intersectFieldAccess(p.Access(key), other.Access(key))
	}
	for key := range other.fields {
		if _, done := out.fields[key]; done {
			continue
		}
		out.fields[key] = intersectFieldAccess(p.Access(key), other.Access(key))
	}
	return out
}
