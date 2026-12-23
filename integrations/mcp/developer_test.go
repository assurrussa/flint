//nolint:testpackage // Exercise the private transport against a changing developer grant.
package flintmcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/assurrussa/flint"
	coremcp "github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
)

func TestDeveloperBuilder(t *testing.T) {
	verify := func(context.Context, string) (DeveloperAccess, error) {
		return DeveloperAccess{}, errors.Join(ErrInvalidToken, errors.New(privateValue))
	}
	keys := []string{"products"}
	base := Developer().Authorize(verify)
	selected := base.Resources(keys...)
	both := selected.ClientContract()
	keys[0] = "changed"
	if base.config.Resources != nil || selected.config.ClientContract || !both.config.ClientContract ||
		!slices.Equal(both.config.Resources, []string{"products"}) || both.New().ID != "flint.mcp-dev" {
		t.Fatal("mutated or missing developer selection")
	}
	if _, err := both.config.Authorize(t.Context(), "revoked"); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatal("invalid token did not end the session safely")
	}
	for _, spec := range []DeveloperSpec{
		Developer().Authorize(nil), base.Authorize(verify), base.Resources(),
		selected.Resources("products"), both.ClientContract(),
	} {
		if !spec.invalid {
			t.Fatal("invalid developer declaration accepted")
		}
	}
}

type developerProbe struct {
	grant atomic.Pointer[coremcp.DeveloperCapabilities]
	calls atomic.Int32
	done  chan struct{}
}

func (p *developerProbe) Done() <-chan struct{} { return p.done }

func (p *developerProbe) Capabilities(ctx context.Context) (coremcp.DeveloperCapabilities, error) {
	d, ok := ctx.Deadline()
	if a := p.grant.Load(); ok && time.Until(d) <= timeout && a != nil {
		return *a, nil
	}
	return coremcp.DeveloperCapabilities{}, errors.New(privateValue)
}

func (p *developerProbe) Catalog(context.Context) ([]coremcp.DeveloperCatalogEntry, error) {
	p.calls.Add(1)
	return []coremcp.DeveloperCatalogEntry{{Key: "products"}}, nil
}

func (p *developerProbe) Describe(ctx context.Context, key string) (coremcp.DeveloperResource, error) {
	p.calls.Add(1)
	switch key {
	case "huge":
		return coremcp.DeveloperResource{Key: strings.Repeat("a", maxResult/2)}, nil
	case "host-error":
		return coremcp.DeveloperResource{Key: privateValue}, errors.New(privateValue)
	case "panic":
		panic(privateValue)
	case "products":
		return coremcp.DeveloperResource{Key: key, Versioned: true}, nil
	case "blocked":
		<-ctx.Done()
		return coremcp.DeveloperResource{}, ctx.Err()
	default:
		return coremcp.DeveloperResource{}, resource.ErrNotFound
	}
}

func (p *developerProbe) ClientContract(context.Context) (coremcp.DeveloperClientContract, error) {
	p.calls.Add(1)
	return coremcp.DeveloperClientContract{Client: flint.Vue, Pages: []string{"public-page"}}, nil
}

func connectDeveloper(t *testing.T, r developerReader) (*mcp.ClientSession, *bytes.Buffer) {
	t.Helper()
	var logs bytes.Buffer
	a, b := mcp.NewInMemoryTransports()
	server, err := developerServer(t.Context(), r, slog.New(slog.NewTextHandler(&logs, nil))).Connect(t.Context(), a, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(t.Context(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs, &logs
}

func checkDeveloperList(t *testing.T, client *mcp.ClientSession, want ...string) {
	t.Helper()
	got, err := client.ListTools(t.Context(), nil)
	if err != nil || len(got.Tools) != len(want) || got.GetCacheScope() != "private" || got.GetTTLMs() != 0 {
		t.Fatalf("developer tool discovery mismatch: %+v, %v", got, err)
	}
	for _, item := range got.Tools {
		if !slices.Contains(want, item.Name) || item.Annotations == nil || !item.Annotations.ReadOnlyHint {
			t.Fatalf("unexpected tool %q or missing read-only hint", item.Name)
		}
	}
	encoded, err := json.Marshal(got.Tools)
	if err != nil || bytes.Contains(encoded, []byte("products")) || bytes.Contains(encoded, []byte("public-page")) {
		t.Fatal("discovery disclosed application metadata")
	}
}

func TestDeveloperDiscovery(t *testing.T) {
	p := new(developerProbe)
	p.grant.Store(&coremcp.DeveloperCapabilities{Resources: true, ClientContract: true})
	client, logs := connectDeveloper(t, p)
	checkDeveloperList(t, client, devCatalogTool, devDescribeTool, devClientTool)
	for _, tc := range []struct{ name, args, contains string }{
		{devCatalogTool, `{}`, `"key":"products"`},
		{devDescribeTool, `{"resource":"products"}`, `"versioned":true`},
		{devClientTool, `{}`, `"public-page"`},
	} {
		got := invoke(t, client, tc.name, tc.args)
		fields, err := json.Marshal(got.StructuredContent)
		block, ok := got.Content[0].(*mcp.TextContent)
		if err != nil || got.IsError || !ok || string(fields) != block.Text || !strings.Contains(block.Text, tc.contains) {
			t.Fatalf("inconsistent %s response: %+v", tc.name, got)
		}
	}
	p.grant.Store(&coremcp.DeveloperCapabilities{Resources: true})
	assertError(t, invoke(t, client, devClientTool, `{}`), "not_found")
	checkDeveloperList(t, client, devCatalogTool, devDescribeTool)
	p.grant.Store(&coremcp.DeveloperCapabilities{ClientContract: true})
	checkDeveloperList(t, client, devClientTool)
	assertError(t, invoke(t, client, devDescribeTool, `{"resource":"products"}`), "not_found")
	p.grant.Store(&coremcp.DeveloperCapabilities{})
	checkDeveloperList(t, client)
	assertError(t, invoke(t, client, devCatalogTool, `{}`), "not_found")
	p.grant.Store(nil)
	if _, err := client.ListTools(t.Context(), nil); err == nil || strings.Contains(err.Error(), privateValue) {
		t.Fatal("verifier failure disclosed a grant or diagnostic")
	}
	assertError(t, invoke(t, client, devCatalogTool, `{}`), "unavailable")
	if p.calls.Load() != 3 || strings.Contains(logs.String(), privateValue) || strings.Contains(logs.String(), "products") {
		t.Fatal("unauthorized call or unsafe log")
	}
}

type narrowingProbe struct {
	developerProbe
	checks atomic.Int32
}

func (p *narrowingProbe) Capabilities(context.Context) (coremcp.DeveloperCapabilities, error) {
	return coremcp.DeveloperCapabilities{Resources: p.checks.Add(1) == 1, ClientContract: true}, nil
}

func TestDeveloperFinalListCheck(t *testing.T) {
	client, _ := connectDeveloper(t, new(narrowingProbe))
	checkDeveloperList(t, client, devClientTool)
}

func TestDeveloperToolErrors(t *testing.T) {
	p := new(developerProbe)
	p.grant.Store(&coremcp.DeveloperCapabilities{Resources: true, ClientContract: true})
	client, logs := connectDeveloper(t, p)
	for _, name := range []string{listTool, readTool, catalogTool, createTool, updateTool, statusTool, privateValue} {
		assertError(t, invoke(t, client, name, `{}`), "not_found")
	}
	for _, in := range []string{`{}`, `{"resource":1}`, `{"resource":""}`, `{"resource":"products","sql":"DO-NOT-DISCLOSE"}`} {
		assertError(t, invoke(t, client, devDescribeTool, in), "invalid_request")
	}
	assertError(t, invoke(t, client, devClientTool, `{"client":"react"}`), "invalid_request")
	assertError(t, invoke(t, client, devCatalogTool, `{"actor":"admin"}`), "invalid_request")
	if p.calls.Load() != 0 {
		t.Fatal("invalid calls reached developer metadata")
	}
	for key, want := range map[string]string{
		"huge": "result_too_large", "panic": "unavailable", "host-error": "unavailable", "hidden": "not_found", "unknown": "not_found",
	} {
		assertError(t, invoke(t, client, devDescribeTool, `{"resource":"`+key+`"}`), want)
	}
	if strings.Contains(logs.String(), privateValue) || strings.Contains(logs.String(), "host-error") {
		t.Fatal("diagnostic disclosed input or error")
	}
}

func TestDeveloperTimeout(t *testing.T) {
	t.Parallel()
	p := new(developerProbe)
	p.grant.Store(&coremcp.DeveloperCapabilities{Resources: true})
	client, _ := connectDeveloper(t, p)
	assertError(t, invoke(t, client, devDescribeTool, `{"resource":"blocked"}`), "timeout")
}

func TestDeveloperSessionEndStopsServer(t *testing.T) {
	p := &developerProbe{done: make(chan struct{})}
	p.grant.Store(&coremcp.DeveloperCapabilities{ClientContract: true})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	a, b := mcp.NewInMemoryTransports()
	stopped := make(chan error, 1)
	go func() { stopped <- serveDeveloper(ctx, p, slog.New(slog.DiscardHandler), a) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	close(p.done)
	if err := <-stopped; err == nil || ctx.Err() != nil {
		t.Fatal("invalidating a session did not promptly stop the server")
	}
}
