//nolint:testpackage // Exercise private form descriptions before they are handed to the client.
package adminauth

import (
	"strings"
	"testing"
)

func TestNewPasswordGuidance(t *testing.T) {
	b := guestScreenBuilder{lang: "ru"}
	want := "Используйте не менее 12 символов и не более 72 байт."
	if b.password(accountPasswordField, "Password").Hint != want || b.password(securityConfirmField, "Confirm password").Hint != "" {
		t.Fatal("the new password field alone should describe both limits")
	}
	view := securityAccountView(accountSecurityState{Section: securitySectionName}, "ru")
	count := 0
	for _, section := range view.Sections {
		for _, input := range section.Inputs {
			if input.Hint != "" {
				count++
				if input.Name != accountPasswordField || input.Hint != want {
					t.Fatalf("unexpected guidance for %s", input.Name)
				}
			}
		}
	}
	if count != 1 {
		t.Fatalf("expected one new password hint, got %d", count)
	}
}

func TestNewPasswordIssue(t *testing.T) {
	limit := strings.Repeat("Ф", 36)
	if passwordIssue(limit, limit) != "" || passwordIssue(limit+"x", limit+"x") != lengthRequirementHint {
		t.Fatal("the upper limit is measured in UTF-8 bytes")
	}
	short := strings.Repeat("Ф", 11)
	if passwordIssue(short, short) != lengthRequirementHint || passwordIssue(limit, short) != "Passwords do not match." {
		t.Fatal("show a distinct message for mismatches and short passwords")
	}
}
