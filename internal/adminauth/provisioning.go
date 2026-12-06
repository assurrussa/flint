package adminauth

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"go.laravel.com/console"
	"go.laravel.com/hash"
)

// NormalizeAdminEmail canonicalizes an independent account address.
func NormalizeAdminEmail(raw string) (string, bool) { return canonicalEmail(raw) }

// PrepareAdminCredentials applies the account policy and hashes its password.
func PrepareAdminCredentials(ctx context.Context, rawEmail, password string) (email, digest string, err error) {
	email, valid := NormalizeAdminEmail(rawEmail)
	if !valid {
		return "", "", errors.New("enter a valid administrator email address")
	}
	if err := CheckProvisioningPassword(password); err != nil {
		return "", "", err
	}
	digest, err = hash.Make(ctx, password)
	return email, digest, err
}

// PromptAdminPassword reads a confirmed administrator password without echo.
func PromptAdminPassword(ctx context.Context, output *console.Console) (string, error) {
	password, err := output.Secret(ctx, passwordPrompt, console.Required())
	if err != nil {
		return "", err
	}
	if err := CheckProvisioningPassword(password); err != nil {
		return "", err
	}
	confirmation, err := output.Secret(ctx, confirmationPrompt, console.Required())
	if err != nil {
		return "", err
	}
	if confirmation != password {
		return "", errors.New("the passwords do not match")
	}
	return password, nil
}

// CheckProvisioningPassword validates a proposed independent-account password.
func CheckProvisioningPassword(password string) error {
	if utf8.RuneCountInString(password) < minPasswordRunes || len(password) > hash.MaxBytes {
		return fmt.Errorf("the password must contain at least %d characters and at most %d bytes", minPasswordRunes, hash.MaxBytes)
	}
	return nil
}

// InvitationProof issues a proof bound to the installation and opaque invite ID.
func InvitationProof(ctx context.Context, prefix, id string) (string, error) {
	return digest(ctx, "admin-invitation", prefix, id)
}

func ValidInvitationProof(ctx context.Context, prefix, id, proof string) bool {
	return len(proof) == 64 && matches(ctx, "admin-invitation", prefix, id, proof)
}
