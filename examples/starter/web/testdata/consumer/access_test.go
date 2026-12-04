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
	const permission = "consumer.approve"
	owner := flint.Principal{Namespace: "consumer", Subject: "owner"}
	target := flint.ScopeRef{Kind: "consumer.team", ID: "A"}
	var source flint.AccessSource = consumerAccessSource{state: flint.AccessSnapshot{
		Generation: 20, Members: []flint.Principal{owner},
		Roles:       []flint.AccessRole{{ID: "approver", Name: "Approver", Permissions: []string{permission}}},
		Assignments: []flint.AccessAssignment{{Principal: owner, RoleID: "approver", Scope: target}},
	}}
	panel := flint.NewWithModules(flint.Config{
		AuthorizePrincipal: allowPanel,
		Access:             &flint.AccessConfig{Source: source, Permissions: []string{permission}},
	}, flint.Access())
	client := openConsumer(t, panel, nil)
	if err := panel.StartAccess(client.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(panel.StopAccess)
	ctx, cancel := context.WithTimeout(client.Context(), 3*time.Second)
	defer cancel()
	updates := panel.WatchAccess(ctx)
	for !panel.AccessStatus().Available {
		if _, ok := <-updates; !ok {
			t.Fatal("RBAC snapshot was not published")
		}
	}
	if err := panel.CheckAccess(flint.WithPrincipal(ctx, owner), permission, target); err != nil {
		t.Fatal(err)
	}
}
