package adminauth_test

import (
	"net/http"
	"testing"

	"github.com/assurrussa/flint/internal/modules/adminauth"
)

func TestHostLoginStillValidatesReturnDocuments(t *testing.T) {
	service := adminauth.New(adminauth.Config{BasePath: "/staff"}, adminauth.HostHooks{})
	h := service.Handler(nil, []adminauth.ReturnRoute{
		{Method: http.MethodGet, Path: "/orders/{id}", Page: "Orders/Show"},
		{Method: http.MethodGet, Path: "/orders/file"},
		{Method: http.MethodPost, Path: "/publish", Page: "Orders/Publish"},
	}, nil, false)
	const safe = "/staff/orders/12?sort=-date#details"
	if got := h.Target(safe); got != safe {
		t.Fatalf("safe document target = %q, want %q", got, safe)
	}
	for _, path := range []string{"/admin/orders/12", "/staff/orders/file", "/staff/publish", "/staff/orders/12?token=secret"} {
		if target := h.Target(path); target != "" {
			t.Errorf("unexpected return target %q for %q", target, path)
		}
	}
}
