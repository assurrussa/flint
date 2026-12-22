package flintmcp

import (
	"context"
	"errors"
	"slices"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/mcp"
)

// DeveloperAccess is the current grant for a verified developer. The subject
// must stay stable for a session, even when the developer's permissions change.
type DeveloperAccess = mcp.DeveloperAccess

// VerifyDeveloper authenticates a dedicated developer credential on each check.
// Return ErrInvalidToken for a revoked, expired or invalid credential.
type VerifyDeveloper = func(context.Context, string) (DeveloperAccess, error)

// DeveloperSpec configures a local metadata service. Its methods return copies.
type DeveloperSpec struct {
	config  mcp.DeveloperConfig
	invalid bool
}

// Developer starts a declaration with no access to resources or client metadata.
func Developer() DeveloperSpec { return DeveloperSpec{} }

// Authorize requires the host to authenticate and authorize the developer.
func (s DeveloperSpec) Authorize(verify VerifyDeveloper) DeveloperSpec {
	if s.config.Authorize != nil || verify == nil {
		s.invalid = true
		return s
	}
	s.config.Authorize = func(ctx context.Context, token string) (DeveloperAccess, error) {
		access, err := verify(ctx, token)
		if errors.Is(err, ErrInvalidToken) {
			return DeveloperAccess{}, flint.ErrUnauthenticated
		}
		return access, err
	}
	return s
}

// Resources selects the registered resources whose declarations may be inspected.
func (s DeveloperSpec) Resources(keys ...string) DeveloperSpec {
	s.invalid = s.invalid || s.config.Resources != nil || len(keys) == 0
	s.config.Resources = slices.Clone(keys)
	return s
}

// ClientContract permits inspection of the selected client's public extensions.
func (s DeveloperSpec) ClientContract() DeveloperSpec {
	s.invalid = s.invalid || s.config.ClientContract
	s.config.ClientContract = true
	return s
}

// New registers flint:mcp-dev independently of personal keys and Remote MCP.
func (s DeveloperSpec) New() flint.Module {
	return mcp.DeveloperModule(s.config, developerCommand{invalid: s.invalid})
}
