package rbacredis_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/assurrussa/flint/internal/rbacredis"
)

const (
	shutdownChannel  = "flint:access:v1:shutdown"
	shutdownHello    = "*2\r\n$5\r\nhello\r\n$1\r\n2\r\n"
	shutdownHelloErr = "-ERR unknown command 'hello'\r\n"
)

// An ordinary EOF starts a replacement handshake inside ReceiveTimeout. A
// stalled peer must not block PubSub.Close from completing after cancellation.
func TestShutdownDuringRedisReconnectHandshake(t *testing.T) {
	t.Parallel()
	firstClient, firstServer := net.Pipe()
	nextClient, nextServer := net.Pipe()
	client := reconnectClient(t, firstClient, nextClient)
	t.Cleanup(func() {
		for _, conn := range []net.Conn{firstServer, nextServer, firstClient, nextClient} {
			_ = conn.Close()
		}
	})
	bus, err := rbacredis.New(client, "shutdown")
	if err != nil {
		t.Fatal(err)
	}
	firstFixture := make(chan error, 1)
	nextFixture := make(chan error, 1)
	go func() { firstFixture <- acceptRedisSubscription(firstServer) }()
	go func() { nextFixture <- readRedisCommand(nextServer, shutdownHello) }()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	subscribed := make(chan struct{}, 1)
	result := make(chan error, 1)
	go func() {
		result <- bus.Run(ctx, func() {
			select {
			case subscribed <- struct{}{}:
			default:
			}
		}, func(uint64) {})
	}()

	awaitRedisFixture(t, firstFixture)
	select {
	case <-subscribed:
	case <-time.After(5 * time.Second):
		t.Fatal("the subscription was not acknowledged")
	}
	// Ordinary inactivity sends PING on the same subscription.
	keepAlive := make(chan error, 1)
	go func() { keepAlive <- acknowledgeRedisPing(firstServer) }()
	awaitRedisFixture(t, keepAlive)
	_ = firstServer.Close()
	awaitRedisFixture(t, nextFixture)
	cancel()

	// Leave the replacement peer open without answering HELLO.
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("expected a canceled subscription")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("subscription is stuck waiting for a stalled reconnect handshake")
	}
}

func reconnectClient(t *testing.T, first, next net.Conn) *goredis.Client {
	t.Helper()
	var dials atomic.Int64
	client := goredis.NewClient(&goredis.Options{
		Protocol: 2, DisableIdentity: true, ContextTimeoutEnabled: true,
		ReadTimeout: -1, WriteTimeout: -1, MaxRetries: -1,
		Dialer: func(context.Context, string, string) (net.Conn, error) {
			if dials.Add(1) == 1 {
				return first, nil
			}
			return next, nil
		},
	})
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func acceptRedisSubscription(conn net.Conn) error {
	if err := readRedisCommand(conn, shutdownHello); err != nil {
		return err
	}
	if _, err := io.WriteString(conn, shutdownHelloErr); err != nil {
		return err
	}
	command := fmt.Sprintf("*2\r\n$9\r\nsubscribe\r\n$%d\r\n%s\r\n", len(shutdownChannel), shutdownChannel)
	if err := readRedisCommand(conn, command); err != nil {
		return err
	}
	_, err := fmt.Fprintf(conn, "*3\r\n$9\r\nsubscribe\r\n$%d\r\n%s\r\n:1\r\n", len(shutdownChannel), shutdownChannel)
	return err
}

func acknowledgeRedisPing(conn net.Conn) error {
	if err := readRedisCommand(conn, "*1\r\n$4\r\nping\r\n"); err != nil {
		return err
	}
	_, err := io.WriteString(conn, "*2\r\n$4\r\npong\r\n$0\r\n\r\n")
	return err
}

func readRedisCommand(conn net.Conn, command string) error {
	got := make([]byte, len(command))
	if _, err := io.ReadFull(conn, got); err != nil {
		return err
	}
	if string(got) != command {
		return fmt.Errorf("received %q, want %q", got, command)
	}
	return nil
}

func awaitRedisFixture(t *testing.T, result <-chan error) {
	t.Helper()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the expected Redis command was not received")
	}
}
