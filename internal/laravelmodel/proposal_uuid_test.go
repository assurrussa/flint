package laravelmodel_test

import (
	"context"
	"errors"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type proposalTeam struct {
	ID       string
	Name     string
	Revision int64
	ParentID string
	Parent   *proposalTeam `model:"belongs_to"`
}

func TestProposalInvalidPostgresUUID(t *testing.T) {
	t.Parallel()
	ctx, id := postgresTeamFixture(t)
	if _, err := db.Exec(ctx, `CREATE TEMP TABLE proposal_teams AS
		SELECT id, 'Original'::text AS name, 1::bigint AS revision, id AS parent_id FROM initial_teams`); err != nil {
		t.Fatal(err)
	}
	scope := func(_ context.Context, q *model.Builder[proposalTeam]) *model.Builder[proposalTeam] { return q }
	teams, err := laravelmodel.Compile(resource.Definition[proposalTeam]{
		Key: "teams", Title: "Teams", Presentation: resource.Presentation{TitleField: "name"},
		Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields:      []resource.Field{fields.Text("id", "ID"), fields.Text("name", "Name", fields.Editable())},
	}, laravelmodel.Options[proposalTeam]{
		Scope:     scope,
		Authorize: func(context.Context, resource.Operation, *proposalTeam) error { return nil },
		History:   laravelmodel.History[proposalTeam]().Fields("name"),
		Relations: []laravelmodel.Relation[proposalTeam]{
			laravelmodel.BelongsTo[proposalTeam]("parent", "Parent", "parent",
				func(_ context.Context, q *model.Builder[proposalTeam]) *model.Builder[proposalTeam] {
					return q.WhereGt("revision", 0)
				},
				func(team proposalTeam) string { return team.Name }, fields.Editable()),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	spec := laravelmodel.ReadSpec{
		Key: "teams", List: []string{"id", "name"}, Detail: []string{"id", "name"},
		ProposeCreate: []string{"name", "parent"}, ProposeUpdate: []string{"name"},
	}
	plan, err := laravelmodel.CompileProposals(teams, spec, map[string]laravelmodel.Compiled{"teams": teams},
		[]laravelmodel.ReadSpec{spec})
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []resource.Operation{resource.Update, resource.Create} {
		prepare := func(key string) error {
			return db.Transaction(ctx, func(tx context.Context) error {
				values := map[string]any{"name": "Changed"}
				if op == resource.Create {
					values["parent"], key = key, ""
				}
				_, err := plan.Prepare(tx, op, key, values)
				return err
			})
		}
		if err := prepare("not-a-uuid"); !errors.Is(err, resource.ErrInvalidQuery) {
			t.Errorf("%s with invalid UUID: %v", op, err)
		}
		if err := prepare(id); err != nil {
			t.Errorf("%s with valid UUID: %v", op, err)
		}
	}
}
