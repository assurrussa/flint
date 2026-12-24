package main

import (
	"context"
	"testing"
	"time"

	"github.com/assurrussa/flint"
)

type consumerAccessSource struct {
	state flint.AccessSnapshot
}

func (s consumerAccessSource) Load(context.Context) (flint.AccessSnapshot, error) {
	return s.state, nil
}

func TestConsumerAccessContract(t *testing.T) {
	t.Parallel()
	const permission = "consumer.approve"
	owner := flint.Principal{Namespace: "consumer", Subject: "owner"}
	target := flint.ScopeRef{Kind: "consumer.team", ID: "A"}
	var source flint.AccessSource = consumerAccessSource{state: flint.AccessSnapshot{
		Generation: 20, Members: []flint.Principal{owner},
		Roles:       []flint.AccessRole{{ID: "approver", Name: "Approver", Permissions: []string{permission}}},
		Assignments: []flint.AccessAssignment{{Principal: owner, RoleID: "approver", Scope: target}},
	}}
	panel := flint.New(
		flint.Config{ClientFS: consumerClientFS(flint.React), Authorize: allowPanel},
		flint.Access(flint.AccessConfig{Source: source, Permissions: []string{permission}}),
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
