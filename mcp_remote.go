package flint

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/resource"
)

// MCPRemote permits an active member to grant and use remote MCP access.
const MCPRemote = "mcp.remote"

// MCPIdentity is the verified user access token projection from the host.
// The HTTP adapter never passes the raw token to the panel.
type MCPIdentity struct {
	Issuer, Subject, ClientID string
	Audience, Scopes          []string
	IssuedAt, ExpiresAt       time.Time
}

// MCPRemoteClient pins an OAuth client ID to its maximum set of operations on resources.
type MCPRemoteClient struct {
	ID, Name                           string
	Read, ProposeCreate, ProposeUpdate []string
}

// MCPRemoteConfig belongs to the transport. ResolveAccount returns the unique,
// trusted subject for an existing principal at Issuer. It must fail closed.
type MCPRemoteConfig struct {
	URL, Issuer    string
	Clients        []MCPRemoteClient
	ResolveAccount func(context.Context, Principal) (string, error)
	Stdio          bool
	StdioReadOnly  []string
}

// MCPRemoteModule shares the panel's model plans across optional transports.
// Applications normally use integrations/mcp.Remote.
func MCPRemoteModule(cfg MCPConfig, remote MCPRemoteConfig, transport laravel.Package, specs ...MCPResource) Module {
	mod := MCPModule(cfg, transport, specs...)
	pkg, _ := mod.Package.(mcpPackage)
	remote.StdioReadOnly = slices.Clone(remote.StdioReadOnly)
	remote.Clients = slices.Clone(remote.Clients)
	for i := range remote.Clients {
		client := &remote.Clients[i]
		client.Read = slices.Clone(client.Read)
		client.ProposeCreate = slices.Clone(client.ProposeCreate)
		client.ProposeUpdate = slices.Clone(client.ProposeUpdate)
	}
	pkg.remote = &remote
	if !remote.Stdio {
		mod.Migrations = mod.Migrations[1:]
	}
	if (!remote.Stdio || remote.StdioReadOnly != nil) && !remote.enablesProposals() {
		if remote.Stdio {
			mod.Migrations = mod.Migrations[:1]
		} else {
			mod.Migrations = nil
		}
		for i := range pkg.specs {
			pkg.specs[i].ProposeCreate, pkg.specs[i].ProposeUpdate = nil, nil
		}
	}
	mod.Package = pkg
	mod.Migrations = append(mod.Migrations, mcpRemoteMigration())
	return mod
}

func (s *mcpService) stdio() bool { return s.remote == nil || s.remote.Stdio }

func (s *mcpService) validateRemote() error {
	c := s.remote
	if c.ResolveAccount == nil || c.URL == "" || c.Issuer == "" || len(c.Clients) == 0 {
		return errors.New("flint: remote MCP requires a resource URL, issuer, account binding and clients")
	}
	seen := make(map[string]bool)
	for _, client := range c.Clients {
		if !validMCPLabel(client.ID, 512) || !validMCPLabel(client.Name, 80) || seen[client.ID] || len(client.Read) == 0 {
			return errors.New("flint: invalid or duplicate remote MCP client")
		}
		seen[client.ID] = true
		if !s.validReadKeys(client.Read) || !s.validProposalKeys(client, client.ProposeCreate, resource.Create) ||
			!s.validProposalKeys(client, client.ProposeUpdate, resource.Update) {
			return errors.New("flint: invalid or duplicate remote MCP resource, operation or dependency")
		}
	}
	return nil
}

func validMCPLabel(value string, maxSize int) bool {
	return value != "" && strings.TrimSpace(value) == value && utf8.ValidString(value) &&
		utf8.RuneCountInString(value) <= maxSize && !strings.ContainsAny(value, "\x00\r\n")
}

func (c *MCPRemoteConfig) client(id string) (MCPRemoteClient, error) {
	for _, client := range c.Clients {
		if client.ID == id {
			return client, nil
		}
	}
	return MCPRemoteClient{}, resource.ErrForbidden
}

func (c *MCPRemoteConfig) clientKey(id string) string {
	return panel.OperationHash(c.URL, c.Issuer, id)
}

func (c *MCPRemoteConfig) binding(ctx context.Context, actor Principal, id string) (string, error) {
	sub, err := c.ResolveAccount(ctx, actor)
	if err != nil || !validMCPLabel(sub, 4096) {
		return "", resource.ErrForbidden
	}
	return panel.OperationHash(c.clientKey(id), sub), nil
}

func (s *mcpService) remotePermission(ctx context.Context) error {
	d, err := s.panel.boundAccess(ctx)
	if err != nil {
		return err
	}
	ok, err := d.view.Allows(MCPRemote)
	if err != nil {
		return err
	}
	if !ok {
		return resource.ErrForbidden
	}
	return d.Check(ctx, MCPRemote)
}

// A session lasts one HTTP request. Bind the final response to the very same
// grant and access generation that admitted the request, even on reissue.
type mcpRemoteSession struct {
	row               mcpRemoteRow
	propose, browser  bool
	options, returned map[remoteOperation]bool
	expiry            time.Time
	generation        uint64

	mu        sync.Mutex
	disclosed map[string]bool
	snapshots map[string]bool
}

// OpenRemoteMCP admits one HTTP request after verification by the host.
func (p *Panel) OpenRemoteMCP(ctx context.Context, identity MCPIdentity) (*MCPReader, error) {
	ops := p.operations.Load()
	if ops == nil || ops.app != config.From(ctx) {
		return nil, ErrPanelNotRegistered
	}
	if ops.mcp == nil || ops.mcp.remote == nil {
		return nil, ErrOperationUnavailable
	}
	ctx = panelstore.WithPrefix(panelstore.OperationWriter(ctx), ops.prefix)
	row, err := ops.mcp.remote.lookup(ctx, identity)
	if err != nil {
		return nil, err
	}
	session := &mcpRemoteSession{
		row: row, expiry: identity.ExpiresAt, disclosed: make(map[string]bool), snapshots: make(map[string]bool),
		propose: slices.Contains(identity.Scopes, "flint.propose"), returned: make(map[remoteOperation]bool),
	}
	reader := &MCPReader{ops: ops, remote: session}
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return nil, err
	}
	session.generation = call.generation
	if call.service.remoteProposals {
		reader.remoteTools(ctx, call)
	}
	if err = call.finish(ctx); err != nil {
		return nil, err
	}
	now := date.Now(ctx).Unix()
	if row.LastUsedAt < now {
		_, err = remoteGrants(ctx).WhereEq("id", row.ID).WhereEq(mcpRevoked, 0).WhereLt("last_used_at", now).
			Update(ctx, db.Values{"last_used_at": now})
		if err != nil {
			return nil, err
		}
	}
	return reader, nil
}

func (c *MCPRemoteConfig) lookup(ctx context.Context, id MCPIdentity) (mcpRemoteRow, error) {
	var empty mcpRemoteRow
	now := date.Now(ctx)
	if id.Issuer != c.Issuer || !validMCPLabel(id.Subject, 4096) || !slices.Contains(id.Audience, c.URL) ||
		id.IssuedAt.IsZero() || id.IssuedAt.After(now) || !id.ExpiresAt.After(now) {
		return empty, ErrUnauthenticated
	}
	if _, err := c.client(id.ClientID); err != nil || !slices.Contains(id.Scopes, "flint.read") {
		return empty, resource.ErrForbidden
	}
	key := c.clientKey(id.ClientID)
	row, err := remoteGrants(ctx).WhereEq(remoteIdentityKey, panel.OperationHash(key, id.Subject)).
		WhereEq(mcpRevoked, 0).First[mcpRemoteRow](ctx)
	if err != nil && !db.IsNotFound(err) {
		return empty, ErrAccessUnavailable
	}
	if err != nil || row.ClientKey != key || row.ClientID != id.ClientID || id.IssuedAt.Unix() <= row.CreatedAt {
		return empty, resource.ErrForbidden
	}
	return row, nil
}

// RemoteGrantID is an opaque audit identifier. Local readers have no remote grant.
func (reader *MCPReader) RemoteGrantID() string {
	if reader.remote == nil {
		return ""
	}
	return reader.remote.row.ID
}

// CheckRemote repeats admission and the resource policies for this request's
// buffered response. Ordinary reads check row visibility during the query.
// Proposal snapshots also require a current review of the record and relations.
func (reader *MCPReader) CheckRemote(ctx context.Context) error {
	if reader.remote == nil {
		return resource.ErrForbidden
	}
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return err
	}
	session := reader.remote
	session.mu.Lock()
	keys := slices.Sorted(maps.Keys(session.disclosed))
	returned := maps.Clone(session.returned)
	snapshots := slices.Collect(maps.Keys(session.snapshots))
	session.mu.Unlock()
	for _, id := range snapshots {
		row, e := findProposal(ctx, proposalRows(ctx).WhereEq("id", id).WhereEq(proposalOwner, call.owner()))
		if e != nil {
			return e
		}
		if _, _, e = call.review(ctx, row); e != nil {
			return e
		}
	}
	for item := range returned {
		if _, err = call.permitted(ctx, item.key, item.op); err != nil {
			return err
		}
	}
	return call.checkReadPolicies(ctx, keys)
}

// Business policies can change without advancing the Access generation.
// Never hold the session lock while invoking application code.
func (call *mcpCall) checkReadPolicies(ctx context.Context, keys []string) error {
	for _, key := range keys {
		if err := call.service.plans[key].Authorize(ctx); err != nil {
			return err
		}
	}
	return call.finish(ctx)
}

func (call *mcpCall) finishRead(ctx context.Context, keys ...string) error {
	if call.remote == nil {
		return call.finish(ctx)
	}
	if err := call.checkReadPolicies(ctx, keys); err != nil {
		return err
	}
	session := call.remote
	session.mu.Lock()
	for _, key := range keys {
		session.disclosed[key] = true
	}
	session.mu.Unlock()
	return nil
}

func (reader *MCPReader) beginRemote(ctx context.Context) (context.Context, *mcpCall, error) {
	s, session := reader.ops.mcp, reader.remote
	row := session.row
	grant, err := s.remoteProjection(ctx, row)
	if err != nil {
		return nil, nil, err
	}
	ctx, generation, err := reader.bind(ctx, mcpActor(row.AccountID), grant.Partition)
	if err != nil {
		return nil, nil, err
	}
	if err = s.remotePermission(ctx); err != nil {
		return nil, nil, err
	}
	call := &mcpCall{service: s, remote: session, grant: grant, generation: generation}
	if session.generation != 0 {
		if err = call.finishRemote(ctx); err != nil {
			return nil, nil, err
		}
	}
	return ctx, call, nil
}

func (call *mcpCall) finishRemote(ctx context.Context) error {
	session := call.remote
	row := session.row
	s := call.service
	actor := mcpActor(row.AccountID)
	if session.generation != call.generation {
		return resource.ErrForbidden
	}
	if err := s.checkPartition(ctx, actor, call.grant.Partition); err != nil {
		return err
	}
	binding, err := s.remote.binding(ctx, actor, row.ClientID)
	if err != nil || binding != row.IdentityKey {
		return resource.ErrForbidden
	}
	if err = row.checkCurrent(ctx, call.generation); err != nil {
		return err
	}
	if !session.browser && !session.expiry.After(date.Now(ctx)) {
		return ErrUnauthenticated
	}
	return ctx.Err()
}
