// Package workspace stores independent, versioned settings for each panel principal.
package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	ModuleID      = "flint.workspace"
	NavigationKey = "navigation"
	DashboardKey  = "dashboard"
	DisplayKey    = "display"
	GridPrefix    = "grid:"
	idColumn      = "setting_id"
	valueColumn   = "payload"
	revColumn     = "revision"
)

type enabledKey struct{}

type gridPolicy struct {
	destination func(string) string
	allowed     func(*web.Request, string) bool
}

// Enable binds the installed module to one request, including non-Inertia handlers.
func Enable(ctx context.Context, destination func(string) string, allowed func(*web.Request, string) bool) context.Context {
	return context.WithValue(ctx, enabledKey{}, gridPolicy{destination: destination, allowed: allowed})
}

// Enabled excludes read-only sessions from personal activity and preferences.
func Enabled(ctx context.Context) bool {
	_, enabled := ctx.Value(enabledKey{}).(gridPolicy)
	return enabled && accesscheck.AllowsMutation(ctx)
}

// GridDestination resolves ownership without repeating the visible page's access checks.
func GridDestination(ctx context.Context, key string) string {
	policy, ok := ctx.Value(enabledKey{}).(gridPolicy)
	if !ok {
		return ""
	}
	return policy.destination(key)
}

// GridAllowed independently checks the destination's policy for a posted grid key.
func GridAllowed(r *web.Request, key string) bool {
	policy, ok := r.Context().Value(enabledKey{}).(gridPolicy)
	if !ok {
		return false
	}
	id := policy.destination(key)
	return id != "" && policy.allowed(r, id)
}

// Entry carries an opaque revision, including zero for an absent preference.
type Entry struct {
	Value    json.RawMessage `json:"value,omitempty"`
	Revision string          `json:"revision"`
}

type row struct {
	ID       string `db:"setting_id"`
	Payload  string
	Revision int64
}

func table(ctx context.Context) string { return panelstore.Table(ctx, panelstore.Workspace) }

// Migrate creates a single primary key independent of database collation and key length.
func Migrate(ctx context.Context) error {
	exists, err := schema.HasTable(ctx, table(ctx))
	if exists || err != nil {
		return err
	}
	return schema.Create(ctx, table(ctx), func(t *schema.Blueprint) {
		t.String(idColumn).Length(64).Primary()
		t.MediumText(valueColumn)
		t.BigInteger(revColumn)
	})
}

func identity(ctx context.Context) (string, error) {
	p, ok := panel.PrincipalFrom(ctx)
	if !ok || !Enabled(ctx) {
		return "", errors.New("personal workspace unavailable")
	}
	return panel.PreferenceKey(p), nil
}

func settingID(user, key string) string {
	sum := sha256.Sum256([]byte(user + "\x00" + key))
	return hex.EncodeToString(sum[:])
}

// Scope lets a client compare preference revisions across Inertia pages without
// exposing the principal or using the display name as an account identifier.
func Scope(ctx context.Context) string {
	user, err := identity(ctx)
	if err != nil {
		return ""
	}
	return settingID(user, "scope:"+table(ctx))
}

// ReadMany loads just the settings needed for this page in a single query.
func ReadMany(ctx context.Context, keys ...string) (map[string]Entry, error) {
	user, err := identity(ctx)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(keys))
	ids := make([]string, 0, len(keys))
	for _, key := range keys {
		id := settingID(user, key)
		names[id] = key
		ids = append(ids, id)
	}
	rows, err := db.Table(table(ctx)).On(db.From(ctx).Writer()).WhereIn(idColumn, ids).Get[row](ctx)
	if err != nil {
		return nil, err
	}
	result := make(map[string]Entry, len(rows))
	for _, item := range rows {
		result[names[item.ID]] = Entry{Value: json.RawMessage(item.Payload), Revision: strconv.FormatInt(item.Revision, 10)}
	}
	return result, nil
}

// Read resolves one module's settings for the current principal.
func Read(ctx context.Context, key string) (Entry, error) {
	entries, err := ReadMany(ctx, key)
	if item, ok := entries[key]; ok {
		return item, nil
	}
	return Entry{Revision: "0"}, err
}

// Save compares the revision atomically and reports a lost race without retrying stale input.
func Save(ctx context.Context, key string, input Entry) (Entry, bool, error) {
	user, err := identity(ctx)
	if err != nil {
		return Entry{}, false, err
	}
	revision, err := strconv.ParseInt(input.Revision, 10, 64)
	if err != nil || revision < 0 || revision == math.MaxInt64 {
		return Entry{}, false, errors.New("invalid revision")
	}
	id := settingID(user, key)
	values := db.Values{valueColumn: string(input.Value), revColumn: revision + 1}
	query := db.Table(table(ctx)).On(db.From(ctx).Writer())
	var affected int64
	if revision == 0 {
		values[idColumn] = id
		affected, err = query.InsertOrIgnore(ctx, values)
	} else {
		affected, err = query.WhereEq(idColumn, id).WhereEq(revColumn, revision).Update(ctx, values)
	}
	if err != nil {
		return Entry{}, false, err
	}
	if affected == 0 {
		latest, readErr := Read(ctx, key)
		return latest, false, readErr
	}
	return Entry{Value: input.Value, Revision: strconv.FormatInt(revision+1, 10)}, true, nil
}
