package main

import (
	"context"
	"net/http"
	"strconv"

	"example.test/flint-consumer/policies"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type Campus struct {
	ID   int64
	Name string
}

func (Campus) TableName() string { return "campuses" }

type Instructor struct {
	ID       int64
	CampusID int64
	Name     string
	Active   bool
}

func (Instructor) TableName() string { return "instructors" }

type TrainingSession struct {
	ID         int64
	Title      string
	Room       string
	Directions string
	Capacity   int64
	Projector  bool
	Seating    string
	Published  bool
	CampusID   int64
	Campus     *Campus `model:"belongs_to,foreign_key=campus_id"`
	//nolint:lll // Existing schema uses its own link table and foreign keys.
	Instructors []Instructor `model:"belongs_to_many,table=teaching_assignments,parent_column=session_id,related_column=tutor_id"`
}

func (TrainingSession) TableName() string { return "training_sessions" }

// This consumer owns a pre-existing SQLite schema with no revision columns.
// A separate in-memory database keeps each browser run independent.
func trainingDatabase(ctx context.Context) (*db.DB, error) {
	conn, err := db.Open(db.Config{URL: "sqlite::memory:", MaxConnections: 1}, sqlite.Driver)
	if err != nil {
		return nil, err
	}
	for _, sql := range []string{
		"CREATE TABLE campuses (id INTEGER PRIMARY KEY, name TEXT NOT NULL)",
		"CREATE TABLE instructors (id INTEGER PRIMARY KEY, campus_id INTEGER NOT NULL, name TEXT NOT NULL, active BOOLEAN NOT NULL)",
		`CREATE TABLE training_sessions (id INTEGER PRIMARY KEY, campus_id INTEGER NOT NULL, title TEXT NOT NULL,
			room TEXT NOT NULL DEFAULT '', directions TEXT NOT NULL DEFAULT '', capacity INTEGER NOT NULL DEFAULT 20,
			projector BOOLEAN NOT NULL DEFAULT 0, seating TEXT NOT NULL DEFAULT 'rows', published BOOLEAN NOT NULL DEFAULT 0)`,
		"CREATE TABLE teaching_assignments (session_id INTEGER NOT NULL, tutor_id INTEGER NOT NULL, PRIMARY KEY(session_id, tutor_id))",
		"INSERT INTO campuses VALUES (1, 'Downtown'), (2, 'Harbor')",
		"INSERT INTO instructors VALUES (1, 1, 'Jordan Bell', 1), (2, 1, 'Lee Carter', 1), (3, 2, 'Ari Fox', 1), (4, 1, 'Al Ray', 0)",
	} {
		if _, err := db.Exec(conn.Context(ctx), sql); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	return conn, nil
}

func trainingModule(conn *db.DB, customClient bool) flint.Module {
	directions := fields.Text("directions", "Directions", fields.Editable(), fields.HideOnIndex())
	if customClient {
		// Use the same editor on the resource form and the independent desk.
		directions.Component = "demo.description"
	}
	renameLink := func(ctx context.Context, row TrainingSession) string {
		if !customClient {
			return ""
		}
		return flint.PanelURLFromContext(ctx, "/session-title/"+strconv.FormatInt(row.ID, 10))
	}
	session := flint.Model(flint.Resource[TrainingSession]{
		Key: "training-sessions", Title: "Training sessions",
		Concurrency: flint.Concurrency{Snapshot: true},
		Fields: []flint.Field{
			fields.Text("title", "Session title", fields.Editable(), fields.Required(), fields.LinkUsing(renameLink)),
			fields.Text("room", "Room", fields.Editable()),
			directions,
			fields.Integer("capacity", "Capacity", fields.Editable(), fields.Initial(int64(20)), fields.HideOnIndex()),
			fields.Boolean("projector", "Projector", fields.Editable(), fields.Initial(false), fields.HideOnIndex()),
			fields.Select("seating", "Seating", []resource.Choice{
				{Value: "rows", Label: "Rows"}, {Value: "circle", Label: "Circle"},
			}, fields.Editable(), fields.Initial("rows"), fields.Required(), fields.HideOnIndex()),
			fields.Boolean("published", "Published", fields.Editable(), fields.Initial(false)),
		},
		Presentation: resource.Presentation{EditLayout: &resource.FormLayout{
			Tabs: []resource.FormTab{{
				Key: "session", Title: "Session", Fields: []string{"campus", "instructors", "published"},
				Sections: []resource.FormSection{
					{Key: "heading", Title: "Heading", Fields: []string{"title"}, SaveIndependently: true},
					{
						Key: "venue", Title: "Venue", SaveIndependently: true,
						Fields: []string{"room", "directions", "capacity", "projector", "seating"},
					},
				},
			}},
		}},
	}, flint.ModelOptions[TrainingSession]{
		Connection: conn,
		Scope: func(_ context.Context, q *model.Builder[TrainingSession]) *model.Builder[TrainingSession] {
			return q
		},
		Authorize: func(ctx context.Context, op resource.Operation, _ *TrainingSession) error {
			if op != resource.List && op != resource.Create && op != resource.Update {
				return resource.ErrForbidden
			}
			principal, _ := flint.PrincipalFrom(ctx)
			return policies.AppearancePrincipal(ctx, principal)
		},
		Relations: []flint.Relation[TrainingSession]{
			flint.BelongsTo[TrainingSession]("campus", "Campus", "campus",
				func(_ context.Context, q *model.Builder[Campus]) *model.Builder[Campus] { return q.WhereGt("id", 0) },
				func(c Campus) string { return c.Name }, fields.Editable(), fields.Required(), fields.SearchChoicesBy("name")),
			flint.BelongsToMany[TrainingSession]("instructors", "Instructors", "instructors", activeInstructors,
				func(i Instructor) string { return i.Name }, fields.Editable(), fields.SearchChoicesBy("name")).
				MaxItems(2).AllowAttach(allowAssignment).AllowDetach(allowAssignment).Build(),
		},
		Reactive: []flint.Reaction[TrainingSession]{
			flint.DependentRelation("instructors", []string{"campus"}, campusInstructors),
		},
	})
	module := flint.Module{ID: "training", Resources: []flint.Registration{session}}
	if customClient {
		module.Routes = plannerRoutes(conn)
	}
	return module
}

// Both the built-in editor and this page use the registered model's policy,
// connection and update handler. The page only needs the heading.
func sessionTitlePage() flint.Module {
	return flint.Page(flint.PageOptions{
		ID: "training.title", Path: "/session-title/{id}", Title: "Rename session", Component: "SessionTitle",
		Parent: flint.ResourceDestination("training-sessions"), Hidden: true, Authorize: policies.ProjectAppearance,
		Load: func(r *web.Request) (any, error) {
			return flint.EditSection(r, "training-sessions", r.PathValue("id"), "heading")
		},
	})
}

func activeInstructors(_ context.Context, q *model.Builder[Instructor]) *model.Builder[Instructor] {
	return q.WhereEq("active", true)
}

func campusInstructors(
	_ context.Context, d flint.Draft[TrainingSession], q *model.Builder[Instructor],
) *model.Builder[Instructor] {
	return q.WhereEq("campus_id", d.Current.CampusID)
}

func allowAssignment(_ context.Context, _ TrainingSession, tutor Instructor) error {
	if !tutor.Active {
		return resource.ErrForbidden
	}
	return nil
}

// A separate, read-only page uses the SDK picker with a host-owned endpoint.
func plannerRoutes(conn *db.DB) []flint.Route {
	const page = "Training/Planner"
	return []flint.Route{
		(flint.Route{
			Method: http.MethodGet, Path: "/training-planner", Page: page, Authorize: policies.ProjectAppearance,
			Handler: func(r *web.Request) *web.Response {
				return inertia.Render(page, inertia.Props{"instructorsURL": flint.PanelURL(r, "/training-instructors")})
			},
		}).WithNavigation(flint.Navigation{ID: "training.planner", Title: "Training planner"}),
		{
			Method: http.MethodGet, Path: "/training-instructors", Authorize: policies.ProjectAppearance,
			Handler: func(r *web.Request) *web.Response {
				ctx := conn.Context(r.Context())
				query := activeInstructors(ctx, model.Query[Instructor]())
				if ids := r.URL.Query()["id"]; len(ids) > 0 {
					if len(ids) > 2 {
						return web.Abort(http.StatusBadRequest)
					}
					query = query.WhereIn("id", ids)
				} else {
					query = query.WhereLike("name", r.URL.Query().Get("q")+"%", false)
				}
				tutors, err := query.OrderBy("name").Limit(20).Get(ctx)
				if err != nil {
					return web.Abort(http.StatusInternalServerError)
				}
				choices := make([]resource.Choice, 0, len(tutors))
				for _, tutor := range tutors {
					choices = append(choices, resource.Choice{Value: strconv.FormatInt(tutor.ID, 10), Label: tutor.Name})
				}
				return web.JSON(map[string]any{"choices": choices})
			},
		},
	}
}
