// Package flintmcp exposes selected Flint model resources to MCP clients.
// Install New or Remote alongside the panel's CRUD and settings modules.
package flintmcp

import (
	"errors"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/mcp"
)

// Config supplies the host's optional scope binding.
type Config = mcp.Config

// ResourceSpec describes explicit reads and proposals. Its methods return copies,
// so a base declaration can safely be reused.
type ResourceSpec struct {
	spec    mcp.Resource
	invalid bool
}

// Resource selects an installed model by its registered key.
func Resource(key string) ResourceSpec {
	return ResourceSpec{spec: mcp.Resource{Key: key}}
}

// List enables listing the selected index fields.
func (r ResourceSpec) List(fields ...string) ResourceSpec {
	r.invalid = r.invalid || r.spec.List != nil || len(fields) == 0
	r.spec.List = append([]string{}, fields...)
	return r
}

// Detail enables reading the selected detail fields of an active record.
func (r ResourceSpec) Detail(fields ...string) ResourceSpec {
	r.invalid = r.invalid || r.spec.Detail != nil || len(fields) == 0
	r.spec.Detail = append([]string{}, fields...)
	return r
}

// ProposeCreate declares all input fields for a creation proposal.
func (r ResourceSpec) ProposeCreate(fields ...string) ResourceSpec {
	r.invalid = r.invalid || r.spec.ProposeCreate != nil || len(fields) == 0
	r.spec.ProposeCreate = append([]string{}, fields...)
	return r
}

// ProposeUpdate declares the fields accepted in an update proposal.
func (r ResourceSpec) ProposeUpdate(fields ...string) ResourceSpec {
	r.invalid = r.invalid || r.spec.ProposeUpdate != nil || len(fields) == 0
	r.spec.ProposeUpdate = append([]string{}, fields...)
	return r
}

// DirectCreate explicitly permits requesting this operation on the selected fields.
func (r ResourceSpec) DirectCreate(keys ...string) ResourceSpec {
	r.invalid = r.invalid || r.spec.DirectCreate != nil || len(keys) == 0
	r.spec.DirectCreate = append([]string{}, keys...)
	return r
}

// DirectUpdate explicitly permits requesting this operation on the selected fields.
func (r ResourceSpec) DirectUpdate(keys ...string) ResourceSpec {
	r.invalid = r.invalid || r.spec.DirectUpdate != nil || len(keys) == 0
	r.spec.DirectUpdate = append([]string{}, keys...)
	return r
}

// BulkUpdate explicitly permits requesting this operation on the selected fields.
func (r ResourceSpec) BulkUpdate(keys ...string) ResourceSpec {
	r.invalid = r.invalid || r.spec.BulkUpdate != nil || len(keys) == 0
	r.spec.BulkUpdate = append([]string{}, keys...)
	return r
}

// QueueUpdate explicitly permits requesting this operation on the selected fields.
func (r ResourceSpec) QueueUpdate(keys ...string) ResourceSpec {
	r.invalid = r.invalid || r.spec.QueueUpdate != nil || len(keys) == 0
	r.spec.QueueUpdate = append([]string{}, keys...)
	return r
}

// Summary allows explicitly consented counts and sums of these integer list fields.
func (r ResourceSpec) Summary(fields ...string) ResourceSpec {
	r.invalid = r.invalid || r.spec.Summary != nil || len(fields) == 0
	r.spec.Summary = append([]string{}, fields...)
	return r
}

// Filters permits the selected registered filter keys on lists.
func (r ResourceSpec) Filters(keys ...string) ResourceSpec {
	r.invalid = r.invalid || r.spec.Filters != nil || len(keys) == 0
	r.spec.Filters = append([]string{}, keys...)
	return r
}

// Sorts permits the selected sortable index fields.
func (r ResourceSpec) Sorts(keys ...string) ResourceSpec {
	r.invalid = r.invalid || r.spec.Sorts != nil || len(keys) == 0
	r.spec.Sorts = append([]string{}, keys...)
	return r
}

// PageSize fixes the number of rows requested from the resource per page.
func (r ResourceSpec) PageSize(size int) ResourceSpec {
	r.invalid = r.invalid || r.spec.PageSize != 0 || size <= 0
	r.spec.PageSize = size
	return r
}

// New registers personal key management and the flint:mcp stdio command.
func New(cfg Config, resources ...ResourceSpec) flint.Module {
	specs, err := declarations(resources)
	return mcp.Module(cfg, command{invalid: err}, specs...)
}

func declarations(resources []ResourceSpec) ([]mcp.Resource, error) {
	specs := make([]mcp.Resource, len(resources))
	var err error
	for i, r := range resources {
		if r.invalid {
			err = errors.New("flint: MCP options must be specified once with nonempty selections and positive page size")
		}
		specs[i] = r.spec
	}
	return specs, err
}
