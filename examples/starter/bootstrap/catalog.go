package bootstrap

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/crud"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/history"
	"github.com/assurrussa/flint/operations"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
	"github.com/assurrussa/flint/telemetry"
)

const (
	demoCatalogNameKey = "name"
	productsResource   = "demo-products"
	sellersResource    = "demo-sellers"
	demoPriceKey       = "price"
	demoPriceRU        = "Цена"
	demoSellerKey      = "seller"
	demoProductKey     = "product"
	demoSellerRU       = "Продавец"
	demoProductRU      = "Товар"
	demoProductsRU     = "Товары"
	demoStoresRU       = "Магазины"
	demoStoreIcon      = "store"
	demoImageJPEG      = "image/jpeg"
	demoImagePNG       = "image/png"
	demoImageWebP      = "image/webp"
)

func starterOperations(env *config.Env, editable bool) (bool, error) {
	available := editable && env.String("QUEUE_CONNECTION", "") == databaseDriver
	switch env.String("FLINT_BACKGROUND_OPERATIONS", automaticMode) {
	case automaticMode:
		return available, nil
	case "false":
		return false, nil
	case "true":
		if !available {
			return false, errors.New("FLINT_BACKGROUND_OPERATIONS requires the editable demo catalogue and QUEUE_CONNECTION=database")
		}
		return true, nil
	default:
		return false, errors.New("FLINT_BACKGROUND_OPERATIONS must be auto, true or false")
	}
}

func independentDemoCatalog(
	env *config.Env, panel *flint.Config, modules []flint.Module, video DemoVideo, surfaces demoResourceAvailability,
	imports telemetry.ImportObserver,
) ([]flint.Module, bool) {
	if !surfaces.catalog && !surfaces.messages {
		return modules, false
	}
	editable := surfaces.editableProducts
	photoUploads := editable && env.Bool("FLINT_DEMO_PRODUCT_UPLOADS", true)
	if photoUploads {
		panel.UploadProfiles = demoUploadProfiles()
		image := panel.UploadProfiles["image"]
		image.Processing = video.PhotoProcessing
		image.SavedRenditions = video.SavedRenditions
		panel.UploadProfiles["image"] = image
	}
	hasVideo := video.Profile.Resumable != nil
	if hasVideo {
		if panel.UploadProfiles == nil {
			panel.UploadProfiles = make(map[string]resource.Upload)
		}
		panel.UploadProfiles[demoVideoProfile] = video.Profile
	}
	if video.Transport.ID != "" {
		modules = append(modules, video.Transport)
	}
	if surfaces.catalog {
		nameMode := ""
		if env.String("APP_ENV", "") == localEnvironment {
			nameMode = env.String("FLINT_TEST_NAME_TRANSLATION", "")
		}
		modules = append(modules, flint.Module{
			ID: "starter.catalog", Resources: demoCatalog(editable, photoUploads, editable && hasVideo,
				panel.Journal != nil, env.Bool("FLINT_DEMO_LAZY_ORDERS", false), imports, nameMode),
		})
	}
	if editable && env.Bool(venuesFlag, true) {
		venues := demoVenues(env.Bool(venueDraftsFlag, false))
		modules = append(modules, flint.Module{ID: "starter.venues", Resources: []flint.Registration{venues}})
	}
	if surfaces.messages {
		_, inline := video.Profile.Resumable.(resource.RichTextVideoUpload)
		attachments := demoAttachmentAccess{
			inlineVideo: inline, processing: video.AttachmentProcessing, renditions: video.SavedRenditions,
		}
		modules = append(modules, attachments.module(hasVideo))
	}
	return modules, photoUploads
}

func demoCatalog(editable, photoUploads, video, audited, lazyOrders bool,
	imports telemetry.ImportObserver, nameMode string,
) []flint.Registration {
	resources := []flint.Registration{
		demoProducts(editable, photoUploads, video, audited, imports, nameMode), demoSellers(editable, video),
		demoStores(editable), demoOrders(editable, lazyOrders),
	}
	if editable {
		resources = append(resources, demoCollections())
	}
	return resources
}

func demoCatalogName(label, russian string, editable bool) flint.Field {
	field := fields.Text(demoCatalogNameKey, label, fields.Sortable(), fields.Searchable(),
		fields.Labels(map[string]string{"ru": russian}))
	if editable {
		field.Create, field.Update, field.Required = true, true, true
	}
	return field
}

// The database also reserves the names of trashed records for restoration.
func demoCatalogWriters[T any](res *flint.Resource[T], noun string) {
	writeError := func(err error, skuField string) error {
		if db.IsUniqueViolation(err) {
			if noun == demoSellerKey && catalogConflict(err, "demo_sellers_slug_unique", "demo_sellers.slug") {
				return &resource.ValidationError{Fields: map[string]string{"slug": "A seller with this slug already exists."}}
			}
			if noun == demoProductKey && catalogConflict(err,
				"demo_products_seller_sku_unique", "demo_products.seller_id, demo_products.sku") {
				return &resource.ValidationError{Fields: map[string]string{
					skuField: "A product with this SKU already exists for this seller.",
				}}
			}
			return &resource.ValidationError{Fields: map[string]string{
				demoCatalogNameKey: "A " + noun + " with this name already exists.",
			}}
		}
		return err
	}
	res.Create = func(ctx context.Context, row *T) error {
		return writeError(model.Create(ctx, row), "sku")
	}
	res.Update = func(ctx context.Context, row *T, changes db.Values) error {
		return writeError(model.Update(ctx, row, changes), demoSellerKey)
	}
}

// SQLite names the columns, PostgreSQL names the constraint and MySQL
// ends its duplicate entry diagnostic with the (possibly qualified) key.
func catalogConflict(err error, index, columns string) bool {
	query, ok := errors.AsType[*db.QueryError](err)
	if !ok {
		return false
	}
	message := query.Err.Error()
	switch query.Code {
	case "1062":
		// MySQL includes the duplicate value itself. Only trust the key suffix.
		return strings.HasSuffix(message, "."+index+"'") || strings.HasSuffix(message, "'"+index+"'")
	case "23505":
		return strings.Contains(message, `"`+index+`"`)
	default:
		return strings.Contains(message, "UNIQUE constraint failed: "+columns)
	}
}

func validateDemoSeller(ctx context.Context, seller models.DemoSeller) (validation.Errors, error) {
	var invalid validation.Errors
	if utf8.RuneCountInString(seller.Name) > 255 {
		invalid.Add(demoCatalogNameKey, "Enter a seller name of at most 255 characters.")
	}
	if seller.Slug != nil && len(*seller.Slug) > 255 {
		invalid.Add("slug", "Enter a slug of at most 255 characters.")
	}
	// A duplicate name can also produce a duplicate suggested slug. Identify
	// the original input consistently regardless of which unique index fires first.
	if seller.ID == 0 && seller.Slug != nil {
		exists, err := model.Query[models.DemoSeller]().WhereEq(demoCatalogNameKey, seller.Name).Exists(ctx)
		if err != nil {
			return invalid, err
		}
		if exists {
			invalid.Add(demoCatalogNameKey, "A seller with this name already exists.")
		}
	}
	return invalid, nil
}

func demoSellers(editable, video bool) flint.Registration {
	definition := flint.Resource[models.DemoSeller]{
		Key: sellersResource, Title: "Demo sellers", Titles: map[string]string{"ru": "Продавцы"},
		Navigation:   resource.Navigation{Icon: demoStoreIcon},
		Presentation: resource.Presentation{TitleField: demoCatalogNameKey, Create: resource.Modal, Edit: resource.Drawer},
		Fields: []flint.Field{
			fields.Integer("id", "ID", fields.Sortable()),
			demoCatalogName("Seller", demoSellerRU, editable),
			fields.Text("products.name", "Products", fields.Searchable(), fields.Labels(map[string]string{"ru": demoProductsRU})),
		},
	}
	if editable {
		definition.Fields = append(definition.Fields, fields.Slug("slug", "Slug", fields.Editable(),
			fields.SlugFrom(demoCatalogNameKey, "id"), fields.SlugPrefix("/sellers/"),
			fields.Labels(map[string]string{"ru": "Адрес"})))
	}
	if editable && video {
		definition.Fields = append(definition.Fields, fields.FileFromProfile("clip", "Seller clip", demoVideoProfile,
			fields.Column("clip_key"), fields.Labels(map[string]string{"ru": "Видео продавца"}),
			fields.ConfigureUpload(func(upload *resource.Upload) {
				upload.MaxBytes = 2 << 20
				upload.Directory += "/seller-clips"
			})))
	}
	definition.Scope = demoCatalogScope[models.DemoSeller]
	definition.Authorize = demoCatalogRead[models.DemoSeller]
	products := flint.Related[models.DemoSeller, models.DemoProduct]("products", productsResource).
		Title("Products").Titles(map[string]string{"ru": demoProductsRU}).Columns("name", "detail.sku")
	orders := flint.Related[models.DemoSeller, models.DemoOrder]("orders", demoOrdersKey).
		Title("Orders").Titles(map[string]string{"ru": "Заказы"}).Columns("id", orderStatusKey, fulfillmentKey, orderTotalKey)
	if editable {
		products = products.AllowCreate().AllowEdit()
		orders = orders.AllowCreate().AllowEdit()
		demoCatalogWriters(&definition, demoSellerKey)
		definition.ValidateCreate, definition.ValidateUpdate = validateDemoSeller, validateDemoSeller
		definition.Concurrency.RevisionColumn = starterRevisionColumn
		definition.Authorize = func(ctx context.Context, operation resource.Operation, _ *models.DemoSeller) error {
			if _, ok := flint.PrincipalFrom(ctx); ok &&
				(operation == resource.List || operation == resource.Create || operation == resource.Update) {
				return nil
			}
			return resource.ErrForbidden
		}
	}
	definition.RelationManagers = []flint.RelationManager[models.DemoSeller]{products, orders}
	return flint.Model(definition)
}

func validateDemoMedia(photoUploads, messages bool, video DemoVideo, disks config.Filesystems) error {
	if video.Profile.Resumable != nil && (video.Transport.ID == "" || video.Profile.Mode != resource.TUS) {
		return errors.New("demo video requires a host-owned TUS transport")
	}
	if messages {
		if disk, ok := disks.Disks[seeders.DemoMessageMediaDisk].(config.LocalDisk); !ok || disk.Public {
			return errors.New("demo message media requires the private local disk")
		}
	}
	if !photoUploads && video.Profile.Resumable == nil {
		return nil
	}
	switch disk := disks.Disks[disks.Default].(type) {
	case config.LocalDisk:
		if !disk.Public {
			return nil
		}
	case config.S3Disk, config.CloudDisk:
		// Bucket access is controlled by the application operator.
		return nil
	}
	return errors.New("demo uploads require a private local disk or a private S3 bucket")
}

func demoUploadProfiles() map[string]resource.Upload {
	return map[string]resource.Upload{
		"image": {
			Preview: resource.Image, MaxBytes: 2 << 20,
			MediaTypes: []string{demoImageJPEG, demoImagePNG, demoImageWebP},
		},
	}
}

func demoProducts(editable, photoUploads, video, audited bool,
	imports telemetry.ImportObserver, nameMode string,
) flint.Registration {
	price := fields.Integer(demoPriceKey, "Price", fields.Sortable(), fields.Currency(demoCurrency),
		fields.Labels(map[string]string{"ru": demoPriceRU}))
	price.Create, price.Update = editable, editable
	definition := flint.Resource[models.DemoProduct]{
		Key: productsResource, Title: "Demo products", Titles: map[string]string{"ru": demoProductsRU},
		Navigation: resource.Navigation{Icon: "package"},
		Presentation: resource.Presentation{
			View: resource.Drawer, Create: resource.Modal, Edit: resource.FullPage, TitleField: demoCatalogNameKey,
		},
		Fields: []flint.Field{
			fields.Integer("id", "ID", fields.Sortable()),
			demoCatalogName("Product", "Название", editable),
			price,
			fields.Text("seller.name", "Seller", fields.Searchable(), fields.Filterable(),
				fields.Labels(map[string]string{"ru": demoSellerRU})),
			fields.Text("detail.sku", "SKU", fields.Searchable()),
			fields.Text("stores.name", "Stores", fields.Searchable(), fields.Filterable(),
				fields.Labels(map[string]string{"ru": demoStoresRU})),
			fields.Text("related_products.name", "Related products", fields.Labels(map[string]string{"ru": "Связанные товары"})),
		},
	}
	definition.RelationManagers = productManagers(editable)
	definition.Scope = crud.ModelScope((models.DemoProduct{}).Active)
	definition.Authorize = demoCatalogRead[models.DemoProduct]
	if editable {
		definition.Concurrency.RevisionColumn = starterRevisionColumn
		definition.SoftDelete = true
		definition.Translations = flint.Translations(func(key, _ string) string { return key + "_english" }, "ru", "en")
		translation := fields.FallbackLocale("ru")
		switch nameMode {
		case "missing":
			translation = fields.ShowMissing()
		case "required":
			translation = fields.RequiredLocales("ru", "en")
		}
		for i := range definition.Fields {
			if definition.Fields[i].Key == demoCatalogNameKey {
				translation(&definition.Fields[i])
				fields.MaxLength(255, fields.SoftLimit)(&definition.Fields[i])
			}
		}
		demoCatalogWriters(&definition, demoProductKey)
		definition.Scope = demoCatalogScope[models.DemoProduct] // Resource trash applies its own active/deleted filter.
		protectCollectionProducts(&definition)
		definition.ValidateCreate, definition.ValidateUpdate = validateDemoPrice, validateDemoPrice
		definition.Relations = []flint.Relation[models.DemoProduct]{
			flint.BelongsTo[models.DemoProduct](demoSellerKey, "Seller account", demoSellerKey,
				availableDemoSellers, func(seller models.DemoSeller) string { return seller.Name },
				fields.Editable(), fields.Required(), fields.SearchChoicesBy("name"),
				fields.HideOnIndex(), fields.HideOnDetail(),
				fields.Labels(map[string]string{"ru": demoSellerRU})),
		}
		definition.Authorize = demoCatalogPermission[models.DemoProduct]
		definition.Import = operations.Import[models.DemoProduct]().
			Fields(demoCatalogNameKey, "sku", demoPriceKey, demoSellerKey).
			MatchField("sku", "detail.sku").
			ResolveBy(demoSellerKey, sellersResource, demoCatalogNameKey).
			MatchBy(demoSellerKey, "sku").
			Unique(demoCatalogNameKey).
			MaxLength(255, demoCatalogNameKey, "sku").
			AllowUpdate().AllowQueue().Observe(imports)
		// The demo spreadsheet does not contain a translated name.
		if nameMode != "required" {
			definition.Import.AllowCreate()
		}
		if audited {
			definition.Import.CreateMatchField("sku", "sku").AllowApply()
		}
		definition.History = history.For[models.DemoProduct]().
			Fields(demoCatalogNameKey, demoPriceKey).TransactionalWriters().TrackActions().
			AuthorizeView(viewHistory[models.DemoProduct]).
			AllowRestore().AuthorizeRestore(restoreHistory[models.DemoProduct])
	}
	definition.Presentation.Grid = &resource.GridPresentation{
		EmptyState: &resource.GridEmptyState{
			Text:         "No products to show yet",
			Translations: map[string]string{"ru": "Пока нет доступных товаров"},
		},
		Views: []resource.GridView{{
			ID: "by-name", Name: "By product name", Names: map[string]string{"ru": "По названию товара"},
			Sort: demoCatalogNameKey,
			Layout: &resource.GridLayout{Density: "compact", StickyHeader: true, Columns: []resource.GridColumn{
				{Key: demoCatalogNameKey, Pin: "left", Width: 240}, {Key: "detail.sku", Width: 136},
			}},
		}},
	}
	productFields := []string{demoCatalogNameKey, demoPriceKey}
	if photoUploads {
		definition.Fields = append(definition.Fields,
			fields.FileFromProfile("photo", "Product photo", "image", fields.Column("photo_key"),
				fields.Labels(map[string]string{"ru": "Фотография"})),
		)
		definition.UploadDirectory = "demo-product-photos"
		definition.Presentation.PreviewField = "photo"
		productFields = append(productFields, "photo")
	}
	if video {
		definition.Fields = append(definition.Fields,
			fields.FileFromProfile("video", "Product video", demoVideoProfile, fields.Column("video_key"),
				fields.Labels(map[string]string{"ru": "Видео"})),
		)
		productFields = append(productFields, "video")
	}
	if editable {
		definition.Presentation.Inline = []string{demoCatalogNameKey}
		definition.Presentation.Duplicate = []string{demoCatalogNameKey, demoPriceKey, demoSellerKey}
		definition.Presentation.ViewLayout = &resource.FormLayout{Size: "md", Columns: 2}
		definition.Presentation.CreateLayout = &resource.FormLayout{Size: "lg"}
		definition.Presentation.Tabs = []resource.FormTab{
			{
				Key: demoProductKey, Title: "Product", Titles: map[string]string{"ru": demoProductRU},
				Fields: append(productFields, "name_en"),
			},
			{Key: "relations", Title: "Relations", Titles: map[string]string{"ru": "Связи"}, Fields: []string{demoSellerKey}},
		}
		definition.Presentation.EditLayout = productEditLayout(productFields[2:], definition.Presentation.Tabs[1])
	}
	return flint.Model(definition)
}

func productEditLayout(media []string, relations resource.FormTab) *resource.FormLayout {
	product := resource.FormTab{
		Key: demoProductKey, Title: "Product", Titles: map[string]string{"ru": demoProductRU},
		Sections: []resource.FormSection{
			{
				Key: demoCatalogNameKey, Title: "Product name", Titles: map[string]string{"ru": "Название товара"},
				Fields: []string{demoCatalogNameKey, "name_en"}, SaveIndependently: true,
			},
			{
				Key: demoPriceKey, Title: "Price", Titles: map[string]string{"ru": demoPriceRU},
				Fields: []string{demoPriceKey}, SaveIndependently: true,
			},
		},
	}
	if len(media) != 0 {
		product.Sections = append(product.Sections, resource.FormSection{
			Title: "Media", Titles: map[string]string{"ru": "Медиа"}, Fields: media, Collapsible: true,
		})
	}
	return &resource.FormLayout{Tabs: []resource.FormTab{product, relations}}
}

func productManagers(editable bool) []flint.RelationManager[models.DemoProduct] {
	stores := flint.Related[models.DemoProduct, models.DemoStore]("stores", "demo-stores").
		Title("Stores").Titles(map[string]string{"ru": demoStoresRU}).Columns("name")
	related := flint.Related[models.DemoProduct, models.DemoProduct]("related_products", productsResource).
		Title("Related products").Titles(map[string]string{"ru": "Связанные товары"}).Columns("name", "detail.sku")
	if editable {
		stores = stores.AllowAttach(canLinkStore).AllowDetach(canLinkStore)
		related = related.AllowAttach(canLinkProduct).AllowDetach(canLinkProduct)
	}
	return []flint.RelationManager[models.DemoProduct]{stores, related}
}

func canLinkStore(_ context.Context, product models.DemoProduct, store models.DemoStore) error {
	if product.DeletedAt != nil || store.DeletedAt != nil {
		return resource.ErrForbidden
	}
	return nil
}

func canLinkProduct(_ context.Context, product, other models.DemoProduct) error {
	if product.ID == other.ID || product.DeletedAt != nil || other.DeletedAt != nil {
		return resource.ErrForbidden
	}
	return nil
}

func demoCatalogPermission[T any](ctx context.Context, operation resource.Operation, _ *T) error {
	if _, ok := flint.PrincipalFrom(ctx); !ok {
		return resource.ErrForbidden
	}
	switch operation {
	case resource.List, resource.Export, resource.Import, resource.Create, resource.Update, resource.Delete, resource.Restore:
		return nil // The resource's built-in Access policy checks each permission.
	default:
		return resource.ErrForbidden
	}
}

// Orders and collections both expose seller and product names.
func checkCatalogChoices(ctx context.Context) error {
	for _, key := range []string{productsResource, sellersResource} {
		if err := flint.From(ctx).Access().Check(ctx, flint.ResourcePermission(key, resource.List)); err != nil {
			return err
		}
	}
	return nil
}

func demoCatalogRead[T any](ctx context.Context, operation resource.Operation, _ *T) error {
	if _, ok := flint.PrincipalFrom(ctx); ok && operation == resource.List {
		return nil
	}
	return resource.ErrForbidden
}

func availableDemoSellers(_ context.Context, query *model.Builder[models.DemoSeller]) *model.Builder[models.DemoSeller] {
	return query.WhereGt("id", 0)
}

func demoCatalogScope[T any](_ context.Context, query *model.Builder[T]) *model.Builder[T] {
	return query
}
