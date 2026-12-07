package main_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/bootstrap"
	"github.com/assurrussa/flint/examples/starter/models"
)

func TestStarterProductPhotos(t *testing.T) {
	for _, engine := range []string{"SQLITE", "POSTGRES", "MYSQL"} {
		t.Run(engine, func(t *testing.T) {
			dsn := "sqlite:" + filepath.Join(t.TempDir(), "photos.sqlite")
			if engine != "SQLITE" {
				dsn = os.Getenv("FLINT_TEST_STARTER_PHOTO_" + engine + "_URL")
				if dsn == "" {
					t.Skip("provide a disposable database")
				}
			}
			checkStarterProductPhotos(t, dsn)
		})
	}
}

func checkStarterProductPhotos(t *testing.T, dsn string) {
	t.Helper()
	root := t.TempDir()
	env := map[string]string{
		"APP_BASE_PATH": root, "APP_ENV": "testing", "APP_URL": "http://127.0.0.1",
		"APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "BCRYPT_ROUNDS": "4", "FLINT_DEMO_PRODUCT_UPLOADS": "true",
		"DATABASE_URL": dsn, "SESSION_DRIVER": "cookie", "FLINT_INDEPENDENT_AUTH": "true",
	}
	for _, key := range []string{
		"FILESYSTEM_DISK", "AWS_BUCKET", "AWS_DEFAULT_REGION", "AWS_ENDPOINT",
		"AWS_USE_PATH_STYLE_ENDPOINT", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY",
	} {
		if value, ok := os.LookupEnv("FLINT_TEST_PHOTO_" + key); ok {
			env[key] = value
		}
	}
	options := bootstrap.Options(config.NewEnv(env))
	app := laraveltest.New(t, options)
	app.Command("migrate --force").AssertSuccessful()
	app.Command("migrate --force").AssertSuccessful()
	app.Command("db:seed demo-catalog").AssertSuccessful()
	const otherAddress = "no-photo-access@example.test"
	for _, email := range []string{independentEmail, otherAddress} {
		app.Command("flint:admin:create "+email,
			laraveltest.Answer("Administrator password", independentSecret),
			laraveltest.Answer("Repeat the administrator password", independentSecret)).AssertSuccessful()
	}
	panel, ok := options.Packages[0].(*flint.Panel)
	if !ok {
		t.Fatal("missing Flint panel")
	}
	owner := openStarterBrowser(t, options, panel)
	owner.loginAdmin("")
	const products = "/admin/demo-products"
	create := owner.get(products + "/create")
	create.wantStatus(t, http.StatusOK)
	csrf := csrfMeta(t, create.body)
	seller, err := model.Query[models.DemoSeller]().First(app.Context())
	if err != nil {
		t.Fatal(err)
	}
	input := fmt.Sprintf(`{"values":{"name":"Photo product","seller":%q}}`, strconv.FormatInt(seller.ID, 10))
	old := fixturePhotoPNG(t, 20)
	next := fixturePhotoPNG(t, 80)
	starterPhotoRequest(t, owner, http.MethodPost, products, csrf, input, "not an image").
		wantStatus(t, http.StatusUnprocessableEntity)
	starterPhotoRequest(t, owner, http.MethodPost, products, csrf, input, old).wantStatus(t, http.StatusOK)
	product, err := model.Query[models.DemoProduct]().WhereEq("name", "Photo product").First(app.Context())
	if err != nil || product.PhotoKey == "" || product.Revision != 1 {
		t.Fatalf("missing persisted photo: %+v, %v", product, err)
	}
	path := fmt.Sprintf("%s/%d", products, product.ID)
	link := path + "/files/photo"
	if edit := owner.get(path + "/edit"); edit.status != http.StatusOK || !strings.Contains(edit.body, link) {
		t.Fatal("edit form did not expose the authenticated preview")
	}
	checkPhotoResponse(t, owner, link, old)
	other := owner
	copyClient := *owner.client
	copyClient.Jar, err = cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	other.client = &copyClient
	other.get(link).wantRedirect(t, adminLoginPath)
	login := other.get(adminLoginPath)
	other.postForm(adminLoginPath, url.Values{
		"email": {otherAddress}, "password": {independentSecret}, "_token": {formToken(t, login.body)},
	}).wantRedirect(t, "/admin")
	other.get(link).wantStatus(t, http.StatusForbidden)
	const replace = `{"revision":"1"}`
	starterPhotoRequest(t, other, http.MethodPatch, path, csrfMeta(t, other.get("/admin").body), replace, next).
		wantStatus(t, http.StatusForbidden)
	checkPhotoResponse(t, owner, link, old)
	starterPhotoRequest(t, owner, http.MethodPatch, path, csrf, replace, next).wantStatus(t, http.StatusOK)
	checkPhotoResponse(t, owner, link, next)
	starterPhotoRequest(t, owner, http.MethodPatch, path, csrf, replace, old).wantStatus(t, http.StatusConflict)
	checkPhotoResponse(t, owner, link, next)
}

func fixturePhotoPNG(t *testing.T, red uint8) string {
	t.Helper()
	pixel := image.NewRGBA(image.Rect(0, 0, 2, 2))
	pixel.SetRGBA(0, 0, color.RGBA{R: red, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, pixel); err != nil {
		t.Fatal(err)
	}
	// Exercise bytes as served, not the client-declared filename or MIME.
	return buf.String()
}

func checkPhotoResponse(t *testing.T, browser starterBrowser, link, expected string) {
	t.Helper()
	response := browser.get(link)
	response.wantStatus(t, http.StatusOK)
	if response.body != expected || response.headers.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("wrong photo bytes or cache policy: %s", base64.StdEncoding.EncodeToString([]byte(response.body)))
	}
}

func starterPhotoRequest(t *testing.T, browser starterBrowser, method, path, token, mutation, content string) starterResponse {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("mutation", mutation); err != nil {
		t.Fatal(err)
	}
	file, err := writer.CreateFormFile("files[photo]", "fixture.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return browser.send(method, path, body.String(), http.Header{
		"Content-Type": {writer.FormDataContentType()}, "Accept": {"application/json"}, "X-CSRF-TOKEN": {token},
	})
}
