package adminauth_test

import (
	"testing"

	"github.com/assurrussa/flint/adminauth"
)

func TestModuleAndConstants(t *testing.T) {
	t.Parallel()
	providers := []adminauth.SocialProvider{{Driver: "github", Label: "GitHub"}}
	mod := adminauth.Module(adminauth.Config{SocialProviders: providers})
	providers[0].Label = "mutated"
	if mod.ID != adminauth.ModuleID {
		t.Fatalf("module ID = %q, want %q", mod.ID, adminauth.ModuleID)
	}
	if adminauth.SSOCallback == "" {
		t.Fatal("expected non-empty SSOCallback path")
	}
	if adminauth.MFAOff == adminauth.MFARequired || adminauth.EmailVerificationOff == adminauth.EmailVerificationRequired {
		t.Fatal("expected distinct policy constants")
	}
}
