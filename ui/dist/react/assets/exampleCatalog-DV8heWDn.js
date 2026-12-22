import{r as e}from"./rolldown-runtime-XKyaHtl9.js";import{h as t,s as n}from"./vendor-Dh_Dp0Te.js";import{a as r,c as i,d as a,i as o,l as s,n as c,o as l,r as u,s as d,t as f,u as p}from"./primitives-CUzk3LP7.js";import{a as m,i as h,n as g,r as _,t as v}from"./Controls-C6dvwXay.js";import{t as y}from"./BatchEditor-G64j--Ge.js";import{t as b}from"./ChoicePicker-DQRcQM_F.js";import{n as x,t as S}from"./datagrid-DMVrPF6K.js";import{n as C,t as w}from"./Form-D9WzNwBI.js";import{t as T}from"./GalleryEditor-BAy7aGFk.js";import{n as E,r as D,t as ee}from"./EditorField-BmD7tA_4.js";import{$ as te,Dt as O,Et as ne,Ot as re,Q as ie,X as k,Z as A,bt as ae,ft as j,gt as oe,ht as M,it as N,nt as se,ot as ce,rt as le,yt as ue}from"./flint-core-CxJotnTA.js";import{t as P}from"./ProfileForm-B0rzsLzs.js";import{t as F}from"./Rating-7fH4VANT.js";import{J as I,K as L,U as R,V as z,W as B,Y as V,q as H,z as U}from"./list-ClgRAHcS.js";import{t as de}from"./ActionDialog-BB7ARJaA.js";import{a as W,r as G}from"./formRules-3r_IzVxT.js";import{n as fe,t as pe}from"./InlineSection-D51s-pQg.js";import{a as me,t as he}from"./sectionEditor-D00VpaPC.js";import{n as ge,t as _e}from"./SectionConflict-BmJSthP2.js";import{n as ve,r as ye}from"./hooks-CNoNaWO7.js";import{t as be}from"./GalleryPage-CfnVf86z.js";var K=new WeakMap;function q({action:e,recordId:t,selectedIds:n},r){if(!e||t!==void 0==(n!==void 0))return;let i=n??[t];if(!i.length||i.length>100||new Set(i).size!==i.length||n&&!e.bulkUrl)return;let{action:a,bulkUrl:o}=e,s=new Map(e.rows.map(e=>[e.id,e])),c=K.get(e);if(i.some(e=>s.get(e)?.stale||c?.has(e)))return{stale:!0};let l=i.map(e=>{let t=s.get(e);return t?.url?{id:e,values:{},revision:t.revision,recordActions:[{...t,key:a.key,url:t.url}]}:{id:e,values:{}}}),[u]=I([{...a,bulkUrl:o}],n?l:l[0],r);if(u)return{control:u}}function J(e,t,n){return le(e,t.records.map(e=>e.id),n)}function Y(e,t,n=N()){let r=q(e,t),i=r?.control;return i&&e.action&&J(e.action.collectionUrl,i,n)&&(i.disabled=ue(t,`Refresh the list before continuing.`)),r}function xe(){let e=new Set,t={busy:!1},n,r,i,a={...t,pending:N()};function o(){a={...t,pending:N()};for(let t of e)t()}function s(){i?.(),i=void 0}function c(e){t=e,!e.busy&&!e.retry&&s(),o()}function l(){!t.busy&&!t.retry&&c({busy:!1})}async function u(n,i){if(t.busy||t.draft||t.retry||!n.action)return;let a=Y(n,j.getState().language)?.control;if(!a?.records.length||a.disabled)return;r={key:a.action.key,collectionUrl:n.action.collectionUrl,href:window.location.href};let o=H(a,i),s=B(a,j.getState().language,i);if(!s)return c({busy:!1,draft:o});c({busy:!0});let l=await s;c({busy:!1}),l&&e.size&&await m(n,o)}function d(e,n){t.draft&&!t.busy&&c({busy:!1,draft:R(t.draft,e,n)})}async function f(e,t,n){let a=window.location.href;try{let o=await e.onRefresh(t.reason);if(n.aborted)return;let s=t.review;if(a!==window.location.href||i&&a!==r?.href)return c({busy:!1});if(o&&i&&(o.collectionUrl!==r?.collectionUrl||o.action.key!==r.key))throw Error(`Unexpected action descriptor`);if(s&&o){let e=s.control.records.map(e=>e.id),t=q({action:o,...s.control.row?{recordId:e[0]}:{selectedIds:e}},j.getState().language);if(t?.stale)throw Error(`The refreshed records changed again`);let n=V(s,t?.control);if(n){c({busy:!1,draft:n});return}}c({busy:!1,message:s?`No records are available. Refresh your selection.`:void 0})}catch{n.aborted||c({busy:!1,retry:t,message:t.reason===`success`?`Selected records updated. Could not refresh the list.`:`Could not refresh the list.`})}}async function p(e){if(t.busy||t.draft)return;let r=t.retry??{reason:`stale`};n=new AbortController,c({...t,busy:!0}),await f(e,r,n.signal)}async function m(e,a){let o=a??t.draft;if(!o||!o.control.records.length||o.control.disabled||t.busy||!r)return;let u=e.action;if(window.location.href!==r.href||u?.action.key!==r.key||u.collectionUrl!==r.collectionUrl||J(r.collectionUrl,o.control,N())||o.control.records.some(e=>K.get(u)?.has(e.id)))return l();n=new AbortController;let{signal:d}=n;s(),c({busy:!0,draft:t.draft}),i=te(r.collectionUrl,o.control.records.map(e=>e.id));let p=await ie(o.control.url,{method:`POST`,body:z(o.control,o),signal:d}).catch(()=>void 0);if(d.aborted)return;if(window.location.href!==r.href){c({busy:!1});return}let m=p?.response.status??0,h=p?.data??{};if(m===422){let e=U(h,j.getState().language,o)||h.message||`Check the submitted fields.`;c(a?{busy:!1,message:e}:{busy:!1,draft:L(o,h,e)})}else if(m===409)a&&O(h.notification),await f(e,{reason:`conflict`,review:a?void 0:o},d);else if([401,403,404,419].includes(m)){let t=K.get(u)??new Set;for(let e of o.control.records)t.add(e.id);K.set(u,t),O(re(h.notification)??ae(m,p?.response.headers),h),await f(e,{reason:`denied`},d)}else p?.response.ok&&h.location===r.collectionUrl?(O(h.notification),await f(e,{reason:`success`},d)):c({busy:!1,retry:{reason:`unknown`},message:`The result could not be confirmed. Check the record before retrying.`})}return{begin:u,cancel:l,change:d,submit:e=>m(e),refresh:p,getState:()=>a,subscribe(t){e.add(t);let r=ce(o);return a.pending!==N()&&o(),()=>{e.delete(t),r(),e.size||(n?.abort(),s())}}}}var X=e(t(),1),Z=n();function Se(e){let{language:t,t:n}=A(),[r]=(0,X.useState)(xe),i=(0,X.useSyncExternalStore)(r.subscribe,r.getState),a=Y(e,t,i.pending),o=a?.control;return(0,Z.jsxs)(Z.Fragment,{children:[i.retry||a?.stale?(0,Z.jsxs)(`span`,{className:`flint-action-retry`,children:[(0,Z.jsx)(`span`,{role:`alert`,children:n(i.message??`Refresh the list to review the changed selection.`)}),(0,Z.jsx)(`button`,{type:`button`,className:`flint-button flint-button-secondary`,disabled:i.busy,onClick:()=>void r.refresh(e),children:n(`Refresh list`)})]}):(0,Z.jsxs)(Z.Fragment,{children:[i.message&&(0,Z.jsx)(`span`,{role:`alert`,children:n(i.message)}),o&&(0,Z.jsxs)(`button`,{type:`button`,className:`flint-record-action flint-button `+(o.action.danger?`flint-button-danger`:`flint-button-secondary`),disabled:i.busy||!!o.disabled,title:o.disabled,"aria-label":o.label,"data-flint-tooltip":!o.disabled&&o.action.tooltip?n(o.action.tooltip):void 0,"aria-description":o.disabled,"aria-haspopup":`dialog`,onClick:t=>r.begin(e,t.currentTarget),children:[o.icon&&(0,Z.jsx)(k,{name:o.icon}),(0,Z.jsxs)(`span`,{children:[o.label,o.disabled&&(0,Z.jsx)(`small`,{children:o.disabled})]})]})]}),i.draft&&(0,Z.jsx)(de,{draft:i.draft,busy:i.busy,focusFallback:e.focusFallback,cancel:r.cancel,change:r.change,submit:()=>void r.submit(e)})]})}function Ce(e){return`fields`in e&&Array.isArray(e.fields)}function we(e){return`type`in e&&e.type&&![`text`,`email`,`number`,`search`,`tel`,`url`,`date`,`datetime-local`,`month`,`week`,`time`].includes(e.type.toLowerCase())?!1:!(`kind`in e)||e.read&&[`text`,`textarea`,`integer`,`boolean`,`select`].includes(e.kind)}function Q(e){return e===null||typeof e==`string`||typeof e==`number`||typeof e==`boolean`}function Te(e,t,n,r){if(!e.conflict)return;let i=[];for(let a of n){if(!we(a))continue;let n=a.key,o=G(e.conflict.values,n),s=G(e.values,n);if(!Q(o)||!Q(s)||o===s)continue;let c=(e,i)=>{if(G(i.relations,n))return me(i,n,e,t)??`—`;let o=G(r?.choices,n)?.find(t=>t.value===e);return o?M(t,o.label,o.labels):he(e,t,`currency`in a?a.currency:void 0)};i.push({key:n,label:M(t,a.label,a.labels),...G(e.conflict.lockedRatings,n)&&{locked:!0},current:c(o,e.conflict),mine:c(s,e.section)})}return i}function Ee(e,t,n){let r=!n&&Ce(e.section)?e.section:void 0,i=n??r?.fields;if(!i)throw Error(`SectionEditor needs a SectionForm from flint.EditSections or explicit fields.`);function a(n){let r=G(e.errors,n);return r&&oe(t,r,G(e.errorCodes,n),G(e.errorParams,n))}let o=Object.keys(e.errors).find(e=>!i.some(t=>t.key===e)),s=e.stopped?e.message:o?a(o):e.phase===`error`&&!Object.keys(e.errors).length?e.message:``;return{generalError:s,conflict:Te(e,t,i,r),manual:n?.map(n=>({field:n,value:G(e.values,n.key),error:a(n.key),label:M(t,n.label,n.labels)})),inline:r?.inline?{title:M(t,r.title??``,r.titles),section:r,fields:r.fields.map(t=>W(t,e.values)),choices:r.choices,dirty:e.dirty,saving:e.saving,busy:e.saving||e.loading,conflict:!!e.conflict,stopped:e.stopped,failed:!!s}:void 0,automatic:r?.fields.map(n=>{let i=G(r.relations,n.key),o=i?.some(t=>G(e.values,t)!==G(r.values,t)),s=G(r.relationChoices,n.key)??G(r.choices,n.key);return{field:W(n,e.values),value:G(e.values,n.key),error:a(n.key),disabled:e.stopped||!!G(e.conflict?.lockedRatings??r.lockedRatings,n.key)||!!i?.some(t=>!G(e.values,t)),searchUrl:fe(r,n.key,e.values),choices:o?[]:s?.map(e=>({...e,label:M(t,e.label,e.labels)}))}})}}function De({section:e,fields:t,save:n,saveLabel:r,savedMessage:i=`Section saved.`,useCurrentLabel:a,keepDraftLabel:o,stoppedMessage:s,onSaved:c,onRebased:d}){let{language:p,t:m}=A(),{state:h,setValue:g,save:_,resolveConflict:v,sync:y}=ye(e,{save:n,stoppedMessage:s,onRebased:d,onSaved:(e,t)=>{i&&ne({type:`success`,message:m(i)}),c?.(e,t)}});ve(h.dirty||h.saving);let b=(0,X.useId)(),x=(0,X.useRef)(null);(0,X.useLayoutEffect)(()=>{h.validation&&se(x.current)},[h.validation]);let{automatic:S,manual:C,generalError:w,conflict:T,inline:E}=Ee(h,p,t),D=(0,Z.jsxs)(Z.Fragment,{children:[S?.map(({field:e,value:t,error:n,choices:r,searchUrl:i,disabled:a})=>(0,Z.jsx)(ee,{prefix:b+`-`,field:e,choices:r,value:t,previewAside:!1,disabled:a,searchUrl:i,error:n,readOnlyFile:!1,onChange:t=>g(e.key,t),onFile:()=>{},onAdopt:()=>{},onRetry:()=>{},toggleRemoval:()=>{}},e.key)),C?.map(({field:e,label:t,value:n,error:r})=>{let i=`${b}-${e.key}`;return(0,Z.jsx)(l,{id:i,label:t,error:r,required:e.required,children:(0,Z.jsx)(`input`,{id:i,type:e.type??`text`,value:String(n??``),placeholder:e.placeholder,readOnly:h.stopped,"aria-invalid":!!r||void 0,"aria-describedby":r?i+`-error`:void 0,onChange:t=>g(e.key,t.target.value)})},e.key)}),w&&(0,Z.jsx)(f,{tone:`error`,children:m(w)}),T&&(0,Z.jsx)(`div`,{className:`flint-section-actions`,children:(0,Z.jsx)(_e,{rows:T,useCurrentLabel:a,keepDraftLabel:o,onResolve:v})}),(0,Z.jsx)(`footer`,{className:`flint-actions`,children:(0,Z.jsx)(u,{type:`submit`,disabled:!h.canSave,loading:h.saving,children:r??m(`Save`)})})]});return(0,Z.jsx)(`form`,{ref:x,className:`flint-panel flint-form`,onSubmit:e=>{e.preventDefault(),_()},children:E?(0,Z.jsx)(pe,{...E,save:()=>void _(),change:g,cancel:()=>y(h.conflict??h.section),children:D}):D})}function Oe(){let[e,t]=(0,X.useState)(!1);return(0,Z.jsx)(f,{tone:e?`success`:`info`,role:`status`,actions:(0,Z.jsx)(u,{variant:`secondary`,onClick:()=>t(!e),children:e?`Reset`:`Mark as ready`}),children:e?`Your draft is ready.`:`Waiting for review.`})}function ke(){let[e,t]=(0,X.useState)(!1);return(0,Z.jsxs)(Z.Fragment,{children:[(0,Z.jsx)(v,{checked:e,onChange:e=>t(e.currentTarget.checked),children:`Reviewed`}),(0,Z.jsx)(c,{tone:e?`success`:`warning`,children:e?`Ready`:`Pending`})]})}function Ae(){let[e]=(0,X.useState)({columns:[{key:`title`,label:`Title`,kind:`text`}],rows:{7:{id:`7`,revision:`1`,values:{title:`Night train`}}},previewUrl:`preview`,applyUrl:`apply`}),t=(0,X.useRef)(e);async function n(n,r){let{records:[i]}=r?.body,a=t.current.rows[i.id],o={title:{from:a.values.title,to:i.values.title}};if(n===`apply`){let n=String(Number(a.revision)+1);t.current={...e,rows:{7:{...a,values:i.values,revision:n}}}}return{response:{status:200,ok:!0},data:n===`preview`?{rows:[{id:a.id,revision:a.revision,changes:o}],confirmation:`reviewed`}:{updated:1,revisions:{7:t.current.rows[7].revision}}}}return(0,Z.jsx)(y,{edit:e,rows:[{id:`7`,label:`Post 7`}],request:n,onRefresh:async()=>t.current})}function je(){let[e,t]=(0,X.useState)(!0);return(0,Z.jsx)(v,{checked:e,onChange:e=>t(e.currentTarget.checked),children:`Email me weekly`})}var Me=[{label:`Anne`,value:`7`},{label:`Mark`,value:`9`}];async function Ne(e){return Me.filter(t=>t.label.toLowerCase().includes(e.toLowerCase()))}function Pe(){let[e,t]=(0,X.useState)(null);return(0,Z.jsx)(b,{id:`author`,label:`Author`,source:Ne,value:e,onChange:t})}function Fe(){let e=[{key:`title`,label:`Title`,sortable:!0}],t=[`Weekend`,`Night train`].map((e,t)=>({id:String(t),values:{title:e}})),[n,r]=(0,X.useState)();return(0,Z.jsx)(S,{columns:e,rows:n?.direction===`ascending`?[...t].reverse():t,emptyLabel:`No posts`,label:`Posts`,sort:n,onSort:r})}function Ie(){let[e,t]=(0,X.useState)(!1);return(0,Z.jsxs)(Z.Fragment,{children:[(0,Z.jsx)(u,{onClick:()=>t(!0),children:`Read draft`}),(0,Z.jsx)(o,{title:`Night train`,open:e,onClose:()=>t(!1),children:`The last train left the station at midnight.`})]})}function Le(){let e={mode:`multipart`,mediaTypes:[`text/plain`],maxBytes:1024},[t,n]=(0,X.useState)();return(0,Z.jsx)(r,{id:`attachment`,label:`Text file`,config:e,selected:t?.name,onSelect:n})}var Re=[{key:`title`,label:`Post title`,kind:`text`}];function ze(){let[e,t]=(0,X.useState)(``),[n,r]=(0,X.useState)(``),[i,a]=(0,X.useState)(``);function o(){r(e.trim()?``:`Enter a title.`),a(e.trim())}return(0,Z.jsxs)(w,{fields:Re,values:{title:e},errors:{title:n},onChange:(e,n)=>t(String(n)),onSubmit:o,children:[(0,Z.jsx)(`button`,{type:`submit`,children:`Save draft`}),(0,Z.jsx)(`output`,{children:i})]})}function Be(){let e=(0,X.useId)(),[t,n]=(0,X.useState)(`A short story`),r=t.trim()?``:`Enter a title.`;return(0,Z.jsx)(l,{id:e,label:`Post title`,error:r,required:!0,children:(0,Z.jsx)(_,{id:e,value:t,required:!0,"aria-invalid":!!r,"aria-describedby":r?e+`-error`:void 0,onChange:e=>n(e.currentTarget.value)})})}function Ve(){let e={field:`attachments`,revision:`1`,canSave:!0,saveUrl:`reorder`,items:[`Introduction`,`Chapter one`].map((e,t)=>({id:String(t+1),label:e,kind:`file`,revision:`1`,position:t+1,previewUrl:``}))};return(0,Z.jsx)(T,{id:`files`,label:`Chapters`,gallery:e,options:{async saveGallery(t,n){let{items:r,revision:i}=n,a=r.map(({id:t},n)=>({...e.items.find(e=>e.id===t),position:n+1}));return{status:200,data:{gallery:{...e,items:a,revision:String(Number(i)+1)}}}}}})}function He(){let e=[{key:`title`,label:`Title`},{key:`author`,label:`Author`}],[t,n]=(0,X.useState)({});return(0,Z.jsx)(x,{columns:e,layout:t,onLayoutChange:n})}function Ue(){let[e,t]=(0,X.useState)(`<p>Night train</p>`);return(0,Z.jsx)(E,{id:`sample-html`,label:`Introduction`,value:e,change:t})}function We(){let[e,t]=(0,X.useState)(!1);return(0,Z.jsxs)(`button`,{type:`button`,className:`flint-button`,onClick:()=>t(!e),children:[(0,Z.jsx)(k,{name:e?`moon`:`sun`}),e?`Night`:`Day`]})}function Ge(){let[e,t]=(0,X.useState)(!1);return(0,Z.jsx)(g,{icon:e?`check`:`star`,label:e?`Saved`:`Save for later`,"aria-pressed":e,onClick:()=>t(!e)})}function Ke(){let[e,t]=(0,X.useState)(`Night train`);return(0,Z.jsxs)(Z.Fragment,{children:[(0,Z.jsxs)(`label`,{children:[`Title`,(0,Z.jsx)(_,{value:e,onChange:e=>t(e.currentTarget.value)})]}),(0,Z.jsxs)(`output`,{children:[e.length,` characters`]})]})}function qe(){let[e,t]=(0,X.useState)(!1);return(0,Z.jsxs)(Z.Fragment,{children:[(0,Z.jsx)(u,{onClick:()=>t(!0),children:`Read draft`}),(0,Z.jsx)(d,{title:`Night train`,open:e,onClose:()=>t(!1),children:`The last train left the station at midnight.`})]})}function Je(){let[e,t]=(0,X.useState)(2);return(0,Z.jsx)(i,{title:`Articles`,hint:e+` drafts`,children:(0,Z.jsx)(u,{icon:`plus`,onClick:()=>t(e+1),children:`Add draft`})})}function $(){return(0,Z.jsx)(s,{title:`Delivery`,children:(0,Z.jsxs)(`details`,{children:[(0,Z.jsx)(`summary`,{children:`Delivery instructions`}),`Leave the order at reception.`]})})}function Ye(){let[e,t]=(0,X.useState)({name:`Anne`}),[n,r]=(0,X.useState)(``);return(0,Z.jsxs)(P,{fields:[{key:`name`,label:`Display name`}],values:e,onChange:(n,r)=>t({...e,[n]:r}),onSubmit:()=>r(String(e.name)),children:[(0,Z.jsx)(u,{type:`submit`,children:`Save name`}),(0,Z.jsx)(`output`,{children:n})]})}function Xe(){let[e,t]=(0,X.useState)(`3`);return(0,Z.jsx)(F,{label:`Quality`,value:e,confirm:!0,onChange:t})}function Ze(){let e={collectionUrl:`/posts`,action:{key:`publish`,label:`Publish`},rows:[{id:`7`,revision:`1`,stale:!0}]},[t,n]=(0,X.useState)(e);async function r(){let t={...e,rows:[]};return n(t),t}return(0,Z.jsxs)(Z.Fragment,{children:[(0,Z.jsx)(Se,{action:t,recordId:`7`,onRefresh:r}),!t.rows.length&&(0,Z.jsx)(`p`,{role:`status`,children:`Already published`})]})}function Qe(){let[e,t]=(0,X.useState)(``);return(0,Z.jsx)(l,{id:`sample-body`,label:`Article`,children:(0,Z.jsx)(p,{id:`sample-body`,value:e,onChange:t})})}function $e(){let e={key:`delivery`,saveUrl:``,snapshot:`1`,values:{note:`Reception`}},t=[{key:`note`,label:`Delivery note`}];async function n({values:e,version:t}){let n=String(e.note).trim();return n?{status:200,data:{values:{note:n},version:String(Number(t)+1)}}:{status:422,data:{errors:{note:`Enter a note.`}}}}return(0,Z.jsx)(De,{section:e,fields:t,save:n})}function et(){let[e,t]=(0,X.useState)(`draft`);return(0,Z.jsxs)(`label`,{children:[`Visibility`,(0,Z.jsxs)(h,{value:e,onChange:e=>t(e.currentTarget.value),children:[(0,Z.jsx)(`option`,{value:`draft`,children:`Draft`}),(0,Z.jsx)(`option`,{value:`published`,children:`Published`})]})]})}var tt=[{key:`title`,label:`Title`,kind:`text`},{key:`services`,label:`Services`,kind:`multiselect`,choices:[{value:`delivery`,label:`Delivery`},{value:`setup`,label:`Setup`}]}];function nt(){let[e,t]=(0,X.useState)(``),[n,r]=(0,X.useState)([]),[i,a]=(0,X.useState)(``);return(0,Z.jsxs)(C,{fields:tt,values:{title:e,services:n},onChange:(e,n)=>t(String(n)),onSelection:(e,t)=>r(t),onSubmit:()=>a([e,...n].join(` · `)),children:[(0,Z.jsx)(`button`,{type:`submit`,children:`Save draft`}),(0,Z.jsx)(`output`,{children:i})]})}function rt(){return(0,Z.jsx)(a,{items:[{key:`draft`,label:`Drafts`},{key:`live`,label:`Published`}],label:`Articles`,children:e=>e.key===`draft`?`Night train`:`A weekend by the coast`})}function it(){let[e,t]=(0,X.useState)(0);return(0,Z.jsxs)(Z.Fragment,{children:[(0,Z.jsx)(m,{text:`Reload the list`,children:n=>(0,Z.jsx)(g,{icon:`refresh`,label:`Refresh`,"aria-describedby":n,onClick:()=>t(e+1)})}),(0,Z.jsxs)(`output`,{children:[`Refreshes · `,e]})]})}var at=async({parent:e})=>({nodes:e===`1`?[{id:`2`,parentId:`1`,label:`Travel`,hasChildren:!1,selectable:!0}]:[{id:`1`,label:`Articles`,hasChildren:!0,selectable:!1}]});function ot(){let[e,t]=(0,X.useState)(null);return(0,Z.jsx)(D,{id:`section`,label:`Section`,source:at,value:e,onChange:t})}var st=[{key:`venue`,title:`Venue`},{key:`review`,title:`Review`}];function ct(){let[e,t]=(0,X.useState)(`venue`),[n,r]=(0,X.useState)(`Harbour Hall`),[i,a]=(0,X.useState)(``);function o(e){e===`finish`&&a(n),t(e===`next`?`review`:`venue`)}return(0,Z.jsxs)(ge,{steps:st,step:e,onAction:o,children:[e===`venue`?(0,Z.jsxs)(`label`,{children:[`Venue name `,(0,Z.jsx)(`input`,{value:n,onChange:e=>r(e.target.value)})]}):(0,Z.jsx)(`p`,{children:n}),i&&(0,Z.jsxs)(`output`,{children:[`Confirmed `,i]})]})}var lt=Object.assign({"./examples/Alert.tsx":`import { useState } from 'react'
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
`,"./examples/Alert.vue":`<script setup lang="ts">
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
`,"./examples/Badge.tsx":`import { useState } from 'react'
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
`,"./examples/Badge.vue":`<script setup lang="ts">
import { ref } from 'vue'
import { Badge, Checkbox } from '@assurrussa/flint-vue'

const done = ref(false)
<\/script>

<template>
  <Checkbox v-model="done">Reviewed</Checkbox>
  <Badge :tone="done ? 'success' : 'warning'">{{ done ? 'Ready' : 'Pending' }}</Badge>
</template>
`,"./examples/BatchEditor.tsx":`import { useRef, useState } from 'react'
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
`,"./examples/BatchEditor.vue":`<script setup lang="ts">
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
`,"./examples/Checkbox.tsx":`import { useState } from 'react'
import { Checkbox } from '@assurrussa/flint-react'

export default function Example() {
  const [subscribed, setSubscribed] = useState(true)
  return (
    <Checkbox checked={subscribed} onChange={event => setSubscribed(event.currentTarget.checked)}>
      Email me weekly
    </Checkbox>
  )
}
`,"./examples/Checkbox.vue":`<script setup lang="ts">
import { ref } from 'vue'
import { Checkbox } from '@assurrussa/flint-vue'

const subscribed = ref(true)
<\/script>

<template>
  <Checkbox v-model="subscribed">Email me weekly</Checkbox>
</template>
`,"./examples/ChoicePicker.tsx":`import { useState } from 'react'
import { ChoicePicker, type ChoiceValue } from '@assurrussa/flint-react'

const authors = [{ label: 'Anne', value: '7' }, { label: 'Mark', value: '9' }]
async function search(term: string) {
  return authors.filter(author => author.label.toLowerCase().includes(term.toLowerCase()))
}

export default function Example() {
  const [author, setAuthor] = useState<ChoiceValue>(null)
  return <ChoicePicker id="author" label="Author" source={search} value={author} onChange={setAuthor} />
}
`,"./examples/ChoicePicker.vue":`<script setup lang="ts">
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
`,"./examples/DataGrid.tsx":`import { useState } from 'react'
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
`,"./examples/DataGrid.vue":`<script setup lang="ts">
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
`,"./examples/Drawer.tsx":`import { useState } from 'react'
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
`,"./examples/Drawer.vue":`<script setup lang="ts">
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
`,"./examples/FileUpload.tsx":`import { useState } from 'react'
import { FileUpload } from '@assurrussa/flint-react'

export default function Example() {
  const config = { mode: 'multipart' as const, mediaTypes: ['text/plain'], maxBytes: 1024 }
  const [file, setFile] = useState<File>()
  return (
    <FileUpload id="attachment" label="Text file" config={config}
      selected={file?.name} onSelect={setFile} />
  )
}
`,"./examples/FileUpload.vue":`<script setup lang="ts">
import { ref } from 'vue'
import { FileUpload } from '@assurrussa/flint-vue'

const config = { mode: 'multipart' as const, mediaTypes: ['text/plain'], maxBytes: 1024 }
const file = ref<File>()
<\/script>

<template>
  <FileUpload id="attachment" label="Text file" :config="config"
    :selected="file?.name" @select="file = $event" />
</template>
`,"./examples/Form.tsx":`import { useState } from 'react'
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
`,"./examples/Form.vue":`<script setup lang="ts">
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
`,"./examples/FormField.tsx":`import { useId, useState } from 'react'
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
`,"./examples/FormField.vue":`<script setup lang="ts">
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
`,"./examples/GalleryEditor.tsx":`import { GalleryEditor, type GalleryState, type GalleryEditorOptions } from '@assurrussa/flint-react'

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
`,"./examples/GalleryEditor.vue":`<script setup lang="ts">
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
`,"./examples/GridLayoutEditor.tsx":`import { useState } from 'react'
import { GridLayoutEditor, type GridLayout } from '@assurrussa/flint-react/datagrid'

export default function Example() {
  const columns = [{ key: 'title', label: 'Title' }, { key: 'author', label: 'Author' }]
  const [layout, setLayout] = useState<GridLayout>({})
  return <GridLayoutEditor columns={columns} layout={layout} onLayoutChange={setLayout} />
}
`,"./examples/GridLayoutEditor.vue":`<script setup lang="ts">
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
`,"./examples/HtmlEditor.tsx":`import { useState } from 'react'
import { HtmlEditor } from '@assurrussa/flint-react'

export default function Example() {
  const [source, setSource] = useState('<p>Night train</p>')
  return <HtmlEditor id="sample-html" label="Introduction" value={source} change={setSource} />
}
`,"./examples/HtmlEditor.vue":`<script setup lang="ts">
import { ref } from 'vue'
import { HtmlEditor } from '@assurrussa/flint-vue'

const source = ref('<p>Night train</p>')
<\/script>

<template>
  <HtmlEditor id="sample-html" label="Introduction" :value="source" @change="source = $event" />
</template>
`,"./examples/Icon.tsx":`import { useState } from 'react'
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
`,"./examples/Icon.vue":`<script setup lang="ts">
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
`,"./examples/IconButton.tsx":`import { useState } from 'react'
import { IconButton } from '@assurrussa/flint-react'

export default function Example() {
  const [saved, setSaved] = useState(false)
  return (
    <IconButton icon={saved ? 'check' : 'star'} label={saved ? 'Saved' : 'Save for later'}
      aria-pressed={saved} onClick={() => setSaved(!saved)} />
  )
}
`,"./examples/IconButton.vue":`<script setup lang="ts">
import { ref } from 'vue'
import { IconButton } from '@assurrussa/flint-vue'

const saved = ref(false)
<\/script>

<template>
  <IconButton :icon="saved ? 'check' : 'star'" :label="saved ? 'Saved' : 'Save for later'"
    :aria-pressed="saved" @click="saved = !saved" />
</template>
`,"./examples/Input.tsx":`import { useState } from 'react'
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
`,"./examples/Input.vue":`<script setup lang="ts">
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
`,"./examples/Modal.tsx":`import { useState } from 'react'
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
`,"./examples/Modal.vue":`<script setup lang="ts">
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
`,"./examples/PageHeader.tsx":`import { useState } from 'react'
import { Button, PageHeader } from '@assurrussa/flint-react'

export default function Example() {
  const [count, setCount] = useState(2)
  return (
    <PageHeader title="Articles" hint={count + ' drafts'}>
      <Button icon="plus" onClick={() => setCount(count + 1)}>Add draft</Button>
    </PageHeader>
  )
}
`,"./examples/PageHeader.vue":`<script setup lang="ts">
import { ref } from 'vue'
import { Button, PageHeader } from '@assurrussa/flint-vue'

const count = ref(2)
<\/script>

<template>
  <PageHeader title="Articles" :hint="count + ' drafts'">
    <Button icon="plus" @click="count++">Add draft</Button>
  </PageHeader>
</template>
`,"./examples/Panel.tsx":`import { Panel } from '@assurrussa/flint-react'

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
`,"./examples/Panel.vue":`<script setup lang="ts">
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
`,"./examples/ProfileForm.tsx":`import { useState } from 'react'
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
`,"./examples/ProfileForm.vue":`<script setup lang="ts">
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
`,"./examples/Rating.tsx":`import { useState } from 'react'
import { Rating } from '@assurrussa/flint-react'

export default function Example() {
  const [value, setValue] = useState('3')
  return <Rating label="Quality" value={value} confirm onChange={setValue} />
}
`,"./examples/Rating.vue":`<script setup lang="ts">
import { ref } from 'vue'
import { Rating } from '@assurrussa/flint-vue'

const value = ref('3')
<\/script>

<template>
  <Rating label="Quality" :value="value" confirm @change="value = $event" />
</template>
`,"./examples/RecordActionButton.tsx":`import { useState } from 'react'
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
`,"./examples/RecordActionButton.vue":`<script setup lang="ts">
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
`,"./examples/RichTextEditor.tsx":`import { useState } from 'react'
import { FormField, RichTextEditor } from '@assurrussa/flint-react'

export default function Example() {
  const [body, setBody] = useState('')
  return (
    <FormField id="sample-body" label="Article">
      <RichTextEditor id="sample-body" value={body} onChange={setBody} />
    </FormField>
  )
}
`,"./examples/RichTextEditor.vue":`<script setup lang="ts">
import { ref } from 'vue'
import { FormField, RichTextEditor } from '@assurrussa/flint-vue'

const body = ref('')
<\/script>

<template>
  <FormField id="sample-body" label="Article">
    <RichTextEditor id="sample-body" v-model="body" />
  </FormField>
</template>
`,"./examples/SectionEditor.tsx":`import { SectionEditor, type SectionRequest } from '@assurrussa/flint-react'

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
`,"./examples/SectionEditor.vue":`<script setup lang="ts">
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
`,"./examples/Select.tsx":`import { useState } from 'react'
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
`,"./examples/Select.vue":`<script setup lang="ts">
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
`,"./examples/SelectionForm.tsx":`import { useState } from 'react'
import { SelectionForm, type SelectionField } from '@assurrussa/flint-react/form'

const fields: SelectionField[] = [
  { key: 'title', label: 'Title', kind: 'text' },
  { key: 'services', label: 'Services', kind: 'multiselect', choices: [
    { value: 'delivery', label: 'Delivery' }, { value: 'setup', label: 'Setup' },
  ] },
]

export default function Example() {
  const [title, setTitle] = useState('')
  const [services, setServices] = useState<string[]>([])
  const [draft, save] = useState('')
  return (
    <SelectionForm fields={fields} values={{ title, services }}
      onChange={(_, value) => setTitle(String(value))}
      onSelection={(_, values) => setServices(values)}
      onSubmit={() => save([title, ...services].join(' · '))}>
      <button type="submit">Save draft</button>
      <output>{draft}</output>
    </SelectionForm>
  )
}
`,"./examples/SelectionForm.vue":`<script setup lang="ts">
import { ref } from 'vue'
import { SelectionForm, type SelectionField } from '@assurrussa/flint-vue/form'

const fields: SelectionField[] = [
  { key: 'title', label: 'Title', kind: 'text' },
  { key: 'services', label: 'Services', kind: 'multiselect', choices: [
    { value: 'delivery', label: 'Delivery' }, { value: 'setup', label: 'Setup' },
  ] },
]
const title = ref('')
const services = ref<string[]>([])
const draft = ref('')
<\/script>

<template>
  <SelectionForm :fields="fields" :values="{ title, services }"
    @change="(_, value) => title = String(value)"
    @selection="(_, values) => services = values"
    @submit="draft = [title, ...services].join(' · ')">
    <button type="submit">Save draft</button>
    <output>{{ draft }}</output>
  </SelectionForm>
</template>
`,"./examples/Shell.tsx":`import { Shell, PageHeader, Button, type ShellProps } from '@assurrussa/flint-react'

export default function Example({ shell, onBack }: { shell: ShellProps, onBack: () => void }) {
  return (
    <Shell {...shell} title="Newsroom">
      <PageHeader title="Newsroom">
        <Button onClick={onBack}>Back to gallery</Button>
      </PageHeader>
    </Shell>
  )
}
`,"./examples/Shell.vue":`<script setup lang="ts">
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
`,"./examples/Tabs.tsx":`import { Tabs } from '@assurrussa/flint-react'

export default function Example() {
  const items = [{ key: 'draft', label: 'Drafts' }, { key: 'live', label: 'Published' }]
  return (
    <Tabs items={items} label="Articles">
      {item => item.key === 'draft' ? 'Night train' : 'A weekend by the coast'}
    </Tabs>
  )
}
`,"./examples/Tabs.vue":`<script setup lang="ts">
import { Tabs } from '@assurrussa/flint-vue'

const items = [{ key: 'draft', label: 'Drafts' }, { key: 'live', label: 'Published' }]
<\/script>

<template>
  <Tabs v-slot="{ item }" :items="items" label="Articles">
    {{ item.key === 'draft' ? 'Night train' : 'A weekend by the coast' }}
  </Tabs>
</template>
`,"./examples/Tooltip.tsx":`import { useState } from 'react'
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
`,"./examples/Tooltip.vue":`<script setup lang="ts">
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
`,"./examples/TreePicker.tsx":`import { useState } from 'react'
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
`,"./examples/TreePicker.vue":`<script setup lang="ts">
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
`,"./examples/Wizard.tsx":`import { useState } from 'react'
import { Wizard, type WizardAction } from '@assurrussa/flint-react/form'

const steps = [{ key: 'venue', title: 'Venue' }, { key: 'review', title: 'Review' }]

export default function Example() {
  const [step, setStep] = useState('venue')
  const [name, setName] = useState('Harbour Hall')
  const [confirmed, setConfirmed] = useState('')

  function move(action: WizardAction) {
    if (action === 'finish') setConfirmed(name)
    setStep(action === 'next' ? 'review' : 'venue')
  }

  return (
    <Wizard steps={steps} step={step} onAction={move}>
      {step === 'venue'
        ? <label>Venue name <input value={name} onChange={event => setName(event.target.value)} /></label>
        : <p>{name}</p>}
      {confirmed && <output>Confirmed {confirmed}</output>}
    </Wizard>
  )
}
`,"./examples/Wizard.vue":`<script setup lang="ts">
import { ref } from 'vue'
import { Wizard, type WizardAction } from '@assurrussa/flint-vue/form'

const steps = [{ key: 'venue', title: 'Venue' }, { key: 'review', title: 'Review' }]
const step = ref('venue')
const name = ref('Harbour Hall')
const confirmed = ref('')

function move(action: WizardAction) {
  if (action === 'finish') confirmed.value = name.value
  step.value = action === 'next' ? 'review' : 'venue'
}
<\/script>

<template>
  <Wizard :steps="steps" :step="step" :on-action="move">
    <label v-if="step === 'venue'">Venue name <input v-model="name" /></label>
    <p v-else>{{ name }}</p>
    <output v-if="confirmed">Confirmed {{ confirmed }}</output>
  </Wizard>
</template>
`}),ut=Object.assign({"../shared/examples/Alert.tsx":Oe,"../shared/examples/Badge.tsx":ke,"../shared/examples/BatchEditor.tsx":Ae,"../shared/examples/Checkbox.tsx":je,"../shared/examples/ChoicePicker.tsx":Pe,"../shared/examples/DataGrid.tsx":Fe,"../shared/examples/Drawer.tsx":Ie,"../shared/examples/FileUpload.tsx":Le,"../shared/examples/Form.tsx":ze,"../shared/examples/FormField.tsx":Be,"../shared/examples/GalleryEditor.tsx":Ve,"../shared/examples/GridLayoutEditor.tsx":He,"../shared/examples/HtmlEditor.tsx":Ue,"../shared/examples/Icon.tsx":We,"../shared/examples/IconButton.tsx":Ge,"../shared/examples/Input.tsx":Ke,"../shared/examples/Modal.tsx":qe,"../shared/examples/PageHeader.tsx":Je,"../shared/examples/Panel.tsx":$,"../shared/examples/ProfileForm.tsx":Ye,"../shared/examples/Rating.tsx":Xe,"../shared/examples/RecordActionButton.tsx":Ze,"../shared/examples/RichTextEditor.tsx":Qe,"../shared/examples/SectionEditor.tsx":$e,"../shared/examples/Select.tsx":et,"../shared/examples/SelectionForm.tsx":nt,"../shared/examples/Shell.tsx":be,"../shared/examples/Tabs.tsx":rt,"../shared/examples/Tooltip.tsx":it,"../shared/examples/TreePicker.tsx":ot,"../shared/examples/Wizard.tsx":ct});export{ut as previews,lt as sources};