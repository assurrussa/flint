package flint_test

import (
	"encoding/base64"
	"net/http"
	"testing"

	audit "github.com/assurrussa/laravel-go-audit"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/resource"
)

func TestSectionHTTP(t *testing.T) {
	h := newHistoryFixture(t, true)
	const item = "/manage/products/1"
	const path = item + "/sections/identity"
	const cost = item + "/sections/cost"
	form := h.client.Get(item + "/edit").AssertOK().AssertInertia("Flint/Resources/Form")
	form.AssertProp("sectionState.sections.identity.saveUrl", path).AssertProp("sectionState.sections.cost.saveUrl", cost)
	state := form.Prop[struct {
		Sections map[string]resource.SectionDescriptor `json:"sections"`
	}]("sectionState")
	snapshot := state.Sections["identity"].Snapshot
	if snapshot == "" {
		t.Fatal("no section token")
	}
	patch := func(token string, values map[string]any) map[string]any {
		return map[string]any{"snapshot": token, "values": values}
	}
	values := map[string]any{"name": "Fresh"}
	valid := patch(snapshot, values)
	h.client.PatchJSON(path, patch("", values)).AssertStatus(http.StatusUnprocessableEntity)
	h.client.PatchJSON(path, patch(snapshot+"x", values)).AssertStatus(http.StatusUnprocessableEntity)
	for _, body := range []map[string]any{{"snapshot": snapshot}, {"snapshot": snapshot, "values": nil}} {
		h.client.PatchJSON(path, body).AssertStatus(http.StatusUnprocessableEntity).
			AssertJSONPath("errorCodes._form", "invalid_section_values")
	}
	h.client.PatchJSON(cost, patch(snapshot, map[string]any{"price": "34"})).AssertStatus(http.StatusUnprocessableEntity)
	h.client.PatchJSON(item+"/sections/other", valid).AssertStatus(http.StatusNotFound)
	h.client.PatchJSON("/manage/products/2/sections/identity", valid).AssertStatus(http.StatusNotFound)
	h.client.WithHeader("X-User", "reader").PatchJSON(path, valid).AssertStatus(http.StatusUnprocessableEntity)
	h.client.PatchJSON(path, patch(snapshot, map[string]any{"name": "Bad", "price": 100})).
		AssertStatus(http.StatusUnprocessableEntity)
	h.client.PatchJSON(path, map[string]any{"snapshot": snapshot, "revision": "1", "values": values}).
		AssertStatus(http.StatusBadRequest)
	base := "/manage/access/preview/view/editor/" + base64.RawURLEncoding.EncodeToString([]byte("/manage"))
	h.client.Get(base + "/products/1/edit").AssertOK().AssertPropMissing("sectionState")
	h.client.PatchJSON(base+"/products/1/sections/identity", valid).AssertStatus(http.StatusForbidden)
	h.client.PatchJSON(path, patch(snapshot, map[string]any{"name": "First"})).AssertOK().
		AssertJSONPath("changed", false).AssertJSONPath("sectionState.revision", "1")
	h.client.PatchJSON(path, valid).AssertOK().AssertJSONPath("changed", true).AssertJSONPath("sectionState.revision", "2").
		AssertJSONPath("sectionState.sections.identity.values.name", "Fresh").
		AssertJSONPath("sectionState.sections.cost.saveUrl", cost).
		AssertDontSee("private")
	h.client.PatchJSON(path, valid).AssertStatus(http.StatusConflict).AssertJSONPath("code", "section_changed").
		AssertJSONPath("sectionState.sections.identity.values.name", "Fresh").AssertDontSee("private")
	h.client.PatchJSON(cost, patch(state.Sections["cost"].Snapshot, map[string]any{"price": "0"})).AssertOK().
		AssertJSONPath("sectionState.sections.cost.values.price", "0").AssertJSONPath("sectionState.revision", "3")
	page, err := h.journal.History(h.client.Context(), audit.Subject("products", "1"))
	if err != nil || len(page.Entries) != 2 || page.Entries[1].After["name"] != "Fresh" {
		t.Fatalf("section history: %+v %v", page, err)
	}
}

func TestSectionHookRollsBackHistory(t *testing.T) {
	h := newHistoryFixture(t, true)
	const item = "/manage/products/1"
	form := h.client.Get(item + "/edit").AssertOK().AssertInertia("Flint/Resources/Form")
	token := form.Prop[string]("sectionState.sections.identity.snapshot")
	h.client.PatchJSON(item+"/sections/identity", map[string]any{
		"snapshot": token, "values": map[string]any{"name": "Rejected"},
	}).AssertStatus(http.StatusForbidden)
	h.client.Get(item+"/edit").AssertOK().
		AssertProp("sectionState.revision", "1").
		AssertProp("sectionState.sections.identity.values.name", "First").
		AssertProp("sectionState.sections.identity.snapshot", token)
	page, err := h.journal.History(h.client.Context(), audit.Subject("products", "1"))
	if err != nil || len(page.Entries) != 0 {
		t.Fatalf("failed section save left history: %+v %v", page, err)
	}
}

func TestSectionClientCompatibility(t *testing.T) {
	p := flint.NewWithModules(panelConfig(), flint.CRUD(historyResource()))
	assertStartupError(t, p, "requires independent sections")
}
