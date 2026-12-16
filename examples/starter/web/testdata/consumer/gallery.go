package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"slices"

	"example.test/flint-consumer/bootstrap"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
	"github.com/assurrussa/flint/resource/fields"
)

type GalleryProduct struct {
	ID       int64  `db:"id,pk"`
	Name     string `db:"name"`
	Revision int64  `db:"revision"`
}

func (GalleryProduct) TableName() string { return "consumer_gallery_products" }

type GalleryProductPhoto struct {
	ID        int64           `db:"id,pk"`
	ProductID int64           `db:"product_id"`
	Label     string          `db:"label"`
	FileKey   string          `db:"file_key"`
	SortOrder int64           `db:"sort_order"`
	IsCover   bool            `db:"is_cover"`
	Revision  int64           `db:"revision"`
	Product   *GalleryProduct `model:"belongs_to,foreign_key=product_id"`
}

func (GalleryProductPhoto) TableName() string { return "consumer_gallery_product_photos" }

type GalleryArticle struct {
	ID       int64  `db:"id,pk"`
	Title    string `db:"title"`
	Revision int64  `db:"revision"`
}

func (GalleryArticle) TableName() string { return "consumer_gallery_articles" }

type GalleryArticleAsset struct {
	ID        int64           `db:"id,pk"`
	ArticleID int64           `db:"article_id"`
	Label     string          `db:"label"`
	FileKey   string          `db:"file_key"`
	SortOrder int64           `db:"sort_order"`
	Revision  int64           `db:"revision"`
	Article   *GalleryArticle `model:"belongs_to,foreign_key=article_id"`
}

func (GalleryArticleAsset) TableName() string { return "consumer_gallery_article_assets" }

func runGalleryDemo(env *config.Env) error {
	host, panel := bootstrap.BuildWithModules(env, func(modules []flint.Module) []flint.Module {
		return append(modules, flint.Module{
			ID: "org.gallery_demo",
			Resources: []flint.Registration{
				galleryProductsResource(),
				galleryProductPhotosResource(),
				galleryArticlesResource(),
				galleryArticleAssetsResource(),
			},
		})
	})
	host.Migrations = append(host.Migrations,
		db.Migration{Name: "2026_12_16_140000_create_gallery_demo_tables", Run: createGalleryDemoTables},
	)
	host.Seeders = append(slices.Clone(host.Seeders),
		laravel.Seeder{Name: "gallery_demo", Run: seedGalleryDemoData},
	)
	return panel.Run(host)
}

func createGalleryDemoTables(ctx context.Context) error {
	if err := schema.Create(ctx, "consumer_gallery_products", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.BigInteger("revision").Default(1)
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "consumer_gallery_product_photos", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("product_id")
		table.String("label")
		table.String("file_key")
		table.BigInteger("sort_order")
		table.Boolean("is_cover").Default(false)
		table.BigInteger("revision").Default(1)
		table.Unique("product_id", "sort_order")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "consumer_gallery_articles", func(table *schema.Blueprint) {
		table.ID()
		table.String("title")
		table.BigInteger("revision").Default(1)
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "consumer_gallery_article_assets", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("article_id")
		table.String("label")
		table.String("file_key")
		table.BigInteger("sort_order")
		table.BigInteger("revision").Default(1)
		table.Unique("article_id", "sort_order")
	})
}

func consumerSamplePNG(c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func seedGalleryDemoData(ctx context.Context) error {
	disk := storage.From(ctx).Disk("local")
	if err := disk.Put(ctx, "consumer-gallery-products/hero.png", consumerSamplePNG(color.RGBA{R: 40, G: 110, B: 230, A: 255})); err != nil {
		return err
	}
	if err := disk.Put(ctx, "consumer-gallery-products/side.png", consumerSamplePNG(color.RGBA{R: 50, G: 180, B: 110, A: 255})); err != nil {
		return err
	}
	if err := disk.Put(ctx, "consumer-gallery-articles/chart.png", consumerSamplePNG(color.RGBA{R: 220, G: 130, B: 40, A: 255})); err != nil {
		return err
	}

	prod := GalleryProduct{ID: 1, Name: "Studio Camera", Revision: 1}
	if err := model.Create(ctx, &prod); err != nil {
		return err
	}
	photos := []GalleryProductPhoto{
		{ID: 1, ProductID: 1, Label: "hero.png", FileKey: "consumer-gallery-products/hero.png", SortOrder: 1, IsCover: true, Revision: 1},
		{ID: 2, ProductID: 1, Label: "side.png", FileKey: "consumer-gallery-products/side.png", SortOrder: 2, IsCover: false, Revision: 1},
	}
	for i := range photos {
		if err := model.Create(ctx, &photos[i]); err != nil {
			return err
		}
	}

	article := GalleryArticle{ID: 1, Title: "Release Notes", Revision: 1}
	if err := model.Create(ctx, &article); err != nil {
		return err
	}
	asset := GalleryArticleAsset{
		ID: 1, ArticleID: 1, Label: "chart.png", FileKey: "consumer-gallery-articles/chart.png", SortOrder: 1, Revision: 1,
	}
	return model.Create(ctx, &asset)
}

func galleryProductsResource() flint.Registration {
	return flint.Model(flint.Resource[GalleryProduct]{
		Key:         "gallery-products",
		Title:       "Gallery products",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("name", "Name", fields.Editable(), fields.Required()),
			fields.Gallery("gallery", "Product photos", resource.GalleryUpload{
				Resource:    "gallery-product-photos",
				ParentField: "product",
				FileField:   "file",
				SortColumn:  "sort_order",
				CoverColumn: "is_cover",
				MaxItems:    5,
			}, fields.Editable()),
		},
	}, flint.ModelOptions[GalleryProduct]{
		Scope: func(_ context.Context, q *model.Builder[GalleryProduct]) *model.Builder[GalleryProduct] {
			return q.WhereGt("id", int64(0))
		},
		Authorize: func(context.Context, resource.Operation, *GalleryProduct) error { return nil },
	})
}

func galleryProductPhotosResource() flint.Registration {
	prodScope := func(_ context.Context, q *model.Builder[GalleryProduct]) *model.Builder[GalleryProduct] {
		return q.WhereGt("id", int64(0))
	}
	return flint.Model(flint.Resource[GalleryProductPhoto]{
		Key:         "gallery-product-photos",
		Title:       "Gallery product photos",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("label", "Label", fields.Editable()),
			fields.File("file", "File", resource.Upload{
				Mode:          resource.Multipart,
				Disk:          "local",
				Directory:     "consumer-gallery-products",
				FilenameField: "label",
				MediaTypes:    []string{"image/png", "image/jpeg", "image/webp"},
				MaxBytes:      2 << 20,
			}, fields.Column("file_key"), fields.Editable()),
		},
	}, flint.ModelOptions[GalleryProductPhoto]{
		Scope: func(_ context.Context, q *model.Builder[GalleryProductPhoto]) *model.Builder[GalleryProductPhoto] {
			return q.WhereGt("id", int64(0))
		},
		Authorize: func(context.Context, resource.Operation, *GalleryProductPhoto) error { return nil },
		Relations: []flint.Relation[GalleryProductPhoto]{
			flint.BelongsTo[GalleryProductPhoto, GalleryProduct](
				"product", "Product", "product",
				prodScope, func(p GalleryProduct) string { return p.Name },
				fields.Editable(),
			),
		},
	})
}

func galleryArticlesResource() flint.Registration {
	return flint.Model(flint.Resource[GalleryArticle]{
		Key:         "gallery-articles",
		Title:       "Gallery articles",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("title", "Title", fields.Editable(), fields.Required()),
			fields.Gallery("assets", "Article visuals", resource.GalleryUpload{
				Resource:    "gallery-article-assets",
				ParentField: "article",
				FileField:   "file",
				SortColumn:  "sort_order",
				MaxItems:    2,
			}, fields.Editable()),
		},
	}, flint.ModelOptions[GalleryArticle]{
		Scope: func(_ context.Context, q *model.Builder[GalleryArticle]) *model.Builder[GalleryArticle] {
			return q.WhereGt("id", int64(0))
		},
		Authorize: func(context.Context, resource.Operation, *GalleryArticle) error { return nil },
	})
}

func galleryArticleAssetsResource() flint.Registration {
	artScope := func(_ context.Context, q *model.Builder[GalleryArticle]) *model.Builder[GalleryArticle] {
		return q.WhereGt("id", int64(0))
	}
	return flint.Model(flint.Resource[GalleryArticleAsset]{
		Key:         "gallery-article-assets",
		Title:       "Gallery article assets",
		Concurrency: flint.Concurrency{RevisionColumn: "revision"},
		Fields: []flint.Field{
			fields.Text("label", "Label", fields.Editable()),
			fields.File("file", "File", resource.Upload{
				Mode:          resource.Multipart,
				Disk:          "local",
				Directory:     "consumer-gallery-articles",
				FilenameField: "label",
				MediaTypes:    []string{"image/png"},
				MaxBytes:      512 << 10,
			}, fields.Column("file_key"), fields.Editable()),
		},
	}, flint.ModelOptions[GalleryArticleAsset]{
		Scope: func(_ context.Context, q *model.Builder[GalleryArticleAsset]) *model.Builder[GalleryArticleAsset] {
			return q.WhereGt("id", int64(0))
		},
		Authorize: func(context.Context, resource.Operation, *GalleryArticleAsset) error { return nil },
		Relations: []flint.Relation[GalleryArticleAsset]{
			flint.BelongsTo[GalleryArticleAsset, GalleryArticle](
				"article", "Article", "article",
				artScope, func(a GalleryArticle) string { return a.Title },
				fields.Editable(),
			),
		},
	})
}
