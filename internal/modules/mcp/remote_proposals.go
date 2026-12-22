package mcp

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/config"

	"github.com/assurrussa/flint/internal/adminauth"
	"github.com/assurrussa/flint/internal/mcpwire"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

func (c *RemoteConfig) enablesProposals() bool {
	return slices.ContainsFunc(c.Clients, func(client RemoteClient) bool {
		return len(client.ProposeCreate)+len(client.ProposeUpdate) != 0
	})
}

func (s *Service) configureProposals(journal bool) error {
	if err := s.installProposals(journal); err != nil {
		return err
	}
	s.localSpecs = s.specs
	if s.remote != nil {
		if err := s.validateRemote(); err != nil {
			return err
		}
		if keys := s.remote.StdioReadOnly; keys != nil {
			if !s.stdio() || !s.validReadKeys(keys) {
				return errors.New("flint: invalid remote MCP local read selection")
			}
			s.localSpecs = nil
			for _, key := range keys {
				spec := s.spec(key)
				clearWriteSpec(&spec)
				spec.ProposeCreate, spec.ProposeUpdate = nil, nil
				s.localSpecs = append(s.localSpecs, spec)
			}
		}
		s.remoteProposals = s.remote.enablesProposals()
	}
	s.localProposals = s.stdio() && slices.ContainsFunc(s.localSpecs, hasProposals)
	return nil
}

func (s *Service) ConfigureSession(app config.App, security adminauth.Settings) error {
	if s == nil {
		return nil
	}
	s.security = security
	if !s.remoteProposals {
		return nil
	}
	u, err := url.Parse(app.URL)
	if err != nil || !mcpwire.ValidAuthority(u) || u.Path != "" && u.Path != "/" ||
		u.ForceQuery || u.RawQuery != "" || strings.Contains(app.URL, "#") ||
		(u.Scheme != "https" && (app.Env != config.Local || !panelweb.IsLoopbackAppURL(app.URL))) {
		return errors.New("flint: remote MCP proposals require a trusted HTTPS APP_URL origin")
	}
	s.reviewOrigin = u.Scheme + "://" + u.Host
	return nil
}

func (s *Service) validReadKeys(keys []string) bool {
	for i, key := range keys {
		if s.plans[key] == nil || slices.Contains(keys[:i], key) {
			return false
		}
	}
	return len(keys) != 0
}

func (s *Service) validProposalKeys(client RemoteClient, keys []string, op resource.Operation) bool {
	for i, key := range keys {
		plan := s.proposals[key]
		if !slices.Contains(client.Read, key) || slices.Contains(keys[:i], key) || plan == nil || len(plan.Fields(op)) == 0 {
			return false
		}
		for _, f := range plan.Fields(op) {
			if f.Target != "" && !slices.Contains(client.Read, f.Target) {
				return false
			}
		}
	}
	return keys == nil || len(keys) > 0
}

// Apply the transport ceiling both when displaying the form and when using
// an existing grant. Widening declarations cannot add operations to a grant.
func (client RemoteClient) restrict(spec Resource) Resource {
	if !slices.Contains(client.DirectCreate, spec.Key) {
		spec.DirectCreate = nil
	}
	if !slices.Contains(client.DirectUpdate, spec.Key) {
		spec.DirectUpdate = nil
	}
	if !slices.Contains(client.BulkUpdate, spec.Key) {
		spec.BulkUpdate = nil
	}
	if !slices.Contains(client.QueueUpdate, spec.Key) {
		spec.QueueUpdate = nil
	}
	if !slices.Contains(client.Summary, spec.Key) {
		spec.Summary = nil
	}
	if !slices.Contains(client.ProposeCreate, spec.Key) {
		spec.ProposeCreate = nil
	}
	if !slices.Contains(client.ProposeUpdate, spec.Key) {
		spec.ProposeUpdate = nil
	}
	return spec
}

type remoteOperation struct {
	key string
	op  resource.Operation
}

// ProposalScopeRequired reports whether the requested operation would be
// available if this HTTP caller obtained the additional OAuth scope.
func (reader *Reader) ProposalScopeRequired(operation, resourceKey string) bool {
	session := reader.remote
	if session == nil || session.propose {
		return false
	}
	if operation == "status" {
		return len(session.options) != 0
	}
	return session.options[remoteOperation{resourceKey, resource.Operation(operation)}]
}

func (reader *Reader) remoteTools(ctx context.Context, call *mcpCall) {
	session := reader.remote
	session.options = make(map[remoteOperation]bool)
	for _, spec := range call.grant.Resources {
		for _, op := range []resource.Operation{resource.Create, resource.Update} {
			if _, err := call.eligible(ctx, spec.Key, op); err == nil {
				session.options[remoteOperation{spec.Key, op}] = true
				reader.create = reader.create || session.propose && op == resource.Create
				reader.update = reader.update || session.propose && op == resource.Update
			}
		}
	}
}

func (call *mcpCall) finishProposal(ctx context.Context, key string, op resource.Operation, id string) error {
	if call.remote != nil {
		if _, err := call.permitted(ctx, key, op); err != nil {
			return err
		}
		call.remote.mu.Lock()
		call.remote.returned[remoteOperation{key, op}] = true
		if id != "" {
			call.remote.snapshots[id] = true
		}
		call.remote.mu.Unlock()
	}
	return call.finish(ctx)
}
