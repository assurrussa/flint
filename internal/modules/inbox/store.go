package inbox

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/resource"
)

const (
	inboxTable         = "inbox"
	inboxMessageColumn = "message"
	inboxCreated       = "created_at"
	inboxHeads         = "inbox_heads"
	inboxOwner         = "owner_key"
	inboxRead          = "read_at"
	inboxSeq           = "position_no"
)

type inboxRow struct {
	ID, Kind, Title, Message, Destination, Reference string
	CreatedAt, ReadAt, PositionNo                    int64
}

// Migration creates the inbox tables and indexes.
func Migration() db.Migration {
	return db.Migration{Name: "2026_12_15_180000_create_flint_inbox", Run: func(ctx context.Context) error {
		heads := panelstore.Table(ctx, inboxHeads)
		if exists, err := schema.HasTable(ctx, heads); err != nil {
			return err
		} else if !exists {
			if err = schema.Create(ctx, heads, func(t *schema.Blueprint) {
				t.String(inboxOwner).Length(64).Primary()
				t.BigInteger(inboxSeq).Default(0)
			}); err != nil {
				return err
			}
		}
		name := panelstore.Table(ctx, inboxTable)
		if exists, err := schema.HasTable(ctx, name); err != nil {
			return err
		} else if !exists {
			if err = schema.Create(ctx, name, inboxColumns); err != nil {
				return err
			}
		}
		for _, idx := range []struct {
			name   string
			fields []string
		}{
			{"inbox_history_idx", []string{inboxOwner, inboxSeq}},
			{"inbox_unread_idx", []string{inboxOwner, inboxRead, inboxSeq}},
		} {
			key := panelstore.Table(ctx, idx.name)
			exists, err := schema.HasIndex(ctx, name, key)
			if err != nil {
				return err
			}
			if !exists {
				if err = schema.Alter(ctx, name, func(t *schema.Blueprint) { t.Index(idx.fields...).Name(key) }); err != nil {
					return err
				}
			}
		}
		return nil
	}}
}

func inboxColumns(t *schema.Blueprint) {
	t.String("id").Length(64).Primary()
	t.String(inboxOwner).Length(64)
	t.BigInteger(inboxSeq)
	t.String("kind").Length(64)
	t.String("title").Length(255)
	t.Text(inboxMessageColumn)
	t.String("destination").Length(255)
	t.Text("reference")
	t.BigInteger(inboxCreated)
	t.BigInteger(inboxRead).Default(0)
}

func inboxRows(ctx context.Context, owner string) *db.Query {
	return db.Table(panelstore.Table(ctx, inboxTable)).WhereEq(inboxOwner, owner)
}

// Acquire the same owner lock before inserting or marking messages read. This
// keeps single-row and range updates from taking index locks in opposite orders.
// A write first also avoids upgrading a SQLite read transaction.
func lockInbox(ctx context.Context, owner string) error {
	key := []string{inboxOwner}
	_, err := db.Table(panelstore.Table(ctx, inboxHeads)).Upsert(ctx, []db.Values{{inboxOwner: owner}}, key, key)
	return err
}

// Serialize deliveries only within one inbox. Timestamps and auto-increment IDs
// can be allocated before an earlier delivery commits. A snapshot must never
// include a still invisible message in a later "mark all" request.
func storeInbox(ctx context.Context, owner string, msg Message) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := lockInbox(tx, owner); err != nil {
			return err
		}
		heads := db.Table(panelstore.Table(tx, inboxHeads))
		head, err := heads.WhereEq(inboxOwner, owner).LockForUpdate().First[struct{ PositionNo int64 }](tx)
		if err != nil {
			return err
		}
		next := head.PositionNo + 1
		id := panel.OperationHash(owner, msg.IdempotencyKey)
		n, err := db.Table(panelstore.Table(tx, inboxTable)).InsertOrIgnore(tx, db.Values{
			"id": id, inboxOwner: owner, inboxSeq: next, "kind": msg.Kind, "title": msg.Title, inboxMessageColumn: msg.Message,
			"destination": msg.Destination, "reference": msg.Reference, inboxCreated: date.Now(tx).UnixMilli(),
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return checkInboxRetry(tx, owner, id, msg)
		}
		_, err = heads.WhereEq(inboxOwner, owner).Update(tx, db.Values{inboxSeq: next})
		return err
	})
}

// ErrConflict indicates reuse of a recipient's delivery key with different content.
var ErrConflict = errors.New("flint: conflicting notification idempotency key")

func checkInboxRetry(ctx context.Context, owner, id string, msg Message) error {
	old, err := inboxRows(ctx, owner).WhereEq("id", id).SharedLock().First[inboxRow](ctx)
	if err != nil {
		return err
	}
	if old.Kind != msg.Kind || old.Title != msg.Title || old.Message != msg.Message ||
		old.Destination != msg.Destination || old.Reference != msg.Reference {
		return ErrConflict
	}
	return nil
}

type inboxCursor struct {
	through string
	before  int64
}

func parseInboxCursor(value string) (inboxCursor, error) {
	if value == "" {
		return inboxCursor{}, nil
	}
	top, previous, _ := strings.Cut(value, ".")
	before, err := strconv.ParseInt(previous, 10, 64)
	if err != nil || len(top) != 64 || before <= 0 || strings.Trim(top, "0123456789abcdef") != "" {
		return inboxCursor{}, resource.ErrInvalidQuery
	}
	return inboxCursor{through: top, before: before}, nil
}

func inboxCount(ctx context.Context, owner string) (int, error) {
	return inboxRows(ctx, owner).WhereEq(inboxRead, 0).Count(ctx)
}

// Resolve the exact boundary in the active inbox. A stale browser tab must
// not acknowledge a different tenant's items after an account or scope change.
func inboxPosition(ctx context.Context, owner, id string) (int64, error) {
	row, err := inboxRows(ctx, owner).Select(inboxSeq).WhereEq("id", id).First[struct{ PositionNo int64 }](ctx)
	if db.IsNotFound(err) {
		return 0, resource.ErrNotFound
	}
	return row.PositionNo, err
}

func acknowledgeInbox(ctx context.Context, owner, id string, all bool) error {
	position, err := inboxPosition(ctx, owner, id)
	if err != nil {
		return err
	}
	q := inboxRows(ctx, owner)
	if all {
		q = q.WhereLe(inboxSeq, position)
	} else {
		q = q.WhereEq("id", id)
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := lockInbox(tx, owner); err != nil {
			return err
		}
		_, err := q.WhereEq(inboxRead, 0).Update(tx, db.Values{inboxRead: date.Now(tx).UnixMilli()})
		return err
	})
}
