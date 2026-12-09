package bootstrap

import (
	"context"
	"errors"

	"go.laravel.com/config"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
	"github.com/assurrussa/flint/examples/starter/models"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

const (
	demoImageJPEG = "image/jpeg"
	demoImagePNG  = "image/png"
	demoImageWebP = "image/webp"
)

func independentDemoCatalog(
	env *config.Env, panel *flint.Config, modules []flint.Module, video *ProductVideo, messages bool,
	currentPanel func() *flint.Panel,
) ([]flint.Module, bool) {
	catalog := panel.IndependentAuth && env.Bool("FLINT_DEMO_CATALOG", true)
	if !catalog && !messages {
		return modules, false
	}
	photoUploads := catalog && panel.Access != nil && env.Bool("FLINT_DEMO_PRODUCT_UPLOADS", false)
	if photoUploads {
		panel.UploadProfiles = demoUploadProfiles()
	}
	postVideo := video != nil && video.DemoMessages
	if video.enabled(photoUploads, messages) {
		if panel.UploadProfiles == nil {
			panel.UploadProfiles = make(map[string]resource.Upload)
		}
		panel.UploadProfiles["video"] = video.Profile
		modules = append(modules, video.Transport)
	}
	var registrations []flint.Registration
	if catalog {
		registrations = demoCatalog(photoUploads, video != nil && !postVideo)
	}
	if messages {
		attachments := demoAttachmentAccess{panel: currentPanel}
		registrations = append(registrations, demoMessageResource(postVideo), attachments.registration())
		modules = append(modules, attachments.links())
	}
	return append(modules, flint.CRUD(registrations...)), photoUploads
}

func demoCatalog(photoUploads, video bool) []flint.Registration {
	return []flint.Registration{
		demoProducts(photoUploads, video),
		flint.Model(flint.Resource[models.DemoSeller]{
			Key: "demo-sellers", Title: "Demo sellers",
			Fields: []flint.Field{
				fields.Text("name", "Seller", fields.Sortable(), fields.Searchable()),
				fields.Text("products.name", "Products", fields.Searchable()),
			},
		}, flint.ModelOptions[models.DemoSeller]{
			Scope:     demoCatalogScope[models.DemoSeller],
			Authorize: demoCatalogRead[models.DemoSeller],
		}),
	}
}

func validateDemoMedia(photoUploads, messages bool, video *ProductVideo, disks config.Filesystems) error {
	if video != nil && (!video.enabled(photoUploads, messages) || video.Transport.ID == "" ||
		video.Profile.Mode != resource.TUS || video.Profile.Resumable == nil) {
		return errors.New("demo video requires its independent Resource, Flint Access and a host-owned TUS transport")
	}
	if messages {
		if disk, ok := disks.Disks[seeders.DemoMessageMediaDisk].(config.LocalDisk); !ok || disk.Public {
			return errors.New("demo message media requires the private local disk")
		}
	}
	if !photoUploads && video == nil {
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

func demoProducts(photoUploads, video bool) flint.Registration {
	definition := flint.Resource[models.DemoProduct]{
		Key: "demo-products", Title: "Demo products",
		Fields: []flint.Field{
			fields.Text("name", "Product", fields.Sortable(), fields.Searchable()),
			fields.Text("seller.name", "Seller", fields.Searchable(), fields.Filterable()),
			fields.Text("detail.sku", "SKU", fields.Searchable()),
			fields.Text("stores.name", "Stores", fields.Searchable(), fields.Filterable()),
			fields.Text("related_products.name", "Related products"),
		},
	}
	options := flint.ModelOptions[models.DemoProduct]{
		Scope: demoCatalogScope[models.DemoProduct], Authorize: demoCatalogRead[models.DemoProduct],
	}
	if photoUploads {
		definition.Fields[0].Create, definition.Fields[0].Update, definition.Fields[0].Required = true, true, true
		definition.Fields = append(definition.Fields,
			fields.FileFromProfile("photo", "Product photo", "image", fields.Column("photo_key")),
		)
		if video {
			definition.Fields = append(definition.Fields,
				fields.FileFromProfile("video", "Product video", "video", fields.Column("video_key")),
			)
		}
		definition.UploadDirectory = "demo-product-photos"
		definition.Concurrency.RevisionColumn = starterRevisionColumn
		options.Relations = []flint.Relation[models.DemoProduct]{
			flint.BelongsTo[models.DemoProduct]("seller", "Seller account", "seller",
				availableDemoSellers, func(seller models.DemoSeller) string { return seller.Name },
				fields.Editable(), fields.Required(), fields.SearchChoicesBy("name")),
		}
		options.Authorize = demoProductPermission
	}
	return flint.Model(definition, options)
}

func demoProductPermission(ctx context.Context, operation resource.Operation, _ *models.DemoProduct) error {
	if _, ok := flint.PrincipalFrom(ctx); ok &&
		(operation == resource.List || operation == resource.Create || operation == resource.Update) {
		return nil // The resource's built-in Access policy checks each permission.
	}
	return resource.ErrForbidden
}

func demoCatalogScope[T any](_ context.Context, query *model.Builder[T]) *model.Builder[T] {
	return query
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
