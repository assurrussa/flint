package operations

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/exporting"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/resource"
)

const (
	opTotal          = "total"
	opRowsCount      = "rows_count"
	opCode           = "code"
	opKind           = "kind"
	opURL            = "url"
	opStale          = "export_stale"
	operationsTable  = "operations"
	objectsTable     = "op_objects"
	operationHistory = 7 * 24 * time.Hour
	opStatus         = "status"
	opOwner          = "owner"
	opNext           = "next_at"
	opExpiry         = "expires_at"
	opPayload        = "payload"
	opUnread         = "unread"
	opDismissed      = "dismissed_at"
	opAttempt        = "attempt"
	opProcessed      = "processed"
	opCommand        = "command_key"
	opDigest         = "digest"
	opSkipped        = "skipped"
	opFormat         = "format"
	opPurge          = "purge_at"
	opSuccessor      = "successor"
)

type operationRow struct {
	ExecRef, ExecBinding, ExecStore                       string
	ExecVersion, ExecWrites                               int
	ExecDeadline, ExecAck                                 int64
	ID, Owner, Kind, Resource, Format, Status, Code       string
	CommandKey, Digest, Payload, Successor                string
	Attempt, Processed, Total, RowsCount, Skipped, Unread int
	CreatedAt, NextAt, ExpiresAt, PurgeAt                 int64
}

type operationInput struct {
	MCPProposal  string            `json:"mcpProposal,omitempty"`
	ImportStore  string            `json:"importStore,omitempty"`
	Separate     bool              `json:"separate,omitempty"`
	ID           string            `json:"id,omitempty"`
	Actor        panel.Principal   `json:"actor,omitempty"`
	Partition    string            `json:"partition,omitempty"`
	Scope        string            `json:"scope,omitempty"`
	Browser      bool              `json:"browser,omitempty"`
	Export       exporting.Request `json:"export,omitempty"`
	Object       string            `json:"object,omitempty"`
	Checksum     string            `json:"checksum,omitempty"`
	Fingerprint  string            `json:"fingerprint,omitempty"`
	Name         string            `json:"name,omitempty"`
	ContentType  string            `json:"contentType,omitempty"`
	Size         int64             `json:"size,omitempty"`
	Mapping      map[string]int    `json:"mapping"`
	Preview      *ImportPreview    `json:"preview,omitempty"`
	Confirmation string            `json:"confirmation,omitempty"`
}

func operationTable(ctx context.Context) *db.Query {
	return db.Table(panelstore.Table(ctx, operationsTable))
}

func objectTable(ctx context.Context) *db.Query { return db.Table(panelstore.Table(ctx, objectsTable)) }

func operationMigration() db.Migration {
	return db.Migration{Name: "2026_12_13_180000_create_flint_operations", Run: func(ctx context.Context) error {
		objects := panelstore.Table(ctx, objectsTable)
		if exists, err := schema.HasTable(ctx, objects); err != nil {
			return err
		} else if !exists {
			if err := schema.Create(ctx, objects, func(t *schema.Blueprint) {
				t.String("id").Length(64).Primary()
				t.String("disk").Length(255)
				t.String("backend").Length(16)
				t.BigInteger(opExpiry)
				t.BigInteger(opNext)
			}); err != nil {
				return err
			}
		}
		ops := panelstore.Table(ctx, operationsTable)
		if exists, err := schema.HasTable(ctx, ops); err != nil {
			return err
		} else if !exists {
			if err := schema.Create(ctx, ops, operationColumns); err != nil {
				return err
			}
		}
		return operationIndexes(ctx, ops, objects)
	}}
}

func operationDismissMigration() db.Migration {
	return db.Migration{Name: "2026_12_14_120000_add_flint_operation_dismissed_at", Run: func(ctx context.Context) error {
		ops := panelstore.Table(ctx, operationsTable)
		if exists, err := schema.HasColumn(ctx, ops, opDismissed); exists || err != nil {
			return err
		}
		return schema.Alter(ctx, ops, func(t *schema.Blueprint) {
			t.BigInteger(opDismissed).Default(0)
		})
	}}
}

func operationColumns(t *schema.Blueprint) {
	t.String("id").Length(64).Primary()
	for _, col := range []string{opOwner, opCommand, opDigest, opKind, opFormat, opStatus} {
		t.String(col).Length(64)
	}
	t.String("resource").Length(255)
	t.String(opSuccessor).Length(64).Default("")
	t.String(opCode).Length(64).Default("")
	t.LongText(opPayload)
	for _, col := range []string{opAttempt, opProcessed, opRowsCount, opSkipped, opUnread, opExpiry, opPurge} {
		t.BigInteger(col).Default(0)
	}
	t.BigInteger(opTotal)
	t.BigInteger("created_at")
	t.BigInteger(opNext)
}

func operationIndexes(ctx context.Context, ops, objects string) error {
	for _, idx := range []struct {
		table, name string
		columns     []string
	}{
		{ops, "op_command_uq", []string{opCommand}},
		{ops, "op_owner_idx", []string{opOwner, "id"}},
		{ops, "op_due_idx", []string{opStatus, opNext}},
		{ops, "op_exp_idx", []string{opExpiry}},
		{ops, "op_purge_idx", []string{opPurge}},
		{objects, "op_object_idx", []string{opNext, "id"}},
	} {
		name := panelstore.Table(ctx, idx.name)
		exists, err := schema.HasIndex(ctx, idx.table, name)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if err := schema.Alter(ctx, idx.table, func(t *schema.Blueprint) {
			if idx.name == "op_command_uq" {
				t.Unique(idx.columns...).Name(name)
			} else {
				t.Index(idx.columns...).Name(name)
			}
		}); err != nil {
			return err
		}
	}
	return nil
}

func operationID(ctx context.Context) string {
	var nonce [16]byte
	_, _ = rand.Read(nonce[:])
	return fmt.Sprintf("%016x%x", date.Now(ctx).UnixNano(), nonce)
}

func (in *operationInput) seal(ctx context.Context) (string, error) {
	enc, err := crypt.From(ctx)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(in) //nolint:musttag // Persist existing Principal and export field names verbatim.
	if err != nil {
		return "", err
	}
	return enc.EncryptString(string(b)), nil
}

func (row operationRow) decode(ctx context.Context) (operationInput, error) {
	var in operationInput
	if row.Payload == "" {
		return in, ErrOperationExpired
	}
	enc, err := crypt.From(ctx)
	if err != nil {
		return in, err
	}
	raw, err := enc.DecryptString(row.Payload)
	if err != nil {
		return in, err
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil { //nolint:musttag // Read legacy Principal and export fields.
		return in, err
	}
	if in.ID != row.ID {
		return in, resource.ErrForbidden
	}
	return in, nil
}

func (row operationRow) summary(ctx context.Context) Operation {
	op := Operation{
		ID: row.ID, Kind: row.Kind, Resource: row.Resource, Format: row.Format,
		Status: row.Status, Code: row.Code, Processed: row.Processed, Rows: row.RowsCount, Skipped: row.Skipped,
		Attempt: row.Attempt, CreatedAt: time.UnixMilli(row.CreatedAt).UTC(), Unread: row.Unread != 0,
		Superseded: row.Successor != "",
	}
	if row.Code == reconciling && !dismissibleOperation(row.Status) {
		op.Status = OperationRunning
	} else if row.Status == operationRetry {
		op.Status = OperationQueued
	}
	if row.Total >= 0 {
		op.Total = &row.Total
	}
	if row.ExpiresAt > 0 {
		expires := time.UnixMilli(row.ExpiresAt).UTC()
		op.ExpiresAt = &expires
		if row.Status == OperationReady && !date.Now(ctx).Before(expires) {
			op.Status, op.Code = OperationExpired, row.expirationCode()
		}
	}
	return op
}

func lookupOperation(ctx context.Context, q *db.Query) (operationRow, error) {
	row, err := q.First[operationRow](ctx)
	if db.IsNotFound(err) {
		err = resource.ErrNotFound
	}
	return row, err
}

func validOperationID(id string) bool {
	if len(id) != 48 || strings.ToLower(id) != id {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func findOperation(ctx context.Context, owner operationOwner, id string) (operationRow, error) {
	if !validOperationID(id) {
		return operationRow{}, resource.ErrNotFound
	}
	return lookupOperation(ctx, operationTable(ctx).WhereEq(opOwner, owner.key).WhereEq("id", id))
}

type operationCommand struct {
	key, kind, resource, format, parent string
	total                               int
	in                                  operationInput
}

func (c *operationCommand) prepare(ctx context.Context, owner operationOwner) (operationRow, error) {
	if !validCommandKey(c.key) {
		return operationRow{}, resource.ErrInvalidQuery
	}
	digest, err := c.digest()
	if err != nil {
		return operationRow{}, err
	}
	row := operationRow{
		ID: operationID(ctx), Owner: owner.key, Kind: c.kind, Resource: c.resource, Format: c.format,
		Status: OperationQueued, Total: c.total, CreatedAt: date.Now(ctx).UnixMilli(),
		CommandKey: panel.OperationHash(owner.key, c.in.Scope, c.key),
		Digest:     digest,
	}
	c.in.ID, c.in.Actor, c.in.Partition = row.ID, owner.principal, owner.partition
	row.Payload, err = c.in.seal(ctx)
	return row, err
}

// A child command is bound to an immutable preview. Replaying the command
// must not require continued access to the original file or confirmation.
func (c *operationCommand) digest() (string, error) {
	if c.parent != "" {
		if c.kind == applyKind {
			return panel.OperationHash(c.kind, c.parent), nil
		}
		mapping, err := json.Marshal(c.in.Mapping)
		return panel.OperationHash(c.kind, c.resource, c.parent, string(mapping)), err
	}
	raw, err := json.Marshal([]any{c.in.Export, c.in.Mapping, c.in.Checksum})
	return panel.OperationHash(c.kind, c.resource, c.format, string(raw)), err
}

func validCommandKey(key string) bool {
	return len(key) > 0 && len(key) <= 255 && strings.TrimSpace(key) == key
}

func (p *Service) submit(ctx context.Context, owner operationOwner, c operationCommand) (Operation, error) {
	row, err := c.prepare(ctx, owner)
	if err != nil {
		return Operation{}, err
	}
	if err := p.bindExecution(ctx, &row, &c.in); err != nil {
		return Operation{}, err
	}
	saved, err := db.TransactionValue(ctx, func(tx context.Context) (operationRow, error) {
		n, err := operationTable(tx).InsertOrIgnore(tx, db.Values{
			"id": row.ID, opOwner: row.Owner, opCommand: row.CommandKey,
			opDigest: row.Digest, opKind: row.Kind, "resource": row.Resource, opFormat: row.Format, opStatus: row.Status,
			"created_at": row.CreatedAt, opTotal: row.Total, opPayload: row.Payload, opNext: row.CreatedAt,
			opExecRef: row.ExecRef, opExecBinding: row.ExecBinding, opExecVersion: row.ExecVersion,
			opExecStore: row.ExecStore, opExecDeadline: row.ExecDeadline,
		})
		if err != nil {
			return operationRow{}, err
		}
		if n == 0 {
			prev, err := lookupOperation(tx, operationTable(tx).WhereEq(opCommand, row.CommandKey).SharedLock())
			if err == nil && prev.Digest != row.Digest {
				return operationRow{}, ErrOperationConflict
			}
			return prev, err
		}
		if c.parent != "" {
			count, err := operationTable(tx).WhereEq("id", c.parent).WhereEq(opOwner, row.Owner).WhereEq(opSuccessor, "").
				WhereEq(opStatus, OperationReady).WhereGt(opExpiry, date.Now(tx).UnixMilli()).Update(tx, db.Values{opSuccessor: row.ID})
			if err != nil {
				return operationRow{}, err
			}
			if count != 1 {
				return operationRow{}, ErrOperationConflict
			}
		}
		if c.in.Object != "" {
			if err := holdObject(tx, c.in.Object, date.Now(tx).Add(operationHistory)); err != nil {
				return operationRow{}, err
			}
		}
		return row, nil
	})
	if err != nil {
		return Operation{}, err
	}
	// A failed handoff is recoverable from the committed row even if the caller disconnects.
	if saved.ID == row.ID && row.Kind == mcpKind {
		if err = db.AfterCommit(ctx, func(committed context.Context) error {
			_ = p.offerOperation(committed, saved)
			return nil
		}); err != nil {
			return Operation{}, err
		}
	} else if saved.ID == row.ID {
		_ = p.offerOperation(ctx, saved)
	}
	return saved.summary(ctx), nil
}

func readyOperation(ctx context.Context, row operationRow, kind string) error {
	if row.Kind != kind {
		return resource.ErrNotFound
	}
	switch row.summary(ctx).Status {
	case OperationReady:
		if row.Code == appliedUnavailable {
			return ErrOperationExpired
		}
		return nil
	case OperationExpired:
		if row.Code == opStale {
			return ErrExportStale
		}
		return ErrOperationExpired
	case OperationFailed:
		return panel.ErrOperationUnavailable
	default:
		return ErrOperationPending
	}
}

var errLostAttempt = errors.New("flint: operation attempt superseded")
