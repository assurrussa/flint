import{r as e}from"./rolldown-runtime-XKyaHtl9.js";import{t}from"./gallery-SgRdqSUZ.js";import{F as n,G as r,H as i,I as a,L as o,R as s,U as c,V as l,Z as u,at as d,d as f,dt as p,et as m,ft as h,it as g,pt as _,tt as v}from"./flint-core-CV5TtsWg.js";import{h as y,s as b}from"./vendor-Dh_Dp0Te.js";import{n as x,r as S,t as C}from"./hooks-vBRatCwP.js";import{a as w,c as T,d as E,i as ee,l as te,n as D,o as O,r as k,s as A,t as j,u as ne}from"./primitives-DAFhATmQ.js";import{G as re,J as ie,K as ae,U as oe,V as se,X as ce,Y as le,Z as ue}from"./toolbarFocus-BPmIx85h.js";import{r as de,t as fe}from"./BatchEditor-DXmBcKcb.js";import{r as M}from"./formRules-DqaaRHR5.js";import{t as pe}from"./sectionEditor-BgrYEyuf.js";import{a as me,i as N,n as P,r as F,t as I}from"./EditorField-kbxt7dbk.js";import{t as L}from"./SectionConflict-BZlkJ3Jo.js";import{a as R,i as z,n as B,r as V,t as H}from"./Controls-CMr2LS-m.js";import{n as he,t as ge}from"./datagrid-C-aPGRuV.js";import{t as _e}from"./Form-DXOPBm8H.js";import{t as ve}from"./ProfileForm-C1dPqiJh.js";var ye={title:`Controls`,target:`gallery-controls`,go:`// Declare fields on the resource. Custom pages compose their own header.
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
</Shell>`},be={title:`Data table`,target:`gallery-table`,go:`// Set Presentation.Grid on a resource. Use readable index field keys.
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
<RecordActionButton :action="action" :record-id="recordId" :on-refresh="reloadAction" />`},xe={title:`Status and feedback`,target:`gallery-feedback`,go:`// Configure the built-in record surfaces and form tabs.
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
</Panel>`},Se={title:`Field options`,target:`gallery-tools`,go:`// Use a field for fixed choices.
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
</Tooltip>`};function Ce(e){return[{key:`info`,label:e(`Information`)},{key:`success`,label:e(`Success`)},{key:`warning`,label:e(`Warning`)}]}var we={title:`Stock adjustment`,target:`gallery-stock`,go:`// Resolve both mutation URLs for the current request.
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
</template>`},Te={title:`Contact details`,target:`gallery-contact`,go:`// Declare an independent section in an EditLayout tab.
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
</ProfileForm>`},Ee={title:`Delivery instructions`,target:`gallery-delivery`,go:`delivery := resource.FormSection{Key: "delivery", Title: "Delivery",
    Fields: []string{"instructions"}, SaveIndependently: true}`,react:`// For a custom layout, provide your own load and save callbacks.
const delivery = useSectionEditor(section, { load, save })
useDraftGuard(delivery.state.dirty || delivery.state.saving)`,vue:`<script setup lang="ts">
// For a custom layout, provide your own load and save callbacks.
const delivery = useSectionEditor(section, { load, save })
useDraftGuard(() => delivery.state.value.dirty || delivery.state.value.saving)
<\/script>`},De={title:`HTML`,target:`gallery-html-title`,go:`// Validate submitted HTML against the application's policy.
fields.HTML("annotation", "HTML", fields.Editable(), fields.Required())`,react:`<HtmlEditor id="note" label="HTML" value={html} change={setHtml} required disabled={saving} />`,vue:`<HtmlEditor id="note" label="HTML" :value="html" @change="html = $event" required :disabled="saving" />`},Oe={title:`Formatted text`,target:`gallery-body-title`,go:`// The compact preset is the default. Article tools include tables and code.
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
<GalleryEditor id="gallery" label="Photos" :gallery="gallery" @saved="setGallery" />`};function ke(e){return[ye,be,...e?[we]:[],Te,Ee,De,Oe,Se,xe]}var Ae=[{label:`Go`,key:`go`},{label:`React`,key:`react`},{label:`Vue`,key:`vue`}],U=e(y(),1);function je(e){return{async preview({values:t,signal:n}){let{response:r,data:i}=await o(e.preview,{method:`POST`,body:t,signal:n});return{status:r.status,data:i}},async apply({values:t,signal:n,requestId:r,version:i}){let{response:a,data:s}=await o(e.apply,{method:`POST`,body:{...t,requestId:r,version:i},signal:n});return{status:a.status,data:s}}}}var W=b();function Me({routes:e,quantity:t,apply:n}){let{t:r}=a(),{state:i,setValue:o,preview:s,confirm:c}=C({quantity:25},je(e)),l=Number(i.values.quantity),u=(0,U.useRef)(null),d=i.errors.quantity;x(i.dirty||i.busy),(0,U.useEffect)(()=>{i.applied&&n(l)},[i.applied,l,n]),(0,U.useEffect)(()=>{d&&u.current?.focus()},[d]);function f(){o(`quantity`,l),requestAnimationFrame(()=>u.current?.focus())}return(0,W.jsxs)(`form`,{className:`flint-panel flint-section flint-gallery-stock`,"aria-labelledby":`gallery-stock`,onSubmit:e=>{e.preventDefault(),s()},children:[(0,W.jsxs)(`div`,{children:[(0,W.jsx)(`h2`,{id:`gallery-stock`,children:r(`Stock adjustment`)}),(0,W.jsx)(`p`,{id:`gallery-current`,children:`${r(`Desk lamp`)} · LT-002 · ${r(`In stock`)} · ${t}`})]}),(0,W.jsxs)(`div`,{className:`flint-gallery-adjust`,children:[(0,W.jsx)(O,{id:`gallery-quantity`,label:r(`New quantity`),error:d&&r(d),children:(0,W.jsx)(`input`,{id:`gallery-quantity`,ref:u,type:`number`,value:l,disabled:i.locked||i.applied,"aria-invalid":!!d,"aria-describedby":d?`gallery-quantity-error`:`gallery-current`,onChange:e=>o(`quantity`,Number(e.target.value))})}),i.applied?(0,W.jsx)(`p`,{role:`status`,children:r(`Sample table updated.`)}):(0,W.jsx)(k,{type:`submit`,"aria-haspopup":`dialog`,loading:i.busy,disabled:!i.canPreview,children:r(`Preview change`)})]}),i.message&&!d&&(0,W.jsx)(`p`,{className:`flint-alert`,role:`alert`,children:r(i.message)}),(0,W.jsx)(A,{title:r(`Confirm stock adjustment`),open:!!i.confirmation,onClose:f,actions:(0,W.jsxs)(W.Fragment,{children:[(0,W.jsx)(k,{variant:`secondary`,onClick:f,children:r(`Cancel`)}),(0,W.jsx)(k,{onClick:()=>void c(),children:r(`Apply change`)})]}),children:(0,W.jsx)(`p`,{children:i.confirmation?.summary})})]})}function Ne(e,t,n){let r=1,i=t,a=()=>({values:{value:i},version:String(r)});return{initial:{key:e,saveUrl:``,snapshot:`1`,values:{value:i}},options:{async load(){return{status:200,data:a()}},async save(e){if(await new Promise(e=>setTimeout(e,300)),e.version!==String(r))return{status:409,data:a()};let t=String(e.values.value??``).trim();return t?(i=t,r++,{status:200,data:a()}):{status:422,data:{errors:{value:n}}}}},simulateChange(){i=t+` · `+ ++r}}}function Pe({name:e,label:t,initial:n}){let{t:r}=a(),[i]=(0,U.useState)(()=>Ne(e,n,r(`This field is required.`))),{state:o,setValue:s,save:c,load:l,resolveConflict:u}=S(i.initial,i.options),d=(0,U.useRef)(null);x(o.dirty||o.saving),(0,U.useEffect)(()=>{(o.conflict||o.errors.value)&&d.current?.focus()},[o.conflict,o.errors.value]);function f(e){u(e),d.current?.focus()}return(0,W.jsxs)(`form`,{className:`flint-panel flint-section`,"aria-label":t,onSubmit:e=>{e.preventDefault(),c()},children:[(0,W.jsx)(`h2`,{children:t}),(0,W.jsxs)(`div`,{className:`flint-field`,children:[(0,W.jsx)(`label`,{htmlFor:e,children:r(`Draft`)}),(0,W.jsx)(`input`,{id:e,ref:d,value:String(o.values.value),readOnly:o.stopped,onChange:e=>s(`value`,e.target.value),"aria-invalid":!!o.errors.value,"aria-describedby":o.errors.value?e+`-error`:o.conflict?e+`-conflict`:void 0}),o.errors.value&&(0,W.jsx)(`p`,{className:`flint-field-error`,role:`alert`,id:e+`-error`,children:o.errors.value})]}),(0,W.jsx)(`p`,{className:`flint-gallery-saved`,role:`status`,children:`${r(`Saved value`)} · ${String(o.section.values.value)}`}),o.message&&!o.errors.value&&(0,W.jsx)(`p`,{role:`alert`,children:r(o.message)}),(0,W.jsxs)(`div`,{className:`flint-gallery-buttons`,children:[(0,W.jsx)(k,{type:`submit`,loading:o.saving,disabled:!o.canSave,children:r(`Save`)}),(0,W.jsx)(k,{variant:`secondary`,loading:o.loading,disabled:o.stopped||o.saving||o.dirty,onClick:()=>void l(),children:r(`Reload`)}),(0,W.jsx)(k,{variant:`secondary`,disabled:!o.canSave,onClick:()=>{i.simulateChange(),c()},children:r(`Simulate conflict`)})]}),o.conflict&&(0,W.jsxs)(`div`,{className:`flint-alert`,"data-tone":`warning`,role:`alert`,children:[(0,W.jsxs)(`div`,{id:e+`-conflict`,children:[(0,W.jsx)(`strong`,{children:r(`Section changed`)}),` · `,r(`Current value`),` · `,String(o.conflict.values.value)]}),(0,W.jsxs)(`div`,{className:`flint-gallery-buttons`,children:[(0,W.jsx)(k,{onClick:()=>f(!0),children:r(`Keep my draft`)}),(0,W.jsx)(k,{variant:`secondary`,onClick:()=>f(!1),children:r(`Use current value`)})]})]})]})}var G=new WeakMap;function K({action:e,recordId:t,selectedIds:n},r){if(!e||t!==void 0==(n!==void 0))return;let i=n??[t];if(!i.length||i.length>100||new Set(i).size!==i.length||n&&!e.bulkUrl)return;let{action:a,bulkUrl:o}=e,s=new Map(e.rows.map(e=>[e.id,e])),c=G.get(e);if(i.some(e=>s.get(e)?.stale||c?.has(e)))return{stale:!0};let l=i.map(e=>{let t=s.get(e);return t?.url?{id:e,values:{},revision:t.revision,recordActions:[{...t,key:a.key,url:t.url}]}:{id:e,values:{}}}),[u]=ce([{...a,bulkUrl:o}],n?l:l[0],r);if(u)return{control:u}}function q(e,t,n){return i(e,t.records.map(e=>e.id),n)}function J(e,t,n=c()){let r=K(e,t),i=r?.control;return i&&e.action&&q(e.action.collectionUrl,i,n)&&(i.disabled=g(t,`Refresh the list before continuing.`)),r}function Fe(){let e=new Set,t={busy:!1},n,i,a,l={...t,pending:c()};function f(){l={...t,pending:c()};for(let t of e)t()}function p(){a?.(),a=void 0}function m(e){t=e,!e.busy&&!e.retry&&p(),f()}function g(){!t.busy&&!t.retry&&m({busy:!1})}async function v(n,r){if(t.busy||t.draft||t.retry||!n.action)return;let a=J(n,u.getState().language)?.control;if(!a?.records.length||a.disabled)return;i={key:a.action.key,collectionUrl:n.action.collectionUrl,href:window.location.href};let o=le(a,r),s=ae(a,u.getState().language,r);if(!s)return m({busy:!1,draft:o});m({busy:!0});let c=await s;m({busy:!1}),c&&e.size&&await S(n,o)}function y(e,n){t.draft&&!t.busy&&m({busy:!1,draft:re(t.draft,e,n)})}async function b(e,t,n){let r=window.location.href;try{let o=await e.onRefresh(t.reason);if(n.aborted)return;let s=t.review;if(r!==window.location.href||a&&r!==i?.href)return m({busy:!1});if(o&&a&&(o.collectionUrl!==i?.collectionUrl||o.action.key!==i.key))throw Error(`Unexpected action descriptor`);if(s&&o){let e=s.control.records.map(e=>e.id),t=K({action:o,...s.control.row?{recordId:e[0]}:{selectedIds:e}},u.getState().language);if(t?.stale)throw Error(`The refreshed records changed again`);let n=ue(s,t?.control);if(n){m({busy:!1,draft:n});return}}m({busy:!1,message:s?`No records are available. Refresh your selection.`:void 0})}catch{n.aborted||m({busy:!1,retry:t,message:t.reason===`success`?`Selected records updated. Could not refresh the list.`:`Could not refresh the list.`})}}async function x(e){if(t.busy||t.draft)return;let r=t.retry??{reason:`stale`};n=new AbortController,m({...t,busy:!0}),await b(e,r,n.signal)}async function S(e,r){let l=r??t.draft;if(!l||!l.control.records.length||l.control.disabled||t.busy||!i)return;let f=e.action;if(window.location.href!==i.href||f?.action.key!==i.key||f.collectionUrl!==i.collectionUrl||q(i.collectionUrl,l.control,c())||l.control.records.some(e=>G.get(f)?.has(e.id)))return g();n=new AbortController;let{signal:v}=n;p(),m({busy:!0,draft:t.draft}),a=s(i.collectionUrl,l.control.records.map(e=>e.id));let y=await o(l.control.url,{method:`POST`,body:oe(l.control,l),signal:v}).catch(()=>void 0);if(v.aborted)return;if(window.location.href!==i.href){m({busy:!1});return}let x=y?.response.status??0,S=y?.data??{};if(x===422){let e=se(S,u.getState().language,l)||S.message||`Check the submitted fields.`;m(r?{busy:!1,message:e}:{busy:!1,draft:ie(l,S,e)})}else if(x===409)r&&h(S.notification),await b(e,{reason:`conflict`,review:r?void 0:l},v);else if([401,403,404,419].includes(x)){let t=G.get(f)??new Set;for(let e of l.control.records)t.add(e.id);G.set(f,t),h(_(S.notification)??d(x,y?.response.headers),S),await b(e,{reason:`denied`},v)}else y?.response.ok&&S.location===i.collectionUrl?(h(S.notification),await b(e,{reason:`success`},v)):m({busy:!1,retry:{reason:`unknown`},message:`The result could not be confirmed. Check the record before retrying.`})}return{begin:v,cancel:g,change:y,submit:e=>S(e),refresh:x,getState:()=>l,subscribe(t){e.add(t);let i=r(f);return l.pending!==c()&&f(),()=>{e.delete(t),i(),e.size||(n?.abort(),p())}}}}function Ie(e){let{language:t,t:r}=a(),[i]=(0,U.useState)(Fe),o=(0,U.useSyncExternalStore)(i.subscribe,i.getState),s=J(e,t,o.pending),c=s?.control;return(0,W.jsxs)(W.Fragment,{children:[o.retry||s?.stale?(0,W.jsxs)(`span`,{className:`flint-action-retry`,children:[(0,W.jsx)(`span`,{role:`alert`,children:r(o.message??`Refresh the list to review the changed selection.`)}),(0,W.jsx)(`button`,{type:`button`,className:`flint-button flint-button-secondary`,disabled:o.busy,onClick:()=>void i.refresh(e),children:r(`Refresh list`)})]}):(0,W.jsxs)(W.Fragment,{children:[o.message&&(0,W.jsx)(`span`,{role:`alert`,children:r(o.message)}),c&&(0,W.jsxs)(`button`,{type:`button`,className:`flint-record-action flint-button `+(c.action.danger?`flint-button-danger`:`flint-button-secondary`),disabled:o.busy||!!c.disabled,title:c.disabled,"aria-label":c.label,"aria-description":c.disabled,"aria-haspopup":`dialog`,onClick:t=>i.begin(e,t.currentTarget),children:[c.icon&&(0,W.jsx)(n,{name:c.icon}),(0,W.jsxs)(`span`,{children:[c.label,c.disabled&&(0,W.jsx)(`small`,{children:c.disabled})]})]})]}),o.draft&&(0,W.jsx)(de,{draft:o.draft,busy:o.busy,focusFallback:e.focusFallback,cancel:i.cancel,change:i.change,submit:()=>void i.submit(e)})]})}function Le(e){return`fields`in e&&Array.isArray(e.fields)}function Re(e){return`type`in e&&e.type&&![`text`,`email`,`number`,`search`,`tel`,`url`,`date`,`datetime-local`,`month`,`week`,`time`].includes(e.type.toLowerCase())?!1:!(`kind`in e)||e.read&&[`text`,`integer`,`boolean`,`select`].includes(e.kind)}function Y(e){return e===null||typeof e==`string`||typeof e==`number`||typeof e==`boolean`}function ze(e,t,n,r){if(!e.conflict)return;let i=[];for(let a of n){if(!Re(a))continue;let n=a.key,o=M(e.conflict.values,n),s=M(e.values,n);if(!Y(o)||!Y(s)||o===s)continue;let c=e=>{let i=M(r?.choices,n)?.find(t=>t.value===e);return i?m(t,i.label,i.labels):pe(e,t,`currency`in a?a.currency:void 0)};i.push({key:n,label:m(t,a.label,a.labels),current:c(o),mine:c(s)})}return i}function Be(e,t,n){let r=!n&&Le(e.section)?e.section:void 0,i=n??r?.fields;if(!i)throw Error(`SectionEditor needs a SectionForm from flint.EditSections or explicit fields.`);function a(n){let r=M(e.errors,n);return r&&v(t,r,M(e.errorCodes,n),M(e.errorParams,n))}let o=Object.keys(e.errors).find(e=>!i.some(t=>t.key===e));return{generalError:e.stopped?e.message:o?a(o):e.phase===`error`&&!Object.keys(e.errors).length?e.message:``,conflict:ze(e,t,i,r),manual:n?.map(n=>({field:n,value:M(e.values,n.key),error:a(n.key),label:m(t,n.label,n.labels)})),automatic:r?.fields.map(n=>({field:n,value:M(e.values,n.key),error:a(n.key),choices:M(r.choices,n.key)?.map(e=>({...e,label:m(t,e.label,e.labels)}))}))}}function Ve({section:e,fields:t,save:n,saveLabel:r,savedMessage:i=`Section saved.`,useCurrentLabel:o,keepDraftLabel:s,stoppedMessage:c,onSaved:u,onRebased:d}){let{language:f,t:m}=a(),{state:h,setValue:g,save:_,resolveConflict:v}=S(e,{save:n,stoppedMessage:c,onRebased:d,onSaved:(e,t)=>{i&&p({type:`success`,message:m(i)}),u?.(e,t)}});x(h.dirty||h.saving);let y=(0,U.useId)(),b=(0,U.useRef)(null);(0,U.useLayoutEffect)(()=>{h.validation&&l(b.current)},[h.validation]);let{automatic:C,manual:w,generalError:T,conflict:E}=Be(h,f,t);return(0,W.jsxs)(`form`,{ref:b,className:`flint-panel flint-form`,onSubmit:e=>{e.preventDefault(),_()},children:[C?.map(({field:e,value:t,error:n,choices:r})=>(0,W.jsx)(I,{prefix:y+`-`,field:e,choices:r,value:t,previewAside:!1,disabled:h.stopped,error:n,readOnlyFile:!1,onChange:t=>g(e.key,t),onFile:()=>{},onAdopt:()=>{},onRetry:()=>{},toggleRemoval:()=>{}},e.key)),w?.map(({field:e,label:t,value:n,error:r})=>{let i=`${y}-${e.key}`;return(0,W.jsx)(O,{id:i,label:t,error:r,required:e.required,children:(0,W.jsx)(`input`,{id:i,type:e.type??`text`,value:String(n??``),placeholder:e.placeholder,readOnly:h.stopped,"aria-invalid":!!r||void 0,"aria-describedby":r?i+`-error`:void 0,onChange:t=>g(e.key,t.target.value)})},e.key)}),T&&(0,W.jsx)(j,{tone:`error`,children:m(T)}),E&&(0,W.jsx)(`div`,{className:`flint-section-actions`,children:(0,W.jsx)(L,{rows:E,useCurrentLabel:o,keepDraftLabel:s,onResolve:v})}),(0,W.jsx)(`footer`,{className:`flint-actions`,children:(0,W.jsx)(k,{type:`submit`,disabled:!h.canSave,loading:h.saving,children:r??m(`Save`)})})]})}function He(){let[e,t]=(0,U.useState)(!1);return(0,W.jsx)(j,{tone:e?`success`:`info`,role:`status`,actions:(0,W.jsx)(k,{variant:`secondary`,onClick:()=>t(!e),children:e?`Reset`:`Mark as ready`}),children:e?`Your draft is ready.`:`Waiting for review.`})}function Ue(){let[e,t]=(0,U.useState)(!1);return(0,W.jsxs)(W.Fragment,{children:[(0,W.jsx)(H,{checked:e,onChange:e=>t(e.currentTarget.checked),children:`Reviewed`}),(0,W.jsx)(D,{tone:e?`success`:`warning`,children:e?`Ready`:`Pending`})]})}function We(){let[e]=(0,U.useState)({columns:[{key:`title`,label:`Title`,kind:`text`}],rows:{7:{id:`7`,revision:`1`,values:{title:`Night train`}}},previewUrl:`preview`,applyUrl:`apply`}),t=(0,U.useRef)(e);async function n(n,r){let{records:[i]}=r?.body,a=t.current.rows[i.id],o={title:{from:a.values.title,to:i.values.title}};if(n===`apply`){let n=String(Number(a.revision)+1);t.current={...e,rows:{7:{...a,values:i.values,revision:n}}}}return{response:{status:200,ok:!0},data:n===`preview`?{rows:[{id:a.id,revision:a.revision,changes:o}],confirmation:`reviewed`}:{updated:1,revisions:{7:t.current.rows[7].revision}}}}return(0,W.jsx)(fe,{edit:e,rows:[{id:`7`,label:`Post 7`}],request:n,onRefresh:async()=>t.current})}function Ge(){let[e,t]=(0,U.useState)(1);return(0,W.jsxs)(k,{icon:`plus`,onClick:()=>t(e+1),children:[`Add draft (`,e,`)`]})}function Ke(){let[e,t]=(0,U.useState)(!0);return(0,W.jsx)(H,{checked:e,onChange:e=>t(e.currentTarget.checked),children:`Email me weekly`})}var qe=[{label:`Anne`,value:`7`},{label:`Mark`,value:`9`}];async function Je(e){return qe.filter(t=>t.label.toLowerCase().includes(e.toLowerCase()))}function Ye(){let[e,t]=(0,U.useState)(null);return(0,W.jsx)(me,{id:`author`,label:`Author`,source:Je,value:e,onChange:t})}function Xe(){let e=[{key:`title`,label:`Title`,sortable:!0}],t=[`Weekend`,`Night train`].map((e,t)=>({id:String(t),values:{title:e}})),[n,r]=(0,U.useState)();return(0,W.jsx)(ge,{columns:e,rows:n?.direction===`ascending`?[...t].reverse():t,emptyLabel:`No posts`,label:`Posts`,sort:n,onSort:r})}function Ze(){let[e,t]=(0,U.useState)(!1);return(0,W.jsxs)(W.Fragment,{children:[(0,W.jsx)(k,{onClick:()=>t(!0),children:`Read draft`}),(0,W.jsx)(ee,{title:`Night train`,open:e,onClose:()=>t(!1),children:`The last train left the station at midnight.`})]})}function Qe(){let e={mode:`multipart`,mediaTypes:[`text/plain`],maxBytes:1024},[t,n]=(0,U.useState)();return(0,W.jsx)(w,{id:`attachment`,label:`Text file`,config:e,selected:t?.name,onSelect:n})}var $e=[{key:`title`,label:`Post title`,kind:`text`}];function et(){let[e,t]=(0,U.useState)(``),[n,r]=(0,U.useState)(``),[i,a]=(0,U.useState)(``);function o(){r(e.trim()?``:`Enter a title.`),a(e.trim())}return(0,W.jsxs)(_e,{fields:$e,values:{title:e},errors:{title:n},onChange:(e,n)=>t(String(n)),onSubmit:o,children:[(0,W.jsx)(`button`,{type:`submit`,children:`Save draft`}),(0,W.jsx)(`output`,{children:i})]})}function tt(){let e=(0,U.useId)(),[t,n]=(0,U.useState)(`A short story`),r=t.trim()?``:`Enter a title.`;return(0,W.jsx)(O,{id:e,label:`Post title`,error:r,required:!0,children:(0,W.jsx)(V,{id:e,value:t,required:!0,"aria-invalid":!!r,"aria-describedby":r?e+`-error`:void 0,onChange:e=>n(e.currentTarget.value)})})}function nt(){let e={field:`attachments`,revision:`1`,canSave:!0,saveUrl:`reorder`,items:[`Introduction`,`Chapter one`].map((e,t)=>({id:String(t+1),label:e,kind:`file`,revision:`1`,position:t+1,previewUrl:``}))};return(0,W.jsx)(F,{id:`files`,label:`Chapters`,gallery:e,options:{async saveGallery(t,n){let{items:r,revision:i}=n,a=r.map(({id:t},n)=>({...e.items.find(e=>e.id===t),position:n+1}));return{status:200,data:{gallery:{...e,items:a,revision:String(Number(i)+1)}}}}}})}function rt(){let e=[{key:`title`,label:`Title`},{key:`author`,label:`Author`}],[t,n]=(0,U.useState)({});return(0,W.jsx)(he,{columns:e,layout:t,onLayoutChange:n})}function it(){let[e,t]=(0,U.useState)(`<p>Night train</p>`);return(0,W.jsx)(P,{id:`sample-html`,label:`Introduction`,value:e,change:t})}function at(){let[e,t]=(0,U.useState)(!1);return(0,W.jsxs)(`button`,{type:`button`,className:`flint-button`,onClick:()=>t(!e),children:[(0,W.jsx)(n,{name:e?`moon`:`sun`}),e?`Night`:`Day`]})}function ot(){let[e,t]=(0,U.useState)(!1);return(0,W.jsx)(B,{icon:e?`check`:`star`,label:e?`Saved`:`Save for later`,"aria-pressed":e,onClick:()=>t(!e)})}function st(){let[e,t]=(0,U.useState)(`Night train`);return(0,W.jsxs)(W.Fragment,{children:[(0,W.jsxs)(`label`,{children:[`Title`,(0,W.jsx)(V,{value:e,onChange:e=>t(e.currentTarget.value)})]}),(0,W.jsxs)(`output`,{children:[e.length,` characters`]})]})}function ct(){let[e,t]=(0,U.useState)(!1);return(0,W.jsxs)(W.Fragment,{children:[(0,W.jsx)(k,{onClick:()=>t(!0),children:`Read draft`}),(0,W.jsx)(A,{title:`Night train`,open:e,onClose:()=>t(!1),children:`The last train left the station at midnight.`})]})}function lt(){let[e,t]=(0,U.useState)(2);return(0,W.jsx)(T,{title:`Articles`,hint:e+` drafts`,children:(0,W.jsx)(k,{icon:`plus`,onClick:()=>t(e+1),children:`Add draft`})})}function ut(){return(0,W.jsx)(te,{title:`Delivery`,children:(0,W.jsxs)(`details`,{children:[(0,W.jsx)(`summary`,{children:`Delivery instructions`}),`Leave the order at reception.`]})})}function dt(){let[e,t]=(0,U.useState)({name:`Anne`}),[n,r]=(0,U.useState)(``);return(0,W.jsxs)(ve,{fields:[{key:`name`,label:`Display name`}],values:e,onChange:(n,r)=>t({...e,[n]:r}),onSubmit:()=>r(String(e.name)),children:[(0,W.jsx)(k,{type:`submit`,children:`Save name`}),(0,W.jsx)(`output`,{children:n})]})}function ft(){let e={collectionUrl:`/posts`,action:{key:`publish`,label:`Publish`},rows:[{id:`7`,revision:`1`,stale:!0}]},[t,n]=(0,U.useState)(e);async function r(){let t={...e,rows:[]};return n(t),t}return(0,W.jsxs)(W.Fragment,{children:[(0,W.jsx)(Ie,{action:t,recordId:`7`,onRefresh:r}),!t.rows.length&&(0,W.jsx)(`p`,{role:`status`,children:`Already published`})]})}function pt(){let[e,t]=(0,U.useState)(``);return(0,W.jsx)(O,{id:`sample-body`,label:`Article`,children:(0,W.jsx)(ne,{id:`sample-body`,value:e,onChange:t})})}function mt(){let e={key:`delivery`,saveUrl:``,snapshot:`1`,values:{note:`Reception`}},t=[{key:`note`,label:`Delivery note`}];async function n({values:e,version:t}){let n=String(e.note).trim();return n?{status:200,data:{values:{note:n},version:String(Number(t)+1)}}:{status:422,data:{errors:{note:`Enter a note.`}}}}return(0,W.jsx)(Ve,{section:e,fields:t,save:n})}function ht(){let[e,t]=(0,U.useState)(`draft`);return(0,W.jsxs)(`label`,{children:[`Visibility`,(0,W.jsxs)(z,{value:e,onChange:e=>t(e.currentTarget.value),children:[(0,W.jsx)(`option`,{value:`draft`,children:`Draft`}),(0,W.jsx)(`option`,{value:`published`,children:`Published`})]})]})}function X({shell:e,onBack:t}){return(0,W.jsx)(f,{...e,title:`Newsroom`,children:(0,W.jsx)(T,{title:`Newsroom`,children:(0,W.jsx)(k,{onClick:t,children:`Back to gallery`})})})}function gt(){return(0,W.jsx)(E,{items:[{key:`draft`,label:`Drafts`},{key:`live`,label:`Published`}],label:`Articles`,children:e=>e.key===`draft`?`Night train`:`A weekend by the coast`})}function _t(){let[e,t]=(0,U.useState)(0);return(0,W.jsxs)(W.Fragment,{children:[(0,W.jsx)(R,{text:`Reload the list`,children:n=>(0,W.jsx)(B,{icon:`refresh`,label:`Refresh`,"aria-describedby":n,onClick:()=>t(e+1)})}),(0,W.jsxs)(`output`,{children:[`Refreshes · `,e]})]})}var vt=async({parent:e})=>({nodes:e===`1`?[{id:`2`,parentId:`1`,label:`Travel`,hasChildren:!1,selectable:!0}]:[{id:`1`,label:`Articles`,hasChildren:!0,selectable:!1}]});function yt(){let[e,t]=(0,U.useState)(null);return(0,W.jsx)(N,{id:`section`,label:`Section`,source:vt,value:e,onChange:t})}var bt=`import { useState } from 'react'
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
`,xt=`import { useState } from 'react'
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
`,St=`import { useRef, useState } from 'react'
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
`,Ct=`import { useState } from 'react'
import { Button } from '@assurrussa/flint-react'

export default function Example() {
  const [drafts, setDrafts] = useState(1)
  return (
    <Button icon="plus" onClick={() => setDrafts(drafts + 1)}>
      Add draft ({drafts})
    </Button>
  )
}
`,wt=`import { useState } from 'react'
import { Checkbox } from '@assurrussa/flint-react'

export default function Example() {
  const [subscribed, setSubscribed] = useState(true)
  return (
    <Checkbox checked={subscribed} onChange={event => setSubscribed(event.currentTarget.checked)}>
      Email me weekly
    </Checkbox>
  )
}
`,Tt=`import { useState } from 'react'
import { ChoicePicker, type ChoiceValue } from '@assurrussa/flint-react'

const authors = [{ label: 'Anne', value: '7' }, { label: 'Mark', value: '9' }]
async function search(term: string) {
  return authors.filter(author => author.label.toLowerCase().includes(term.toLowerCase()))
}

export default function Example() {
  const [author, setAuthor] = useState<ChoiceValue>(null)
  return <ChoicePicker id="author" label="Author" source={search} value={author} onChange={setAuthor} />
}
`,Et=`import { useState } from 'react'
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
`,Dt=`import { useState } from 'react'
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
`,Ot=`import { useState } from 'react'
import { FileUpload } from '@assurrussa/flint-react'

export default function Example() {
  const config = { mode: 'multipart' as const, mediaTypes: ['text/plain'], maxBytes: 1024 }
  const [file, setFile] = useState<File>()
  return (
    <FileUpload id="attachment" label="Text file" config={config}
      selected={file?.name} onSelect={setFile} />
  )
}
`,kt=`import { useState } from 'react'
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
`,At=`import { useId, useState } from 'react'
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
`,jt=`import { GalleryEditor, type GalleryState, type GalleryEditorOptions } from '@assurrussa/flint-react'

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
`,Mt=`import { useState } from 'react'
import { GridLayoutEditor, type GridLayout } from '@assurrussa/flint-react/datagrid'

export default function Example() {
  const columns = [{ key: 'title', label: 'Title' }, { key: 'author', label: 'Author' }]
  const [layout, setLayout] = useState<GridLayout>({})
  return <GridLayoutEditor columns={columns} layout={layout} onLayoutChange={setLayout} />
}
`,Nt=`import { useState } from 'react'
import { HtmlEditor } from '@assurrussa/flint-react'

export default function Example() {
  const [source, setSource] = useState('<p>Night train</p>')
  return <HtmlEditor id="sample-html" label="Introduction" value={source} change={setSource} />
}
`,Pt=`import { useState } from 'react'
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
`,Ft=`import { useState } from 'react'
import { IconButton } from '@assurrussa/flint-react'

export default function Example() {
  const [saved, setSaved] = useState(false)
  return (
    <IconButton icon={saved ? 'check' : 'star'} label={saved ? 'Saved' : 'Save for later'}
      aria-pressed={saved} onClick={() => setSaved(!saved)} />
  )
}
`,It=`import { useState } from 'react'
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
`,Lt=`import { useState } from 'react'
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
`,Rt=`import { useState } from 'react'
import { Button, PageHeader } from '@assurrussa/flint-react'

export default function Example() {
  const [count, setCount] = useState(2)
  return (
    <PageHeader title="Articles" hint={count + ' drafts'}>
      <Button icon="plus" onClick={() => setCount(count + 1)}>Add draft</Button>
    </PageHeader>
  )
}
`,zt=`import { Panel } from '@assurrussa/flint-react'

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
`,Bt=`import { useState } from 'react'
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
`,Vt=`import { useState } from 'react'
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
`,Ht=`import { useState } from 'react'
import { FormField, RichTextEditor } from '@assurrussa/flint-react'

export default function Example() {
  const [body, setBody] = useState('')
  return (
    <FormField id="sample-body" label="Article">
      <RichTextEditor id="sample-body" value={body} onChange={setBody} />
    </FormField>
  )
}
`,Ut=`import { SectionEditor, type SectionRequest } from '@assurrussa/flint-react'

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
`,Wt=`import { useState } from 'react'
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
`,Gt=`import { Shell, PageHeader, Button, type ShellProps } from '@assurrussa/flint-react'

export default function Example({ shell, onBack }: { shell: ShellProps, onBack: () => void }) {
  return (
    <Shell {...shell} title="Newsroom">
      <PageHeader title="Newsroom">
        <Button onClick={onBack}>Back to gallery</Button>
      </PageHeader>
    </Shell>
  )
}
`,Kt=`import { Tabs } from '@assurrussa/flint-react'

export default function Example() {
  const items = [{ key: 'draft', label: 'Drafts' }, { key: 'live', label: 'Published' }]
  return (
    <Tabs items={items} label="Articles">
      {item => item.key === 'draft' ? 'Night train' : 'A weekend by the coast'}
    </Tabs>
  )
}
`,qt=`import { useState } from 'react'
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
`,Jt=`import { useState } from 'react'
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
`,Yt=`<script setup lang="ts">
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
`,Xt=`<script setup lang="ts">
import { ref } from 'vue'
import { Badge, Checkbox } from '@assurrussa/flint-vue'

const done = ref(false)
<\/script>

<template>
  <Checkbox v-model="done">Reviewed</Checkbox>
  <Badge :tone="done ? 'success' : 'warning'">{{ done ? 'Ready' : 'Pending' }}</Badge>
</template>
`,Zt=`<script setup lang="ts">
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
`,Qt=`<script setup lang="ts">
import { ref } from 'vue'
import { Button } from '@assurrussa/flint-vue'

const drafts = ref(1)
<\/script>

<template>
  <Button icon="plus" @click="drafts++">Add draft ({{ drafts }})</Button>
</template>
`,$t=`<script setup lang="ts">
import { ref } from 'vue'
import { Checkbox } from '@assurrussa/flint-vue'

const subscribed = ref(true)
<\/script>

<template>
  <Checkbox v-model="subscribed">Email me weekly</Checkbox>
</template>
`,en=`<script setup lang="ts">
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
`,tn=`<script setup lang="ts">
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
`,nn=`<script setup lang="ts">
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
`,rn=`<script setup lang="ts">
import { ref } from 'vue'
import { FileUpload } from '@assurrussa/flint-vue'

const config = { mode: 'multipart' as const, mediaTypes: ['text/plain'], maxBytes: 1024 }
const file = ref<File>()
<\/script>

<template>
  <FileUpload id="attachment" label="Text file" :config="config"
    :selected="file?.name" @select="file = $event" />
</template>
`,an=`<script setup lang="ts">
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
`,on=`<script setup lang="ts">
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
`,sn=`<script setup lang="ts">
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
`,cn=`<script setup lang="ts">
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
`,ln=`<script setup lang="ts">
import { ref } from 'vue'
import { HtmlEditor } from '@assurrussa/flint-vue'

const source = ref('<p>Night train</p>')
<\/script>

<template>
  <HtmlEditor id="sample-html" label="Introduction" :value="source" @change="source = $event" />
</template>
`,un=`<script setup lang="ts">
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
`,dn=`<script setup lang="ts">
import { ref } from 'vue'
import { IconButton } from '@assurrussa/flint-vue'

const saved = ref(false)
<\/script>

<template>
  <IconButton :icon="saved ? 'check' : 'star'" :label="saved ? 'Saved' : 'Save for later'"
    :aria-pressed="saved" @click="saved = !saved" />
</template>
`,fn=`<script setup lang="ts">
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
`,pn=`<script setup lang="ts">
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
`,mn=`<script setup lang="ts">
import { ref } from 'vue'
import { Button, PageHeader } from '@assurrussa/flint-vue'

const count = ref(2)
<\/script>

<template>
  <PageHeader title="Articles" :hint="count + ' drafts'">
    <Button icon="plus" @click="count++">Add draft</Button>
  </PageHeader>
</template>
`,hn=`<script setup lang="ts">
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
`,gn=`<script setup lang="ts">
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
`,_n=`<script setup lang="ts">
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
`,vn=`<script setup lang="ts">
import { ref } from 'vue'
import { FormField, RichTextEditor } from '@assurrussa/flint-vue'

const body = ref('')
<\/script>

<template>
  <FormField id="sample-body" label="Article">
    <RichTextEditor id="sample-body" v-model="body" />
  </FormField>
</template>
`,yn=`<script setup lang="ts">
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
`,bn=`<script setup lang="ts">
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
`,xn=`<script setup lang="ts">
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
`,Z=`<script setup lang="ts">
import { Tabs } from '@assurrussa/flint-vue'

const items = [{ key: 'draft', label: 'Drafts' }, { key: 'live', label: 'Published' }]
<\/script>

<template>
  <Tabs v-slot="{ item }" :items="items" label="Articles">
    {{ item.key === 'draft' ? 'Night train' : 'A weekend by the coast' }}
  </Tabs>
</template>
`,Sn=`<script setup lang="ts">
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
`,Cn=`<script setup lang="ts">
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
`,Q=Object.assign({"./examples/Alert.tsx":bt,"./examples/Badge.tsx":xt,"./examples/BatchEditor.tsx":St,"./examples/Button.tsx":Ct,"./examples/Checkbox.tsx":wt,"./examples/ChoicePicker.tsx":Tt,"./examples/DataGrid.tsx":Et,"./examples/Drawer.tsx":Dt,"./examples/FileUpload.tsx":Ot,"./examples/Form.tsx":kt,"./examples/FormField.tsx":At,"./examples/GalleryEditor.tsx":jt,"./examples/GridLayoutEditor.tsx":Mt,"./examples/HtmlEditor.tsx":Nt,"./examples/Icon.tsx":Pt,"./examples/IconButton.tsx":Ft,"./examples/Input.tsx":It,"./examples/Modal.tsx":Lt,"./examples/PageHeader.tsx":Rt,"./examples/Panel.tsx":zt,"./examples/ProfileForm.tsx":Bt,"./examples/RecordActionButton.tsx":Vt,"./examples/RichTextEditor.tsx":Ht,"./examples/SectionEditor.tsx":Ut,"./examples/Select.tsx":Wt,"./examples/Shell.tsx":Gt,"./examples/Tabs.tsx":Kt,"./examples/Tooltip.tsx":qt,"./examples/TreePicker.tsx":Jt}),wn=Object.assign({"./examples/Alert.vue":Yt,"./examples/Badge.vue":Xt,"./examples/BatchEditor.vue":Zt,"./examples/Button.vue":Qt,"./examples/Checkbox.vue":$t,"./examples/ChoicePicker.vue":en,"./examples/DataGrid.vue":tn,"./examples/Drawer.vue":nn,"./examples/FileUpload.vue":rn,"./examples/Form.vue":an,"./examples/FormField.vue":on,"./examples/GalleryEditor.vue":sn,"./examples/GridLayoutEditor.vue":cn,"./examples/HtmlEditor.vue":ln,"./examples/Icon.vue":un,"./examples/IconButton.vue":dn,"./examples/Input.vue":fn,"./examples/Modal.vue":pn,"./examples/PageHeader.vue":mn,"./examples/Panel.vue":hn,"./examples/ProfileForm.vue":gn,"./examples/RecordActionButton.vue":_n,"./examples/RichTextEditor.vue":vn,"./examples/SectionEditor.vue":yn,"./examples/Select.vue":bn,"./examples/Shell.vue":xn,"./examples/Tabs.vue":Z,"./examples/Tooltip.vue":Sn,"./examples/TreePicker.vue":Cn}),Tn=Object.keys(Q).map(e=>e.slice(11,-4)).sort(),En=[{key:`React`,label:`React`},{key:`Vue`,label:`Vue`}];function $(e){return e===`Form`||e===`DataGrid`}function Dn(e,t,n=!1){let r=t===`React`?Q[`./examples/`+e+`.tsx`]:wn[`./examples/`+e+`.vue`];if(!n||!$(e))return r;let i=`@assurrussa/flint-`+t.toLowerCase();return r.replaceAll(i+`/`,i+`-components/`)}async function On(e){let t=e.textContent;try{return await navigator.clipboard.writeText(t),`Code copied`}catch{if(!e.isConnected||e.textContent!==t)return``;e.focus();let n=document.createRange();n.selectNodeContents(e);let r=window.getSelection();return r?.removeAllRanges(),r?.addRange(n),`Code selected. Copy it from the page.`}}var kn=Object.assign({"../shared/examples/Alert.tsx":He,"../shared/examples/Badge.tsx":Ue,"../shared/examples/BatchEditor.tsx":We,"../shared/examples/Button.tsx":Ge,"../shared/examples/Checkbox.tsx":Ke,"../shared/examples/ChoicePicker.tsx":Ye,"../shared/examples/DataGrid.tsx":Xe,"../shared/examples/Drawer.tsx":Ze,"../shared/examples/FileUpload.tsx":Qe,"../shared/examples/Form.tsx":et,"../shared/examples/FormField.tsx":tt,"../shared/examples/GalleryEditor.tsx":nt,"../shared/examples/GridLayoutEditor.tsx":rt,"../shared/examples/HtmlEditor.tsx":it,"../shared/examples/Icon.tsx":at,"../shared/examples/IconButton.tsx":ot,"../shared/examples/Input.tsx":st,"../shared/examples/Modal.tsx":ct,"../shared/examples/PageHeader.tsx":lt,"../shared/examples/Panel.tsx":ut,"../shared/examples/ProfileForm.tsx":dt,"../shared/examples/RecordActionButton.tsx":ft,"../shared/examples/RichTextEditor.tsx":pt,"../shared/examples/SectionEditor.tsx":mt,"../shared/examples/Select.tsx":ht,"../shared/examples/Shell.tsx":X,"../shared/examples/Tabs.tsx":gt,"../shared/examples/Tooltip.tsx":_t,"../shared/examples/TreePicker.tsx":yt});function An({name:e,select:t,openShell:n}){let{t:r}=a(),[i,o]=(0,U.useState)(0),[s,c]=(0,U.useState)(``),[l,u]=(0,U.useState)(`panel`),d=(0,U.useRef)(null),f=kn[`../shared/examples/`+e+`.tsx`];async function p(){let e=d.current;if(!e)return;let t=await On(e);e===d.current&&c(t)}return(0,W.jsxs)(`section`,{className:`flint-panel flint-section flint-examples`,"aria-labelledby":`gallery-components`,children:[(0,W.jsxs)(`header`,{children:[(0,W.jsx)(`h2`,{id:`gallery-components`,children:r(`Explore components`)}),(0,W.jsx)(z,{value:e,"aria-label":r(`Select a component`),onChange:e=>{t(e.currentTarget.value),c(``)},children:Tn.map(e=>(0,W.jsx)(`option`,{children:e},e))})]}),(0,W.jsxs)(`div`,{className:`flint-example-workspace`,children:[(0,W.jsxs)(`section`,{"aria-labelledby":`example-preview`,children:[(0,W.jsxs)(`header`,{children:[(0,W.jsx)(`h3`,{id:`example-preview`,children:r(`Live preview`)}),e!==`Shell`&&(0,W.jsx)(k,{variant:`secondary`,icon:`refresh`,onClick:()=>o(e=>e+1),children:r(`Reset preview`)})]}),(0,W.jsx)(`div`,{className:`flint-example-preview`,"data-example":e,children:e===`Shell`?(0,W.jsx)(k,{onClick:n,children:r(`Preview full page`)}):(0,W.jsx)(f,{},e+i)})]}),(0,W.jsxs)(`section`,{className:`flint-example-source`,"aria-label":r(`Example code`),children:[$(e)&&(0,W.jsxs)(z,{"aria-label":r(`Example package`),value:l,onChange:e=>{u(e.currentTarget.value),c(``)},children:[(0,W.jsx)(`option`,{value:`panel`,children:r(`Panel SDK`)}),(0,W.jsx)(`option`,{value:`standalone`,children:r(`Standalone components`)})]}),(0,W.jsx)(E,{items:En,defaultKey:`React`,label:r(`Example language`),onChange:()=>c(``),children:t=>(0,W.jsx)(`pre`,{ref:d,tabIndex:0,children:(0,W.jsx)(`code`,{children:Dn(e,t.key,l===`standalone`)})},e+t.key+l)}),(0,W.jsxs)(`footer`,{children:[(0,W.jsx)(`span`,{role:`status`,children:s&&r(s)}),(0,W.jsx)(k,{variant:`secondary`,onClick:()=>void p(),children:r(`Copy code`)})]})]})]})]})}export{t as GalleryPage,Ae as a,Me as i,X as n,Ce as o,Pe as r,ke as s,An as t};