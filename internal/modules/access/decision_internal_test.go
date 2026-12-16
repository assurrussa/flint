package access

import (
	"errors"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/internal/accesscheck"
	"github.com/assurrussa/flint/internal/panel"
	"github.com/assurrussa/flint/resource"
)

func TestProposalWriteCannotWidenNarrowedDecision(t *testing.T) {
	actor := Principal{Namespace: panel.AdminNamespace, Subject: "1"}
	ctx := panel.WithPrincipal(laraveltest.New(t, laravel.Options{}).Context(), actor)
	svc := &Service{State: &State{}, App: config.From(ctx), Config: &Config{
		Source: policyExpirySource{Generation: 1, Members: []Principal{actor}},
	}}
	d, err := svc.ProposalReader(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	read := accesscheck.Bind(ctx, d)
	write, err := svc.EnableProposalWrite(read, actor)
	if err != nil || !accesscheck.AllowsMutation(write) || accesscheck.AllowsMutation(read) {
		t.Fatalf("expected an independent write context, got %v", err)
	}
	narrowed := d.Narrow(func(key string) bool { return key == "orders.view" }).Narrow(func(string) bool { return true })
	if narrowed.limitPermission("orders.update") || !narrowed.limitPermission("orders.view") {
		t.Fatal("a second restriction must preserve the first one")
	}
	if _, err = svc.EnableProposalWrite(accesscheck.Bind(ctx, narrowed), actor); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("narrowed decision accepted for writes: %v", err)
	}
	if _, err = svc.EnableProposalWrite(write, actor); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("write authority retained after transition: %v", err)
	}
	svc.State = &State{}
	if _, err = svc.EnableProposalWrite(read, actor); !errors.Is(err, resource.ErrForbidden) {
		t.Fatalf("another installation accepted the decision: %v", err)
	}
}
