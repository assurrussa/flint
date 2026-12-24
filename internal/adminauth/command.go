package adminauth

import (
	"context"
	"errors"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	emailArgName             = "EMAIL"
	passwordPrompt           = "Administrator password"
	confirmationPrompt       = "Repeat the administrator password"
	accountEmailField        = "email"
	accountPasswordHashField = "password_hash"
	minPasswordRunes         = 12
)

type createCommand struct {
	prefix    string
	provision func(context.Context, string, string) error
}

// CreateCommand returns the provisioning command for this Flint installation.
func CreateCommand(prefix string) laravel.Command {
	return FirstAdminCommand(prefix, insertAdminAccount)
}

// FirstAdminCommand accepts the host's atomic account and owner provisioning operation.
func FirstAdminCommand(prefix string, provision func(context.Context, string, string) error) laravel.Command {
	return &createCommand{prefix: prefix, provision: provision}
}

func (*createCommand) Name() string { return "flint:admin:create" }

func (*createCommand) Description() string { return "Create an independent Flint administrator." }

func (*createCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: emailArgName, Description: "The administrator's email address", Required: true}}
}

func (cmd *createCommand) Run(ctx context.Context, output *console.Console) error {
	email, valid := canonicalEmail(output.Args[0])
	if !valid {
		return errors.New("enter a valid administrator email address")
	}

	password, err := PromptAdminPassword(ctx, output)
	if err != nil {
		return err
	}
	_, digest, err := PrepareAdminCredentials(ctx, email, password)
	if err != nil {
		return err
	}

	ctx = panelstore.WithPrefix(ctx, cmd.prefix)
	if err := cmd.provision(ctx, email, digest); err != nil {
		return fmt.Errorf("flint: create administrator: %w", err)
	}
	output.Line("Created a Flint administrator.")
	return nil
}

func insertAdminAccount(ctx context.Context, email, digest string) error {
	table := db.Table(panelstore.Table(ctx, panelstore.AdminAccounts)).On(db.From(ctx).Writer())
	err := table.Insert(ctx, db.Values{accountEmailField: email, accountPasswordHashField: digest})
	if db.IsUniqueViolation(err) {
		return errors.New("a Flint administrator already uses this email address")
	}
	return err
}
