package flint

import (
	"context"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/rbaccache"
	"github.com/assurrussa/flint/internal/rbacsql"
)

func (p *Panel) registerCommands(registrar *laravel.Registrar, prefix string, security adminauth.Settings,
	invitation *invitationPanel,
) {
	registrar.Commands(&prepareCommand{client: p.config.Client})
	registrar.Commands(p.accessBootstrapCommand(prefix))

	admin := append(p.adminProvisionCommands(prefix), adminauth.PasswordCommand(prefix, security))
	for _, command := range admin {
		registrar.Commands(requiring(command, p.config.IndependentAuth,
			"enable IndependentAuth (FLINT_INDEPENDENT_AUTH=true in the starter)"))
	}

	recovery := invitationRecoveryCommand{}
	if invitation != nil {
		recovery.service = invitation.service
	}
	registrar.Commands(requiring(recovery, invitation != nil,
		"enable AdminInvitations (FLINT_ADMIN_INVITATIONS=true in the starter)"))
}

func (p *Panel) accessBootstrapCommand(prefix string) laravel.Command {
	var verify func(context.Context, Principal) error
	if p.config.Access != nil {
		verify = p.config.Access.VerifyBootstrapTarget
	}
	independent := p.config.IndependentAuth
	requireVerifier := !independent || p.hasCustomAdmission() ||
		p.config.Authorize != nil || p.config.AuthorizePrincipal != nil
	publish := func(ctx context.Context, generation uint64) error {
		bus, err := p.accessBus(ctx, prefix)
		if err != nil {
			return err
		}
		return rbaccache.Publish(ctx, bus, generation)
	}
	command := rbacsql.BootstrapCommand(prefix, independent, !p.hasCustomAdmission(), verify, publish)
	if !p.setupUsesBuiltInAccess() {
		return requiring(command, false, "configure built-in Flint Access (without a custom source)")
	}
	return requiring(command, !requireVerifier || verify != nil, "configure Access.VerifyBootstrapTarget")
}

// Only disabled commands are wrapped. Enabled commands are still parsed and
// executed by Laravel directly. Disabled commands retain their argument help.
func requiring(command laravel.Command, enabled bool, remedy string) laravel.Command {
	if enabled {
		return command
	}
	return unavailableCommand{Command: command, remedy: remedy}
}

type unavailableCommand struct {
	laravel.Command
	remedy string
}

func (c unavailableCommand) Arguments() []laravel.Argument {
	if command, ok := c.Command.(interface{ Arguments() []laravel.Argument }); ok {
		return command.Arguments()
	}
	return nil
}

func (c unavailableCommand) Aliases() []string {
	if command, ok := c.Command.(interface{ Aliases() []string }); ok {
		return command.Aliases()
	}
	return nil
}

func (c unavailableCommand) Run(context.Context, *console.Console) error {
	return fmt.Errorf("%s is unavailable: %s", c.Name(), c.remedy)
}
