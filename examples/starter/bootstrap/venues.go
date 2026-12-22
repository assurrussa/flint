package bootstrap

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/database/migrations"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const (
	venuesKey       = "demo-venues"
	venuesFlag      = "FLINT_DEMO_VENUES"
	venueDraftsFlag = "FLINT_DEMO_VENUE_DRAFTS"
	venueOwner      = "owner"
	venueDetails    = "venue"
	venueContacts   = "contacts"
	venuePhone      = "phone"
	venueWebsite    = "website"
)

func venueMigrations(env *config.Env, editable bool) []db.Migration {
	if !editable || !env.Bool(venuesFlag, true) {
		return nil
	}
	return migrations.DemoVenues(env.Bool(venueDraftsFlag, false))
}

func demoVenues(drafts bool) flint.Registration {
	type Venue = models.DemoVenue
	ru := func(text string) map[string]string { return map[string]string{"ru": text} }
	contacts := resource.Equal(venueContacts, "true")
	definition := flint.Resource[Venue]{
		Key: venuesKey, Title: "Venues", Titles: ru("Заведения"), Navigation: resource.Navigation{Icon: demoStoreIcon},
		Concurrency: resource.Concurrency{RevisionColumn: starterRevisionColumn},
		Fields: []flint.Field{
			fields.Integer("id", "ID", fields.Sortable()),
			fields.Text(demoCatalogNameKey, "Venue name", fields.Editable(), fields.Required(), fields.Searchable(),
				fields.Sortable(), fields.Labels(ru("Название заведения"))),
			fields.Text(shippingAddressKey, "Address", fields.Editable(), fields.Required(), fields.Labels(ru("Адрес"))),
			fields.Boolean(venueContacts, "Add contact details", fields.Editable(), fields.Initial(true),
				fields.HideOnIndex(), fields.Labels(ru("Добавить контакты"))),
			fields.Text(venuePhone, "Phone", fields.Editable(), fields.Labels(ru("Телефон"))),
			fields.Text(venueWebsite, "Website", fields.Editable(), fields.Labels(ru("Сайт"))),
		},
		Presentation: resource.Presentation{
			TitleField: demoCatalogNameKey,
			CreateLayout: &resource.FormLayout{Size: "md", Tabs: []resource.FormTab{
				{Key: venueOwner, Title: "Owner", Titles: ru("Владелец"), Fields: []string{venueOwner}},
				{
					Key: venueDetails, Title: "Venue", Titles: ru("Заведение"),
					Fields: []string{demoCatalogNameKey, shippingAddressKey, venueContacts},
				},
				{Key: venueContacts, Title: "Contacts", Titles: ru("Контакты"), Fields: []string{venuePhone, venueWebsite}},
			}},
			Rules: map[string]resource.FieldRules{
				venuePhone: {VisibleWhen: contacts}, venueWebsite: {VisibleWhen: contacts},
			},
		},
	}
	wizard := &flint.Wizard[Venue]{Optional: []string{venueOwner}, ValidateStep: validateVenueStep}
	if drafts {
		wizard.Drafts = venueDrafts()
	}
	options := flint.ModelOptions[Venue]{
		Scope: demoCatalogScope[Venue], Authorize: authorizeVenue,
		Relations: []flint.Relation[Venue]{
			flint.BelongsTo[Venue](venueOwner, "Owner", venueOwner, venueOwners,
				func(s models.DemoSeller) string { return s.Name }, fields.Editable(), fields.Labels(ru("Владелец"))),
		},
		Wizard: wizard,
	}
	demoCatalogWriters(&options, "venue")
	return flint.Model(definition.WithOptions(options))
}

func authorizeVenue(ctx context.Context, op resource.Operation, row *models.DemoVenue) error {
	if op != resource.List && op != resource.Create {
		return resource.ErrForbidden
	}
	return demoCatalogPermission(ctx, op, row)
}

func venueOwners(ctx context.Context, q *model.Builder[models.DemoSeller]) *model.Builder[models.DemoSeller] {
	if !flint.Can(ctx, flint.ResourcePermission(sellersResource, resource.List)) {
		return q.WhereRaw("1 = 0")
	}
	return availableDemoSellers(ctx, q)
}

var venueNumber = regexp.MustCompile(`^\+?[0-9]{7,15}$`)

func validateVenueStep(_ context.Context, step string, v models.DemoVenue) (validation.Errors, error) {
	var invalid validation.Errors
	if step == venueDetails {
		for key, value := range map[string]string{demoCatalogNameKey: v.Name, shippingAddressKey: v.Address} {
			if utf8.RuneCountInString(value) > 255 {
				invalid.Add(key, "Enter at most 255 characters.")
			}
		}
	}
	if step == venueContacts {
		phone := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(v.Phone)
		if v.Phone != "" && (len(v.Phone) > 64 || !venueNumber.MatchString(phone)) {
			invalid.Add(venuePhone, "Enter a phone number with 7 to 15 digits.")
		}
		if v.Website != "" {
			u, err := url.Parse(v.Website)
			if err != nil || len(v.Website) > 255 || u.Hostname() == "" || u.User != nil || !webScheme(u.Scheme) {
				invalid.Add(venueWebsite, "Enter a website starting with https:// or http://.")
			}
		}
	}
	return invalid, nil
}
