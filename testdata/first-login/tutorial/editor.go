package main

import (
	"context"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func authorizeEditor(ctx context.Context) error {
	p, ok := flint.PrincipalFrom(ctx)
	if !ok || p.Namespace != "flint-admin" {
		return resource.ErrForbidden
	}
	return nil
}
