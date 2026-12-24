package crud

import (
	"net/http"
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	wizardStepPath  = "/create/wizard/check"
	wizardDraftPath = "/create/wizard/draft"
)

func (h resourceHandler) wizardRoutes(module *panelweb.Module, path string) {
	form, ok := h.resource.(laravelmodel.WizardForm)
	if !ok || form.WizardSettings() == nil {
		return
	}
	module.Routes = append(module.Routes, panelweb.Route{
		Method: http.MethodPost, Path: path + wizardStepPath, Handler: func(r *web.Request) *web.Response {
			in, invalid := panelweb.ReadJSON[laravelmodel.WizardInput](r)
			if invalid != nil {
				return invalid
			}
			choices, err := form.CheckStep(r, in)
			if err != nil {
				return h.resourceError(r, err)
			}
			return web.JSON(struct {
				Valid   bool                         `json:"valid"`
				Choices map[string][]resource.Choice `json:"choices,omitempty"`
			}{true, choices}).WithHeader("Cache-Control", "private, no-store")
		},
	})
	if len(form.WizardSettings().DraftFields) == 0 {
		return
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		module.Routes = append(module.Routes, panelweb.Route{
			Method: method, Path: path + wizardDraftPath, Handler: func(r *web.Request) *web.Response {
				var state laravelmodel.WizardState
				var err error
				if r.Method == http.MethodGet {
					state, err = form.LoadDraft(r)
				} else {
					in, invalid := panelweb.ReadJSON[laravelmodel.WizardInput](r)
					if invalid != nil {
						return invalid
					}
					state, err = form.SaveDraft(r, in)
				}
				if err != nil {
					return h.resourceError(r, err)
				}
				for key, choices := range h.refreshWizardChoices(r, state.Unavailable) {
					if state.Choices == nil {
						state.Choices = make(map[string][]resource.Choice)
					}
					state.Choices[key] = choices
				}
				return web.JSON(state).WithHeader("Cache-Control", "private, no-store")
			},
		})
	}
}

// Never serialize a saved draft into Inertia, including partial responses
// or history. Resuming requires a new, authorized read on each mount.
func (h resourceHandler) putWizard(r *web.Request, props inertia.Props, definition resource.Descriptor) {
	form, ok := h.resource.(laravelmodel.WizardForm)
	if !ok || form.WizardSettings() == nil || props["submitUrl"] == nil {
		return
	}
	settings := *form.WizardSettings()
	if len(settings.DraftFields) > 0 {
		creatable := make(map[string]bool, len(definition.Fields))
		for _, f := range definition.Fields {
			if f.Create {
				creatable[f.Key] = true
			}
		}
		settings.DraftFields = slices.DeleteFunc(slices.Clone(settings.DraftFields), func(key string) bool {
			return !creatable[key]
		})
	}
	config := struct {
		*laravelmodel.WizardSettings
		CheckURL string `json:"checkUrl"`
		DraftURL string `json:"draftUrl,omitempty"`
	}{WizardSettings: &settings, CheckURL: h.collectionURL(r) + wizardStepPath}
	if len(config.DraftFields) > 0 {
		config.DraftURL = h.collectionURL(r) + wizardDraftPath
	}
	props["wizard"] = config
}

// A choice that was valid on page load may have become private. Replace
// that control's options only after rechecking the current create policy.
func (h resourceHandler) wizardChoices(r *web.Request, codes map[string]string) map[string][]resource.Choice {
	if r.Method != http.MethodPost || len(codes) == 0 || panelweb.IsInertiaForm(r) {
		return nil
	}
	form, ok := h.resource.(laravelmodel.WizardForm)
	if !ok || form.WizardSettings() == nil {
		return nil
	}
	base := h.collectionURL(r)
	if r.URL.Path != base && r.URL.Path != base+wizardStepPath && r.URL.Path != base+wizardDraftPath {
		return nil
	}
	var invalid []string
	for key, code := range codes {
		if code == "invalid_choice" {
			invalid = append(invalid, key)
		}
	}
	return h.refreshWizardChoices(r, invalid)
}

func (h resourceHandler) refreshWizardChoices(r *web.Request, unavailable []string) map[string][]resource.Choice {
	if len(unavailable) == 0 {
		return nil
	}
	fresh, err := h.resource.CreateForm(r, nil)
	choices := make(map[string][]resource.Choice, len(unavailable))
	for _, key := range unavailable {
		choices[key] = []resource.Choice{}
		if err == nil && len(fresh.Choices[key]) > 0 {
			choices[key] = fresh.Choices[key]
		}
	}
	return choices
}
