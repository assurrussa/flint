package main_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/appearance"
	"github.com/assurrussa/flint/resource"
)

const appearanceOwner = "owner"

func TestProjectAppearanceOperations(t *testing.T) {
	t.Parallel()
	const namespace = "starter-test"
	cfg := flint.Config{
		ResolvePrincipal: headerPrincipal(namespace),
		Authorize: func(_ context.Context, principal flint.Principal) error {
			if principal.Namespace == namespace && (principal.Subject == appearanceOwner || principal.Subject == "editor") {
				return nil
			}
			return resource.ErrForbidden
		},
	}
	panel := flint.New(cfg, flint.ProjectAppearance(appearanceOwnerPolicy))
	options := databaseOptions(t)
	options.Env = options.Env.With(map[string]string{"FLINT_TABLE_PREFIX": "shared_"})
	replaceStarterPanel(t, &options, panel)
	client := laraveltest.New(t, options)
	client.Command("migrate --force").AssertSuccessful()
	ctx := client.Context()
	if _, err := panel.Appearance().Read(ctx); !errors.Is(err, flint.ErrUnauthenticated) {
		t.Fatalf("missing identity: %v", err)
	}
	unlisted := flint.WithPrincipal(ctx, flint.Principal{Namespace: namespace, Subject: "external"})
	if _, err := panel.Appearance().Read(unlisted); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("unlisted identity: %v", err)
	}

	editor := flint.WithPrincipal(ctx, flint.Principal{Namespace: namespace, Subject: "editor"})
	current, err := panel.Appearance().Read(editor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := panel.Appearance().Save(editor, current); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("read-only user attempted to edit: %v", err)
	}
	client.WithHeader("X-Test-Subject", "editor").PatchJSON(appearanceURL, map[string]any{"revision": 1}).
		AssertStatus(http.StatusForbidden).AssertJSONPath("code", "appearance_forbidden")

	ctx = flint.WithPrincipal(ctx, flint.Principal{Namespace: namespace, Subject: appearanceOwner})
	winner := raceProjectAppearance(t, ctx, panel, current)
	client.WithHeader("X-Test-Subject", appearanceOwner).Get(appearanceURL).AssertOK().
		AssertProp("appearance.project.revision", winner.Revision).
		AssertProp("appearance.project.start", winner.Start)
}

func appearanceOwnerPolicy(ctx context.Context, principal flint.Principal) error {
	if _, isRequest := ctx.(*web.Request); isRequest {
		return errors.New("shared appearance policy got an HTTP request")
	}
	if principal.Subject != appearanceOwner {
		return resource.ErrForbidden
	}
	return nil
}

func headerPrincipal(namespace string) func(*web.Request) (flint.Principal, bool, error) {
	return func(r *web.Request) (flint.Principal, bool, error) {
		subject := r.Header.Get("X-Test-Subject")
		return flint.Principal{Namespace: namespace, Subject: subject}, subject != "", nil
	}
}

func raceProjectAppearance(
	t *testing.T, ctx context.Context, panel *flint.Panel, baseline appearance.Project,
) appearance.Project {
	t.Helper()
	var results [2]struct {
		out appearance.Outcome
		err error
	}
	start := make(chan struct{})
	var workers sync.WaitGroup
	colors := []string{"#345a8f", "#213b51", "#61718a"}
	for i, color := range colors[:2] {
		workers.Go(func() {
			update := baseline
			update.Fill = "solid"
			if strings.EqualFold(color, baseline.Start) {
				color = colors[2]
			}
			update.Start = color
			<-start
			results[i].out, results[i].err = panel.Appearance().Save(ctx, update)
		})
	}
	close(start)
	workers.Wait()

	var saved appearance.Project
	var stale *appearance.ConflictError
	for _, result := range results {
		switch {
		case result.err == nil && result.out.Changed && saved.Revision == "":
			saved = result.out.Project
		case stale == nil && errors.As(result.err, &stale):
		default:
			t.Fatalf("unexpected save result: %+v, %v", result.out, result.err)
		}
	}
	if stale == nil || stale.Current.Revision != saved.Revision || stale.Current.Start != saved.Start ||
		saved.Revision == baseline.Revision {
		t.Fatalf("save result %+v, conflict %+v", saved, stale)
	}
	return saved
}
