package flint_test

import (
	"context"
	"errors"
	"testing"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

type vhArticle struct {
	Title    string `json:"title"`
	Slug     string `json:"slug"`
	MinPrice int    `json:"minPrice"`
	MaxPrice int    `json:"maxPrice"`
}

type vhStaticForm struct {
	Title string `json:"title"`
	Slug  string `json:"slug"`
}

func (f *vhStaticForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required),
		rule.Field(&f.Slug, rule.Required),
	)
}

type vhCtxForm struct {
	Title string `json:"title"`
}

type vhCtxKey struct{}

func (f *vhCtxForm) Rules(ctx context.Context) (validation.Rules, error) {
	if allow, _ := ctx.Value(vhCtxKey{}).(bool); !allow {
		return validation.Rules{}, errors.New("rules denied")
	}
	return validation.For(f,
		rule.Field(&f.Title, rule.Required),
	), nil
}

func TestValidationHelpersFormAndRules(t *testing.T) {
	t.Parallel()

	// Static Rules() DTO.
	checkStatic := flint.ValidateForm(func(a vhArticle) vhStaticForm {
		return vhStaticForm{Title: a.Title, Slug: a.Slug}
	})
	errs, err := checkStatic(t.Context(), vhArticle{})
	if err != nil {
		t.Fatalf("ValidateForm static error: %v", err)
	}
	if len(errs.Messages("title")) == 0 || len(errs.Messages("slug")) == 0 {
		t.Fatalf("expected title and slug errors, got %+v", errs)
	}
	if errs, err := checkStatic(t.Context(), vhArticle{Title: "Hi", Slug: "hi"}); err != nil || len(errs) != 0 {
		t.Fatalf("expected valid form, got %v, %+v", err, errs)
	}

	// Context-aware Rules(context.Context) (validation.Rules, error) DTO.
	checkCtx := flint.ValidateForm(func(a vhArticle) vhCtxForm {
		return vhCtxForm{Title: a.Title}
	})
	if _, err := checkCtx(t.Context(), vhArticle{}); err == nil {
		t.Fatal("expected context rule resolver error")
	}
	okCtx := context.WithValue(t.Context(), vhCtxKey{}, true)
	errs, err = checkCtx(okCtx, vhArticle{})
	if err != nil || len(errs.Messages("title")) == 0 {
		t.Fatalf("expected title error with context resolver, got %v, %+v", err, errs)
	}

	// ValidateRules directly on model.
	checkRules := flint.ValidateRules(func(a *vhArticle) []validation.FieldRules {
		return []validation.FieldRules{
			rule.Field(&a.Title, rule.Required),
		}
	})
	errs, err = checkRules(t.Context(), vhArticle{})
	if err != nil || len(errs.Messages("title")) == 0 {
		t.Fatalf("ValidateRules expected title error, got %v, %+v", err, errs)
	}
}

func TestValidationHelpersPatchAndDeleteDenied(t *testing.T) {
	t.Parallel()

	check := flint.UpdateCheck[vhArticle]{
		Original:  vhArticle{Title: "Old", Slug: "", MinPrice: 10, MaxPrice: 20},
		Candidate: vhArticle{Title: "New", Slug: "", MinPrice: 10, MaxPrice: 20},
		Changed:   map[string]bool{"title": true},
		IsPatch:   true,
	}
	if !check.Touched("title") || !check.Touched("slug", "title") || check.Touched("slug") {
		t.Fatal("UpdateCheck.Touched returned unexpected result")
	}

	patchForm := flint.ValidatePatchForm(func(c flint.UpdateCheck[vhArticle]) (vhStaticForm, error) {
		return vhStaticForm{Title: c.Candidate.Title, Slug: c.Candidate.Slug}, nil
	})
	// Patch touching only title ignores untouched empty slug.
	if errs, err := patchForm(t.Context(), check); err != nil || len(errs) != 0 {
		t.Fatalf("patchForm with IsPatch=true should ignore untouched slug, got %v, %+v", err, errs)
	}
	// Full update checks slug as well.
	full := check
	full.IsPatch = false
	errs, err := patchForm(t.Context(), full)
	if err != nil || len(errs.Messages("slug")) == 0 {
		t.Fatalf("patchForm with IsPatch=false must report slug error, got %v, %+v", err, errs)
	}

	// ValidatePatchRules filters untouched fields while preserving full candidate values.
	patchRules := flint.ValidatePatchRules(func(_ flint.UpdateCheck[vhArticle], a *vhArticle) ([]validation.FieldRules, error) {
		return []validation.FieldRules{
			rule.Field(&a.Title, rule.Required),
			rule.Field(&a.Slug, rule.Required),
		}, nil
	})
	if errs, err := patchRules(t.Context(), check); err != nil || len(errs) != 0 {
		t.Fatalf("patchRules with IsPatch=true should ignore untouched slug, got %v, %+v", err, errs)
	}
	if errs, err := patchRules(t.Context(), full); err != nil || len(errs.Messages("slug")) == 0 {
		t.Fatalf("patchRules with IsPatch=false must report slug error, got %v, %+v", err, errs)
	}

	// DeleteDenied produces a _form ValidationError.
	var ve *resource.ValidationError
	if !errors.As(flint.DeleteDenied("  Has linked items.  "), &ve) || ve.Fields["_form"] != "Has linked items." {
		t.Fatalf("unexpected DeleteDenied result: %+v", ve)
	}
	if !errors.As(flint.DeleteDenied(""), &ve) || ve.Fields["_form"] != "Delete denied." {
		t.Fatalf("unexpected blank DeleteDenied result: %+v", ve)
	}
}

type VHMeta struct {
	City string `json:"city"`
	Zip  string `json:"zip"`
}

type vhEmbedAddress struct {
	VHMeta
}

type vhCustomer struct {
	Name    string         `json:"name"`
	Address vhEmbedAddress `db:",embed" json:"address"`
}

func (f *vhCustomer) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required),
		rule.Field(&f.Address.City, rule.Required),
		rule.Field(&f.Address.Zip, rule.Required),
	)
}

func TestValidationHelpersAnonymousEmbedInsideNamedEmbed(t *testing.T) {
	t.Parallel()

	check := flint.UpdateCheck[vhCustomer]{
		Original:  vhCustomer{Name: "Acme"},
		Candidate: vhCustomer{Name: "Acme", Address: vhEmbedAddress{VHMeta: VHMeta{City: "Paris"}}},
		Changed:   map[string]bool{"address.city": true},
		IsPatch:   true,
	}
	patchForm := flint.ValidatePatchForm(func(c flint.UpdateCheck[vhCustomer]) (vhCustomer, error) {
		return c.Candidate, nil
	})
	// Only address.city is touched; untouched Name and address.zip must be ignored.
	if errs, err := patchForm(t.Context(), check); err != nil || len(errs) != 0 {
		t.Fatalf("expected untouched anonymous embed fields to be ignored, got %v, %+v", err, errs)
	}
	// Clearing the touched nested field must trigger validation on address.city (or city).
	check.Candidate.Address.City = ""
	errs, err := patchForm(t.Context(), check)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(errs.Messages("address.city")) == 0 && len(errs.Messages("city")) == 0 {
		t.Fatalf("expected error on touched nested address.city, got %+v", errs)
	}
	if len(errs.Messages("name")) != 0 || len(errs.Messages("address.zip")) != 0 {
		t.Fatalf("unexpected errors on untouched fields: %+v", errs)
	}
}
