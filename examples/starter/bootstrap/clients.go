package bootstrap

import (
	"context"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const reviewClient = "clients.review"

func demoClients() flint.Module {
	type Client = models.DemoClient
	ru := func(text string) map[string]string { return map[string]string{"ru": text} }
	group := func(key, title, translated string, keys ...string) resource.FormSection {
		g := flint.Inline(key, title, keys...)
		g.Titles = ru(translated)
		return g
	}
	car := group("car", "Car", "Автомобиль", "make", "model", "year")
	car.Columns = 3
	def := flint.Resource[Client]{
		Key: "demo-clients", Title: "Demo clients", Titles: ru("Клиенты"), Navigation: resource.Navigation{Icon: documentIcon},
		Concurrency: resource.Concurrency{RevisionColumn: starterRevisionColumn},
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required(), fields.MaxLength(120, fields.StrictLimit),
				fields.Placeholder("Full name"), fields.Labels(ru("Имя"))),
			fields.Integer("year", "Year", fields.Editable(), fields.Required(), fields.Labels(ru("Год"))),
			fields.Textarea("note", "Note", fields.Editable(), fields.Placeholder("Add a note"), fields.Labels(ru("Заметка")),
				fields.MaxLength(300, fields.SoftLimit), fields.Counter(), fields.HideOnIndex()),
			fields.Rating("quality", "Quality", fields.Editable(), fields.Stars(5), fields.Confirm(), fields.RateOnce(),
				fields.Labels(ru("Качество")), fields.Tooltip("The first confirmed rating is final.")),
			fields.Rating("service", "Service", fields.Editable(), fields.HideOnIndex(), fields.Labels(ru("Сервис"))),
			fields.Rating("review", "Supervisor review", fields.Editable(), fields.Confirm(), fields.HideOnIndex(),
				fields.Labels(ru("Оценка руководителя")), fields.CanRateUsing(func(ctx context.Context, _ Client) bool {
					return flint.Can(ctx, reviewClient)
				})),
			fields.Rating("follow_up", "Follow-up", fields.Editable(), fields.Confirm(), fields.HideOnIndex(),
				fields.Labels(ru("Обратная связь")), fields.CanRateUsing(func(_ context.Context, c Client) bool {
					return time.Now().Unix() < c.RateBefore
				})),
		},
		Presentation: resource.Presentation{
			EditLayout: &resource.FormLayout{Tabs: []resource.FormTab{{
				Key: "client", Title: "Client", Titles: ru("Клиент"),
				Sections: []resource.FormSection{
					group("name", "Name", "Имя", "name"), car, group("note", "Note", "Заметка", "note"),
					group("quality", "Quality · one rating", "Качество · одна оценка", "quality"),
					group("service", "Service · editable", "Сервис · можно изменить", "service"),
					group("review", "Supervisor review", "Оценка руководителя", "review"),
					group("follow_up", "Follow-up · first 24 hours", "Обратная связь · первые 24 часа", "follow_up"),
				},
			}}},
		},
	}
	opts := flint.ModelOptions[Client]{
		Scope: demoCatalogScope[Client],
		Authorize: func(ctx context.Context, op resource.Operation, c *Client) error {
			if op != resource.List && op != resource.Update {
				return resource.ErrForbidden
			}
			return demoCatalogPermission(ctx, op, c)
		},
		Relations: []flint.Relation[Client]{
			flint.BelongsTo[Client]("make", "Make", "make", carOptions[models.CarMake],
				func(m models.CarMake) string { return m.Name }, fields.Editable(), fields.Required(),
				fields.SearchChoicesBy("name"), fields.Labels(ru("Марка"))),
			flint.BelongsTo[Client]("model", "Model", "model", carOptions[models.CarModel],
				func(m models.CarModel) string { return m.Name }, fields.Editable(), fields.Required(),
				fields.SearchChoicesBy("name"), fields.Labels(ru("Модель"))),
		},
		Reactive: []flint.Reaction[Client]{flint.DependentRelation("model", []string{"make"}, modelsForMake)},
		ValidateUpdate: func(_ context.Context, c Client) (validation.Errors, error) {
			var invalid validation.Errors
			if c.Year < 1886 || c.Year > int64(time.Now().Year()+1) {
				invalid.Add("year", "Enter a valid model year.")
			}
			return invalid, nil
		},
	}
	return flint.Module{
		ID: "starter.clients", Permissions: []string{reviewClient},
		Resources: []flint.Registration{flint.Model(def.WithOptions(opts))},
	}
}

func carOptions[T any](_ context.Context, q *model.Builder[T]) *model.Builder[T] {
	return q.WhereGt("id", 0)
}

func modelsForMake(
	_ context.Context, draft flint.Draft[models.DemoClient], q *model.Builder[models.CarModel],
) *model.Builder[models.CarModel] {
	return q.WhereGt("make_id", 0).WhereEq("make_id", draft.Current.MakeID)
}
