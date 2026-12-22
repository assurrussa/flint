package bootstrap

import (
	"context"
	"strings"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ai"
)

// demoAssistant exercises the same draft and review paths without sending
// records to a network service. Local examples are deterministic, not real translations.
func demoAssistant() flint.Module {
	normalize := func(_ context.Context, in ai.Input) (string, error) {
		if in.Task == "translate" {
			return "Sample (" + in.Locale + ") " + in.Text, nil
		}
		return strings.ToUpper(strings.TrimSpace(in.Text)), nil
	}
	return ai.New(ai.Config{
		Providers: []ai.ProviderConfig{
			ai.Provider("local-example", normalize).Allow(productsResource, demoCatalogNameKey),
		},
		Tools: []ai.Tool{
			ai.Action(productsResource, demoCatalogNameKey, "Uppercase product name").Review(),
			ai.Translate(productsResource, demoCatalogNameKey, "en"),
		},
		Authorize: func(ctx context.Context, _ ai.Tool, _ string) error {
			return flint.CheckPermission(ctx, "ai.use")
		},
	})
}
