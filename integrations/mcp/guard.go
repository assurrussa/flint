package flintmcp

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/assurrussa/flint"
	flintaccess "github.com/assurrussa/flint/access"
	"github.com/assurrussa/flint/internal/mcpwire"
	coremcp "github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
)

type toolError string

const (
	errInvalidRequest toolError = "invalid_request"
	errUnavailable    toolError = "unavailable"
)

func (e toolError) Error() string { return string(e) }

// Map host errors before the SDK sees them. In particular an error returned by
// a policy must never become the text or data of a JSON-RPC error.
func publicError(err error) toolError {
	switch {
	case errors.Is(err, resource.ErrInvalidQuery):
		return errInvalidRequest
	case errors.Is(err, coremcp.ErrConflict):
		return "conflict"
	case errors.Is(err, coremcp.ErrLimited):
		return "rate_limited"
	case errors.Is(err, mcpwire.ErrResultTooLarge):
		return "result_too_large"
	case errors.Is(err, resource.ErrNotFound), errors.Is(err, flint.ErrOperationUnavailable):
		return "not_found"
	case errors.Is(err, flint.ErrUnauthenticated):
		return "unauthenticated"
	case errors.Is(err, resource.ErrForbidden), errors.Is(err, flintaccess.ErrDenied):
		return "forbidden"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	default:
		return errUnavailable
	}
}

type countKey struct{}

func result[T any](ctx context.Context, out T, rows int, err error) (*mcp.CallToolResult, T, error) {
	if err != nil {
		var zero T
		return nil, zero, publicError(err)
	}
	if count, ok := ctx.Value(countKey{}).(*int); ok {
		*count = rows
	}
	return new(mcp.CallToolResult), out, nil
}

// guard runs outside the SDK's schema validation and serialization, which can
// otherwise echo invalid input or change the size of the final tool response.
func guard(parent context.Context, log *slog.Logger, access proposalAccess) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if method == "tools/list" && access.listed != nil {
				access.listed()
			}
			call, ok := req.(*mcp.CallToolRequest)
			if !ok {
				return next(ctx, method, req)
			}
			if call.Params == nil {
				return failure(errInvalidRequest), nil
			}
			name := call.Params.Name
			switch name {
			case catalogTool, listTool, readTool, summaryTool:
			case createCommandTool:
				if !access.create || !uniqueProposalKeys(call.Params.Arguments, true) {
					return failure(errInvalidRequest), nil
				}
			case commandTool:
				if !access.update || !uniqueCommandKeys(call.Params.Arguments) {
					return failure(errInvalidRequest), nil
				}
			case createTool, updateTool, statusTool:
				if !access.allow(name, call.Params.Arguments) {
					return failure(errInvalidRequest), nil
				}
			default:
				return failure(errInvalidRequest), nil
			}
			start := time.Now()
			ctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			// The stdio SDK intentionally detaches its request cancellation
			// from Server.Run. Also stop DB work when the command is signalled.
			stop := context.AfterFunc(parent, cancel)
			defer stop()
			var rows int
			reply, problem := dispatch(context.WithValue(ctx, countKey{}, &rows), next, method, call)
			outcome := "ok"
			if problem != "" {
				reply, outcome, rows = failure(problem), string(problem), 0
			}
			log.InfoContext(ctx, "Flint MCP", "tool", name, "outcome", outcome, "duration", time.Since(start), "rows", rows)
			return reply, nil
		}
	}
}

func dispatch(
	ctx context.Context, next mcp.MethodHandler, method string, call *mcp.CallToolRequest,
) (reply *mcp.CallToolResult, problem toolError) {
	defer func() {
		if recover() != nil {
			reply, problem = nil, errUnavailable
		}
	}()
	value, err := next(ctx, method, call)
	if ctx.Err() != nil {
		return nil, publicError(ctx.Err())
	}
	r, ok := value.(*mcp.CallToolResult)
	if err != nil || !ok || r == nil {
		return nil, errUnavailable
	}
	if r.IsError {
		if safe, ok := errors.AsType[toolError](r.GetError()); ok {
			return nil, safe
		}
		return nil, errInvalidRequest
	}
	data, err := json.Marshal(r)
	if err != nil {
		return nil, errUnavailable
	}
	// 2026-07-28 replies receive the static implementation name, version
	// and result type from the SDK after receiving middleware returns.
	const protocolOverhead = 128
	if len(data)+protocolOverhead > maxResult {
		return nil, "result_too_large"
	}
	if ctx.Err() != nil {
		return nil, publicError(ctx.Err())
	}
	return r, ""
}

func failure(code toolError) *mcp.CallToolResult {
	r := new(mcp.CallToolResult)
	r.SetError(code)
	return r
}
