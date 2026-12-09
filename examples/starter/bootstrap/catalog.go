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
	env *config.Env, panel *flint.Config, modules []flint.Module, video DemoVideo, surfaces demoResourceAvailability,
	currentPanel func() *flint.Panel,
) ([]flint.Module, bool) {
	if !surfaces.catalog && !surfaces.messages {
		return modules, false
	}
	editable := surfaces.editableProducts
	photoUploads := editable && env.Bool("FLINT_DEMO_PRODUCT_UPLOADS", true)
	if photoUploads {
		panel.UploadProfiles = demoUploadProfiles()
	}
	productVideo := editable && video.Products != nil
	postVideo := surfaces.messages && video.Messages != nil
	if productVideo || postVideo {
		if panel.UploadProfiles == nil {
			panel.UploadProfiles = make(map[string]resource.Upload)
		}
		if productVideo {
			panel.UploadProfiles[productVideoProfile] = video.Products.Profile
			modules = append(modules, video.Products.Transport)
		}
		if postVideo {
			panel.UploadProfiles[messageVideoProfile] = video.Messages.Profile
			modules = append(modules, video.Messages.Transport)
		}
	}
	var registrations []flint.Registration
	if surfaces.catalog {
		registrations = demoCatalog(editable, photoUploads, productVideo)
	}
	if surfaces.messages {
		attachments := demoAttachmentAccess{panel: currentPanel}
		registrations = append(registrations, demoMessageResource(postVideo, attachments.messageImages), attachments.registration())
		modules = append(modules, attachments.links())
	}
	return append(modules, flint.CRUD(registrations...)), photoUploads
}

func demoCatalog(editable, photoUploads, video bool) []flint.Registration {
	return []flint.Registration{demoProducts(editable, photoUploads, video), demoSellers(editable)}
}

func demoSellers(editable bool) flint.Registration {
	definition := flint.Resource[models.DemoSeller]{
		Key: "demo-sellers", Title: "Demo sellers",
		Fields: []flint.Field{
			fields.Text("name", "Seller", fields.Sortable(), fields.Searchable()),
			fields.Text("products.name", "Products", fields.Searchable()),
		},
	}
	options := flint.ModelOptions[models.DemoSeller]{
		Scope: demoCatalogScope[models.DemoSeller], Authorize: demoCatalogRead[models.DemoSeller],
	}
	if editable {
		definition.Fields[0].Create, definition.Fields[0].Update, definition.Fields[0].Required = true, true, true
		definition.Concurrency.RevisionColumn = starterRevisionColumn
		options.Authorize = func(ctx context.Context, operation resource.Operation, _ *models.DemoSeller) error {
			if _, ok := flint.PrincipalFrom(ctx); ok &&
				(operation == resource.List || operation == resource.Create || operation == resource.Update) {
				return nil
			}
			return resource.ErrForbidden
		}
	}
	return flint.Model(definition, options)
}

func validateDemoMedia(editableProducts, photoUploads, messages bool, video DemoVideo, disks config.Filesystems) error {
	valid := func(slot *VideoSlot, enabled bool) bool {
		return slot == nil || enabled && slot.Transport.ID != "" &&
			slot.Profile.Mode == resource.TUS && slot.Profile.Resumable != nil
	}
	if !valid(video.Products, editableProducts) || !valid(video.Messages, messages) {
		return errors.New("demo video requires its independent Resource, Flint Access and a host-owned TUS transport")
	}
	if messages {
		if disk, ok := disks.Disks[seeders.DemoMessageMediaDisk].(config.LocalDisk); !ok || disk.Public {
			return errors.New("demo message media requires the private local disk")
		}
	}
	if !photoUploads && video.Products == nil && video.Messages == nil {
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

func demoProducts(editable, photoUploads, video bool) flint.Registration {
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
		Scope: func(_ context.Context, query *model.Builder[models.DemoProduct]) *model.Builder[models.DemoProduct] {
			if !editable {
				return (models.DemoProduct{}).Active(query)
			}
			return query // Resource trash applies its own active/deleted filter.
		},
		Authorize: demoCatalogRead[models.DemoProduct],
	}
	if editable {
		definition.Fields[0].Create, definition.Fields[0].Update, definition.Fields[0].Required = true, true, true
		definition.Concurrency.RevisionColumn = starterRevisionColumn
		definition.SoftDelete = true
		options.Relations = []flint.Relation[models.DemoProduct]{
			flint.BelongsTo[models.DemoProduct]("seller", "Seller account", "seller",
				availableDemoSellers, func(seller models.DemoSeller) string { return seller.Name },
				fields.Editable(), fields.Required(), fields.SearchChoicesBy("name")),
		}
		options.Authorize = demoProductPermission
	}
	if photoUploads {
		definition.Fields = append(definition.Fields,
			fields.FileFromProfile("photo", "Product photo", "image", fields.Column("photo_key")),
		)
		definition.UploadDirectory = "demo-product-photos"
	}
	if video {
		definition.Fields = append(definition.Fields,
			fields.FileFromProfile("video", "Product video", productVideoProfile, fields.Column("video_key")),
		)
	}
	return flint.Model(definition, options)
}

func demoProductPermission(ctx context.Context, operation resource.Operation, _ *models.DemoProduct) error {
	if _, ok := flint.PrincipalFrom(ctx); !ok {
		return resource.ErrForbidden
	}
	switch operation {
	case resource.List, resource.Create, resource.Update, resource.Delete, resource.Restore:
		return nil // The resource's built-in Access policy checks each permission.
	default:
		return resource.ErrForbidden
	}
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
