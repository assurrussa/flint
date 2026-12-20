package office_test

import (
	"context"
	"net/http"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/testdata/docs/office"
)

func TestReviewRequest(t *testing.T) {
	for _, client := range []flint.Client{flint.React, flint.Vue} {
		t.Run(string(client), func(t *testing.T) {
			cfg := officeConfig(client)
			var commands []office.ReviewRequest
			schedule := func(_ context.Context, input office.ReviewRequest) error {
				commands = append(commands, input)
				return nil
			}
			allowed := func(r *web.Request) error {
				if r.Header.Get("X-Test-Role") != "reviewer" {
					return resource.ErrForbidden
				}
				return nil
			}
			panel := flint.New(cfg, flint.Shell(office.Reviews(schedule, allowed))...)
			app := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{panel}})
			const path = "/office/reviews"
			app.Get(path).AssertStatus(http.StatusForbidden)
			app.PostJSON(path, struct{}{}).AssertStatus(http.StatusForbidden)
			reviewer := app.WithHeader("X-Test-Role", "reviewer")
			reviewer.Get(path).AssertOK().AssertInertia(flint.FormPage).AssertPropMissing("resource").
				AssertProp("form.url", path).AssertProp("form.fields.0.readOnly", true).
				AssertProp("form.fields.1.hint", "Used for review only.").AssertProp("form.fields.1.kind", "text").
				AssertProp("form.fields.1.inputType", "email").AssertProp("form.fields.2.inputType", "number").
				AssertProp("form.values.fee", "12.50").AssertProp("form.fields.3.inputType", "date").
				AssertProp("form.fields.4.inputType", "time")
			reviewer.PostJSON(path, map[string]string{"email": "editor", "fee": "12.345", "day": "2027-02-29", "at": "24:01"}).
				AssertStatus(http.StatusUnprocessableEntity).AssertInvalid("email", "fee", "day", "at")
			for _, clock := range []string{"09:15", "09:15:30"} {
				reviewer.PostJSON(path, map[string]string{
					"email": "editor@example.test", "fee": "12.50", "day": "2027-01-15",
					"at": clock, "team": "another office",
				}).AssertStatus(http.StatusNoContent)
			}
			if len(commands) != 2 || commands[0].Fee != "12.50" || commands[0].At != "09:15" || commands[1].At != "09:15:30" {
				t.Fatalf("unexpected review commands: %+v", commands)
			}
		})
	}
}
