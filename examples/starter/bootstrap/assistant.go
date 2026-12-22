package bootstrap

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ai"
	"github.com/assurrussa/flint/examples/starter/posts"
	"github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
)

const (
	postAIKey        = "my-posts"
	postBody         = "body"
	localProductName = "ai.local.product-name"
	localPostBody    = "ai.local.post-body"
)

// Access can narrow each provider/field pair. Discovery uses the bound
// decision. A model call checks the current grant, including after the wait.
func localModelAllowed(ctx context.Context, tool ai.Tool, id string) bool {
	var permission string
	switch {
	case tool.Resource == productsResource && tool.Field == demoCatalogNameKey:
		permission = localProductName
	case tool.Resource == postAIKey && tool.Field == postBody:
		permission = localPostBody
	default:
		return false
	}
	if id == "" {
		return flint.Can(ctx, permission)
	}
	return flint.From(ctx).Access().Check(ctx, permission) == nil
}

// demoAssistant exercises the same draft and review paths without sending
// records to a network service. Local examples are deterministic, not real translations.
func demoAssistant(products, personal bool) flint.Module {
	normalize := func(_ context.Context, in ai.Input) (string, error) {
		switch in.Task {
		case "translate":
			return "Sample (" + in.Locale + ") " + in.Text, nil
		case "summarize":
			text := []rune(strings.Join(strings.Fields(in.Text), " "))
			return string(text[:min(posts.SummaryLimit, len(text))]), nil
		case "suggest-tags":
			words := strings.Fields(strings.ToLower(in.Text))
			return strings.Join(words[:min(3, len(words))], ", "), nil
		}
		return strings.ToUpper(strings.TrimSpace(in.Text)), nil
	}
	provider := ai.Provider("local-example", normalize).When(localModelAllowed)
	cfg := ai.Config{Authorize: func(ctx context.Context, _ ai.Tool, _ string) error {
		return flint.CheckPermission(ctx, "ai.use")
	}}
	if products {
		provider = provider.Allow(productsResource, demoCatalogNameKey)
		cfg.Tools = []ai.Tool{
			ai.Action(productsResource, demoCatalogNameKey, "Uppercase product name").ReviewBatch(),
			ai.Translate(productsResource, demoCatalogNameKey, "en"),
		}
	}
	summary := ai.Action(postAIKey, postBody, "summarize")
	labels := ai.Action(postAIKey, postBody, "suggest-tags")
	if personal {
		provider = provider.Allow(postAIKey, postBody)
		cfg.Sections = map[string]ai.Section{postAIKey: {Permission: viewPosts, Source: postDraftSource()}}
		cfg.Tools = append(cfg.Tools, ai.Translate(postAIKey, postBody, "en", "ru"), summary, labels)
	}
	cfg.Providers = []ai.ProviderConfig{provider}
	module := ai.New(cfg)
	if products {
		module.Permissions = append(module.Permissions, localProductName)
	}
	if personal {
		module.Permissions = append(module.Permissions, localPostBody)
		share := module.Share
		module.Share = func(r *web.Request, state *flint.PanelState) error {
			if err := share(r, state); err != nil {
				return err
			}
			id := r.PathValue("id")
			if id != "" && r.URL.Path == flint.PanelURL(r, postsPath+"/"+id+"/edit") && flint.Can(r, updatePost) {
				ai.ShareFormDrafts(state, ai.FormDraft{Tool: summary, Record: id, Target: postSummaryKey},
					ai.FormDraft{Tool: labels, Record: id, Target: postTagsOnSave})
			}
			return nil
		}
	}
	return module
}

// Keep the body out of the title-only MCP projection, even if both modules are active.
func postDraftSource() mcp.Section {
	return mcp.Section{
		Title: postsTitle,
		Authorize: func(ctx context.Context, _ resource.Operation) error {
			return MCPPosts().Authorize(ctx, resource.Update)
		},
		Read: func(ctx context.Context, id string) (mcp.SectionRecord, error) {
			row, err := authorPost(ctx, id)
			if err != nil {
				return mcp.SectionRecord{}, err
			}
			return mcp.SectionRecord{
				ID: id, Revision: strconv.FormatInt(row.Revision, 10), Values: map[string]any{postBody: row.Body},
			}, nil
		},
	}
}
