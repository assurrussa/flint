//nolint:testpackage // The worker lease and payload cleanup are verified at their storage boundary.
package adminauth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- The test generates a standard RFC 6238 authenticator code.
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	securityTestEmail    = "owner@example.test"
	securityTestPassword = "initial-flint-password"
)

type securityTestMailer struct {
	delivered   []Delivery
	firstResult error
	idempotent  bool
}

func (*securityTestMailer) Validate() error         { return nil }
func (m *securityTestMailer) CanRetryUnknown() bool { return m.idempotent }
func (m *securityTestMailer) Send(_ context.Context, delivery Delivery) error {
	m.delivered = append(m.delivered, delivery)
	if len(m.delivered) == 1 {
		return m.firstResult
	}
	return nil
}

func setupSecurityTest(t *testing.T, s Settings) (*laraveltest.Client, context.Context, Account) {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	return setupSecurityDB(t, s, "sqlite:"+filepath.Join(t.TempDir(), "auth.sqlite"), sqlite.Driver)
}

func setupSecurityDB(t *testing.T, s Settings, dsn string, driver db.Driver,
	configure ...func(*laravel.Options),
) (*laraveltest.Client, context.Context, Account) {
	t.Helper()
	prefix := "auth_test_" + strings.ToLower(rand.Text()[:12]) + "_"
	migrations := Migrations()
	for i, migration := range migrations {
		migrations[i].Name += "_" + prefix
		migrations[i].Run = func(ctx context.Context) error { return migration.Run(panelstore.WithPrefix(ctx, prefix)) }
	}
	options := laravel.Options{
		Drivers: []db.Driver{driver}, Migrations: migrations,
		Register: func(r *laravel.Registrar) error {
			prepared, err := s.PrepareTemplates()
			if err == nil {
				prepared.RegisterMailViews(r)
			}
			return err
		},
		Commands: []laravel.Command{CreateCommand(prefix), PasswordCommand(prefix, s)},
	}
	for _, set := range configure {
		set(&options)
	}
	client := laraveltest.New(t, options, laraveltest.Env(map[string]string{
		"DATABASE_URL": dsn,
		"APP_URL":      "https://flint-auth.test", "BCRYPT_ROUNDS": "4",
	}))
	client.Command("migrate --force").AssertSuccessful()
	client.Command("flint:admin:create "+securityTestEmail, securityPasswordAnswers(securityTestPassword)...).AssertSuccessful()
	ctx := panelstore.WithPrefix(client.Context(), prefix)
	account, err := FindEmail(ctx, securityTestEmail)
	if err != nil {
		t.Fatal(err)
	}
	return client, ctx, account
}

func securityPasswordAnswers(password string) []laraveltest.CommandOption {
	return []laraveltest.CommandOption{
		laraveltest.Answer(passwordPrompt, password), laraveltest.Answer(confirmationPrompt, password),
	}
}

func TestPasswordCLIOutboxSurvivesCommandAndReconcilesSameDelivery(t *testing.T) {
	mailer := &securityTestMailer{firstResult: ErrUnknownDelivery, idempotent: true}
	client, ctx, old := setupSecurityTest(t, Settings{Mail: mailer})
	next := "updated-from-console-password"
	client.Command("flint:admin:password "+securityTestEmail, securityPasswordAnswers(next)...).AssertSuccessful()
	if len(mailer.delivered) != 0 {
		t.Fatal("CLI unexpectedly sent a message directly")
	}
	account, ok, err := Authenticate(ctx, securityTestEmail, next)
	if err != nil || !ok || account.SecurityVersion != old.SecurityVersion+1 {
		t.Fatalf("password was not changed and sessions not fenced: %+v %v %v", account, ok, err)
	}
	delivery, err := securityTableQuery(ctx, AdminOutbox).First[outboxRow](ctx)
	if err != nil || !delivery.Payload.Valid || strings.Contains(delivery.Payload.String, next) || delivery.Operation == "" {
		t.Fatalf("outbox did not persist encrypted content with audit correlation: %v", err)
	}
	audited, err := securityTableQuery(ctx, AdminAudit).WhereEq("operation", delivery.Operation).
		WhereEq("action", delivery.Event).Exists(ctx)
	if err != nil || !audited {
		t.Fatalf("outbox and audit correlation missing: %v", err)
	}
	processSecurityDelivery(t, ctx, mailer)
	if _, err := securityTableQuery(ctx, AdminOutbox).WhereEq("id", delivery.ID).
		Update(ctx, db.Values{"due_at": time.Now().Unix() - 1}); err != nil {
		t.Fatal(err)
	}
	processSecurityDelivery(t, ctx, mailer)
	if len(mailer.delivered) != 2 || mailer.delivered[0] != mailer.delivered[1] {
		t.Fatal("delivery retry changed the ID, contents, or expiry")
	}
	scrubbed, err := securityTableQuery(ctx, AdminOutbox).WhereEq("id", delivery.ID).First[outboxRow](ctx)
	if err != nil || scrubbed.Payload.Valid || scrubbed.Status != "accepted" {
		t.Fatalf("accepted delivery retained its encrypted payload: %v status=%s", err, scrubbed.Status)
	}
}

func TestResetAndEmailChangeConsumeLatestDelivery(t *testing.T) {
	mailer := &securityTestMailer{}
	s := Settings{Mail: mailer}
	_, ctx, account := setupSecurityTest(t, s)
	const updated = "new-from-reset-password"
	verifyPasswordReset(t, ctx, s, account, mailer, updated)
	current, ok, err := Authenticate(ctx, account.Email, updated)
	if err != nil || !ok || current.SecurityVersion != account.SecurityVersion+1 {
		t.Fatalf("reset did not revoke old sessions: %v %v", ok, err)
	}
	const targetEmail = "new-owner@example.test"
	if err := StartEmailChange(ctx, s, current, updated, "", targetEmail); err != nil {
		t.Fatal(err)
	}
	first, err := securityTableQuery(ctx, AdminProofs).WhereEq("purpose", "email_change").First[Proof](ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Age the first queued message without sleeping so resend can cancel it.
	if _, err := securityTableQuery(ctx, AdminProofs).WhereEq("id", first.ID).
		Update(ctx, db.Values{codeLastSentField: time.Now().Add(-codeResendDelay).UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	if err := StartEmailChange(ctx, s, current, updated, "", targetEmail); err != nil {
		t.Fatal(err)
	}
	stale, err := securityTableQuery(ctx, AdminOutbox).WhereEq("id", first.DeliveryID).First[outboxRow](ctx)
	if err != nil || stale.Payload.Valid || stale.Status != "superseded" {
		t.Fatalf("resend retained the previous delivery: %v status=%s", err, stale.Status)
	}
	for range 4 {
		processSecurityDelivery(t, ctx, mailer)
	}
	var code string
	for _, message := range mailer.delivered {
		if message.Event == "email_change_code" && message.To == targetEmail {
			code = strings.TrimSuffix(strings.TrimPrefix(message.Text, "Your Flint confirmation code is "), ".")
		}
	}
	if !validOTP(code) {
		t.Fatal("no six-digit code was sent to the replacement email")
	}
	if target, err := PendingEmailChange(ctx, s, current); err != nil || target != targetEmail {
		t.Fatalf("missing pending address: %v", err)
	}
	if err := ConfirmEmailChange(ctx, Settings{}, current, code); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("disabled mail still confirmed the address: %v", err)
	}
	if target, err := PendingEmailChange(ctx, Settings{}, current); err != nil || target != "" {
		t.Fatalf("disabled mail offered pending address: %v", err)
	}
	if err := ConfirmEmailChange(ctx, s, current, "wrong"); !IsDenied(err) {
		t.Fatal("incorrect code accepted", err)
	}
	if unchanged, err := Find(ctx, current.ID); err != nil || unchanged != current {
		t.Fatal("failed confirmation changed the account", err)
	}
	if err := ConfirmEmailChange(ctx, s, current, code); err != nil {
		t.Fatal(err)
	}
	accountAfter, err := FindEmail(ctx, targetEmail)
	if err != nil || accountAfter.ID != account.ID || accountAfter.SecurityVersion != current.SecurityVersion+1 ||
		accountAfter.VerifiedEmail != targetEmail || accountAfter.NeedsEmail(Settings{EmailVerification: EmailRequired}) {
		t.Fatalf("email change lost identity or didn't revoke sessions: %+v %v", accountAfter, err)
	}
}

func verifyPasswordReset(
	t *testing.T, ctx context.Context, s Settings, account Account, mailer *securityTestMailer, updated string,
) {
	t.Helper()
	if err := BeginReset(ctx, s, account); err != nil {
		t.Fatal(err)
	}
	processSecurityDelivery(t, ctx, mailer)
	if err := BeginReset(ctx, s, account); err != nil {
		t.Fatal(err)
	}
	if processed, err := deliverNext(ctx, mailer, ""); processed || err != nil {
		t.Fatal("a duplicate public request queued another reset email")
	}
	link, _, _ := strings.Cut(mailer.delivered[0].Text, "\n")
	link = strings.TrimPrefix(link, "Open this one-time link to reset your Flint password: ")
	target, err := url.Parse(link)
	if err != nil || target.Host != "flint-auth.test" || target.RawQuery != "" {
		t.Fatal("reset email did not provide a correctly pinned link without query secrets")
	}
	fragment, err := url.ParseQuery(target.Fragment)
	if err != nil {
		t.Fatal(err)
	}
	token := fragment.Get("token")
	if err := CompleteReset(ctx, s, token, updated); err != nil {
		t.Fatal(err)
	}
	if err := CompleteReset(ctx, s, token, updated); !IsDenied(err) {
		t.Fatalf("reset proof was reusable: %v", err)
	}
}

func processSecurityDelivery(t *testing.T, ctx context.Context, mailer Sender) {
	t.Helper()
	if processed, err := deliverNext(ctx, mailer, ""); !processed || err != nil {
		t.Fatalf("expected a claimed outbox item: processed=%v err=%v", processed, err)
	}
}

func TestPasswordResetReplacesOnlyDefinitivelyFailedDelivery(t *testing.T) {
	var attempt int
	sender := queueTestSender{send: func(context.Context, Delivery) error {
		attempt++
		if attempt == 1 {
			return errors.New("synthetic permanent rejection")
		}
		return ErrUnknownDelivery
	}}
	settings := Settings{Mail: sender}
	_, ctx, account := setupSecurityTest(t, settings)
	readProof := func() Proof {
		t.Helper()
		if err := BeginReset(ctx, settings, account); err != nil {
			t.Fatal(err)
		}
		current, err := liveProof(ctx, account, stableProofID(account, "reset"), "reset")
		if err != nil {
			t.Fatal(err)
		}
		return current
	}
	first := readProof()
	if next := readProof(); next != first {
		t.Fatal("a repeated request replaced a queued reset")
	}
	processSecurityDelivery(t, ctx, sender)
	assertOutboxState(t, ctx, first.DeliveryID, mailFailed, false)
	if next := readProof(); next != first {
		t.Fatal("a repeated request replaced the failed reset before its retry cooldown")
	}
	readyOutbox(t, ctx, first.DeliveryID)
	replacement := readProof()
	if replacement.DeliveryID == first.DeliveryID || replacement.Digest == first.Digest {
		t.Fatal("a definitively failed delivery did not release the reset request")
	}
	processSecurityDelivery(t, ctx, sender)
	if next := readProof(); next != replacement {
		t.Fatal("a repeated request replaced a reset whose delivery was uncertain")
	}
}

func TestConcurrentTOTPConsumeAndAtomicOwnerRecovery(t *testing.T) {
	forEachSecurityDB(t, func(t *testing.T, dsn string, driver db.Driver) {
		t.Helper()
		s := Settings{MFA: Required, RecoveryEmail: securityTestEmail, RecoveryToken: strings.Repeat("9a", 32)}
		_, ctx, account := setupSecurityDB(t, s, dsn, driver)
		checkFactorRaces(t, ctx, s, account)
	})
}

func forEachSecurityDB(t *testing.T, check func(*testing.T, string, db.Driver)) {
	t.Helper()
	if testing.Short() {
		t.Skip("full suite")
	}
	for _, tc := range []struct {
		name   string
		env    string
		driver db.Driver
	}{
		{"sqlite", "", sqlite.Driver},
		{"postgres", "FLINT_TEST_ADMIN_POSTGRES_URL", postgres.Driver},
		{"mysql", "FLINT_TEST_ADMIN_MYSQL_URL", mysql.Driver},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dsn := "sqlite:" + filepath.Join(t.TempDir(), "auth.sqlite")
			if tc.env != "" {
				dsn = os.Getenv(tc.env)
				if dsn == "" {
					t.Skip("set " + tc.env + " to a disposable database")
				}
			}
			check(t, dsn, tc.driver)
		})
	}
}

func checkFactorRaces(t *testing.T, ctx context.Context, s Settings, account Account) {
	t.Helper()
	secret := NewTOTP()
	proof, err := BeginFactor(ctx, account)
	if err != nil {
		t.Fatal(err)
	}
	issued := time.Now()
	setupCode := testSecurityOTP(t, secret, issued)
	if _, err := CompleteFactor(ctx, s, account, proof, "totp", secret, setupCode, ""); err != nil {
		t.Fatal(err)
	}
	account, err = Find(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	var challenges [2]string
	for i := range challenges {
		challenges[i], err = BeginFactor(ctx, account)
		if err != nil {
			t.Fatal(err)
		}
	}
	code := testSecurityOTP(t, secret, issued.Add(30*time.Second))
	var group sync.WaitGroup
	var results [2]error
	for i, challenge := range challenges {
		group.Go(func() { results[i] = CompleteLogin(ctx, account, s, challenge, code) })
	}
	group.Wait()
	if (results[0] == nil) == (results[1] == nil) {
		t.Fatalf("parallel logins did not consume the TOTP exactly once: %v", results)
	}
	for _, err := range results {
		if err != nil && !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}

	digest, accepted := RecoveryProof(s, account, s.RecoveryToken)
	if !accepted {
		t.Fatal("configured owner recovery was rejected")
	}
	staged, err := BeginFactor(ctx, account)
	if err != nil {
		t.Fatal(err)
	}
	original, err := ReadFactor(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	replacement := NewTOTP()
	if _, err := CompleteFactor(ctx, s, account, staged, "totp", replacement, "invalid", digest); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid replacement succeeded: %v", err)
	}
	if current, err := ReadFactor(ctx, account.ID); err != nil || current != original {
		t.Fatalf("failed recovery lost the existing factor: %v", err)
	}
	if spent, err := RecoveryUsed(ctx, digest); err != nil || spent {
		t.Fatalf("the recovery token was spent before a replacement was confirmed: %v %v", spent, err)
	}
	replacementCode := testSecurityOTP(t, replacement, time.Now())
	if _, err := CompleteFactor(ctx, s, account, staged, "totp", replacement, replacementCode, digest); err != nil {
		t.Fatal(err)
	}
	if spent, err := RecoveryUsed(ctx, digest); err != nil || !spent {
		t.Fatalf("the confirmation did not spend the recovery token: %v %v", spent, err)
	}
	if current, err := Find(ctx, account.ID); err != nil || current.SecurityVersion != account.SecurityVersion+1 {
		t.Fatalf("recovery did not revoke previous sessions: %v", err)
	}
}

func testSecurityOTP(t *testing.T, seed string, at time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(seed)
	if err != nil {
		t.Fatal(err)
	}
	var payload [8]byte
	binary.BigEndian.PutUint64(payload[:], uint64(at.Unix()/30))
	mac := hmac.New(sha1.New, key) // Test credential from the RFC 6238 algorithm.
	_, _ = mac.Write(payload[:])
	sum := mac.Sum(nil)
	offset := int(sum[len(sum)-1] & 15)
	code := (binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff) % 1000000
	return fmt.Sprintf("%06d", code)
}

func TestConcurrentEmailConfirmationProtectsUniqueAddress(t *testing.T) {
	forEachSecurityDB(t, checkConcurrentEmailConfirmation)
}

func checkConcurrentEmailConfirmation(t *testing.T, dsn string, driver db.Driver) {
	t.Helper()
	mailer := &securityTestMailer{}
	settings := Settings{Mail: mailer}
	client, ctx, first := setupSecurityDB(t, settings, dsn, driver)
	const contender = "contender@example.test"
	const target = "contested@example.test"
	client.Command("flint:admin:create "+contender, securityPasswordAnswers(securityTestPassword)...).AssertSuccessful()
	second, err := FindEmail(ctx, contender)
	if err != nil {
		t.Fatal(err)
	}

	accounts := []Account{first, second}
	var outboxIDs [2]string
	for i, account := range accounts {
		if err := StartEmailChange(ctx, settings, account, securityTestPassword, "", target); err != nil {
			t.Fatal(err)
		}
		p, err := securityTableQuery(ctx, AdminProofs).WhereEq("account_id", account.ID).
			WhereEq("purpose", "email_change").First[Proof](ctx)
		if err != nil {
			t.Fatal(err)
		}
		outboxIDs[i] = p.DeliveryID
	}
	for range 4 {
		processSecurityDelivery(t, ctx, mailer)
	}
	var codes [2]string
	for _, message := range mailer.delivered {
		for i, id := range outboxIDs {
			if message.ID == id && message.To == target {
				codes[i] = strings.TrimSuffix(strings.TrimPrefix(message.Text, "Your Flint confirmation code is "), ".")
			}
		}
	}
	if !validOTP(codes[0]) || !validOTP(codes[1]) {
		t.Fatal("both accounts should have a candidate one-time code")
	}
	var results [2]error
	var group sync.WaitGroup
	for i, account := range accounts {
		group.Go(func() { results[i] = ConfirmEmailChange(ctx, settings, account, codes[i]) })
	}
	group.Wait()
	if (results[0] == nil) == (results[1] == nil) {
		t.Fatalf("confirmation of the same address must produce exactly one winner: %v", results)
	}
	for i, result := range results {
		after, err := Find(ctx, accounts[i].ID)
		if err != nil {
			t.Fatal(err)
		}
		if result == nil {
			if after.Email != target || after.SecurityVersion != accounts[i].SecurityVersion+1 {
				t.Fatalf("confirmed email did not retain the winning account: %+v", after)
			}
		} else if !IsDenied(result) || after != accounts[i] {
			t.Fatalf("failed confirmation was not rolled back: after=%+v err=%v", after, result)
		}
	}
}
