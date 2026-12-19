import{t as e}from"./gallery-CINhn-Ia.js";import"./SectionConflict-CTVJmx1x.js";import{M as t,N as n,P as r,c as i,d as a,l as o}from"./flint-core-Camm7Gaa.js";import"./sectionEditor-BFr46d1s.js";import{n as s,r as c,t as l}from"./composables-BqInSk9B.js";import{$ as u,A as d,B as f,C as p,F as m,I as h,K as g,O as _,S as v,T as y,U as b,X as x,_ as S,et as C,h as w,k as T,ot as E,p as D,q as O,rt as k,ut as A,v as j,w as M,x as N}from"./vendor-gKRgPX0C.js";var ee={title:`Controls`,target:`gallery-controls`,go:`// Declare fields on the resource. Custom pages compose their own header.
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
</Shell>`},P={title:`Data table`,target:`gallery-table`,go:`// Set Presentation.Grid on a resource. Use readable index field keys.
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
<RecordActionButton :action="action" :record-id="recordId" :on-refresh="reloadAction" />`},F={title:`Status and feedback`,target:`gallery-feedback`,go:`// Configure the built-in record surfaces and form tabs.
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
</Panel>`},I={title:`Field options`,target:`gallery-tools`,go:`// Use a field for fixed choices.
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
</Tooltip>`};function L(e){return[{key:`info`,label:e(`Information`)},{key:`success`,label:e(`Success`)},{key:`warning`,label:e(`Warning`)}]}var R={title:`Stock adjustment`,target:`gallery-stock`,go:`// Resolve both mutation URLs for the current request.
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
</template>`},z={title:`Contact details`,target:`gallery-contact`,go:`// Declare an independent section in an EditLayout tab.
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
</ProfileForm>`},B={title:`Delivery instructions`,target:`gallery-delivery`,go:`delivery := resource.FormSection{Key: "delivery", Title: "Delivery",
    Fields: []string{"instructions"}, SaveIndependently: true}`,react:`// For a custom layout, provide your own load and save callbacks.
const delivery = useSectionEditor(section, { load, save })
useDraftGuard(delivery.state.dirty || delivery.state.saving)`,vue:`<script setup lang="ts">
// For a custom layout, provide your own load and save callbacks.
const delivery = useSectionEditor(section, { load, save })
useDraftGuard(() => delivery.state.value.dirty || delivery.state.value.saving)
<\/script>`},V={title:`HTML`,target:`gallery-html-title`,go:`// Validate submitted HTML against the application's policy.
fields.HTML("annotation", "HTML", fields.Editable(), fields.Required())`,react:`<HtmlEditor id="note" label="HTML" value={html} change={setHtml} required disabled={saving} />`,vue:`<HtmlEditor id="note" label="HTML" :value="html" @change="html = $event" required :disabled="saving" />`},H={title:`Formatted text`,target:`gallery-body-title`,go:`// The compact preset is the default. Article tools include tables and code.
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
<GalleryEditor id="gallery" label="Photos" :gallery="gallery" @saved="setGallery" />`};function U(e){return[ee,P,...e?[R]:[],z,B,V,H,I,F]}var W=[{label:`Go`,key:`go`},{label:`React`,key:`react`},{label:`Vue`,key:`vue`}],G=d({__name:`Select`,props:{modelValue:{},modelModifiers:{}},emits:[`update:modelValue`],setup(e){let t=O(e,`modelValue`);return(e,n)=>C((f(),y(`select`,{"onUpdate:modelValue":n[0]||=e=>t.value=e,class:`flint-select`},[b(e.$slots,`default`)],512)),[[w,t.value]])}}),K=[`id`,`hidden`],q=d({__name:`Tooltip`,props:{text:{}},setup(e){let t=g(),n=k(!1);function r(e){n.value||=(e.stopPropagation(),!0)}return(i,a)=>(f(),y(`span`,{class:`flint-tooltip`,onPointerenter:a[0]||=e=>n.value=!1,onFocusin:a[1]||=e=>n.value=!1,onKeydown:S(r,[`esc`])},[b(i.$slots,`default`,{id:E(t)}),v(`span`,{id:E(t),role:`tooltip`,hidden:n.value},A(e.text),9,K)],32))}}),J=[`aria-label`,`title`],Y=d({__name:`IconButton`,props:{icon:{},label:{}},setup(e){return(n,r)=>(f(),y(`button`,{type:`button`,class:`flint-icon-button`,"aria-label":e.label,title:e.label},[T(t,{name:e.icon},null,8,[`name`])],8,J))}}),te={class:`flint-checkbox`},X=d({inheritAttrs:!1,__name:`Checkbox`,props:{modelValue:{type:Boolean},modelModifiers:{}},emits:[`update:modelValue`],setup(e){let t=O(e,`modelValue`);return(e,n)=>(f(),y(`label`,te,[C(v(`input`,m(e.$attrs,{"onUpdate:modelValue":n[0]||=e=>t.value=e,type:`checkbox`}),null,16),[[D,t.value]]),b(e.$slots,`default`)]))}});function Z(e){return{async preview({values:t,signal:n}){let{response:i,data:a}=await r(e.preview,{method:`POST`,body:t,signal:n});return{status:i.status,data:a}},async apply({values:t,signal:n,requestId:i,version:a}){let{response:o,data:s}=await r(e.apply,{method:`POST`,body:{...t,requestId:i,version:a},signal:n});return{status:o.status,data:s}}}}var Q={id:`gallery-stock`},ne={id:`gallery-current`},re={class:`flint-gallery-adjust`},ie=[`value`,`disabled`,`aria-invalid`,`aria-describedby`],ae={key:0,role:`status`},oe={key:0,class:`flint-alert`,role:`alert`},se=d({__name:`GalleryCommand`,props:{routes:{},quantity:{}},emits:[`apply`],setup(e,{emit:t}){let r=e,c=t,{t:d}=n(),{state:m,setValue:g,preview:b,confirm:S}=l({quantity:25},Z(r.routes)),C=N(()=>Number(m.value.values.quantity)),w=k(),D=N(()=>m.value.errors.quantity);s(()=>m.value.dirty||m.value.busy),x(()=>m.value.applied,e=>{e&&c(`apply`,C.value)}),x(D,e=>{e&&w.value?.focus()},{flush:`post`});async function O(){g(`quantity`,C.value),await h(),w.value?.focus()}return(t,n)=>(f(),y(`form`,{class:`flint-panel flint-section flint-gallery-stock`,"aria-labelledby":`gallery-stock`,onSubmit:n[1]||=j((...e)=>E(b)&&E(b)(...e),[`prevent`])},[v(`div`,null,[v(`h2`,Q,A(E(d)(`Stock adjustment`)),1),v(`p`,ne,A(E(d)(`Desk lamp`))+` · LT-002 · `+A(E(d)(`In stock`))+` · `+A(e.quantity),1)]),v(`div`,re,[T(o,{id:`gallery-quantity`,label:E(d)(`New quantity`),error:D.value&&E(d)(D.value)},{default:u(()=>[v(`input`,{id:`gallery-quantity`,ref_key:`input`,ref:w,type:`number`,value:C.value,disabled:E(m).locked||E(m).applied,"aria-invalid":!!D.value,"aria-describedby":D.value?`gallery-quantity-error`:`gallery-current`,onInput:n[0]||=e=>E(g)(`quantity`,Number(e.target.value))},null,40,ie)]),_:1},8,[`label`,`error`]),E(m).applied?(f(),y(`p`,ae,A(E(d)(`Sample table updated.`)),1)):(f(),p(a,{key:1,type:`submit`,"aria-haspopup":`dialog`,loading:E(m).busy,disabled:!E(m).canPreview},{default:u(()=>[_(A(E(d)(`Preview change`)),1)]),_:1},8,[`loading`,`disabled`]))]),E(m).message&&!D.value?(f(),y(`p`,oe,A(E(d)(E(m).message)),1)):M(``,!0),T(i,{title:E(d)(`Confirm stock adjustment`),open:!!E(m).confirmation,onClose:O},{actions:u(()=>[T(a,{variant:`secondary`,onClick:O},{default:u(()=>[_(A(E(d)(`Cancel`)),1)]),_:1}),T(a,{onClick:E(S)},{default:u(()=>[_(A(E(d)(`Apply change`)),1)]),_:1},8,[`onClick`])]),default:u(()=>[v(`p`,null,A(E(m).confirmation?.summary),1)]),_:1},8,[`title`,`open`])],32))}});function ce(e,t,n){let r=1,i=t,a=()=>({values:{value:i},version:String(r)});return{initial:{key:e,saveUrl:``,snapshot:`1`,values:{value:i}},options:{async load(){return{status:200,data:a()}},async save(e){if(await new Promise(e=>setTimeout(e,300)),e.version!==String(r))return{status:409,data:a()};let t=String(e.values.value??``).trim();return t?(i=t,r++,{status:200,data:a()}):{status:422,data:{errors:{value:n}}}}},simulateChange(){i=t+` · `+ ++r}}}var le=[`aria-label`],ue={class:`flint-field`},de=[`for`],fe=[`id`,`value`,`readonly`,`aria-invalid`,`aria-describedby`],pe=[`id`],$={class:`flint-gallery-saved`,role:`status`},me={key:0,role:`alert`},he={class:`flint-gallery-buttons`},ge={key:1,class:`flint-alert`,"data-tone":`warning`,role:`alert`},_e=[`id`],ve={class:`flint-gallery-buttons`},ye=d({__name:`GallerySection`,props:{name:{},label:{},initial:{}},setup(e){let t=e,{t:r}=n(),i=ce(t.name,t.initial,r(`This field is required.`)),{state:o,setValue:l,save:d,load:p,resolveConflict:m}=c(i.initial,i.options),h=k();s(()=>o.value.dirty||o.value.saving),x(()=>o.value.conflict||o.value.errors.value,e=>{e&&h.value?.focus()},{flush:`post`});function g(e){m(e),h.value?.focus()}return(t,n)=>(f(),y(`form`,{class:`flint-panel flint-section`,"aria-label":e.label,onSubmit:n[4]||=j((...e)=>E(d)&&E(d)(...e),[`prevent`])},[v(`h2`,null,A(e.label),1),v(`div`,ue,[v(`label`,{for:e.name},A(E(r)(`Draft`)),9,de),v(`input`,{id:e.name,ref_key:`input`,ref:h,value:String(E(o).values.value),readonly:E(o).stopped,onInput:n[0]||=e=>E(l)(`value`,e.target.value),"aria-invalid":!!E(o).errors.value,"aria-describedby":E(o).errors.value?e.name+`-error`:E(o).conflict?e.name+`-conflict`:void 0},null,40,fe),E(o).errors.value?(f(),y(`p`,{key:0,class:`flint-field-error`,role:`alert`,id:e.name+`-error`},A(E(o).errors.value),9,pe)):M(``,!0)]),v(`p`,$,A(E(r)(`Saved value`))+` · `+A(E(o).section.values.value),1),E(o).message&&!E(o).errors.value?(f(),y(`p`,me,A(E(r)(E(o).message)),1)):M(``,!0),v(`div`,he,[T(a,{type:`submit`,loading:E(o).saving,disabled:!E(o).canSave},{default:u(()=>[_(A(E(r)(`Save`)),1)]),_:1},8,[`loading`,`disabled`]),T(a,{variant:`secondary`,loading:E(o).loading,disabled:E(o).stopped||E(o).saving||E(o).dirty,onClick:E(p)},{default:u(()=>[_(A(E(r)(`Reload`)),1)]),_:1},8,[`loading`,`disabled`,`onClick`]),T(a,{variant:`secondary`,disabled:!E(o).canSave,onClick:n[1]||=e=>{E(i).simulateChange(),E(d)()}},{default:u(()=>[_(A(E(r)(`Simulate conflict`)),1)]),_:1},8,[`disabled`])]),E(o).conflict?(f(),y(`div`,ge,[v(`div`,{id:e.name+`-conflict`},[v(`strong`,null,A(E(r)(`Section changed`)),1),_(` · `+A(E(r)(`Current value`))+` · `+A(E(o).conflict.values.value),1)],8,_e),v(`div`,ve,[T(a,{onClick:n[2]||=e=>g(!0)},{default:u(()=>[_(A(E(r)(`Keep my draft`)),1)]),_:1}),T(a,{variant:`secondary`,onClick:n[3]||=e=>g(!1)},{default:u(()=>[_(A(E(r)(`Use current value`)),1)]),_:1})])])):M(``,!0)],40,le))}});export{q as a,L as c,e as default,Y as i,U as l,se as n,G as o,X as r,W as s,ye as t};