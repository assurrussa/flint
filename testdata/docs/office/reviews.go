package office

import (
	"context"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/form"
)

// Reviews connects a host command without creating a model or resource.
func Reviews(schedule func(context.Context, ReviewRequest) error, allowed func(*web.Request) error) flint.Module {
	save := func(r *web.Request) *web.Response {
		input, err := r.Validate[ReviewRequest]()
		if err != nil {
			return web.Fail(err)
		}
		if err := schedule(r.Context(), input); err != nil {
			return web.Fail(err)
		}
		return web.NoContent()
	}
	return flint.Module{
		ID: "office.reviews",
		Routes: flint.Prefix("/reviews",
			flint.GetForm("/", reviewForm).Menu("reviews", "Schedule a review"),
			flint.Post("/", save),
		).Policy(allowed),
	}
}

func reviewForm(r *web.Request) *web.Response {
	return flint.RenderForm(r, http.MethodPost, "/reviews", form.Form{
		Fields: []form.Field{
			form.Text("team", "Team").Default("Harbour desk").ReadOnly(),
			form.Email("email", "Contact email").Hint("Used for review only."),
			form.Number("fee", "Fee").Default("12.50"),
			form.Date("day", "Review date"),
			form.Time("at", "Review time").Hint("Office time"),
		},
		Submit:  "Schedule review",
		Success: "Review scheduled.",
	})
}

// ReviewRequest deliberately ignores team. The command resolves it from the
// authenticated session and uses the office time zone.
type ReviewRequest struct {
	Email string `json:"email"`
	Fee   string `json:"fee"`
	Day   string `json:"day"`
	At    string `json:"at"`
}

func (f *ReviewRequest) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Fee, rule.Required, rule.DecimalBetween(0, 2)),
		rule.Field(&f.Day, rule.Required, rule.DateFormat("2006-01-02")),
		rule.Field(&f.At, rule.Required, rule.DateFormat("15:04", "15:04:05")),
	)
}
