# Link to a filtered resource

Use the same [typed keys and native scopes](native-scopes.md) in a resource and in the links to its index. The starter's [attachment list](../examples/starter/bootstrap/message_attachments.go) uses the post ID on an edit form. The same selection can be shared between modules.

```go
const city crud.Key[int64] = "city_id"
const showcase crud.Key[bool] = "showcase"

selection := flint.ResourceLink("products").Filters(city.Set(7), showcase.Set(true))
href, err := selection.URL(r) // inside an authorized panel request
```

With the panel mounted at `/office`, the result is `/office/products?filter.city_id=7&filter.showcase=true`. The server supplies the current panel prefix, including any read-only role preview. Pass the request context through field and module callbacks. Outside the panel request, even a context with an explicit principal cannot resolve a link.

## Keep each selection independent

```go
recent := selection.Sort(resource.Sort{Key: "created", Direction: resource.Descending})
second := recent.PerPage(25).Page(2)
```

Each method returns a new value. Filtering, sorting or changing the page size resets the position. Use registered sortable fields and page sizes. On cursor lists pass `Cursor(page.Navigation.NextCursor)` only for a nonempty cursor from the same resource, filters and order. A cursor contains boundary values, not a signed description of the selection. Flint checks its shape and column names. Changing the direction or the data can still change what the user sees. Do not combine a cursor and a page number.

## Handle a link that cannot be resolved

- Omit a link on `resource.ErrForbidden` or `resource.ErrNotFound`. For a `fields.LinkUsing` callback return an empty URL to retain the field's text.
- Report `resource.ErrInvalidQuery` and unexpected failures to the host. Never substitute an unfiltered link. Repeated filter keys, unknown fields, mismatched types and invalid page parameters fail validation.
- The request checks access to each target once, then validates each link separately. Building a URL neither loads rows nor runs the model scope factory. The destination checks access again and applies the viewer's own row restrictions when opened.
- Put permanent restrictions in the server's authorization policy and `flint.Resource[T].Scope`. A user can edit or remove any filter in a URL.
