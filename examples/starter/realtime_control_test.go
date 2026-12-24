//go:build uploadcontrol

package main

import (
	"os"
	"testing"
)

// This negative control must fail at the same assertion that protects logout.
func TestExternalUploadRevocationControl(t *testing.T) {
	t.Parallel()
	playwright := os.Getenv("FLINT_PLAYWRIGHT_PACKAGE")
	if playwright == "" || os.Getenv("FLINT_TEST_UPLOAD_GATEWAY_BIN") == "" {
		t.Fatal("set FLINT_PLAYWRIGHT_PACKAGE and FLINT_TEST_UPLOAD_GATEWAY_BIN")
	}
	checkVideoAfterSignIn(t, "react", playwright, "products", "external/revoked-control", nil)
}
