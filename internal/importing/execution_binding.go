package importing

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"

	"go.laravel.com/crypt"

	"github.com/assurrussa/flint/internal/panelstore"
)

type storeObserverKey struct{}

// WithStoreObserver captures the identity bound to a successful preview.
// Rotation of the resource's configured connection must not rebind that proof.
func WithStoreObserver(ctx context.Context, observe func(tag string)) context.Context {
	return context.WithValue(ctx, storeObserverKey{}, observe)
}

func storeTag(ctx context.Context, id string) string {
	sum := sha256.Sum256([]byte("flint/import/v1/store\x00" + panelstore.Table(ctx, storeTable) + "\x00" + id))
	return hex.EncodeToString(sum[:])
}

// StoreTag reads the installed writer identity without exposing it in a command.
func StoreTag(ctx context.Context) (string, error) {
	id, err := readStore(ctx)
	if err != nil {
		return "", err
	}
	return storeTag(ctx, id), nil
}

func executionRef(receiptID string) string {
	sum := sha256.Sum256([]byte("flint/import/v1/ref\x00" + receiptID))
	return hex.EncodeToString(sum[:])
}

// Execution is the opaque link between a panel command and one business
// outcome. None of its fields authorizes a write or releases a report.
type Execution struct {
	Ref, Binding, Store string
}

func validTag(tag string) bool {
	if len(tag) != 2*sha256.Size || strings.ToLower(tag) != tag {
		return false
	}
	_, err := hex.DecodeString(tag)
	return err == nil
}

// NewExecution runs once at submission. Keep the binding across key rotations.
// The signature identifies the receipt. Verify still authenticates the proof,
// caller, store and input before every attempt that could write business data.
func NewExecution(ctx context.Context, token, store, operationID, resource, owner, partition, digest string) (Execution, error) {
	if !validTag(store) || operationID == "" || resource == "" || owner == "" || digest == "" ||
		ConfirmationExpires(token).IsZero() {
		return Execution{}, ErrInvalid
	}
	enc, err := crypt.From(ctx)
	if err != nil {
		return Execution{}, err
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil {
		return Execution{}, ErrInvalid
	}
	ref := executionRef(hex.EncodeToString(raw[bodySize:]))
	// Encode bytes so distinct owner/partition keys cannot collapse to the
	// same JSON string after UTF-8 replacement.
	message, err := json.Marshal([][]byte{
		[]byte(panelstore.Table(ctx, executionTable)), []byte(ref), []byte(store), []byte(operationID),
		[]byte(resource), []byte(owner), []byte(partition), []byte(digest),
	})
	if err != nil {
		return Execution{}, err
	}
	binding := confirmationMAC(enc.Keys()[0], "execution", message)
	return Execution{Ref: ref, Binding: hex.EncodeToString(binding), Store: store}, nil
}

func (e Execution) valid() bool {
	return validTag(e.Ref) && validTag(e.Binding) && validTag(e.Store)
}

func (e Execution) checkStore(ctx context.Context) error {
	actual, err := StoreTag(ctx)
	if err != nil {
		return err
	}
	if e.Store != actual {
		return ErrExecutionConflict
	}
	return nil
}
