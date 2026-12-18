// Copy this entry point to a fresh laravel/go v0.4.0 application.
package main

import (
	"log"
	"os"

	"app/bootstrap"

	"github.com/assurrussa/flint"
)

func main() {
	panel := flint.New(flint.Config{
		Client:   flint.Client(os.Getenv("FLINT_CLIENT")),
		BasePath: os.Getenv("FLINT_BASE_PATH"),
	}, flint.IndependentAuth(flint.IndependentAuthConfig{}), flint.Dashboard())
	if err := panel.Run(bootstrap.Options()); err != nil {
		log.Fatal(err)
	}
}
