package flint

import (
	"context"

	"github.com/assurrussa/flint/internal/commands"
)

// PrepareUI materializes the SDK and a Vite scaffold under flint-ui/<client>.
// It can run before Laravel starts, including while a custom bundle is absent.
func PrepareUI(ctx context.Context, client Client) error {
	return commands.PrepareUI(ctx, client, browserFiles)
}
