# Use Laravel Go scopes as list filters

An application can reuse the same [Laravel Go scopes](https://laravel.com/go/docs/models#scopes)
in a public catalogue and a Flint resource. Keep the functions beside the model.
The model package only needs `go.laravel.com/model` for these functions.

```go
func ByCity(id int64) func(*model.Builder[Product]) *model.Builder[Product] {
    return func(q *model.Builder[Product]) *model.Builder[Product] {
        return q.WhereEq("city_id", id)
    }
}

func Showcase(q *model.Builder[Product]) *model.Builder[Product] {
    return q.WhereEq("active", true).OrWhereEq("featured", true)
}
```

In the catalogue, call `q.Scope(models.ByCity(id)).Scope(models.Showcase)`
on the query allowed for the current reader. In the panel, register the same
functions on your existing `flint.ModelOptions[models.Product]`.

```go
const (
    city     crud.Key[int64] = "city_id"
    showcase crud.Key[bool]  = "showcase"
)

options.Filters = []crud.Option[models.Product]{
    crud.WithFilters(
        crud.ScopeValue(city, "City", models.ByCity),
        crud.ScopeToggle(showcase, "Showcase", models.Showcase).
            WithLabels(map[string]string{"ru": "На витрине"}),
    ),
}
```

Both adapters also accept string literals, such as
`crud.ScopeToggle("showcase", "Showcase", models.Showcase)`. Filter keys share
one namespace with inherited filters. Use `crud.ExcludeFilters[models.Product]`
to remove an inherited key before replacing it.

## Bind a mandatory model scope

For a resource that always shows the showcase selection, set the mandatory
scope in its registration. A user cannot remove it by changing the URL.

```go
options.Scope = crud.ModelScope(models.Showcase)
```

The adapter uses the registered connection and groups the model predicate
once. A missing function fails registration. A returned nil builder matches
no records. Keep a context-aware `Scope` when visibility depends on the
current actor or tenant. An independent `Authorize` policy is still required.
See the [orders registration](../examples/starter/bootstrap/orders.go).

Declare both policies on the resource itself. An extension can narrow
them with `NarrowScope` and `AuthorizeAdd`. Registration fails if either
base policy is missing, even when an extension provides its own checks.
A context-aware scope that returns a nil builder also matches no records.

## How the filters apply

With `filter.city_id=7&filter.showcase=true`, Flint selects visible products
in city 7 that are active or featured. Each condition group is combined with
the others using `AND`. An `OrWhere` in `Showcase` stays inside its group.
The page total and an authorized export use the same filters. A separate
`Records().Count` call uses the default list settings.

Keep mandatory row restrictions in `ModelOptions.Scope` and operation permissions
in `Authorize` and the panel's access policy. Anyone can remove a list filter
from the URL. Direct record reads check the resource's own access rules.
Use the supplied builder to add predicates. Flint controls the connection,
ordering and pagination of the list.

- `ScopeValue` parses input before invoking the factory. Both `0` and `false`
  are values. A boolean factory supports filtering for either state.
- `ScopeToggle` invokes the scope only for `true`. Explicit `false` skips it.
  With `options.DefaultFilters = map[string]string{"showcase": "true"}`, the
  list starts with the checkbox selected. Flint sets `defaultChecked` on that
  control so clearing it sends `filter.showcase=false`. Resetting the filters
  restores the checked state. An ordinary `crud.Toggle` still passes explicit
  `false` to its callback.
- Missing and empty named filters follow [list defaults](datagrid.md#defaults-and-context-for-model-lists).
  Flint validates all filter values before running a scope factory.
  A nil callback fails registration. A factory that returns a nil function,
  or a scope that returns a nil builder, matches no rows.

## Typed filter values

`city.Set(7)` creates a `crud.Argument`. Passing a string to this integer key
fails at compile time. `Argument.Encode()` returns the public key, the raw
value and an error. It preserves empty strings, zero and false. Apply URL
escaping once when encoding the complete query. The destination resource
checks that the filter is registered.

| Go value | Encoded value |
| --- | --- |
| `string` | Original UTF-8 text |
| `bool` | `true` or `false` |
| `int64` | Signed base-10 integer |
| `float64` | Finite number with round-trip precision |
| `date.Date` | Calendar date in `YYYY-MM-DD` |
| `time.Time` | UTC timestamp in RFC 3339 with up to nine fractional digits |
| `numeric.Decimal` | Exact decimal with trailing fractional zeros preserved |

`Argument.Kind()` reports the value type. For invalid arguments it returns an
empty string and `Encode()` returns `resource.ErrInvalidQuery`.

<details lang="ru">
<summary>Как подключить скоуп модели к фильтру списка</summary>

Передайте ту же функцию Laravel Go в `crud.ScopeToggle` для переключателя или в
`crud.ScopeValue` для фильтра со значением. Обязательное ограничение по организации
применяйте отдельно. Сброс фильтров не должен открывать чужие записи.

</details>
