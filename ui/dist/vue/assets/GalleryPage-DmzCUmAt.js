const __vite__mapDeps=(i,m=__vite__mapDeps,d=(m.f||(m.f=["assets/exampleCatalog-Dv-s835f.js","assets/vendor-YIy5nkIs.js","assets/rolldown-runtime-XKyaHtl9.js","assets/flint-core-jxa__OZ9.js","assets/flint-document-DJrkdcba.js","assets/gridLocale-DA-uacjn.js","assets/editorGuard-Cgi1YpdR.js","assets/datagrid-D5hqAu-1.js","assets/disclosure-CwX4jcmq.js","assets/navigation-DRwsYFtV.js","assets/BatchEditor-DMkseIG9.js","assets/gridValue-MybFAmbp.js","assets/list-DQp_z-yi.js","assets/formRules-3r_IzVxT.js","assets/visit-DYAFhnPC.js","assets/composables-BYW62lf0.js","assets/sectionEditor-CO_91g9-.js","assets/ChoicePicker-D2p0M88y.js","assets/choiceSearch-DmalCmPw.js","assets/Rating-BhEwGQ-Z.js","assets/tusRealtime-SttFeBY5.js","assets/fileField-Dl2CLRx-.js","assets/SelectionForm-tDE_absf.js","assets/Input-Dul75o8W.js","assets/GalleryEditor-C-G37f8K.js","assets/ProfileForm-Dzi-U_Dp.js","assets/ActionDialog-C-PGgTqe.js","assets/presentation-CWMvOCPw.js","assets/toolbarFocus-B7BuYiFW.js","assets/WizardActions-DLISu0q_.js","assets/TableScroll-Bmpz2i8w.js"])))=>i.map(i=>d[i]);
import{t as e}from"./gallery-DLQAit-z.js";import{C as t,F as n,I as r,K as i,L as a,O as o,Q as s,S as c,T as l,U as u,V as d,W as f,Y as p,at as m,h,j as g,k as _,lt as v,nt as y,ot as b,p as x,pt as S,tt as C,v as w,w as T,x as E,y as D}from"./vendor-YIy5nkIs.js";import{A as O,M as k,_ as A,a as ee,c as j,j as M,p as te,s as N,u as P}from"./flint-core-jxa__OZ9.js";import{n as F,r as ne,t as I}from"./composables-BYW62lf0.js";import{l as L}from"./flint-document-DJrkdcba.js";var R={title:`Controls`,target:`gallery-controls`,go:`// Declare fields on the resource. Custom pages compose their own header.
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
</Shell>`},z={title:`Data table`,target:`gallery-table`,go:`// Set Presentation.Grid on a resource. Use readable index field keys.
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
<RecordActionButton :action="action" :record-id="recordId" :on-refresh="reloadAction" />`},B={title:`Status and feedback`,target:`gallery-feedback`,go:`// Configure the built-in record surfaces and form tabs.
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
</Panel>`},V={title:`Field options`,target:`gallery-tools`,go:`// Use a field for fixed choices.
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
</Tooltip>`};function H(e){return[{key:`info`,label:e(`Information`)},{key:`success`,label:e(`Success`)},{key:`warning`,label:e(`Warning`)}]}var U={title:`Stock adjustment`,target:`gallery-stock`,go:`// Resolve both mutation URLs for the current request.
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
</template>`},W={title:`Contact details`,target:`gallery-contact`,go:`// Declare an independent section in an EditLayout tab.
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
</ProfileForm>`},G={title:`Delivery instructions`,target:`gallery-delivery`,go:`delivery := resource.FormSection{Key: "delivery", Title: "Delivery",
    Fields: []string{"instructions"}, SaveIndependently: true}`,react:`// For a custom layout, provide your own load and save callbacks.
const delivery = useSectionEditor(section, { load, save })
useDraftGuard(delivery.state.dirty || delivery.state.saving)`,vue:`<script setup lang="ts">
// For a custom layout, provide your own load and save callbacks.
const delivery = useSectionEditor(section, { load, save })
useDraftGuard(() => delivery.state.value.dirty || delivery.state.value.saving)
<\/script>`},K={title:`HTML`,target:`gallery-html-title`,go:`// Validate submitted HTML against the application's policy.
fields.HTML("annotation", "HTML", fields.Editable(), fields.Required())`,react:`<HtmlEditor id="note" label="HTML" value={html} change={setHtml} required disabled={saving} />`,vue:`<HtmlEditor id="note" label="HTML" :value="html" @change="html = $event" required :disabled="saving" />`},q={title:`Formatted text`,target:`gallery-body-title`,go:`// The compact preset is the default. Article tools include tables and code.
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
<GalleryEditor id="gallery" label="Photos" :gallery="gallery" @saved="setGallery" />`};function J(e){return[R,z,...e?[U]:[],W,G,K,q,V,B]}var Y=[{label:`Go`,key:`go`},{label:`React`,key:`react`},{label:`Vue`,key:`vue`}],X=g({__name:`Select`,props:{modelValue:{},modelModifiers:{}},emits:[`update:modelValue`],setup(e){let t=p(e,`modelValue`);return(e,n)=>y((d(),l(`select`,{"onUpdate:modelValue":n[0]||=e=>t.value=e,class:`flint-select`},[f(e.$slots,`default`)],512)),[[h,t.value]])}}),Z=[`aria-label`,`title`],re=g({__name:`IconButton`,props:{icon:{},label:{}},setup(e){return(t,n)=>(d(),l(`button`,{type:`button`,class:`flint-icon-button`,"aria-label":e.label,title:e.label},[_(O,{name:e.icon},null,8,[`name`])],8,Z))}}),ie={class:`flint-checkbox`},ae=g({inheritAttrs:!1,__name:`Checkbox`,props:{modelValue:{type:Boolean},modelModifiers:{}},emits:[`update:modelValue`],setup(e){let t=p(e,`modelValue`);return(e,n)=>(d(),l(`label`,ie,[y(c(`input`,r(e.$attrs,{"onUpdate:modelValue":n[0]||=e=>t.value=e,type:`checkbox`}),null,16),[[x,t.value]]),f(e.$slots,`default`)]))}});function oe(e){return{async preview({values:t,signal:n}){let{response:r,data:i}=await k(e.preview,{method:`POST`,body:t,signal:n});return{status:r.status,data:i}},async apply({values:t,signal:n,requestId:r,version:i}){let{response:a,data:o}=await k(e.apply,{method:`POST`,body:{...t,requestId:r,version:i},signal:n});return{status:a.status,data:o}}}}var se={id:`gallery-stock`},ce={id:`gallery-current`},le={class:`flint-gallery-adjust`},ue=[`value`,`disabled`,`aria-invalid`,`aria-describedby`],de={key:0,role:`status`},fe={key:0,class:`flint-alert`,role:`alert`},pe=g({__name:`GalleryCommand`,props:{routes:{},quantity:{}},emits:[`apply`],setup(e,{emit:n}){let r=e,i=n,{t:u}=M(),{state:f,setValue:p,preview:h,confirm:g}=I({quantity:25},oe(r.routes)),y=E(()=>Number(f.value.values.quantity)),b=m(),x=E(()=>f.value.errors.quantity);F(()=>f.value.dirty||f.value.busy),s(()=>f.value.applied,e=>{e&&i(`apply`,y.value)}),s(x,e=>{e&&b.value?.focus()},{flush:`post`});async function D(){p(`quantity`,y.value),await a(),b.value?.focus()}return(n,r)=>(d(),l(`form`,{class:`flint-panel flint-section flint-gallery-stock`,"aria-labelledby":`gallery-stock`,onSubmit:r[1]||=w((...e)=>v(h)&&v(h)(...e),[`prevent`])},[c(`div`,null,[c(`h2`,se,S(v(u)(`Stock adjustment`)),1),c(`p`,ce,S(v(u)(`Desk lamp`))+` · LT-002 · `+S(v(u)(`In stock`))+` · `+S(e.quantity),1)]),c(`div`,le,[_(j,{id:`gallery-quantity`,label:v(u)(`New quantity`),error:x.value&&v(u)(x.value)},{default:C(()=>[c(`input`,{id:`gallery-quantity`,ref_key:`input`,ref:b,type:`number`,value:y.value,disabled:v(f).locked||v(f).applied,"aria-invalid":!!x.value,"aria-describedby":x.value?`gallery-quantity-error`:`gallery-current`,onInput:r[0]||=e=>v(p)(`quantity`,Number(e.target.value))},null,40,ue)]),_:1},8,[`label`,`error`]),v(f).applied?(d(),l(`p`,de,S(v(u)(`Sample table updated.`)),1)):(d(),t(P,{key:1,type:`submit`,"aria-haspopup":`dialog`,loading:v(f).busy,disabled:!v(f).canPreview},{default:C(()=>[o(S(v(u)(`Preview change`)),1)]),_:1},8,[`loading`,`disabled`]))]),v(f).message&&!x.value?(d(),l(`p`,fe,S(v(u)(v(f).message)),1)):T(``,!0),_(te,{title:v(u)(`Confirm stock adjustment`),open:!!v(f).confirmation,onClose:D},{actions:C(()=>[_(P,{variant:`secondary`,onClick:D},{default:C(()=>[o(S(v(u)(`Cancel`)),1)]),_:1}),_(P,{onClick:v(g)},{default:C(()=>[o(S(v(u)(`Apply change`)),1)]),_:1},8,[`onClick`])]),default:C(()=>[c(`p`,null,S(v(f).confirmation?.summary),1)]),_:1},8,[`title`,`open`])],32))}});function me(e,t,n){let r=1,i=t,a=()=>({values:{value:i},version:String(r)});return{initial:{key:e,saveUrl:``,snapshot:`1`,values:{value:i}},options:{async load(){return{status:200,data:a()}},async save(e){if(await new Promise(e=>setTimeout(e,300)),e.version!==String(r))return{status:409,data:a()};let t=String(e.values.value??``).trim();return t?(i=t,r++,{status:200,data:a()}):{status:422,data:{errors:{value:n}}}}},simulateChange(){i=t+` · `+ ++r}}}var he=[`aria-label`],ge={class:`flint-field`},_e=[`for`],ve=[`id`,`value`,`readonly`,`aria-invalid`,`aria-describedby`],ye=[`id`],be={class:`flint-gallery-saved`,role:`status`},xe={key:0,role:`alert`},Se={class:`flint-gallery-buttons`},Ce={key:1,class:`flint-alert`,"data-tone":`warning`,role:`alert`},we=[`id`],Te={class:`flint-gallery-buttons`},Ee=g({__name:`GallerySection`,props:{name:{},label:{},initial:{}},setup(e){let t=e,{t:n}=M(),r=me(t.name,t.initial,n(`This field is required.`)),{state:i,setValue:a,save:u,load:f,resolveConflict:p}=ne(r.initial,r.options),h=m();F(()=>i.value.dirty||i.value.saving),s(()=>i.value.conflict||i.value.errors.value,e=>{e&&h.value?.focus()},{flush:`post`});function g(e){p(e),h.value?.focus()}return(t,s)=>(d(),l(`form`,{class:`flint-panel flint-section`,"aria-label":e.label,onSubmit:s[4]||=w((...e)=>v(u)&&v(u)(...e),[`prevent`])},[c(`h2`,null,S(e.label),1),c(`div`,ge,[c(`label`,{for:e.name},S(v(n)(`Draft`)),9,_e),c(`input`,{id:e.name,ref_key:`input`,ref:h,value:String(v(i).values.value),readonly:v(i).stopped,onInput:s[0]||=e=>v(a)(`value`,e.target.value),"aria-invalid":!!v(i).errors.value,"aria-describedby":v(i).errors.value?e.name+`-error`:v(i).conflict?e.name+`-conflict`:void 0},null,40,ve),v(i).errors.value?(d(),l(`p`,{key:0,class:`flint-field-error`,role:`alert`,id:e.name+`-error`},S(v(i).errors.value),9,ye)):T(``,!0)]),c(`p`,be,S(v(n)(`Saved value`))+` · `+S(v(i).section.values.value),1),v(i).message&&!v(i).errors.value?(d(),l(`p`,xe,S(v(n)(v(i).message)),1)):T(``,!0),c(`div`,Se,[_(P,{type:`submit`,loading:v(i).saving,disabled:!v(i).canSave},{default:C(()=>[o(S(v(n)(`Save`)),1)]),_:1},8,[`loading`,`disabled`]),_(P,{variant:`secondary`,loading:v(i).loading,disabled:v(i).stopped||v(i).saving||v(i).dirty,onClick:v(f)},{default:C(()=>[o(S(v(n)(`Reload`)),1)]),_:1},8,[`loading`,`disabled`,`onClick`]),_(P,{variant:`secondary`,disabled:!v(i).canSave,onClick:s[1]||=e=>{v(r).simulateChange(),v(u)()}},{default:C(()=>[o(S(v(n)(`Simulate conflict`)),1)]),_:1},8,[`disabled`])]),v(i).conflict?(d(),l(`div`,Ce,[c(`div`,{id:e.name+`-conflict`},[c(`strong`,null,S(v(n)(`Section changed`)),1),o(` · `+S(v(n)(`Current value`))+` · `+S(v(i).conflict.values.value),1)],8,we),c(`div`,Te,[_(P,{onClick:s[2]||=e=>g(!0)},{default:C(()=>[o(S(v(n)(`Keep my draft`)),1)]),_:1}),_(P,{variant:`secondary`,onClick:s[3]||=e=>g(!1)},{default:C(()=>[o(S(v(n)(`Use current value`)),1)]),_:1})])])):T(``,!0)],40,he))}}),De=`import { useState } from 'react'
import { Button } from '@assurrussa/flint-react'

export default function Example() {
  const [drafts, setDrafts] = useState(1)
  return (
    <Button icon="plus" onClick={() => setDrafts(drafts + 1)}>
      Add draft ({drafts})
    </Button>
  )
}
`,Oe=`<script setup lang="ts">
import { ref } from 'vue'
import { Button } from '@assurrussa/flint-vue'

const drafts = ref(1)
<\/script>

<template>
  <Button icon="plus" @click="drafts++">Add draft ({{ drafts }})</Button>
</template>
`,ke=Object.keys({"./examples/Alert.tsx":0,"./examples/Badge.tsx":0,"./examples/BatchEditor.tsx":0,"./examples/Button.tsx":0,"./examples/Checkbox.tsx":0,"./examples/ChoicePicker.tsx":0,"./examples/DataGrid.tsx":0,"./examples/Drawer.tsx":0,"./examples/FileUpload.tsx":0,"./examples/Form.tsx":0,"./examples/FormField.tsx":0,"./examples/GalleryEditor.tsx":0,"./examples/GridLayoutEditor.tsx":0,"./examples/HtmlEditor.tsx":0,"./examples/Icon.tsx":0,"./examples/IconButton.tsx":0,"./examples/Input.tsx":0,"./examples/Modal.tsx":0,"./examples/PageHeader.tsx":0,"./examples/Panel.tsx":0,"./examples/ProfileForm.tsx":0,"./examples/Rating.tsx":0,"./examples/RecordActionButton.tsx":0,"./examples/RichTextEditor.tsx":0,"./examples/SectionEditor.tsx":0,"./examples/Select.tsx":0,"./examples/SelectionForm.tsx":0,"./examples/Shell.tsx":0,"./examples/Tabs.tsx":0,"./examples/Tooltip.tsx":0,"./examples/TreePicker.tsx":0,"./examples/Wizard.tsx":0}).map(e=>e.slice(11,-4)).sort(),Ae=Object.assign({"./examples/Button.tsx":De,"./examples/Button.vue":Oe}),je=[{key:`React`,label:`React`},{key:`Vue`,label:`Vue`}];function Q(e){return e===`Form`||e===`Wizard`||e===`DataGrid`}function Me(e,t,n,r){let i=`./examples/`+e+(t===`React`?`.tsx`:`.vue`),a=Ae[i]??r?.[i]??``;if(!n||!Q(e))return a;let o=`@assurrussa/flint-`+t.toLowerCase();return a.replaceAll(o+`/`,o+`-components/`)}function Ne(e,t){if(e!==`Button`)return t();let n,r,i=requestAnimationFrame(()=>{typeof requestIdleCallback==`function`?n=requestIdleCallback(t,{timeout:1500}):r=window.setTimeout(t,0)});return()=>{cancelAnimationFrame(i),n!==void 0&&cancelIdleCallback(n),clearTimeout(r)}}async function Pe(e){let t=e.textContent;try{return await navigator.clipboard.writeText(t),`Code copied`}catch{if(!e.isConnected||e.textContent!==t)return``;e.focus();let n=document.createRange();n.selectNodeContents(e);let r=window.getSelection();return r?.removeAllRanges(),r?.addRange(n),`Code selected. Copy it from the page.`}}var Fe=g({__name:`Button`,setup(e){let n=m(1);return(e,r)=>(d(),t(v(P),{icon:`plus`,onClick:r[0]||=e=>n.value++},{default:C(()=>[o(`Add draft (`+S(n.value)+`)`,1)]),_:1}))}}),Ie={class:`flint-panel flint-section flint-examples`,"aria-labelledby":`gallery-components`},Le={id:`gallery-components`},$={key:0,role:`status`},Re={key:1,class:`flint-example-workspace`},ze={"aria-labelledby":`example-preview`},Be={id:`example-preview`},Ve=[`data-example`],He=[`aria-label`],Ue={value:`panel`},We={value:`standalone`},Ge={role:`status`},Ke=g({__name:`ComponentExamples`,props:{modelValue:{required:!0},modelModifiers:{}},emits:n([`openShell`],[`update:modelValue`]),setup(e,{emit:n}){let r=p(e,`modelValue`),a=n,{t:f}=M(),h=m(0),g=m(``),y=m(`panel`),x=m(`Vue`),w=m(),O=b(),k=m(!1);s(r,(e,t,n)=>{if(O.value||k.value)return;let r=Ne(e,()=>{L(()=>import(`./exampleCatalog-Dv-s835f.js`).then(e=>{O.value=e},()=>{k.value=!0}),__vite__mapDeps([0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30]))});r&&n(r)},{immediate:!0});let A=E(()=>r.value===`Button`?Fe:O.value?.previews[`../shared/examples/`+r.value+`.vue`]);async function j(){let e=w.value;if(!e)return;let t=await Pe(e);e===w.value&&(g.value=t)}return(e,n)=>(d(),l(`section`,Ie,[c(`header`,null,[c(`h2`,Le,S(v(f)(`Explore components`)),1),_(X,{modelValue:r.value,"onUpdate:modelValue":n[0]||=e=>r.value=e,"aria-label":v(f)(`Select a component`),onChange:n[1]||=e=>g.value=``},{default:C(()=>[(d(!0),l(D,null,u(v(ke),e=>(d(),l(`option`,{key:e},S(e),1))),128))]),_:1},8,[`modelValue`,`aria-label`])]),A.value?(d(),l(`div`,Re,[c(`section`,ze,[c(`header`,null,[c(`h3`,Be,S(v(f)(`Live preview`)),1),r.value===`Shell`?T(``,!0):(d(),t(P,{key:0,variant:`secondary`,icon:`refresh`,onClick:n[2]||=e=>h.value++},{default:C(()=>[o(S(v(f)(`Reset preview`)),1)]),_:1}))]),c(`div`,{class:`flint-example-preview`,"data-example":r.value},[r.value===`Shell`?(d(),t(P,{key:0,onClick:n[3]||=e=>a(`openShell`)},{default:C(()=>[o(S(v(f)(`Preview full page`)),1)]),_:1})):(d(),t(i(A.value),{key:r.value+h.value}))],8,Ve)]),c(`section`,{class:`flint-example-source`,"aria-label":v(f)(`Example code`)},[v(Q)(r.value)?(d(),t(X,{key:0,modelValue:y.value,"onUpdate:modelValue":n[4]||=e=>y.value=e,"aria-label":v(f)(`Example package`),onChange:n[5]||=e=>g.value=``},{default:C(()=>[c(`option`,Ue,S(v(f)(`Panel SDK`)),1),c(`option`,We,S(v(f)(`Standalone components`)),1)]),_:1},8,[`modelValue`,`aria-label`])):T(``,!0),_(ee,{modelValue:x.value,"onUpdate:modelValue":n[6]||=e=>x.value=e,items:v(je),label:v(f)(`Example language`),onChange:n[7]||=e=>g.value=``},{default:C(({item:e})=>[(d(),l(`pre`,{key:r.value+e.key+y.value,ref_key:`code`,ref:w,tabindex:`0`},[c(`code`,null,S(v(Me)(r.value,e.key,y.value===`standalone`,O.value?.sources)),1)]))]),_:1},8,[`modelValue`,`items`,`label`]),c(`footer`,null,[c(`span`,Ge,S(g.value&&v(f)(g.value)),1),_(P,{variant:`secondary`,onClick:j},{default:C(()=>[o(S(v(f)(`Copy code`)),1)]),_:1})])],8,He)])):(d(),l(`p`,$,S(v(f)(k.value?`Could not load the examples. Reload the page.`:`Loading…`)),1))]))}}),qe=g({__name:`Shell`,props:{shell:{},onBack:{type:Function}},setup(e){return(n,i)=>(d(),t(v(A),r(e.shell,{title:`Newsroom`}),{default:C(()=>[_(v(N),{title:`Newsroom`},{default:C(()=>[_(v(P),{onClick:e.onBack},{default:C(()=>[...i[0]||=[o(`Back to gallery`,-1)]]),_:1},8,[`onClick`])]),_:1})]),_:1},16))}});export{ae as a,Y as c,e as default,pe as i,H as l,Ke as n,re as o,Ee as r,X as s,qe as t,J as u};