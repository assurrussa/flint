//nolint:testpackage // Exercise the unexported server with an isolated, instrumented reader.
package flintmcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	coremcp "github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
)

const privateValue = "DO-NOT-DISCLOSE"

type probe struct {
	calls          atomic.Int32
	create, update bool
}

func (p *probe) Catalog(context.Context) ([]coremcp.CatalogEntry, error) {
	p.calls.Add(1)
	return []coremcp.CatalogEntry{{Key: "orders", PageSize: 25}}, nil
}

func (p *probe) List(ctx context.Context, key string, q resource.Query) (coremcp.Page, error) {
	p.calls.Add(1)
	want := resource.Query{
		Page: 2, Filters: map[string]string{"method": privateValue},
		Sort: resource.Sort{Key: "id", Direction: resource.Descending},
	}
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) > timeout || key != "orders" || !reflect.DeepEqual(q, want) {
		return coremcp.Page{}, errors.New("unexpected reader input")
	}
	return coremcp.Page{
		Items: []map[string]any{{"id": "9007199254740993", "name": privateValue}}, Page: q.Page, PageSize: 25,
	}, nil
}

func (p *probe) Read(_ context.Context, key, id string) (map[string]any, error) {
	p.calls.Add(1)
	switch id {
	case "panic":
		panic(privateValue)
	case "secret":
		return map[string]any{"data": privateValue}, errors.New(privateValue)
	case "missing":
		return nil, errors.Join(resource.ErrNotFound, errors.New(privateValue))
	case "huge":
		// Each representation fits separately. Together they exceed the budget.
		return map[string]any{"name": strings.Repeat("v", maxResult/2)}, nil
	case "timeout":
		return nil, context.DeadlineExceeded
	}
	if key != "orders" {
		return nil, resource.ErrForbidden
	}
	return map[string]any{"id": id, "visible": false, "null": nil}, nil
}

func connect(ctx context.Context, t *testing.T, r reader) (*mcp.ClientSession, *bytes.Buffer) {
	t.Helper()
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	a, b := mcp.NewInMemoryTransports()
	server, err := newServer(ctx, r, log).Connect(ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(context.WithoutCancel(ctx), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session, &logs
}

func invoke(t *testing.T, client *mcp.ClientSession, name, arguments string) *mcp.CallToolResult {
	t.Helper()
	got, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: json.RawMessage(arguments)})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Content) != 1 {
		t.Fatalf("unexpected number of text blocks %d", len(got.Content))
	}
	return got
}

func TestReadTools(t *testing.T) {
	client, logs := connect(t.Context(), t, new(probe))
	tools, err := client.ListTools(t.Context(), nil)
	if err != nil || len(tools.Tools) != 3 {
		t.Fatalf("tool discovery failed: %v", err)
	}
	discovery, err := json.Marshal(tools)
	if err != nil || bytes.Contains(discovery, []byte("orders")) {
		t.Fatal("discovery disclosed application-specific names")
	}
	for _, tool := range tools.Tools {
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Fatalf("missing readOnlyHint on %s", tool.Name)
		}
	}
	for _, tc := range []struct{ name, args, contains string }{
		{catalogTool, `{}`, `"key":"orders"`},
		{listTool, `{"resource":"orders","page":2,"filters":{"method":"DO-NOT-DISCLOSE"},` +
			`"sort":{"key":"id","direction":"descending"}}`, `"id":"9007199254740993"`},
		{readTool, `{"resource":"orders","id":"a-17"}`, `"id":"a-17"`},
	} {
		got := invoke(t, client, tc.name, tc.args)
		fields, err := json.Marshal(got.StructuredContent)
		block, ok := got.Content[0].(*mcp.TextContent)
		if err != nil || got.IsError || !ok || string(fields) != block.Text || !strings.Contains(block.Text, tc.contains) {
			t.Fatalf("%s returned inconsistent data: %+v", tc.name, got)
		}
	}
	if strings.Contains(logs.String(), privateValue) || strings.Count(logs.String(), "rows=1") != 3 {
		t.Fatalf("unexpected diagnostics: %s", logs)
	}
}

func TestToolErrors(t *testing.T) {
	p := new(probe)
	client, logs := connect(t.Context(), t, p)
	for _, tc := range []struct{ name, args string }{
		{catalogTool, `{"actor":"DO-NOT-DISCLOSE"}`},
		{readTool, `{"resource":"orders","id":42}`},
		{readTool, `{"resource":"orders","id":""}`},
		{listTool, `{"resource":"orders","page":0}`},
		{listTool, `{"resource":"orders","page":101}`},
		{listTool, `{"resource":"orders","page":null}`},
		{listTool, `{"resource":"orders","pageSize":100}`},
		{listTool, `{"resource":"orders","filters":{"method":42}}`},
		{listTool, `{"resource":"orders","sort":{"key":"id","direction":"descending","sql":"DO-NOT-DISCLOSE"}}`},
		{listTool, `{"resource":"orders","sort":{"key":"id","direction":"desc"}}`},
	} {
		assertError(t, invoke(t, client, tc.name, tc.args), "invalid_request")
	}
	if p.calls.Load() != 0 {
		t.Fatal("invalid arguments reached the reader")
	}
	for id, want := range map[string]string{
		"secret": "unavailable", "panic": "unavailable", "missing": "not_found",
		"huge": "result_too_large", "timeout": "timeout",
	} {
		assertError(t, invoke(t, client, readTool, `{"resource":"orders","id":"`+id+`"}`), want)
	}
	if strings.Contains(logs.String(), privateValue) {
		t.Fatal("diagnostics included arguments, result or host error")
	}
}

type blockedReader struct {
	probe
	started chan struct{}
}

func (r *blockedReader) Catalog(ctx context.Context) ([]coremcp.CatalogEntry, error) {
	close(r.started)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestReadDeadlineStopsActiveRead(t *testing.T) {
	t.Parallel()
	r := &blockedReader{started: make(chan struct{})}
	client, _ := connect(t.Context(), t, r)
	// Wait for the actual middleware deadline rather than simulating an error
	// from a storage driver. A blocked read must not return partial content.
	assertError(t, invoke(t, client, catalogTool, `{}`), "timeout")
}

func TestCommandCancellationStopsActiveRead(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	r := &blockedReader{started: make(chan struct{})}
	client, _ := connect(ctx, t, r)
	go func() {
		select {
		case <-r.started:
			stop()
		case <-ctx.Done():
		}
	}()
	// The client stays connected while the command is signalled. The five
	// second read deadline must not be the only way to release the handler.
	assertError(t, invoke(t, client, catalogTool, `{}`), "cancelled")
}

func assertError(t *testing.T, got *mcp.CallToolResult, want string) {
	t.Helper()
	text, ok := got.Content[0].(*mcp.TextContent)
	if !got.IsError || got.StructuredContent != nil || !ok || text.Text != want {
		t.Fatalf("expected safe error %q, got %+v", want, text)
	}
}

func TestResourceSelections(t *testing.T) {
	selected := []string{"id", "name"}
	base := Resource("products").List(selected...).PageSize(25)
	proposals := base.ProposeCreate(selected...).ProposeUpdate(selected...)
	selected[0] = "changed"
	detail := base.Detail("id").Sorts("id").Filters("name")
	if base.spec.Detail != nil || detail.spec.List[0] != "id" || detail.invalid {
		t.Fatal("resource selections changed after declaration")
	}
	if base.spec.ProposeCreate != nil || base.spec.ProposeUpdate != nil || proposals.invalid ||
		proposals.spec.ProposeCreate[0] != "id" || proposals.spec.ProposeUpdate[0] != "id" {
		t.Fatal("proposal selections changed after declaration")
	}
	for _, bad := range []ResourceSpec{
		base.List("id"), base.Detail(), base.PageSize(10), Resource("other").PageSize(0), base.Sorts(), base.Filters(),
		base.ProposeCreate(), base.ProposeUpdate(), proposals.ProposeCreate("id"), proposals.ProposeUpdate("id"),
	} {
		if !bad.invalid {
			t.Fatal("duplicate or empty option accepted")
		}
	}
}
