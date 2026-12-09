package seeders

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/assurrussa/flint/examples/starter/models"
)

const (
	DemoMessageSeedKey   = "starter-edit-example"
	DemoMessageSubject   = "A morning by the coast"
	DemoMessageMediaDisk = "local"
)

// DemoMessage provides a saved record and sample images without publishing or sending anything.
var DemoMessage = laravel.Seeder{Name: "demo-message", Run: seedDemoMessage}

// DemoMessageMediaPath returns the private sample image's storage key.
func DemoMessageMediaPath(id int64, filename string) string {
	return fmt.Sprintf("demo-message-media/%d/%s", id, filename)
}

func seedDemoMessage(ctx context.Context) error {
	const body = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Start editing here: ",` +
		`"marks":[{"type":"bold"}]},{"type":"text","text":"write a note about the morning by the coast."}]}]}`
	record, _, err := model.FirstOrCreate[models.DemoMessage](ctx,
		db.Values{"seed_key": DemoMessageSeedKey}, db.Values{"subject": DemoMessageSubject, "body": body})
	if err != nil {
		return err
	}
	disk := storage.From(ctx).Disk(DemoMessageMediaDisk)
	for _, fixture := range []struct {
		name        string
		top, bottom color.RGBA
	}{
		{"landscape.png", color.RGBA{R: 133, G: 189, B: 228, A: 255}, color.RGBA{R: 19, G: 103, B: 119, A: 255}},
		{"details.png", color.RGBA{R: 245, G: 196, B: 135, A: 255}, color.RGBA{R: 121, G: 62, B: 88, A: 255}},
	} {
		key := DemoMessageMediaPath(record.ID, fixture.name)
		if exists, err := disk.Exists(ctx, key); err != nil {
			return err
		} else if exists {
			continue
		}
		if err := writeDemoMessageImage(ctx, disk, key, fixture.top, fixture.bottom); err != nil {
			return err
		}
	}

	return nil
}

func writeDemoMessageImage(ctx context.Context, disk *storage.Disk, key string, top, bottom color.RGBA) error {
	const width, height, horizon = 320, 180, 110
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(img, img.Bounds(), image.NewUniform(top), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, horizon, width, height), image.NewUniform(bottom), image.Point{}, draw.Src)
	sun := color.RGBA{R: 255, G: 238, B: 184, A: 255}
	for y := range horizon {
		for x := range width {
			if dx, dy := x-229, y-64; dx*dx+dy*dy <= 25*25 {
				img.SetRGBA(x, y, sun)
			}
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		return err
	}

	return disk.Put(ctx, key, data.Bytes())
}
