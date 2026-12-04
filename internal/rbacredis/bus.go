// Package rbacredis delivers access invalidations using the host's Redis client.
package rbacredis

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
	"unicode"

	goredis "github.com/redis/go-redis/v9"
	"go.laravel.com/redis"
)

const (
	channelPrefix    = "flint:access:v1:"
	receiveInterval  = 2 * time.Second
	operationTimeout = receiveInterval + time.Second
)

var errInvalidBus = errors.New("flint: access invalidation requires a Redis client and an installation ID without whitespace")

// Bus broadcasts a generation to all listeners on one installation's channel.
type Bus struct {
	client  redis.Client
	channel string
}

// New uses an application-owned Redis client. Installation must identify the
// panel and its environment among deployments sharing that Redis service.
func New(client redis.Client, installation string) (*Bus, error) {
	if client == nil || installation == "" || strings.ContainsFunc(installation, invalidChannelRune) {
		return nil, errInvalidBus
	}
	return &Bus{client: client, channel: channelPrefix + installation}, nil
}

func invalidChannelRune(value rune) bool {
	return unicode.IsSpace(value) || unicode.IsControl(value)
}

// Publish broadcasts the committed generation. Redis subscriber counts are not
// acknowledgements that those subscribers have applied a snapshot.
func (b *Bus) Publish(ctx context.Context, generation uint64) error {
	if err := b.client.Publish(ctx, b.channel, strconv.FormatUint(generation, 10)).Err(); err != nil {
		return fmt.Errorf("flint: publish access invalidation: %w", err)
	}
	return nil
}

// Run owns one subscription and returns on delivery failure or cancellation.
// The cache supervisor starts a new Run after a failure.
func (b *Bus) Run(ctx context.Context, subscribed func(), changed func(uint64)) error {
	subscribeCtx, cancel := context.WithTimeout(ctx, operationTimeout)
	subscription := b.client.Subscribe(subscribeCtx, b.channel)
	cancel()
	closed := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(closed)
		_ = subscription.Close()
	})
	defer func() {
		if stop() {
			_ = subscription.Close()
			return
		}
		<-closed
	}()

	return b.receive(ctx, subscription, subscribed, changed)
}

func (b *Bus) receive(ctx context.Context, sub *redis.PubSub, subscribed func(), changed func(uint64)) error {
	var acknowledged, awaitingReply bool
	for ctx.Err() == nil {
		// ReceiveTimeout bounds idle reads. A separate operation deadline also
		// bounds reconnect setup and leaves ordinary idle reads as socket timeouts.
		readCtx, cancelRead := context.WithTimeout(ctx, operationTimeout)
		message, err := sub.ReceiveTimeout(readCtx, receiveInterval)
		cancelRead()
		if err != nil {
			if !acknowledged || awaitingReply || !isTimeout(err) || ctx.Err() != nil {
				return fmt.Errorf("flint: receive access invalidation: %w", err)
			}
			pingCtx, cancelPing := context.WithTimeout(ctx, operationTimeout)
			err := sub.Ping(pingCtx)
			cancelPing()
			if err != nil {
				return fmt.Errorf("flint: ping access subscription: %w", err)
			}
			awaitingReply = true
			continue
		}
		awaitingReply = false
		switch message := message.(type) {
		case *goredis.Subscription:
			if message.Kind == "subscribe" && message.Channel == b.channel {
				acknowledged = true
				subscribed()
			}
		case *redis.Message:
			if acknowledged && message.Channel == b.channel {
				generation, err := strconv.ParseUint(message.Payload, 10, 64)
				if err == nil {
					changed(generation)
				}
			}
		}
	}
	return ctx.Err()
}

func isTimeout(err error) bool {
	var networkError net.Error
	return errors.As(err, &networkError) && networkError.Timeout()
}
