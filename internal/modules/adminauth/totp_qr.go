package adminauth

import (
	"bytes"
	"encoding/base64"
	"html/template"
	"image"
	"image/draw"
	"image/png"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/qr"

	"github.com/assurrussa/flint/internal/adminauth"
)

func totpSetupQR(email, secret string) template.URL {
	code, err := qr.Encode(adminauth.TOTPURL(email, secret), qr.M, qr.Auto)
	if err != nil {
		return ""
	}
	const pixelsPerModule = 4
	const quietZone = 4 * pixelsPerModule
	size := code.Bounds().Dx() * pixelsPerModule
	scaled, err := barcode.Scale(code, size, size)
	if err != nil {
		return ""
	}
	imageSize := size + 2*quietZone
	canvas := image.NewGray(image.Rect(0, 0, imageSize, imageSize))
	draw.Draw(canvas, canvas.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(canvas, scaled.Bounds().Add(image.Pt(quietZone, quietZone)), scaled, image.Point{}, draw.Src)

	var pngData bytes.Buffer
	if err := png.Encode(&pngData, canvas); err != nil {
		return ""
	}
	// #nosec G203 -- The data URL contains only base64-encoded PNG bytes.
	return template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(pngData.Bytes()))
}
