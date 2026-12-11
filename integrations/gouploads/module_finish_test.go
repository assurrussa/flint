package gouploads //nolint:testpackage // Exercises recovery at the storage/outbox boundary.

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/assurrussa/gouploads/host"
	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
)

type testSessions struct {
	host.TusStore
	sessions map[string]host.TusSession
}

func (s testSessions) Get(_ context.Context, id string) (host.TusSession, error) {
	if session, ok := s.sessions[id]; ok {
		return session, nil
	}
	return host.TusSession{}, host.ErrTusNotFound
}

func TestCleanupProtectsCompletedOfflineTransfersAndExpiresPartialTransfers(t *testing.T) {
	writer, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	ctx := writer.Context(t.Context())
	if _, err := db.Exec(ctx, "CREATE TABLE gouploads_jobs(name TEXT, payload TEXT)"); err != nil {
		t.Fatal(err)
	}
	spool := testSessions{sessions: make(map[string]host.TusSession)}
	before := time.Now().UTC().Add(-7 * 24 * time.Hour)
	add := func(when time.Time, offset int64) string {
		id := uuid.NewString()
		payload, err := json.Marshal(finishTicket{Created: when.Format(finishTimeFormat), Session: id})
		if err != nil {
			t.Fatal(err)
		}
		_, err = db.Exec(ctx, "INSERT INTO gouploads_jobs(name, payload) VALUES (?, ?)", finishJobName, string(payload))
		if err != nil {
			t.Fatal(err)
		}
		spool.sessions[id] = host.TusSession{ID: id, Offset: offset, UploadLength: 2, CreatedAt: when}
		return id
	}
	disappeared := add(before.Add(-3*time.Hour), 0)
	delete(spool.sessions, disappeared)
	add(before.Add(-2*time.Hour), 1)
	fullAt := before.Add(-time.Hour)
	full := add(fullAt, 2)
	v := moduleRuntime{writer: writer, spool: spool}
	if cutoff, err := v.safeCleanupCutoff(ctx, before); err != nil || !cutoff.Equal(fullAt) {
		t.Fatalf("oldest fully received transfer = %v, %v; want %v", cutoff, err, fullAt)
	}
	delete(spool.sessions, full)
	if cutoff, err := v.safeCleanupCutoff(ctx, before); err != nil || !cutoff.Equal(before) {
		t.Fatalf("cutoff for idle partials = %v, %v; want %v", cutoff, err, before)
	}
}
