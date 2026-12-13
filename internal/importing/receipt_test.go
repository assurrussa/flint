package importing_test

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/panelstore"
)

func receiptApp(t *testing.T) (*laraveltest.Client, context.Context) {
	t.Helper()
	app, ctx := importApp(t, crypt.GenerateKey(crypt.AES256CBC), "")
	for range 2 {
		if err := importing.Migration().Run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	return app, ctx
}

func confirm(t *testing.T, ctx context.Context) importing.Confirmation {
	t.Helper()
	token, err := importing.Sign(ctx, resourceKey, confirmedRequest(), [32]byte{2})
	if err != nil {
		t.Fatal(err)
	}
	c, err := importing.Verify(ctx, resourceKey, confirmedRequest(), token)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestReceiptRollbackExpiryAndCleanup(t *testing.T) {
	app, ctx := receiptApp(t)
	c, unused := confirm(t, ctx), confirm(t, ctx)
	data := []byte(`{"status":"created"}`)
	if _, err := importing.Claim(ctx, c); !errors.Is(err, importing.ErrInvalid) {
		t.Fatalf("unprotected claim: %v", err)
	}
	if err := importing.Finish(ctx, c, data); !errors.Is(err, importing.ErrInvalid) {
		t.Fatalf("unprotected finish: %v", err)
	}
	apply := func(proof importing.Confirmation, rollback error) error {
		return db.Transaction(ctx, func(tx context.Context) error {
			prev, err := importing.Claim(tx, proof)
			if err != nil {
				return err
			}
			if prev != nil {
				return errors.New("claim survived rollback")
			}
			if err := importing.Finish(tx, proof, data); err != nil {
				return err
			}
			return rollback
		})
	}
	failed := errors.New("abort catalogue transaction")
	if err := apply(c, failed); !errors.Is(err, failed) {
		t.Fatalf("rollback failed: %v", err)
	}
	app.Travel(14 * time.Minute)
	if err := apply(c, nil); err != nil {
		t.Fatal(err)
	}
	app.Travel(time.Minute)
	if err := apply(unused, nil); !errors.Is(err, importing.ErrStale) {
		t.Fatalf("unapplied proof after 15 minutes: %v", err)
	}
	app.Travel(24*time.Hour - 2*time.Minute)
	if err := db.Transaction(ctx, func(tx context.Context) error {
		previous, err := importing.Claim(tx, c)
		if !bytes.Equal(previous, data) {
			return errors.New("lost committed receipt")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	app.Travel(time.Minute)
	if err := apply(c, nil); !errors.Is(err, importing.ErrStale) {
		t.Fatalf("expired receipt: %v", err)
	}
	if err := apply(confirm(t, ctx), nil); err != nil {
		t.Fatal(err)
	}
	if n, err := db.Table(fixturePrefix + panelstore.ImportResults).Count(ctx); err != nil || n != 1 {
		t.Fatalf("stale receipts retained: %d, %v", n, err)
	}
}

func TestConcurrentImportClaims(t *testing.T) {
	_, ctx := receiptApp(t)
	c := confirm(t, ctx)
	data := bytes.Repeat([]byte("x"), 100_000)
	const clients = 4
	errorsByClient := make([]error, clients)
	wrote := make([]bool, clients)
	start := make(chan struct{})
	var group sync.WaitGroup
	for i := range clients {
		group.Go(func() {
			<-start
			errorsByClient[i] = db.Transaction(ctx, func(tx context.Context) error {
				previous, err := importing.Claim(tx, c)
				if err != nil {
					return err
				}
				if previous == nil {
					wrote[i] = true
					return importing.Finish(tx, c, data)
				}
				if !bytes.Equal(previous, data) {
					return errors.New("wrong replay data")
				}
				return nil
			})
		})
	}
	close(start)
	group.Wait()
	total := 0
	for i, err := range errorsByClient {
		if err != nil {
			t.Fatal(err)
		}
		if wrote[i] {
			total++
		}
	}
	if total != 1 {
		t.Fatalf("got %d winners", total)
	}
}
