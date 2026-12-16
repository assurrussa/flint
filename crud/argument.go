package crud

import (
	"math"
	"strconv"
	"time"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/numeric"

	"github.com/assurrussa/flint/resource"
)

// Key names a public filter and fixes the type accepted by its Set method.
type Key[V Value] string

// Argument holds a filter value for a resource query. Construct one with Key.Set.
type Argument struct {
	key, raw, kind string
}

// Set binds a value to the key, preserving explicit zero values.
func (k Key[V]) Set(v V) Argument {
	if k == "" || !utf8.ValidString(string(k)) {
		return Argument{}
	}
	raw, ok := encodeValue(v)
	if !ok {
		return Argument{}
	}
	return Argument{key: string(k), raw: raw, kind: filterKind(v)}
}

// Kind reports the filter value type, or an empty string for an invalid argument.
func (a Argument) Kind() string { return a.kind }

// Encode returns the public key and unescaped filter value. The destination
// resource still validates the key and the value against its registered filters.
func (a Argument) Encode() (key string, raw string, err error) {
	if a.kind == "" {
		return "", "", resource.ErrInvalidQuery
	}
	return a.key, a.raw, nil
}

func encodeValue[V Value](value V) (string, bool) {
	switch v := any(value).(type) {
	case string:
		return v, utf8.ValidString(v)
	case bool:
		return strconv.FormatBool(v), true
	case int64:
		return strconv.FormatInt(v, 10), true
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return "", false
		}
		return strconv.FormatFloat(v, 'g', -1, 64), true
	case date.Date:
		raw := v.String()
		_, err := date.Parse(raw)
		return raw, err == nil
	case time.Time:
		text, err := v.UTC().MarshalText()
		return string(text), err == nil
	case numeric.Decimal:
		// numeric.New accepts arbitrary scales. Bound padding before String
		// allocates it, using the maximum scale supported by numeric.Parse.
		if v.Scale() < 0 || v.Scale() > 1000 {
			return "", false
		}
		raw := v.String()
		_, err := numeric.Parse(raw)
		return raw, err == nil
	default:
		return "", false
	}
}
