package laravelmodel_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/model"

	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

func developerOptions[T any]() laravelmodel.Options[T] {
	return laravelmodel.Options[T]{
		Authorize: func(context.Context, resource.Operation, *T) error { panic("unexpected policy") },
		Scope:     func(context.Context, *model.Builder[T]) *model.Builder[T] { panic("unexpected query") },
	}
}

func developerModel[T any](t *testing.T, def resource.Definition[T], opts laravelmodel.Options[T]) laravelmodel.Compiled {
	t.Helper()
	c, err := laravelmodel.Compile(def, opts)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func checkDeveloperExcludes(t *testing.T, d laravelmodel.DeveloperResource, terms ...string) {
	t.Helper()
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, term := range terms {
		if strings.Contains(string(b), term) {
			t.Errorf("metadata disclosed %q in %s", term, b)
		}
	}
}

func developerProducts(t *testing.T) map[string]laravelmodel.Compiled {
	t.Helper()
	opts := developerOptions[relatedProduct]()
	opts.Relations = []laravelmodel.Relation[relatedProduct]{
		laravelmodel.BelongsTo[relatedProduct]("seller", "Seller", "category", developerOptions[relatedCategory]().Scope,
			func(relatedCategory) string { panic("unexpected choice") },
			fields.Editable(), fields.SearchChoicesBy("name"), fields.HideOnIndex(), fields.HideOnDetail()),
	}
	product := developerModel(t, resource.Definition[relatedProduct]{
		Key: "products", Title: "Products", Concurrency: resource.Concurrency{LastWriteWins: true},
		Fields: []resource.Field{
			fields.Integer("id", "ID", fields.Component("name-widget")),
			fields.Text("category.name", "Dealer name", fields.Searchable(), fields.Filterable()),
		},
		Presentation: resource.Presentation{
			TitleField: "category.name",
			ViewLayout: &resource.FormLayout{Tabs: []resource.FormTab{
				{Key: "dealer", Title: "Dealer", Fields: []string{"category.name"}},
			}},
		},
	}, opts)
	sellers := developerModel(t, resource.Definition[relatedCategory]{
		Key: "partners", Title: "Partners", Fields: []resource.Field{fields.Text("name", "Name")},
	}, developerOptions[relatedCategory]())
	return map[string]laravelmodel.Compiled{"products": product, "partners": sellers}
}

func TestDeveloperRelations(t *testing.T) {
	t.Parallel()
	all := developerProducts(t)
	plan := laravelmodel.CompileDeveloper(all["products"], all)
	allow := func(key string) bool { return key == "products" }
	d := plan.Describe(allow, false)
	checkDeveloperExcludes(t, d, "partners", "category.name", "category_id", "Dealer", "name-widget", `"search"`)
	if len(d.Fields) != 2 || d.Fields[1].Key != "seller" || !d.Fields[1].Relation || !d.Fields[1].ChoiceSearch {
		t.Fatalf("selector not preserved: %+v", d)
	}
	if plan.Describe(func(string) bool { return false }, true).Key != "" {
		t.Fatal("denied source appeared in metadata")
	}
	d = plan.Describe(func(string) bool { return true }, true)
	if len(d.Fields) != 3 || d.Fields[1].Target != "partners" || !d.Fields[1].Filterable || !d.Fields[1].Searchable ||
		d.Fields[2].Target != "partners" || d.Presentation.TitleField != "category.name" || len(d.Filters) != 2 ||
		!slices.Equal(d.FieldComponents(), []string{"name-widget"}) {
		t.Fatalf("allowed relations: %+v", d)
	}
	d.Fields[0].Component = "changed"
	d.Filters[0].Key = "changed"
	d.Presentation.ViewLayout.Tabs[0].Fields[0] = "changed"
	checkDeveloperExcludes(t, plan.Describe(func(string) bool { return true }, true), "changed")
}

func TestDeveloperProjectionRequiresUniqueReadableTarget(t *testing.T) {
	t.Parallel()
	all := developerProducts(t)
	all["ambiguous"] = all["partners"]
	allow := func(key string) bool { return key != "ambiguous" }
	d := laravelmodel.CompileDeveloper(all["products"], all).Describe(allow, true)
	checkDeveloperExcludes(t, d, "partners", "category.name", "Dealer")
	delete(all, "ambiguous")
	private := fields.Text("name", "Name")
	private.Read = false
	all["partners"] = developerModel(t, resource.Definition[relatedCategory]{
		Key: "partners", Title: "Partners", Fields: []resource.Field{fields.Integer("id", "ID"), private},
	}, developerOptions[relatedCategory]())
	d = laravelmodel.CompileDeveloper(all["products"], all).Describe(allow, true)
	checkDeveloperExcludes(t, d, "category.name", "Dealer")
}

func TestDeveloperCollection(t *testing.T) {
	t.Parallel()
	all := articleResources(t, new(editorialAccess), laravelmodel.Related[article, comment]("comments", "comments"))
	if err := laravelmodel.BindManagers(all); err != nil {
		t.Fatal(err)
	}
	plan := laravelmodel.CompileDeveloper(all["articles"], all)
	d := plan.Describe(func(key string) bool { return key == "articles" }, true)
	checkDeveloperExcludes(t, d, "comments", "Comments")
	allow := func(string) bool { return true }
	d = plan.Describe(allow, true)
	if len(d.Relations) != 1 || d.Relations[0].Kind != "has_many" || d.Fields[1].Target != "comments" {
		t.Fatalf("unexpected collection metadata: %+v", d)
	}
	d.Relations[0].Key = "changed"
	checkDeveloperExcludes(t, plan.Describe(allow, true), "changed")
}

func TestDeveloperFormStructure(t *testing.T) {
	t.Parallel()
	private := fields.Integer("private", "Confidential", fields.Editable(), fields.Column("quantity"))
	private.Read = false
	trigger := &resource.When{Field: "name", Equals: "secret-condition"}
	def := resource.Definition[quoteForm]{
		Key: "orders", Title: "Orders", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Column("vendor"), fields.Initial("secret-initial")),
			private,
			fields.Integer("price", "Price", fields.Column("unit_price"), fields.Sortable(), fields.Currency("RUB"), fields.Editable()),
			fields.File("image", "Image", resource.Upload{
				Preview: resource.Image, MaxBytes: 1024, MediaTypes: []string{"image/jpeg"}, Disk: "secret-disk", Directory: "secret-path",
			}, fields.Column("method")),
		},
		Presentation: resource.Presentation{
			View: resource.Drawer, Create: resource.Modal,
			Tabs: []resource.FormTab{
				{Key: "main", Title: "Main", Fields: []string{"name", "price"}},
				{Key: "private", Title: "Confidential", Fields: []string{"private"}},
			},
			CreateLayout: &resource.FormLayout{Size: "lg"},
			EditLayout: &resource.FormLayout{Columns: 2, Tabs: []resource.FormTab{{
				Key: "edit", Title: "Editor", Fields: []string{"price"},
				Sections: []resource.FormSection{
					{Title: "Media", Fields: []string{"image"}, Collapsible: true},
					{Title: "Confidential", Fields: []string{"private"}},
				},
			}}},
			Rules: map[string]resource.FieldRules{
				"price": {VisibleWhen: trigger, EditableWhen: trigger, RequiredWhen: trigger},
			},
		},
	}
	opts := developerOptions[quoteForm]()
	order := developerModel(t, def, opts)
	plan := laravelmodel.CompileDeveloper(order, nil)
	allow := func(string) bool { return true }
	d := plan.Describe(allow, true)
	checkDeveloperExcludes(t, d, "secret-", "private", "Confidential", "unit_price", "method", "vendor", "jpeg")
	if len(d.Fields) != 3 || !d.Fields[2].Upload || d.Fields[2].Preview != resource.Image {
		t.Fatalf("unexpected fields: %+v", d.Fields)
	}
	price := d.Fields[1]
	if !d.Versioned || price.Currency != "RUB" || !price.MinorUnits || !price.Sortable || !price.ConditionalVisibility ||
		!price.ConditionalEdit || !price.ConditionalRequired || price.Required {
		t.Fatalf("incorrect declaration: %+v", price)
	}
	checkDeveloperLayout(t, d.Presentation)
	d.Presentation.EditLayout.Tabs[1].Sections[0].Fields[0] = "changed"
	checkDeveloperExcludes(t, plan.Describe(allow, true), "changed")
}

func TestDeveloperRepeater(t *testing.T) {
	t.Parallel()
	opts := developerOptions[quoteParent]()
	item := laravelmodel.BelongsTo[nestedQuote]("item", "Item", "item", developerOptions[quoteItem]().Scope,
		func(quoteItem) string { panic("unexpected label") }, fields.Editable(), fields.Required(), fields.SearchChoicesBy("name"))
	total := laravelmodel.Computed("total", []string{"item"},
		func(context.Context, laravelmodel.Draft[nestedQuote]) (int64, error) { panic("unexpected calculation") })
	group := laravelmodel.Repeater[quoteParent, nestedQuote]("quotes", "Quotes").
		Fields(fields.Integer("total", "Total")).Relations(item).Reactive(total).MinItems(1).MaxItems(3).
		Authorize(func(context.Context, resource.Operation, quoteParent, *nestedQuote) error {
			panic("unexpected row policy")
		})
	opts.Repeaters = []laravelmodel.Group[quoteParent]{group}
	model := developerModel(t, resource.Definition[quoteParent]{
		Key: "orders", Title: "Orders", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{fields.Text("name", "Name", fields.Editable())},
	}, opts)
	plan := laravelmodel.CompileDeveloper(model, nil)
	allow := func(string) bool { return true }
	d := plan.Describe(allow, true)
	g := d.Repeaters[0]
	if g.Min != 1 || g.Max != 3 || len(g.Fields) != 2 || !g.Fields[0].Relation || !g.Fields[1].Computed ||
		g.Fields[1].Update || !slices.Equal(d.Presentation.EditLayout.Tabs[0].Fields, []string{"name", "quotes"}) {
		t.Fatalf("unexpected row: %+v", g)
	}
	g.Fields[0].Key = "changed"
	checkDeveloperExcludes(t, plan.Describe(allow, true), "changed", "item_id", "quote_parent_id")
}

func TestDeveloperRepeaterExcludesInitials(t *testing.T) {
	t.Parallel()
	p := new(basketPolicy)
	def, opts := p.definition()
	opts.Repeaters = []laravelmodel.Group[basket]{p.lines().Fields(
		fields.Integer("quantity", "Quantity", fields.Editable(), fields.Initial(int64(123456))),
	)}
	plan := laravelmodel.CompileDeveloper(developerModel(t, def, opts), nil)
	d := plan.Describe(func(string) bool { return true }, true)
	if !d.Repeaters[0].Reorderable {
		t.Fatal("missing reorder capability")
	}
	checkDeveloperExcludes(t, d, "position", "123456", "basket_id")
}

func checkDeveloperLayout(t *testing.T, p laravelmodel.DeveloperPresentation) {
	t.Helper()
	if p.View != resource.Drawer || p.Create != resource.Modal || p.Edit != resource.FullPage ||
		p.CreateLayout.Size != "lg" || len(p.CreateLayout.Tabs) != 2 || p.CreateLayout.Tabs[1].Key != "main" ||
		!slices.Equal(p.CreateLayout.Tabs[1].Fields, []string{"name", "price"}) {
		t.Fatalf("common tabs and defaults: %+v", p)
	}
	tabs := p.EditLayout.Tabs
	if len(tabs) != 2 || tabs[0].Title != "General" || !slices.Equal(tabs[0].Fields, []string{"name"}) ||
		tabs[1].Key != "edit" || len(tabs[1].Sections) != 1 || tabs[1].Sections[0].Columns != 2 ||
		!tabs[1].Sections[0].Collapsible || !slices.Equal(tabs[1].Sections[0].Fields, []string{"image"}) {
		t.Fatalf("operation layout: %+v", p)
	}
}

func TestDeveloperReactiveMetadata(t *testing.T) {
	t.Parallel()
	def, opts := quoteDefinition()
	model := developerModel(t, def, opts)
	d := laravelmodel.CompileDeveloper(model, nil).Describe(func(string) bool { return true }, true)
	if !d.Fields[1].DynamicChoices || !d.Fields[3].Computed || !d.Fields[6].DynamicChoices || !d.Fields[6].Relation {
		t.Fatalf("missing reactive controls: %+v", d.Fields)
	}
	checkDeveloperExcludes(t, d, "Same region", "Hidden", "item_id")
}

func TestDeveloperFilters(t *testing.T) {
	t.Parallel()
	opts := developerOptions[relatedCategory]()
	opts.Filters = []crud.Option[relatedCategory]{crud.WithFilters(
		crud.Exact[relatedCategory]("name"),
		crud.Search(func(*model.Builder[relatedCategory], string) *model.Builder[relatedCategory] {
			panic("unexpected search predicate")
		}),
	)}
	source := developerModel(t, resource.Definition[relatedCategory]{
		Key: "categories", Title: "Categories", Fields: []resource.Field{fields.Text("name", "Name")},
	}, opts)
	d := laravelmodel.CompileDeveloper(source, nil).Describe(func(string) bool { return true }, false)
	if !d.Fields[0].Filterable || d.Fields[0].Searchable || len(d.Filters) != 2 || d.Filters[1].Kind != resource.Search {
		t.Fatalf("expected exact field filter and standalone search: %+v", d)
	}
}

func TestDeveloperHiddenToggleAlias(t *testing.T) {
	t.Parallel()
	private := fields.Text("size", "Size")
	private.Read = false
	source, err := initialProductForm(
		fields.Boolean("active", "Active", fields.ToggleFilter("size", "Only active", nil)), private,
	)
	if err != nil {
		t.Fatal(err)
	}
	d := laravelmodel.CompileDeveloper(source, nil).Describe(func(string) bool { return true }, false)
	if len(d.Fields) != 1 || d.Fields[0].Filterable || len(d.Filters) != 0 {
		t.Fatalf("hidden filter advertised: %+v", d)
	}
	checkDeveloperExcludes(t, d, "Only active", "size")
	if tabs := d.Presentation.EditLayout.Tabs; len(tabs) != 1 || tabs[0].Title != "General" || len(tabs[0].Fields) != 0 {
		t.Fatalf("unexpected empty editor layout: %+v", tabs)
	}
}

func TestDeveloperHiddenSearchAlias(t *testing.T) {
	t.Parallel()
	private := fields.Text("search", "Private", fields.Column("size"))
	private.Read = false
	source, err := initialProductForm(fields.Text("name", "Name", fields.Searchable(), fields.Filterable()), private)
	if err != nil {
		t.Fatal(err)
	}
	d := laravelmodel.CompileDeveloper(source, nil).Describe(func(string) bool { return true }, false)
	if len(d.Fields) != 1 || d.Fields[0].Searchable || !d.Fields[0].Filterable ||
		len(d.Filters) != 1 || d.Filters[0].Key != "name" {
		t.Fatalf("expected only the public name filter: %+v", d)
	}
	checkDeveloperExcludes(t, d, "Private", `"search"`)
}

func TestDeveloperSavedFileLayout(t *testing.T) {
	t.Parallel()
	upload := resource.Upload{
		Disk: "private", Directory: "secret", MaxBytes: 1024, Preview: resource.Image, MediaTypes: []string{"image/jpeg"},
	}
	plain := fields.File("original", "Original", upload, fields.Column("vendor"))
	upload.Processing = struct{ resource.FileProcessor }{} // No processor methods may be called.
	managed := fields.File("photo", "Photo", upload, fields.Column("method"))
	plain.Update, managed.Update = false, false
	def := resource.Definition[quoteForm]{
		Key: "images", Title: "Images", Concurrency: resource.Concurrency{RevisionColumn: "revision"},
		Fields: []resource.Field{plain, managed},
		Presentation: resource.Presentation{
			PreviewField: "photo",
			Tabs:         []resource.FormTab{{Key: "media", Title: "Media", Fields: []string{"original", "photo"}}},
		},
	}
	source := developerModel(t, def, developerOptions[quoteForm]())
	d := laravelmodel.CompileDeveloper(source, nil).Describe(func(string) bool { return true }, false)
	tabs := d.Presentation.EditLayout.Tabs
	if d.Presentation.PreviewField != "photo" || d.Fields[0].SavedFileStatus || !d.Fields[1].SavedFileStatus {
		t.Fatalf("unexpected file presentation: %+v", d)
	}
	if len(tabs) != 1 || tabs[0].Key != "media" || !slices.Equal(tabs[0].Fields, []string{"photo"}) ||
		d.Fields[1].Update || !slices.Equal(d.Presentation.CreateLayout.Tabs[0].Fields, []string{"original", "photo"}) {
		t.Fatalf("expected only the saved processing status in edit: %+v", d)
	}
	checkDeveloperExcludes(t, d, "private", "secret", "method", "jpeg")
}
