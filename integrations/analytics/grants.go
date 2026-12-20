package analytics

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
	"golang.org/x/oauth2"
)

const (
	grantsTable      = "flint_analytics_grants"
	attemptsTable    = "flint_analytics_attempts"
	generationColumn = "generation"
	tokenColumn      = "encrypted_token"
	leaseColumn      = "lease"
	untilColumn      = "lease_until"
	revokedColumn    = "revoked"
	actorColumn      = "actor"
	attemptColumn    = "attempt"
	expiryColumn     = "expires"
	payloadColumn    = "payload"
	propertyColumn   = "property"
)

var (
	errGrant      = errors.New("analytics: inactive Google connection")
	errRefreshing = errors.New("analytics: another worker is refreshing this connection")
)

func digest(values ...string) string {
	var body []byte
	for _, value := range values {
		body = fmt.Appendf(body, "%d:%s", len(value), value)
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func googleMigrations() []db.Migration {
	return []db.Migration{
		{Name: "2026_12_21_020001_create_flint_analytics_grants", Run: func(ctx context.Context) error {
			return schema.Create(ctx, grantsTable, func(t *schema.Blueprint) {
				t.String(keyColumn).Length(96).Primary()
				t.String(scopeColumn).Length(64)
				t.String(generationColumn).Length(64)
				t.Text(propertyColumn)
				t.LongText(tokenColumn)
				t.Boolean(revokedColumn).Default(false)
				t.String(leaseColumn).Length(64)
				t.BigInteger(untilColumn).Default(0)
			})
		}},
		{Name: "2026_12_21_020002_create_flint_analytics_attempts", Run: func(ctx context.Context) error {
			return schema.Create(ctx, attemptsTable, func(t *schema.Blueprint) {
				t.String(attemptColumn).Length(64).Primary()
				t.String(actorColumn).Length(64)
				t.String(keyColumn).Length(96)
				t.BigInteger(expiryColumn)
				t.LongText(payloadColumn)
			})
		}},
	}
}

type grantRow struct {
	ScopeKey       string
	Generation     string
	Property       string
	Revoked        bool
	EncryptedToken string `db:"encrypted_token"`
}

func (b binding) grant(ctx context.Context) *db.Query {
	return db.Table(grantsTable).On(db.From(ctx).Writer()).WhereEq(keyColumn, b.key())
}

func (b binding) currentGrant(ctx context.Context) *db.Query {
	return b.grant(ctx).WhereEq(scopeColumn, b.configuration).WhereEq(generationColumn, b.generation).
		WhereEq(propertyColumn, b.property).WhereEq(revokedColumn, false)
}

func (b binding) state(ctx context.Context) (grantRow, error) {
	row, err := b.grant(ctx).Select(scopeColumn, generationColumn, propertyColumn, revokedColumn).First[grantRow](ctx)
	if db.IsNotFound(err) {
		return grantRow{}, nil
	}
	return row, err
}

func (b binding) resolve(ctx context.Context) (binding, bool, error) {
	if !b.oauth {
		return b, true, nil
	}
	row, err := b.state(ctx)
	if err != nil || row.ScopeKey != b.configuration || row.Revoked || row.Property == "" || row.Generation == "" {
		return b, false, err
	}
	b.property, b.generation = row.Property, row.Generation
	return b, true, nil
}

type sealedGrant struct {
	Scope string
	Token *oauth2.Token
}

func seal(ctx context.Context, value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", errGrant
	}
	return crypt.EncryptString(ctx, string(raw))
}

func unseal(ctx context.Context, value string, into any) error {
	raw, err := crypt.DecryptString(ctx, value)
	if err != nil || json.Unmarshal([]byte(raw), into) != nil {
		return errGrant
	}
	return nil
}

func (b binding) decode(ctx context.Context, value string) (*oauth2.Token, error) {
	var grant sealedGrant
	if unseal(ctx, value, &grant) != nil || grant.Scope != b.scope() || grant.Token == nil || grant.Token.RefreshToken == "" {
		return nil, errGrant
	}
	return grant.Token, nil
}

// Authorize one fresh generation with a compare-and-swap against the
// connection observed at consent time. An older browser tab cannot restore it.
func (b binding) connect(ctx context.Context, prior, property string, token *oauth2.Token) error {
	b.property, b.generation = property, rand.Text()
	encrypted, err := seal(ctx, sealedGrant{b.scope(), token})
	if err != nil {
		return errGrant
	}
	values := db.Values{
		keyColumn: b.key(), scopeColumn: b.configuration, generationColumn: b.generation,
		propertyColumn: property, tokenColumn: encrypted, leaseColumn: "", untilColumn: 0, revokedColumn: false,
	}
	var n int64
	if prior == "" {
		n, err = db.Table(grantsTable).InsertOrIgnore(ctx, values)
	} else {
		n, err = b.grant(ctx).WhereEq(generationColumn, prior).Update(ctx, values)
	}
	if err != nil || n != 1 {
		return errGrant
	}
	return nil
}

func invalidate(revoked bool) db.Values {
	return db.Values{
		generationColumn: rand.Text(), propertyColumn: "", tokenColumn: "", revokedColumn: revoked,
		leaseColumn: "", untilColumn: 0,
	}
}

func (b binding) oauthReader(ctx context.Context) (googleReader, error) {
	row, err := b.currentGrant(ctx).First[grantRow](ctx)
	if err != nil {
		return googleReader{}, errGrant
	}
	token, err := b.decode(ctx, row.EncryptedToken)
	if err != nil {
		return googleReader{}, err
	}
	if !token.Valid() || !token.Expiry.IsZero() && time.Until(token.Expiry) < time.Minute {
		token, err = b.refreshToken(ctx)
		if err != nil {
			return googleReader{}, err
		}
	}
	return authenticated(token), nil
}

func authenticated(token *oauth2.Token) googleReader {
	return googleReader{client: func(ctx context.Context) *http.Client {
		return oauth2.NewClient(ctx, oauth2.StaticTokenSource(token))
	}}
}

// The database lease is shared across worker processes. Never hold a SQL
// transaction over a Google request. A late response must still own the lease
// and the exact generation when it stores a rotated refresh token.
func (b binding) refreshToken(ctx context.Context) (*oauth2.Token, error) {
	lease := rand.Text()
	now := date.Now(ctx)
	n, err := b.currentGrant(ctx).WhereLe(untilColumn, now.Unix()).Update(ctx, db.Values{
		leaseColumn: lease, untilColumn: now.Add(time.Minute).Unix(),
	})
	if err != nil {
		return nil, errGrant
	}
	if n != 1 {
		return nil, errRefreshing
	}
	owned := func() *db.Query { return b.currentGrant(ctx).WhereEq(leaseColumn, lease) }
	next := db.Values{leaseColumn: "", untilColumn: 0}
	token, refreshErr := b.rotate(ctx, owned(), next)
	n, err = owned().Update(ctx, next)
	if err != nil || n != 1 {
		return nil, errGrant
	}
	return token, refreshErr
}

func (b binding) rotate(ctx context.Context, q *db.Query, next db.Values) (*oauth2.Token, error) {
	row, err := q.First[grantRow](ctx)
	if err != nil {
		return nil, errGrant
	}
	token, err := b.decode(ctx, row.EncryptedToken)
	if err != nil {
		return nil, errGrant
	}
	if token.Valid() && (token.Expiry.IsZero() || time.Until(token.Expiry) >= time.Minute) {
		return token, nil
	}
	token.AccessToken = ""
	cfg := b.oauthConfig("")
	fresh, err := googleCall(ctx, func() (*oauth2.Token, error) {
		return cfg.TokenSource(ctx, token).Token()
	})
	if err != nil {
		var rejected *oauth2.RetrieveError
		if errors.As(err, &rejected) && rejected.ErrorCode == "invalid_grant" {
			for k, v := range invalidate(true) {
				next[k] = v
			}
		}
		return nil, errGrant
	}
	encrypted, err := seal(ctx, sealedGrant{b.scope(), fresh})
	if err != nil {
		return nil, errGrant
	}
	next[tokenColumn] = encrypted
	return fresh, nil
}
