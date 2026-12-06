// Package seeders provides optional fixtures for the product example.
package seeders

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/laravel-resource/models"
)

var Categories = laravel.Seeder{Name: "categories", Run: func(ctx context.Context) error {
	for _, name := range []string{"Office", "Accessories"} {
		if _, _, err := model.FirstOrCreate[models.Category](ctx, db.Values{"name": name}, nil); err != nil {
			return err
		}
	}
	return nil
}}
