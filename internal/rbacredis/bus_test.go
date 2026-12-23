//go:build !flintfast

package rbacredis_test

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/redis"

	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/internal/panelstore"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/internal/rbaccache"
	"github.com/assurrussa/flint/internal/rbacredis"
	"github.com/assurrussa/flint/internal/rbacsql"
)

const (
	replicaEnv     = "FLINT_RBAC_TEST_REPLICA"
	redisSocketEnv = "FLINT_TEST_REDIS_SOCKET"
	replicaReady   = "flint-rbac-ready"
	postgresPrefix = "rbac_fanout_"
)

var (
	member  = panel.Principal{Namespace: "flint-admin", Subject: "operator"}
	manager = panel.Principal{Namespace: "flint-admin", Subject: "manager"}
)

type catalogFile string

func (file catalogFile) Load(ctx context.Context) (rbac.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return rbac.Snapshot{}, err
	}
	data, err := os.ReadFile(string(file))
	if err != nil {
		return rbac.Snapshot{}, fmt.Errorf("read test catalog: %w", err)
	}
	generation, err := strconv.ParseUint(string(data), 10, 64)
	if err != nil {
		return rbac.Snapshot{}, fmt.Errorf("parse test generation: %w", err)
	}
	snapshot := rbac.Snapshot{Generation: generation}
	if generation == 1 {
		snapshot.Members = []panel.Principal{member}
	}

	return snapshot, nil
}

// TestRedisFanoutBetweenProcesses runs against a disposable Redis Unix socket.
func TestRedisFanoutBetweenProcesses(t *testing.T) {
	t.Parallel()
	socket := os.Getenv(redisSocketEnv)
	if socket == "" {
		t.Skip("set FLINT_TEST_REDIS_SOCKET to a local test Redis Unix socket")
	}
	writerURL := os.Getenv("FLINT_TEST_RBAC_FANOUT_PRIMARY_URL")
	staleURL := os.Getenv("FLINT_TEST_RBAC_FANOUT_STALE_URL")
	if (writerURL == "") != (staleURL == "") {
		t.Fatal("set both PostgreSQL URLs or leave both unset")
	}
	if replica := os.Getenv(replicaEnv); replica != "" {
		verifyReplica(t, socket, replica, writerURL, staleURL)
		return
	}

	directory := t.TempDir()
	commit := prepareCatalog(t, directory, writerURL, staleURL)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	firstReady, firstResult := startReplica(t, ctx, directory)
	secondReady, secondResult := startReplica(t, ctx, directory)
	awaitReplica(t, ctx, firstReady, firstResult)
	awaitReplica(t, ctx, secondReady, secondResult)

	// Both independent processes acknowledged their Redis subscription and
	// installed the initial generation before the parent commits the revocation.
	generation := commit(ctx)
	bus := redisBus(t, socket, directory)
	if err := bus.Publish(ctx, generation); err != nil {
		t.Fatal(err)
	}
	for _, result := range []<-chan replicaResult{firstResult, secondResult} {
		select {
		case completed := <-result:
			if completed.err != nil {
				t.Fatalf("replica failed: %v\n%s", completed.err, completed.output)
			}
		case <-ctx.Done():
			t.Fatal("replica did not observe Redis invalidation")
		}
	}
}

func verifyReplica(t *testing.T, socket, directory, writerURL, staleURL string) {
	t.Helper()
	var source rbac.Source = catalogFile(filepath.Join(directory, "catalog"))
	var routed *db.DB
	initial := uint64(1)
	if writerURL != "" {
		routed = postgresConnection(t, db.Config{URL: staleURL, ReadHosts: []string{staleURL}, WriteURL: writerURL})
		source, initial = rbacsql.New(postgresPrefix, routed), 2
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cache, err := rbaccache.Start(ctx, source, rbaccache.Options{
		Bus: redisBus(t, socket, directory), RefreshInterval: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	for range cache.Watch(ctx) {
		index, err := cache.Current()
		if err != nil {
			t.Fatal(err)
		}
		switch index.Generation() {
		case initial:
			assertLaravelReadGeneration(t, ctx, routed, initial)
			if !index.Member(member) || !cache.Status().BusConnected {
				t.Fatal("expected membership and subscription before updating")
			}
			if _, err := fmt.Fprintln(os.Stdout, replicaReady); err != nil {
				t.Fatal(err)
			}
		case initial + 1:
			assertLaravelReadGeneration(t, ctx, routed, initial)
			if index.Member(member) {
				t.Fatal("revoked member remains active")
			}
			return
		}
	}
	t.Fatal("replica stopped before applying the revocation")
}

func prepareCatalog(t *testing.T, directory, writerURL, staleURL string) func(context.Context) uint64 {
	t.Helper()
	if writerURL != "" {
		return preparePostgresCatalogs(t, writerURL, staleURL)
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	writeGeneration(t, root, "1")
	return func(_ context.Context) uint64 {
		writeGeneration(t, root, "2")
		return 2
	}
}

func preparePostgresCatalogs(t *testing.T, writerURL, staleURL string) func(context.Context) uint64 {
	t.Helper()
	var writer *rbacsql.Store
	for _, endpoint := range []string{staleURL, writerURL} {
		connection := postgresConnection(t, db.Config{URL: endpoint})
		migrations := rbacsql.Migrations()
		for i, migration := range migrations {
			migrations[i].Run = func(ctx context.Context) error {
				return migration.Run(panelstore.WithPrefix(ctx, postgresPrefix))
			}
		}
		migrator := db.Migrator{DB: connection, Migrations: migrations}
		if _, err := migrator.Migrate(t.Context()); err != nil {
			t.Fatal(err)
		}
		writer = rbacsql.New(postgresPrefix, connection)
		if generation, err := writer.Bootstrap(t.Context(), manager); generation != 1 || err != nil {
			t.Fatalf("bootstrap disposable PostgreSQL database: generation=%d err=%v", generation, err)
		}
		change := rbac.Change{ExpectedGeneration: 1, Operation: rbac.AddMember, Principal: member}
		if generation, err := writer.Apply(t.Context(), manager, change); generation != 2 || err != nil {
			t.Fatalf("grant membership: generation=%d err=%v", generation, err)
		}
	}
	return func(ctx context.Context) uint64 {
		change := rbac.Change{ExpectedGeneration: 2, Operation: rbac.RemoveMember, Principal: member}
		generation, err := writer.Apply(ctx, manager, change)
		if generation != 3 || err != nil {
			t.Fatalf("revoke membership on primary: generation=%d err=%v", generation, err)
		}
		return generation
	}
}

func postgresConnection(t *testing.T, cfg db.Config) *db.DB {
	t.Helper()
	connection, err := db.Open(cfg, postgres.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })

	return connection
}

func assertLaravelReadGeneration(t *testing.T, ctx context.Context, connection *db.DB, expected uint64) {
	t.Helper()
	if connection == nil {
		return
	}
	var observed uint64
	const query = "SELECT generation FROM " + postgresPrefix + "rbac_gen"
	if err := connection.SelectOneInto(ctx, &observed, query); observed != expected || err != nil {
		t.Fatalf("normal Laravel read should come from the stale endpoint: generation=%d err=%v", observed, err)
	}
}

func redisBus(t *testing.T, socket, installation string) *rbacredis.Bus {
	t.Helper()
	connectionURL := (&url.URL{Scheme: "unix", Path: socket}).String()
	registry := redis.New(config.Redis{Connections: map[string]config.RedisConnection{"test": {URL: connectionURL}}})
	t.Cleanup(func() {
		if err := registry.Close(); err != nil {
			t.Error(err)
		}
	})
	client, err := registry.Client("test")
	if err != nil {
		t.Fatal(err)
	}
	bus, err := rbacredis.New(client, installation)
	if err != nil {
		t.Fatal(err)
	}

	return bus
}

func writeGeneration(t *testing.T, root *os.Root, value string) {
	t.Helper()
	if err := root.WriteFile("catalog.next", []byte(value), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := root.Rename("catalog.next", "catalog"); err != nil {
		t.Fatal(err)
	}
}

type replicaResult struct {
	output []byte
	err    error
}

func startReplica(t *testing.T, ctx context.Context, directory string) (<-chan struct{}, <-chan replicaResult) {
	t.Helper()
	testBinary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(ctx, testBinary, "-test.run=^TestRedisFanoutBetweenProcesses$")
	command.Env = append(os.Environ(), replicaEnv+"="+directory)
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	result := make(chan replicaResult, 1)
	ready := make(chan struct{}, 1)
	go func() {
		var stdout bytes.Buffer
		lines := bufio.NewScanner(output)
		for lines.Scan() {
			if lines.Text() == replicaReady {
				select {
				case ready <- struct{}{}:
				default:
				}
			}
			_, _ = stdout.Write(lines.Bytes())
			_ = stdout.WriteByte('\n')
		}
		err := command.Wait()
		result <- replicaResult{output: append(stdout.Bytes(), stderr.Bytes()...), err: err}
	}()
	return ready, result
}

func awaitReplica(t *testing.T, ctx context.Context, ready <-chan struct{}, result <-chan replicaResult) {
	t.Helper()
	select {
	case <-ready:
	case completed := <-result:
		t.Fatalf("replica stopped before acknowledging the subscription: %v\n%s", completed.err, completed.output)
	case <-ctx.Done():
		t.Fatal("replica did not acknowledge the subscription")
	}
}
