package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/console"

	"github.com/assurrussa/flint/internal/laravelmodel"
)

// This focused command reads no module tables or migration rows. Without
// --fields the usual doctor and its module checks retain their old contract.
func (c *doctorCommand) describeFields(ctx context.Context, output *console.Console) error {
	if c.prefix.table != "" {
		return errors.New("flint: --fields and --index-prefix are separate checks")
	}
	report := laravelmodel.FieldMap{Resource: c.fields}
	if model := c.snapshot.models[c.fields]; model != nil {
		report = laravelmodel.InspectFields(ctx, model, c.strict)
	}
	switch {
	case c.asJSON:
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return fmt.Errorf("flint: encode field map: %w", err)
		}
		output.Line(string(data))
	case report.Model == "":
		output.Line("Unknown model resource: " + c.fields)
	default:
		output.Line(fmt.Sprintf("Fields for %s (%s)", report.Resource, report.Model))
		if report.Connection != "" {
			output.Line("Writer: " + report.Connection)
		}
		for _, field := range report.Fields {
			output.Line(describeMapping(field))
		}
	}
	if !report.OK {
		return console.Exit(1)
	}
	return nil
}

func describeMapping(field laravelmodel.FieldMapping) string {
	parts := []string{"[" + field.Status + "]"}
	if field.Key != "" {
		parts = append(parts, field.Key, field.Kind)
	}
	parts = append(parts, field.Model+"."+field.GoField, "("+field.GoType+")", field.Source)
	if field.Relation != "" {
		parts = append(parts, field.Relation, field.Target)
	}
	if field.Column != "" {
		parts = append(parts, "->", field.Table+"."+field.Column)
	}
	return strings.Join(parts, " ")
}
