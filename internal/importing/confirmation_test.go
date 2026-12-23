package importing_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	excel "github.com/assurrussa/laravel-go-excel"
	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	fixturePrefix = "fixture_"
	resourceKey   = "items"
	fileContents  = "name,sku\nlamp,001\n"
)

func importApp(t *testing.T, key, previous string) (*laraveltest.Client, context.Context) {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	app := laraveltest.New(t, laravel.Options{Drivers: []db.Driver{sqlite.Driver}}, laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite:" + filepath.Join(t.TempDir(), "import.sqlite"),
		"APP_KEY":      key, "APP_PREVIOUS_KEYS": previous,
	})).FreezeSecond()
	ctx := panel.WithPrincipal(app.Context(), panel.Principal{Namespace: "staff", Subject: "alice"})
	return app, panelstore.WithPrefix(ctx, fixturePrefix)
}

func confirmedRequest() importing.Request {
	return csvRequest(fileContents, map[string]int{"name": 1, "sku": 2})
}

func TestConfirmationBindsBusinessStoreAndPartition(t *testing.T) {
	key := crypt.GenerateKey(crypt.AES256CBC)
	_, first := importApp(t, key, "")
	_, second := importApp(t, key, "")
	migrate := func(ctx context.Context) context.Context {
		t.Helper()
		for _, migration := range importing.BusinessMigrations(fixturePrefix) {
			if err := migration.Run(ctx); err != nil {
				t.Fatal(err)
			}
		}
		bound, err := importing.BindStore(panelstore.WithPartition(ctx, "north"))
		if err != nil {
			t.Fatal(err)
		}
		return bound
	}
	bound := migrate(first)
	token, err := importing.Sign(bound, resourceKey, confirmedRequest(), [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := importing.Verify(migrate(first), resourceKey, confirmedRequest(), token); err != nil {
		t.Fatalf("re-running migrations invalidated the proof: %v", err)
	}
	unresolved := panelstore.WithPartition(bound, "")
	if _, err := importing.Sign(unresolved, resourceKey, confirmedRequest(), [32]byte{1}); !errors.Is(err, importing.ErrStale) {
		t.Fatalf("signed proof without a resolved partition: %v", err)
	}
	for _, ctx := range []context.Context{
		first, migrate(second), panelstore.WithPartition(bound, "south"),
		unresolved, panelstore.WithPartition(bound, string([]byte{0xff})),
	} {
		if _, err := importing.Verify(ctx, resourceKey, confirmedRequest(), token); !errors.Is(err, importing.ErrStale) {
			t.Fatalf("accepted proof from another store or partition: %v", err)
		}
	}
	for _, migration := range importing.BusinessMigrations("bad-prefix") {
		if err := migration.Run(first); err == nil {
			t.Fatal("accepted an invalid table prefix")
		}
	}
}

func TestBackgroundConfirmationScopeAndDeadline(t *testing.T) {
	_, ctx := importApp(t, crypt.GenerateKey(crypt.AES256CBC), "")
	for _, scope := range []string{"", "team/1"} {
		scoped := importing.WithScope(ctx, scope)
		proof, err := importing.Sign(scoped, resourceKey, confirmedRequest(), [32]byte{5})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := importing.Verify(scoped, resourceKey, confirmedRequest(), proof); err != nil {
			t.Fatal(err)
		}
		for _, other := range []context.Context{ctx, importing.WithScope(ctx, "team/2")} {
			if _, err := importing.Verify(other, resourceKey, confirmedRequest(), proof); !errors.Is(err, importing.ErrStale) {
				t.Fatalf("accepted a queued proof from a different scope: %v", err)
			}
		}
		if !importing.ConfirmationExpires(proof).Equal(date.Now(ctx).Add(15*time.Minute)) ||
			!importing.ConfirmationExpires(proof[1:]).IsZero() {
			t.Fatal("incorrect confirmation deadline")
		}
	}
}

func TestConfirmationBindsOriginalInputAndPlan(t *testing.T) {
	key := crypt.GenerateKey(crypt.AES256CBC)
	_, ctx := importApp(t, key, "")
	plan := [32]byte{5}
	proof, err := importing.Sign(ctx, resourceKey, confirmedRequest(), plan)
	if err != nil {
		t.Fatal(err)
	}
	reordered := csvRequest(fileContents, map[string]int{"sku": 2, "name": 1})
	_, rotated := importApp(t, crypt.GenerateKey(crypt.AES256CBC), key)
	c, err := importing.Verify(rotated, resourceKey, reordered, proof)
	if err != nil || !c.MatchesPlan(plan) || c.MatchesPlan([32]byte{6}) {
		t.Fatalf("verification after key rotation: %v", err)
	}
	other, err := importing.Sign(ctx, resourceKey, confirmedRequest(), plan)
	if err != nil || other == proof {
		t.Fatalf("two confirmations must be independent: %v", err)
	}
	reject := func(callCtx context.Context, resource string, req importing.Request, token string) {
		t.Helper()
		if _, err := importing.Verify(callCtx, resource, req, token); !errors.Is(err, importing.ErrStale) {
			t.Fatalf("unbound proof: %v", err)
		}
	}
	for _, actor := range []panel.Principal{{Namespace: "staff", Subject: "bob"}, {Namespace: "external", Subject: "alice"}} {
		reject(panel.WithPrincipal(ctx, actor), resourceKey, reordered, proof)
	}
	reject(panelstore.WithPrefix(ctx, "other_"), resourceKey, reordered, proof)
	reject(ctx, "other", reordered, proof)
	reject(ctx, resourceKey, csvRequest(strings.ReplaceAll(fileContents, "001", "002"), reordered.Mapping), proof)
	reject(ctx, resourceKey, csvRequest(fileContents, map[string]int{"name": 2, "sku": 1}), proof)
	changedFormat := confirmedRequest()
	changedFormat.Format = excel.XLSX
	reject(ctx, resourceKey, changedFormat, proof)
	reject(ctx, resourceKey, reordered, proof[1:])
	reject(ctx, resourceKey, reordered, proof[:32]+other[32:])
	reject(ctx, resourceKey, reordered, other[:32]+proof[32:])
}
