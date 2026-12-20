import{t as e}from"./gallery-DEhcaqN0.js";import{$ as t,A as n,B as r,C as i,F as a,G as o,H as s,I as c,K as l,O as u,P as d,S as f,T as p,U as m,X as h,_ as g,ct as _,dt as v,et as y,h as b,it as x,k as S,nt as C,ot as ee,p as te,q as w,rt as T,st as E,v as D,w as O,x as k,y as A}from"./vendor-B5mSRFDy.js";import{a as ne,c as re,i as ie,n as ae,o as oe,r as se,s as ce,t as le}from"./SectionConflict-DsJsKo3T.js";import{r as j}from"./formRules-DqaaRHR5.js";import{B as M,F as ue,H as de,M as N,N as P,P as F,R as fe,V as pe,_t as me,a as I,c as L,d as R,dt as he,f as z,l as B,o as ge,ot as V,rt as H,s as U,st as _e,u as ve,ut as ye,v as be,vt as W,yt as xe,z as Se}from"./flint-core-BHp54L4Q.js";import{t as Ce}from"./sectionEditor-B7NcTesb.js";import{n as G,r as K,t as we}from"./composables-Be5_QWxi.js";import{G as Te,J as Ee,K as De,U as Oe,V as ke,X as Ae,Y as je,Z as Me}from"./toolbarFocus-Ci8zrdvN.js";import{r as Ne,t as Pe}from"./BatchEditor-DtvlfQ76.js";import{n as Fe,t as Ie}from"./datagrid-CGcKABJR.js";import{t as Le}from"./Form-Caa7MRR8.js";import{t as q}from"./Input-BJzGliYQ.js";import{t as Re}from"./ProfileForm-DBL0G4f0.js";var ze={title:`Controls`,target:`gallery-controls`,go:`// Declare fields on the resource. Custom pages compose their own header.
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
</Shell>`},Be={title:`Data table`,target:`gallery-table`,go:`// Set Presentation.Grid on a resource. Use readable index field keys.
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
<RecordActionButton :action="action" :record-id="recordId" :on-refresh="reloadAction" />`},Ve={title:`Status and feedback`,target:`gallery-feedback`,go:`// Configure the built-in record surfaces and form tabs.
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
</Panel>`},He={title:`Field options`,target:`gallery-tools`,go:`// Use a field for fixed choices.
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
</Tooltip>`};function Ue(e){return[{key:`info`,label:e(`Information`)},{key:`success`,label:e(`Success`)},{key:`warning`,label:e(`Warning`)}]}var We={title:`Stock adjustment`,target:`gallery-stock`,go:`// Resolve both mutation URLs for the current request.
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
</template>`},Ge={title:`Contact details`,target:`gallery-contact`,go:`// Declare an independent section in an EditLayout tab.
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
</ProfileForm>`},Ke={title:`Delivery instructions`,target:`gallery-delivery`,go:`delivery := resource.FormSection{Key: "delivery", Title: "Delivery",
    Fields: []string{"instructions"}, SaveIndependently: true}`,react:`// For a custom layout, provide your own load and save callbacks.
const delivery = useSectionEditor(section, { load, save })
useDraftGuard(delivery.state.dirty || delivery.state.saving)`,vue:`<script setup lang="ts">
// For a custom layout, provide your own load and save callbacks.
const delivery = useSectionEditor(section, { load, save })
useDraftGuard(() => delivery.state.value.dirty || delivery.state.value.saving)
<\/script>`},qe={title:`HTML`,target:`gallery-html-title`,go:`// Validate submitted HTML against the application's policy.
fields.HTML("annotation", "HTML", fields.Editable(), fields.Required())`,react:`<HtmlEditor id="note" label="HTML" value={html} change={setHtml} required disabled={saving} />`,vue:`<HtmlEditor id="note" label="HTML" :value="html" @change="html = $event" required :disabled="saving" />`},Je={title:`Formatted text`,target:`gallery-body-title`,go:`// The compact preset is the default. Article tools include tables and code.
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
<GalleryEditor id="gallery" label="Photos" :gallery="gallery" @saved="setGallery" />`};function Ye(e){return[ze,Be,...e?[We]:[],Ge,Ke,qe,Je,He,Ve]}var Xe=[{label:`Go`,key:`go`},{label:`React`,key:`react`},{label:`Vue`,key:`vue`}],Ze=n({__name:`FileUpload`,props:{id:{},label:{},config:{},previewAside:{type:Boolean,default:!1},required:{type:Boolean},errorId:{},disabled:{type:Boolean,default:!1},readOnly:{type:Boolean,default:!1},current:{},selected:{},upload:{},pending:{},savedProcessing:{},removal:{},canProcess:{type:Boolean},processingRequired:{type:Boolean},retryProcessing:{}},emits:[`select`,`retry`,`adopt`,`toggle-removal`],setup(e,{emit:t}){let n=t;return(t,a)=>(r(),i(ne,{id:e.id,label:e.label,config:e.config,"preview-aside":e.previewAside,required:e.required,"error-id":e.errorId,disabled:e.disabled,"read-only":e.readOnly,current:e.current,selected:e.selected,upload:e.upload,pending:e.pending,"saved-processing":e.savedProcessing,removal:e.removal,"can-process":e.canProcess,"processing-required":e.processingRequired,"retry-processing":e.retryProcessing,onSelect:a[0]||=(e,t)=>n(`select`,e,t),onRetry:a[1]||=e=>n(`retry`),onAdopt:a[2]||=e=>n(`adopt`),onToggleRemoval:a[3]||=e=>n(`toggle-removal`)},null,8,[`id`,`label`,`config`,`preview-aside`,`required`,`error-id`,`disabled`,`read-only`,`current`,`selected`,`upload`,`pending`,`saved-processing`,`removal`,`can-process`,`processing-required`,`retry-processing`]))}}),Qe=n({__name:`RichTextEditor`,props:{id:{},modelValue:{},value:{},disabled:{type:Boolean,default:!1},required:{type:Boolean,default:!1},errorId:{},images:{},videoChoicesUrl:{},mediaUpload:{},preset:{}},emits:[`update:modelValue`,`change`],setup(e,{emit:t}){let n=e,a=t,o=k(()=>n.modelValue??n.value);function s(e){a(`update:modelValue`,e),a(`change`,e)}return(t,n)=>(r(),i(se,{id:e.id,value:o.value,disabled:e.disabled,required:e.required,"error-id":e.errorId,images:e.images,"video-choices-url":e.videoChoicesUrl,"media-upload":e.mediaUpload,preset:e.preset,onChange:s},null,8,[`id`,`value`,`disabled`,`required`,`error-id`,`images`,`video-choices-url`,`media-upload`,`preset`]))}});function $e(e){return`fields`in e&&Array.isArray(e.fields)}function et(e){return`type`in e&&e.type&&![`text`,`email`,`number`,`search`,`tel`,`url`,`date`,`datetime-local`,`month`,`week`,`time`].includes(e.type.toLowerCase())?!1:!(`kind`in e)||e.read&&[`text`,`integer`,`boolean`,`select`].includes(e.kind)}function J(e){return e===null||typeof e==`string`||typeof e==`number`||typeof e==`boolean`}function tt(e,t,n,r){if(!e.conflict)return;let i=[];for(let a of n){if(!et(a))continue;let n=a.key,o=j(e.conflict.values,n),s=j(e.values,n);if(!J(o)||!J(s)||o===s)continue;let c=e=>{let i=j(r?.choices,n)?.find(t=>t.value===e);return i?V(t,i.label,i.labels):Ce(e,t,`currency`in a?a.currency:void 0)};i.push({key:n,label:V(t,a.label,a.labels),current:c(o),mine:c(s)})}return i}function nt(e,t,n){let r=!n&&$e(e.section)?e.section:void 0,i=n??r?.fields;if(!i)throw Error(`SectionEditor needs a SectionForm from flint.EditSections or explicit fields.`);function a(n){let r=j(e.errors,n);return r&&_e(t,r,j(e.errorCodes,n),j(e.errorParams,n))}let o=Object.keys(e.errors).find(e=>!i.some(t=>t.key===e));return{generalError:e.stopped?e.message:o?a(o):e.phase===`error`&&!Object.keys(e.errors).length?e.message:``,conflict:tt(e,t,i,r),manual:n?.map(n=>({field:n,value:j(e.values,n.key),error:a(n.key),label:V(t,n.label,n.labels)})),automatic:r?.fields.map(n=>({field:n,value:j(e.values,n.key),error:a(n.key),choices:j(r.choices,n.key)?.map(e=>({...e,label:V(t,e.label,e.labels)}))}))}}var rt=[`id`,`type`,`value`,`placeholder`,`readonly`,`aria-invalid`,`aria-describedby`,`onInput`],it={key:1,class:`flint-section-actions`},at={class:`flint-actions`},ot=n({__name:`SectionEditor`,props:{section:{},fields:{},save:{},saveLabel:{},savedMessage:{default:`Section saved.`},useCurrentLabel:{},keepDraftLabel:{},stoppedMessage:{}},emits:[`saved`,`rebased`],setup(e,{emit:n}){let a=e,o=n,{locale:c,t:d}=P(),m=l(),{state:g,setValue:_,save:y,resolveConflict:b}=K(ee(a,`section`),{get save(){return a.save},stoppedMessage:a.stoppedMessage,onRebased:e=>o(`rebased`,e),onSaved:(e,t)=>{a.savedMessage&&me({type:`success`,message:d(a.savedMessage)}),o(`saved`,e,t)}});G(()=>g.value.dirty||g.value.saving);let x=T();h(()=>g.value.validation,e=>{e&&fe(x.value)},{flush:`post`});let C=k(()=>nt(g.value,c.value.language,a.fields));return(n,a)=>(r(),p(`form`,{ref_key:`form`,ref:x,class:`flint-panel flint-form`,onSubmit:a[0]||=D((...e)=>E(y)&&E(y)(...e),[`prevent`])},[(r(!0),p(A,null,s(C.value.automatic,({field:e,value:t,error:n,choices:a})=>(r(),i(ae,{key:e.key,prefix:E(m)+`-`,field:e,choices:a,"model-value":t,error:n,disabled:E(g).stopped,"read-only-file":!1,"onUpdate:modelValue":t=>E(_)(e.key,t)},null,8,[`prefix`,`field`,`choices`,`model-value`,`error`,`disabled`,`onUpdate:modelValue`]))),128)),(r(!0),p(A,null,s(C.value.manual,({field:e,label:n,value:a,error:o})=>(r(),i(B,{key:e.key,id:`${E(m)}-${e.key}`,label:n,error:o,required:e.required},{default:t(()=>[f(`input`,{id:`${E(m)}-${e.key}`,type:e.type??`text`,value:String(a??``),placeholder:e.placeholder,readonly:E(g).stopped,"aria-invalid":!!o||void 0,"aria-describedby":o?`${E(m)}-${e.key}-error`:void 0,onInput:t=>E(_)(e.key,t.target.value)},null,40,rt)]),_:2},1032,[`id`,`label`,`error`,`required`]))),128)),C.value.generalError?(r(),i(z,{key:0,tone:`error`},{default:t(()=>[u(v(E(d)(C.value.generalError)),1)]),_:1})):O(``,!0),C.value.conflict?(r(),p(`div`,it,[S(le,{rows:C.value.conflict,"use-current-label":e.useCurrentLabel,"keep-draft-label":e.keepDraftLabel,onResolve:E(b)},null,8,[`rows`,`use-current-label`,`keep-draft-label`,`onResolve`])])):O(``,!0),f(`footer`,at,[S(R,{type:`submit`,disabled:!E(g).canSave,loading:E(g).saving},{default:t(()=>[u(v(e.saveLabel??E(d)(`Save`)),1)]),_:1},8,[`disabled`,`loading`])])],544))}}),Y=n({__name:`Select`,props:{modelValue:{},modelModifiers:{}},emits:[`update:modelValue`],setup(e){let t=w(e,`modelValue`);return(e,n)=>y((r(),p(`select`,{"onUpdate:modelValue":n[0]||=e=>t.value=e,class:`flint-select`},[m(e.$slots,`default`)],512)),[[b,t.value]])}}),st=[`id`,`hidden`],X=n({__name:`Tooltip`,props:{text:{}},setup(e){let t=l(),n=T(!1);function i(e){n.value||=(e.stopPropagation(),!0)}return(a,o)=>(r(),p(`span`,{class:`flint-tooltip`,onPointerenter:o[0]||=e=>n.value=!1,onFocusin:o[1]||=e=>n.value=!1,onKeydown:g(i,[`esc`])},[m(a.$slots,`default`,{id:E(t)}),f(`span`,{id:E(t),role:`tooltip`,hidden:n.value},v(e.text),9,st)],32))}}),ct=[`aria-label`,`title`],Z=n({__name:`IconButton`,props:{icon:{},label:{}},setup(e){return(t,n)=>(r(),p(`button`,{type:`button`,class:`flint-icon-button`,"aria-label":e.label,title:e.label},[S(N,{name:e.icon},null,8,[`name`])],8,ct))}}),lt={class:`flint-checkbox`},Q=n({inheritAttrs:!1,__name:`Checkbox`,props:{modelValue:{type:Boolean},modelModifiers:{}},emits:[`update:modelValue`],setup(e){let t=w(e,`modelValue`);return(e,n)=>(r(),p(`label`,lt,[y(f(`input`,a(e.$attrs,{"onUpdate:modelValue":n[0]||=e=>t.value=e,type:`checkbox`}),null,16),[[te,t.value]]),m(e.$slots,`default`)]))}});function ut(e){return{async preview({values:t,signal:n}){let{response:r,data:i}=await F(e.preview,{method:`POST`,body:t,signal:n});return{status:r.status,data:i}},async apply({values:t,signal:n,requestId:r,version:i}){let{response:a,data:o}=await F(e.apply,{method:`POST`,body:{...t,requestId:r,version:i},signal:n});return{status:a.status,data:o}}}}var dt={id:`gallery-stock`},ft={id:`gallery-current`},pt={class:`flint-gallery-adjust`},mt=[`value`,`disabled`,`aria-invalid`,`aria-describedby`],ht={key:0,role:`status`},gt={key:0,class:`flint-alert`,role:`alert`},_t=n({__name:`GalleryCommand`,props:{routes:{},quantity:{}},emits:[`apply`],setup(e,{emit:n}){let a=e,o=n,{t:s}=P(),{state:l,setValue:d,preview:m,confirm:g}=we({quantity:25},ut(a.routes)),_=k(()=>Number(l.value.values.quantity)),y=T(),b=k(()=>l.value.errors.quantity);G(()=>l.value.dirty||l.value.busy),h(()=>l.value.applied,e=>{e&&o(`apply`,_.value)}),h(b,e=>{e&&y.value?.focus()},{flush:`post`});async function x(){d(`quantity`,_.value),await c(),y.value?.focus()}return(n,a)=>(r(),p(`form`,{class:`flint-panel flint-section flint-gallery-stock`,"aria-labelledby":`gallery-stock`,onSubmit:a[1]||=D((...e)=>E(m)&&E(m)(...e),[`prevent`])},[f(`div`,null,[f(`h2`,dt,v(E(s)(`Stock adjustment`)),1),f(`p`,ft,v(E(s)(`Desk lamp`))+` · LT-002 · `+v(E(s)(`In stock`))+` · `+v(e.quantity),1)]),f(`div`,pt,[S(B,{id:`gallery-quantity`,label:E(s)(`New quantity`),error:b.value&&E(s)(b.value)},{default:t(()=>[f(`input`,{id:`gallery-quantity`,ref_key:`input`,ref:y,type:`number`,value:_.value,disabled:E(l).locked||E(l).applied,"aria-invalid":!!b.value,"aria-describedby":b.value?`gallery-quantity-error`:`gallery-current`,onInput:a[0]||=e=>E(d)(`quantity`,Number(e.target.value))},null,40,mt)]),_:1},8,[`label`,`error`]),E(l).applied?(r(),p(`p`,ht,v(E(s)(`Sample table updated.`)),1)):(r(),i(R,{key:1,type:`submit`,"aria-haspopup":`dialog`,loading:E(l).busy,disabled:!E(l).canPreview},{default:t(()=>[u(v(E(s)(`Preview change`)),1)]),_:1},8,[`loading`,`disabled`]))]),E(l).message&&!b.value?(r(),p(`p`,gt,v(E(s)(E(l).message)),1)):O(``,!0),S(L,{title:E(s)(`Confirm stock adjustment`),open:!!E(l).confirmation,onClose:x},{actions:t(()=>[S(R,{variant:`secondary`,onClick:x},{default:t(()=>[u(v(E(s)(`Cancel`)),1)]),_:1}),S(R,{onClick:E(g)},{default:t(()=>[u(v(E(s)(`Apply change`)),1)]),_:1},8,[`onClick`])]),default:t(()=>[f(`p`,null,v(E(l).confirmation?.summary),1)]),_:1},8,[`title`,`open`])],32))}});function vt(e,t,n){let r=1,i=t,a=()=>({values:{value:i},version:String(r)});return{initial:{key:e,saveUrl:``,snapshot:`1`,values:{value:i}},options:{async load(){return{status:200,data:a()}},async save(e){if(await new Promise(e=>setTimeout(e,300)),e.version!==String(r))return{status:409,data:a()};let t=String(e.values.value??``).trim();return t?(i=t,r++,{status:200,data:a()}):{status:422,data:{errors:{value:n}}}}},simulateChange(){i=t+` · `+ ++r}}}var yt=[`aria-label`],bt={class:`flint-field`},xt=[`for`],St=[`id`,`value`,`readonly`,`aria-invalid`,`aria-describedby`],Ct=[`id`],wt={class:`flint-gallery-saved`,role:`status`},Tt={key:0,role:`alert`},Et={class:`flint-gallery-buttons`},Dt={key:1,class:`flint-alert`,"data-tone":`warning`,role:`alert`},Ot=[`id`],kt={class:`flint-gallery-buttons`},At=n({__name:`GallerySection`,props:{name:{},label:{},initial:{}},setup(e){let n=e,{t:i}=P(),a=vt(n.name,n.initial,i(`This field is required.`)),{state:o,setValue:s,save:c,load:l,resolveConflict:d}=K(a.initial,a.options),m=T();G(()=>o.value.dirty||o.value.saving),h(()=>o.value.conflict||o.value.errors.value,e=>{e&&m.value?.focus()},{flush:`post`});function g(e){d(e),m.value?.focus()}return(n,d)=>(r(),p(`form`,{class:`flint-panel flint-section`,"aria-label":e.label,onSubmit:d[4]||=D((...e)=>E(c)&&E(c)(...e),[`prevent`])},[f(`h2`,null,v(e.label),1),f(`div`,bt,[f(`label`,{for:e.name},v(E(i)(`Draft`)),9,xt),f(`input`,{id:e.name,ref_key:`input`,ref:m,value:String(E(o).values.value),readonly:E(o).stopped,onInput:d[0]||=e=>E(s)(`value`,e.target.value),"aria-invalid":!!E(o).errors.value,"aria-describedby":E(o).errors.value?e.name+`-error`:E(o).conflict?e.name+`-conflict`:void 0},null,40,St),E(o).errors.value?(r(),p(`p`,{key:0,class:`flint-field-error`,role:`alert`,id:e.name+`-error`},v(E(o).errors.value),9,Ct)):O(``,!0)]),f(`p`,wt,v(E(i)(`Saved value`))+` · `+v(E(o).section.values.value),1),E(o).message&&!E(o).errors.value?(r(),p(`p`,Tt,v(E(i)(E(o).message)),1)):O(``,!0),f(`div`,Et,[S(R,{type:`submit`,loading:E(o).saving,disabled:!E(o).canSave},{default:t(()=>[u(v(E(i)(`Save`)),1)]),_:1},8,[`loading`,`disabled`]),S(R,{variant:`secondary`,loading:E(o).loading,disabled:E(o).stopped||E(o).saving||E(o).dirty,onClick:E(l)},{default:t(()=>[u(v(E(i)(`Reload`)),1)]),_:1},8,[`loading`,`disabled`,`onClick`]),S(R,{variant:`secondary`,disabled:!E(o).canSave,onClick:d[1]||=e=>{E(a).simulateChange(),E(c)()}},{default:t(()=>[u(v(E(i)(`Simulate conflict`)),1)]),_:1},8,[`disabled`])]),E(o).conflict?(r(),p(`div`,Dt,[f(`div`,{id:e.name+`-conflict`},[f(`strong`,null,v(E(i)(`Section changed`)),1),u(` · `+v(E(i)(`Current value`))+` · `+v(E(o).conflict.values.value),1)],8,Ot),f(`div`,kt,[S(R,{onClick:d[2]||=e=>g(!0)},{default:t(()=>[u(v(E(i)(`Keep my draft`)),1)]),_:1}),S(R,{variant:`secondary`,onClick:d[3]||=e=>g(!1)},{default:t(()=>[u(v(E(i)(`Use current value`)),1)]),_:1})])])):O(``,!0)],40,yt))}}),$=new WeakMap;function jt({action:e,recordId:t,selectedIds:n},r){if(!e||t!==void 0==(n!==void 0))return;let i=n??[t];if(!i.length||i.length>100||new Set(i).size!==i.length||n&&!e.bulkUrl)return;let{action:a,bulkUrl:o}=e,s=new Map(e.rows.map(e=>[e.id,e])),c=$.get(e);if(i.some(e=>s.get(e)?.stale||c?.has(e)))return{stale:!0};let l=i.map(e=>{let t=s.get(e);return t?.url?{id:e,values:{},revision:t.revision,recordActions:[{...t,key:a.key,url:t.url}]}:{id:e,values:{}}}),[u]=Ae([{...a,bulkUrl:o}],n?l:l[0],r);if(u)return{control:u}}function Mt(e,t,n){return Se(e,t.records.map(e=>e.id),n)}function Nt(e,t,n=M()){let r=jt(e,t),i=r?.control;return i&&e.action&&Mt(e.action.collectionUrl,i,n)&&(i.disabled=ye(t,`Refresh the list before continuing.`)),r}function Pt(){let e=new Set,t={busy:!1},n,r,i,a={...t,pending:M()};function o(){a={...t,pending:M()};for(let t of e)t()}function s(){i?.(),i=void 0}function c(e){t=e,!e.busy&&!e.retry&&s(),o()}function l(){!t.busy&&!t.retry&&c({busy:!1})}async function u(n,i){if(t.busy||t.draft||t.retry||!n.action)return;let a=Nt(n,H.getState().language)?.control;if(!a?.records.length||a.disabled)return;r={key:a.action.key,collectionUrl:n.action.collectionUrl,href:window.location.href};let o=je(a,i),s=De(a,H.getState().language,i);if(!s)return c({busy:!1,draft:o});c({busy:!0});let l=await s;c({busy:!1}),l&&e.size&&await m(n,o)}function d(e,n){t.draft&&!t.busy&&c({busy:!1,draft:Te(t.draft,e,n)})}async function f(e,t,n){let a=window.location.href;try{let o=await e.onRefresh(t.reason);if(n.aborted)return;let s=t.review;if(a!==window.location.href||i&&a!==r?.href)return c({busy:!1});if(o&&i&&(o.collectionUrl!==r?.collectionUrl||o.action.key!==r.key))throw Error(`Unexpected action descriptor`);if(s&&o){let e=s.control.records.map(e=>e.id),t=jt({action:o,...s.control.row?{recordId:e[0]}:{selectedIds:e}},H.getState().language);if(t?.stale)throw Error(`The refreshed records changed again`);let n=Me(s,t?.control);if(n){c({busy:!1,draft:n});return}}c({busy:!1,message:s?`No records are available. Refresh your selection.`:void 0})}catch{n.aborted||c({busy:!1,retry:t,message:t.reason===`success`?`Selected records updated. Could not refresh the list.`:`Could not refresh the list.`})}}async function p(e){if(t.busy||t.draft)return;let r=t.retry??{reason:`stale`};n=new AbortController,c({...t,busy:!0}),await f(e,r,n.signal)}async function m(e,a){let o=a??t.draft;if(!o||!o.control.records.length||o.control.disabled||t.busy||!r)return;let u=e.action;if(window.location.href!==r.href||u?.action.key!==r.key||u.collectionUrl!==r.collectionUrl||Mt(r.collectionUrl,o.control,M())||o.control.records.some(e=>$.get(u)?.has(e.id)))return l();n=new AbortController;let{signal:d}=n;s(),c({busy:!0,draft:t.draft}),i=ue(r.collectionUrl,o.control.records.map(e=>e.id));let p=await F(o.control.url,{method:`POST`,body:Oe(o.control,o),signal:d}).catch(()=>void 0);if(d.aborted)return;if(window.location.href!==r.href){c({busy:!1});return}let m=p?.response.status??0,h=p?.data??{};if(m===422){let e=ke(h,H.getState().language,o)||h.message||`Check the submitted fields.`;c(a?{busy:!1,message:e}:{busy:!1,draft:Ee(o,h,e)})}else if(m===409)a&&W(h.notification),await f(e,{reason:`conflict`,review:a?void 0:o},d);else if([401,403,404,419].includes(m)){let t=$.get(u)??new Set;for(let e of o.control.records)t.add(e.id);$.set(u,t),W(xe(h.notification)??he(m,p?.response.headers),h),await f(e,{reason:`denied`},d)}else p?.response.ok&&h.location===r.collectionUrl?(W(h.notification),await f(e,{reason:`success`},d)):c({busy:!1,retry:{reason:`unknown`},message:`The result could not be confirmed. Check the record before retrying.`})}return{begin:u,cancel:l,change:d,submit:e=>m(e),refresh:p,getState:()=>a,subscribe(t){e.add(t);let r=pe(o);return a.pending!==M()&&o(),()=>{e.delete(t),r(),e.size||(n?.abort(),s())}}}}var Ft={key:0,class:`flint-action-retry`},It={role:`alert`},Lt=[`disabled`],Rt={key:0,role:`alert`},zt=[`disabled`,`title`,`aria-label`,`aria-description`],Bt={key:0},Vt=n({__name:`RecordActionButton`,props:{action:{},recordId:{},selectedIds:{},onRefresh:{type:Function},focusFallback:{type:Function}},setup(e){let t=e,{locale:n,t:a}=P(),o=Pt(),s=x(o.getState());C(o.subscribe(()=>{s.value=o.getState()}));let c=k(()=>Nt(t,n.value.language,s.value.pending)),l=k(()=>c.value?.control);return(n,d)=>(r(),p(A,null,[s.value.retry||c.value?.stale?(r(),p(`span`,Ft,[f(`span`,It,v(E(a)(s.value.message??`Refresh the list to review the changed selection.`)),1),f(`button`,{type:`button`,class:`flint-button flint-button-secondary`,disabled:s.value.busy,onClick:d[0]||=e=>E(o).refresh(t)},v(E(a)(`Refresh list`)),9,Lt)])):(r(),p(A,{key:1},[s.value.message?(r(),p(`span`,Rt,v(E(a)(s.value.message)),1)):O(``,!0),l.value?(r(),p(`button`,{key:1,type:`button`,class:_([`flint-record-action flint-button`,l.value.action.danger?`flint-button-danger`:`flint-button-secondary`]),disabled:s.value.busy||!!l.value.disabled,title:l.value.disabled,"aria-label":l.value.label,"aria-description":l.value.disabled,"aria-haspopup":`dialog`,onClick:d[1]||=e=>E(o).begin(t,e.currentTarget)},[l.value.icon?(r(),i(N,{key:0,name:l.value.icon},null,8,[`name`])):O(``,!0),f(`span`,null,[u(v(l.value.label),1),l.value.disabled?(r(),p(`small`,Bt,v(l.value.disabled),1)):O(``,!0)])],10,zt)):O(``,!0)],64)),s.value.draft?(r(),i(Ne,{key:2,draft:s.value.draft,busy:s.value.busy,"focus-fallback":e.focusFallback,onCancel:E(o).cancel,onChange:E(o).change,onSubmit:d[2]||=e=>E(o).submit(t)},null,8,[`draft`,`busy`,`focus-fallback`,`onCancel`,`onChange`])):O(``,!0)],64))}}),Ht=n({__name:`Alert`,setup(e){let n=T(!1);return(e,a)=>(r(),i(E(z),{tone:n.value?`success`:`info`,role:`status`},{actions:t(()=>[S(E(R),{variant:`secondary`,onClick:a[0]||=e=>n.value=!n.value},{default:t(()=>[u(v(n.value?`Reset`:`Mark as ready`),1)]),_:1})]),default:t(()=>[u(v(n.value?`Your draft is ready.`:`Waiting for review.`)+` `,1)]),_:1},8,[`tone`]))}}),Ut=n({__name:`Badge`,setup(e){let n=T(!1);return(e,i)=>(r(),p(A,null,[S(E(Q),{modelValue:n.value,"onUpdate:modelValue":i[0]||=e=>n.value=e},{default:t(()=>[...i[1]||=[u(`Reviewed`,-1)]]),_:1},8,[`modelValue`]),S(E(de),{tone:n.value?`success`:`warning`},{default:t(()=>[u(v(n.value?`Ready`:`Pending`),1)]),_:1},8,[`tone`])],64))}}),Wt=n({__name:`BatchEditor`,setup(e){let t={columns:[{key:`title`,label:`Title`,kind:`text`}],rows:{7:{id:`7`,revision:`1`,values:{title:`Night train`}}},previewUrl:`preview`,applyUrl:`apply`},n=t;async function a(e,r){let{records:[i]}=r?.body,a=n.rows[i.id],o={title:{from:a.values.title,to:i.values.title}};if(e===`apply`){let e=String(Number(a.revision)+1);n={...t,rows:{7:{...a,values:i.values,revision:e}}}}return{response:{status:200,ok:!0},data:e===`preview`?{rows:[{id:a.id,revision:a.revision,changes:o}],confirmation:`reviewed`}:{updated:1,revisions:{7:n.rows[7].revision}}}}return(e,o)=>(r(),i(E(Pe),{edit:t,rows:[{id:`7`,label:`Post 7`}],request:a,"on-refresh":async()=>E(n)},null,8,[`on-refresh`]))}}),Gt=n({__name:`Button`,setup(e){let n=T(1);return(e,a)=>(r(),i(E(R),{icon:`plus`,onClick:a[0]||=e=>n.value++},{default:t(()=>[u(`Add draft (`+v(n.value)+`)`,1)]),_:1}))}}),Kt=n({__name:`Checkbox`,setup(e){let n=T(!0);return(e,a)=>(r(),i(E(Q),{modelValue:n.value,"onUpdate:modelValue":a[0]||=e=>n.value=e},{default:t(()=>[...a[1]||=[u(`Email me weekly`,-1)]]),_:1},8,[`modelValue`]))}}),qt=n({__name:`ChoicePicker`,setup(e){let t=[{label:`Anne`,value:`7`},{label:`Mark`,value:`9`}];async function n(e){return t.filter(t=>t.label.toLowerCase().includes(e.toLowerCase()))}let a=T(null);return(e,t)=>(r(),i(E(re),{id:`author`,modelValue:a.value,"onUpdate:modelValue":t[0]||=e=>a.value=e,label:`Author`,source:n},null,8,[`modelValue`]))}}),Jt=n({__name:`DataGrid`,setup(e){let t=[{key:`title`,label:`Title`,sortable:!0}],n=[`Weekend`,`Night train`].map((e,t)=>({id:String(t),values:{title:e}})),a=T();function o(e){a.value=e}return(e,s)=>(r(),i(E(Fe),{columns:t,rows:a.value?.direction===`ascending`?[...E(n)].reverse():E(n),"empty-label":`No posts`,label:`Posts`,sort:a.value,"on-sort":o},null,8,[`rows`,`sort`]))}}),Yt=n({__name:`Drawer`,setup(e){let n=T(!1);return(e,i)=>(r(),p(A,null,[S(E(R),{onClick:i[0]||=e=>n.value=!0},{default:t(()=>[...i[2]||=[u(`Read draft`,-1)]]),_:1}),S(E(ve),{title:`Night train`,open:n.value,onClose:i[1]||=e=>n.value=!1},{default:t(()=>[...i[3]||=[u(` The last train left the station at midnight. `,-1)]]),_:1},8,[`open`])],64))}}),Xt=n({__name:`FileUpload`,setup(e){let t={mode:`multipart`,mediaTypes:[`text/plain`],maxBytes:1024},n=T();return(e,a)=>(r(),i(E(Ze),{id:`attachment`,label:`Text file`,config:t,selected:n.value?.name,onSelect:a[0]||=e=>n.value=e},null,8,[`selected`]))}}),Zt=n({__name:`Form`,setup(e){let n=[{key:`title`,label:`Post title`,kind:`text`}],a=T(``),o=T(``),s=T(``);function c(){o.value=a.value.trim()?``:`Enter a title.`,s.value=a.value.trim()}return(e,l)=>(r(),i(E(Le),{fields:n,values:{title:a.value},errors:{title:o.value},onChange:l[0]||=(e,t)=>a.value=String(t),onSubmit:c},{default:t(()=>[l[1]||=f(`button`,{type:`submit`},`Save draft`,-1),f(`output`,null,v(s.value),1)]),_:1},8,[`values`,`errors`]))}}),Qt=n({__name:`FormField`,setup(e){let n=T(`A short story`),a=k(()=>n.value.trim()?``:`Enter a title.`);return(e,o)=>(r(),i(E(B),{label:`Post title`,error:a.value,required:``},{default:t(({fieldId:e,errorId:t})=>[S(E(q),{id:e,modelValue:n.value,"onUpdate:modelValue":o[0]||=e=>n.value=e,required:``,"aria-invalid":!!a.value,"aria-describedby":t},null,8,[`id`,`modelValue`,`aria-invalid`,`aria-describedby`])]),_:1},8,[`error`]))}}),$t=n({__name:`GalleryEditor`,setup(e){let t={field:`attachments`,revision:`1`,canSave:!0,saveUrl:`reorder`,items:[`Introduction`,`Chapter one`].map((e,t)=>({id:String(t+1),label:e,kind:`file`,revision:`1`,position:t+1,previewUrl:``}))},n={async saveGallery(e,n){let{items:r,revision:i}=n,a=r.map(({id:e},n)=>({...t.items.find(t=>t.id===e),position:n+1}));return{status:200,data:{gallery:{...t,items:a,revision:String(Number(i)+1)}}}}};return(e,a)=>(r(),i(E(oe),{id:`files`,label:`Chapters`,gallery:t,options:n}))}}),en=n({__name:`GridLayoutEditor`,setup(e){let t=[{key:`title`,label:`Title`},{key:`author`,label:`Author`}],n=T({});function a(e){n.value=e}return(e,o)=>(r(),i(E(Ie),{columns:t,layout:n.value,"on-layout-change":a},null,8,[`layout`]))}}),tn=n({__name:`HtmlEditor`,setup(e){let t=T(`<p>Night train</p>`);return(e,n)=>(r(),i(E(ie),{id:`sample-html`,label:`Introduction`,value:t.value,onChange:n[0]||=e=>t.value=e},null,8,[`value`]))}}),nn=n({__name:`Icon`,setup(e){let t=T(!1);return(e,n)=>(r(),p(`button`,{type:`button`,class:`flint-button`,onClick:n[0]||=e=>t.value=!t.value},[S(E(N),{name:t.value?`moon`:`sun`},null,8,[`name`]),u(` `+v(t.value?`Night`:`Day`),1)]))}}),rn=n({__name:`IconButton`,setup(e){let t=T(!1);return(e,n)=>(r(),i(E(Z),{icon:t.value?`check`:`star`,label:t.value?`Saved`:`Save for later`,"aria-pressed":t.value,onClick:n[0]||=e=>t.value=!t.value},null,8,[`icon`,`label`,`aria-pressed`]))}}),an=n({__name:`Input`,setup(e){let t=T(`Night train`);return(e,n)=>(r(),p(A,null,[f(`label`,null,[n[1]||=u(` Title `,-1),S(E(q),{modelValue:t.value,"onUpdate:modelValue":n[0]||=e=>t.value=e},null,8,[`modelValue`])]),f(`output`,null,v(t.value.length)+` characters`,1)],64))}}),on=n({__name:`Modal`,setup(e){let n=T(!1);return(e,i)=>(r(),p(A,null,[S(E(R),{onClick:i[0]||=e=>n.value=!0},{default:t(()=>[...i[2]||=[u(`Read draft`,-1)]]),_:1}),S(E(L),{title:`Night train`,open:n.value,onClose:i[1]||=e=>n.value=!1},{default:t(()=>[...i[3]||=[u(` The last train left the station at midnight. `,-1)]]),_:1},8,[`open`])],64))}}),sn=n({__name:`PageHeader`,setup(e){let n=T(2);return(e,a)=>(r(),i(E(U),{title:`Articles`,hint:n.value+` drafts`},{default:t(()=>[S(E(R),{icon:`plus`,onClick:a[0]||=e=>n.value++},{default:t(()=>[...a[1]||=[u(`Add draft`,-1)]]),_:1})]),_:1},8,[`hint`]))}}),cn=n({__name:`Panel`,setup(e){return(e,n)=>(r(),i(E(ge),{title:`Delivery`},{default:t(()=>[...n[0]||=[f(`details`,null,[f(`summary`,null,`Delivery instructions`),u(` Leave the order at reception. `)],-1)]]),_:1}))}}),ln=n({__name:`ProfileForm`,setup(e){let n=T({name:`Anne`}),a=T(``);return(e,o)=>(r(),i(E(Re),{fields:[{key:`name`,label:`Display name`}],values:n.value,onChange:o[0]||=(e,t)=>n.value[e]=t,onSubmit:o[1]||=e=>a.value=String(n.value.name)},{default:t(()=>[S(E(R),{type:`submit`},{default:t(()=>[...o[2]||=[u(`Save name`,-1)]]),_:1}),f(`output`,null,v(a.value),1)]),_:1},8,[`values`]))}}),un={key:0,role:`status`},dn=n({__name:`RecordActionButton`,setup(e){let t={collectionUrl:`/posts`,action:{key:`publish`,label:`Publish`},rows:[{id:`7`,revision:`1`,stale:!0}]},n=T(t);async function i(){return n.value={...t,rows:[]},n.value}return(e,t)=>(r(),p(A,null,[S(E(Vt),{action:n.value,"record-id":`7`,"on-refresh":i},null,8,[`action`]),n.value.rows.length?O(``,!0):(r(),p(`p`,un,`Already published`))],64))}}),fn=n({__name:`RichTextEditor`,setup(e){let n=T(``);return(e,a)=>(r(),i(E(B),{id:`sample-body`,label:`Article`},{default:t(()=>[S(E(Qe),{id:`sample-body`,modelValue:n.value,"onUpdate:modelValue":a[0]||=e=>n.value=e},null,8,[`modelValue`])]),_:1}))}}),pn=n({__name:`SectionEditor`,setup(e){let t={key:`delivery`,saveUrl:``,snapshot:`1`,values:{note:`Reception`}},n=[{key:`note`,label:`Delivery note`}];async function a({values:e,version:t}){let n=String(e.note).trim();return n?{status:200,data:{values:{note:n},version:String(Number(t)+1)}}:{status:422,data:{errors:{note:`Enter a note.`}}}}return(e,o)=>(r(),i(E(ot),{section:t,fields:n,save:a}))}}),mn=n({__name:`Select`,setup(e){let n=T(`draft`);return(e,i)=>(r(),p(`label`,null,[i[2]||=u(` Visibility `,-1),S(E(Y),{modelValue:n.value,"onUpdate:modelValue":i[0]||=e=>n.value=e},{default:t(()=>[...i[1]||=[f(`option`,{value:`draft`},`Draft`,-1),f(`option`,{value:`published`},`Published`,-1)]]),_:1},8,[`modelValue`])]))}}),hn=n({__name:`Shell`,props:{shell:{},onBack:{type:Function}},setup(e){return(n,o)=>(r(),i(E(be),a(e.shell,{title:`Newsroom`}),{default:t(()=>[S(E(U),{title:`Newsroom`},{default:t(()=>[S(E(R),{onClick:e.onBack},{default:t(()=>[...o[0]||=[u(`Back to gallery`,-1)]]),_:1},8,[`onClick`])]),_:1})]),_:1},16))}}),gn=n({__name:`Tabs`,setup(e){let n=[{key:`draft`,label:`Drafts`},{key:`live`,label:`Published`}];return(e,a)=>(r(),i(E(I),{items:n,label:`Articles`},{default:t(({item:e})=>[u(v(e.key===`draft`?`Night train`:`A weekend by the coast`),1)]),_:1}))}}),_n=n({__name:`Tooltip`,setup(e){let n=T(0);return(e,i)=>(r(),p(A,null,[S(E(X),{text:`Reload the list`},{default:t(({id:e})=>[S(E(Z),{icon:`refresh`,label:`Refresh`,"aria-describedby":e,onClick:i[0]||=e=>n.value++},null,8,[`aria-describedby`])]),_:1}),f(`output`,null,`Refreshes · `+v(n.value),1)],64))}}),vn=n({__name:`TreePicker`,setup(e){let t=async({parent:e})=>({nodes:e===`1`?[{id:`2`,parentId:`1`,label:`Travel`,hasChildren:!1,selectable:!0}]:[{id:`1`,label:`Articles`,hasChildren:!0,selectable:!1}]}),n=T(null);return(e,a)=>(r(),i(E(ce),{id:`section`,modelValue:n.value,"onUpdate:modelValue":a[0]||=e=>n.value=e,label:`Section`,source:t},null,8,[`modelValue`]))}}),yn=`import { useState } from 'react'
import { Alert, Button } from '@assurrussa/flint-react'

export default function Example() {
  const [ready, setReady] = useState(false)
  return (
    <Alert tone={ready ? 'success' : 'info'} role="status"
      actions={<Button variant="secondary" onClick={() => setReady(!ready)}>
        {ready ? 'Reset' : 'Mark as ready'}
      </Button>}>
      {ready ? 'Your draft is ready.' : 'Waiting for review.'}
    </Alert>
  )
}
`,bn=`import { useState } from 'react'
import { Badge, Checkbox } from '@assurrussa/flint-react'

export default function Example() {
  const [done, setDone] = useState(false)
  return (
    <>
      <Checkbox checked={done} onChange={event => setDone(event.currentTarget.checked)}>Reviewed</Checkbox>
      <Badge tone={done ? 'success' : 'warning'}>{done ? 'Ready' : 'Pending'}</Badge>
    </>
  )
}
`,xn=`import { useRef, useState } from 'react'
import { BatchEditor, type BatchEditDescriptor, type BatchEditRecordInput, type PanelRequestOptions } from '@assurrussa/flint-react'

export default function Example() {
  const [edit] = useState<BatchEditDescriptor>({
    columns: [{ key: 'title', label: 'Title', kind: 'text' }],
    rows: { '7': { id: '7', revision: '1', values: { title: 'Night train' } } },
    previewUrl: 'preview', applyUrl: 'apply',
  })
  const latest = useRef(edit)
  // The two replies live in memory. In a panel use the server descriptor and omit request.
  async function request<T>(url: string, options?: PanelRequestOptions) {
    const { records: [record] } = options?.body as { records: BatchEditRecordInput[] }
    const row = latest.current.rows[record.id]
    const changes = { title: { from: row.values.title, to: record.values.title } }
    if (url === 'apply') {
      const revision = String(Number(row.revision) + 1)
      latest.current = { ...edit, rows: { '7': { ...row, values: record.values, revision } } }
    }
    const data = url === 'preview'
      ? { rows: [{ id: row.id, revision: row.revision, changes }], confirmation: 'reviewed' }
      : { updated: 1, revisions: { '7': latest.current.rows['7'].revision } }
    return { response: { status: 200, ok: true }, data: data as T }
  }
  return <BatchEditor edit={edit} rows={[{ id: '7', label: 'Post 7' }]} request={request}
    onRefresh={async () => latest.current} />
}
`,Sn=`import { useState } from 'react'
import { Button } from '@assurrussa/flint-react'

export default function Example() {
  const [drafts, setDrafts] = useState(1)
  return (
    <Button icon="plus" onClick={() => setDrafts(drafts + 1)}>
      Add draft ({drafts})
    </Button>
  )
}
`,Cn=`import { useState } from 'react'
import { Checkbox } from '@assurrussa/flint-react'

export default function Example() {
  const [subscribed, setSubscribed] = useState(true)
  return (
    <Checkbox checked={subscribed} onChange={event => setSubscribed(event.currentTarget.checked)}>
      Email me weekly
    </Checkbox>
  )
}
`,wn=`import { useState } from 'react'
import { ChoicePicker, type ChoiceValue } from '@assurrussa/flint-react'

const authors = [{ label: 'Anne', value: '7' }, { label: 'Mark', value: '9' }]
async function search(term: string) {
  return authors.filter(author => author.label.toLowerCase().includes(term.toLowerCase()))
}

export default function Example() {
  const [author, setAuthor] = useState<ChoiceValue>(null)
  return <ChoicePicker id="author" label="Author" source={search} value={author} onChange={setAuthor} />
}
`,Tn=`import { useState } from 'react'
import { DataGrid, type GridSort } from '@assurrussa/flint-react/datagrid'

export default function Example() {
  const columns = [{ key: 'title', label: 'Title', sortable: true }]
  const rows = ['Weekend', 'Night train'].map((title, id) => ({ id: String(id), values: { title } }))
  const [sort, setSort] = useState<GridSort>()
  return (
    <DataGrid columns={columns} rows={sort?.direction === 'ascending' ? [...rows].reverse() : rows}
      emptyLabel="No posts" label="Posts" sort={sort} onSort={setSort} />
  )
}
`,En=`import { useState } from 'react'
import { Button, Drawer } from '@assurrussa/flint-react'

export default function Example() {
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button onClick={() => setOpen(true)}>Read draft</Button>
      <Drawer title="Night train" open={open} onClose={() => setOpen(false)}>
        The last train left the station at midnight.
      </Drawer>
    </>
  )
}
`,Dn=`import { useState } from 'react'
import { FileUpload } from '@assurrussa/flint-react'

export default function Example() {
  const config = { mode: 'multipart' as const, mediaTypes: ['text/plain'], maxBytes: 1024 }
  const [file, setFile] = useState<File>()
  return (
    <FileUpload id="attachment" label="Text file" config={config}
      selected={file?.name} onSelect={setFile} />
  )
}
`,On=`import { useState } from 'react'
import { Form, type FormField } from '@assurrussa/flint-react/form'

const fields: FormField[] = [{ key: 'title', label: 'Post title', kind: 'text' }]

export default function Example() {
  const [title, setTitle] = useState('')
  const [error, setError] = useState('')
  const [draft, save] = useState('')

  function submit() {
    setError(title.trim() ? '' : 'Enter a title.')
    save(title.trim())
  }

  return (
    <Form fields={fields} values={{ title }} errors={{ title: error }}
      onChange={(_, value) => setTitle(String(value))} onSubmit={submit}>
      <button type="submit">Save draft</button>
      <output>{draft}</output>
    </Form>
  )
}
`,kn=`import { useId, useState } from 'react'
import { FormField, Input } from '@assurrussa/flint-react'

export default function Example() {
  const id = useId()
  const [title, setTitle] = useState('A short story')
  const error = title.trim() ? '' : 'Enter a title.'
  return (
    <FormField id={id} label="Post title" error={error} required>
      <Input id={id} value={title} required aria-invalid={!!error}
        aria-describedby={error ? id + '-error' : undefined}
        onChange={event => setTitle(event.currentTarget.value)} />
    </FormField>
  )
}
`,An=`import { GalleryEditor, type GalleryState, type GalleryEditorOptions } from '@assurrussa/flint-react'

export default function Example() {
  const gallery: GalleryState = {
    field: 'attachments', revision: '1', canSave: true, saveUrl: 'reorder',
    items: ['Introduction', 'Chapter one'].map((label, index) => ({
      id: String(index + 1), label, kind: 'file', revision: '1', position: index + 1, previewUrl: '',
    })),
  }
  // Keep this example local. Omit options to use the server's save URL.
  const options: GalleryEditorOptions = {
    async saveGallery(_, body) {
      const { items, revision } = body as { items: { id: string }[], revision: string }
      const ordered = items.map(({ id }, index) => ({
        ...gallery.items.find(item => item.id === id)!, position: index + 1,
      }))
      const next = { ...gallery, items: ordered, revision: String(Number(revision) + 1) }
      return { status: 200, data: { gallery: next } }
    },
  }
  return <GalleryEditor id="files" label="Chapters" gallery={gallery} options={options} />
}
`,jn=`import { useState } from 'react'
import { GridLayoutEditor, type GridLayout } from '@assurrussa/flint-react/datagrid'

export default function Example() {
  const columns = [{ key: 'title', label: 'Title' }, { key: 'author', label: 'Author' }]
  const [layout, setLayout] = useState<GridLayout>({})
  return <GridLayoutEditor columns={columns} layout={layout} onLayoutChange={setLayout} />
}
`,Mn=`import { useState } from 'react'
import { HtmlEditor } from '@assurrussa/flint-react'

export default function Example() {
  const [source, setSource] = useState('<p>Night train</p>')
  return <HtmlEditor id="sample-html" label="Introduction" value={source} change={setSource} />
}
`,Nn=`import { useState } from 'react'
import { Icon } from '@assurrussa/flint-react'

export default function Example() {
  const [night, setNight] = useState(false)
  return (
    <button type="button" className="flint-button" onClick={() => setNight(!night)}>
      <Icon name={night ? 'moon' : 'sun'} />
      {night ? 'Night' : 'Day'}
    </button>
  )
}
`,Pn=`import { useState } from 'react'
import { IconButton } from '@assurrussa/flint-react'

export default function Example() {
  const [saved, setSaved] = useState(false)
  return (
    <IconButton icon={saved ? 'check' : 'star'} label={saved ? 'Saved' : 'Save for later'}
      aria-pressed={saved} onClick={() => setSaved(!saved)} />
  )
}
`,Fn=`import { useState } from 'react'
import { Input } from '@assurrussa/flint-react'

export default function Example() {
  const [title, setTitle] = useState('Night train')
  return (
    <>
      <label>
        Title
        <Input value={title} onChange={event => setTitle(event.currentTarget.value)} />
      </label>
      <output>{title.length} characters</output>
    </>
  )
}
`,In=`import { useState } from 'react'
import { Button, Modal } from '@assurrussa/flint-react'

export default function Example() {
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button onClick={() => setOpen(true)}>Read draft</Button>
      <Modal title="Night train" open={open} onClose={() => setOpen(false)}>
        The last train left the station at midnight.
      </Modal>
    </>
  )
}
`,Ln=`import { useState } from 'react'
import { Button, PageHeader } from '@assurrussa/flint-react'

export default function Example() {
  const [count, setCount] = useState(2)
  return (
    <PageHeader title="Articles" hint={count + ' drafts'}>
      <Button icon="plus" onClick={() => setCount(count + 1)}>Add draft</Button>
    </PageHeader>
  )
}
`,Rn=`import { Panel } from '@assurrussa/flint-react'

export default function Example() {
  return (
    <Panel title="Delivery">
      <details>
        <summary>Delivery instructions</summary>
        Leave the order at reception.
      </details>
    </Panel>
  )
}
`,zn=`import { useState } from 'react'
import { ProfileForm, Button, type ProfileValues } from '@assurrussa/flint-react'

export default function Example() {
  const [values, setValues] = useState<ProfileValues>({ name: 'Anne' })
  const [saved, setSaved] = useState('')
  return (
    <ProfileForm fields={[{ key: 'name', label: 'Display name' }]} values={values}
      onChange={(key, value) => setValues({ ...values, [key]: value })}
      onSubmit={() => setSaved(String(values.name))}>
      <Button type="submit">Save name</Button>
      <output>{saved}</output>
    </ProfileForm>
  )
}
`,Bn=`import { useState } from 'react'
import { RecordActionButton, type ActionDescriptor } from '@assurrussa/flint-react'

export default function Example() {
  const stale: ActionDescriptor = {
    collectionUrl: '/posts', action: { key: 'publish', label: 'Publish' },
    rows: [{ id: '7', revision: '1', stale: true }],
  }
  const [action, setAction] = useState(stale)
  async function refresh() {
    // A fresh server read can remove the action after someone else publishes.
    const latest = { ...stale, rows: [] }
    setAction(latest)
    return latest
  }
  return (
    <>
      <RecordActionButton action={action} recordId="7" onRefresh={refresh} />
      {!action.rows.length && <p role="status">Already published</p>}
    </>
  )
}
`,Vn=`import { useState } from 'react'
import { FormField, RichTextEditor } from '@assurrussa/flint-react'

export default function Example() {
  const [body, setBody] = useState('')
  return (
    <FormField id="sample-body" label="Article">
      <RichTextEditor id="sample-body" value={body} onChange={setBody} />
    </FormField>
  )
}
`,Hn=`import { SectionEditor, type SectionRequest } from '@assurrussa/flint-react'

export default function Example() {
  const section = { key: 'delivery', saveUrl: '', snapshot: '1', values: { note: 'Reception' } }
  const fields = [{ key: 'note', label: 'Delivery note' }]
  async function save({ values, version }: SectionRequest) {
    const note = String(values.note).trim()
    if (!note) return { status: 422, data: { errors: { note: 'Enter a note.' } } }
    return { status: 200, data: { values: { note }, version: String(Number(version) + 1) } }
  }
  return <SectionEditor section={section} fields={fields} save={save} />
}
`,Un=`import { useState } from 'react'
import { Select } from '@assurrussa/flint-react'

export default function Example() {
  const [mode, setMode] = useState('draft')
  return (
    <label>
      Visibility
      <Select value={mode} onChange={event => setMode(event.currentTarget.value)}>
        <option value="draft">Draft</option>
        <option value="published">Published</option>
      </Select>
    </label>
  )
}
`,Wn=`import { Shell, PageHeader, Button, type ShellProps } from '@assurrussa/flint-react'

export default function Example({ shell, onBack }: { shell: ShellProps, onBack: () => void }) {
  return (
    <Shell {...shell} title="Newsroom">
      <PageHeader title="Newsroom">
        <Button onClick={onBack}>Back to gallery</Button>
      </PageHeader>
    </Shell>
  )
}
`,Gn=`import { Tabs } from '@assurrussa/flint-react'

export default function Example() {
  const items = [{ key: 'draft', label: 'Drafts' }, { key: 'live', label: 'Published' }]
  return (
    <Tabs items={items} label="Articles">
      {item => item.key === 'draft' ? 'Night train' : 'A weekend by the coast'}
    </Tabs>
  )
}
`,Kn=`import { useState } from 'react'
import { IconButton, Tooltip } from '@assurrussa/flint-react'

export default function Example() {
  const [count, setCount] = useState(0)
  return (
    <>
      <Tooltip text="Reload the list">
        {id => <IconButton icon="refresh" label="Refresh" aria-describedby={id}
          onClick={() => setCount(count + 1)} />}
      </Tooltip>
      <output>Refreshes · {count}</output>
    </>
  )
}
`,qn=`import { useState } from 'react'
import { TreePicker, type TreeSource, type ChoiceValue } from '@assurrussa/flint-react'

const sections: TreeSource = async ({ parent }) => ({
  nodes: parent === '1'
    ? [{ id: '2', parentId: '1', label: 'Travel', hasChildren: false, selectable: true }]
    : [{ id: '1', label: 'Articles', hasChildren: true, selectable: false }],
})

export default function Example() {
  const [section, setSection] = useState<ChoiceValue>(null)
  return <TreePicker id="section" label="Section" source={sections} value={section} onChange={setSection} />
}
`,Jn=`<script setup lang="ts">
import { ref } from 'vue'
import { Alert, Button } from '@assurrussa/flint-vue'

const ready = ref(false)
<\/script>

<template>
  <Alert :tone="ready ? 'success' : 'info'" role="status">
    {{ ready ? 'Your draft is ready.' : 'Waiting for review.' }}
    <template #actions>
      <Button variant="secondary" @click="ready = !ready">
        {{ ready ? 'Reset' : 'Mark as ready' }}
      </Button>
    </template>
  </Alert>
</template>
`,Yn=`<script setup lang="ts">
import { ref } from 'vue'
import { Badge, Checkbox } from '@assurrussa/flint-vue'

const done = ref(false)
<\/script>

<template>
  <Checkbox v-model="done">Reviewed</Checkbox>
  <Badge :tone="done ? 'success' : 'warning'">{{ done ? 'Ready' : 'Pending' }}</Badge>
</template>
`,Xn=`<script setup lang="ts">
import { BatchEditor, type BatchEditDescriptor, type BatchEditRecordInput, type PanelRequestOptions } from '@assurrussa/flint-vue'

const edit: BatchEditDescriptor = {
  columns: [{ key: 'title', label: 'Title', kind: 'text' }],
  rows: { '7': { id: '7', revision: '1', values: { title: 'Night train' } } },
  previewUrl: 'preview', applyUrl: 'apply',
}
let latest = edit
// The two replies live in memory. In a panel use the server descriptor and omit request.
async function request<T>(url: string, options?: PanelRequestOptions) {
  const { records: [record] } = options?.body as { records: BatchEditRecordInput[] }
  const row = latest.rows[record.id]
  const changes = { title: { from: row.values.title, to: record.values.title } }
  if (url === 'apply') {
    const revision = String(Number(row.revision) + 1)
    latest = { ...edit, rows: { '7': { ...row, values: record.values, revision } } }
  }
  const data = url === 'preview'
    ? { rows: [{ id: row.id, revision: row.revision, changes }], confirmation: 'reviewed' }
    : { updated: 1, revisions: { '7': latest.rows['7'].revision } }
  return { response: { status: 200, ok: true }, data: data as T }
}
<\/script>

<template>
  <BatchEditor :edit="edit" :rows="[{ id: '7', label: 'Post 7' }]" :request="request"
    :on-refresh="async () => latest" />
</template>
`,Zn=`<script setup lang="ts">
import { ref } from 'vue'
import { Button } from '@assurrussa/flint-vue'

const drafts = ref(1)
<\/script>

<template>
  <Button icon="plus" @click="drafts++">Add draft ({{ drafts }})</Button>
</template>
`,Qn=`<script setup lang="ts">
import { ref } from 'vue'
import { Checkbox } from '@assurrussa/flint-vue'

const subscribed = ref(true)
<\/script>

<template>
  <Checkbox v-model="subscribed">Email me weekly</Checkbox>
</template>
`,$n=`<script setup lang="ts">
import { ref } from 'vue'
import { ChoicePicker, type ChoiceValue } from '@assurrussa/flint-vue'

const authors = [{ label: 'Anne', value: '7' }, { label: 'Mark', value: '9' }]
async function search(term: string) {
  return authors.filter(author => author.label.toLowerCase().includes(term.toLowerCase()))
}
const author = ref<ChoiceValue>(null)
<\/script>

<template>
  <ChoicePicker id="author" v-model="author" label="Author" :source="search" />
</template>
`,er=`<script setup lang="ts">
import { ref } from 'vue'
import { DataGrid, type GridSort } from '@assurrussa/flint-vue/datagrid'

const columns = [{ key: 'title', label: 'Title', sortable: true }]
const rows = ['Weekend', 'Night train'].map((title, id) => ({ id: String(id), values: { title } }))
const sort = ref<GridSort>()
function sortBy(value: GridSort) {
  sort.value = value
}
<\/script>

<template>
  <DataGrid :columns="columns" :rows="sort?.direction === 'ascending' ? [...rows].reverse() : rows"
    empty-label="No posts" label="Posts" :sort="sort" :on-sort="sortBy" />
</template>
`,tr=`<script setup lang="ts">
import { ref } from 'vue'
import { Button, Drawer } from '@assurrussa/flint-vue'

const open = ref(false)
<\/script>

<template>
  <Button @click="open = true">Read draft</Button>
  <Drawer title="Night train" :open="open" @close="open = false">
    The last train left the station at midnight.
  </Drawer>
</template>
`,nr=`<script setup lang="ts">
import { ref } from 'vue'
import { FileUpload } from '@assurrussa/flint-vue'

const config = { mode: 'multipart' as const, mediaTypes: ['text/plain'], maxBytes: 1024 }
const file = ref<File>()
<\/script>

<template>
  <FileUpload id="attachment" label="Text file" :config="config"
    :selected="file?.name" @select="file = $event" />
</template>
`,rr=`<script setup lang="ts">
import { ref } from 'vue'
import { Form, type FormField } from '@assurrussa/flint-vue/form'

const fields: FormField[] = [{ key: 'title', label: 'Post title', kind: 'text' }]
const title = ref('')
const error = ref('')
const draft = ref('')

function submit() {
  error.value = title.value.trim() ? '' : 'Enter a title.'
  draft.value = title.value.trim()
}
<\/script>

<template>
  <Form :fields="fields" :values="{ title }" :errors="{ title: error }"
    @change="(_, value) => title = String(value)" @submit="submit">
    <button type="submit">Save draft</button>
    <output>{{ draft }}</output>
  </Form>
</template>
`,ir=`<script setup lang="ts">
import { computed, ref } from 'vue'
import { FormField, Input } from '@assurrussa/flint-vue'

const title = ref('A short story')
const error = computed(() => title.value.trim() ? '' : 'Enter a title.')
<\/script>

<template>
  <FormField v-slot="{ fieldId, errorId }" label="Post title" :error="error" required>
    <Input :id="fieldId" v-model="title" required :aria-invalid="!!error" :aria-describedby="errorId" />
  </FormField>
</template>
`,ar=`<script setup lang="ts">
import { GalleryEditor, type GalleryState, type GalleryEditorOptions } from '@assurrussa/flint-vue'

const gallery: GalleryState = {
  field: 'attachments', revision: '1', canSave: true, saveUrl: 'reorder',
  items: ['Introduction', 'Chapter one'].map((label, index) => ({
    id: String(index + 1), label, kind: 'file', revision: '1', position: index + 1, previewUrl: '',
  })),
}
// Keep this example local. Omit options to use the server's save URL.
const options: GalleryEditorOptions = {
  async saveGallery(_, body) {
    const { items, revision } = body as { items: { id: string }[], revision: string }
    const ordered = items.map(({ id }, index) => ({
      ...gallery.items.find(item => item.id === id)!, position: index + 1,
    }))
    const next = { ...gallery, items: ordered, revision: String(Number(revision) + 1) }
    return { status: 200, data: { gallery: next } }
  },
}
<\/script>

<template>
  <GalleryEditor id="files" label="Chapters" :gallery="gallery" :options="options" />
</template>
`,or=`<script setup lang="ts">
import { ref } from 'vue'
import { GridLayoutEditor, type GridLayout } from '@assurrussa/flint-vue/datagrid'

const columns = [{ key: 'title', label: 'Title' }, { key: 'author', label: 'Author' }]
const layout = ref<GridLayout>({})
function update(value: GridLayout) {
  layout.value = value
}
<\/script>

<template>
  <GridLayoutEditor :columns="columns" :layout="layout" :on-layout-change="update" />
</template>
`,sr=`<script setup lang="ts">
import { ref } from 'vue'
import { HtmlEditor } from '@assurrussa/flint-vue'

const source = ref('<p>Night train</p>')
<\/script>

<template>
  <HtmlEditor id="sample-html" label="Introduction" :value="source" @change="source = $event" />
</template>
`,cr=`<script setup lang="ts">
import { ref } from 'vue'
import { Icon } from '@assurrussa/flint-vue'

const night = ref(false)
<\/script>

<template>
  <button type="button" class="flint-button" @click="night = !night">
    <Icon :name="night ? 'moon' : 'sun'" />
    {{ night ? 'Night' : 'Day' }}
  </button>
</template>
`,lr=`<script setup lang="ts">
import { ref } from 'vue'
import { IconButton } from '@assurrussa/flint-vue'

const saved = ref(false)
<\/script>

<template>
  <IconButton :icon="saved ? 'check' : 'star'" :label="saved ? 'Saved' : 'Save for later'"
    :aria-pressed="saved" @click="saved = !saved" />
</template>
`,ur=`<script setup lang="ts">
import { ref } from 'vue'
import { Input } from '@assurrussa/flint-vue'

const title = ref('Night train')
<\/script>

<template>
  <label>
    Title
    <Input v-model="title" />
  </label>
  <output>{{ title.length }} characters</output>
</template>
`,dr=`<script setup lang="ts">
import { ref } from 'vue'
import { Button, Modal } from '@assurrussa/flint-vue'

const open = ref(false)
<\/script>

<template>
  <Button @click="open = true">Read draft</Button>
  <Modal title="Night train" :open="open" @close="open = false">
    The last train left the station at midnight.
  </Modal>
</template>
`,fr=`<script setup lang="ts">
import { ref } from 'vue'
import { Button, PageHeader } from '@assurrussa/flint-vue'

const count = ref(2)
<\/script>

<template>
  <PageHeader title="Articles" :hint="count + ' drafts'">
    <Button icon="plus" @click="count++">Add draft</Button>
  </PageHeader>
</template>
`,pr=`<script setup lang="ts">
import { Panel } from '@assurrussa/flint-vue'
<\/script>

<template>
  <Panel title="Delivery">
    <details>
      <summary>Delivery instructions</summary>
      Leave the order at reception.
    </details>
  </Panel>
</template>
`,mr=`<script setup lang="ts">
import { ref } from 'vue'
import { ProfileForm, Button, type ProfileValues } from '@assurrussa/flint-vue'

const values = ref<ProfileValues>({ name: 'Anne' })
const saved = ref('')
<\/script>

<template>
  <ProfileForm :fields="[{ key: 'name', label: 'Display name' }]" :values="values"
    @change="(key, value) => values[key] = value" @submit="saved = String(values.name)">
    <Button type="submit">Save name</Button>
    <output>{{ saved }}</output>
  </ProfileForm>
</template>
`,hr=`<script setup lang="ts">
import { ref } from 'vue'
import { RecordActionButton, type ActionDescriptor } from '@assurrussa/flint-vue'

const stale: ActionDescriptor = {
  collectionUrl: '/posts', action: { key: 'publish', label: 'Publish' },
  rows: [{ id: '7', revision: '1', stale: true }],
}
const action = ref(stale)
async function refresh() {
  // A fresh server read can remove the action after someone else publishes.
  action.value = { ...stale, rows: [] }
  return action.value
}
<\/script>

<template>
  <RecordActionButton :action="action" record-id="7" :on-refresh="refresh" />
  <p v-if="!action.rows.length" role="status">Already published</p>
</template>
`,gr=`<script setup lang="ts">
import { ref } from 'vue'
import { FormField, RichTextEditor } from '@assurrussa/flint-vue'

const body = ref('')
<\/script>

<template>
  <FormField id="sample-body" label="Article">
    <RichTextEditor id="sample-body" v-model="body" />
  </FormField>
</template>
`,_r=`<script setup lang="ts">
import { SectionEditor, type SectionRequest } from '@assurrussa/flint-vue'

const section = { key: 'delivery', saveUrl: '', snapshot: '1', values: { note: 'Reception' } }
const fields = [{ key: 'note', label: 'Delivery note' }]
async function save({ values, version }: SectionRequest) {
  const note = String(values.note).trim()
  if (!note) return { status: 422, data: { errors: { note: 'Enter a note.' } } }
  return { status: 200, data: { values: { note }, version: String(Number(version) + 1) } }
}
<\/script>

<template>
  <SectionEditor :section="section" :fields="fields" :save="save" />
</template>
`,vr=`<script setup lang="ts">
import { ref } from 'vue'
import { Select } from '@assurrussa/flint-vue'

const mode = ref('draft')
<\/script>

<template>
  <label>
    Visibility
    <Select v-model="mode">
      <option value="draft">Draft</option>
      <option value="published">Published</option>
    </Select>
  </label>
</template>
`,yr=`<script setup lang="ts">
import { Shell, PageHeader, Button, type ShellProps } from '@assurrussa/flint-vue'

defineProps<{ shell: ShellProps, onBack: () => void }>()
<\/script>

<template>
  <Shell v-bind="shell" title="Newsroom">
    <PageHeader title="Newsroom">
      <Button @click="onBack">Back to gallery</Button>
    </PageHeader>
  </Shell>
</template>
`,br=`<script setup lang="ts">
import { Tabs } from '@assurrussa/flint-vue'

const items = [{ key: 'draft', label: 'Drafts' }, { key: 'live', label: 'Published' }]
<\/script>

<template>
  <Tabs v-slot="{ item }" :items="items" label="Articles">
    {{ item.key === 'draft' ? 'Night train' : 'A weekend by the coast' }}
  </Tabs>
</template>
`,xr=`<script setup lang="ts">
import { ref } from 'vue'
import { IconButton, Tooltip } from '@assurrussa/flint-vue'

const count = ref(0)
<\/script>

<template>
  <Tooltip v-slot="{ id }" text="Reload the list">
    <IconButton icon="refresh" label="Refresh" :aria-describedby="id" @click="count++" />
  </Tooltip>
  <output>Refreshes · {{ count }}</output>
</template>
`,Sr=`<script setup lang="ts">
import { ref } from 'vue'
import { TreePicker, type TreeSource, type ChoiceValue } from '@assurrussa/flint-vue'

const sections: TreeSource = async ({ parent }) => ({
  nodes: parent === '1'
    ? [{ id: '2', parentId: '1', label: 'Travel', hasChildren: false, selectable: true }]
    : [{ id: '1', label: 'Articles', hasChildren: true, selectable: false }],
})
const section = ref<ChoiceValue>(null)
<\/script>

<template>
  <TreePicker id="section" v-model="section" label="Section" :source="sections" />
</template>
`,Cr=Object.assign({"./examples/Alert.tsx":yn,"./examples/Badge.tsx":bn,"./examples/BatchEditor.tsx":xn,"./examples/Button.tsx":Sn,"./examples/Checkbox.tsx":Cn,"./examples/ChoicePicker.tsx":wn,"./examples/DataGrid.tsx":Tn,"./examples/Drawer.tsx":En,"./examples/FileUpload.tsx":Dn,"./examples/Form.tsx":On,"./examples/FormField.tsx":kn,"./examples/GalleryEditor.tsx":An,"./examples/GridLayoutEditor.tsx":jn,"./examples/HtmlEditor.tsx":Mn,"./examples/Icon.tsx":Nn,"./examples/IconButton.tsx":Pn,"./examples/Input.tsx":Fn,"./examples/Modal.tsx":In,"./examples/PageHeader.tsx":Ln,"./examples/Panel.tsx":Rn,"./examples/ProfileForm.tsx":zn,"./examples/RecordActionButton.tsx":Bn,"./examples/RichTextEditor.tsx":Vn,"./examples/SectionEditor.tsx":Hn,"./examples/Select.tsx":Un,"./examples/Shell.tsx":Wn,"./examples/Tabs.tsx":Gn,"./examples/Tooltip.tsx":Kn,"./examples/TreePicker.tsx":qn}),wr=Object.assign({"./examples/Alert.vue":Jn,"./examples/Badge.vue":Yn,"./examples/BatchEditor.vue":Xn,"./examples/Button.vue":Zn,"./examples/Checkbox.vue":Qn,"./examples/ChoicePicker.vue":$n,"./examples/DataGrid.vue":er,"./examples/Drawer.vue":tr,"./examples/FileUpload.vue":nr,"./examples/Form.vue":rr,"./examples/FormField.vue":ir,"./examples/GalleryEditor.vue":ar,"./examples/GridLayoutEditor.vue":or,"./examples/HtmlEditor.vue":sr,"./examples/Icon.vue":cr,"./examples/IconButton.vue":lr,"./examples/Input.vue":ur,"./examples/Modal.vue":dr,"./examples/PageHeader.vue":fr,"./examples/Panel.vue":pr,"./examples/ProfileForm.vue":mr,"./examples/RecordActionButton.vue":hr,"./examples/RichTextEditor.vue":gr,"./examples/SectionEditor.vue":_r,"./examples/Select.vue":vr,"./examples/Shell.vue":yr,"./examples/Tabs.vue":br,"./examples/Tooltip.vue":xr,"./examples/TreePicker.vue":Sr}),Tr=Object.keys(Cr).map(e=>e.slice(11,-4)).sort(),Er=[{key:`React`,label:`React`},{key:`Vue`,label:`Vue`}];function Dr(e){return e===`Form`||e===`DataGrid`}function Or(e,t,n=!1){let r=t===`React`?Cr[`./examples/`+e+`.tsx`]:wr[`./examples/`+e+`.vue`];if(!n||!Dr(e))return r;let i=`@assurrussa/flint-`+t.toLowerCase();return r.replaceAll(i+`/`,i+`-components/`)}async function kr(e){let t=e.textContent;try{return await navigator.clipboard.writeText(t),`Code copied`}catch{if(!e.isConnected||e.textContent!==t)return``;e.focus();let n=document.createRange();n.selectNodeContents(e);let r=window.getSelection();return r?.removeAllRanges(),r?.addRange(n),`Code selected. Copy it from the page.`}}var Ar={class:`flint-panel flint-section flint-examples`,"aria-labelledby":`gallery-components`},jr={id:`gallery-components`},Mr={class:`flint-example-workspace`},Nr={"aria-labelledby":`example-preview`},Pr={id:`example-preview`},Fr=[`data-example`],Ir=[`aria-label`],Lr={value:`panel`},Rr={value:`standalone`},zr={role:`status`},Br=n({__name:`ComponentExamples`,props:{modelValue:{required:!0},modelModifiers:{}},emits:d([`openShell`],[`update:modelValue`]),setup(e,{emit:n}){let a=Object.assign({"../shared/examples/Alert.vue":Ht,"../shared/examples/Badge.vue":Ut,"../shared/examples/BatchEditor.vue":Wt,"../shared/examples/Button.vue":Gt,"../shared/examples/Checkbox.vue":Kt,"../shared/examples/ChoicePicker.vue":qt,"../shared/examples/DataGrid.vue":Jt,"../shared/examples/Drawer.vue":Yt,"../shared/examples/FileUpload.vue":Xt,"../shared/examples/Form.vue":Zt,"../shared/examples/FormField.vue":Qt,"../shared/examples/GalleryEditor.vue":$t,"../shared/examples/GridLayoutEditor.vue":en,"../shared/examples/HtmlEditor.vue":tn,"../shared/examples/Icon.vue":nn,"../shared/examples/IconButton.vue":rn,"../shared/examples/Input.vue":an,"../shared/examples/Modal.vue":on,"../shared/examples/PageHeader.vue":sn,"../shared/examples/Panel.vue":cn,"../shared/examples/ProfileForm.vue":ln,"../shared/examples/RecordActionButton.vue":dn,"../shared/examples/RichTextEditor.vue":fn,"../shared/examples/SectionEditor.vue":pn,"../shared/examples/Select.vue":mn,"../shared/examples/Shell.vue":hn,"../shared/examples/Tabs.vue":gn,"../shared/examples/Tooltip.vue":_n,"../shared/examples/TreePicker.vue":vn}),c=w(e,`modelValue`),l=n,{t:d}=P(),m=T(0),h=T(``),g=T(`panel`),_=T(),y=k(()=>a[`../shared/examples/`+c.value+`.vue`]);async function b(){let e=_.value;if(!e)return;let t=await kr(e);e===_.value&&(h.value=t)}return(e,n)=>(r(),p(`section`,Ar,[f(`header`,null,[f(`h2`,jr,v(E(d)(`Explore components`)),1),S(Y,{modelValue:c.value,"onUpdate:modelValue":n[0]||=e=>c.value=e,"aria-label":E(d)(`Select a component`),onChange:n[1]||=e=>h.value=``},{default:t(()=>[(r(!0),p(A,null,s(E(Tr),e=>(r(),p(`option`,{key:e},v(e),1))),128))]),_:1},8,[`modelValue`,`aria-label`])]),f(`div`,Mr,[f(`section`,Nr,[f(`header`,null,[f(`h3`,Pr,v(E(d)(`Live preview`)),1),c.value===`Shell`?O(``,!0):(r(),i(R,{key:0,variant:`secondary`,icon:`refresh`,onClick:n[2]||=e=>m.value++},{default:t(()=>[u(v(E(d)(`Reset preview`)),1)]),_:1}))]),f(`div`,{class:`flint-example-preview`,"data-example":c.value},[c.value===`Shell`?(r(),i(R,{key:0,onClick:n[3]||=e=>l(`openShell`)},{default:t(()=>[u(v(E(d)(`Preview full page`)),1)]),_:1})):(r(),i(o(y.value),{key:c.value+m.value}))],8,Fr)]),f(`section`,{class:`flint-example-source`,"aria-label":E(d)(`Example code`)},[E(Dr)(c.value)?(r(),i(Y,{key:0,modelValue:g.value,"onUpdate:modelValue":n[4]||=e=>g.value=e,"aria-label":E(d)(`Example package`),onChange:n[5]||=e=>h.value=``},{default:t(()=>[f(`option`,Lr,v(E(d)(`Panel SDK`)),1),f(`option`,Rr,v(E(d)(`Standalone components`)),1)]),_:1},8,[`modelValue`,`aria-label`])):O(``,!0),S(I,{items:E(Er),"default-key":`Vue`,label:E(d)(`Example language`),onChange:n[6]||=e=>h.value=``},{default:t(({item:e})=>[(r(),p(`pre`,{key:c.value+e.key+g.value,ref_key:`code`,ref:_,tabindex:`0`},[f(`code`,null,v(E(Or)(c.value,e.key,g.value===`standalone`)),1)]))]),_:1},8,[`items`,`label`]),f(`footer`,null,[f(`span`,zr,v(h.value&&E(d)(h.value)),1),S(R,{variant:`secondary`,onClick:b},{default:t(()=>[u(v(E(d)(`Copy code`)),1)]),_:1})])],8,Ir)])]))}});export{Q as a,Y as c,Ye as d,e as default,_t as i,Xe as l,hn as n,Z as o,At as r,X as s,Br as t,Ue as u};