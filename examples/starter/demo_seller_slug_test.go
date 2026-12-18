package main_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/assurrussa/flint/examples/starter/models"
)

func checkSellerSlugs(t *testing.T, setup *laraveltest.Client, browser starterBrowser, headers http.Header) {
	t.Helper()
	const sellers = "/admin/demo-sellers"
	load := func(name string) models.DemoSeller {
		t.Helper()
		seller, err := model.Query[models.DemoSeller]().WhereEq("name", name).First(setup.Context())
		if err != nil {
			t.Fatal(err)
		}
		return seller
	}
	browser.send(http.MethodPost, sellers, `{"values":{"name":"Stone & Glass"}}`, headers).wantStatus(t, http.StatusOK)
	created := load("Stone & Glass")
	if created.Slug == nil || *created.Slug != "stone-glass" {
		t.Fatal("missing server-generated slug")
	}
	browser.send(http.MethodPost, sellers, `{"values":{"name":"Clear Glass","slug":""}}`, headers).
		wantStatus(t, http.StatusOK)
	if blank := load("Clear Glass"); blank.Slug != nil {
		t.Fatal("explicit empty slug on create must stay unset")
	}
	record := sellers + "/" + strconv.FormatInt(created.ID, 10)
	browser.send(http.MethodPatch, record, `{"revision":"1","values":{"name":"Stone Studio"}}`, headers).
		wantStatus(t, http.StatusOK)
	if renamed := load("Stone Studio"); renamed.Slug == nil || *renamed.Slug != "stone-glass" {
		t.Fatal("renaming the seller changed its address")
	}
	for _, slug := range []string{"stone-glass", "../invalid", strings.Repeat("x", 256)} {
		body := fmt.Sprintf(`{"values":{"name":"Another seller","slug":%q}}`, slug)
		response := browser.send(http.MethodPost, sellers, body, headers)
		response.wantStatus(t, http.StatusUnprocessableEntity)
		var problem struct {
			Errors map[string]string `json:"errors"`
		}
		if err := json.Unmarshal([]byte(response.body), &problem); err != nil || problem.Errors["slug"] == "" {
			t.Fatalf("missing validation error on slug: %v, %v", problem.Errors, err)
		}
	}
	browser.send(http.MethodPatch, record, `{"revision":"2","values":{"slug":"stone-tools"}}`, headers).
		wantStatus(t, http.StatusOK)
	if edited := load("Stone Studio"); edited.Slug == nil || *edited.Slug != "stone-tools" {
		t.Fatal("manual slug was not retained")
	}
	browser.send(http.MethodPatch, record, `{"revision":"3","values":{"slug":null}}`, headers).
		wantStatus(t, http.StatusOK)
	if cleared := load("Stone Studio"); cleared.Slug != nil {
		t.Fatal("clearing the optional slug unexpectedly regenerated it")
	}
}
