// Package listquery decodes the common list URL syntax. Each caller decides
// which fields, values and pagination options are available to the reader.
package listquery

import (
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/assurrussa/flint/datagrid"
)

var ErrInvalid = errors.New("flint: invalid list query")

func Parse(params url.Values) (datagrid.Query, error) {
	query := datagrid.Query{Page: 1, Filters: make(map[string]string)}
	for _, field := range []struct {
		key  string
		dest *int
	}{{"page", &query.Page}, {"perPage", &query.PageSize}} {
		if values, ok := params[field.key]; ok {
			if len(values) != 1 {
				return datagrid.Query{}, ErrInvalid
			}
			number, err := strconv.Atoi(values[0])
			if err != nil || number < 1 {
				return datagrid.Query{}, ErrInvalid
			}
			*field.dest = number
		}
	}
	if values, ok := params["cursor"]; ok {
		if len(values) != 1 || values[0] == "" || params.Has("page") {
			return datagrid.Query{}, ErrInvalid
		}
		query.Cursor = values[0]
	}

	if values, ok := params["sort"]; ok {
		if len(values) != 1 {
			return datagrid.Query{}, ErrInvalid
		}
		key, descending := strings.CutPrefix(values[0], "-")
		if key == "" {
			return datagrid.Query{}, ErrInvalid
		}
		query.Sort, query.Desc = key, descending
	}

	for name, values := range params {
		if key, ok := strings.CutPrefix(name, "filter."); ok {
			if len(values) != 1 {
				return datagrid.Query{}, ErrInvalid
			}

			query.Filters[key] = values[0]
		}
	}

	return query, nil
}
