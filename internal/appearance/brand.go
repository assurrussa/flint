package appearance

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/png"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/schema"
	"golang.org/x/image/webp"

	"github.com/assurrussa/flint/internal/panelstore"
)

const (
	brandTable       = "brand"
	darkMode         = "dark"
	lightMode        = "light"
	BrandUploadLimit = 1 << 20
)

var BrandMigration = db.Migration{Name: "2026_12_05_010031_flint_brand", Run: func(ctx context.Context) error {
	table := panelstore.Table(ctx, brandTable)
	if exists, err := schema.HasTable(ctx, table); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, table, func(b *schema.Blueprint) {
			b.Integer("id").Primary()
			b.String("name").Length(120)
			b.LongText(lightMode)
			b.LongText(darkMode)
			b.BigInteger("revision")
		}); err != nil {
			return err
		}
	}
	initial := db.Values{"id": 1, "name": "Flint", lightMode: "", darkMode: "", "revision": 1}
	_, err := brandQuery(ctx).Upsert(ctx, []db.Values{initial}, []string{"id"}, []string{})
	return err
}}

type PublicBrand struct {
	Name         string `json:"name"`
	LogoURL      string `json:"logoUrl,omitempty"`
	LogoLightURL string `json:"logoLightUrl,omitempty"`
	LogoDarkURL  string `json:"logoDarkUrl,omitempty"`
	EditURL      string `json:"editUrl,omitempty"`
	Revision     string `json:"revision"`
}

func brandQuery(ctx context.Context) *db.Query {
	return db.Table(panelstore.Table(ctx, brandTable)).On(db.From(ctx).Writer())
}

func ReadBrand(ctx context.Context) (PublicBrand, error) {
	brand, err := brandQuery(ctx).WhereEq("id", 1).Select("name", "revision").
		SelectRaw("CASE WHEN light <> '' THEN 1 ELSE 0 END AS has_light").
		SelectRaw("CASE WHEN dark <> '' THEN 1 ELSE 0 END AS has_dark").
		First[struct {
		Name              string
		Revision          int64
		HasLight, HasDark int
	}](ctx)
	if err != nil {
		return PublicBrand{}, err
	}
	out := PublicBrand{Name: brand.Name, Revision: strconv.FormatInt(brand.Revision, 10)}
	if brand.HasLight != 0 {
		out.LogoLightURL = "/flint/brand/light?v=" + out.Revision
	}
	if brand.HasDark != 0 {
		out.LogoDarkURL = "/flint/brand/dark?v=" + out.Revision
	}
	out.LogoURL = out.LogoLightURL
	if out.LogoURL == "" {
		out.LogoURL = out.LogoDarkURL
	}
	return out, nil
}

func ReadBrandLogo(ctx context.Context, dark bool) (string, int64, error) {
	column := lightMode
	if dark {
		column = darkMode
	}
	brand, err := brandQuery(ctx).WhereEq("id", 1).Select("revision").
		SelectRaw(column + " AS logo").
		First[struct {
		Logo     string
		Revision int64
	}](ctx)
	return brand.Logo, brand.Revision, err
}

func ValidDisplayName(name string) bool {
	return name != "" && utf8.ValidString(name) && utf8.RuneCountInString(name) <= 120 &&
		strings.IndexFunc(name, unicode.IsControl) == -1
}

func SaveBrand(ctx context.Context, name string, revision int64, light, dark *string) (bool, error) {
	values := db.Values{"name": name, "revision": revision + 1}
	if light != nil {
		values[lightMode] = *light
	}
	if dark != nil {
		values[darkMode] = *dark
	}
	n, err := brandQuery(ctx).WhereEq("id", 1).WhereEq("revision", revision).Update(ctx, values)
	return n == 1, err
}

func DecodeBrandLogo(raw io.Reader) (string, bool) {
	content, err := io.ReadAll(io.LimitReader(raw, BrandUploadLimit+1))
	if err != nil || len(content) > BrandUploadLimit {
		return "", false
	}
	decodeConfig, decode := png.DecodeConfig, png.Decode
	if len(content) >= 12 && string(content[:4]) == "RIFF" && string(content[8:12]) == "WEBP" {
		decodeConfig, decode = webp.DecodeConfig, webp.Decode
	}
	cfg, err := decodeConfig(bytes.NewReader(content))
	if err != nil ||
		cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 1024 || cfg.Height > 1024 {
		return "", false
	}
	decoded, err := decode(bytes.NewReader(content))
	if err != nil {
		return "", false
	}
	var normalized bytes.Buffer
	if err := png.Encode(&normalized, decoded); err != nil {
		return "", false
	}
	return base64.StdEncoding.EncodeToString(normalized.Bytes()), true
}
