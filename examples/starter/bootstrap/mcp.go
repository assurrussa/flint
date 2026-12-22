package bootstrap

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/examples/starter/posts"
	"github.com/assurrussa/flint/resource"
)

func mcpAuthor(ctx context.Context) string {
	actor, ok := flint.PrincipalFrom(ctx)
	if !ok {
		return ""
	}
	return posts.AuthorKey(actor.Namespace, actor.Subject)
}

func authorPost(ctx context.Context, id string) (posts.Post, error) {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n < 1 || strconv.FormatInt(n, 10) != id {
		return posts.Post{}, resource.ErrNotFound
	}
	row, err := posts.Find(ctx, mcpAuthor(ctx), n)
	if db.IsNotFound(err) {
		return posts.Post{}, resource.ErrNotFound
	}
	return row, err
}

// MCPPosts demonstrates a host page without registering its data as a CRUD model.
func MCPPosts() flint.MCPSection {
	return flint.MCPSection{
		Title: postsTitle,
		Authorize: func(ctx context.Context, op resource.Operation) error {
			if mcpAuthor(ctx) == "" {
				return resource.ErrForbidden
			}
			if err := flint.CheckPermission(ctx, viewPosts); err != nil {
				return err
			}
			if op == resource.Update {
				return flint.CheckPermission(ctx, updatePost)
			}
			return nil
		},
		List: func(ctx context.Context, q resource.Query) (flint.MCPPage, error) {
			query := model.Query[posts.Post]().WhereEq("author", mcpAuthor(ctx)).WhereNull("deleted_at")
			if title := q.Filters[postTitleKey]; title != "" {
				query = query.WhereLike(postTitleKey, "%"+title+"%", false)
			}
			rows, err := query.OrderBy("id").Offset((q.Page - 1) * q.PageSize).Limit(q.PageSize + 1).Get(ctx)
			if err != nil {
				return flint.MCPPage{}, err
			}
			out := flint.MCPPage{HasNext: len(rows) > q.PageSize}
			for _, row := range rows[:min(q.PageSize, len(rows))] {
				out.Items = append(out.Items, map[string]any{"id": strconv.FormatInt(row.ID, 10), postTitleKey: row.Title})
			}
			return out, nil
		},
		Read: func(ctx context.Context, id string) (flint.MCPSectionRecord, error) {
			row, err := authorPost(ctx, id)
			if err != nil {
				return flint.MCPSectionRecord{}, err
			}
			return flint.MCPSectionRecord{
				ID: id, Revision: strconv.FormatInt(row.Revision, 10),
				Values: map[string]any{"id": id, postTitleKey: row.Title},
			}, nil
		},
		Validate: func(_ context.Context, _ flint.MCPSectionRecord, values map[string]any) error {
			title, _ := values[postTitleKey].(string)
			if !posts.ValidTitle(title) {
				return resource.ErrInvalidQuery
			}
			return nil
		},
		Apply: func(ctx context.Context, row flint.MCPSectionRecord, values map[string]any) error {
			id, _ := strconv.ParseInt(row.ID, 10, 64)
			rev, _ := strconv.ParseInt(row.Revision, 10, 64)
			title, _ := values[postTitleKey].(string)
			return posts.Rename(ctx, posts.Target{Author: mcpAuthor(ctx), ID: id, Revision: rev}, title)
		},
	}
}

// MCPPostTrash is a separate grant. It cannot rename, restore or permanently
// delete a post. Its state stays readable after approval for idempotent replay.
func MCPPostTrash() flint.MCPSection {
	return flint.MCPSection{
		Title: "Move my post to trash",
		Authorize: func(ctx context.Context, _ resource.Operation) error {
			if err := MCPPosts().Authorize(ctx, resource.List); err != nil {
				return err
			}
			return flint.CheckPermission(ctx, deletePost)
		},
		Read: func(ctx context.Context, id string) (flint.MCPSectionRecord, error) {
			n, err := strconv.ParseInt(id, 10, 64)
			if err != nil || n < 1 || strconv.FormatInt(n, 10) != id {
				return flint.MCPSectionRecord{}, resource.ErrNotFound
			}
			row, err := model.Query[posts.Post]().WhereEq("author", mcpAuthor(ctx)).Find(ctx, n)
			if db.IsNotFound(err) {
				return flint.MCPSectionRecord{}, resource.ErrNotFound
			}
			if err != nil {
				return flint.MCPSectionRecord{}, err
			}
			state := postStateActive
			if row.DeletedAt != nil {
				state = postStateTrash
			}
			return flint.MCPSectionRecord{
				ID: id, Revision: strconv.FormatInt(row.Revision, 10),
				Values: map[string]any{"id": id, "state": state},
			}, nil
		},
		Validate: func(_ context.Context, row flint.MCPSectionRecord, values map[string]any) error {
			if row.Values["state"] != postStateActive || values["state"] != postStateTrash {
				return resource.ErrInvalidQuery
			}
			return nil
		},
		Apply: func(ctx context.Context, row flint.MCPSectionRecord, _ map[string]any) error {
			id, _ := strconv.ParseInt(row.ID, 10, 64)
			rev, _ := strconv.ParseInt(row.Revision, 10, 64)
			return posts.Delete(ctx, posts.Target{Author: mcpAuthor(ctx), ID: id, Revision: rev})
		},
	}
}

// MCPOrderCancellation exposes exactly one named transition. The browser
// action performs its usual access, revision, availability and input checks.
func MCPOrderCancellation() flint.MCPSection {
	return flint.MCPSection{
		Title: "Cancel order",
		Authorize: func(ctx context.Context, _ resource.Operation) error {
			for _, key := range []string{
				flint.ResourcePermission(demoOrdersKey, resource.List),
				flint.ResourcePermission(demoOrdersKey, resource.Update), "orders.cancel",
			} {
				if err := flint.CheckPermission(ctx, key); err != nil {
					return err
				}
			}
			return nil
		},
		Read: func(ctx context.Context, id string) (flint.MCPSectionRecord, error) {
			n, err := strconv.ParseInt(id, 10, 64)
			if err != nil || n < 1 || strconv.FormatInt(n, 10) != id {
				return flint.MCPSectionRecord{}, resource.ErrNotFound
			}
			if _, err = flint.From(ctx).Records().Read(ctx, demoOrdersKey, id); err != nil {
				return flint.MCPSectionRecord{}, err
			}
			row, err := model.Query[models.DemoOrder]().WhereNull("deleted_at").Find(ctx, n)
			if err != nil {
				return flint.MCPSectionRecord{}, err
			}
			if err = authorizeOrderAction(ctx, row); err != nil {
				return flint.MCPSectionRecord{}, err
			}
			return flint.MCPSectionRecord{
				ID: id, Revision: strconv.FormatInt(row.Revision, 10),
				Values: map[string]any{"id": id, "status": row.Status, "reason": "", "comment": ""},
			}, nil
		},
		Validate: func(ctx context.Context, row flint.MCPSectionRecord, values map[string]any) error {
			status, _ := row.Values["status"].(string)
			order := models.DemoOrder{Status: status}
			reason, _ := values["reason"].(string)
			comment, _ := values["comment"].(string)
			allowed := slices.ContainsFunc(cancellationReasons(), func(c resource.Choice) bool { return c.Value == reason })
			if !order.CanTransitionTo(models.OrderCancelled) || !allowed || reason != otherReason && comment != "" ||
				strings.TrimSpace(comment) != comment {
				return resource.ErrInvalidQuery
			}
			_, err := cancelDemoOrder(ctx, order, cancelOrderInput{Reason: reason, Comment: comment})
			return err
		},
		Apply: func(ctx context.Context, row flint.MCPSectionRecord, values map[string]any) error {
			_, err := flint.From(ctx).Records().RunAction(ctx, demoOrdersKey, row.ID, "cancel",
				resource.ActionCommand{Revision: row.Revision, Values: values, Confirmed: true})
			return err
		},
	}
}
