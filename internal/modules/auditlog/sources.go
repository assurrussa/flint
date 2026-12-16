package auditlog

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/resource"
)

// Source holds trusted configuration, never serialized into page props.
type Source struct {
	Key        string
	Label      string
	Connection *db.DB
	Authorize  func(context.Context) error
}

type choice struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// Databases returns the server-side connections to check with flint:doctor.
func (s *Service) Databases() map[string]*db.DB {
	if s == nil {
		return nil
	}
	connections := make(map[string]*db.DB, len(s.sources))
	for _, src := range s.sources {
		connections[src.Key] = src.Connection
	}
	return connections
}

var sourceKey = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_-]{0,63}$")

func validateSources(sources []Source) error {
	keys := make(map[string]bool)
	for _, s := range sources {
		if !sourceKey.MatchString(s.Key) || keys[s.Key] || strings.TrimSpace(s.Label) == "" ||
			s.Connection != nil && s.Connection.Pool() == nil {
			return errors.New("flint: invalid or duplicate audit source")
		}
		keys[s.Key] = true
	}
	return nil
}

func (s *Service) selectSource(ctx context.Context, key string) (Source, []choice, error) {
	if err := authorizeAudit(ctx); err != nil {
		return Source{}, nil, err
	}
	var selected Source
	var choices []choice
	for _, src := range s.sources {
		if src.Authorize != nil {
			err := src.Authorize(ctx)
			if errors.Is(err, resource.ErrForbidden) {
				continue
			}
			if err != nil {
				return Source{}, nil, err
			}
		}
		choices = append(choices, choice{src.Key, src.Label})
		if src.Key == key || key == "" && selected.Key == "" {
			selected = src
		}
	}
	if selected.Key == "" {
		return Source{}, nil, resource.ErrForbidden
	}
	return selected, choices, nil
}
