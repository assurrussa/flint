package mcp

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
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

// MCPRemote permits an active member to grant and use remote MCP access.
const MCPRemote = "mcp.remote"

// Identity is the verified user access token projection from the host.
// The HTTP adapter never passes the raw token to the panel.
type Identity struct {
	Issuer, Subject, ClientID string
	Audience, Scopes          []string
	IssuedAt, ExpiresAt       time.Time
}

// RemoteClient pins an OAuth client ID to its maximum set of operations on resources.
type RemoteClient struct {
	DirectCreate, DirectUpdate, BulkUpdate, QueueUpdate []string
	Summary                                             []string
	ID, Name                                            string
	Read, ProposeCreate, ProposeUpdate                  []string
}

// RemoteConfig belongs to the transport. ResolveAccount returns the unique,
// trusted subject for an existing principal at Issuer. It must fail closed.
type RemoteConfig struct {
	URL, Issuer    string
	Clients        []RemoteClient
	ResolveAccount func(ctx context.Context, actor panel.Principal) (string, error)
	Stdio          bool
	StdioReadOnly  []string
}

// RemoteModule shares the panel's model plans across optional transports.
// Applications normally use integrations/mcp.Remote.
func RemoteModule(cfg Config, remote RemoteConfig, transport laravel.Package, specs ...Resource) panelweb.Module {
	mod := Module(cfg, transport, specs...)
	pkg, _ := mod.Package.(mcpPackage)
	remote.StdioReadOnly = slices.Clone(remote.StdioReadOnly)
	remote.Clients = slices.Clone(remote.Clients)
	for i := range remote.Clients {
		client := &remote.Clients[i]
		client.Read = slices.Clone(client.Read)
		client.DirectCreate = slices.Clone(client.DirectCreate)
		client.DirectUpdate = slices.Clone(client.DirectUpdate)
		client.BulkUpdate = slices.Clone(client.BulkUpdate)
		client.QueueUpdate = slices.Clone(client.QueueUpdate)
		client.Summary = slices.Clone(client.Summary)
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
			clearWriteSpec(&pkg.specs[i])
			pkg.specs[i].ProposeCreate, pkg.specs[i].ProposeUpdate = nil, nil
		}
	}
	mod.Package = pkg
	mod.Migrations = append(mod.Migrations, mcpRemoteMigration())
	declareStorage(&mod)
	return mod
}

func (s *Service) stdio() bool { return s.remote == nil || s.remote.Stdio }

func (s *Service) validateRemote() error {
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
		if !s.validClientWrites(client) {
			return errors.New("flint: invalid MCP client write selection")
		}
		for i, key := range client.Summary {
			if !slices.Contains(client.Read, key) || len(s.spec(key).Summary) == 0 || slices.Contains(client.Summary[:i], key) {
				return errors.New("flint: invalid remote MCP summary")
			}
		}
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

func (c *RemoteConfig) client(id string) (RemoteClient, error) {
	for _, client := range c.Clients {
		if client.ID == id {
			return client, nil
		}
	}
	return RemoteClient{}, resource.ErrForbidden
}

func (c *RemoteConfig) clientKey(id string) string {
	return panel.OperationHash(c.URL, c.Issuer, id)
}

func (c *RemoteConfig) binding(ctx context.Context, actor panel.Principal, id string) (string, error) {
	sub, err := c.ResolveAccount(ctx, actor)
	if err != nil || !validMCPLabel(sub, 4096) {
		return "", resource.ErrForbidden
	}
	return panel.OperationHash(c.clientKey(id), sub), nil
}

func (s *Service) remotePermission(ctx context.Context) error {
	return s.host.CheckBoundPermission(ctx, MCPRemote, false)
}

// A session lasts one HTTP request. Bind the final response to the very same
// grant and access generation that admitted the request, even on reissue.
type mcpRemoteSession struct {
	row                              mcpRemoteRow
	propose, browser, summary, write bool
	options, returned                map[remoteOperation]bool
	expiry                           time.Time
	generation                       uint64

	mu        sync.Mutex
	disclosed map[string]bool
	snapshots map[string]bool
}

// OpenRemoteMCP admits one HTTP request after verification by the host.
func (s *Service) OpenRemoteMCP(ctx context.Context, identity Identity) (*Reader, error) {
	if s == nil || s.remote == nil {
		return nil, panel.ErrOperationUnavailable
	}
	prefix, ok := s.host.Active(ctx)
	if !ok {
		return nil, panel.ErrPanelNotRegistered
	}
	ctx = panelstore.WithPrefix(panelstore.OperationWriter(ctx), prefix)
	row, err := s.remote.lookup(ctx, identity)
	if err != nil {
		return nil, err
	}
	session := &mcpRemoteSession{
		row: row, expiry: identity.ExpiresAt, disclosed: make(map[string]bool), snapshots: make(map[string]bool),
		write:   slices.Contains(identity.Scopes, "flint.write"),
		propose: slices.Contains(identity.Scopes, "flint.propose"), returned: make(map[remoteOperation]bool),
	}
	reader := &Reader{service: s, remote: session}
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return nil, err
	}
	session.generation = call.generation
	reader.summary = reader.summaryTool(ctx, call)
	if call.service.remoteProposals {
		reader.remoteTools(ctx, call)
		reader.commands = call.commandTool(ctx)
		reader.createCommands = call.createCommandTool(ctx)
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

func (c *RemoteConfig) lookup(ctx context.Context, id Identity) (mcpRemoteRow, error) {
	var empty mcpRemoteRow
	now := date.Now(ctx)
	if id.Issuer != c.Issuer || !validMCPLabel(id.Subject, 4096) || !slices.Contains(id.Audience, c.URL) ||
		id.IssuedAt.IsZero() || id.IssuedAt.After(now) || !id.ExpiresAt.After(now) {
		return empty, auth.ErrUnauthenticated
	}
	if _, err := c.client(id.ClientID); err != nil || !slices.Contains(id.Scopes, "flint.read") {
		return empty, resource.ErrForbidden
	}
	key := c.clientKey(id.ClientID)
	row, err := remoteGrants(ctx).WhereEq(remoteIdentityKey, panel.OperationHash(key, id.Subject)).
		WhereEq(mcpRevoked, 0).First[mcpRemoteRow](ctx)
	if err != nil && !db.IsNotFound(err) {
		return empty, rbac.ErrUnavailable
	}
	if err != nil || row.ClientKey != key || row.ClientID != id.ClientID || id.IssuedAt.Unix() <= row.CreatedAt {
		return empty, resource.ErrForbidden
	}
	return row, nil
}

// RemoteGrantID is an opaque audit identifier. Local readers have no remote grant.
func (reader *Reader) RemoteGrantID() string {
	if reader.remote == nil {
		return ""
	}
	return reader.remote.row.ID
}

// CheckRemote repeats admission and the resource policies for this request's
// buffered response. Ordinary reads check row visibility during the query.
// Proposal snapshots also require a current review of the record and relations.
func (reader *Reader) CheckRemote(ctx context.Context) error {
	if reader.remote == nil {
		return resource.ErrForbidden
	}
	ctx, call, err := reader.begin(ctx)
	if err != nil {
		return err
	}
	session := reader.remote
	session.mu.Lock()
	summary := session.summary
	keys := slices.Sorted(maps.Keys(session.disclosed))
	returned := maps.Clone(session.returned)
	snapshots := slices.Collect(maps.Keys(session.snapshots))
	session.mu.Unlock()
	if summary {
		if err = call.service.host.CheckBoundPermission(ctx, MCPSummary, true); err != nil {
			return err
		}
	}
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
	if err := call.checkReadPolicies(ctx, keys); err != nil {
		return err
	}
	if call.remote == nil {
		return nil
	}
	session := call.remote
	session.mu.Lock()
	for _, key := range keys {
		session.disclosed[key] = true
	}
	session.mu.Unlock()
	return nil
}

func (reader *Reader) beginRemote(ctx context.Context) (context.Context, *mcpCall, error) {
	s, session := reader.service, reader.remote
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
		return auth.ErrUnauthenticated
	}
	return ctx.Err()
}
