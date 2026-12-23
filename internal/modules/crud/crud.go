// Package crud installs the panel routes for model-backed resources.
package crud

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"

	"go.laravel.com/web"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/resource"
)

const (
	indexPage   = "Flint/Resources/Index"
	settingsKey = "settings"
)

// New installs the listed model-backed resource registrations.
func New(registrations ...panelweb.Registration) panelweb.Module {
	return panelweb.NewCRUDModule(registrations, indexPage, formComponent)
}

type pendingRegistration struct {
	owner        string
	registration panelweb.Registration
}

type pendingPatch struct {
	owner string
	patch panelweb.ResourcePatch
}

// InstallResources installs routes on the CRUD module in the provided slice.
// Each handler and the panel's direct operations share the same resource catalogue.
func InstallResources(
	modules []panelweb.Module, checkComponents func(resource.Descriptor) error, profiles map[string]resource.Upload, history bool,
) (map[string]laravelmodel.Compiled, error) {
	provider := slices.IndexFunc(modules, panelweb.ProvidesCRUD)
	if provider >= 0 {
		modules[provider] = panelweb.CloneModule(modules[provider])
	}
	registrations, patchesByKey, err := collectResourceInputs(modules, provider)
	if err != nil {
		return nil, err
	}

	resources := make(map[string]laravelmodel.Compiled, len(registrations))
	for _, entry := range registrations {
		key := panelweb.RegistrationKey(entry.registration)
		patches := extractPatches(patchesByKey[key])
		if err := installRegistration(
			&modules[provider], entry.registration, patches, resources, checkComponents, profiles, history,
		); err != nil {
			return nil, fmt.Errorf("module %q: %w", entry.owner, err)
		}
	}
	var providerModule *panelweb.Module
	if provider >= 0 {
		providerModule = &modules[provider]
	}
	if err := bindCompiledResources(providerModule, resources, history); err != nil {
		return nil, err
	}
	return resources, nil
}

func collectResourceInputs(
	modules []panelweb.Module, provider int,
) ([]pendingRegistration, map[string][]pendingPatch, error) {
	var registrations []pendingRegistration
	registeredKeys := make(map[string]bool)
	patchesByKey := make(map[string][]pendingPatch)
	var patchOrder []string

	for i, owner := range modules {
		if i != provider && panelweb.ProvidesCRUD(owner) {
			return nil, nil, fmt.Errorf("duplicate CRUD provider %q: install flint.CRUD() once", owner.ID)
		}
		if len(owner.Resources) > 0 && provider < 0 {
			return nil, nil, fmt.Errorf("module %q declares resources and requires flint.crud (install flint.CRUD())", owner.ID)
		}
		for _, registration := range owner.Resources {
			key := panelweb.RegistrationKey(registration)
			if key != "" {
				if registeredKeys[key] {
					return nil, nil, fmt.Errorf("module %q: duplicate resource %q", owner.ID, key)
				}
				registeredKeys[key] = true
			}
			registrations = append(registrations, pendingRegistration{owner: owner.ID, registration: registration})
		}
		for _, patch := range owner.ResourcePatches {
			key := panelweb.PatchKey(patch)
			if key == "" {
				return nil, nil, fmt.Errorf("module %q: resource patch requires a resource key", owner.ID)
			}
			if _, seen := patchesByKey[key]; !seen {
				patchOrder = append(patchOrder, key)
			}
			patchesByKey[key] = append(patchesByKey[key], pendingPatch{owner: owner.ID, patch: patch})
		}
	}
	if err := validatePatchTargets(patchOrder, registeredKeys, patchesByKey); err != nil {
		return nil, nil, err
	}
	return registrations, patchesByKey, nil
}

func validatePatchTargets(
	patchOrder []string, registeredKeys map[string]bool, patchesByKey map[string][]pendingPatch,
) error {
	for _, key := range patchOrder {
		if registeredKeys[key] {
			continue
		}
		for _, entry := range patchesByKey[key] {
			if !panelweb.PatchOptional(entry.patch) {
				return fmt.Errorf("module %q: resource patch targets unknown resource %q", entry.owner, key)
			}
		}
	}
	return nil
}

func extractPatches(entries []pendingPatch) []panelweb.ResourcePatch {
	if len(entries) == 0 {
		return nil
	}
	patches := make([]panelweb.ResourcePatch, len(entries))
	for i, entry := range entries {
		patches[i] = entry.patch
	}
	return patches
}

func bindCompiledResources(
	providerModule *panelweb.Module, resources map[string]laravelmodel.Compiled, history bool,
) error {
	if err := validateRichTextUploads(resources); err != nil {
		return err
	}
	if err := laravelmodel.BindGalleries(resources); err != nil {
		return err
	}
	if err := laravelmodel.BindManagers(resources); err != nil {
		return err
	}
	if err := laravelmodel.BindImports(resources); err != nil {
		return err
	}
	if err := validateQuickCreates(resources); err != nil {
		return err
	}
	if providerModule == nil {
		return nil
	}
	for _, compiled := range resources {
		if imp, ok := compiled.(laravelmodel.Importable); ok && imp.CanApplyImport() {
			if !history {
				return fmt.Errorf("resource %q requires a journal for import writes", compiled.Definition().Key)
			}
			if imp.ImportConnection() == nil {
				panelweb.SetRequiredTables(providerModule, importing.ReceiptTables())
				providerModule.Migrations = append(providerModule.Migrations, importing.Migration())
				break
			}
		}
	}
	return nil
}

func installRegistration(
	module *panelweb.Module, registration panelweb.Registration, patches []panelweb.ResourcePatch,
	resources map[string]laravelmodel.Compiled,
	checkComponents func(resource.Descriptor) error, profiles map[string]resource.Upload, history bool,
) error {
	compiled, err := panelweb.CompileRegistration(registration, profiles, patches)
	if err != nil {
		return err
	}
	definition := compiled.Definition()
	if err := checkResource(definition, checkComponents, resources); err != nil {
		return err
	}
	order := len(resources)
	resources[definition.Key] = compiled
	installResource(module, compiled, definition, order, resources)
	if aud, ok := compiled.(laravelmodel.Auditable); ok && (aud.HasExternalHistory() || (history && aud.HasHistory())) {
		handlerFor(compiled, resources, definition, "/"+definition.Key).installHistoryRoutes(module)
	}
	return nil
}

func checkResource(
	definition resource.Descriptor, checkComponents func(resource.Descriptor) error, resources map[string]laravelmodel.Compiled,
) error {
	if definition.Key == settingsKey {
		return fmt.Errorf("resource key %q is reserved for panel settings", settingsKey)
	}
	if _, duplicate := resources[definition.Key]; duplicate {
		return fmt.Errorf("duplicate resource %q", definition.Key)
	}

	return checkComponents(definition)
}

type fieldRouteFlags struct {
	createChoices, editChoices, createTree, editTree, readFiles, readRichTextImages bool
}

func scanResourceFieldRoutes(fields []resource.Field) fieldRouteFlags {
	var f fieldRouteFlags
	for _, field := range fields {
		f.readFiles = f.readFiles || (field.Read && field.Upload != nil)
		f.readRichTextImages = f.readRichTextImages || (field.Read && field.RichTextImages != nil)
		if field.ChoiceSearchColumn != "" && field.Tree == nil {
			f.createChoices = f.createChoices || field.Create
			f.editChoices = f.editChoices || field.Update
		}
		if field.Tree != nil {
			f.createTree = f.createTree || field.Create
			f.editTree = f.editTree || field.Update
		}
	}
	return f
}

func installResource(
	module *panelweb.Module, compiled laravelmodel.Compiled, definition resource.Descriptor, order int,
	resources map[string]laravelmodel.Compiled,
) {
	id := panelweb.ResourceIDPrefix + definition.Key
	createID := id + ".create"
	editID := id + ".edit"
	path := "/" + definition.Key
	h := handlerFor(compiled, resources, definition, path)
	canList := func(r *web.Request) error { return compiled.Authorize(r, resource.List) }
	module.Navigation = append(module.Navigation,
		panelweb.Navigation{
			ID: id, Title: definition.Title, Titles: definition.Titles, Icon: definition.Navigation.Icon,
			Tooltip: definition.Navigation.Tooltip,
			Path:    path, Parent: cmp.Or(definition.Navigation.Parent, panelweb.HomeDestination),
			Order: cmp.Or(definition.Navigation.Order, order), Hidden: definition.Navigation.Hidden, Authorize: canList,
		},
		panelweb.Navigation{ID: createID, Title: "New record", Titles: map[string]string{"ru": "Создание"}, Parent: id, Hidden: true},
		panelweb.Navigation{
			ID: editID, Title: "Edit record", Titles: map[string]string{"ru": "Редактирование"}, Parent: id, Hidden: true,
		},
	)
	module.Routes = append(module.Routes,
		panelweb.Route{Method: http.MethodGet, ReadOnlyView: true, Path: path, Page: indexPage, Destination: id, Handler: h.index},
		panelweb.Route{
			Method: http.MethodGet, ReadOnlyView: true, Path: path + "/create", Page: formComponent,
			Destination: createID, Handler: h.createForm,
		},
		panelweb.Route{
			Method: http.MethodGet, ReadOnlyView: true, Path: path + "/{id}/edit", Page: formComponent,
			Destination: editID, Handler: h.editForm,
		},
		panelweb.Route{
			Method: http.MethodPost, Path: path, Handler: h.create, Precognition: h.precognition(resource.Create),
		},
		panelweb.Route{
			Method: http.MethodPatch, Path: path + "/{id}", Handler: h.update, Precognition: h.precognition(resource.Update),
		},
		panelweb.Route{Method: http.MethodDelete, Path: path + "/{id}", Handler: h.delete},
	)
	h.wizardRoutes(module, path)
	if definition.Presentation != nil && definition.Presentation.LazyDetail {
		module.Routes = append(module.Routes, panelweb.Route{
			Method: http.MethodGet, ReadOnlyView: true, Path: path + "/{id}" + detailPath, Handler: h.detailValues,
		})
	}
	fullPageView := definition.Presentation != nil && definition.Presentation.View == resource.FullPage
	if fullPageView {
		viewID := id + ".view"
		module.Navigation = append(module.Navigation, panelweb.Navigation{
			ID: viewID, Title: "View record", Titles: map[string]string{"ru": "Просмотр"}, Parent: id, Hidden: true,
		})
		module.Routes = append(module.Routes, panelweb.Route{
			Method: http.MethodGet, ReadOnlyView: true, Path: path + "/{id}/view", Page: showComponent,
			Destination: viewID, Handler: h.show,
		})
	} else if definition.DirectView {
		module.Routes = append(module.Routes, panelweb.Route{
			Method: http.MethodGet, ReadOnlyView: true, Path: path + "/{id}/view", Page: indexPage,
			Destination: id, Handler: func(r *web.Request) *web.Response {
				return OpenRecord(r, resources, definition.Key, r.PathValue("id"))
			},
		})
	}
	if exp, ok := compiled.(laravelmodel.Exportable); ok && len(exp.ExportFormats()) != 0 {
		panelweb.MarkPanelJournalWriter(module)
		download := panelweb.FileRoute(path+exportPath, h.exportRecords, false)
		download.Method = http.MethodPost
		module.Routes = append(module.Routes, download)
	}
	if imp, ok := compiled.(laravelmodel.Importable); ok && len(imp.ImportFormats()) != 0 {
		preview := panelweb.UploadRoute(path+importPreviewPath, h.previewImport, imp.ImportMaxBytes())
		module.Routes = append(module.Routes, preview)
		if imp.CanApplyImport() {
			apply := panelweb.UploadRoute(path+importApplyPath, h.applyImport, imp.ImportMaxBytes())
			module.Routes = append(module.Routes, apply)
		}
	}
	flags := scanResourceFieldRoutes(definition.Fields)
	createChoices, editChoices := flags.createChoices, flags.editChoices
	createTree, editTree := flags.createTree, flags.editTree
	readFiles, readRichTextImages := flags.readFiles, flags.readRichTextImages
	if h.hasTUS {
		module.Routes = append(module.Routes, panelweb.Route{
			Method: http.MethodPost, Path: path + "/{id}/files/{field}/tus-status", Handler: h.tusStatus,
		})
	}
	if readFiles {
		module.Routes = append(module.Routes, panelweb.FileRoute(path+"/{id}/files/{field}", h.file, true))
	}
	installFileProcessingRoutes(module, h, path)
	installRichTextVideoRoutes(module, h, path, definition)

	if readRichTextImages {
		module.Routes = append(module.Routes,
			panelweb.FileRoute(path+"/{id}/richtext-images/{field}/{image}", h.richTextImage, false),
			panelweb.Route{
				Method: http.MethodGet, Path: path + "/{id}/richtext-images/{field}", Handler: h.richTextImageOptions,
			})
	}
	if len(h.detailFields) != 0 || len(h.galleryFields) != 0 {
		module.Routes = append(module.Routes,
			panelweb.Route{
				Method: http.MethodGet, ReadOnlyView: true, Path: path + "/{id}/detail-attachments", Handler: h.detailAttachments,
			},
			panelweb.FileRoute(path+"/{id}/detail-attachments/{field}/{attachment}", h.detailAttachment, true),
		)
	}
	h.installGalleryRoutes(module)
	if createChoices {
		module.Routes = append(module.Routes,
			panelweb.Route{Method: http.MethodGet, Path: path + "/create/choices", Handler: h.createChoices})
	}
	if editChoices {
		module.Routes = append(module.Routes,
			panelweb.Route{Method: http.MethodGet, Path: path + "/{id}/edit/choices", Handler: h.editChoices})
	}
	if createTree {
		module.Routes = append(module.Routes,
			panelweb.Route{Method: http.MethodGet, Path: path + "/create/tree", Handler: h.createTree})
	}
	if editTree {
		module.Routes = append(module.Routes,
			panelweb.Route{Method: http.MethodGet, Path: path + "/{id}/edit/tree", Handler: h.editTree})
	}
	if hasQuickCreateFields(definition.Fields) {
		module.Routes = append(module.Routes,
			panelweb.Route{Method: http.MethodPost, Path: path + "/quick-create/{field}", Handler: h.quickCreate})
	}
	h.installListActions(module, definition)
	h.installFormRoutes(module)
	if mgrs, ok := compiled.(laravelmodel.ManagerHost); ok && mgrs.HasManagers() {
		h.installRelationRoutes(module)
	}
}

func (h resourceHandler) installListActions(module *panelweb.Module, definition resource.Descriptor) {
	path := h.base
	if definition.BulkTrash && h.resource.Pagination().Style != datagrid.LoadMore {
		module.Routes = append(module.Routes, panelweb.Route{
			Method: http.MethodPost, Path: path + "/bulk-trash", Handler: h.trashMany,
		})
	}
	if definition.BulkRestore && h.resource.Pagination().Style != datagrid.LoadMore {
		module.Routes = append(module.Routes, panelweb.Route{
			Method: http.MethodPost, Path: path + "/bulk-restore", Handler: h.restoreMany,
		})
	}
	if actions, ok := h.actions(); ok {
		if len(actions.BulkUpdates()) != 0 {
			module.Routes = append(module.Routes, panelweb.Route{
				Method: http.MethodPost, Path: path + "/bulk-update/{action}", Handler: h.updateMany,
			})
		}
		if actions.HasActions() {
			module.Routes = append(module.Routes, panelweb.Route{
				Method: http.MethodPost, Path: path + "/{id}/actions/{action}", Handler: h.runAction,
			})
		}
		if actions.HasBulkActions() {
			module.Routes = append(module.Routes, panelweb.Route{
				Method: http.MethodPost, Path: path + "/bulk-actions/{action}", Handler: h.runBulkAction,
			})
		}
		if actions.HasActionChoiceLoaders() {
			module.Routes = append(module.Routes, panelweb.Route{
				Method: http.MethodGet, Path: path + "/actions/{action}/choices", Handler: h.actionChoices,
			})
		}
	}
	if batch, ok := h.batchEditable(); ok && batch.HasBatchEdit() {
		module.Routes = append(module.Routes,
			panelweb.Route{Method: http.MethodPost, Path: path + batchEditPreviewPath, Handler: h.previewBatchEdit},
			panelweb.Route{Method: http.MethodPost, Path: path + batchEditApplyPath, Handler: h.applyBatchEdit},
		)
	}
	if definition.SoftDelete {
		module.Routes = append(module.Routes,
			panelweb.Route{Method: http.MethodPatch, Path: path + "/{id}/restore", Handler: h.restore})
		if definition.ForceDelete {
			module.Routes = append(module.Routes,
				panelweb.Route{Method: http.MethodDelete, Path: path + "/{id}/force", Handler: h.forceDelete})
		}
		if definition.BulkForceDelete && h.resource.Pagination().Style != datagrid.LoadMore {
			module.Routes = append(module.Routes,
				panelweb.Route{Method: http.MethodPost, Path: path + "/bulk-force-delete", Handler: h.forceDeleteMany})
		}
	}
}

func handlerFor(
	compiled laravelmodel.Compiled, resources map[string]laravelmodel.Compiled, definition resource.Descriptor, path string,
) resourceHandler {
	h := resourceHandler{resource: compiled, resources: resources, base: path}
	for _, field := range definition.Fields {
		if field.Read && !field.HideOnDetail && field.RichTextUpload != nil {
			h.detailFields = append(h.detailFields, field)
		}
		if field.Read && !field.HideOnDetail && field.Gallery != nil {
			h.galleryFields = append(h.galleryFields, field)
		}
		if field.Upload != nil {
			h.fileFields = append(h.fileFields, field)
			if field.Upload.Mode == resource.TUS {
				h.hasTUS = true
			}
		}
	}
	return h
}
