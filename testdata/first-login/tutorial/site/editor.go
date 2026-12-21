package main

import (
	"context"
	"strconv"

	"app/models"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func authorizeEditor(ctx context.Context) error {
	p, ok := flint.PrincipalFrom(ctx)
	if !ok || p.Namespace != "laravel" {
		return resource.ErrForbidden
	}
	if err := authorizeStaff(ctx, p); err != nil {
		return err
	}
	id, err := strconv.ParseInt(p.Subject, 10, 64)
	if err != nil || id < 1 || strconv.FormatInt(id, 10) != p.Subject {
		return resource.ErrForbidden
	}
	allowed, err := model.Query[models.User]().On(db.From(ctx).Writer()).
		WhereEq("id", id).WhereEq("can_publish", true).Exists(ctx)
	if err != nil {
		return err
	}
	if !allowed {
		return resource.ErrForbidden
	}
	return nil
}
