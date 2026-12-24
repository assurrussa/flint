package inbox

import (
	"context"

	"github.com/assurrussa/flint/internal/modules/notifprefs"
)

// FacadeService exposes personal notification delivery and channel preference operations.
type FacadeService struct {
	contact func(ctx context.Context) (notifprefs.Contact, error)
	notify  func(ctx context.Context, msg Message) error
	queue   func(ctx context.Context, msg Message) error
	resolve func(ctx context.Context, id string) (notifprefs.Delivery, error)
	set     func(ctx context.Context, id, choice string) error
}

// NewFacadeService binds panel-owned inbox and preference operations to a value facade.
func NewFacadeService(
	contact func(ctx context.Context) (notifprefs.Contact, error),
	notify func(ctx context.Context, msg Message) error,
	queue func(ctx context.Context, msg Message) error,
	resolve func(ctx context.Context, id string) (notifprefs.Delivery, error),
	set func(ctx context.Context, id, choice string) error,
) FacadeService {
	return FacadeService{contact: contact, notify: notify, queue: queue, resolve: resolve, set: set}
}

// Contact returns a native verified destination for notification preferences.
// Bind the recipient, not the user who generated the event, to the application context.
func (s FacadeService) Contact(ctx context.Context) (notifprefs.Contact, error) {
	return s.contact(ctx)
}

// Notify delivers to the verified recipient bound to ctx. On the same database
// it participates in an existing transaction. No queue or external provider is needed.
func (s FacadeService) Notify(ctx context.Context, msg Message) error {
	return s.notify(ctx, msg)
}

// Queue enqueues a native Laravel notification. Workers must have a
// transport-independent admission policy and the same inbox module.
func (s FacadeService) Queue(ctx context.Context, msg Message) error {
	return s.queue(ctx, msg)
}

// ResolvePreference looks up the current principal's policy before the host
// constructs its usual notification.Messages and calls notification.Send/Queue.
// Use the panel application's context and a verified recipient principal, with
// the same transport-independent admission policy required by other Go operations.
func (s FacadeService) ResolvePreference(ctx context.Context, id string) (notifprefs.Delivery, error) {
	return s.resolve(ctx, id)
}

// SetPreference changes an event choice for the verified principal
// on the panel application's context. The host must authenticate the acting
// account before binding the principal and enforce CSRF on its own HTTP form.
// It does not send a message. Use inbox.Default or inbox.Off to
// restore the project default or turn off an optional event.
func (s FacadeService) SetPreference(ctx context.Context, id, choice string) error {
	return s.set(ctx, id, choice)
}
