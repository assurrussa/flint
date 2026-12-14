package laravelmodel

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

type listFormatter[T any] struct {
	key    string
	format func(T) string
}

func compileListFormatters[T any](fields []binding) ([]listFormatter[T], error) {
	var formatters []listFormatter[T]
	for _, bound := range fields {
		field := bound.field
		if field.ListText == nil {
			continue
		}
		if !field.Read {
			return nil, fmt.Errorf("field %q: DisplayUsing requires a readable field", field.Key)
		}
		format, ok := field.ListText.(func(T) string)
		if !ok || format == nil {
			return nil, fmt.Errorf("field %q: DisplayUsing requires a value function for this resource model", field.Key)
		}
		formatters = append(formatters, listFormatter[T]{key: field.Key, format: format})
	}
	return formatters, nil
}

type listLink[T any] struct {
	key string
	url func(context.Context, T) string
}

func compileListLinks[T any](fields []binding) ([]listLink[T], error) {
	var links []listLink[T]
	for _, bound := range fields {
		field := bound.field
		if field.ListLink == nil {
			continue
		}
		link, ok := field.ListLink.(func(context.Context, T) string)
		if !ok || link == nil || !field.Read || field.Upload != nil || field.Display != "" || field.Component != "" {
			return nil, fmt.Errorf("field %q: LinkUsing requires a readable scalar field and a link function for this model", field.Key)
		}
		links = append(links, listLink[T]{field.Key, link})
	}
	return links, nil
}

func listLinkPath(raw string) string {
	target, err := url.Parse(raw)
	if err != nil || target.Host != "" || target.Scheme != "" ||
		!strings.HasPrefix(target.Path, "/") || strings.HasPrefix(target.Path, "//") ||
		strings.Contains(target.Path, "\\") || strings.ContainsAny(raw, "\t\r\n") {
		return ""
	}
	return raw
}
