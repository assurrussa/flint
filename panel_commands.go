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
	access := rbacsql.BootstrapCommand(prefix, func(ctx context.Context, generation uint64) error {
		bus, err := p.accessBus(ctx, prefix)
		if err != nil {
			return err
		}
		return rbaccache.Publish(ctx, bus, generation)
	})
	registrar.Commands(requiring(access, p.setupUsesBuiltInAccess(), "configure built-in Flint Access (without a custom source)"))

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

func (c unavailableCommand) Run(context.Context, *console.Console) error {
	return fmt.Errorf("%s is unavailable: %s", c.Name(), c.remedy)
}
