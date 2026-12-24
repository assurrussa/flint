package main

import (
	"context"
	"testing"
	"time"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/access"
)

type consumerAccessSource struct {
	state access.Snapshot
}

func (s consumerAccessSource) Load(context.Context) (access.Snapshot, error) {
	return s.state, nil
}

func TestConsumerAccessContract(t *testing.T) {
	t.Parallel()
	const permission = "consumer.approve"
	owner := flint.Principal{Namespace: "consumer", Subject: "owner"}
	target := access.ScopeRef{Kind: "consumer.team", ID: "A"}
	var source access.Source = consumerAccessSource{state: access.Snapshot{
		Generation: 20, Members: []flint.Principal{owner},
		Roles:       []access.Role{{ID: "approver", Name: "Approver", Permissions: []string{permission}}},
		Assignments: []access.Assignment{{Principal: owner, RoleID: "approver", Scope: target}},
	}}
	panel := flint.New(
		flint.Config{ClientFS: consumerClientFS(flint.React), Authorize: allowPanel},
		access.Module(access.Config{Source: source, Permissions: []string{permission}}),
	)
	client := openConsumer(t, panel, nil)
	if err := panel.Access().Start(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.Access().Stop)
	ctx, cancel := context.WithTimeout(client.Context(), 3*time.Second)
	defer cancel()
	if err := panel.Access().WaitReady(ctx); err != nil {
		t.Fatalf("RBAC snapshot was not published: %v", err)
	}
	if err := panel.Access().Check(flint.WithPrincipal(ctx, owner), permission, target); err != nil {
		t.Fatal(err)
	}
}
