package adminauth

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/panelstore"
)

// AccountSummary is the public, non-secret CLI representation of an independent administrator.
type AccountSummary struct {
	ID          int64  `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName,omitempty"`
	MFA         string `json:"mfa"`
	Trashed     bool   `json:"trashed"`
}

// ListAccounts returns independent administrator summaries ordered by ID without exposing secrets.
func ListAccounts(ctx context.Context, includeTrashed bool) ([]AccountSummary, error) {
	table := panelstore.Table(ctx, panelstore.AdminAccounts)
	writer := db.From(ctx).Writer()

	active, err := db.Table(table).On(writer).
		Select("id", "email", "display_name", "security_version", emailRequiredField, verifiedEmailField).
		WhereNull("deleted_at").OrderBy("id").Get[Account](ctx)
	if err != nil {
		return nil, fmt.Errorf("flint: list administrators: %w", err)
	}

	var trashed []Account
	if includeTrashed {
		trashed, err = db.Table(table).On(writer).
			Select("id", "email", "display_name", "security_version", emailRequiredField, verifiedEmailField).
			WhereNotNull("deleted_at").OrderBy("id").Get[Account](ctx)
		if err != nil {
			return nil, fmt.Errorf("flint: list trashed administrators: %w", err)
		}
	}

	factors, err := securityTableQuery(ctx, AdminFactors).Select(accountIDField, "kind").Get[Factor](ctx)
	if err != nil {
		return nil, fmt.Errorf("flint: load administrator factors: %w", err)
	}
	factorByID := make(map[int64]string, len(factors))
	for _, f := range factors {
		factorByID[f.AccountID] = f.Kind
	}

	summaries := make([]AccountSummary, 0, len(active)+len(trashed))
	appendRows := func(rows []Account, isTrashed bool) {
		for _, acc := range rows {
			mfa := factorByID[acc.ID]
			if mfa == "" {
				mfa = "none"
			}
			summaries = append(summaries, AccountSummary{
				ID:          acc.ID,
				Email:       acc.Email,
				DisplayName: acc.DisplayName,
				MFA:         mfa,
				Trashed:     isTrashed,
			})
		}
	}
	appendRows(active, false)
	appendRows(trashed, true)
	return summaries, nil
}

// ResetMFA removes all MFA factors and recovery codes for account, bumps security_version
// to revoke active sessions, and logs an audited CLI recovery event.
func ResetMFA(ctx context.Context, s Settings, account Account) error {
	ctx = WithOperation(ctx)
	err := accountSecurityUpdate(ctx, account, func(tx context.Context) error {
		if _, err := securityTableQuery(tx, AdminFactors).WhereEq(accountIDField, account.ID).Delete(tx); err != nil {
			return err
		}
		if _, err := securityTableQuery(tx, AdminCodes).WhereEq(accountIDField, account.ID).Delete(tx); err != nil {
			return err
		}
		if err := bumpVersion(tx, account, db.Values{}); err != nil {
			return err
		}
		return changed(tx, s, account, "mfa_reset_cli")
	})
	if err == nil {
		LogSecurity(ctx, "mfa_reset_cli", "accepted")
	}
	return err
}

type listCommand struct {
	prefix  string
	trashed bool
	jsonOut bool
}

// ListCommand returns the flint:admin:list CLI command.
func ListCommand(prefix string) laravel.Command {
	return &listCommand{prefix: prefix}
}

func (*listCommand) Name() string { return "flint:admin:list" }

func (*listCommand) Description() string {
	return "List independent Flint administrator accounts and their MFA status."
}

func (c *listCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&c.trashed, "trashed", false, "Include soft-deleted administrator accounts")
	flags.BoolVar(&c.jsonOut, "json", false, "Emit JSON output")
}

func (c *listCommand) Run(ctx context.Context, out *console.Console) error {
	ctx = panelstore.WithPrefix(ctx, c.prefix)
	accounts, err := ListAccounts(ctx, c.trashed)
	if err != nil {
		return err
	}
	if c.jsonOut {
		encoded, err := json.MarshalIndent(accounts, "", "  ")
		if err != nil {
			return err
		}
		out.Line(string(encoded))
		return nil
	}
	if len(accounts) == 0 {
		out.Line("No Flint administrators found.")
		return nil
	}
	for _, acc := range accounts {
		status := "active"
		if acc.Trashed {
			status = "trashed"
		}
		name := ""
		if acc.DisplayName != "" {
			name = " (" + acc.DisplayName + ")"
		}
		out.Line(fmt.Sprintf("#%d  %s%s  mfa=%s  status=%s", acc.ID, acc.Email, name, acc.MFA, status))
	}
	return nil
}

type mfaResetCommand struct {
	prefix   string
	settings Settings
	force    bool
}

// MFAResetCommand returns the flint:admin:mfa:reset emergency CLI recovery command.
func MFAResetCommand(prefix string, s Settings) laravel.Command {
	return &mfaResetCommand{prefix: prefix, settings: s}
}

func (*mfaResetCommand) Name() string { return "flint:admin:mfa:reset" }

func (*mfaResetCommand) Description() string {
	return "Reset an independent administrator's MFA factors and revoke active sessions."
}

func (*mfaResetCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: emailArgName, Description: "The administrator's email address", Required: true}}
}

func (c *mfaResetCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&c.force, "force", false, "Reset MFA without interactive confirmation")
}

func (c *mfaResetCommand) Run(ctx context.Context, out *console.Console) error {
	ctx = panelstore.WithPrefix(ctx, c.prefix)
	account, err := FindEmail(ctx, out.Args[0])
	if err != nil {
		return errors.New("no matching administrator or the database is unavailable")
	}
	if !c.force {
		answer, err := out.Ask(ctx, fmt.Sprintf("Reset MFA and revoke all sessions for %s? (yes/no)", account.Email))
		if err != nil || strings.ToLower(strings.TrimSpace(answer)) != "yes" {
			return errors.New("aborted MFA reset; pass --force or confirm with 'yes'")
		}
	}
	if err := ResetMFA(ctx, c.settings, account); err != nil {
		return err
	}
	out.Line("Reset MFA factors and recovery codes, and revoked active Flint sessions for " + account.Email + ".")
	return nil
}
