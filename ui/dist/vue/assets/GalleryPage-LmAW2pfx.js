const __vite__mapDeps=(i,m=__vite__mapDeps,d=(m.f||(m.f=["assets/exampleCatalog-2pdGC_oX.js","assets/vendor-B6OepPQo.js","assets/rolldown-runtime-XKyaHtl9.js","assets/flint-core-DA3W_21t.js","assets/flint-document-DJrkdcba.js","assets/gridLocale-DbVapJlH.js","assets/editorGuard-Dg9fPa9n.js","assets/disclosure-CwX4jcmq.js","assets/navigation-BsSAE7H-.js","assets/BatchEditor-y27tLFJJ.js","assets/composables-Bx4wFiMk.js","assets/sectionEditor-DsXD7Hg3.js","assets/formRules-CZnBokh3.js","assets/gridValue-CvQJ-lFf.js","assets/list-t1lcAW_L.js","assets/visit-DYAFhnPC.js","assets/presentation-Bmahh3Zb.js","assets/fileField-IY12Bwjy.js","assets/datagrid-BLct1AAk.js","assets/toolbarFocus-B7BuYiFW.js","assets/EditorField-CFvoNFfa.js","assets/tusRealtime-SttFeBY5.js","assets/Form-CCnvugdz.js","assets/Input-Bx9D69lC.js","assets/ProfileForm-CLieEekN.js","assets/WizardActions-DdRCXkxi.js","assets/TableScroll-DNE_ZulR.js"])))=>i.map(i=>d[i]);
import{t as e}from"./gallery-3C3x63z3.js";import{C as t,F as n,I as r,J as i,K as a,L as o,O as s,S as c,T as l,U as u,V as d,W as f,Z as p,_ as m,at as h,ct as g,et as _,ft as v,h as y,it as b,j as x,k as S,p as C,q as w,tt as T,v as E,w as D,x as O,y as ee}from"./vendor-B6OepPQo.js";import{A as k,M as A,_ as te,a as j,c as ne,d as M,j as N,l as re,s as P}from"./flint-core-DA3W_21t.js";import{n as F,r as I,t as L}from"./composables-Bx4wFiMk.js";import{l as R}from"./flint-document-DJrkdcba.js";var z={title:`Controls`,target:`gallery-controls`,go:`// Declare fields on the resource. Custom pages compose their own header.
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
<GalleryEditor id="gallery" label="Photos" :gallery="gallery" @saved="setGallery" />`};function Y(e){return[z,B,...e?[W]:[],G,K,q,J,H,V]}var X=[{label:`Go`,key:`go`},{label:`React`,key:`react`},{label:`Vue`,key:`vue`}],Z=x({__name:`Select`,props:{modelValue:{},modelModifiers:{}},emits:[`update:modelValue`],setup(e){let t=i(e,`modelValue`);return(e,n)=>T((d(),l(`select`,{"onUpdate:modelValue":n[0]||=e=>t.value=e,class:`flint-select`},[f(e.$slots,`default`)],512)),[[y,t.value]])}}),ie=[`id`,`hidden`],ae=x({__name:`Tooltip`,props:{text:{}},setup(e){let t=w(),n=b(!1);function r(e){n.value||=(e.stopPropagation(),!0)}return(i,a)=>(d(),l(`span`,{class:`flint-tooltip`,onPointerenter:a[0]||=e=>n.value=!1,onFocusin:a[1]||=e=>n.value=!1,onKeydown:m(r,[`esc`])},[f(i.$slots,`default`,{id:g(t)}),c(`span`,{id:g(t),role:`tooltip`,hidden:n.value},v(e.text),9,ie)],32))}}),oe=[`aria-label`,`title`],se=x({__name:`IconButton`,props:{icon:{},label:{}},setup(e){return(t,n)=>(d(),l(`button`,{type:`button`,class:`flint-icon-button`,"aria-label":e.label,title:e.label},[S(k,{name:e.icon},null,8,[`name`])],8,oe))}}),ce={class:`flint-checkbox`},le=x({inheritAttrs:!1,__name:`Checkbox`,props:{modelValue:{type:Boolean},modelModifiers:{}},emits:[`update:modelValue`],setup(e){let t=i(e,`modelValue`);return(e,n)=>(d(),l(`label`,ce,[T(c(`input`,r(e.$attrs,{"onUpdate:modelValue":n[0]||=e=>t.value=e,type:`checkbox`}),null,16),[[C,t.value]]),f(e.$slots,`default`)]))}});function ue(e){return{async preview({values:t,signal:n}){let{response:r,data:i}=await A(e.preview,{method:`POST`,body:t,signal:n});return{status:r.status,data:i}},async apply({values:t,signal:n,requestId:r,version:i}){let{response:a,data:o}=await A(e.apply,{method:`POST`,body:{...t,requestId:r,version:i},signal:n});return{status:a.status,data:o}}}}var de={id:`gallery-stock`},fe={id:`gallery-current`},pe={class:`flint-gallery-adjust`},me=[`value`,`disabled`,`aria-invalid`,`aria-describedby`],he={key:0,role:`status`},ge={key:0,class:`flint-alert`,role:`alert`},_e=x({__name:`GalleryCommand`,props:{routes:{},quantity:{}},emits:[`apply`],setup(e,{emit:n}){let r=e,i=n,{t:a}=N(),{state:u,setValue:f,preview:m,confirm:h}=L({quantity:25},ue(r.routes)),y=O(()=>Number(u.value.values.quantity)),x=b(),C=O(()=>u.value.errors.quantity);F(()=>u.value.dirty||u.value.busy),p(()=>u.value.applied,e=>{e&&i(`apply`,y.value)}),p(C,e=>{e&&x.value?.focus()},{flush:`post`});async function w(){f(`quantity`,y.value),await o(),x.value?.focus()}return(n,r)=>(d(),l(`form`,{class:`flint-panel flint-section flint-gallery-stock`,"aria-labelledby":`gallery-stock`,onSubmit:r[1]||=E((...e)=>g(m)&&g(m)(...e),[`prevent`])},[c(`div`,null,[c(`h2`,de,v(g(a)(`Stock adjustment`)),1),c(`p`,fe,v(g(a)(`Desk lamp`))+` · LT-002 · `+v(g(a)(`In stock`))+` · `+v(e.quantity),1)]),c(`div`,pe,[S(re,{id:`gallery-quantity`,label:g(a)(`New quantity`),error:C.value&&g(a)(C.value)},{default:_(()=>[c(`input`,{id:`gallery-quantity`,ref_key:`input`,ref:x,type:`number`,value:y.value,disabled:g(u).locked||g(u).applied,"aria-invalid":!!C.value,"aria-describedby":C.value?`gallery-quantity-error`:`gallery-current`,onInput:r[0]||=e=>g(f)(`quantity`,Number(e.target.value))},null,40,me)]),_:1},8,[`label`,`error`]),g(u).applied?(d(),l(`p`,he,v(g(a)(`Sample table updated.`)),1)):(d(),t(M,{key:1,type:`submit`,"aria-haspopup":`dialog`,loading:g(u).busy,disabled:!g(u).canPreview},{default:_(()=>[s(v(g(a)(`Preview change`)),1)]),_:1},8,[`loading`,`disabled`]))]),g(u).message&&!C.value?(d(),l(`p`,ge,v(g(a)(g(u).message)),1)):D(``,!0),S(ne,{title:g(a)(`Confirm stock adjustment`),open:!!g(u).confirmation,onClose:w},{actions:_(()=>[S(M,{variant:`secondary`,onClick:w},{default:_(()=>[s(v(g(a)(`Cancel`)),1)]),_:1}),S(M,{onClick:g(h)},{default:_(()=>[s(v(g(a)(`Apply change`)),1)]),_:1},8,[`onClick`])]),default:_(()=>[c(`p`,null,v(g(u).confirmation?.summary),1)]),_:1},8,[`title`,`open`])],32))}});function ve(e,t,n){let r=1,i=t,a=()=>({values:{value:i},version:String(r)});return{initial:{key:e,saveUrl:``,snapshot:`1`,values:{value:i}},options:{async load(){return{status:200,data:a()}},async save(e){if(await new Promise(e=>setTimeout(e,300)),e.version!==String(r))return{status:409,data:a()};let t=String(e.values.value??``).trim();return t?(i=t,r++,{status:200,data:a()}):{status:422,data:{errors:{value:n}}}}},simulateChange(){i=t+` · `+ ++r}}}var ye=[`aria-label`],be={class:`flint-field`},xe=[`for`],Se=[`id`,`value`,`readonly`,`aria-invalid`,`aria-describedby`],Ce=[`id`],we={class:`flint-gallery-saved`,role:`status`},Te={key:0,role:`alert`},Ee={class:`flint-gallery-buttons`},De={key:1,class:`flint-alert`,"data-tone":`warning`,role:`alert`},Oe=[`id`],ke={class:`flint-gallery-buttons`},Ae=x({__name:`GallerySection`,props:{name:{},label:{},initial:{}},setup(e){let t=e,{t:n}=N(),r=ve(t.name,t.initial,n(`This field is required.`)),{state:i,setValue:a,save:o,load:u,resolveConflict:f}=I(r.initial,r.options),m=b();F(()=>i.value.dirty||i.value.saving),p(()=>i.value.conflict||i.value.errors.value,e=>{e&&m.value?.focus()},{flush:`post`});function h(e){f(e),m.value?.focus()}return(t,f)=>(d(),l(`form`,{class:`flint-panel flint-section`,"aria-label":e.label,onSubmit:f[4]||=E((...e)=>g(o)&&g(o)(...e),[`prevent`])},[c(`h2`,null,v(e.label),1),c(`div`,be,[c(`label`,{for:e.name},v(g(n)(`Draft`)),9,xe),c(`input`,{id:e.name,ref_key:`input`,ref:m,value:String(g(i).values.value),readonly:g(i).stopped,onInput:f[0]||=e=>g(a)(`value`,e.target.value),"aria-invalid":!!g(i).errors.value,"aria-describedby":g(i).errors.value?e.name+`-error`:g(i).conflict?e.name+`-conflict`:void 0},null,40,Se),g(i).errors.value?(d(),l(`p`,{key:0,class:`flint-field-error`,role:`alert`,id:e.name+`-error`},v(g(i).errors.value),9,Ce)):D(``,!0)]),c(`p`,we,v(g(n)(`Saved value`))+` · `+v(g(i).section.values.value),1),g(i).message&&!g(i).errors.value?(d(),l(`p`,Te,v(g(n)(g(i).message)),1)):D(``,!0),c(`div`,Ee,[S(M,{type:`submit`,loading:g(i).saving,disabled:!g(i).canSave},{default:_(()=>[s(v(g(n)(`Save`)),1)]),_:1},8,[`loading`,`disabled`]),S(M,{variant:`secondary`,loading:g(i).loading,disabled:g(i).stopped||g(i).saving||g(i).dirty,onClick:g(u)},{default:_(()=>[s(v(g(n)(`Reload`)),1)]),_:1},8,[`loading`,`disabled`,`onClick`]),S(M,{variant:`secondary`,disabled:!g(i).canSave,onClick:f[1]||=e=>{g(r).simulateChange(),g(o)()}},{default:_(()=>[s(v(g(n)(`Simulate conflict`)),1)]),_:1},8,[`disabled`])]),g(i).conflict?(d(),l(`div`,De,[c(`div`,{id:e.name+`-conflict`},[c(`strong`,null,v(g(n)(`Section changed`)),1),s(` · `+v(g(n)(`Current value`))+` · `+v(g(i).conflict.values.value),1)],8,Oe),c(`div`,ke,[S(M,{onClick:f[2]||=e=>h(!0)},{default:_(()=>[s(v(g(n)(`Keep my draft`)),1)]),_:1}),S(M,{variant:`secondary`,onClick:f[3]||=e=>h(!1)},{default:_(()=>[s(v(g(n)(`Use current value`)),1)]),_:1})])])):D(``,!0)],40,ye))}}),je=`import { useState } from 'react'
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
`,Ne=Object.keys({"./examples/Alert.tsx":0,"./examples/Badge.tsx":0,"./examples/BatchEditor.tsx":0,"./examples/Button.tsx":0,"./examples/Checkbox.tsx":0,"./examples/ChoicePicker.tsx":0,"./examples/DataGrid.tsx":0,"./examples/Drawer.tsx":0,"./examples/FileUpload.tsx":0,"./examples/Form.tsx":0,"./examples/FormField.tsx":0,"./examples/GalleryEditor.tsx":0,"./examples/GridLayoutEditor.tsx":0,"./examples/HtmlEditor.tsx":0,"./examples/Icon.tsx":0,"./examples/IconButton.tsx":0,"./examples/Input.tsx":0,"./examples/Modal.tsx":0,"./examples/PageHeader.tsx":0,"./examples/Panel.tsx":0,"./examples/ProfileForm.tsx":0,"./examples/RecordActionButton.tsx":0,"./examples/RichTextEditor.tsx":0,"./examples/SectionEditor.tsx":0,"./examples/Select.tsx":0,"./examples/Shell.tsx":0,"./examples/Tabs.tsx":0,"./examples/Tooltip.tsx":0,"./examples/TreePicker.tsx":0,"./examples/Wizard.tsx":0}).map(e=>e.slice(11,-4)).sort(),Pe=Object.assign({"./examples/Button.tsx":je,"./examples/Button.vue":Me}),Fe=[{key:`React`,label:`React`},{key:`Vue`,label:`Vue`}];function Q(e){return e===`Form`||e===`Wizard`||e===`DataGrid`}function Ie(e,t,n,r){let i=`./examples/`+e+(t===`React`?`.tsx`:`.vue`),a=Pe[i]??r?.[i]??``;if(!n||!Q(e))return a;let o=`@assurrussa/flint-`+t.toLowerCase();return a.replaceAll(o+`/`,o+`-components/`)}function Le(e,t){if(e!==`Button`)return t();let n,r,i=requestAnimationFrame(()=>{typeof requestIdleCallback==`function`?n=requestIdleCallback(t,{timeout:1500}):r=window.setTimeout(t,0)});return()=>{cancelAnimationFrame(i),n!==void 0&&cancelIdleCallback(n),clearTimeout(r)}}async function Re(e){let t=e.textContent;try{return await navigator.clipboard.writeText(t),`Code copied`}catch{if(!e.isConnected||e.textContent!==t)return``;e.focus();let n=document.createRange();n.selectNodeContents(e);let r=window.getSelection();return r?.removeAllRanges(),r?.addRange(n),`Code selected. Copy it from the page.`}}var ze=x({__name:`Button`,setup(e){let n=b(1);return(e,r)=>(d(),t(g(M),{icon:`plus`,onClick:r[0]||=e=>n.value++},{default:_(()=>[s(`Add draft (`+v(n.value)+`)`,1)]),_:1}))}}),Be={class:`flint-panel flint-section flint-examples`,"aria-labelledby":`gallery-components`},Ve={id:`gallery-components`},$={key:0,role:`status`},He={key:1,class:`flint-example-workspace`},Ue={"aria-labelledby":`example-preview`},We={id:`example-preview`},Ge=[`data-example`],Ke=[`aria-label`],qe={value:`panel`},Je={value:`standalone`},Ye={role:`status`},Xe=x({__name:`ComponentExamples`,props:{modelValue:{required:!0},modelModifiers:{}},emits:n([`openShell`],[`update:modelValue`]),setup(e,{emit:n}){let r=i(e,`modelValue`),o=n,{t:f}=N(),m=b(0),y=b(``),x=b(`panel`),C=b(`Vue`),w=b(),T=h(),E=b(!1);p(r,(e,t,n)=>{if(T.value||E.value)return;let r=Le(e,()=>{R(()=>import(`./exampleCatalog-2pdGC_oX.js`).then(e=>{T.value=e},()=>{E.value=!0}),__vite__mapDeps([0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26]))});r&&n(r)},{immediate:!0});let k=O(()=>r.value===`Button`?ze:T.value?.previews[`../shared/examples/`+r.value+`.vue`]);async function A(){let e=w.value;if(!e)return;let t=await Re(e);e===w.value&&(y.value=t)}return(e,n)=>(d(),l(`section`,Be,[c(`header`,null,[c(`h2`,Ve,v(g(f)(`Explore components`)),1),S(Z,{modelValue:r.value,"onUpdate:modelValue":n[0]||=e=>r.value=e,"aria-label":g(f)(`Select a component`),onChange:n[1]||=e=>y.value=``},{default:_(()=>[(d(!0),l(ee,null,u(g(Ne),e=>(d(),l(`option`,{key:e},v(e),1))),128))]),_:1},8,[`modelValue`,`aria-label`])]),k.value?(d(),l(`div`,He,[c(`section`,Ue,[c(`header`,null,[c(`h3`,We,v(g(f)(`Live preview`)),1),r.value===`Shell`?D(``,!0):(d(),t(M,{key:0,variant:`secondary`,icon:`refresh`,onClick:n[2]||=e=>m.value++},{default:_(()=>[s(v(g(f)(`Reset preview`)),1)]),_:1}))]),c(`div`,{class:`flint-example-preview`,"data-example":r.value},[r.value===`Shell`?(d(),t(M,{key:0,onClick:n[3]||=e=>o(`openShell`)},{default:_(()=>[s(v(g(f)(`Preview full page`)),1)]),_:1})):(d(),t(a(k.value),{key:r.value+m.value}))],8,Ge)]),c(`section`,{class:`flint-example-source`,"aria-label":g(f)(`Example code`)},[g(Q)(r.value)?(d(),t(Z,{key:0,modelValue:x.value,"onUpdate:modelValue":n[4]||=e=>x.value=e,"aria-label":g(f)(`Example package`),onChange:n[5]||=e=>y.value=``},{default:_(()=>[c(`option`,qe,v(g(f)(`Panel SDK`)),1),c(`option`,Je,v(g(f)(`Standalone components`)),1)]),_:1},8,[`modelValue`,`aria-label`])):D(``,!0),S(j,{modelValue:C.value,"onUpdate:modelValue":n[6]||=e=>C.value=e,items:g(Fe),label:g(f)(`Example language`),onChange:n[7]||=e=>y.value=``},{default:_(({item:e})=>[(d(),l(`pre`,{key:r.value+e.key+x.value,ref_key:`code`,ref:w,tabindex:`0`},[c(`code`,null,v(g(Ie)(r.value,e.key,x.value===`standalone`,T.value?.sources)),1)]))]),_:1},8,[`modelValue`,`items`,`label`]),c(`footer`,null,[c(`span`,Ye,v(y.value&&g(f)(y.value)),1),S(M,{variant:`secondary`,onClick:A},{default:_(()=>[s(v(g(f)(`Copy code`)),1)]),_:1})])],8,Ke)])):(d(),l(`p`,$,v(g(f)(E.value?`Could not load the examples. Reload the page.`:`Loading…`)),1))]))}}),Ze=x({__name:`Shell`,props:{shell:{},onBack:{type:Function}},setup(e){return(n,i)=>(d(),t(g(te),r(e.shell,{title:`Newsroom`}),{default:_(()=>[S(g(P),{title:`Newsroom`},{default:_(()=>[S(g(M),{onClick:e.onBack},{default:_(()=>[...i[0]||=[s(`Back to gallery`,-1)]]),_:1},8,[`onClick`])]),_:1})]),_:1},16))}});export{le as a,Z as c,Y as d,e as default,_e as i,X as l,Xe as n,se as o,Ae as r,ae as s,Ze as t,U as u};