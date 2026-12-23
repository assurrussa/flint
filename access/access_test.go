package access_test

import (
	"errors"
	"testing"

	"github.com/assurrussa/flint/access"
)

func TestModuleAndConstants(t *testing.T) {
	t.Parallel()
	mod := access.Module(access.Config{Headless: true})
	if mod.ID == "" {
		t.Fatal("expected non-empty access module ID")
	}
	if access.Manage == "" || access.Preview == "" || access.AppearanceUpdate == "" {
		t.Fatal("expected non-empty permission constants")
	}
	if access.Deny == access.All || access.All == access.Scopes {
		t.Fatal("expected distinct decision modes")
	}
	if errors.Is(access.ErrDenied, access.ErrUnavailable) || errors.Is(access.ErrLastManager, access.ErrLastSuperuser) {
		t.Fatal("expected distinct sentinel errors")
	}
}
