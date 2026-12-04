// Package main runs the Flint example application using Laravel's commands.
package main

import (
	"os"

	"go.laravel.com/config"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

func main() {
	os.Exit(bootstrap.Run(config.ReadEnv(".")))
}
