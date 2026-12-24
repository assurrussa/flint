package notifyhub

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"

	"github.com/assurrussa/gonotify/transport"
	laravel "go.laravel.com"
	"go.laravel.com/notification"
)

type (
	probeCapability struct{}
	probeContextKey struct{}
	probeReceipt    struct{ received bool }
)

// TelegramProbe is a trusted optional adapter for Flint's personal self-test. It
// uses the existing application NotifyHub channel, not a separate transport.
type TelegramProbe struct{}

func installedForProbe(ctx context.Context) (ok bool) {
	// Laravel v0.2.0's optional service lookup panics for a missing package.
	// Limit recovery to discovery: never swallow errors from delivery.
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	_ = laravel.ServicesOf[probeCapability](ctx)
	return true
}

// Ready checks this installation's registered package and a verified,
// Telegram-only target. Reject even an otherwise valid mixed route.
func (TelegramProbe) Ready(ctx context.Context, name string, value any) bool {
	route, ok := value.(Route)
	return name == Name && ok && route.Email == "" && strings.TrimSpace(route.TelegramChatID) != "" && installedForProbe(ctx)
}

type syntheticTelegram struct{ id string }

func (n syntheticTelegram) Messages(context.Context, notification.Routes) (notification.Messages, error) {
	return notification.Messages{Channels: []any{Message{
		Event:          "flint.telegram.self_test",
		IdempotencyKey: n.id, Priority: transport.PriorityNormal, TelegramText: "Flint: this is a test notification.",
	}}}, nil
}

// Send sends only the fixed Telegram probe through standard Laravel Notifications
// and only acknowledges success if this package's actual transport returned a receipt.
func (p TelegramProbe) Send(ctx context.Context, name string, value any) error {
	if !p.Ready(ctx, name, value) {
		return errors.New("notifyhub: no registered and verified Telegram-only route")
	}
	receipt := new(probeReceipt)
	ctx = context.WithValue(ctx, probeContextKey{}, receipt)
	err := notification.Send(ctx, syntheticTelegram{"flint-probe:" + rand.Text()}, notification.Routes{Name: value})
	if err != nil {
		return err
	}
	if !receipt.received {
		return errors.New("notifyhub: no Telegram test handoff was acknowledged")
	}
	return nil
}
