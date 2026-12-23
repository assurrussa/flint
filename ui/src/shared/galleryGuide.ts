// These examples are plain text, never evaluated as templates or user HTML.
// Keep the code grouped under the existing live demos and their anchor IDs.
const controls = {
  title: 'Controls', target: 'gallery-controls',
  go: `// Declare fields on the resource. Custom pages compose their own header.
fields.Text("sku", "SKU", fields.Editable(), fields.Required())
// Declare title, uid and code as readable fields on this resource.
fields.Slug("slug", "Slug", fields.Editable(), fields.Required(),
    fields.SlugFrom("title", "uid", "code"), fields.SlugPrefix("/products/"))`,
  react: `// Import UI components from @assurrussa/flint-react.
// Pass the page's ShellProps to Shell once per custom page.
<Shell {...shell} title="Products">
  <PageHeader title="Products" hint="Catalog" back={back}>
    <Button loading={saving} onClick={save}>Save</Button>
  </PageHeader>
  <FormField label="SKU" id="sku" required error={error}>
    <Input id="sku" required value={sku} onChange={e => setSku(e.target.value)}
      aria-invalid={!!error} aria-describedby={error ? "sku-error" : undefined} />
  </FormField>
</Shell>`,
  vue: `<!-- Import UI components from @assurrussa/flint-vue. -->
<Shell v-bind="shell" title="Products">
  <PageHeader title="Products" hint="Catalog" :back="back">
    <Button :loading="saving" @click="save">Save</Button>
  </PageHeader>
  <FormField label="SKU" id="sku" required :error="error" v-slot="{ errorId }">
    <Input id="sku" required v-model="sku"
      :aria-invalid="!!error" :aria-describedby="errorId" />
  </FormField>
</Shell>`,
}

const table = {
  title: 'Data table', target: 'gallery-table',
  go: `// Set Presentation.Grid on a resource. Use readable index field keys.
presentation.Grid = &resource.GridPresentation{
    SummaryFields: []string{"product", "stock"},
    Layout: resource.GridLayout{Density: "compact", StickyHeader: true},
}

// Optional commands for custom pages. Pass the current IDs and revisions.
// Handle each error and hide commands with a nil descriptor.
edit, err := flint.DescribeBatchEdit(r, "products", refs)
if err != nil { return nil, err }
action, err := flint.DescribeAction(r, "products", "publish", refs)
if err != nil { return nil, err }`,
  react: `// DataGrid and GridLayoutEditor come from @assurrussa/flint-react/datagrid.
// Omit narrowMode and onNarrowModeChange to keep the choice local.
<>
  <GridLayoutEditor columns={columns} layout={layout} onLayoutChange={setLayout} />
  <DataGrid columns={columns} rows={rows} emptyLabel="No products"
    layout={layout} onLayoutChange={setLayout} sort={sort} onSort={setSort}
    summaryFields={["product", "stock"]} narrowMode={mode} onNarrowModeChange={setMode} />
  {/* Optional panel components use the main SDK entry point.
      Keep selectedIds fixed during editing. Empty IDs target all eligible rows.
      Refresh callbacks return updated descriptors. */}
  {edit && selectedIds.length > 0 && <BatchEditor edit={edit} rows={rows}
    selectedIds={selectedIds} onRefresh={reloadBatch} />}
  <RecordActionButton action={action} recordId={recordId} onRefresh={reloadAction} />
</>`,
  vue: `<!-- Import DataGrid and GridLayoutEditor from @assurrussa/flint-vue/datagrid.
     Omit narrow-mode and on-narrow-mode-change for a local choice. -->
<GridLayoutEditor :columns="columns" :layout="layout" :on-layout-change="setLayout" />
<DataGrid :columns="columns" :rows="rows" empty-label="No products"
  :layout="layout" :on-layout-change="setLayout" :sort="sort" :on-sort="setSort"
  :summary-fields="['product', 'stock']" :narrow-mode="mode" :on-narrow-mode-change="setMode" />
<!-- Optional panel components use the main SDK entry point.
     Keep selectedIds fixed during editing. Empty IDs target all eligible rows.
     Refresh callbacks return updated descriptors. -->
<BatchEditor v-if="edit && selectedIds.length" :edit="edit" :rows="rows"
  :selected-ids="selectedIds" :on-refresh="reloadBatch" />
<RecordActionButton :action="action" :record-id="recordId" :on-refresh="reloadAction" />`,
}

const status = {
  title: 'Status and feedback', target: 'gallery-feedback',
  go: `// Configure the built-in record surfaces and form tabs.
presentation := resource.Presentation{
    View: resource.Drawer, Edit: resource.Modal,
    Tabs: []resource.FormTab{{Key: "status", Title: "Status", Fields: []string{"status"}}},
}`,
  react: `// Drawer and Modal accept sm, md, lg, xl or full. The parent owns open.
<Panel title="Status">
  <Tabs items={items} activeKey={active} onChange={setActive}>
    {tab => <Badge tone="info">{tab.label}</Badge>}
  </Tabs>
  <Alert tone="success"><Icon name="check" /> Saved</Alert>
  <MetricCard label="Orders" value={42} delta="+8%" deltaTone="success" />
  <Chart type="area" series={series} />
  <Card title="Summary" description="Live metrics">
    <Stack gap="sm">
      <Columns cols={2}>
        <DescriptionList items={[{ label: 'Region', value: 'eu-central' }]} />
        <Popover label="Filters"><span>Active</span></Popover>
      </Columns>
      <DropdownMenu label="More" items={menuItems} />
      <RowActions label="Row actions"><button type="button">Archive</button></RowActions>
      <EmptyState title="Nothing queued" icon="package" />
      <Skeleton lines={3} />
    </Stack>
  </Card>
  <Drawer open={showDetails} size="lg" title="Details" onClose={closeDetails}>
    {details}
  </Drawer>
  <Modal open={confirming} size="sm" title="Remove item?" onClose={cancel}
    actions={<Button variant="danger" onClick={remove}>Remove</Button>}>
    {itemName}
  </Modal>
</Panel>`,
  vue: `<!-- Drawer and Modal accept sm, md, lg, xl or full. The parent owns open. -->
<Panel title="Status">
  <Tabs :items="items" v-model="active" v-slot="{ item }">
    <Badge tone="info">{{ item.label }}</Badge>
  </Tabs>
  <Alert tone="success"><Icon name="check" /> Saved</Alert>
  <MetricCard label="Orders" :value="42" delta="+8%" delta-tone="success" />
  <Chart type="area" :series="series" />
  <Card title="Summary" description="Live metrics">
    <Stack gap="sm">
      <Columns :cols="2">
        <DescriptionList :items="[{ label: 'Region', value: 'eu-central' }]" />
        <Popover label="Filters"><span>Active</span></Popover>
      </Columns>
      <DropdownMenu label="More" :items="menuItems" />
      <RowActions label="Row actions"><button type="button">Archive</button></RowActions>
      <EmptyState title="Nothing queued" icon="package" />
      <Skeleton :lines="3" />
    </Stack>
  </Card>
  <Drawer :open="showDetails" size="lg" title="Details" @close="closeDetails">
    {{ details }}
  </Drawer>
  <Modal :open="confirming" size="sm" title="Remove item?" @close="cancel">
    {{ itemName }}
    <template #actions><Button variant="danger" @click="remove">Remove</Button></template>
  </Modal>
</Panel>`,
}

const tools = {
  title: 'Field options', target: 'gallery-tools',
  go: `// Use a field for fixed choices.
fields.Select("status", "Status", choices, fields.Editable())
fields.MultiSelect("services", "Services", choices, fields.Editable(), fields.LocalChoices())
fields.Rating("quality", "Quality rating", fields.Editable(), fields.Confirm())
fields.Textarea("summary", "Summary", fields.Editable(), fields.Placeholder("Short description"),
    fields.MaxLength(300, fields.SoftLimit), fields.Counter(), fields.Tooltip("Shown in the catalog"))

// Structured and rich field helpers.
fields.Color("brand_color", "Brand color", fields.Editable())
fields.KeyValue("metadata", "Metadata", fields.Editable(), fields.KeyValueMaxPairs(20))
fields.Tags("keywords", "Keywords", fields.Editable(), fields.TagsMaxItems(10))
fields.Markdown("notes", "Release notes", fields.Editable())
fields.Code("config", "Config", fields.Editable(), fields.CodeLanguage("json"))

// Tree is a relation option. The scope controls which nodes can be loaded.
flint.BelongsTo[Category, Category](
    "parent", "Parent category", "parent", visibleCategories,
    func(c Category) string { return c.Name },
    fields.Editable(), fields.Tree("parent_id", fields.TreeSearchColumn("name")),
)`,
  react: `// A source may be a URL or a loader. Pass choices for preselected labels.
<>
  <Select aria-label="Status"><option>Ready</option></Select>
  <Checkbox checked={active} onChange={toggle}>Active</Checkbox>
  <Rating label="Quality rating" value={rating} confirm onChange={setRating} />
  <ChoicePicker id="tags" label="Tags" multiple maxItems={5}
    source={tagSource} choices={tags} value={tagIds} onChange={setTagIds} />
  <TreePicker id="parent" label="Parent category" nullable
    source={treeSource} value={parentId} onChange={setParentId} />
  <Tooltip text="Reload choices">{id =>
    <IconButton icon="refresh" label="Reload" aria-describedby={id} onClick={reload} />
  }</Tooltip>
</>`,
  vue: `<!-- A source may be a URL or a loader. Pass choices for preselected labels. -->
<Select v-model="status" aria-label="Status"><option>Ready</option></Select>
<Checkbox v-model="active">Active</Checkbox>
<Rating label="Quality rating" :value="rating" confirm @change="rating = $event" />
<ChoicePicker id="tags" label="Tags" multiple :max-items="5"
  :source="tagSource" :choices="tags" v-model="tagIds" />
<TreePicker id="parent" label="Parent category" nullable
  :source="treeSource" v-model="parentId" />
<Tooltip text="Reload choices" v-slot="{ id }">
  <IconButton icon="refresh" label="Reload" :aria-describedby="id" @click="reload" />
</Tooltip>`,
}

export function feedbackExamples(t: (key: string) => string) {
  return [
    { key: 'info', label: t('Information') },
    { key: 'success', label: t('Success') },
    { key: 'warning', label: t('Warning') },
  ] as const
}

const command = {
  title: 'Stock adjustment', target: 'gallery-stock',
  go: `// Resolve both mutation URLs for the current request.
preview := flint.PanelMutationURL(r, "/ui-gallery/stock/preview")
apply := flint.PanelMutationURL(r, "/ui-gallery/stock/apply")`,
  react: `// Only enable idempotent retries if the server deduplicates request IDs.
const { state, preview, confirm } = useCommandEditor({ quantity: 1 }, transport)
useDraftGuard(state.dirty || state.busy)
return state.confirmation
  ? <Button loading={state.busy} onClick={() => confirm()}>Apply {state.confirmation.summary}</Button>
  : <Button disabled={!state.canPreview || state.applied} onClick={() => preview()}>Preview</Button>`,
  vue: `<script setup lang="ts">
// The transport supplies preview and apply callbacks.
const { state, preview, confirm } = useCommandEditor({ quantity: 1 }, transport)
useDraftGuard(() => state.value.dirty || state.value.busy)
</script>
<template>
  <Button v-if="state.confirmation" :loading="state.busy" @click="confirm()">
    Apply {{ state.confirmation.summary }}
  </Button>
  <Button v-else :disabled="!state.canPreview || state.applied" @click="preview()">Preview</Button>
</template>`,
}

const contact = {
  title: 'Contact details', target: 'gallery-contact',
  go: `// Declare an independent section in an EditLayout tab.
contact := resource.FormSection{Key: "contact", Title: "Contact",
    Fields: []string{"name"}, SaveIndependently: true}

// A custom page can request the authorized SectionForm and controls.
forms, err := flint.EditSections(r, "customers", id, "contact")
if err != nil { return nil, err }

// For staff profiles, declare fields on the profile editor instead.
jobTitle := flint.ProfileField{Key: "job_title", Label: "Job title"}`,
  react: `// SectionEditor renders a SectionForm. A plain descriptor also needs fields.
<>
  <SectionEditor section={forms.contact} saveLabel="Save contact" onSaved={refresh} />
  {/* A controlled staff profile has its own submission and editable field keys. */}
  <ProfileForm fields={fields} values={values} editableKeys={editableKeys}
    errors={errors} onChange={changeProfile} onSubmit={saveProfile}>
    <Button type="submit">Save profile</Button>
  </ProfileForm>
</>`,
  vue: `<!-- SectionEditor renders a SectionForm. A plain descriptor also needs fields. -->
<SectionEditor :section="forms.contact" save-label="Save contact" @saved="refresh" />
<!-- A controlled staff profile has its own submission and editable field keys. -->
<ProfileForm :fields="fields" :values="values" :editable-keys="editableKeys"
  :errors="errors" @change="changeProfile" @submit="saveProfile">
  <Button type="submit">Save profile</Button>
</ProfileForm>`,
}

const delivery = {
  title: 'Delivery instructions', target: 'gallery-delivery',
  go: `delivery := resource.FormSection{Key: "delivery", Title: "Delivery",
    Fields: []string{"instructions"}, SaveIndependently: true}`,
  react: `// For a custom layout, provide your own load and save callbacks.
const delivery = useSectionEditor(section, { load, save })
useDraftGuard(delivery.state.dirty || delivery.state.saving)`,
  vue: `<script setup lang="ts">
// For a custom layout, provide your own load and save callbacks.
const delivery = useSectionEditor(section, { load, save })
useDraftGuard(() => delivery.state.value.dirty || delivery.state.value.saving)
</script>`,
}

const html = {
  title: 'HTML', target: 'gallery-html-title',
  go: `// Validate submitted HTML against the application's policy.
fields.HTML("annotation", "HTML", fields.Editable(), fields.Required())`,
  react: '<HtmlEditor id="note" label="HTML" value={html} change={setHtml} required disabled={saving} />',
  vue: '<HtmlEditor id="note" label="HTML" :value="html" @change="html = $event" required :disabled="saving" />',
}

const rich = {
  title: 'Formatted text', target: 'gallery-body-title',
  go: `// The compact preset is the default. Article tools include tables and code.
fields.RichText("body", "Message", fields.Editable(), fields.WithRichTextPreset(resource.RichTextArticle))

// This file uses a registered profile. Galleries need a saved, versioned
// parent and a versioned attachment resource with its own private file field.
fields.FileFromProfile("photo", "Photo", "images", fields.Editable())
fields.Gallery("gallery", "Photos", resource.GalleryUpload{
    Resource: "product-photos", ParentField: "product", FileField: "file",
    SortColumn: "sort_order", MaxItems: 12,
}, fields.Editable())`,
  react: `// Use the authorized field config and GalleryState from the server.
// The host handles file selection. GalleryEditor owns its separate save.
<>
  <span id="body-label">Message</span>
  <RichTextEditor id="body" preset="article" value={body} onChange={setBody} />
  <FieldRenderer field={titleField} value={title} onChange={setTitle} />
  <MarkdownEditor id="notes" value={notes} disabled={false} onChange={setNotes} />
  <CodeEditor id="snippet" language="json" value={snippet} disabled={false} onChange={setSnippet} />
  <ColorField id="brand" value={brandColor} disabled={false} onChange={setBrandColor} />
  <TagsField id="tags" field={tagsField} value={tags} disabled={false} onChange={setTags} />
  <KeyValueField id="meta" field={metaField} value={meta} disabled={false} onChange={setMeta} />
  <JSONRepeaterField id="items" field={itemsField} value={items} disabled={false} onChange={setItems} />
  <FileUpload id="photo" label="Photo" config={config} onSelect={selectFile} />
  <GalleryEditor id="gallery" label="Photos" gallery={gallery} onSaved={setGallery} />
</>`,
  vue: `<!-- Use the authorized field config and GalleryState from the server.
     The host handles file selection. GalleryEditor owns its separate save. -->
<span id="body-label">Message</span>
<RichTextEditor id="body" preset="article" v-model="body" />
<FieldRenderer :field="titleField" v-model="title" />
<MarkdownEditor id="notes" v-model="notes" :disabled="false" />
<CodeEditor id="snippet" language="json" v-model="snippet" :disabled="false" />
<ColorField id="brand" v-model="brandColor" :disabled="false" />
<TagsField id="tags" :field="tagsField" v-model="tags" :disabled="false" />
<KeyValueField id="meta" :field="metaField" v-model="meta" :disabled="false" />
<JSONRepeaterField id="items" :field="itemsField" v-model="items" :disabled="false" />
<FileUpload id="photo" label="Photo" :config="config" @select="selectFile" />
<GalleryEditor id="gallery" label="Photos" :gallery="gallery" @saved="setGallery" />`,
}

export function galleryGuide(hasCommand: boolean) {
  return [controls, table, ...(hasCommand ? [command] : []), contact, delivery, html, rich, tools, status]
}

export const exampleLanguages = [
  { label: 'Go', key: 'go' }, { label: 'React', key: 'react' }, { label: 'Vue', key: 'vue' },
] as const
