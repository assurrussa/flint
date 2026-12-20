// Package panelstore names the tables owned by one Flint installation.
package panelstore

import (
	"context"
	"fmt"
	"regexp"
)

const (
	DefaultPrefix = "flint_"

	Workspace         = "workspace"
	ProjectAppearance = "appearance"
	PersonalTheme     = "user_appearance"
	Locale            = "user_locale"
	AdminAccounts     = "admin_accounts"
	AdminSessions     = "admin_sessions"
	AccessGeneration  = "rbac_gen"
	AdminEmailIndex   = "admin_email_uq"
	AdminExpiryIndex  = "admin_exp_idx"
	ImportResults     = "import_results"
	ImportExpiryIndex = "import_exp_idx"

	maxIdentifierBytes = 63
)

var prefixPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

type prefixKey struct{}

// ValidatePrefix checks every built-in table and its longest generated name.
// PostgreSQL generates the primary key constraint by appending "_pkey".
func ValidatePrefix(prefix string) error {
	if !prefixPattern.MatchString(prefix) {
		return fmt.Errorf("flint: invalid table prefix %q", prefix)
	}
	names := []string{
		Workspace, ProjectAppearance, PersonalTheme, Locale, AdminAccounts, AdminSessions, ImportResults,
		"admin_factor", "admin_codes", "admin_proofs", "admin_spent", "admin_audit", "admin_outbox",
		"admin_sso_link", "admin_sso_links", "admin_sso_keys", "admin_mail_cap", "admin_invites",
	}
	for _, name := range names {
		if len(prefix)+len(name)+len("_pkey") > maxIdentifierBytes {
			return fmt.Errorf("flint: table prefix %q exceeds the identifier limit for %s", prefix, name)
		}
	}
	for _, name := range []string{AdminEmailIndex, AdminExpiryIndex, ImportExpiryIndex, "mail_budget_exp_idx"} {
		if len(prefix)+len(name) > maxIdentifierBytes {
			return fmt.Errorf("flint: table prefix %q exceeds the identifier limit for %s", prefix, name)
		}
	}
	return nil
}

// WithPrefix binds the validated installation prefix to a request or migration.
func WithPrefix(ctx context.Context, prefix string) context.Context {
	return context.WithValue(ctx, prefixKey{}, prefix)
}

type partitionKey struct{}

// WithPartition binds a request to the host's trusted data partition.
func WithPartition(ctx context.Context, partition string) context.Context {
	return context.WithValue(ctx, partitionKey{}, partition)
}

// Partition distinguishes an unconfigured scope from a failed resolution
// (an explicitly bound empty partition).
func Partition(ctx context.Context) (string, bool) {
	partition, configured := ctx.Value(partitionKey{}).(string)
	return partition, configured
}

// Table returns the physical name for a Flint table suffix.
func Table(ctx context.Context, name string) string {
	prefix, ok := ctx.Value(prefixKey{}).(string)
	if !ok {
		prefix = DefaultPrefix
	}
	return prefix + name
}
