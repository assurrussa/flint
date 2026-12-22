package laravelmodel

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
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

func compileTooltips[T any](fields []binding) ([]listFormatter[T], error) {
	var tips []listFormatter[T]
	for _, b := range fields {
		f := b.field
		if f.ListTooltip == nil {
			continue
		}
		format, ok := f.ListTooltip.(func(T) string)
		if !ok || format == nil || !f.Read || (f.HideOnIndex && f.HideOnDetail) {
			return nil, fmt.Errorf("field %q: TooltipUsing requires a visible readable field and its model type", f.Key)
		}
		tips = append(tips, listFormatter[T]{key: f.Key, format: format})
	}
	return tips, nil
}

type listLink[T any] struct {
	key      string
	url      func(context.Context, T) string
	external bool
}

func compileListLinks[T any](fields []binding) ([]listLink[T], error) {
	var links []listLink[T]
	for _, bound := range fields {
		field := bound.field
		if field.ListLink == nil {
			if field.ExternalLink {
				return nil, fmt.Errorf("field %q: external link requires ExternalLinkUsing", field.Key)
			}
			continue
		}
		link, ok := field.ListLink.(func(context.Context, T) string)
		if !ok || link == nil || !field.Read || field.Upload != nil || field.Display != "" || field.Component != "" {
			return nil, fmt.Errorf("field %q: link options require a readable scalar field and a typed function for this model", field.Key)
		}
		links = append(links, listLink[T]{key: field.Key, url: link, external: field.ExternalLink})
	}
	return links, nil
}

func (l listLink[T]) href(ctx context.Context, row T) string {
	raw := l.url(ctx, row)
	if l.external {
		return externalLinkURL(raw)
	}
	return listLinkPath(raw)
}

func externalLinkURL(raw string) string {
	const scheme = "https://"
	// Match the browser's required authority syntax. Do not let URL parsers
	// repair an absent authority, trim controls, or interpret a backslash.
	if len(raw) <= len(scheme) || !strings.EqualFold(raw[:len(scheme)], scheme) ||
		strings.ContainsFunc(raw, func(r rune) bool { return r <= ' ' || r == 127 || r == '\\' }) {
		return ""
	}
	target, err := url.Parse(raw)
	if err != nil || target.Scheme != "https" || target.Hostname() == "" || target.User != nil ||
		strings.HasSuffix(target.Host, ":") {
		return ""
	}
	if port := target.Port(); port != "" {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return ""
		}
	}
	return target.String()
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
