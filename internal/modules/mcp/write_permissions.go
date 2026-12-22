package mcp

import (
	"context"
	"slices"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
)

const (
	MCPWrite   = "mcp.write"
	MCPBulk    = "mcp.bulk"
	versionKey = "_version"
)

type writeSelections struct {
	UpdateFields map[string][]string `json:"updateFields"`
	DirectUpdate map[string][]string `json:"directUpdate"`
	BulkUpdate   map[string][]string `json:"bulkUpdate"`
	QueueUpdate  map[string][]string `json:"queueUpdate"`
}

func clearWriteSpec(s *Resource) { s.DirectUpdate, s.BulkUpdate, s.QueueUpdate = nil, nil, nil }

func subset(fields, allowed []string) bool {
	for i, k := range fields {
		if k == "" || !slices.Contains(allowed, k) || slices.Contains(fields[:i], k) {
			return false
		}
	}
	return fields == nil || len(fields) > 0
}

func validWriteSpec(s Resource) bool {
	if len(s.DirectUpdate)+len(s.BulkUpdate) > 0 && slices.Contains(s.Detail, versionKey) {
		return false
	}
	return subset(s.DirectUpdate, s.ProposeUpdate) && subset(s.BulkUpdate, s.ProposeUpdate) && subset(s.QueueUpdate, s.BulkUpdate)
}

func (s *Service) validClientWrites(c RemoteClient) bool {
	if !subset(c.DirectUpdate, c.ProposeUpdate) || !subset(c.BulkUpdate, c.ProposeUpdate) || !subset(c.QueueUpdate, c.BulkUpdate) {
		return false
	}
	for _, k := range c.ProposeUpdate {
		spec := s.spec(k)
		if slices.Contains(c.DirectUpdate, k) && len(spec.DirectUpdate) == 0 ||
			slices.Contains(c.BulkUpdate, k) && len(spec.BulkUpdate) == 0 ||
			slices.Contains(c.QueueUpdate, k) && len(spec.QueueUpdate) == 0 {
			return false
		}
	}
	return true
}

func (s *Service) grantWrites(ctx context.Context, g *mcpGrant, w writeSelections, c *RemoteClient) error {
	for _, selection := range []map[string][]string{w.UpdateFields, w.DirectUpdate, w.BulkUpdate, w.QueueUpdate} {
		for key, fields := range selection {
			if len(g.issued(key).ProposeUpdate) == 0 || len(fields) == 0 {
				return resource.ErrInvalidQuery
			}
		}
	}
	for i, granted := range g.Resources {
		if len(granted.ProposeUpdate) == 0 {
			continue
		}
		key := granted.Key
		option := s.proposalOption(ctx, s.spec(key)).Resource
		if c != nil {
			option = c.restrict(option)
		}
		if selected, ok := w.UpdateFields[key]; ok {
			if !subset(selected, granted.ProposeUpdate) {
				return resource.ErrForbidden
			}
			granted.ProposeUpdate = selected
		}
		granted.DirectUpdate = w.DirectUpdate[key]
		granted.BulkUpdate = w.BulkUpdate[key]
		granted.QueueUpdate = w.QueueUpdate[key]
		if !validWriteSpec(granted) || !subset(granted.DirectUpdate, option.DirectUpdate) ||
			!subset(granted.BulkUpdate, option.BulkUpdate) || !subset(granted.QueueUpdate, option.QueueUpdate) {
			return resource.ErrForbidden
		}
		g.Resources[i] = granted
	}
	return nil
}

func (call *mcpCall) describeCommands(ctx context.Context, entry *CatalogEntry) {
	issued, spec := call.grant.issued(entry.Key), call.service.spec(entry.Key)
	keys := make([]string, 0, len(entry.ProposeUpdate))
	for _, f := range entry.ProposeUpdate {
		keys = append(keys, f.Key)
	}
	if len(issued.DirectUpdate) > 0 && (call.remote == nil || call.remote.write) &&
		call.service.host.CheckBoundPermission(ctx, MCPWrite, true) == nil {
		entry.DirectUpdate = intersectFields(keys, intersectFields(spec.DirectUpdate, issued.DirectUpdate))
	}
	if len(issued.BulkUpdate) > 0 && call.service.host.CheckBoundPermission(ctx, MCPBulk, true) == nil {
		entry.BulkUpdate = intersectFields(keys, intersectFields(spec.BulkUpdate, issued.BulkUpdate))
		if call.service.host.QueueAvailable() {
			entry.QueueUpdate = intersectFields(entry.BulkUpdate, intersectFields(spec.QueueUpdate, issued.QueueUpdate))
		}
	}
}

func (call *mcpCall) commandAccess(ctx context.Context, key string) CatalogEntry {
	entry := CatalogEntry{Key: key, ProposeUpdate: call.fields(ctx, key, resource.Update)}
	call.describeCommands(ctx, &entry)
	return entry
}

func (call *mcpCall) versioned(ctx context.Context, key string) bool {
	issued := call.grant.issued(key)
	if len(issued.DirectUpdate)+len(issued.BulkUpdate) == 0 {
		return false
	}
	e := call.commandAccess(ctx, key)
	return len(e.DirectUpdate)+len(e.BulkUpdate) > 0
}

func (call *mcpCall) commandTool(ctx context.Context) bool {
	for _, spec := range call.grant.Resources {
		if call.versioned(ctx, spec.Key) {
			return true
		}
	}
	return false
}

func (reader *Reader) CommandTool() bool { return reader.commands }

func RecordVersion(key, id, revision string) string {
	return panel.OperationHash("flint:version", key, id, revision)
}

type operationView struct {
	Summary      map[string][]string `json:"summary,omitempty"`
	DirectUpdate map[string][]string `json:"directUpdate,omitempty"`
	BulkUpdate   map[string][]string `json:"bulkUpdate,omitempty"`
	QueueUpdate  map[string][]string `json:"queueUpdate,omitempty"`
}

func (v *operationView) add(spec Resource) {
	for target, fields := range map[*map[string][]string][]string{
		&v.Summary: spec.Summary, &v.DirectUpdate: spec.DirectUpdate,
		&v.BulkUpdate: spec.BulkUpdate, &v.QueueUpdate: spec.QueueUpdate,
	} {
		if len(fields) > 0 {
			if *target == nil {
				*target = make(map[string][]string)
			}
			(*target)[spec.Key] = fields
		}
	}
}
