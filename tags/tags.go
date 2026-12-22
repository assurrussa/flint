// Package tags implements optional creation for multiple-choice controls.
// The host owns its catalog, permissions, unique constraints and draft storage.
package tags

import (
	"context"
	"crypto/rand"
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/resource"
)

// Mode selects when the host creates the permanent option.
type Mode string

const (
	OnSave    Mode = "save"
	OnEnter   Mode = "enter"
	Temporary Mode = "temporary"
	// Reserve only this namespace on explicitly creation-enabled selectors.
	pending   = "~flint:new:"
	temporary = "~flint:temp:"
)

// Target is derived from the authorized resource and form, never a browser-supplied scope.
type Target struct {
	Resource, Record, Field string
}

// Key isolates pending choices between users, tenants, fields, records and drafts.
// Store the entire key, or a collision-resistant digest of all its fields.
type Key struct {
	Target
	Actor, Partition, Scope, Draft string
}

// Creator authorizes creation and resolves a normalized label to a visible catalog ID.
// Authorize returns a nonempty business partition, or resource.ErrForbidden.
// Create must use the transaction in ctx and atomically deduplicate within that partition.
type Creator interface {
	Authorize(ctx context.Context, target Target) (string, error)
	Create(ctx context.Context, key Key, name string) (resource.Choice, error)
}

// Drafts is only required for temporary choices. Keep must issue an opaque, unique token.
// Take checks the full key and expiry, consumes the token within the caller's transaction
// and returns the label. Rollback must leave it available. Discard is idempotent.
// The host also expires orphaned drafts (closed tabs, loss of network or permissions).
type Drafts interface {
	Creator
	Keep(ctx context.Context, key Key, name string) (string, error)
	Take(ctx context.Context, key Key, token string) (string, error)
	Discard(ctx context.Context, key Key, token string) error
}

// Policy is configured per field. Zero means creation is disabled.
type Policy struct {
	Mode    Mode
	Creator Creator
}

// Validate rejects incomplete policies before serving the form.
func (p Policy) Validate() error {
	if p.Creator != nil {
		switch p.Mode {
		case OnSave, OnEnter:
			return nil
		case Temporary:
			if _, ok := p.Creator.(Drafts); ok {
				return nil
			}
		}
	}
	return errors.New("tag creation requires a creator and a matching mode or temporary store")
}

// Request is a create operation (Name) or a cancellation (Discard).
type Request struct {
	Field   string `json:"field"`
	Name    string `json:"name"`
	Draft   string `json:"draft"`
	Discard string `json:"discard"`
}

// Session binds a policy to a server-authorized target for one request.
type Session struct {
	policy Policy
	key    Key
}

// Open rechecks the host's right to create. Existing IDs are authorized separately
// by the host's read scope and attachment rules and do not require this grant.
func (p Policy) Open(ctx context.Context, target Target) (Session, error) {
	actor, ok := panel.PrincipalFrom(ctx)
	partition, configured := panelstore.Partition(ctx)
	if !ok || !actor.Valid() || !accesscheck.AllowsMutation(ctx) || configured && partition == "" ||
		target.Resource == "" || target.Field == "" || p.Validate() != nil {
		return Session{}, resource.ErrForbidden
	}
	scope, err := p.Creator.Authorize(ctx, target)
	if err != nil {
		return Session{}, err
	}
	if strings.TrimSpace(scope) == "" {
		return Session{}, resource.ErrForbidden
	}
	return Session{policy: p, key: Key{
		Target: target, Actor: panel.PreferenceKey(actor),
		Partition: panelstore.Table(ctx, "") + "\x00" + partition, Scope: scope,
	}}, nil
}

var opaque = regexp.MustCompile("^[A-Za-z0-9_-]{16,128}$")

// NewDraft issues a fresh identifier for each rendered temporary control.
func NewDraft() string { return rand.Text() }

func validLabel(name string) bool {
	return name != "" && utf8.ValidString(name) && utf8.RuneCountInString(name) <= 100 &&
		strings.IndexFunc(name, unicode.IsControl) == -1
}

// Apply creates an immediate option, or keeps/discards a private option. The host
// wraps this in a transaction and checks the returned catalog ID against its scope.
func (s Session) Apply(ctx context.Context, request Request) (resource.Choice, error) {
	var empty resource.Choice
	if !db.InTransaction(ctx) || s.key.Field == "" || request.Field != s.key.Field {
		return empty, resource.ErrForbidden
	}
	name := strings.TrimSpace(request.Name)
	switch s.policy.Mode {
	case OnEnter:
		if request.Draft != "" || request.Discard != "" || !validLabel(name) {
			return empty, resource.ErrInvalidQuery
		}
		return s.policy.Creator.Create(ctx, s.key, name)
	case Temporary:
		if !opaque.MatchString(request.Draft) {
			return empty, resource.ErrInvalidQuery
		}
		s.key.Draft = request.Draft
		drafts, ok := s.policy.Creator.(Drafts)
		if !ok {
			return empty, resource.ErrForbidden
		}
		if request.Discard != "" {
			if name != "" || !opaque.MatchString(request.Discard) {
				return empty, resource.ErrInvalidQuery
			}
			return empty, drafts.Discard(ctx, s.key, request.Discard)
		}
		if !validLabel(name) {
			return empty, resource.ErrInvalidQuery
		}
		token, err := drafts.Keep(ctx, s.key, name)
		if err != nil {
			return empty, err
		}
		if !opaque.MatchString(token) {
			return empty, resource.ErrInvalidQuery
		}
		return resource.Choice{Value: temporary + s.key.Draft + ":" + token, Label: name}, nil
	default:
		return empty, resource.ErrForbidden
	}
}

// Pending reports whether a value needs server resolution on save.
func Pending(id string) bool {
	return strings.HasPrefix(id, pending) || strings.HasPrefix(id, temporary)
}

// Resolve converts pending choices to real IDs in the parent write transaction.
// A preview validates the wire format, omits pending IDs, and never creates data.
// The caller must still scope, validate and authorize every resolved ID.
func (p Policy) Resolve(ctx, authority context.Context, target Target, ids []string, saving bool) ([]string, error) {
	result := make([]string, 0, len(ids))
	var session Session
	invalid := &resource.ValidationError{Fields: map[string]string{target.Field: "Invalid choice."}}
	for _, id := range ids {
		if !Pending(id) {
			result = append(result, id)
			continue
		}
		if session.key.Field == "" {
			var err error
			session, err = p.Open(authority, target)
			if err != nil {
				return nil, err
			}
		}
		if saving && !db.InTransaction(ctx) {
			return nil, resource.ErrForbidden
		}
		key, name, err := session.label(ctx, id, saving, invalid)
		if err != nil {
			return nil, err
		}
		if !saving {
			continue
		}
		option, err := p.Creator.Create(ctx, key, name)
		if err != nil {
			return nil, err
		}
		if option.Value == "" || Pending(option.Value) {
			return nil, invalid
		}
		result = append(result, option.Value)
	}
	return result, nil
}

func (s Session) label(ctx context.Context, id string, saving bool, invalid error) (Key, string, error) {
	key := s.key
	switch s.policy.Mode {
	case OnSave:
		value, ok := strings.CutPrefix(id, pending)
		name := strings.TrimSpace(value)
		if !ok || !validLabel(name) {
			return key, "", invalid
		}
		return key, name, nil
	case Temporary:
		value, ok := strings.CutPrefix(id, temporary)
		draft, token, split := strings.Cut(value, ":")
		if !ok || !split || !opaque.MatchString(draft) || !opaque.MatchString(token) {
			return key, "", invalid
		}
		if !saving {
			return key, "", nil
		}
		store, ok := s.policy.Creator.(Drafts)
		if !ok {
			return key, "", resource.ErrForbidden
		}
		key.Draft = draft
		name, err := store.Take(ctx, key, token)
		if err != nil {
			return key, "", err
		}
		if !validLabel(name) {
			return key, "", invalid
		}
		return key, name, nil
	default:
		return key, "", invalid
	}
}
