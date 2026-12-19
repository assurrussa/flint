package main

import (
	"context"

	"app/models"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func publishPost() flint.RecordAction[models.Post] {
	return flint.Action[models.Post]("publish", "Publish").
		Icon("check").Confirm("Publish this post?").
		Authorize(func(ctx context.Context, post models.Post) error {
			if post.Published {
				return resource.ErrForbidden
			}
			return managePosts(ctx, resource.Update, &post)
		}).
		Writes("published").
		Handle(func(context.Context, models.Post) (map[string]any, error) {
			return map[string]any{"published": true}, nil
		})
}
