const __vite__mapDeps=(i,m=__vite__mapDeps,d=(m.f||(m.f=["assets/exampleCatalog-Duu76MCC.js","assets/vendor-B5mSRFDy.js","assets/rolldown-runtime-XKyaHtl9.js","assets/flint-core-DTOhp1YL.js","assets/flint-document-DJrkdcba.js","assets/editorGuard-BCCWYOQ3.js","assets/disclosure-CwX4jcmq.js","assets/GradientControls-CIAkZD7F.js","assets/BatchEditor-hS64JdiQ.js","assets/composables-Ck0WLoOX.js","assets/sectionEditor-Dsx5dLId.js","assets/formRules-DqaaRHR5.js","assets/gridValue-W9-j6zxe.js","assets/list-Sfu5Ilkq.js","assets/visit-DYAFhnPC.js","assets/presentation-BEk5TbdL.js","assets/fileField-Cv1xO4mA.js","assets/datagrid-CGcKABJR.js","assets/toolbarFocus-B7BuYiFW.js","assets/EditorField-DUwY_m5R.js","assets/tusRealtime-SttFeBY5.js","assets/Form-Caa7MRR8.js","assets/Input-BJzGliYQ.js","assets/ProfileForm-BN-OS61G.js","assets/SectionConflict-Vci2nVoy.js","assets/TableScroll-DZFM_HAq.js"])))=>i.map(i=>d[i]);
import{t as e}from"./gallery-CcBHBY3N.js";import{$ as t,A as n,B as r,C as i,F as a,G as o,H as s,I as c,K as l,O as u,P as d,S as f,T as p,U as m,X as h,_ as g,dt as _,et as v,h as y,it as b,k as x,p as S,q as C,rt as w,st as T,v as E,w as D,x as O,y as ee}from"./vendor-B5mSRFDy.js";import{M as k,N as A,P as j,a as M,c as te,d as N,l as ne,s as re,v as P}from"./flint-core-DTOhp1YL.js";import{n as F,r as I,t as L}from"./composables-Ck0WLoOX.js";import{l as R}from"./flint-document-DJrkdcba.js";var z={title:`Controls`,target:`gallery-controls`,go:`// Declare fields on the resource. Custom pages compose their own header.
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
</Shell>`},B={title:`Data table`,target:`gallery-table`,go:`// Set Presentation.Grid on a resource. Use readable index field keys.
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
<RecordActionButton :action="action" :record-id="recordId" :on-refresh="reloadAction" />`},V={title:`Status and feedback`,target:`gallery-feedback`,go:`// Configure the built-in record surfaces and form tabs.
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
</Panel>`},H={title:`Field options`,target:`gallery-tools`,go:`// Use a field for fixed choices.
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
</Tooltip>`};function U(e){return[{key:`info`,label:e(`Information`)},{key:`success`,label:e(`Success`)},{key:`warning`,label:e(`Warning`)}]}var W={title:`Stock adjustment`,target:`gallery-stock`,go:`// Resolve both mutation URLs for the current request.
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
</template>`},G={title:`Contact details`,target:`gallery-contact`,go:`// Declare an independent section in an EditLayout tab.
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
</ProfileForm>`},K={title:`Delivery instructions`,target:`gallery-delivery`,go:`delivery := resource.FormSection{Key: "delivery", Title: "Delivery",
    Fields: []string{"instructions"}, SaveIndependently: true}`,react:`// For a custom layout, provide your own load and save callbacks.
const delivery = useSectionEditor(section, { load, save })
useDraftGuard(delivery.state.dirty || delivery.state.saving)`,vue:`<script setup lang="ts">
// For a custom layout, provide your own load and save callbacks.
const delivery = useSectionEditor(section, { load, save })
useDraftGuard(() => delivery.state.value.dirty || delivery.state.value.saving)
<\/script>`},q={title:`HTML`,target:`gallery-html-title`,go:`// Validate submitted HTML against the application's policy.
fields.HTML("annotation", "HTML", fields.Editable(), fields.Required())`,react:`<HtmlEditor id="note" label="HTML" value={html} change={setHtml} required disabled={saving} />`,vue:`<HtmlEditor id="note" label="HTML" :value="html" @change="html = $event" required :disabled="saving" />`},J={title:`Formatted text`,target:`gallery-body-title`,go:`// The compact preset is the default. Article tools include tables and code.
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
<GalleryEditor id="gallery" label="Photos" :gallery="gallery" @saved="setGallery" />`};function Y(e){return[z,B,...e?[W]:[],G,K,q,J,H,V]}var X=[{label:`Go`,key:`go`},{label:`React`,key:`react`},{label:`Vue`,key:`vue`}],Z=n({__name:`Select`,props:{modelValue:{},modelModifiers:{}},emits:[`update:modelValue`],setup(e){let t=C(e,`modelValue`);return(e,n)=>v((r(),p(`select`,{"onUpdate:modelValue":n[0]||=e=>t.value=e,class:`flint-select`},[m(e.$slots,`default`)],512)),[[y,t.value]])}}),ie=[`id`,`hidden`],ae=n({__name:`Tooltip`,props:{text:{}},setup(e){let t=l(),n=w(!1);function i(e){n.value||=(e.stopPropagation(),!0)}return(a,o)=>(r(),p(`span`,{class:`flint-tooltip`,onPointerenter:o[0]||=e=>n.value=!1,onFocusin:o[1]||=e=>n.value=!1,onKeydown:g(i,[`esc`])},[m(a.$slots,`default`,{id:T(t)}),f(`span`,{id:T(t),role:`tooltip`,hidden:n.value},_(e.text),9,ie)],32))}}),oe=[`aria-label`,`title`],se=n({__name:`IconButton`,props:{icon:{},label:{}},setup(e){return(t,n)=>(r(),p(`button`,{type:`button`,class:`flint-icon-button`,"aria-label":e.label,title:e.label},[x(k,{name:e.icon},null,8,[`name`])],8,oe))}}),ce={class:`flint-checkbox`},le=n({inheritAttrs:!1,__name:`Checkbox`,props:{modelValue:{type:Boolean},modelModifiers:{}},emits:[`update:modelValue`],setup(e){let t=C(e,`modelValue`);return(e,n)=>(r(),p(`label`,ce,[v(f(`input`,a(e.$attrs,{"onUpdate:modelValue":n[0]||=e=>t.value=e,type:`checkbox`}),null,16),[[S,t.value]]),m(e.$slots,`default`)]))}});function ue(e){return{async preview({values:t,signal:n}){let{response:r,data:i}=await j(e.preview,{method:`POST`,body:t,signal:n});return{status:r.status,data:i}},async apply({values:t,signal:n,requestId:r,version:i}){let{response:a,data:o}=await j(e.apply,{method:`POST`,body:{...t,requestId:r,version:i},signal:n});return{status:a.status,data:o}}}}var de={id:`gallery-stock`},fe={id:`gallery-current`},pe={class:`flint-gallery-adjust`},me=[`value`,`disabled`,`aria-invalid`,`aria-describedby`],he={key:0,role:`status`},ge={key:0,class:`flint-alert`,role:`alert`},_e=n({__name:`GalleryCommand`,props:{routes:{},quantity:{}},emits:[`apply`],setup(e,{emit:n}){let a=e,o=n,{t:s}=A(),{state:l,setValue:d,preview:m,confirm:g}=L({quantity:25},ue(a.routes)),v=O(()=>Number(l.value.values.quantity)),y=w(),b=O(()=>l.value.errors.quantity);F(()=>l.value.dirty||l.value.busy),h(()=>l.value.applied,e=>{e&&o(`apply`,v.value)}),h(b,e=>{e&&y.value?.focus()},{flush:`post`});async function S(){d(`quantity`,v.value),await c(),y.value?.focus()}return(n,a)=>(r(),p(`form`,{class:`flint-panel flint-section flint-gallery-stock`,"aria-labelledby":`gallery-stock`,onSubmit:a[1]||=E((...e)=>T(m)&&T(m)(...e),[`prevent`])},[f(`div`,null,[f(`h2`,de,_(T(s)(`Stock adjustment`)),1),f(`p`,fe,_(T(s)(`Desk lamp`))+` · LT-002 · `+_(T(s)(`In stock`))+` · `+_(e.quantity),1)]),f(`div`,pe,[x(ne,{id:`gallery-quantity`,label:T(s)(`New quantity`),error:b.value&&T(s)(b.value)},{default:t(()=>[f(`input`,{id:`gallery-quantity`,ref_key:`input`,ref:y,type:`number`,value:v.value,disabled:T(l).locked||T(l).applied,"aria-invalid":!!b.value,"aria-describedby":b.value?`gallery-quantity-error`:`gallery-current`,onInput:a[0]||=e=>T(d)(`quantity`,Number(e.target.value))},null,40,me)]),_:1},8,[`label`,`error`]),T(l).applied?(r(),p(`p`,he,_(T(s)(`Sample table updated.`)),1)):(r(),i(N,{key:1,type:`submit`,"aria-haspopup":`dialog`,loading:T(l).busy,disabled:!T(l).canPreview},{default:t(()=>[u(_(T(s)(`Preview change`)),1)]),_:1},8,[`loading`,`disabled`]))]),T(l).message&&!b.value?(r(),p(`p`,ge,_(T(s)(T(l).message)),1)):D(``,!0),x(te,{title:T(s)(`Confirm stock adjustment`),open:!!T(l).confirmation,onClose:S},{actions:t(()=>[x(N,{variant:`secondary`,onClick:S},{default:t(()=>[u(_(T(s)(`Cancel`)),1)]),_:1}),x(N,{onClick:T(g)},{default:t(()=>[u(_(T(s)(`Apply change`)),1)]),_:1},8,[`onClick`])]),default:t(()=>[f(`p`,null,_(T(l).confirmation?.summary),1)]),_:1},8,[`title`,`open`])],32))}});function ve(e,t,n){let r=1,i=t,a=()=>({values:{value:i},version:String(r)});return{initial:{key:e,saveUrl:``,snapshot:`1`,values:{value:i}},options:{async load(){return{status:200,data:a()}},async save(e){if(await new Promise(e=>setTimeout(e,300)),e.version!==String(r))return{status:409,data:a()};let t=String(e.values.value??``).trim();return t?(i=t,r++,{status:200,data:a()}):{status:422,data:{errors:{value:n}}}}},simulateChange(){i=t+` · `+ ++r}}}var ye=[`aria-label`],be={class:`flint-field`},xe=[`for`],Se=[`id`,`value`,`readonly`,`aria-invalid`,`aria-describedby`],Ce=[`id`],we={class:`flint-gallery-saved`,role:`status`},Te={key:0,role:`alert`},Ee={class:`flint-gallery-buttons`},De={key:1,class:`flint-alert`,"data-tone":`warning`,role:`alert`},Oe=[`id`],ke={class:`flint-gallery-buttons`},Ae=n({__name:`GallerySection`,props:{name:{},label:{},initial:{}},setup(e){let n=e,{t:i}=A(),a=ve(n.name,n.initial,i(`This field is required.`)),{state:o,setValue:s,save:c,load:l,resolveConflict:d}=I(a.initial,a.options),m=w();F(()=>o.value.dirty||o.value.saving),h(()=>o.value.conflict||o.value.errors.value,e=>{e&&m.value?.focus()},{flush:`post`});function g(e){d(e),m.value?.focus()}return(n,d)=>(r(),p(`form`,{class:`flint-panel flint-section`,"aria-label":e.label,onSubmit:d[4]||=E((...e)=>T(c)&&T(c)(...e),[`prevent`])},[f(`h2`,null,_(e.label),1),f(`div`,be,[f(`label`,{for:e.name},_(T(i)(`Draft`)),9,xe),f(`input`,{id:e.name,ref_key:`input`,ref:m,value:String(T(o).values.value),readonly:T(o).stopped,onInput:d[0]||=e=>T(s)(`value`,e.target.value),"aria-invalid":!!T(o).errors.value,"aria-describedby":T(o).errors.value?e.name+`-error`:T(o).conflict?e.name+`-conflict`:void 0},null,40,Se),T(o).errors.value?(r(),p(`p`,{key:0,class:`flint-field-error`,role:`alert`,id:e.name+`-error`},_(T(o).errors.value),9,Ce)):D(``,!0)]),f(`p`,we,_(T(i)(`Saved value`))+` · `+_(T(o).section.values.value),1),T(o).message&&!T(o).errors.value?(r(),p(`p`,Te,_(T(i)(T(o).message)),1)):D(``,!0),f(`div`,Ee,[x(N,{type:`submit`,loading:T(o).saving,disabled:!T(o).canSave},{default:t(()=>[u(_(T(i)(`Save`)),1)]),_:1},8,[`loading`,`disabled`]),x(N,{variant:`secondary`,loading:T(o).loading,disabled:T(o).stopped||T(o).saving||T(o).dirty,onClick:T(l)},{default:t(()=>[u(_(T(i)(`Reload`)),1)]),_:1},8,[`loading`,`disabled`,`onClick`]),x(N,{variant:`secondary`,disabled:!T(o).canSave,onClick:d[1]||=e=>{T(a).simulateChange(),T(c)()}},{default:t(()=>[u(_(T(i)(`Simulate conflict`)),1)]),_:1},8,[`disabled`])]),T(o).conflict?(r(),p(`div`,De,[f(`div`,{id:e.name+`-conflict`},[f(`strong`,null,_(T(i)(`Section changed`)),1),u(` · `+_(T(i)(`Current value`))+` · `+_(T(o).conflict.values.value),1)],8,Oe),f(`div`,ke,[x(N,{onClick:d[2]||=e=>g(!0)},{default:t(()=>[u(_(T(i)(`Keep my draft`)),1)]),_:1}),x(N,{variant:`secondary`,onClick:d[3]||=e=>g(!1)},{default:t(()=>[u(_(T(i)(`Use current value`)),1)]),_:1})])])):D(``,!0)],40,ye))}}),je=`import { useState } from 'react'
import { Button } from '@assurrussa/flint-react'

export default function Example() {
  const [drafts, setDrafts] = useState(1)
  return (
    <Button icon="plus" onClick={() => setDrafts(drafts + 1)}>
      Add draft ({drafts})
    </Button>
  )
}
`,Me=`<script setup lang="ts">
import { ref } from 'vue'
import { Button } from '@assurrussa/flint-vue'

const drafts = ref(1)
<\/script>

<template>
  <Button icon="plus" @click="drafts++">Add draft ({{ drafts }})</Button>
</template>
`,Ne=Object.keys({"./examples/Alert.tsx":0,"./examples/Badge.tsx":0,"./examples/BatchEditor.tsx":0,"./examples/Button.tsx":0,"./examples/Checkbox.tsx":0,"./examples/ChoicePicker.tsx":0,"./examples/DataGrid.tsx":0,"./examples/Drawer.tsx":0,"./examples/FileUpload.tsx":0,"./examples/Form.tsx":0,"./examples/FormField.tsx":0,"./examples/GalleryEditor.tsx":0,"./examples/GridLayoutEditor.tsx":0,"./examples/HtmlEditor.tsx":0,"./examples/Icon.tsx":0,"./examples/IconButton.tsx":0,"./examples/Input.tsx":0,"./examples/Modal.tsx":0,"./examples/PageHeader.tsx":0,"./examples/Panel.tsx":0,"./examples/ProfileForm.tsx":0,"./examples/RecordActionButton.tsx":0,"./examples/RichTextEditor.tsx":0,"./examples/SectionEditor.tsx":0,"./examples/Select.tsx":0,"./examples/Shell.tsx":0,"./examples/Tabs.tsx":0,"./examples/Tooltip.tsx":0,"./examples/TreePicker.tsx":0}).map(e=>e.slice(11,-4)).sort(),Pe=Object.assign({"./examples/Button.tsx":je,"./examples/Button.vue":Me}),Fe=[{key:`React`,label:`React`},{key:`Vue`,label:`Vue`}];function Q(e){return e===`Form`||e===`DataGrid`}function Ie(e,t,n,r){let i=`./examples/`+e+(t===`React`?`.tsx`:`.vue`),a=Pe[i]??r?.[i]??``;if(!n||!Q(e))return a;let o=`@assurrussa/flint-`+t.toLowerCase();return a.replaceAll(o+`/`,o+`-components/`)}function Le(e,t){if(e!==`Button`)return t();let n,r,i=requestAnimationFrame(()=>{typeof requestIdleCallback==`function`?n=requestIdleCallback(t,{timeout:1500}):r=window.setTimeout(t,0)});return()=>{cancelAnimationFrame(i),n!==void 0&&cancelIdleCallback(n),clearTimeout(r)}}async function Re(e){let t=e.textContent;try{return await navigator.clipboard.writeText(t),`Code copied`}catch{if(!e.isConnected||e.textContent!==t)return``;e.focus();let n=document.createRange();n.selectNodeContents(e);let r=window.getSelection();return r?.removeAllRanges(),r?.addRange(n),`Code selected. Copy it from the page.`}}var ze=n({__name:`Button`,setup(e){let n=w(1);return(e,a)=>(r(),i(T(N),{icon:`plus`,onClick:a[0]||=e=>n.value++},{default:t(()=>[u(`Add draft (`+_(n.value)+`)`,1)]),_:1}))}}),Be={class:`flint-panel flint-section flint-examples`,"aria-labelledby":`gallery-components`},Ve={id:`gallery-components`},$={key:0,role:`status`},He={key:1,class:`flint-example-workspace`},Ue={"aria-labelledby":`example-preview`},We={id:`example-preview`},Ge=[`data-example`],Ke=[`aria-label`],qe={value:`panel`},Je={value:`standalone`},Ye={role:`status`},Xe=n({__name:`ComponentExamples`,props:{modelValue:{required:!0},modelModifiers:{}},emits:d([`openShell`],[`update:modelValue`]),setup(e,{emit:n}){let a=C(e,`modelValue`),c=n,{t:l}=A(),d=w(0),m=w(``),g=w(`panel`),v=w(`Vue`),y=w(),S=b(),E=w(!1);h(a,(e,t,n)=>{if(S.value||E.value)return;let r=Le(e,()=>{R(()=>import(`./exampleCatalog-Duu76MCC.js`).then(e=>{S.value=e},()=>{E.value=!0}),__vite__mapDeps([0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25]))});r&&n(r)},{immediate:!0});let k=O(()=>a.value===`Button`?ze:S.value?.previews[`../shared/examples/`+a.value+`.vue`]);async function j(){let e=y.value;if(!e)return;let t=await Re(e);e===y.value&&(m.value=t)}return(e,n)=>(r(),p(`section`,Be,[f(`header`,null,[f(`h2`,Ve,_(T(l)(`Explore components`)),1),x(Z,{modelValue:a.value,"onUpdate:modelValue":n[0]||=e=>a.value=e,"aria-label":T(l)(`Select a component`),onChange:n[1]||=e=>m.value=``},{default:t(()=>[(r(!0),p(ee,null,s(T(Ne),e=>(r(),p(`option`,{key:e},_(e),1))),128))]),_:1},8,[`modelValue`,`aria-label`])]),k.value?(r(),p(`div`,He,[f(`section`,Ue,[f(`header`,null,[f(`h3`,We,_(T(l)(`Live preview`)),1),a.value===`Shell`?D(``,!0):(r(),i(N,{key:0,variant:`secondary`,icon:`refresh`,onClick:n[2]||=e=>d.value++},{default:t(()=>[u(_(T(l)(`Reset preview`)),1)]),_:1}))]),f(`div`,{class:`flint-example-preview`,"data-example":a.value},[a.value===`Shell`?(r(),i(N,{key:0,onClick:n[3]||=e=>c(`openShell`)},{default:t(()=>[u(_(T(l)(`Preview full page`)),1)]),_:1})):(r(),i(o(k.value),{key:a.value+d.value}))],8,Ge)]),f(`section`,{class:`flint-example-source`,"aria-label":T(l)(`Example code`)},[T(Q)(a.value)?(r(),i(Z,{key:0,modelValue:g.value,"onUpdate:modelValue":n[4]||=e=>g.value=e,"aria-label":T(l)(`Example package`),onChange:n[5]||=e=>m.value=``},{default:t(()=>[f(`option`,qe,_(T(l)(`Panel SDK`)),1),f(`option`,Je,_(T(l)(`Standalone components`)),1)]),_:1},8,[`modelValue`,`aria-label`])):D(``,!0),x(M,{modelValue:v.value,"onUpdate:modelValue":n[6]||=e=>v.value=e,items:T(Fe),label:T(l)(`Example language`),onChange:n[7]||=e=>m.value=``},{default:t(({item:e})=>[(r(),p(`pre`,{key:a.value+e.key+g.value,ref_key:`code`,ref:y,tabindex:`0`},[f(`code`,null,_(T(Ie)(a.value,e.key,g.value===`standalone`,S.value?.sources)),1)]))]),_:1},8,[`modelValue`,`items`,`label`]),f(`footer`,null,[f(`span`,Ye,_(m.value&&T(l)(m.value)),1),x(N,{variant:`secondary`,onClick:j},{default:t(()=>[u(_(T(l)(`Copy code`)),1)]),_:1})])],8,Ke)])):(r(),p(`p`,$,_(T(l)(E.value?`Could not load the examples. Reload the page.`:`Loading…`)),1))]))}}),Ze=n({__name:`Shell`,props:{shell:{},onBack:{type:Function}},setup(e){return(n,o)=>(r(),i(T(P),a(e.shell,{title:`Newsroom`}),{default:t(()=>[x(T(re),{title:`Newsroom`},{default:t(()=>[x(T(N),{onClick:e.onBack},{default:t(()=>[...o[0]||=[u(`Back to gallery`,-1)]]),_:1},8,[`onClick`])]),_:1})]),_:1},16))}});export{le as a,Z as c,Y as d,e as default,_e as i,X as l,Xe as n,se as o,Ae as r,ae as s,Ze as t,U as u};