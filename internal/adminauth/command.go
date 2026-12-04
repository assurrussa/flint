package adminauth

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/hash"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	passwordPrompt     = "Administrator password"
	confirmationPrompt = "Repeat the administrator password"
	minPasswordRunes   = 12
)

type createCommand struct {
	prefix string
}

// CreateCommand returns the provisioning command for this Flint installation.
func CreateCommand(prefix string) laravel.Command { return &createCommand{prefix: prefix} }

func (*createCommand) Name() string { return "flint:admin:create" }

func (*createCommand) Description() string { return "Create an independent Flint administrator." }

func (*createCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "EMAIL", Description: "The administrator's email address", Required: true}}
}

func (cmd *createCommand) Run(ctx context.Context, output *console.Console) error {
	email, valid := canonicalEmail(output.Args[0])
	if !valid {
		return errors.New("enter a valid administrator email address")
	}

	password, err := output.Secret(ctx, passwordPrompt, console.Required())
	if err != nil {
		return err
	}
	if utf8.RuneCountInString(password) < minPasswordRunes || len(password) > hash.MaxBytes {
		return fmt.Errorf("the password must contain at least %d characters and at most %d bytes", minPasswordRunes, hash.MaxBytes)
	}

	confirmation, err := output.Secret(ctx, confirmationPrompt, console.Required())
	if err != nil {
		return err
	}
	if confirmation != password {
		return errors.New("the passwords do not match")
	}

	digest, err := hash.Make(ctx, password)
	if err != nil {
		return err
	}

	ctx = panelstore.WithPrefix(ctx, cmd.prefix)
	table := db.Table(panelstore.Table(ctx, panelstore.AdminAccounts)).On(db.Writer(ctx))
	err = table.Insert(ctx, db.Values{"email": email, "password_hash": digest})
	if db.IsUniqueViolation(err) {
		return errors.New("a Flint administrator already uses this email address")
	}
	if err != nil {
		return fmt.Errorf("flint: create administrator: %w", err)
	}

	output.Line("Created a Flint administrator.")
	return nil
}
