package bootstrap

import (
	"context"
	"encoding/json"
	"time"

	"go.laravel.com/db"

	"github.com/assurrussa/flint"
)

const (
	venueDraftTable  = "demo_venue_drafts"
	venueDraftKey    = "scope_key"
	venueDraftExpiry = "expires_at"
	venueDraftBody   = "payload"
)

func venueDrafts() *flint.WizardDrafts {
	return &flint.WizardDrafts{
		Version: "1", Fields: []string{venueOwner, demoCatalogNameKey, shippingAddressKey, venueContacts, venuePhone, venueWebsite},
		Scope: func(context.Context) (string, error) { return "catalogue", nil },
		Store: venueDraftStore{},
	}
}

// A staff member has one draft in this catalogue. The example uses the
// resource writer and the caller's transaction for both save and retirement.
type venueDraftStore struct{}

func (venueDraftStore) Load(ctx context.Context, key string) (flint.WizardDraft, error) {
	var draft flint.WizardDraft
	type row struct {
		Revision  string
		Payload   string
		ExpiresAt int64
	}
	stored, err := db.Table(venueDraftTable).WhereEq(venueDraftKey, key).LockForUpdate().First[row](ctx)
	if db.IsNotFound(err) {
		return draft, nil
	}
	if err != nil {
		return draft, err
	}
	if stored.ExpiresAt > 0 && stored.ExpiresAt <= time.Now().Unix() {
		// Keep the version barrier after expiry. Clear only this employee's values.
		_, err = db.Table(venueDraftTable).WhereEq(venueDraftKey, key).WhereEq(starterRevisionColumn, stored.Revision).
			Update(ctx, db.Values{venueDraftBody: "", venueDraftExpiry: 0})
	} else if stored.Payload != "" {
		err = json.Unmarshal([]byte(stored.Payload), &draft)
	}
	draft.Revision = stored.Revision
	return draft, err
}

func (venueDraftStore) CompareAndSwap(ctx context.Context, key, expected string, next flint.WizardDraft) (bool, error) {
	values := db.Values{starterRevisionColumn: next.Revision, venueDraftBody: "", venueDraftExpiry: 0}
	if next.Step != "" {
		next.Revision = ""
		data, err := json.Marshal(next)
		if err != nil {
			return false, err
		}
		values[venueDraftBody] = string(data)
		values[venueDraftExpiry] = time.Now().Add(24 * time.Hour).Unix()
	}
	if expected == "" {
		values[venueDraftKey] = key
		inserted, err := db.Table(venueDraftTable).InsertOrIgnore(ctx, values)
		return inserted == 1, err
	}
	changed, err := db.Table(venueDraftTable).WhereEq(venueDraftKey, key).
		WhereEq(starterRevisionColumn, expected).Update(ctx, values)
	return changed == 1, err
}
