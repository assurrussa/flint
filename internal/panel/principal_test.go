package panel_test

import (
	"context"
	"strings"
	"testing"

	"github.com/assurrussa/flint/internal/panel"
)

func TestPreferenceKeyVectors(t *testing.T) {
	tests := []struct {
		principal panel.Principal
		key       string
	}{
		{panel.Principal{}, ""},
		{
			panel.Principal{Namespace: panel.LaravelNamespace, Subject: "42"},
			"73475cb40a568e8da8a045ced110137e159f890ac4da883b6b17dc651b3a8049",
		},
		{
			panel.Principal{Namespace: "staff", Subject: "42"},
			"p147k53uwhsagcqrafh2knhsmcp37sfgqmug3bdpw6nxb3x475na5q",
		},
		{
			panel.Principal{Namespace: "staff", Subject: "ю:42"},
			"p17zzyok3dz7rjuyhubdbo3k3wgjwxr5wzddybzfkbfd34iaeu2wea",
		},
	}

	for _, test := range tests {
		if got := panel.PreferenceKey(test.principal); got != test.key {
			t.Errorf("panel.PreferenceKey(%+v) = %q, want %q", test.principal, got, test.key)
		}
	}
}

func TestValidateExternalPrincipal(t *testing.T) {
	tests := []struct {
		principal panel.Principal
		valid     bool
	}{
		{panel.Principal{Namespace: "identity-1.eu_dev", Subject: " ю:42 "}, true},
		{panel.Principal{Namespace: strings.Repeat("a", 128), Subject: strings.Repeat("ю", 2048)}, true},
		{panel.Principal{Namespace: "laravel", Subject: "42"}, false},
		{panel.Principal{Namespace: "flint-admin", Subject: "42"}, false},
		{panel.Principal{Namespace: "", Subject: "42"}, false},
		{panel.Principal{Namespace: "A", Subject: "42"}, false},
		{panel.Principal{Namespace: "staff:europe", Subject: "42"}, false},
		{panel.Principal{Namespace: "staff", Subject: " \t\n"}, false},
		{panel.Principal{Namespace: strings.Repeat("a", 129), Subject: "42"}, false},
		{panel.Principal{Namespace: "staff", Subject: strings.Repeat("ю", 2049)}, false},
	}

	for _, test := range tests {
		if got := test.principal.ValidExternal(); got != test.valid {
			t.Errorf("valid(%q, %d subject bytes) = %v, want %v", test.principal.Namespace, len(test.principal.Subject), got, test.valid)
		}
	}
}

func TestPrincipalContext(t *testing.T) {
	principal := panel.Principal{Namespace: "staff", Subject: "42"}
	ctx := panel.WithPrincipal(t.Context(), principal)
	checkPrincipal(t, ctx, principal, true)
	checkPrincipal(t, panel.WithPrincipal(ctx, panel.Principal{}), panel.Principal{}, false)
	checkPrincipal(t, t.Context(), panel.Principal{}, false)
}

func checkPrincipal(t *testing.T, ctx context.Context, want panel.Principal, present bool) {
	t.Helper()
	if got, ok := panel.PrincipalFrom(ctx); got != want || ok != present {
		t.Fatalf("panel.PrincipalFrom(ctx) = %+v, %v, want %+v, %v", got, ok, want, present)
	}
}
