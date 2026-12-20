package analytics

import (
	"context"
	"crypto/rand"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"golang.org/x/oauth2"

	"github.com/assurrussa/flint"
)

// The browser carries a random state or a reference to the property picker.
// Only a digest enters storage. Neither can be used in another login.
type attempt struct {
	Key, Actor, Config, Prior, Redirect string
	Verifier                            string
	Token                               *oauth2.Token
	Options                             []propertyOption
	Expires                             int64
}

func actor(r *web.Request) string {
	p, ok := flint.PrincipalFrom(r.Context())
	if !ok || !r.HasSession() || r.Session().ID() == "" {
		return ""
	}
	return digest(p.Namespace, p.Subject, r.Session().ID())
}

func (a attempt) save(ctx context.Context) (string, error) {
	key := rand.Text()
	a.Expires = date.Now(ctx).Add(10 * time.Minute).Unix()
	payload, err := seal(ctx, a)
	if err != nil {
		return "", errGrant
	}
	err = db.Table(attemptsTable).Insert(ctx, db.Values{
		attemptColumn: digest(key), actorColumn: a.Actor, keyColumn: a.Key, expiryColumn: a.Expires, payloadColumn: payload,
	})
	return key, err
}

func pruneAttempts(ctx context.Context) error {
	_, err := db.Table(attemptsTable).WhereLe(expiryColumn, date.Now(ctx).Unix()).Delete(ctx)
	return err
}

func readAttempt(r *web.Request, ref string, consume bool) (attempt, bool) {
	ctx := r.Context()
	identity := actor(r)
	if ref == "" || len(ref) > 128 || identity == "" {
		return attempt{}, false
	}
	query := db.Table(attemptsTable).On(db.From(ctx).Writer()).WhereEq(attemptColumn, digest(ref)).
		WhereEq(actorColumn, identity).WhereGt(expiryColumn, date.Now(ctx).Unix())
	ciphertext, err := query.Value[string](ctx, payloadColumn)
	if err != nil {
		return attempt{}, false
	}
	var a attempt
	if unseal(ctx, ciphertext, &a) != nil || a.Actor != identity || a.Expires <= date.Now(ctx).Unix() {
		return attempt{}, false
	}
	if consume {
		n, err := query.Delete(ctx)
		if err != nil || n != 1 {
			return attempt{}, false
		}
	}
	return a, true
}

func (a attempt) matches(b binding) bool {
	return b.oauth && a.Key == b.key() && a.Config == b.configuration
}

func (a attempt) allows(property string) bool {
	for _, p := range a.Options {
		if property == p.Value {
			return true
		}
	}
	return false
}
