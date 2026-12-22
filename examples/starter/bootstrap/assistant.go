package bootstrap

import (
	"context"
	"strconv"
	"strings"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ai"
	"github.com/assurrussa/flint/examples/starter/posts"
	"github.com/assurrussa/flint/resource"
)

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
	provider := ai.Provider("local-example", normalize)
	cfg := ai.Config{Authorize: func(ctx context.Context, _ ai.Tool, _ string) error {
		return flint.CheckPermission(ctx, "ai.use")
	}}
	if products {
		provider = provider.Allow(productsResource, demoCatalogNameKey)
		cfg.Tools = []ai.Tool{
			ai.Action(productsResource, demoCatalogNameKey, "Uppercase product name").Review(),
			ai.Translate(productsResource, demoCatalogNameKey, "en"),
		}
	}
	if personal {
		const key = "my-posts"
		provider = provider.Allow(key, "body")
		cfg.Sections = map[string]ai.Section{key: {Permission: viewPosts, Source: postDraftSource()}}
		cfg.Tools = append(cfg.Tools, ai.Translate(key, "body", "en", "ru"),
			ai.Action(key, "body", "summarize"), ai.Action(key, "body", "suggest-tags"))
	}
	cfg.Providers = []ai.ProviderConfig{provider}
	return ai.New(cfg)
}

// Keep the body out of the title-only MCP projection, even if both modules are active.
func postDraftSource() flint.MCPSection {
	return flint.MCPSection{
		Title: postsTitle,
		Authorize: func(ctx context.Context, _ resource.Operation) error {
			return MCPPosts().Authorize(ctx, resource.Update)
		},
		Read: func(ctx context.Context, id string) (flint.MCPSectionRecord, error) {
			row, err := authorPost(ctx, id)
			if err != nil {
				return flint.MCPSectionRecord{}, err
			}
			return flint.MCPSectionRecord{
				ID: id, Revision: strconv.FormatInt(row.Revision, 10), Values: map[string]any{"body": row.Body},
			}, nil
		},
	}
}
