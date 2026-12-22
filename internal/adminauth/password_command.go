package adminauth

import (
	"context"
	"errors"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/assurrussa/flint/internal/panelstore"
)

type passwordCommand struct {
	prefix   string
	settings Settings
}

func PasswordCommand(prefix string, s Settings) laravel.Command {
	return &passwordCommand{prefix: prefix, settings: s}
}

func (*passwordCommand) Name() string { return "flint:admin:password" }

func (*passwordCommand) Description() string {
	return "Replace an independent administrator's password and revoke their sessions."
}

func (*passwordCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: emailArgName, Description: "The administrator's current email address", Required: true}}
}

func (c *passwordCommand) Run(ctx context.Context, out *console.Console) error {
	ctx = panelstore.WithPrefix(ctx, c.prefix)
	account, err := FindEmail(ctx, out.Args[0])
	if err != nil {
		return errors.New("no matching administrator or the database is unavailable")
	}
	password, err := PromptAdminPassword(ctx, out)
	if err != nil {
		return err
	}
	if err := ChangePassword(ctx, c.settings, account, "", password, "", true); err != nil {
		return err
	}
	out.Line("Updated the password and revoked previous Flint sessions.")
	return nil
}
