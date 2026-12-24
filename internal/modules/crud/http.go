package crud

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/assurrussa/flint/datagrid"
	"github.com/assurrussa/flint/internal/importing"
	"github.com/assurrussa/flint/internal/laravelmodel"
	"github.com/assurrussa/flint/internal/listquery"
	"github.com/assurrussa/flint/internal/panelweb"
	"github.com/assurrussa/flint/internal/rbac"
	"github.com/assurrussa/flint/resource"
)

const (
	resourceProp  = "resource"
	recordProp    = "record"
	formComponent = "Flint/Resources/Form"
	showComponent = "Flint/Resources/Show"
)

type resourceHandler struct {
	focused       *resource.Record
	resource      laravelmodel.Compiled
	resources     map[string]laravelmodel.Compiled
	base          string
	fileFields    []resource.Field
	detailFields  []resource.Field
	galleryFields []resource.Field
	hasTUS        bool
}

func (h resourceHandler) exportable() (laravelmodel.Exportable, bool) {
	v, ok := h.resource.(laravelmodel.Exportable)
	return v, ok
}

func (h resourceHandler) importable() (laravelmodel.Importable, bool) {
	v, ok := h.resource.(laravelmodel.Importable)
	return v, ok
}

func (h resourceHandler) auditable() (laravelmodel.Auditable, bool) {
	v, ok := h.resource.(laravelmodel.Auditable)
	return v, ok
}

func (h resourceHandler) sections() (laravelmodel.SectionEditable, bool) {
	v, ok := h.resource.(laravelmodel.SectionEditable)
	return v, ok
}

func (h resourceHandler) actions() (laravelmodel.ActionExecutable, bool) {
	v, ok := h.resource.(laravelmodel.ActionExecutable)
	return v, ok
}

func (h resourceHandler) reactive() (laravelmodel.ReactiveResource, bool) {
	v, ok := h.resource.(laravelmodel.ReactiveResource)
	return v, ok
}

func (h resourceHandler) managers() (laravelmodel.ManagerHost, bool) {
	v, ok := h.resource.(laravelmodel.ManagerHost)
	return v, ok
}

func (h resourceHandler) media() (laravelmodel.MediaResource, bool) {
	v, ok := h.resource.(laravelmodel.MediaResource)
	return v, ok
}

func (h resourceHandler) fieldScoped() (laravelmodel.FieldScoped, bool) {
	if target, ok := h.resource.(relatedUploadTarget); ok {
		v, ok := target.Compiled.(laravelmodel.FieldScoped)
		return v, ok
	}
	v, ok := h.resource.(laravelmodel.FieldScoped)
	return v, ok
}

func (h resourceHandler) descriptorFor(ctx context.Context, id string, op resource.Operation) (resource.Descriptor, error) {
	var (
		desc resource.Descriptor
		err  error
	)
	if scoped, ok := h.fieldScoped(); ok && scoped.HasFieldPolicy() {
		desc, err = scoped.DescriptorFor(ctx, id, op)
		if err != nil {
			return resource.Descriptor{}, err
		}
	} else {
		desc = h.resource.Definition()
	}
	return panelweb.LocalizeDescriptor(ctx, desc), nil
}

func (h resourceHandler) index(r *web.Request) *web.Response {
	query, err := listQuery(r)
	if err != nil {
		if err := h.resource.Authorize(r, resource.List); err != nil {
			return h.resourceError(r, err)
		}

		return h.invalidListQuery(r)
	}

	collection := h.collectionURL(r)
	paging := h.resource.Pagination()
	query.PageURL = panelweb.ListPageURL(collection, query, sizeParameter(query.PageSize, paging.DefaultSize))
	page, err := h.resource.List(r, query)
	if errors.Is(err, resource.ErrInvalidQuery) {
		return h.invalidListQuery(r)
	}
	if err != nil {
		return h.resourceError(r, err)
	}

	definition, err := h.descriptorFor(r, "", resource.List)
	if err != nil {
		return h.resourceError(r, err)
	}
	var bulkUpdates []resource.BulkUpdate
	if scoped, ok := h.fieldScoped(); ok && scoped.HasFieldPolicy() {
		bulkUpdates, err = scoped.BulkUpdatesFor(r)
		if err != nil {
			return h.resourceError(r, err)
		}
	} else if actions, ok := h.actions(); ok {
		bulkUpdates = actions.BulkUpdates()
	}
	withBatchEdit := false
	if batch, ok := h.batchEditable(); ok && batch.HasBatchEdit() {
		withBatchEdit = true
	}
	needUpdateFlag := len(bulkUpdates) != 0 || withBatchEdit
	rows, caps := h.indexRows(r, page.Records, definition, query.Filters, needUpdateFlag)
	h.putRelationLinks(r, rows, query.Filters)

	props := panelweb.ResourceListProps(
		panelweb.ResourcePage{Descriptor: definition, URL: h.collectionURL(r), CanCreate: page.CanCreate},
		datagrid.Page[panelweb.ResourceListRow]{Rows: rows, Page: page.Page, PageSize: page.PageSize, Total: page.Total},
		listFilterProps(definition.Fields, query.Filters),
	)
	if len(page.Summaries) > 0 {
		props["summaries"] = page.Summaries
	}
	if err := h.putTitleAction(r, props, query, page.CanCreate); err != nil {
		return h.resourceError(r, err)
	}
	putIndexDuplicateLinks(r, rows, collection, definition, query, page.CanCreate)
	if options := inlineChoices(rows, page.Records); len(options) > 0 {
		props["inlineChoices"] = options
	}
	if h.focused != nil {
		items, _ := h.indexRows(r, []resource.Record{*h.focused}, definition, nil, false)
		items[0].RichTextDocs = h.focused.RichTextDocs
		h.putRelationLinks(r, items, nil)
		props["openRecord"] = items[0]
	}
	h.putRecordActions(r, props, rows)
	if err := h.putBatchEdit(r, props, page.Records, query); err != nil {
		return h.resourceError(r, err)
	}
	if err := h.putExport(r, props, query, rows); err != nil {
		return h.resourceError(r, err)
	}
	if err := h.putImport(r, props); err != nil {
		return h.importError(r, err, importing.Report{})
	}
	if selection := panelweb.ListSelection(query); selection != "" {
		props["formQuery"] = selection
	}
	if h.hasDetailAttachments(r) {
		props["detailAttachments"] = true
	}
	if query.Sort.Key != "" {
		props["sort"] = query.Sort
	}
	pager := listPager(collection, query, page.Navigation, paging)
	props["gridPager"] = pager
	putIndexBulkProps(r, props, collection, definition, paging.Style != datagrid.LoadMore, bulkUpdates, caps)
	if paging.Style == datagrid.LoadMore {
		delete(props, "rows")
		if paging.AutoLoad {
			props["gridAutoLoad"] = true
		}
		props["gridScroll"] = inertia.Scroll(panelweb.ListScroll{Data: rows, Position: page.Navigation.Scroll}).MatchOn("data.id")
	}
	panelweb.DeliverFormFeedback(r, props)
	if pager.Refresh == "" {
		refreshNotice(r, props, "info", "Data refreshed.")
	}

	return inertia.Render(indexPage, props)
}

func putIndexDuplicateLinks(
	r *web.Request,
	rows []panelweb.ResourceListRow,
	collection string,
	definition resource.Descriptor,
	query resource.Query,
	canCreate bool,
) {
	if p := definition.Presentation; p != nil && len(p.Duplicate) != 0 && canCreate &&
		panelweb.MutationURL(r.Context(), collection) != "" {
		params, _ := url.ParseQuery(panelweb.ListSelection(query))
		for i := range rows {
			params.Set("copyFrom", rows[i].ID)
			rows[i].DuplicateURL = collection + "/create?" + params.Encode()
		}
	}
}

type indexBulkCaps struct {
	hasDelete      bool
	hasRestore     bool
	hasForceDelete bool
	hasUpdate      bool
}

func putIndexBulkProps(
	r *web.Request,
	props inertia.Props,
	collection string,
	definition resource.Descriptor,
	allowBulk bool,
	bulkUpdates []resource.BulkUpdate,
	caps indexBulkCaps,
) {
	if definition.BulkTrash && allowBulk && caps.hasDelete {
		props["bulkTrashUrl"] = panelweb.MutationURL(r.Context(), collection+"/bulk-trash")
	}
	if definition.BulkRestore && allowBulk && caps.hasRestore {
		props["bulkRestoreUrl"] = panelweb.MutationURL(r.Context(), collection+"/bulk-restore")
	}
	if definition.BulkForceDelete && allowBulk && caps.hasForceDelete {
		props["bulkForceDeleteUrl"] = panelweb.MutationURL(r.Context(), collection+"/bulk-force-delete")
	}
	if caps.hasUpdate {
		if actions := bulkUpdateActions(r, collection, bulkUpdates); len(actions) != 0 {
			props["bulkUpdates"] = actions
		}
	}
}

func inlineChoices(rows []panelweb.ResourceListRow, records []resource.Record) map[string][]resource.Choice {
	options := make(map[string][]resource.Choice)
	for i, row := range rows {
		if row.InlineURL != "" {
			maps.Copy(options, records[i].Choices)
		}
	}
	return options
}

func listFilterProps(fields []resource.Field, filters map[string]string) map[string]string {
	// Searchable ignores whitespace-only terms. A custom Search scope receives them verbatim.
	if term := filters[resource.Search]; term != "" && strings.TrimSpace(term) == "" &&
		slices.ContainsFunc(fields, func(field resource.Field) bool { return field.Searchable }) {
		filters = maps.Clone(filters)
		delete(filters, resource.Search)
	}
	return filters
}

func listPager(collection string, query resource.Query, nav datagrid.Navigation, paging datagrid.Pagination) panelweb.ListPager {
	pager := panelweb.ResourcePager(nav, paging.Style)
	keepEmptyFilters(&pager, query.Filters)
	pager.Sizes = make([]panelweb.PageSizeLink, 0, len(paging.Sizes))
	for _, size := range paging.Sizes {
		nextURL := panelweb.ListPageURL(collection, query, sizeParameter(size, paging.DefaultSize))
		pager.Sizes = append(pager.Sizes, panelweb.PageSizeLink{Size: size, URL: nextURL.String()})
	}
	return pager
}

// Laravel's WithQueryString drops empty values, but Filterable text fields match them exactly.
func keepEmptyFilters(pager *panelweb.ListPager, filters map[string]string) {
	empty := make(url.Values)
	for key, value := range filters {
		if value == "" {
			empty.Set("filter."+key, "")
		}
	}
	if len(empty) == 0 {
		return
	}
	pager.Previous = appendMissingFilters(pager.Previous, empty)
	pager.Next = appendMissingFilters(pager.Next, empty)
	pager.First = appendMissingFilters(pager.First, empty)
	pager.Refresh = appendMissingFilters(pager.Refresh, empty)
	pager.Links = slices.Clone(pager.Links)
	for i, link := range pager.Links {
		pager.Links[i].URL = appendMissingFilters(link.URL, empty)
	}
}

func appendMissingFilters(link string, empty url.Values) string {
	if link == "" {
		return ""
	}
	target, err := url.Parse(link)
	if err != nil {
		return link
	}
	missing := maps.Clone(empty)
	for key := range target.Query() {
		delete(missing, key)
	}
	if len(missing) == 0 {
		return link
	}
	if target.RawQuery != "" {
		target.RawQuery += "&"
	}
	target.RawQuery += missing.Encode()
	return target.String()
}

func (h resourceHandler) indexRows(
	r *web.Request, records []resource.Record, def resource.Descriptor, filters map[string]string, withBulkUpdate bool,
) (rows []panelweb.ResourceListRow, caps indexBulkCaps) {
	lazy := lazyDetailEnabled(def, filters)
	rows = make([]panelweb.ResourceListRow, 0, len(records))
	for _, record := range records {
		fileInfo := h.fileLinks(r, &record, true)
		row := panelweb.ResourceListRow{
			ID: record.ID, Values: record.Values, FieldLinks: record.FieldLinks,
			FieldTooltips: record.FieldTooltips, FileInfo: fileInfo, Trashed: record.Trashed,
		}
		h.putActionLinks(r, &row, record)
		h.putHistoryLinks(r, &row, record)
		if !record.Trashed && def.Presentation != nil && def.Presentation.View == resource.FullPage {
			row.ViewURL = h.recordURL(r, record.ID) + "/view"
		}
		if record.CanUpdate {
			row.EditURL = h.recordURL(r, record.ID) + "/edit"
			h.inlineAction(r, &row, record)
			if withBulkUpdate && record.Revision != "" {
				row.Revision = record.Revision
				caps.hasUpdate = true
			}
		}
		h.putTrashActionLinks(r, &row, &caps, def, record)

		if lazy && !record.Trashed {
			h.deferDetail(r, &row, def, record)
		}
		rows = append(rows, row)
	}

	return rows, caps
}

func (h resourceHandler) putTrashActionLinks(
	r *web.Request, row *panelweb.ResourceListRow, caps *indexBulkCaps, def resource.Descriptor, record resource.Record,
) {
	if (def.Versioned && record.Revision == "") || (def.Snapshot && record.Snapshot == "") {
		return
	}
	if record.CanDelete {
		row.DeleteURL = panelweb.MutationURL(r.Context(), h.recordURL(r, record.ID))
		if row.DeleteURL != "" {
			caps.hasDelete = true
			row.Revision, row.Snapshot = record.Revision, record.Snapshot
		}
	}
	if record.CanRestore {
		row.RestoreURL = panelweb.MutationURL(r.Context(), h.recordURL(r, record.ID)+"/restore")
		if row.RestoreURL != "" {
			caps.hasRestore = true
			row.Revision, row.Snapshot = record.Revision, record.Snapshot
		}
	}
	if record.CanForceDelete {
		row.ForceDeleteURL = panelweb.MutationURL(r.Context(), h.recordURL(r, record.ID)+"/force")
		if row.ForceDeleteURL != "" {
			caps.hasForceDelete = true
			row.Revision, row.Snapshot = record.Revision, record.Snapshot
		}
	}
}

func (h resourceHandler) inlineAction(r *web.Request, row *panelweb.ResourceListRow, record resource.Record) {
	if len(record.InlineValues) == 0 || record.Revision == "" {
		return
	}
	if target := panelweb.MutationURL(r.Context(), h.recordURL(r, record.ID)); target != "" {
		row.InlineValues, row.InlineURL, row.Revision = record.InlineValues, target, record.Revision
	}
}

func bulkUpdateActions(
	r *web.Request, collection string, updates []resource.BulkUpdate,
) []panelweb.BulkUpdateAction {
	actions := make([]panelweb.BulkUpdateAction, 0, len(updates))
	for _, update := range updates {
		if target := panelweb.MutationURL(r.Context(), collection+"/bulk-update/"+update.Key); target != "" {
			actions = append(actions, panelweb.BulkUpdateAction{
				URL: target, Label: update.Label, Labels: update.Labels, Tooltip: update.Tooltip,
			})
		}
	}
	return actions
}

func sizeParameter(size, defaultSize int) int {
	if size == defaultSize {
		return 0
	}
	return size
}

func (h resourceHandler) invalidListQuery(r *web.Request) *web.Response {
	const code = "invalid_filters"
	if r.Header.Get("X-Inertia") == "" && r.ExpectsJSON() {
		return panelweb.CodedResponseError(r, http.StatusBadRequest, code, "Check the filters and page number.")
	}

	props := inertia.Props{
		"status":   http.StatusBadRequest,
		"code":     code,
		"resetUrl": h.collectionURL(r),
	}
	refreshNotice(r, props, "error", "Check the filters and page number.")
	return inertia.Render("Flint/Error", props).WithStatus(http.StatusBadRequest)
}

func refreshNotice(r *web.Request, props inertia.Props, kind, message string) {
	if r.Header.Get("X-Inertia") == "" || r.Header.Get("X-Flint-Refresh") != "1" {
		return
	}
	notice := panelweb.Notice(r, kind, message)
	if !panelweb.FlashNotice(r, notice) {
		props["refreshNotification"] = notice
	}
}

func listQuery(r *web.Request) (resource.Query, error) {
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return resource.Query{}, resource.ErrInvalidQuery
	}
	list, err := listquery.Parse(params)
	if err != nil {
		return resource.Query{}, resource.ErrInvalidQuery
	}
	query := resource.Query{Page: list.Page, PageSize: list.PageSize, Cursor: list.Cursor, Filters: list.Filters}
	if values := params["view"]; len(values) == 1 && len(values[0]) <= 128 {
		query.View = values[0]
	}
	if list.Sort != "" {
		query.Sort = resource.Sort{Key: list.Sort, Direction: resource.Ascending}
		if list.Desc {
			query.Sort.Direction = resource.Descending
		}
	}
	return query, nil
}

func (h resourceHandler) createForm(r *web.Request) *web.Response {
	selection := h.formSelection(r)
	var record resource.Record
	var err error
	if id := r.URL.Query().Get("copyFrom"); id != "" {
		record, err = h.resource.DuplicateForm(r, id, selection.Filters)
	} else {
		record, err = h.resource.CreateForm(r, selection.Filters)
	}
	if err != nil {
		return h.resourceError(r, err)
	}

	definition, err := h.formDescriptorFor(r, "", resource.Create)
	if err != nil {
		return h.resourceError(r, err)
	}
	props := h.createProps(r, record, definition, h.collectionURL(r))
	h.putWizard(r, props, definition)
	if err := h.putReactive(r, props, record, nil); err != nil {
		return h.resourceError(r, err)
	}
	if err := h.putQuickCreate(r, props, definition, resource.Create, ""); err != nil {
		return h.resourceError(r, err)
	}
	if managers, ok := h.managers(); ok && managers.HasManagers() && props["submitUrl"] != nil {
		props["hasRelations"] = true
	}
	if selection := panelweb.ListSelection(selection); selection != "" {
		props["backUrl"] = h.collectionURL(r) + "?" + selection
	}
	panelweb.DeliverFormFeedback(r, props)
	return inertia.Render(formComponent, props)
}

func (h resourceHandler) createProps(
	r *web.Request, record resource.Record, definition resource.Descriptor, target string,
) inertia.Props {
	props := inertia.Props{
		resourceProp: panelweb.ResourcePage{Descriptor: definition, URL: h.collectionURL(r), CanCreate: true},
		"mode":       "create",
	}
	if len(record.Values) > 0 {
		props["initialValues"] = record.Values
	}
	putAction(props, "submitUrl", panelweb.MutationURL(r.Context(), target))
	putChoices(props, record, h.collectionURL(r)+"/create")
	return props
}

func (h resourceHandler) editForm(r *web.Request) *web.Response {
	var (
		record   resource.Record
		sections *laravelmodel.SectionState
		err      error
	)
	if editable, ok := h.sections(); ok {
		record, sections, err = editable.EditSections(r, r.PathValue("id"))
	} else {
		record, err = h.resource.Form(r, r.PathValue("id"), resource.Update)
	}
	if err != nil {
		return h.resourceError(r, err)
	}
	target := h.recordURL(r, record.ID)
	definition, err := h.formDescriptorFor(db.Writer(r), record.ID, resource.Update)
	if err != nil {
		return h.resourceError(r, err)
	}
	props, err := h.editProps(r, record, definition, target)
	if err != nil {
		return h.resourceError(r, err)
	}
	if err := h.putReactive(r, props, record, nil); err != nil {
		return h.resourceError(r, err)
	}
	if err := h.putQuickCreate(r, props, definition, resource.Update, record.ID); err != nil {
		return h.resourceError(r, err)
	}
	if sections != nil && props["submitUrl"] != nil {
		sectionURLs(r, target, sections)
		props["sectionState"] = sections
	}
	if managers, ok := h.managers(); ok && managers.HasManagers() {
		props["relationsUrl"] = h.relationsURL(r, record.ID)
	}
	if back := h.listLocation(r); back != h.collectionURL(r) {
		props["backUrl"] = back
	}
	if record.CanDelete {
		putAction(props, "deleteUrl", panelweb.MutationURL(r.Context(), target))
	}
	panelweb.DeliverFormFeedback(r, props)
	return inertia.Render(formComponent, props)
}

func (h resourceHandler) editProps(
	r *web.Request, record resource.Record, definition resource.Descriptor, target string,
) (inertia.Props, error) {
	h.fileLinks(r, &record, false)
	props := inertia.Props{
		resourceProp: panelweb.ResourcePage{Descriptor: definition, URL: h.collectionURL(r)},
		recordProp:   record,
		"mode":       "edit",
	}
	putAction(props, "submitUrl", panelweb.MutationURL(r.Context(), target))
	putChoices(props, record, h.recordURL(r, record.ID)+"/edit")
	h.putRichTextImages(r, props, record)
	if err := h.putGalleries(r, props, record.ID); err != nil {
		return nil, err
	}
	if props["submitUrl"] != nil {
		h.putFileProcessing(r, props, record)
		if err := h.putRichTextUploads(r, props, record); err != nil {
			return nil, err
		}
		if err := h.putTusProps(r, props, record.ID, definition); err != nil {
			return nil, err
		}
	}
	return props, nil
}

func putChoices(props inertia.Props, record resource.Record, formURL string) {
	if len(record.SearchableChoices) != 0 && props["submitUrl"] != nil {
		urls := make(map[string]string, len(record.SearchableChoices))
		for _, key := range record.SearchableChoices {
			urls[key] = formURL + "/choices?" + url.Values{"choice": {key}}.Encode()
		}
		props["choiceSearchUrls"] = urls
	}
	if len(record.TreeFields) != 0 && props["submitUrl"] != nil {
		urls := make(map[string]string, len(record.TreeFields))
		for _, key := range record.TreeFields {
			urls[key] = formURL + "/tree?" + url.Values{"field": {key}}.Encode()
		}
		props["treeChoiceUrls"] = urls
	}
	if len(record.Choices) != 0 {
		props["choices"] = record.Choices
	}
}

func putAction(props inertia.Props, key, target string) {
	if target != "" {
		props[key] = target
	}
}

func (h resourceHandler) collectionURL(r *web.Request) string {
	return panelweb.URL(panelweb.BasePath(r.Context()), h.base)
}

func (h resourceHandler) recordURL(r *web.Request, id string) string {
	return h.collectionURL(r) + "/" + url.PathEscape(id)
}

func (h resourceHandler) create(r *web.Request) *web.Response {
	mutation, invalid := h.readFormMutation(r, resource.Create)
	if invalid != nil {
		return invalid
	}

	record, err := h.resource.Create(r, mutation)
	if err != nil {
		return h.resourceError(r, err)
	}

	location := h.writeLocation(r, record)
	if managers, ok := h.managers(); ok && managers.HasManagers() &&
		record.CanUpdate && record.Values != nil && r.URL.Query().Get("continue") == "edit" {
		location = panelweb.ListLocation(h.recordURL(r, record.ID)+"/edit", h.formSelection(r))
	}
	return mutationSuccess(r, location, "Record created.", record)
}

func (h resourceHandler) update(r *web.Request) *web.Response {
	mutation, invalid := h.readFormMutation(r, resource.Update)
	if invalid != nil {
		return invalid
	}

	outcome, err := h.resource.UpdateWithOutcome(r, r.PathValue("id"), mutation)
	if err != nil {
		return h.resourceError(r, err)
	}

	if outcome.Changed {
		return mutationSuccess(r, h.writeLocation(r, outcome.Record), "Record updated.")
	}
	return mutationSuccess(r, h.listLocation(r), "")
}

func (h resourceHandler) writeLocation(r *web.Request, record resource.Record) string {
	if record.Values == nil {
		return panelweb.BasePath(r.Context())
	}
	return h.listLocation(r)
}

func (h resourceHandler) mutationPrecondition(mutation resource.Mutation) string {
	if h.resource.Definition().Snapshot && mutation.Revision == "" {
		return mutation.Snapshot
	}
	return mutation.Revision
}

func (h resourceHandler) delete(r *web.Request) *web.Response {
	mutation, err := panelweb.ReadJSON[resource.Mutation](r)
	if err != nil {
		return err
	}

	if len(mutation.Values) != 0 {
		return panelweb.CodedResponseError(r, http.StatusBadRequest, "delete_values", "A delete request cannot contain field values.")
	}

	if err := h.resource.Delete(r, r.PathValue("id"), h.mutationPrecondition(mutation)); err != nil {
		return h.resourceError(r, err)
	}

	if h.resource.Definition().SoftDelete {
		return mutationSuccess(r, h.listLocation(r), "Record moved to trash.")
	}
	return mutationSuccess(r, h.listLocation(r), "Record deleted.")
}

func (h resourceHandler) restore(r *web.Request) *web.Response {
	mutation, invalid := panelweb.ReadJSON[resource.Mutation](r)
	if invalid != nil {
		return invalid
	}
	if len(mutation.Values) != 0 {
		return panelweb.CodedResponseError(r, http.StatusBadRequest, "restore_values", "A restore request cannot contain field values.")
	}
	if err := h.resource.Restore(r, r.PathValue("id"), h.mutationPrecondition(mutation)); err != nil {
		return h.resourceError(r, err)
	}
	return mutationSuccess(r, h.collectionURL(r), "Record restored.")
}

func (h resourceHandler) restoreMany(r *web.Request) *web.Response {
	return h.transitionTrashMany(r, h.resource.RestoreMany,
		"The selection changed. No records were restored.", "Restored records: {count}.")
}

func (h resourceHandler) runAction(r *web.Request) *web.Response {
	actions, ok := h.actions()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	if _, ok := actions.RecordActionInfo(r.PathValue("action")); ok {
		return h.runRecordAction(r)
	}
	return h.resourceError(r, resource.ErrNotFound)
}

func (h resourceHandler) trashMany(r *web.Request) *web.Response {
	return h.transitionTrashMany(r, h.resource.TrashMany,
		"The selection changed. No records were moved to trash.", "Moved to trash: {count}.")
}

func (h resourceHandler) forceDelete(r *web.Request) *web.Response {
	fd, ok := h.resource.(laravelmodel.ForceDeletable)
	if !ok {
		return h.resourceError(r, resource.ErrForbidden)
	}
	mutation, invalid := panelweb.ReadJSON[resource.Mutation](r)
	if invalid != nil {
		return invalid
	}
	if len(mutation.Values) != 0 {
		return panelweb.CodedResponseError(r, http.StatusBadRequest, "delete_values", "A delete request cannot contain field values.")
	}
	if err := fd.ForceDelete(r, r.PathValue("id"), h.mutationPrecondition(mutation)); err != nil {
		return h.resourceError(r, err)
	}
	return mutationSuccess(r, h.collectionURL(r), "Record deleted permanently.")
}

func (h resourceHandler) forceDeleteMany(r *web.Request) *web.Response {
	fd, ok := h.resource.(laravelmodel.ForceDeletable)
	if !ok {
		return h.resourceError(r, resource.ErrForbidden)
	}
	return h.transitionTrashMany(r, fd.ForceDeleteMany,
		"The selection changed. No records were permanently deleted.", "Permanently deleted: {count}.")
}

func (h resourceHandler) transitionTrashMany(
	r *web.Request, transition func(context.Context, []resource.RevisionedID) error, conflictMessage, successMessage string,
) *web.Response {
	if err := h.resource.Authorize(r, resource.List); err != nil {
		return h.resourceError(r, err)
	}
	command, invalid := panelweb.ReadJSON[struct {
		Records []resource.RevisionedID `json:"records"`
	}](r)
	if invalid != nil {
		return invalid
	}
	if err := transition(r, command.Records); err != nil {
		var conflict *resource.ConflictError
		switch {
		case errors.Is(err, resource.ErrInvalidQuery):
			return panelweb.CodedResponseError(r, http.StatusBadRequest, "invalid_selection", "Select records from the current page.")
		case errors.As(err, &conflict):
			return panelweb.CodedResponseError(r, http.StatusConflict, "records_changed",
				conflictMessage)
		default:
			return h.resourceError(r, err)
		}
	}
	return web.JSON(map[string]any{
		"location":     h.collectionURL(r),
		"notification": panelweb.Notice(r, "success", successMessage, "{count}", strconv.Itoa(len(command.Records))),
	})
}

func (h resourceHandler) updateMany(r *web.Request) *web.Response {
	actions, ok := h.actions()
	if !ok {
		return h.resourceError(r, resource.ErrNotFound)
	}
	if err := h.resource.Authorize(r, resource.List); err != nil {
		return h.resourceError(r, err)
	}
	command, invalid := panelweb.ReadJSON[struct {
		Records []resource.RevisionedID `json:"records"`
	}](r)
	if invalid != nil {
		return invalid
	}
	if err := actions.UpdateMany(r, r.PathValue("action"), command.Records); err != nil {
		var conflict *resource.ConflictError
		switch {
		case errors.Is(err, resource.ErrInvalidQuery):
			return panelweb.CodedResponseError(r, http.StatusBadRequest, "invalid_selection", "Select valid records.")
		case errors.As(err, &conflict):
			return panelweb.CodedResponseError(r, http.StatusConflict, "records_changed",
				"The selection changed. No records were updated.")
		default:
			return h.resourceError(r, err)
		}
	}
	return mutationSuccess(r, h.collectionURL(r), "Selected records updated.")
}

func mutationSuccess(r *web.Request, target, message string, created ...resource.Record) *web.Response {
	var notice *panelweb.Notification
	if message != "" {
		notice = panelweb.Notice(r, "success", message)
	}
	if panelweb.IsInertiaForm(r) {
		return panelweb.RedirectForm(r, target, panelweb.FormResult{Success: true}, notice)
	}
	var recordID string
	if len(created) != 0 && created[0].Values != nil {
		recordID = created[0].ID
	}
	return web.JSON(struct {
		RecordID     string                 `json:"recordId,omitempty"`
		Location     string                 `json:"location"`
		Notification *panelweb.Notification `json:"notification,omitempty"`
	}{RecordID: recordID, Location: target, Notification: notice})
}

func (h resourceHandler) resourceError(r *web.Request, err error) *web.Response {
	var validation *resource.ValidationError
	var coded interface{ FieldErrorCodes() map[string]string }
	var conflict *resource.ConflictError
	switch {
	case errors.Is(err, rbac.ErrUnavailable):
		// A policy failure can wrap a validation error or a record conflict.
		// Its details are not authorized for the caller.
		return web.Abort(http.StatusServiceUnavailable)
	case errors.Is(err, laravelmodel.ErrDraftChanged):
		return panelweb.CodedResponseError(r, http.StatusConflict, "draft_changed", "This draft has changed. Reopen the form.")
	case errors.As(err, &validation):
		response := panelweb.MutationError{
			Message: panelweb.CheckFieldsMessage,
			Code:    panelweb.CheckFieldsCode,
			Errors:  validation.Fields,
		}
		if errors.As(err, &coded) {
			response.ErrorCodes = coded.FieldErrorCodes()
			response.Choices = h.wizardChoices(r, response.ErrorCodes)
		}
		notice := validationNotice(r, len(validation.Fields))
		// A delete or trash transition has no field to highlight. Return the one
		// safe reason so the user can resolve the constraint without leaving the list.
		if (r.Method == http.MethodDelete || isTrashTransitionPath(r.URL.Path)) && len(validation.Fields) == 1 {
			for _, message := range validation.Fields {
				if message != "" {
					notice = panelweb.Notice(r, "warning", message)
					response.Message, response.Code = notice.Message, ""
				}
			}
		}
		return h.mutationFailure(r, http.StatusUnprocessableEntity, response, notice)
	case errors.As(err, &conflict):
		h.fileLinks(r, &conflict.Current, false)
		response := panelweb.MutationError{
			Message: "This record changed since you opened it.",
			Code:    "record_changed",
			Record:  &conflict.Current,
		}
		message := response.Message
		if r.Method == http.MethodDelete && !panelweb.IsInertiaForm(r) {
			message = "The record changed. Review it before deleting."
		}
		return h.mutationFailure(r, http.StatusConflict, response, panelweb.Notice(r, "warning", message))
	case errors.Is(err, resource.ErrActionUnavailable):
		return panelweb.CodedResponseError(r, http.StatusConflict, "action_unavailable",
			"This action is no longer available. Refresh the list.")
	case errors.Is(err, resource.ErrForbidden):
		return panelweb.PanelRejection(r, http.StatusForbidden, "Access denied.")
	case errors.Is(err, resource.ErrNotFound):
		return panelweb.PanelRejection(r, http.StatusNotFound, "The record is no longer available.")
	case errors.Is(err, resource.ErrInvalidQuery):
		return panelweb.PanelRejection(r, http.StatusBadRequest, "Check the filters and page number.")
	default:
		return web.Fail(err)
	}
}

func isTrashTransitionPath(path string) bool {
	for _, suffix := range []string{"/restore", "/force", "/bulk-trash", "/bulk-restore", "/bulk-force-delete"} {
		if strings.HasSuffix(path, suffix) {
			return true
		}
	}
	return false
}

func (h resourceHandler) mutationFailure(
	r *web.Request, status int, failure panelweb.MutationError, notice *panelweb.Notification,
) *web.Response {
	if panelweb.IsInertiaForm(r) {
		target := h.collectionURL(r) + "/create"
		if r.Method != http.MethodPost {
			target = h.recordURL(r, r.PathValue("id")) + "/edit"
		}
		target = panelweb.ListLocation(target, h.formSelection(r))
		return panelweb.RedirectForm(r, target, panelweb.FormResult{MutationError: &failure}, notice)
	}
	failure.Notification = notice
	return web.JSON(failure).WithStatus(status)
}

func validationNotice(r *web.Request, count int) *panelweb.Notification {
	switch count {
	case 0:
		return panelweb.Notice(r, "warning", panelweb.CheckFieldsMessage)
	case 1:
		return panelweb.Notice(r, "warning", "Check the highlighted field.")
	default:
		return panelweb.Notice(r, "warning", "Check the highlighted fields ({count}).", "{count}", strconv.Itoa(count))
	}
}
