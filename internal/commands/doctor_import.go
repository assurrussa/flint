package commands

import (
	"context"
	"database/sql"
	"fmt"

	"go.laravel.com/db"

	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/panelstore"
)

type importTarget struct {
	resource   string
	connection *db.DB
}

// A panel has one resolved prefix. Multiple resource handles may point at
// the same writer, including when the host configured read replicas.
func checkImportTargets(ctx context.Context, prefix string, targets []importTarget) []DoctorCheck {
	ctx = panelstore.WithPrefix(ctx, prefix)
	missing := make(map[*sql.DB]string)
	checks := make([]DoctorCheck, 0, len(targets))
	for _, target := range targets {
		pool := target.connection.Pool()
		problem, found := missing[pool]
		if !found {
			problem = importing.MissingBusinessSchema(db.Writer(target.connection.Context(ctx)))
			missing[pool] = problem
		}
		check := DoctorCheck{
			ID: "import." + target.resource, Status: statusOK,
			Message: fmt.Sprintf("Resource %q business import storage", target.resource),
		}
		if problem != "" {
			check.Status = statusFail
			check.Message += fmt.Sprintf(" requires flint.ImportMigrations(%q) on the resource writer. Check %s", prefix, problem)
		}
		checks = append(checks, check)
	}
	return checks
}
