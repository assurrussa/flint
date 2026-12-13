package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"

	"go.laravel.com/config"

	"github.com/assurrussa/flint"
	flintmcp "github.com/assurrussa/flint/integrations/mcp"
)

const developerMCPCommand = "flint:mcp-dev"

func optionalDeveloperMCP(env *config.Env) ([]flint.Module, error) {
	if !env.Bool("FLINT_MCP_DEV", false) {
		return nil, env.Err()
	}
	// The ordinary starter assigns a local default during bootstrap. Require
	// the operator to select this environment explicitly for developer access.
	if env.String("APP_ENV", "") != "local" {
		return nil, errors.New("FLINT_MCP_DEV requires explicit APP_ENV=local")
	}
	expected, err := hex.DecodeString(env.String("FLINT_MCP_DEV_TOKEN_SHA256", ""))
	if err != nil || len(expected) != sha256.Size {
		return nil, errors.New("FLINT_MCP_DEV_TOKEN_SHA256 requires a hex-encoded SHA-256 digest")
	}

	developer := flintmcp.Developer().ClientContract()
	access := flintmcp.DeveloperAccess{Subject: "starter-developer", ClientContract: true}
	if env.Bool("FLINT_DEMO_CATALOG", true) {
		access.Resources = []string{"demo-products", "demo-sellers"}
		developer = developer.Resources(access.Resources...)
	}
	verify := func(_ context.Context, token string) (flintmcp.DeveloperAccess, error) {
		// The starter's separate developer key is 32 random bytes encoded as
		// hexadecimal text. The fingerprint covers the exact launcher value.
		if len(token) != 64 {
			return flintmcp.DeveloperAccess{}, flint.ErrUnauthenticated
		}
		digest := sha256.Sum256([]byte(token))
		if _, err := hex.DecodeString(token); err != nil || subtle.ConstantTimeCompare(digest[:], expected) != 1 {
			return flintmcp.DeveloperAccess{}, flint.ErrUnauthenticated
		}
		return access, nil
	}
	return []flint.Module{developer.Authorize(verify).New()}, env.Err()
}
