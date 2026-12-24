// Package ai adds optional field-scoped drafting to a Flint panel. The host
// owns the model adapter. No library, credential or transport is auto-detected.
package ai

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	laravelai "go.laravel.com/ai"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/ext"
	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/mcp"
	"github.com/assurrussa/flint/resource"
)

const (
	translateTask = "translate"
	usePermission = "ai.use"
	draftPath     = "/ai/draft"
	applyPath     = "/ai/confirm"
)

// Input is the complete information released to a model. It contains no
// request, credentials, record ID, history, previous reply or raw tool output.
type Input struct {
	Task   string
	Locale string
	Text   string
}

// Model generates a plain-text draft. The host binds the model and credentials.
type Model func(context.Context, Input) (string, error)

type fieldKey struct{ resource, field string }

// ProviderConfig declares a separate positive allowlist for every model.
type ProviderConfig struct {
	name       string
	generate   Model
	laravelRun func(context.Context, Input) (string, error)
	allowed    []fieldKey
	policy     func(context.Context, Tool, string) bool
}

// Provider adds a model in fallback order, initially without data access.
func Provider(name string, generate Model) ProviderConfig {
	return ProviderConfig{name: name, generate: generate}
}

// LaravelAgent adapts a native Laravel Go AI SDK agent definition as a Flint
// provider. The host controls the prompt template while Flint enforces the
// field allowlist, authorization rechecks and human review workflow.
func LaravelAgent(name string, agent laravelai.Definition[string], buildPrompt func(Input) string) ProviderConfig {
	if buildPrompt == nil {
		return ProviderConfig{name: name}
	}
	return ProviderConfig{
		name: name,
		laravelRun: func(ctx context.Context, in Input) (string, error) {
			prompt := buildPrompt(in)
			if strings.TrimSpace(prompt) == "" {
				return "", errors.New("ai: empty prompt")
			}
			resp, err := agent.Prompt(prompt).Run(ctx)
			if err != nil {
				return "", err
			}
			if resp == nil {
				return "", errUnavailable
			}
			if resp.Output != "" {
				return resp.Output, nil
			}
			return resp.Text, nil
		},
	}
}

// LaravelPrompt adapts an ad-hoc native Laravel Go AI SDK prompt builder as a
// Flint provider. Configure the returned Pending builder (instructions, model,
// provider, failover, etc.) without passing request secrets outside Input.
func LaravelPrompt(name string, build func(Input) laravelai.Pending[string]) ProviderConfig {
	if build == nil {
		return ProviderConfig{name: name}
	}
	return ProviderConfig{
		name: name,
		laravelRun: func(ctx context.Context, in Input) (string, error) {
			resp, err := build(in).Run(ctx)
			if err != nil {
				return "", err
			}
			if resp == nil {
				return "", errUnavailable
			}
			if resp.Output != "" {
				return resp.Output, nil
			}
			return resp.Text, nil
		},
	}
}

// Allow permits a specific provider to receive just these fields.
func (p ProviderConfig) Allow(key string, fields ...string) ProviderConfig {
	p.allowed = slices.Clone(p.allowed)
	for _, field := range fields {
		p.allowed = append(p.allowed, fieldKey{key, field})
	}
	return p
}

// When lets the host narrow an allowlist using current administrator settings.
// It cannot permit additional fields. The policy runs before and after each call.
func (p ProviderConfig) When(policy func(context.Context, Tool, string) bool) ProviderConfig {
	if policy == nil {
		p.policy = func(context.Context, Tool, string) bool { return false }
		return p
	}
	p.policy = policy
	return p
}

// Tool is a host-selected operation, never a tool name supplied by a model.
type Tool struct {
	Resource string   `json:"resource"`
	Field    string   `json:"field"`
	Task     string   `json:"task"`
	Locales  []string `json:"locales,omitempty"`
	CanApply bool     `json:"canApply,omitempty,omitzero"`
	CanBatch bool     `json:"canBatch,omitempty,omitzero"`
}

// Action enables one structured text task, such as suggest-tags or summarize.
func Action(key, field, task string) Tool {
	return Tool{Resource: key, Field: field, Task: task}
}

// Translate enables a draft translation into an explicitly configured language.
func Translate(key, field string, locales ...string) Tool {
	return Tool{Resource: key, Field: field, Task: translateTask, Locales: slices.Clone(locales)}
}

// Review permits an employee to apply a reviewed suggestion to the source
// field. Translations and tag suggestions are drafts only.
func (t Tool) Review() Tool { t.CanApply = true; return t }

// ReviewBatch also permits one staff review of up to ten explicit record IDs.
// Each record is authorized individually and all changes commit together.
func (t Tool) ReviewBatch() Tool {
	t.CanBatch = true
	return t.Review()
}

// Section reads a host-owned page under its named permission and row policy.
// The assistant never receives write access to a section.
type Section struct {
	Permission string
	Source     mcp.Section
}

// Config is immutable after registration. Authorize can narrow access for
// each action, employee and record, including after an external model call.
// The empty ID checks whether the user may see the tool in the panel.
type Config struct {
	Sections  map[string]Section
	Providers []ProviderConfig
	Tools     []Tool
	Authorize func(context.Context, Tool, string) error
}

func (c Config) validate() error {
	if len(c.Tools) == 0 || len(c.Providers) == 0 || c.Authorize == nil {
		return errors.New("ai: tools, providers and an authorization policy are required")
	}
	names := map[string]bool{}
	for _, p := range c.Providers {
		if p.name == "" || names[p.name] || (p.generate == nil && p.laravelRun == nil) || len(p.allowed) == 0 {
			return errors.New("ai: invalid or duplicate model provider")
		}
		names[p.name] = true
	}
	seen := make(map[toolRef]bool, len(c.Tools))
	for _, t := range c.Tools {
		if s, ok := c.Sections[t.Resource]; ok && (t.CanApply || s.Permission == "" ||
			s.Source.Authorize == nil || s.Source.Read == nil || s.Source.Title == "") {
			return errors.New("ai: host sections require an authorized read-only source")
		}
		if seen[t.ref()] {
			return errors.New("ai: duplicate tool")
		}
		seen[t.ref()] = true
		if t.Resource == "" || t.Field == "" || t.Field == "_version" || t.Task == "" || t.CanBatch && !t.CanApply ||
			(t.Task == translateTask) != (len(t.Locales) > 0) || slices.Contains(t.Locales, "") ||
			(t.Task == translateTask || t.Task == "suggest-tags") && t.CanApply {
			return errors.New("ai: invalid tool or target language")
		}
		if !slices.ContainsFunc(c.Providers, func(p ProviderConfig) bool { return p.allows(t) }) {
			return fmt.Errorf("ai: no provider for %s.%s", t.Resource, t.Field)
		}
	}
	return nil
}

func (p ProviderConfig) allows(t Tool) bool {
	return slices.Contains(p.allowed, fieldKey{t.Resource, t.Field})
}

// New registers only panel-relative authenticated POST routes. The public
// MCP endpoint and its credentials are independent of this module.
func New(c Config) flint.Module {
	c.Sections = maps.Clone(c.Sections)
	c.Tools = slices.Clone(c.Tools)
	for i := range c.Tools {
		c.Tools[i].Locales = slices.Clone(c.Tools[i].Locales)
	}
	c.Providers = slices.Clone(c.Providers)
	return flint.Module{
		ID: "flint.ai", Permissions: []string{usePermission}, Validate: c.validate,
		Routes: []flint.Route{
			{Method: http.MethodPost, Path: draftPath, Permission: usePermission, Handler: c.handler(false)},
			{Method: http.MethodPost, Path: applyPath, Permission: usePermission, Handler: c.handler(true)},
		},
		Share: func(r *web.Request, state *flint.PanelState) error {
			if !flint.Can(r.Context(), usePermission) {
				return nil
			}
			visible := c.visibleTools(r.Context())
			if len(visible) == 0 {
				return nil
			}
			p := flint.From(r.Context())
			state.Props["assistant"] = map[string]any{"tools": visible, "draftURL": p.URL(draftPath), "applyURL": p.URL(applyPath)}
			return nil
		},
	}
}

// Use only the request's bound grants for discovery. A record request always
// reauthorizes independently using fresh access and the resource's own scope.
func (c Config) visibleTools(ctx context.Context) []Tool {
	d := accesscheck.From(ctx)
	if d == nil || !accesscheck.AllowsMutation(ctx) {
		return nil
	}
	permitted := func(key string, op resource.Operation) bool {
		permission := flint.ResourcePermission(key, op)
		scopes, err := d.Grants(ctx, permission)
		return err == nil && len(scopes) > 0 && d.Check(ctx, permission, scopes...) == nil
	}
	var out []Tool
	for _, t := range c.Tools {
		if c.Authorize(ctx, t, "") != nil {
			continue
		}
		if s, ok := c.Sections[t.Resource]; ok {
			if !flint.Can(ctx, s.Permission) || s.Source.Authorize(ctx, resource.List) != nil {
				continue
			}
		} else if !permitted(t.Resource, resource.List) || t.CanApply && !permitted(t.Resource, resource.Update) {
			continue
		}
		if c.hasProvider(ctx, t, "") {
			out = append(out, t)
		}
	}
	return out
}

func (c Config) hasProvider(ctx context.Context, t Tool, id string) bool {
	return slices.ContainsFunc(c.Providers, func(p ProviderConfig) bool {
		return p.allows(t) && (p.policy == nil || p.policy(ctx, t, id))
	})
}

type toolRef struct {
	Resource string `json:"resource"`
	Field    string `json:"field"`
	Task     string `json:"task"`
}

func (t Tool) ref() toolRef { return toolRef{Resource: t.Resource, Field: t.Field, Task: t.Task} }

func (c Config) lookup(key toolRef) (Tool, bool) {
	for _, tool := range c.Tools {
		if tool.ref() == key {
			return tool, true
		}
	}
	return Tool{}, false
}

type request struct {
	Tool      toolRef  `json:"tool"`
	ID        string   `json:"id"`
	Locale    string   `json:"locale"`
	Version   string   `json:"version"`
	Text      string   `json:"text"`
	Confirmed bool     `json:"confirmed"`
	Records   []record `json:"records"`
}

type reply struct {
	Text    string               `json:"text"`
	Version string               `json:"version,omitempty"`
	Changes []mcp.ProposalChange `json:"changes,omitempty"`
	Records []record             `json:"records,omitempty"`
}

func (c Config) handler(apply bool) web.Handler {
	return func(r *web.Request) *web.Response {
		q, failure := panelweb.ReadJSON[request](r)
		if failure != nil {
			return failure
		}
		t, ok := c.lookup(q.Tool)
		if !ok || !validSelection(t, q, apply) {
			return web.Abort(http.StatusUnprocessableEntity)
		}
		ctx := r.Context()
		if q.Records == nil && (c.Authorize(ctx, t, q.ID) != nil || !c.hasProvider(ctx, t, q.ID)) {
			return web.Abort(http.StatusForbidden)
		}
		ops, err := c.bind(ctx, t)
		if err != nil {
			return web.Abort(http.StatusForbidden)
		}
		result, err := c.run(ctx, ops, t, q, apply)
		switch {
		case errors.Is(err, mcp.ErrConflict):
			return web.Abort(http.StatusConflict)
		case errors.Is(err, errUnavailable):
			return web.Abort(http.StatusBadGateway)
		case err != nil:
			return web.Abort(http.StatusForbidden)
		}
		return web.JSON(result).WithHeader("Cache-Control", "private, no-store")
	}
}

func (c Config) bind(ctx context.Context, t Tool) (mcp.AgentOperations, error) {
	if s, ok := c.Sections[t.Resource]; ok {
		return ext.MCP(flint.From(ctx)).AgentSection(ctx, t.Resource, t.Field, s.Permission, s.Source)
	}
	spec := mcp.Resource{Key: t.Resource, Detail: []string{t.Field}}
	if t.CanApply {
		spec.ProposeUpdate = []string{t.Field}
	}
	return ext.MCP(flint.From(ctx)).AgentOperations(ctx, spec)
}

func validRequest(t Tool, q request, apply bool) bool {
	if len(t.Locales) == 0 && q.Locale != "" || len(t.Locales) > 0 && !slices.Contains(t.Locales, q.Locale) {
		return false
	}
	if apply {
		return t.CanApply && q.Confirmed && q.Version != "" && validText(q.Text)
	}
	return !q.Confirmed && q.Text == "" && q.Version == ""
}

func validText(value string) bool {
	return len(value) <= 32768 && strings.TrimSpace(value) != "" && utf8.ValidString(value)
}

var errUnavailable = errors.New("no model produced a draft")

type operations interface {
	Read(ctx context.Context, key, id string) (map[string]any, error)
	ReadForReview(ctx context.Context, key, id string) (map[string]any, error)
	Prepare(ctx context.Context, key string, changes []mcp.Change) (mcp.AgentCommand, error)
	Apply(ctx context.Context, command mcp.AgentCommand) error
}

func (t Tool) read(ctx context.Context, ops operations, id string) (map[string]any, error) {
	if t.CanApply {
		return ops.ReadForReview(ctx, t.Resource, id)
	}
	return ops.Read(ctx, t.Resource, id)
}

func (c Config) run(ctx context.Context, ops operations, t Tool, q request, apply bool) (reply, error) {
	if q.Records != nil {
		return c.batch(ctx, ops, t, q.Records, apply)
	}
	var provider ProviderConfig
	if !apply {
		row, err := t.read(ctx, ops, q.ID)
		if err != nil {
			return reply{}, err
		}
		text, _ := row[t.Field].(string)
		if !validText(text) {
			return reply{}, resource.ErrForbidden
		}
		q.Version, _ = row["_version"].(string)
		q.Text, provider, err = c.generate(ctx, ops, t, q, text)
		if err != nil {
			return reply{}, err
		}
		if !t.CanApply {
			return reply{Text: q.Text}, nil
		}
	}
	command, err := ops.Prepare(ctx, t.Resource, []mcp.Change{
		{ID: q.ID, Version: q.Version, Values: map[string]any{t.Field: q.Text}},
	})
	if err != nil {
		return reply{}, err
	}
	// A fallback cannot authorize output from a provider revoked during review.
	if !apply && provider.policy != nil && !provider.policy(ctx, t, q.ID) {
		return reply{}, resource.ErrForbidden
	}
	if c.Authorize(ctx, t, q.ID) != nil || ctx.Err() != nil || apply && !c.hasProvider(ctx, t, q.ID) {
		return reply{}, resource.ErrForbidden
	}
	if apply {
		if err := ops.Apply(ctx, command); err != nil {
			return reply{}, err
		}
		return reply{}, nil
	}
	return reply{Text: q.Text, Version: q.Version, Changes: command.Changes}, nil
}

func (c Config) generate(ctx context.Context, ops operations, t Tool, q request, text string) (string, ProviderConfig, error) {
	// Do not pass an authenticated request context to provider code.
	deadline := time.Now().Add(45 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	modelCtx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	stop := context.AfterFunc(ctx, cancel)
	defer stop()
	for _, p := range c.Providers {
		if !p.allows(t) || (p.policy != nil && !p.policy(ctx, t, q.ID)) {
			continue
		}
		recheck := func() error {
			if err := c.recheck(ctx, ops, t, q, text); err != nil {
				return err
			}
			// Reading a model can block. Revalidate host and provider settings
			// after that read, at the point of disclosure in either direction.
			if c.Authorize(ctx, t, q.ID) != nil || p.policy != nil && !p.policy(ctx, t, q.ID) ||
				ctx.Err() != nil || modelCtx.Err() != nil {
				return resource.ErrForbidden
			}
			return nil
		}
		if err := recheck(); err != nil {
			return "", ProviderConfig{}, err
		}
		var (
			output string
			err    error
		)
		in := Input{Task: t.Task, Locale: q.Locale, Text: text}
		if p.laravelRun != nil {
			laravelCtx := isolatedLaravelContext(modelCtx, ctx)
			output, err = p.laravelRun(laravelCtx, in)
		} else {
			//nolint:contextcheck // Only the deadline and cancellation may cross the model boundary.
			output, err = p.generate(modelCtx, in)
		}
		if modelCtx.Err() != nil || (p.policy != nil && !p.policy(ctx, t, q.ID)) {
			return "", ProviderConfig{}, resource.ErrForbidden
		}
		if err != nil || !validText(output) {
			continue
		}
		if err = recheck(); err != nil {
			return "", ProviderConfig{}, err
		}
		return output, p, nil
	}
	return "", ProviderConfig{}, errUnavailable
}

func (c Config) recheck(ctx context.Context, ops operations, t Tool, q request, text string) error {
	if ctx.Err() != nil || c.Authorize(ctx, t, q.ID) != nil {
		return resource.ErrForbidden
	}
	row, err := t.read(ctx, ops, q.ID)
	if err != nil {
		return err
	}
	current, _ := row[t.Field].(string)
	version, _ := row["_version"].(string)
	if current != text || version != q.Version {
		return mcp.ErrConflict
	}
	return nil
}

//nolint:containedctx // Custom context.Context wrapper isolating Laravel AI runtime values from HTTP request scope.
type laravelRuntimeContext struct {
	context.Context
	appCtx context.Context
}

// isolatedLaravelContext carries modelCtx's deadline/cancellation and forwards
// only core Laravel application/AI runtime scope values from reqCtx, stripping
// HTTP request, session, authentication, Flint principal, and host values.
func isolatedLaravelContext(modelCtx, reqCtx context.Context) context.Context {
	return laravelRuntimeContext{Context: modelCtx, appCtx: reqCtx}
}

func (c laravelRuntimeContext) Value(key any) any {
	if key == nil || c.appCtx == nil {
		return nil
	}
	t := reflect.TypeOf(key)
	if t == nil {
		return nil
	}
	pkg := t.PkgPath()
	// Explicitly allow only Laravel app-level runtime packages (config, ai, root,
	// and internal container/scope bindings) and explicitly exclude web/auth/session
	// packages (public and internal) so request identity and cookies never leak into LLM calls.
	if strings.HasPrefix(pkg, "go.laravel.com/web") ||
		strings.HasPrefix(pkg, "go.laravel.com/auth") ||
		strings.HasPrefix(pkg, "go.laravel.com/session") ||
		strings.HasPrefix(pkg, "go.laravel.com/inertia") ||
		strings.HasPrefix(pkg, "go.laravel.com/internal/web") ||
		strings.HasPrefix(pkg, "go.laravel.com/internal/auth") ||
		strings.HasPrefix(pkg, "go.laravel.com/internal/session") ||
		strings.HasPrefix(pkg, "go.laravel.com/internal/inertia") ||
		strings.HasPrefix(pkg, "go.laravel.com/internal/request") ||
		strings.HasPrefix(pkg, "go.laravel.com/internal/cookie") {
		return nil
	}
	if pkg == "go.laravel.com" ||
		pkg == "go.laravel.com/ai" ||
		pkg == "go.laravel.com/config" ||
		strings.HasPrefix(pkg, "go.laravel.com/internal/") {
		return c.appCtx.Value(key)
	}
	return nil
}
