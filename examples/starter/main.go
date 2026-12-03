// Package main runs the Flint example application using Laravel's commands.
package main

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"

	"github.com/assurrussa/flint/examples/starter/bootstrap"
)

func main() {
	laravel.Run(bootstrap.Options(config.ReadEnv(".")))
}
