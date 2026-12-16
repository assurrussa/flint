package commands

import (
	"context"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

// Require wraps only disabled commands. Enabled commands are still parsed and
// executed by Laravel directly. Disabled commands retain their argument help.
func Require(command laravel.Command, enabled bool, remedy string) laravel.Command {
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
