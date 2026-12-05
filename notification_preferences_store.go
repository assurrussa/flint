package flint

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	notifyTable   = "notify_prefs"
	notifyAccount = "user_key"
	notifyEvent   = "event_id"
	notifyChannel = "channel"
)

func notificationMigration() db.Migration {
	return db.Migration{Name: "2026_12_05_160000_create_flint_notify_prefs", Run: func(ctx context.Context) error {
		name := panelstore.Table(ctx, notifyTable)
		exists, err := schema.HasTable(ctx, name)
		if err != nil || exists {
			return err
		}
		return schema.Create(ctx, name, func(table *schema.Blueprint) {
			table.String(notifyAccount).Length(64)
			table.String(notifyEvent).Length(maxNotificationID)
			table.String(notifyChannel).Length(maxNotificationID)
			table.Primary(notifyAccount, notifyEvent)
		})
	}}
}

func preferenceRows(ctx context.Context) *db.Query {
	return db.Table(panelstore.Table(ctx, notifyTable)).On(db.From(ctx).Writer())
}

func readNotificationChoice(ctx context.Context, principal Principal, id string) (string, error) {
	value, err := preferenceRows(ctx).WhereEq(notifyAccount, panel.PreferenceKey(principal)).WhereEq(notifyEvent, id).
		Value[string](ctx, notifyChannel)
	if db.IsNotFound(err) {
		return "", nil
	}
	return value, err
}

type notificationChoice struct {
	EventID string
	Channel string
}

func readNotificationChoices(ctx context.Context, principal Principal) (map[string]string, error) {
	rows, err := preferenceRows(ctx).WhereEq(notifyAccount, panel.PreferenceKey(principal)).
		Select(notifyEvent, notifyChannel).Get[notificationChoice](ctx)
	if err != nil {
		return nil, err
	}
	result := make(map[string]string, len(rows))
	for _, row := range rows {
		result[row.EventID] = row.Channel
	}
	return result, nil
}

func saveNotificationChoice(ctx context.Context, principal Principal, id, choice string) error {
	account := panel.PreferenceKey(principal)
	query := preferenceRows(ctx)
	if choice == preferenceDefault {
		_, err := query.WhereEq(notifyAccount, account).WhereEq(notifyEvent, id).Delete(ctx)
		return err
	}
	_, err := query.Upsert(ctx, []db.Values{{notifyAccount: account, notifyEvent: id, notifyChannel: choice}},
		[]string{notifyAccount, notifyEvent}, []string{notifyChannel})
	return err
}
