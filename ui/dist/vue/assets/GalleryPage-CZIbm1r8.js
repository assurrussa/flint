import{t as e}from"./gallery-l8-dH3_B.js";import"./SectionConflict-Bf2vp-GO.js";import{A as t,c as n,d as r,j as i,k as a,l as o}from"./flint-core-CLwzaoG-.js";import"./sectionEditor-g3KA0bwC.js";import{n as s,r as c,t as l}from"./composables-D_7hDXAL.js";import{A as u,C as d,E as f,I as p,J as m,L as h,S as g,T as _,V as v,W as y,Z as b,dt as x,et as S,h as C,it as w,j as T,k as E,p as D,q as O,st as k,tt as A,v as j,w as ee,y as M}from"./vendor-wuYBvZlt.js";var N={title:`Controls`,target:`gallery-controls`,go:`// Declare fields on the resource. Custom pages compose their own header.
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
<GalleryEditor id="gallery" label="Photos" :gallery="gallery" @saved="setGallery" />`};function U(e){return[N,P,...e?[R]:[],z,B,V,H,I,F]}var W=[{label:`Go`,key:`go`},{label:`React`,key:`react`},{label:`Vue`,key:`vue`}],G=T({__name:`Select`,props:{modelValue:{},modelModifiers:{}},emits:[`update:modelValue`],setup(e){let t=m(e,`modelValue`);return(e,n)=>A((v(),f(`select`,{"onUpdate:modelValue":n[0]||=e=>t.value=e,class:`flint-select`},[y(e.$slots,`default`)],512)),[[C,t.value]])}}),K=[`id`,`hidden`],q=T({__name:`Tooltip`,props:{text:{}},setup(e){let t=O(),n=w(!1);function r(e){n.value||=(e.stopPropagation(),!0)}return(i,a)=>(v(),f(`span`,{class:`flint-tooltip`,onPointerenter:a[0]||=e=>n.value=!1,onFocusin:a[1]||=e=>n.value=!1,onKeydown:j(r,[`esc`])},[y(i.$slots,`default`,{id:k(t)}),d(`span`,{id:k(t),role:`tooltip`,hidden:n.value},x(e.text),9,K)],32))}}),J=[`aria-label`,`title`],Y=T({__name:`IconButton`,props:{icon:{},label:{}},setup(e){return(t,n)=>(v(),f(`button`,{type:`button`,class:`flint-icon-button`,"aria-label":e.label,title:e.label},[u(a,{name:e.icon},null,8,[`name`])],8,J))}}),X={class:`flint-checkbox`},Z=T({inheritAttrs:!1,__name:`Checkbox`,props:{modelValue:{type:Boolean},modelModifiers:{}},emits:[`update:modelValue`],setup(e){let t=m(e,`modelValue`);return(e,n)=>(v(),f(`label`,X,[A(d(`input`,p(e.$attrs,{"onUpdate:modelValue":n[0]||=e=>t.value=e,type:`checkbox`}),null,16),[[D,t.value]]),y(e.$slots,`default`)]))}});function Q(e){return{async preview({values:t,signal:n}){let{response:r,data:a}=await i(e.preview,{method:`POST`,body:t,signal:n});return{status:r.status,data:a}},async apply({values:t,signal:n,requestId:r,version:a}){let{response:o,data:s}=await i(e.apply,{method:`POST`,body:{...t,requestId:r,version:a},signal:n});return{status:o.status,data:s}}}}var te={id:`gallery-stock`},ne={id:`gallery-current`},re={class:`flint-gallery-adjust`},ie=[`value`,`disabled`,`aria-invalid`,`aria-describedby`],ae={key:0,role:`status`},oe={key:0,class:`flint-alert`,role:`alert`},se=T({__name:`GalleryCommand`,props:{routes:{},quantity:{}},emits:[`apply`],setup(e,{emit:i}){let a=e,c=i,{t:p}=t(),{state:m,setValue:y,preview:C,confirm:T}=l({quantity:25},Q(a.routes)),D=g(()=>Number(m.value.values.quantity)),O=w(),A=g(()=>m.value.errors.quantity);s(()=>m.value.dirty||m.value.busy),b(()=>m.value.applied,e=>{e&&c(`apply`,D.value)}),b(A,e=>{e&&O.value?.focus()},{flush:`post`});async function j(){y(`quantity`,D.value),await h(),O.value?.focus()}return(t,i)=>(v(),f(`form`,{class:`flint-panel flint-section flint-gallery-stock`,"aria-labelledby":`gallery-stock`,onSubmit:i[1]||=M((...e)=>k(C)&&k(C)(...e),[`prevent`])},[d(`div`,null,[d(`h2`,te,x(k(p)(`Stock adjustment`)),1),d(`p`,ne,x(k(p)(`Desk lamp`))+` · LT-002 · `+x(k(p)(`In stock`))+` · `+x(e.quantity),1)]),d(`div`,re,[u(o,{id:`gallery-quantity`,label:k(p)(`New quantity`),error:A.value&&k(p)(A.value)},{default:S(()=>[d(`input`,{id:`gallery-quantity`,ref_key:`input`,ref:O,type:`number`,value:D.value,disabled:k(m).locked||k(m).applied,"aria-invalid":!!A.value,"aria-describedby":A.value?`gallery-quantity-error`:`gallery-current`,onInput:i[0]||=e=>k(y)(`quantity`,Number(e.target.value))},null,40,ie)]),_:1},8,[`label`,`error`]),k(m).applied?(v(),f(`p`,ae,x(k(p)(`Sample table updated.`)),1)):(v(),ee(r,{key:1,type:`submit`,"aria-haspopup":`dialog`,loading:k(m).busy,disabled:!k(m).canPreview},{default:S(()=>[E(x(k(p)(`Preview change`)),1)]),_:1},8,[`loading`,`disabled`]))]),k(m).message&&!A.value?(v(),f(`p`,oe,x(k(p)(k(m).message)),1)):_(``,!0),u(n,{title:k(p)(`Confirm stock adjustment`),open:!!k(m).confirmation,onClose:j},{actions:S(()=>[u(r,{variant:`secondary`,onClick:j},{default:S(()=>[E(x(k(p)(`Cancel`)),1)]),_:1}),u(r,{onClick:k(T)},{default:S(()=>[E(x(k(p)(`Apply change`)),1)]),_:1},8,[`onClick`])]),default:S(()=>[d(`p`,null,x(k(m).confirmation?.summary),1)]),_:1},8,[`title`,`open`])],32))}});function ce(e,t,n){let r=1,i=t,a=()=>({values:{value:i},version:String(r)});return{initial:{key:e,saveUrl:``,snapshot:`1`,values:{value:i}},options:{async load(){return{status:200,data:a()}},async save(e){if(await new Promise(e=>setTimeout(e,300)),e.version!==String(r))return{status:409,data:a()};let t=String(e.values.value??``).trim();return t?(i=t,r++,{status:200,data:a()}):{status:422,data:{errors:{value:n}}}}},simulateChange(){i=t+` · `+ ++r}}}var le=[`aria-label`],ue={class:`flint-field`},de=[`for`],fe=[`id`,`value`,`readonly`,`aria-invalid`,`aria-describedby`],pe=[`id`],$={class:`flint-gallery-saved`,role:`status`},me={key:0,role:`alert`},he={class:`flint-gallery-buttons`},ge={key:1,class:`flint-alert`,"data-tone":`warning`,role:`alert`},_e=[`id`],ve={class:`flint-gallery-buttons`},ye=T({__name:`GallerySection`,props:{name:{},label:{},initial:{}},setup(e){let n=e,{t:i}=t(),a=ce(n.name,n.initial,i(`This field is required.`)),{state:o,setValue:l,save:p,load:m,resolveConflict:h}=c(a.initial,a.options),g=w();s(()=>o.value.dirty||o.value.saving),b(()=>o.value.conflict||o.value.errors.value,e=>{e&&g.value?.focus()},{flush:`post`});function y(e){h(e),g.value?.focus()}return(t,n)=>(v(),f(`form`,{class:`flint-panel flint-section`,"aria-label":e.label,onSubmit:n[4]||=M((...e)=>k(p)&&k(p)(...e),[`prevent`])},[d(`h2`,null,x(e.label),1),d(`div`,ue,[d(`label`,{for:e.name},x(k(i)(`Draft`)),9,de),d(`input`,{id:e.name,ref_key:`input`,ref:g,value:String(k(o).values.value),readonly:k(o).stopped,onInput:n[0]||=e=>k(l)(`value`,e.target.value),"aria-invalid":!!k(o).errors.value,"aria-describedby":k(o).errors.value?e.name+`-error`:k(o).conflict?e.name+`-conflict`:void 0},null,40,fe),k(o).errors.value?(v(),f(`p`,{key:0,class:`flint-field-error`,role:`alert`,id:e.name+`-error`},x(k(o).errors.value),9,pe)):_(``,!0)]),d(`p`,$,x(k(i)(`Saved value`))+` · `+x(k(o).section.values.value),1),k(o).message&&!k(o).errors.value?(v(),f(`p`,me,x(k(i)(k(o).message)),1)):_(``,!0),d(`div`,he,[u(r,{type:`submit`,loading:k(o).saving,disabled:!k(o).canSave},{default:S(()=>[E(x(k(i)(`Save`)),1)]),_:1},8,[`loading`,`disabled`]),u(r,{variant:`secondary`,loading:k(o).loading,disabled:k(o).stopped||k(o).saving||k(o).dirty,onClick:k(m)},{default:S(()=>[E(x(k(i)(`Reload`)),1)]),_:1},8,[`loading`,`disabled`,`onClick`]),u(r,{variant:`secondary`,disabled:!k(o).canSave,onClick:n[1]||=e=>{k(a).simulateChange(),k(p)()}},{default:S(()=>[E(x(k(i)(`Simulate conflict`)),1)]),_:1},8,[`disabled`])]),k(o).conflict?(v(),f(`div`,ge,[d(`div`,{id:e.name+`-conflict`},[d(`strong`,null,x(k(i)(`Section changed`)),1),E(` · `+x(k(i)(`Current value`))+` · `+x(k(o).conflict.values.value),1)],8,_e),d(`div`,ve,[u(r,{onClick:n[2]||=e=>y(!0)},{default:S(()=>[E(x(k(i)(`Keep my draft`)),1)]),_:1}),u(r,{variant:`secondary`,onClick:n[3]||=e=>y(!1)},{default:S(()=>[E(x(k(i)(`Use current value`)),1)]),_:1})])])):_(``,!0)],40,le))}});export{q as a,L as c,e as default,Y as i,U as l,se as n,G as o,Z as r,W as s,ye as t};