import{r as e}from"./rolldown-runtime-XKyaHtl9.js";import{t}from"./gallery-D8YnQmsI.js";import{I as n,L as r}from"./flint-core-DOGov3q6.js";import{h as i,s as a}from"./vendor-Dh_Dp0Te.js";import{n as o,r as s,t as c}from"./hooks-CgwGj6Sx.js";import{a as l,o as u,r as d}from"./primitives-DmMBmLj0.js";var f={title:`Controls`,target:`gallery-controls`,go:`// Declare fields on the resource. Custom pages compose their own header.
fields.Text("sku", "SKU", fields.Editable(), fields.Required())
// Declare title, uid and code as readable fields on this resource.
fields.Slug("slug", "Slug", fields.Editable(), fields.Required(),
    fields.SlugFrom("title", "uid", "code"), fields.SlugPrefix("/products/"))`,react:`// Import UI components from @assurrussa/flint-react.
// Pass the page's ShellProps to Shell once per custom page.
<Shell {...shell} title="Products">
  <PageHeader title="Products" hint="Catalog" back={back}>
    <Button loading={saving} onClick={save}>Save</Button>
  </PageHeader>
  <FormField label="SKU" id="sku" required error={error}>
    <Input id="sku" required value={sku} onChange={e => setSku(e.target.value)}
      aria-invalid={!!error} aria-describedby={error ? "sku-error" : undefined} />
  </FormField>
</Shell>`,vue:`<!-- Import UI components from @assurrussa/flint-vue. -->
<Shell v-bind="shell" title="Products">
  <PageHeader title="Products" hint="Catalog" :back="back">
    <Button :loading="saving" @click="save">Save</Button>
  </PageHeader>
  <FormField label="SKU" id="sku" required :error="error" v-slot="{ errorId }">
    <Input id="sku" required v-model="sku"
      :aria-invalid="!!error" :aria-describedby="errorId" />
  </FormField>
</Shell>`},p={title:`Data table`,target:`gallery-table`,go:`// Set Presentation.Grid on a resource. Use readable index field keys.
presentation.Grid = &resource.GridPresentation{
    SummaryFields: []string{"product", "stock"},
    Layout: resource.GridLayout{Density: "compact", StickyHeader: true},
}

// Optional commands for custom pages. Pass the current IDs and revisions.
// Handle each error and hide commands with a nil descriptor.
edit, err := flint.DescribeBatchEdit(r, "products", refs)
if err != nil { return nil, err }
action, err := flint.DescribeAction(r, "products", "publish", refs)
if err != nil { return nil, err }`,react:`// DataGrid and GridLayoutEditor come from @assurrussa/flint-react/datagrid.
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
</>`,vue:`<!-- Import DataGrid and GridLayoutEditor from @assurrussa/flint-vue/datagrid.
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
<RecordActionButton :action="action" :record-id="recordId" :on-refresh="reloadAction" />`},m={title:`Status and feedback`,target:`gallery-feedback`,go:`// Configure the built-in record surfaces and form tabs.
presentation := resource.Presentation{
    View: resource.Drawer, Edit: resource.Modal,
    Tabs: []resource.FormTab{{Key: "status", Title: "Status", Fields: []string{"status"}}},
}`,react:`// Drawer and Modal accept sm, md, lg, xl or full. The parent owns open.
<Panel title="Status">
  <Tabs items={items} activeKey={active} onChange={setActive}>
    {tab => <Badge tone="info">{tab.label}</Badge>}
  </Tabs>
  <Alert tone="success"><Icon name="check" /> Saved</Alert>
  <Drawer open={showDetails} size="lg" title="Details" onClose={closeDetails}>
    {details}
  </Drawer>
  <Modal open={confirming} size="sm" title="Remove item?" onClose={cancel}
    actions={<Button variant="danger" onClick={remove}>Remove</Button>}>
    {itemName}
  </Modal>
</Panel>`,vue:`<!-- Drawer and Modal accept sm, md, lg, xl or full. The parent owns open. -->
<Panel title="Status">
  <Tabs :items="items" v-model="active" v-slot="{ item }">
    <Badge tone="info">{{ item.label }}</Badge>
  </Tabs>
  <Alert tone="success"><Icon name="check" /> Saved</Alert>
  <Drawer :open="showDetails" size="lg" title="Details" @close="closeDetails">
    {{ details }}
  </Drawer>
  <Modal :open="confirming" size="sm" title="Remove item?" @close="cancel">
    {{ itemName }}
    <template #actions><Button variant="danger" @click="remove">Remove</Button></template>
  </Modal>
</Panel>`},h={title:`Field options`,target:`gallery-tools`,go:`// Use a field for fixed choices.
fields.Select("status", "Status", choices, fields.Editable())

// Tree is a relation option. The scope controls which nodes can be loaded.
flint.BelongsTo[Category, Category](
    "parent", "Parent category", "parent", visibleCategories,
    func(c Category) string { return c.Name },
    fields.Editable(), fields.Tree("parent_id", fields.TreeSearchColumn("name")),
)`,react:`// A source may be a URL or a loader. Pass choices for preselected labels.
<>
  <Select aria-label="Status"><option>Ready</option></Select>
  <Checkbox checked={active} onChange={toggle}>Active</Checkbox>
  <ChoicePicker id="tags" label="Tags" multiple maxItems={5}
    source={tagSource} choices={tags} value={tagIds} onChange={setTagIds} />
  <TreePicker id="parent" label="Parent category" nullable
    source={treeSource} value={parentId} onChange={setParentId} />
  <Tooltip text="Reload choices">{id =>
    <IconButton icon="refresh" label="Reload" aria-describedby={id} onClick={reload} />
  }</Tooltip>
</>`,vue:`<!-- A source may be a URL or a loader. Pass choices for preselected labels. -->
<Select v-model="status" aria-label="Status"><option>Ready</option></Select>
<Checkbox v-model="active">Active</Checkbox>
<ChoicePicker id="tags" label="Tags" multiple :max-items="5"
  :source="tagSource" :choices="tags" v-model="tagIds" />
<TreePicker id="parent" label="Parent category" nullable
  :source="treeSource" v-model="parentId" />
<Tooltip text="Reload choices" v-slot="{ id }">
  <IconButton icon="refresh" label="Reload" :aria-describedby="id" @click="reload" />
</Tooltip>`};function g(e){return[{key:`info`,label:e(`Information`)},{key:`success`,label:e(`Success`)},{key:`warning`,label:e(`Warning`)}]}var _={title:`Stock adjustment`,target:`gallery-stock`,go:`// Resolve both mutation URLs for the current request.
preview := flint.PanelMutationURL(r, "/ui-gallery/stock/preview")
apply := flint.PanelMutationURL(r, "/ui-gallery/stock/apply")`,react:`// Only enable idempotent retries if the server deduplicates request IDs.
const { state, preview, confirm } = useCommandEditor({ quantity: 1 }, transport)
useDraftGuard(state.dirty || state.busy)
return state.confirmation
  ? <Button loading={state.busy} onClick={() => confirm()}>Apply {state.confirmation.summary}</Button>
  : <Button disabled={!state.canPreview || state.applied} onClick={() => preview()}>Preview</Button>`,vue:`<script setup lang="ts">
// The transport supplies preview and apply callbacks.
const { state, preview, confirm } = useCommandEditor({ quantity: 1 }, transport)
useDraftGuard(() => state.value.dirty || state.value.busy)
<\/script>
<template>
  <Button v-if="state.confirmation" :loading="state.busy" @click="confirm()">
    Apply {{ state.confirmation.summary }}
  </Button>
  <Button v-else :disabled="!state.canPreview || state.applied" @click="preview()">Preview</Button>
</template>`},v={title:`Contact details`,target:`gallery-contact`,go:`// Declare an independent section in an EditLayout tab.
contact := resource.FormSection{Key: "contact", Title: "Contact",
    Fields: []string{"name"}, SaveIndependently: true}

// A custom page can request the authorized SectionForm and controls.
forms, err := flint.EditSections(r, "customers", id, "contact")
if err != nil { return nil, err }

// For staff profiles, declare fields on the profile editor instead.
jobTitle := flint.ProfileField{Key: "job_title", Label: "Job title"}`,react:`// SectionEditor renders a SectionForm. A plain descriptor also needs fields.
<>
  <SectionEditor section={forms.contact} saveLabel="Save contact" onSaved={refresh} />
  {/* A controlled staff profile has its own submission and editable field keys. */}
  <ProfileForm fields={fields} values={values} editableKeys={editableKeys}
    errors={errors} onChange={changeProfile} onSubmit={saveProfile}>
    <Button type="submit">Save profile</Button>
  </ProfileForm>
</>`,vue:`<!-- SectionEditor renders a SectionForm. A plain descriptor also needs fields. -->
<SectionEditor :section="forms.contact" save-label="Save contact" @saved="refresh" />
<!-- A controlled staff profile has its own submission and editable field keys. -->
<ProfileForm :fields="fields" :values="values" :editable-keys="editableKeys"
  :errors="errors" @change="changeProfile" @submit="saveProfile">
  <Button type="submit">Save profile</Button>
</ProfileForm>`},y={title:`Delivery instructions`,target:`gallery-delivery`,go:`delivery := resource.FormSection{Key: "delivery", Title: "Delivery",
    Fields: []string{"instructions"}, SaveIndependently: true}`,react:`// For a custom layout, provide your own load and save callbacks.
const delivery = useSectionEditor(section, { load, save })
useDraftGuard(delivery.state.dirty || delivery.state.saving)`,vue:`<script setup lang="ts">
// For a custom layout, provide your own load and save callbacks.
const delivery = useSectionEditor(section, { load, save })
useDraftGuard(() => delivery.state.value.dirty || delivery.state.value.saving)
<\/script>`},b={title:`HTML`,target:`gallery-html-title`,go:`// Validate submitted HTML against the application's policy.
fields.HTML("annotation", "HTML", fields.Editable(), fields.Required())`,react:`<HtmlEditor id="note" label="HTML" value={html} change={setHtml} required disabled={saving} />`,vue:`<HtmlEditor id="note" label="HTML" :value="html" @change="html = $event" required :disabled="saving" />`},x={title:`Formatted text`,target:`gallery-body-title`,go:`// The compact preset is the default. Article tools include tables and code.
fields.RichText("body", "Message", fields.Editable(), fields.WithRichTextPreset(resource.RichTextArticle))

// This file uses a registered profile. Galleries need a saved, versioned
// parent and a versioned attachment resource with its own private file field.
fields.FileFromProfile("photo", "Photo", "images", fields.Editable())
fields.Gallery("gallery", "Photos", resource.GalleryUpload{
    Resource: "product-photos", ParentField: "product", FileField: "file",
    SortColumn: "sort_order", MaxItems: 12,
}, fields.Editable())`,react:`// Use the authorized field config and GalleryState from the server.
// The host handles file selection. GalleryEditor owns its separate save.
<>
  <span id="body-label">Message</span>
  <RichTextEditor id="body" preset="article" value={body} onChange={setBody} />
  <FileUpload id="photo" label="Photo" config={config} onSelect={selectFile} />
  <GalleryEditor id="gallery" label="Photos" gallery={gallery} onSaved={setGallery} />
</>`,vue:`<!-- Use the authorized field config and GalleryState from the server.
     The host handles file selection. GalleryEditor owns its separate save. -->
<span id="body-label">Message</span>
<RichTextEditor id="body" preset="article" v-model="body" />
<FileUpload id="photo" label="Photo" :config="config" @select="selectFile" />
<GalleryEditor id="gallery" label="Photos" :gallery="gallery" @saved="setGallery" />`};function S(e){return[f,p,...e?[_]:[],v,y,b,x,h,m]}var C=[{label:`Go`,key:`go`},{label:`React`,key:`react`},{label:`Vue`,key:`vue`}],w=e(i(),1);function T(e){return{async preview({values:t,signal:n}){let{response:i,data:a}=await r(e.preview,{method:`POST`,body:t,signal:n});return{status:i.status,data:a}},async apply({values:t,signal:n,requestId:i,version:a}){let{response:o,data:s}=await r(e.apply,{method:`POST`,body:{...t,requestId:i,version:a},signal:n});return{status:o.status,data:s}}}}var E=a();function D({routes:e,quantity:t,apply:r}){let{t:i}=n(),{state:a,setValue:s,preview:f,confirm:p}=c({quantity:25},T(e)),m=Number(a.values.quantity),h=(0,w.useRef)(null),g=a.errors.quantity;o(a.dirty||a.busy),(0,w.useEffect)(()=>{a.applied&&r(m)},[a.applied,m,r]),(0,w.useEffect)(()=>{g&&h.current?.focus()},[g]);function _(){s(`quantity`,m),requestAnimationFrame(()=>h.current?.focus())}return(0,E.jsxs)(`form`,{className:`flint-panel flint-section flint-gallery-stock`,"aria-labelledby":`gallery-stock`,onSubmit:e=>{e.preventDefault(),f()},children:[(0,E.jsxs)(`div`,{children:[(0,E.jsx)(`h2`,{id:`gallery-stock`,children:i(`Stock adjustment`)}),(0,E.jsx)(`p`,{id:`gallery-current`,children:`${i(`Desk lamp`)} · LT-002 · ${i(`In stock`)} · ${t}`})]}),(0,E.jsxs)(`div`,{className:`flint-gallery-adjust`,children:[(0,E.jsx)(l,{id:`gallery-quantity`,label:i(`New quantity`),error:g&&i(g),children:(0,E.jsx)(`input`,{id:`gallery-quantity`,ref:h,type:`number`,value:m,disabled:a.locked||a.applied,"aria-invalid":!!g,"aria-describedby":g?`gallery-quantity-error`:`gallery-current`,onChange:e=>s(`quantity`,Number(e.target.value))})}),a.applied?(0,E.jsx)(`p`,{role:`status`,children:i(`Sample table updated.`)}):(0,E.jsx)(d,{type:`submit`,"aria-haspopup":`dialog`,loading:a.busy,disabled:!a.canPreview,children:i(`Preview change`)})]}),a.message&&!g&&(0,E.jsx)(`p`,{className:`flint-alert`,role:`alert`,children:i(a.message)}),(0,E.jsx)(u,{title:i(`Confirm stock adjustment`),open:!!a.confirmation,onClose:_,actions:(0,E.jsxs)(E.Fragment,{children:[(0,E.jsx)(d,{variant:`secondary`,onClick:_,children:i(`Cancel`)}),(0,E.jsx)(d,{onClick:()=>void p(),children:i(`Apply change`)})]}),children:(0,E.jsx)(`p`,{children:a.confirmation?.summary})})]})}function O(e,t,n){let r=1,i=t,a=()=>({values:{value:i},version:String(r)});return{initial:{key:e,saveUrl:``,snapshot:`1`,values:{value:i}},options:{async load(){return{status:200,data:a()}},async save(e){if(await new Promise(e=>setTimeout(e,300)),e.version!==String(r))return{status:409,data:a()};let t=String(e.values.value??``).trim();return t?(i=t,r++,{status:200,data:a()}):{status:422,data:{errors:{value:n}}}}},simulateChange(){i=t+` · `+ ++r}}}function k({name:e,label:t,initial:r}){let{t:i}=n(),[a]=(0,w.useState)(()=>O(e,r,i(`This field is required.`))),{state:c,setValue:l,save:u,load:f,resolveConflict:p}=s(a.initial,a.options),m=(0,w.useRef)(null);o(c.dirty||c.saving),(0,w.useEffect)(()=>{(c.conflict||c.errors.value)&&m.current?.focus()},[c.conflict,c.errors.value]);function h(e){p(e),m.current?.focus()}return(0,E.jsxs)(`form`,{className:`flint-panel flint-section`,"aria-label":t,onSubmit:e=>{e.preventDefault(),u()},children:[(0,E.jsx)(`h2`,{children:t}),(0,E.jsxs)(`div`,{className:`flint-field`,children:[(0,E.jsx)(`label`,{htmlFor:e,children:i(`Draft`)}),(0,E.jsx)(`input`,{id:e,ref:m,value:String(c.values.value),readOnly:c.stopped,onChange:e=>l(`value`,e.target.value),"aria-invalid":!!c.errors.value,"aria-describedby":c.errors.value?e+`-error`:c.conflict?e+`-conflict`:void 0}),c.errors.value&&(0,E.jsx)(`p`,{className:`flint-field-error`,role:`alert`,id:e+`-error`,children:c.errors.value})]}),(0,E.jsx)(`p`,{className:`flint-gallery-saved`,role:`status`,children:`${i(`Saved value`)} · ${String(c.section.values.value)}`}),c.message&&!c.errors.value&&(0,E.jsx)(`p`,{role:`alert`,children:i(c.message)}),(0,E.jsxs)(`div`,{className:`flint-gallery-buttons`,children:[(0,E.jsx)(d,{type:`submit`,loading:c.saving,disabled:!c.canSave,children:i(`Save`)}),(0,E.jsx)(d,{variant:`secondary`,loading:c.loading,disabled:c.stopped||c.saving||c.dirty,onClick:()=>void f(),children:i(`Reload`)}),(0,E.jsx)(d,{variant:`secondary`,disabled:!c.canSave,onClick:()=>{a.simulateChange(),u()},children:i(`Simulate conflict`)})]}),c.conflict&&(0,E.jsxs)(`div`,{className:`flint-alert`,"data-tone":`warning`,role:`alert`,children:[(0,E.jsxs)(`div`,{id:e+`-conflict`,children:[(0,E.jsx)(`strong`,{children:i(`Section changed`)}),` · `,i(`Current value`),` · `,String(c.conflict.values.value)]}),(0,E.jsxs)(`div`,{className:`flint-gallery-buttons`,children:[(0,E.jsx)(d,{onClick:()=>h(!0),children:i(`Keep my draft`)}),(0,E.jsx)(d,{variant:`secondary`,onClick:()=>h(!1),children:i(`Use current value`)})]})]})]})}export{t as GalleryPage,S as a,g as i,D as n,C as r,k as t};