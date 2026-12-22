const __vite__mapDeps=(i,m=__vite__mapDeps,d=(m.f||(m.f=["assets/exampleCatalog-CILgCgY2.js","assets/rolldown-runtime-XKyaHtl9.js","assets/vendor-Dh_Dp0Te.js","assets/primitives-L5zP6C5D.js","assets/flint-core-BcxhFyjf.js","assets/flint-document-DJrkdcba.js","assets/editorGuard-C2ZPLL1N.js","assets/gridLocale-DbVapJlH.js","assets/datagrid-Cfy1ON7c.js","assets/disclosure-CwX4jcmq.js","assets/inbox-r0lzRq7v.js","assets/RichTextField-C-IcYleK.js","assets/fileField-BmFPp83G.js","assets/tusRealtime-SttFeBY5.js","assets/Controls-CQXvM_wM.js","assets/BatchEditor-wT2M0DPJ.js","assets/gridValue-D6zn43HY.js","assets/list-N8zE6Nm6.js","assets/formRules-D_gMcEgj.js","assets/visit-DYAFhnPC.js","assets/hooks-BMD8GtOT.js","assets/sectionEditor-BMIAmP42.js","assets/ChoicePicker-D9J8pFlk.js","assets/choiceSearch-Wi5BXE2q.js","assets/Form-BtYn9_U7.js","assets/GalleryEditor-Dz23iLqg.js","assets/EditorField-CvvKFaoN.js","assets/ProfileForm-CgluBL94.js","assets/Rating-CfkDtTnS.js","assets/ActionDialog-CHrTpywU.js","assets/presentation-CXD2aM_6.js","assets/gridViews-C6FSym1v.js","assets/toolbarFocus-B7BuYiFW.js","assets/InlineSection-BYbPTcni.js","assets/SectionConflict-CHEV7wjT.js","assets/TableScroll-C6vryBGc.js"])))=>i.map(i=>d[i]);
import{r as e}from"./rolldown-runtime-XKyaHtl9.js";import{t}from"./gallery-DMKoNOHL.js";import{Q as n,Z as r,p as i}from"./flint-core-BcxhFyjf.js";import{h as a,s as o}from"./vendor-Dh_Dp0Te.js";import{n as s,r as c,t as l}from"./hooks-BMD8GtOT.js";import{c as u,d,o as f,r as p,s as m}from"./primitives-L5zP6C5D.js";import{i as h}from"./Controls-CQXvM_wM.js";import{l as g}from"./flint-document-DJrkdcba.js";var _={title:`Controls`,target:`gallery-controls`,go:`// Declare fields on the resource. Custom pages compose their own header.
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
</Shell>`},v={title:`Data table`,target:`gallery-table`,go:`// Set Presentation.Grid on a resource. Use readable index field keys.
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
<RecordActionButton :action="action" :record-id="recordId" :on-refresh="reloadAction" />`},y={title:`Status and feedback`,target:`gallery-feedback`,go:`// Configure the built-in record surfaces and form tabs.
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
</Panel>`},b={title:`Field options`,target:`gallery-tools`,go:`// Use a field for fixed choices.
fields.Select("status", "Status", choices, fields.Editable())
fields.MultiSelect("services", "Services", choices, fields.Editable(), fields.LocalChoices())
fields.Rating("quality", "Quality rating", fields.Editable(), fields.Confirm())
fields.Textarea("summary", "Summary", fields.Editable(), fields.Placeholder("Short description"),
    fields.MaxLength(300, fields.SoftLimit), fields.Counter(), fields.Tooltip("Shown in the catalog"))

// Tree is a relation option. The scope controls which nodes can be loaded.
flint.BelongsTo[Category, Category](
    "parent", "Parent category", "parent", visibleCategories,
    func(c Category) string { return c.Name },
    fields.Editable(), fields.Tree("parent_id", fields.TreeSearchColumn("name")),
)`,react:`// A source may be a URL or a loader. Pass choices for preselected labels.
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
</>`,vue:`<!-- A source may be a URL or a loader. Pass choices for preselected labels. -->
<Select v-model="status" aria-label="Status"><option>Ready</option></Select>
<Checkbox v-model="active">Active</Checkbox>
<Rating label="Quality rating" :value="rating" confirm @change="rating = $event" />
<ChoicePicker id="tags" label="Tags" multiple :max-items="5"
  :source="tagSource" :choices="tags" v-model="tagIds" />
<TreePicker id="parent" label="Parent category" nullable
  :source="treeSource" v-model="parentId" />
<Tooltip text="Reload choices" v-slot="{ id }">
  <IconButton icon="refresh" label="Reload" :aria-describedby="id" @click="reload" />
</Tooltip>`};function x(e){return[{key:`info`,label:e(`Information`)},{key:`success`,label:e(`Success`)},{key:`warning`,label:e(`Warning`)}]}var S={title:`Stock adjustment`,target:`gallery-stock`,go:`// Resolve both mutation URLs for the current request.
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
</template>`},C={title:`Contact details`,target:`gallery-contact`,go:`// Declare an independent section in an EditLayout tab.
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
</ProfileForm>`},w={title:`Delivery instructions`,target:`gallery-delivery`,go:`delivery := resource.FormSection{Key: "delivery", Title: "Delivery",
    Fields: []string{"instructions"}, SaveIndependently: true}`,react:`// For a custom layout, provide your own load and save callbacks.
const delivery = useSectionEditor(section, { load, save })
useDraftGuard(delivery.state.dirty || delivery.state.saving)`,vue:`<script setup lang="ts">
// For a custom layout, provide your own load and save callbacks.
const delivery = useSectionEditor(section, { load, save })
useDraftGuard(() => delivery.state.value.dirty || delivery.state.value.saving)
<\/script>`},T={title:`HTML`,target:`gallery-html-title`,go:`// Validate submitted HTML against the application's policy.
fields.HTML("annotation", "HTML", fields.Editable(), fields.Required())`,react:`<HtmlEditor id="note" label="HTML" value={html} change={setHtml} required disabled={saving} />`,vue:`<HtmlEditor id="note" label="HTML" :value="html" @change="html = $event" required :disabled="saving" />`},E={title:`Formatted text`,target:`gallery-body-title`,go:`// The compact preset is the default. Article tools include tables and code.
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
<GalleryEditor id="gallery" label="Photos" :gallery="gallery" @saved="setGallery" />`};function D(e){return[_,v,...e?[S]:[],C,w,T,E,b,y]}var O=[{label:`Go`,key:`go`},{label:`React`,key:`react`},{label:`Vue`,key:`vue`}],k=e(a(),1);function A(e){return{async preview({values:t,signal:r}){let{response:i,data:a}=await n(e.preview,{method:`POST`,body:t,signal:r});return{status:i.status,data:a}},async apply({values:t,signal:r,requestId:i,version:a}){let{response:o,data:s}=await n(e.apply,{method:`POST`,body:{...t,requestId:i,version:a},signal:r});return{status:o.status,data:s}}}}var j=o();function M({routes:e,quantity:t,apply:n}){let{t:i}=r(),{state:a,setValue:o,preview:c,confirm:u}=l({quantity:25},A(e)),d=Number(a.values.quantity),h=(0,k.useRef)(null),g=a.errors.quantity;s(a.dirty||a.busy),(0,k.useEffect)(()=>{a.applied&&n(d)},[a.applied,d,n]),(0,k.useEffect)(()=>{g&&h.current?.focus()},[g]);function _(){o(`quantity`,d),requestAnimationFrame(()=>h.current?.focus())}return(0,j.jsxs)(`form`,{className:`flint-panel flint-section flint-gallery-stock`,"aria-labelledby":`gallery-stock`,onSubmit:e=>{e.preventDefault(),c()},children:[(0,j.jsxs)(`div`,{children:[(0,j.jsx)(`h2`,{id:`gallery-stock`,children:i(`Stock adjustment`)}),(0,j.jsx)(`p`,{id:`gallery-current`,children:`${i(`Desk lamp`)} · LT-002 · ${i(`In stock`)} · ${t}`})]}),(0,j.jsxs)(`div`,{className:`flint-gallery-adjust`,children:[(0,j.jsx)(f,{id:`gallery-quantity`,label:i(`New quantity`),error:g&&i(g),children:(0,j.jsx)(`input`,{id:`gallery-quantity`,ref:h,type:`number`,value:d,disabled:a.locked||a.applied,"aria-invalid":!!g,"aria-describedby":g?`gallery-quantity-error`:`gallery-current`,onChange:e=>o(`quantity`,Number(e.target.value))})}),a.applied?(0,j.jsx)(`p`,{role:`status`,children:i(`Sample table updated.`)}):(0,j.jsx)(p,{type:`submit`,"aria-haspopup":`dialog`,loading:a.busy,disabled:!a.canPreview,children:i(`Preview change`)})]}),a.message&&!g&&(0,j.jsx)(`p`,{className:`flint-alert`,role:`alert`,children:i(a.message)}),(0,j.jsx)(m,{title:i(`Confirm stock adjustment`),open:!!a.confirmation,onClose:_,actions:(0,j.jsxs)(j.Fragment,{children:[(0,j.jsx)(p,{variant:`secondary`,onClick:_,children:i(`Cancel`)}),(0,j.jsx)(p,{onClick:()=>void u(),children:i(`Apply change`)})]}),children:(0,j.jsx)(`p`,{children:a.confirmation?.summary})})]})}function N(e,t,n){let r=1,i=t,a=()=>({values:{value:i},version:String(r)});return{initial:{key:e,saveUrl:``,snapshot:`1`,values:{value:i}},options:{async load(){return{status:200,data:a()}},async save(e){if(await new Promise(e=>setTimeout(e,300)),e.version!==String(r))return{status:409,data:a()};let t=String(e.values.value??``).trim();return t?(i=t,r++,{status:200,data:a()}):{status:422,data:{errors:{value:n}}}}},simulateChange(){i=t+` · `+ ++r}}}function P({name:e,label:t,initial:n}){let{t:i}=r(),[a]=(0,k.useState)(()=>N(e,n,i(`This field is required.`))),{state:o,setValue:l,save:u,load:d,resolveConflict:f}=c(a.initial,a.options),m=(0,k.useRef)(null);s(o.dirty||o.saving),(0,k.useEffect)(()=>{(o.conflict||o.errors.value)&&m.current?.focus()},[o.conflict,o.errors.value]);function h(e){f(e),m.current?.focus()}return(0,j.jsxs)(`form`,{className:`flint-panel flint-section`,"aria-label":t,onSubmit:e=>{e.preventDefault(),u()},children:[(0,j.jsx)(`h2`,{children:t}),(0,j.jsxs)(`div`,{className:`flint-field`,children:[(0,j.jsx)(`label`,{htmlFor:e,children:i(`Draft`)}),(0,j.jsx)(`input`,{id:e,ref:m,value:String(o.values.value),readOnly:o.stopped,onChange:e=>l(`value`,e.target.value),"aria-invalid":!!o.errors.value,"aria-describedby":o.errors.value?e+`-error`:o.conflict?e+`-conflict`:void 0}),o.errors.value&&(0,j.jsx)(`p`,{className:`flint-field-error`,role:`alert`,id:e+`-error`,children:o.errors.value})]}),(0,j.jsx)(`p`,{className:`flint-gallery-saved`,role:`status`,children:`${i(`Saved value`)} · ${String(o.section.values.value)}`}),o.message&&!o.errors.value&&(0,j.jsx)(`p`,{role:`alert`,children:i(o.message)}),(0,j.jsxs)(`div`,{className:`flint-gallery-buttons`,children:[(0,j.jsx)(p,{type:`submit`,loading:o.saving,disabled:!o.canSave,children:i(`Save`)}),(0,j.jsx)(p,{variant:`secondary`,loading:o.loading,disabled:o.stopped||o.saving||o.dirty,onClick:()=>void d(),children:i(`Reload`)}),(0,j.jsx)(p,{variant:`secondary`,disabled:!o.canSave,onClick:()=>{a.simulateChange(),u()},children:i(`Simulate conflict`)})]}),o.conflict&&(0,j.jsxs)(`div`,{className:`flint-alert`,"data-tone":`warning`,role:`alert`,children:[(0,j.jsxs)(`div`,{id:e+`-conflict`,children:[(0,j.jsx)(`strong`,{children:i(`Section changed`)}),` · `,i(`Current value`),` · `,String(o.conflict.values.value)]}),(0,j.jsxs)(`div`,{className:`flint-gallery-buttons`,children:[(0,j.jsx)(p,{onClick:()=>h(!0),children:i(`Keep my draft`)}),(0,j.jsx)(p,{variant:`secondary`,onClick:()=>h(!1),children:i(`Use current value`)})]})]})]})}var F=`import { useState } from 'react'
import { Button } from '@assurrussa/flint-react'

export default function Example() {
  const [drafts, setDrafts] = useState(1)
  return (
    <Button icon="plus" onClick={() => setDrafts(drafts + 1)}>
      Add draft ({drafts})
    </Button>
  )
}
`,I=`<script setup lang="ts">
import { ref } from 'vue'
import { Button } from '@assurrussa/flint-vue'

const drafts = ref(1)
<\/script>

<template>
  <Button icon="plus" @click="drafts++">Add draft ({{ drafts }})</Button>
</template>
`,L=Object.keys({"./examples/Alert.tsx":0,"./examples/Badge.tsx":0,"./examples/BatchEditor.tsx":0,"./examples/Button.tsx":0,"./examples/Checkbox.tsx":0,"./examples/ChoicePicker.tsx":0,"./examples/DataGrid.tsx":0,"./examples/Drawer.tsx":0,"./examples/FileUpload.tsx":0,"./examples/Form.tsx":0,"./examples/FormField.tsx":0,"./examples/GalleryEditor.tsx":0,"./examples/GridLayoutEditor.tsx":0,"./examples/HtmlEditor.tsx":0,"./examples/Icon.tsx":0,"./examples/IconButton.tsx":0,"./examples/Input.tsx":0,"./examples/Modal.tsx":0,"./examples/PageHeader.tsx":0,"./examples/Panel.tsx":0,"./examples/ProfileForm.tsx":0,"./examples/Rating.tsx":0,"./examples/RecordActionButton.tsx":0,"./examples/RichTextEditor.tsx":0,"./examples/SectionEditor.tsx":0,"./examples/Select.tsx":0,"./examples/SelectionForm.tsx":0,"./examples/Shell.tsx":0,"./examples/Tabs.tsx":0,"./examples/Tooltip.tsx":0,"./examples/TreePicker.tsx":0,"./examples/Wizard.tsx":0}).map(e=>e.slice(11,-4)).sort(),R=Object.assign({"./examples/Button.tsx":F,"./examples/Button.vue":I}),z=[{key:`React`,label:`React`},{key:`Vue`,label:`Vue`}];function B(e){return e===`Form`||e===`Wizard`||e===`DataGrid`}function V(e,t,n,r){let i=`./examples/`+e+(t===`React`?`.tsx`:`.vue`),a=R[i]??r?.[i]??``;if(!n||!B(e))return a;let o=`@assurrussa/flint-`+t.toLowerCase();return a.replaceAll(o+`/`,o+`-components/`)}function H(e,t){if(e!==`Button`)return t();let n,r,i=requestAnimationFrame(()=>{typeof requestIdleCallback==`function`?n=requestIdleCallback(t,{timeout:1500}):r=window.setTimeout(t,0)});return()=>{cancelAnimationFrame(i),n!==void 0&&cancelIdleCallback(n),clearTimeout(r)}}async function U(e){let t=e.textContent;try{return await navigator.clipboard.writeText(t),`Code copied`}catch{if(!e.isConnected||e.textContent!==t)return``;e.focus();let n=document.createRange();n.selectNodeContents(e);let r=window.getSelection();return r?.removeAllRanges(),r?.addRange(n),`Code selected. Copy it from the page.`}}function W(){let[e,t]=(0,k.useState)(1);return(0,j.jsxs)(p,{icon:`plus`,onClick:()=>t(e+1),children:[`Add draft (`,e,`)`]})}function G({name:e,select:t,openShell:n}){let{t:i}=r(),[a,o]=(0,k.useState)(0),[s,c]=(0,k.useState)(``),[l,u]=(0,k.useState)(`panel`),[f,m]=(0,k.useState)(`React`),_=(0,k.useRef)(null),[v,y]=(0,k.useState)(),[b,x]=(0,k.useState)(!1);(0,k.useEffect)(()=>{if(!(v||b))return H(e,()=>{g(()=>import(`./exampleCatalog-CILgCgY2.js`).then(y,()=>x(!0)),__vite__mapDeps([0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31,32,33,34,35]))})},[e,v,b]);let S=e===`Button`?W:v?.previews[`../shared/examples/`+e+`.tsx`];async function C(){let e=_.current;if(!e)return;let t=await U(e);e===_.current&&c(t)}return(0,j.jsxs)(`section`,{className:`flint-panel flint-section flint-examples`,"aria-labelledby":`gallery-components`,children:[(0,j.jsxs)(`header`,{children:[(0,j.jsx)(`h2`,{id:`gallery-components`,children:i(`Explore components`)}),(0,j.jsx)(h,{value:e,"aria-label":i(`Select a component`),onChange:e=>{t(e.currentTarget.value),c(``)},children:L.map(e=>(0,j.jsx)(`option`,{children:e},e))})]}),S?(0,j.jsxs)(`div`,{className:`flint-example-workspace`,children:[(0,j.jsxs)(`section`,{"aria-labelledby":`example-preview`,children:[(0,j.jsxs)(`header`,{children:[(0,j.jsx)(`h3`,{id:`example-preview`,children:i(`Live preview`)}),e!==`Shell`&&(0,j.jsx)(p,{variant:`secondary`,icon:`refresh`,onClick:()=>o(e=>e+1),children:i(`Reset preview`)})]}),(0,j.jsx)(`div`,{className:`flint-example-preview`,"data-example":e,children:e===`Shell`?(0,j.jsx)(p,{onClick:n,children:i(`Preview full page`)}):(0,j.jsx)(S,{},e+a)})]}),(0,j.jsxs)(`section`,{className:`flint-example-source`,"aria-label":i(`Example code`),children:[B(e)&&(0,j.jsxs)(h,{"aria-label":i(`Example package`),value:l,onChange:e=>{u(e.currentTarget.value),c(``)},children:[(0,j.jsx)(`option`,{value:`panel`,children:i(`Panel SDK`)}),(0,j.jsx)(`option`,{value:`standalone`,children:i(`Standalone components`)})]}),(0,j.jsx)(d,{items:z,activeKey:f,label:i(`Example language`),onChange:e=>{m(e),c(``)},children:t=>(0,j.jsx)(`pre`,{ref:_,tabIndex:0,children:(0,j.jsx)(`code`,{children:V(e,t.key,l===`standalone`,v?.sources)})},e+t.key+l)}),(0,j.jsxs)(`footer`,{children:[(0,j.jsx)(`span`,{role:`status`,children:s&&i(s)}),(0,j.jsx)(p,{variant:`secondary`,onClick:()=>void C(),children:i(`Copy code`)})]})]})]}):(0,j.jsx)(`p`,{role:`status`,children:i(b?`Could not load the examples. Reload the page.`:`Loading…`)})]})}function K({shell:e,onBack:t}){return(0,j.jsx)(i,{...e,title:`Newsroom`,children:(0,j.jsx)(u,{title:`Newsroom`,children:(0,j.jsx)(p,{onClick:t,children:`Back to gallery`})})})}export{t as GalleryPage,O as a,M as i,G as n,x as o,P as r,D as s,K as t};