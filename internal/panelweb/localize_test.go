package panelweb_test

import (
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/lang"
	"go.laravel.com/laraveltest"

	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

func TestLocalizeDescriptorUsesNativeLaravelLangAndPreservesExplicitOverrides(t *testing.T) {
	translations := fstest.MapFS{
		"ru.json": &fstest.MapFile{
			Data: []byte(`{
				"flint.resources.orders.title": "Заказы (из JSON)",
				"flint.resources.orders.fields.status": "Статус заказа",
				"Fulfillment": "Способ получения",
				"flint.resources.orders.tabs.main": "Основное",
				"flint.resources.orders.sections.shipping": "Доставка",
				"Paid": "Оплачен"
			}`),
		},
	}

	client := laraveltest.New(t, laravel.Options{Translations: translations})
	ctx := lang.WithLocale(client.Context(), "ru")

	desc := resource.Descriptor{
		Key:   "orders",
		Title: "Orders",
		Fields: []resource.Field{
			{
				Key:   "status",
				Label: "Status",
				Badges: map[string]resource.Badge{
					"paid": {Label: "Paid", Tone: "success"},
				},
			},
			{
				Key:   "fulfillment",
				Label: "Fulfillment",
			},
			{
				Key:    "custom",
				Label:  "Custom",
				Labels: map[string]string{"ru": "Явный перевод"},
			},
		},
		Presentation: &resource.Presentation{
			Tabs: []resource.FormTab{{
				Key:   "main",
				Title: "Main",
				Sections: []resource.FormSection{{
					Key:   "shipping",
					Title: "Shipping",
				}},
			}},
		},
	}

	got := panelweb.LocalizeDescriptor(ctx, desc)
	if got.Titles["ru"] != "Заказы (из JSON)" {
		t.Fatalf("unexpected resource title translation: %#v", got.Titles)
	}
	if got.Fields[0].Labels["ru"] != "Статус заказа" {
		t.Fatalf("unexpected structured field translation: %#v", got.Fields[0].Labels)
	}
	if got.Fields[0].Badges["paid"].Labels["ru"] != "Оплачен" {
		t.Fatalf("unexpected badge translation: %#v", got.Fields[0].Badges["paid"].Labels)
	}
	if got.Fields[1].Labels["ru"] != "Способ получения" {
		t.Fatalf("unexpected fallback English key translation: %#v", got.Fields[1].Labels)
	}
	if got.Fields[2].Labels["ru"] != "Явный перевод" {
		t.Fatalf("explicit override was overwritten: %#v", got.Fields[2].Labels)
	}
	if got.Presentation.Tabs[0].Titles["ru"] != "Основное" {
		t.Fatalf("unexpected tab translation: %#v", got.Presentation.Tabs[0].Titles)
	}
	if got.Presentation.Tabs[0].Sections[0].Titles["ru"] != "Доставка" {
		t.Fatalf("unexpected section translation: %#v", got.Presentation.Tabs[0].Sections[0].Titles)
	}
}

func TestLocalizeSafeWithoutLaravelAppScope(t *testing.T) {
	if got := panelweb.TranslateText(t.Context(), "Orders", nil, "flint.resources.orders.title"); got != "Orders" {
		t.Fatalf("expected safe fallback without app scope, got %q", got)
	}
}

func TestLocalizeDescriptorPopulatesSupportedLocalesDuringEnglishRequest(t *testing.T) {
	translations := fstest.MapFS{
		"ru.json": &fstest.MapFile{
			Data: []byte(`{
				"flint.resources.demo-orders.title": "Заказы",
				"flint.resources.demo-orders.fields.status": "Статус"
			}`),
		},
	}

	client := laraveltest.New(t, laravel.Options{Translations: translations})
	ctx := panelweb.WithSupportedLocalesContext(lang.WithLocale(client.Context(), "en"), []string{"en", "ru"})

	desc := panelweb.LocalizeDescriptor(ctx, resource.Descriptor{
		Key:     "demo-orders",
		Title:   "Demo orders",
		Fields:  []resource.Field{{Key: "status", Label: "Status"}},
		Filters: []resource.Filter{{Key: "status", Label: "Status"}},
	})
	if desc.Titles["ru"] != "Заказы" {
		t.Fatalf("expected supported ru title on English request, got %#v", desc.Titles)
	}
	if desc.Fields[0].Labels["ru"] != "Статус" {
		t.Fatalf("expected supported ru field label on English request, got %#v", desc.Fields[0].Labels)
	}
	if desc.Filters[0].Labels["ru"] != "Статус" {
		t.Fatalf("expected supported ru filter label from field key, got %#v", desc.Filters[0].Labels)
	}
}
