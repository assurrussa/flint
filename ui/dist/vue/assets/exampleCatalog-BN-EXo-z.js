import{C as e,M as t,O as n,S as r,T as i,U as a,V as o,W as s,Z as c,at as l,ct as u,et as d,ft as f,g as p,it as m,j as h,k as g,lt as _,q as ee,rt as v,st as y,tt as b,ut as x,v as S,w as C,x as w,y as T}from"./vendor-B6OepPQo.js";import{A as E,B as D,Et as O,I as te,L as k,M as ne,Mt as re,N as A,Nt as j,Pt as M,R as N,St as ie,Tt as ae,a as oe,c as se,d as P,f as F,j as I,l as L,o as ce,s as R,u as z,vt as B,xt as V,z as H}from"./flint-core-Uf8VMxwR.js";import{a as U,c as W,o as G,s as le,t as ue}from"./GalleryPage-D8H2Tm9R.js";import{r as de,t as fe}from"./BatchEditor-DVfvef5B.js";import{a as pe,i as me,n as he,o as ge,r as _e,s as ve,t as ye}from"./EditorField-DWZvRr7m.js";import{n as be,t as xe}from"./datagrid-BLct1AAk.js";import{t as Se}from"./Form-CCnvugdz.js";import{t as K}from"./Input-Bx9D69lC.js";import{t as Ce}from"./ProfileForm-DQOcqlvZ.js";import{J as we,K as Te,U as Ee,V as De,W as Oe,Y as ke,q as Ae,z as je}from"./list-PLUt_uOU.js";import{r as q}from"./formRules-DqaaRHR5.js";import{t as Me}from"./sectionEditor-CNmhG0l4.js";import{n as Ne,r as Pe,t as Fe}from"./WizardActions-CeEVXmaJ.js";import{n as Ie,r as Le}from"./composables-PwmJk0LE.js";var Re=h({__name:`FileUpload`,props:{id:{},label:{},config:{},previewAside:{type:Boolean,default:!1},required:{type:Boolean},errorId:{},disabled:{type:Boolean,default:!1},readOnly:{type:Boolean,default:!1},current:{},selected:{},upload:{},pending:{},savedProcessing:{},removal:{},canProcess:{type:Boolean},processingRequired:{type:Boolean},retryProcessing:{}},emits:[`select`,`retry`,`adopt`,`toggle-removal`],setup(t,{emit:n}){let r=n;return(n,i)=>(o(),e(me,{id:t.id,label:t.label,config:t.config,"preview-aside":t.previewAside,required:t.required,"error-id":t.errorId,disabled:t.disabled,"read-only":t.readOnly,current:t.current,selected:t.selected,upload:t.upload,pending:t.pending,"saved-processing":t.savedProcessing,removal:t.removal,"can-process":t.canProcess,"processing-required":t.processingRequired,"retry-processing":t.retryProcessing,onSelect:i[0]||=(e,t)=>r(`select`,e,t),onRetry:i[1]||=e=>r(`retry`),onAdopt:i[2]||=e=>r(`adopt`),onToggleRemoval:i[3]||=e=>r(`toggle-removal`)},null,8,[`id`,`label`,`config`,`preview-aside`,`required`,`error-id`,`disabled`,`read-only`,`current`,`selected`,`upload`,`pending`,`saved-processing`,`removal`,`can-process`,`processing-required`,`retry-processing`]))}}),ze=h({__name:`RichTextEditor`,props:{id:{},modelValue:{},value:{},disabled:{type:Boolean,default:!1},required:{type:Boolean,default:!1},errorId:{},images:{},videoChoicesUrl:{},mediaUpload:{},preset:{}},emits:[`update:modelValue`,`change`],setup(t,{emit:n}){let r=t,i=n,a=w(()=>r.modelValue??r.value);function s(e){i(`update:modelValue`,e),i(`change`,e)}return(n,r)=>(o(),e(he,{id:t.id,value:a.value,disabled:t.disabled,required:t.required,"error-id":t.errorId,images:t.images,"video-choices-url":t.videoChoicesUrl,"media-upload":t.mediaUpload,preset:t.preset,onChange:s},null,8,[`id`,`value`,`disabled`,`required`,`error-id`,`images`,`video-choices-url`,`media-upload`,`preset`]))}});function Be(e){return`fields`in e&&Array.isArray(e.fields)}function Ve(e){return`type`in e&&e.type&&![`text`,`email`,`number`,`search`,`tel`,`url`,`date`,`datetime-local`,`month`,`week`,`time`].includes(e.type.toLowerCase())?!1:!(`kind`in e)||e.read&&[`text`,`integer`,`boolean`,`select`].includes(e.kind)}function J(e){return e===null||typeof e==`string`||typeof e==`number`||typeof e==`boolean`}function He(e,t,n,r){if(!e.conflict)return;let i=[];for(let a of n){if(!Ve(a))continue;let n=a.key,o=q(e.conflict.values,n),s=q(e.values,n);if(!J(o)||!J(s)||o===s)continue;let c=e=>{let i=q(r?.choices,n)?.find(t=>t.value===e);return i?V(t,i.label,i.labels):Me(e,t,`currency`in a?a.currency:void 0)};i.push({key:n,label:V(t,a.label,a.labels),current:c(o),mine:c(s)})}return i}function Ue(e,t,n){let r=!n&&Be(e.section)?e.section:void 0,i=n??r?.fields;if(!i)throw Error(`SectionEditor needs a SectionForm from flint.EditSections or explicit fields.`);function a(n){let r=q(e.errors,n);return r&&ie(t,r,q(e.errorCodes,n),q(e.errorParams,n))}let o=Object.keys(e.errors).find(e=>!i.some(t=>t.key===e));return{generalError:e.stopped?e.message:o?a(o):e.phase===`error`&&!Object.keys(e.errors).length?e.message:``,conflict:He(e,t,i,r),manual:n?.map(n=>({field:n,value:q(e.values,n.key),error:a(n.key),label:V(t,n.label,n.labels)})),automatic:r?.fields.map(n=>({field:n,value:q(e.values,n.key),error:a(n.key),choices:q(r.choices,n.key)?.map(e=>({...e,label:V(t,e.label,e.labels)}))}))}}var We=[`id`,`type`,`value`,`placeholder`,`readonly`,`aria-invalid`,`aria-describedby`,`onInput`],Ge={key:1,class:`flint-section-actions`},Ke={class:`flint-actions`},qe=h({__name:`SectionEditor`,props:{section:{},fields:{},save:{},saveLabel:{},savedMessage:{default:`Section saved.`},useCurrentLabel:{},keepDraftLabel:{},stoppedMessage:{}},emits:[`saved`,`rebased`],setup(t,{emit:s}){let l=t,p=s,{locale:h,t:_}=I(),v=ee(),{state:b,setValue:x,save:E,resolveConflict:D}=Le(y(l,`section`),{get save(){return l.save},stoppedMessage:l.stoppedMessage,onRebased:e=>p(`rebased`,e),onSaved:(e,t)=>{l.savedMessage&&re({type:`success`,message:_(l.savedMessage)}),p(`saved`,e,t)}});Ie(()=>b.value.dirty||b.value.saving);let O=m();c(()=>b.value.validation,e=>{e&&te(O.value)},{flush:`post`});let k=w(()=>Ue(b.value,h.value.language,l.fields));return(s,c)=>(o(),i(`form`,{ref_key:`form`,ref:O,class:`flint-panel flint-form`,onSubmit:c[0]||=S((...e)=>u(E)&&u(E)(...e),[`prevent`])},[(o(!0),i(T,null,a(k.value.automatic,({field:t,value:n,error:r,choices:i})=>(o(),e(ye,{key:t.key,prefix:u(v)+`-`,field:t,choices:i,"model-value":n,error:r,disabled:u(b).stopped,"read-only-file":!1,"onUpdate:modelValue":e=>u(x)(t.key,e)},null,8,[`prefix`,`field`,`choices`,`model-value`,`error`,`disabled`,`onUpdate:modelValue`]))),128)),(o(!0),i(T,null,a(k.value.manual,({field:t,label:n,value:i,error:a})=>(o(),e(L,{key:t.key,id:`${u(v)}-${t.key}`,label:n,error:a,required:t.required},{default:d(()=>[r(`input`,{id:`${u(v)}-${t.key}`,type:t.type??`text`,value:String(i??``),placeholder:t.placeholder,readonly:u(b).stopped,"aria-invalid":!!a||void 0,"aria-describedby":a?`${u(v)}-${t.key}-error`:void 0,onInput:e=>u(x)(t.key,e.target.value)},null,40,We)]),_:2},1032,[`id`,`label`,`error`,`required`]))),128)),k.value.generalError?(o(),e(F,{key:0,tone:`error`},{default:d(()=>[n(f(u(_)(k.value.generalError)),1)]),_:1})):C(``,!0),k.value.conflict?(o(),i(`div`,Ge,[g(Pe,{rows:k.value.conflict,"use-current-label":t.useCurrentLabel,"keep-draft-label":t.keepDraftLabel,onResolve:u(D)},null,8,[`rows`,`use-current-label`,`keep-draft-label`,`onResolve`])])):C(``,!0),r(`footer`,Ke,[g(P,{type:`submit`,disabled:!u(b).canSave,loading:u(b).saving},{default:d(()=>[n(f(t.saveLabel??u(_)(`Save`)),1)]),_:1},8,[`disabled`,`loading`])])],544))}}),Y=new WeakMap;function X({action:e,recordId:t,selectedIds:n},r){if(!e||t!==void 0==(n!==void 0))return;let i=n??[t];if(!i.length||i.length>100||new Set(i).size!==i.length||n&&!e.bulkUrl)return;let{action:a,bulkUrl:o}=e,s=new Map(e.rows.map(e=>[e.id,e])),c=Y.get(e);if(i.some(e=>s.get(e)?.stale||c?.has(e)))return{stale:!0};let l=i.map(e=>{let t=s.get(e);return t?.url?{id:e,values:{},revision:t.revision,recordActions:[{...t,key:a.key,url:t.url}]}:{id:e,values:{}}}),[u]=we([{...a,bulkUrl:o}],n?l:l[0],r);if(u)return{control:u}}function Z(e,t,n){return k(e,t.records.map(e=>e.id),n)}function Q(e,t,n=N()){let r=X(e,t),i=r?.control;return i&&e.action&&Z(e.action.collectionUrl,i,n)&&(i.disabled=ae(t,`Refresh the list before continuing.`)),r}function Je(){let e=new Set,t={busy:!1},n,r,i,a={...t,pending:N()};function o(){a={...t,pending:N()};for(let t of e)t()}function s(){i?.(),i=void 0}function c(e){t=e,!e.busy&&!e.retry&&s(),o()}function l(){!t.busy&&!t.retry&&c({busy:!1})}async function u(n,i){if(t.busy||t.draft||t.retry||!n.action)return;let a=Q(n,B.getState().language)?.control;if(!a?.records.length||a.disabled)return;r={key:a.action.key,collectionUrl:n.action.collectionUrl,href:window.location.href};let o=Ae(a,i),s=Oe(a,B.getState().language,i);if(!s)return c({busy:!1,draft:o});c({busy:!0});let l=await s;c({busy:!1}),l&&e.size&&await m(n,o)}function d(e,n){t.draft&&!t.busy&&c({busy:!1,draft:Ee(t.draft,e,n)})}async function f(e,t,n){let a=window.location.href;try{let o=await e.onRefresh(t.reason);if(n.aborted)return;let s=t.review;if(a!==window.location.href||i&&a!==r?.href)return c({busy:!1});if(o&&i&&(o.collectionUrl!==r?.collectionUrl||o.action.key!==r.key))throw Error(`Unexpected action descriptor`);if(s&&o){let e=s.control.records.map(e=>e.id),t=X({action:o,...s.control.row?{recordId:e[0]}:{selectedIds:e}},B.getState().language);if(t?.stale)throw Error(`The refreshed records changed again`);let n=ke(s,t?.control);if(n){c({busy:!1,draft:n});return}}c({busy:!1,message:s?`No records are available. Refresh your selection.`:void 0})}catch{n.aborted||c({busy:!1,retry:t,message:t.reason===`success`?`Selected records updated. Could not refresh the list.`:`Could not refresh the list.`})}}async function p(e){if(t.busy||t.draft)return;let r=t.retry??{reason:`stale`};n=new AbortController,c({...t,busy:!0}),await f(e,r,n.signal)}async function m(e,a){let o=a??t.draft;if(!o||!o.control.records.length||o.control.disabled||t.busy||!r)return;let u=e.action;if(window.location.href!==r.href||u?.action.key!==r.key||u.collectionUrl!==r.collectionUrl||Z(r.collectionUrl,o.control,N())||o.control.records.some(e=>Y.get(u)?.has(e.id)))return l();n=new AbortController;let{signal:d}=n;s(),c({busy:!0,draft:t.draft}),i=A(r.collectionUrl,o.control.records.map(e=>e.id));let p=await ne(o.control.url,{method:`POST`,body:De(o.control,o),signal:d}).catch(()=>void 0);if(d.aborted)return;if(window.location.href!==r.href){c({busy:!1});return}let m=p?.response.status??0,h=p?.data??{};if(m===422){let e=je(h,B.getState().language,o)||h.message||`Check the submitted fields.`;c(a?{busy:!1,message:e}:{busy:!1,draft:Te(o,h,e)})}else if(m===409)a&&j(h.notification),await f(e,{reason:`conflict`,review:a?void 0:o},d);else if([401,403,404,419].includes(m)){let t=Y.get(u)??new Set;for(let e of o.control.records)t.add(e.id);Y.set(u,t),j(M(h.notification)??O(m,p?.response.headers),h),await f(e,{reason:`denied`},d)}else p?.response.ok&&h.location===r.collectionUrl?(j(h.notification),await f(e,{reason:`success`},d)):c({busy:!1,retry:{reason:`unknown`},message:`The result could not be confirmed. Check the record before retrying.`})}return{begin:u,cancel:l,change:d,submit:e=>m(e),refresh:p,getState:()=>a,subscribe(t){e.add(t);let r=H(o);return a.pending!==N()&&o(),()=>{e.delete(t),r(),e.size||(n?.abort(),s())}}}}var Ye={key:0,class:`flint-action-retry`},Xe={role:`alert`},Ze=[`disabled`],Qe={key:0,role:`alert`},$e=[`disabled`,`title`,`aria-label`,`aria-description`],et={key:0},tt=h({__name:`RecordActionButton`,props:{action:{},recordId:{},selectedIds:{},onRefresh:{type:Function},focusFallback:{type:Function}},setup(t){let a=t,{locale:s,t:c}=I(),d=Je(),p=l(d.getState());v(d.subscribe(()=>{p.value=d.getState()}));let m=w(()=>Q(a,s.value.language,p.value.pending)),h=w(()=>m.value?.control);return(s,l)=>(o(),i(T,null,[p.value.retry||m.value?.stale?(o(),i(`span`,Ye,[r(`span`,Xe,f(u(c)(p.value.message??`Refresh the list to review the changed selection.`)),1),r(`button`,{type:`button`,class:`flint-button flint-button-secondary`,disabled:p.value.busy,onClick:l[0]||=e=>u(d).refresh(a)},f(u(c)(`Refresh list`)),9,Ze)])):(o(),i(T,{key:1},[p.value.message?(o(),i(`span`,Qe,f(u(c)(p.value.message)),1)):C(``,!0),h.value?(o(),i(`button`,{key:1,type:`button`,class:_([`flint-record-action flint-button`,h.value.action.danger?`flint-button-danger`:`flint-button-secondary`]),disabled:p.value.busy||!!h.value.disabled,title:h.value.disabled,"aria-label":h.value.label,"aria-description":h.value.disabled,"aria-haspopup":`dialog`,onClick:l[1]||=e=>u(d).begin(a,e.currentTarget)},[h.value.icon?(o(),e(E,{key:0,name:h.value.icon},null,8,[`name`])):C(``,!0),r(`span`,null,[n(f(h.value.label),1),h.value.disabled?(o(),i(`small`,et,f(h.value.disabled),1)):C(``,!0)])],10,$e)):C(``,!0)],64)),p.value.draft?(o(),e(de,{key:2,draft:p.value.draft,busy:p.value.busy,"focus-fallback":t.focusFallback,onCancel:u(d).cancel,onChange:u(d).change,onSubmit:l[2]||=e=>u(d).submit(a)},null,8,[`draft`,`busy`,`focus-fallback`,`onCancel`,`onChange`])):C(``,!0)],64))}}),nt=[`aria-busy`],rt=h({__name:`Wizard`,props:{steps:{},step:{},busy:{type:Boolean},saveDraft:{type:Boolean},labels:{},onAction:{type:Function}},setup(e){let n=e;return(r,a)=>(o(),i(`div`,{class:`flint-wizard`,"aria-busy":e.busy},[g(Ne,x(t(n)),null,16),s(r.$slots,`default`),g(Fe,x(t(n)),null,16)],8,nt))}}),it=h({__name:`Alert`,setup(t){let r=m(!1);return(t,i)=>(o(),e(u(F),{tone:r.value?`success`:`info`,role:`status`},{actions:d(()=>[g(u(P),{variant:`secondary`,onClick:i[0]||=e=>r.value=!r.value},{default:d(()=>[n(f(r.value?`Reset`:`Mark as ready`),1)]),_:1})]),default:d(()=>[n(f(r.value?`Your draft is ready.`:`Waiting for review.`)+` `,1)]),_:1},8,[`tone`]))}}),at=h({__name:`Badge`,setup(e){let t=m(!1);return(e,r)=>(o(),i(T,null,[g(u(U),{modelValue:t.value,"onUpdate:modelValue":r[0]||=e=>t.value=e},{default:d(()=>[...r[1]||=[n(`Reviewed`,-1)]]),_:1},8,[`modelValue`]),g(u(D),{tone:t.value?`success`:`warning`},{default:d(()=>[n(f(t.value?`Ready`:`Pending`),1)]),_:1},8,[`tone`])],64))}}),ot=h({__name:`BatchEditor`,setup(t){let n={columns:[{key:`title`,label:`Title`,kind:`text`}],rows:{7:{id:`7`,revision:`1`,values:{title:`Night train`}}},previewUrl:`preview`,applyUrl:`apply`},r=n;async function i(e,t){let{records:[i]}=t?.body,a=r.rows[i.id],o={title:{from:a.values.title,to:i.values.title}};if(e===`apply`){let e=String(Number(a.revision)+1);r={...n,rows:{7:{...a,values:i.values,revision:e}}}}return{response:{status:200,ok:!0},data:e===`preview`?{rows:[{id:a.id,revision:a.revision,changes:o}],confirmation:`reviewed`}:{updated:1,revisions:{7:r.rows[7].revision}}}}return(t,a)=>(o(),e(u(fe),{edit:n,rows:[{id:`7`,label:`Post 7`}],request:i,"on-refresh":async()=>u(r)},null,8,[`on-refresh`]))}}),st=h({__name:`Checkbox`,setup(t){let r=m(!0);return(t,i)=>(o(),e(u(U),{modelValue:r.value,"onUpdate:modelValue":i[0]||=e=>r.value=e},{default:d(()=>[...i[1]||=[n(`Email me weekly`,-1)]]),_:1},8,[`modelValue`]))}}),ct=h({__name:`ChoicePicker`,setup(t){let n=[{label:`Anne`,value:`7`},{label:`Mark`,value:`9`}];async function r(e){return n.filter(t=>t.label.toLowerCase().includes(e.toLowerCase()))}let i=m(null);return(t,n)=>(o(),e(u(ve),{id:`author`,modelValue:i.value,"onUpdate:modelValue":n[0]||=e=>i.value=e,label:`Author`,source:r},null,8,[`modelValue`]))}}),lt=h({__name:`DataGrid`,setup(t){let n=[{key:`title`,label:`Title`,sortable:!0}],r=[`Weekend`,`Night train`].map((e,t)=>({id:String(t),values:{title:e}})),i=m();function a(e){i.value=e}return(t,s)=>(o(),e(u(be),{columns:n,rows:i.value?.direction===`ascending`?[...u(r)].reverse():u(r),"empty-label":`No posts`,label:`Posts`,sort:i.value,"on-sort":a},null,8,[`rows`,`sort`]))}}),ut=h({__name:`Drawer`,setup(e){let t=m(!1);return(e,r)=>(o(),i(T,null,[g(u(P),{onClick:r[0]||=e=>t.value=!0},{default:d(()=>[...r[2]||=[n(`Read draft`,-1)]]),_:1}),g(u(z),{title:`Night train`,open:t.value,onClose:r[1]||=e=>t.value=!1},{default:d(()=>[...r[3]||=[n(` The last train left the station at midnight. `,-1)]]),_:1},8,[`open`])],64))}}),dt=h({__name:`FileUpload`,setup(t){let n={mode:`multipart`,mediaTypes:[`text/plain`],maxBytes:1024},r=m();return(t,i)=>(o(),e(u(Re),{id:`attachment`,label:`Text file`,config:n,selected:r.value?.name,onSelect:i[0]||=e=>r.value=e},null,8,[`selected`]))}}),ft=h({__name:`Form`,setup(t){let n=[{key:`title`,label:`Post title`,kind:`text`}],i=m(``),a=m(``),s=m(``);function c(){a.value=i.value.trim()?``:`Enter a title.`,s.value=i.value.trim()}return(t,l)=>(o(),e(u(Se),{fields:n,values:{title:i.value},errors:{title:a.value},onChange:l[0]||=(e,t)=>i.value=String(t),onSubmit:c},{default:d(()=>[l[1]||=r(`button`,{type:`submit`},`Save draft`,-1),r(`output`,null,f(s.value),1)]),_:1},8,[`values`,`errors`]))}}),pt=h({__name:`FormField`,setup(t){let n=m(`A short story`),r=w(()=>n.value.trim()?``:`Enter a title.`);return(t,i)=>(o(),e(u(L),{label:`Post title`,error:r.value,required:``},{default:d(({fieldId:e,errorId:t})=>[g(u(K),{id:e,modelValue:n.value,"onUpdate:modelValue":i[0]||=e=>n.value=e,required:``,"aria-invalid":!!r.value,"aria-describedby":t},null,8,[`id`,`modelValue`,`aria-invalid`,`aria-describedby`])]),_:1},8,[`error`]))}}),mt=h({__name:`GalleryEditor`,setup(t){let n={field:`attachments`,revision:`1`,canSave:!0,saveUrl:`reorder`,items:[`Introduction`,`Chapter one`].map((e,t)=>({id:String(t+1),label:e,kind:`file`,revision:`1`,position:t+1,previewUrl:``}))},r={async saveGallery(e,t){let{items:r,revision:i}=t,a=r.map(({id:e},t)=>({...n.items.find(t=>t.id===e),position:t+1}));return{status:200,data:{gallery:{...n,items:a,revision:String(Number(i)+1)}}}}};return(t,i)=>(o(),e(u(pe),{id:`files`,label:`Chapters`,gallery:n,options:r}))}}),ht=h({__name:`GridLayoutEditor`,setup(t){let n=[{key:`title`,label:`Title`},{key:`author`,label:`Author`}],r=m({});function i(e){r.value=e}return(t,a)=>(o(),e(u(xe),{columns:n,layout:r.value,"on-layout-change":i},null,8,[`layout`]))}}),gt=h({__name:`HtmlEditor`,setup(t){let n=m(`<p>Night train</p>`);return(t,r)=>(o(),e(u(_e),{id:`sample-html`,label:`Introduction`,value:n.value,onChange:r[0]||=e=>n.value=e},null,8,[`value`]))}}),_t=h({__name:`Icon`,setup(e){let t=m(!1);return(e,r)=>(o(),i(`button`,{type:`button`,class:`flint-button`,onClick:r[0]||=e=>t.value=!t.value},[g(u(E),{name:t.value?`moon`:`sun`},null,8,[`name`]),n(` `+f(t.value?`Night`:`Day`),1)]))}}),vt=h({__name:`IconButton`,setup(t){let n=m(!1);return(t,r)=>(o(),e(u(G),{icon:n.value?`check`:`star`,label:n.value?`Saved`:`Save for later`,"aria-pressed":n.value,onClick:r[0]||=e=>n.value=!n.value},null,8,[`icon`,`label`,`aria-pressed`]))}}),yt=h({__name:`Input`,setup(e){let t=m(`Night train`);return(e,a)=>(o(),i(T,null,[r(`label`,null,[a[1]||=n(` Title `,-1),g(u(K),{modelValue:t.value,"onUpdate:modelValue":a[0]||=e=>t.value=e},null,8,[`modelValue`])]),r(`output`,null,f(t.value.length)+` characters`,1)],64))}}),bt=h({__name:`Modal`,setup(e){let t=m(!1);return(e,r)=>(o(),i(T,null,[g(u(P),{onClick:r[0]||=e=>t.value=!0},{default:d(()=>[...r[2]||=[n(`Read draft`,-1)]]),_:1}),g(u(se),{title:`Night train`,open:t.value,onClose:r[1]||=e=>t.value=!1},{default:d(()=>[...r[3]||=[n(` The last train left the station at midnight. `,-1)]]),_:1},8,[`open`])],64))}}),xt=h({__name:`PageHeader`,setup(t){let r=m(2);return(t,i)=>(o(),e(u(R),{title:`Articles`,hint:r.value+` drafts`},{default:d(()=>[g(u(P),{icon:`plus`,onClick:i[0]||=e=>r.value++},{default:d(()=>[...i[1]||=[n(`Add draft`,-1)]]),_:1})]),_:1},8,[`hint`]))}}),St=h({__name:`Panel`,setup(t){return(t,i)=>(o(),e(u(ce),{title:`Delivery`},{default:d(()=>[...i[0]||=[r(`details`,null,[r(`summary`,null,`Delivery instructions`),n(` Leave the order at reception. `)],-1)]]),_:1}))}}),Ct=h({__name:`ProfileForm`,setup(t){let i=m({name:`Anne`}),a=m(``);return(t,s)=>(o(),e(u(Ce),{fields:[{key:`name`,label:`Display name`}],values:i.value,onChange:s[0]||=(e,t)=>i.value[e]=t,onSubmit:s[1]||=e=>a.value=String(i.value.name)},{default:d(()=>[g(u(P),{type:`submit`},{default:d(()=>[...s[2]||=[n(`Save name`,-1)]]),_:1}),r(`output`,null,f(a.value),1)]),_:1},8,[`values`]))}}),wt={key:0,role:`status`},Tt=h({__name:`RecordActionButton`,setup(e){let t={collectionUrl:`/posts`,action:{key:`publish`,label:`Publish`},rows:[{id:`7`,revision:`1`,stale:!0}]},n=m(t);async function r(){return n.value={...t,rows:[]},n.value}return(e,t)=>(o(),i(T,null,[g(u(tt),{action:n.value,"record-id":`7`,"on-refresh":r},null,8,[`action`]),n.value.rows.length?C(``,!0):(o(),i(`p`,wt,`Already published`))],64))}}),Et=h({__name:`RichTextEditor`,setup(t){let n=m(``);return(t,r)=>(o(),e(u(L),{id:`sample-body`,label:`Article`},{default:d(()=>[g(u(ze),{id:`sample-body`,modelValue:n.value,"onUpdate:modelValue":r[0]||=e=>n.value=e},null,8,[`modelValue`])]),_:1}))}}),$=h({__name:`SectionEditor`,setup(t){let n={key:`delivery`,saveUrl:``,snapshot:`1`,values:{note:`Reception`}},r=[{key:`note`,label:`Delivery note`}];async function i({values:e,version:t}){let n=String(e.note).trim();return n?{status:200,data:{values:{note:n},version:String(Number(t)+1)}}:{status:422,data:{errors:{note:`Enter a note.`}}}}return(t,a)=>(o(),e(u(qe),{section:n,fields:r,save:i}))}}),Dt=h({__name:`Select`,setup(e){let t=m(`draft`);return(e,a)=>(o(),i(`label`,null,[a[2]||=n(` Visibility `,-1),g(u(W),{modelValue:t.value,"onUpdate:modelValue":a[0]||=e=>t.value=e},{default:d(()=>[...a[1]||=[r(`option`,{value:`draft`},`Draft`,-1),r(`option`,{value:`published`},`Published`,-1)]]),_:1},8,[`modelValue`])]))}}),Ot=h({__name:`Tabs`,setup(t){let r=[{key:`draft`,label:`Drafts`},{key:`live`,label:`Published`}];return(t,i)=>(o(),e(u(oe),{items:r,label:`Articles`},{default:d(({item:e})=>[n(f(e.key===`draft`?`Night train`:`A weekend by the coast`),1)]),_:1}))}}),kt=h({__name:`Tooltip`,setup(e){let t=m(0);return(e,n)=>(o(),i(T,null,[g(u(le),{text:`Reload the list`},{default:d(({id:e})=>[g(u(G),{icon:`refresh`,label:`Refresh`,"aria-describedby":e,onClick:n[0]||=e=>t.value++},null,8,[`aria-describedby`])]),_:1}),r(`output`,null,`Refreshes · `+f(t.value),1)],64))}}),At=h({__name:`TreePicker`,setup(t){let n=async({parent:e})=>({nodes:e===`1`?[{id:`2`,parentId:`1`,label:`Travel`,hasChildren:!1,selectable:!0}]:[{id:`1`,label:`Articles`,hasChildren:!0,selectable:!1}]}),r=m(null);return(t,i)=>(o(),e(u(ge),{id:`section`,modelValue:r.value,"onUpdate:modelValue":i[0]||=e=>r.value=e,label:`Section`,source:n},null,8,[`modelValue`]))}}),jt={key:0},Mt={key:1},Nt={key:2},Pt=h({__name:`Wizard`,setup(t){let a=[{key:`venue`,title:`Venue`},{key:`review`,title:`Review`}],s=m(`venue`),c=m(`Harbour Hall`),l=m(``);function h(e){e===`finish`&&(l.value=c.value),s.value=e===`next`?`review`:`venue`}return(t,m)=>(o(),e(u(rt),{steps:a,step:s.value,"on-action":h},{default:d(()=>[s.value===`venue`?(o(),i(`label`,jt,[m[1]||=n(`Venue name `,-1),b(r(`input`,{"onUpdate:modelValue":m[0]||=e=>c.value=e},null,512),[[p,c.value]])])):(o(),i(`p`,Mt,f(c.value),1)),l.value?(o(),i(`output`,Nt,`Confirmed `+f(l.value),1)):C(``,!0)]),_:1},8,[`step`]))}}),Ft=Object.assign({"./examples/Alert.tsx":`import { useState } from 'react'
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
`}),It=Object.assign({"../shared/examples/Alert.vue":it,"../shared/examples/Badge.vue":at,"../shared/examples/BatchEditor.vue":ot,"../shared/examples/Checkbox.vue":st,"../shared/examples/ChoicePicker.vue":ct,"../shared/examples/DataGrid.vue":lt,"../shared/examples/Drawer.vue":ut,"../shared/examples/FileUpload.vue":dt,"../shared/examples/Form.vue":ft,"../shared/examples/FormField.vue":pt,"../shared/examples/GalleryEditor.vue":mt,"../shared/examples/GridLayoutEditor.vue":ht,"../shared/examples/HtmlEditor.vue":gt,"../shared/examples/Icon.vue":_t,"../shared/examples/IconButton.vue":vt,"../shared/examples/Input.vue":yt,"../shared/examples/Modal.vue":bt,"../shared/examples/PageHeader.vue":xt,"../shared/examples/Panel.vue":St,"../shared/examples/ProfileForm.vue":Ct,"../shared/examples/RecordActionButton.vue":Tt,"../shared/examples/RichTextEditor.vue":Et,"../shared/examples/SectionEditor.vue":$,"../shared/examples/Select.vue":Dt,"../shared/examples/Shell.vue":ue,"../shared/examples/Tabs.vue":Ot,"../shared/examples/Tooltip.vue":kt,"../shared/examples/TreePicker.vue":At,"../shared/examples/Wizard.vue":Pt});export{It as previews,Ft as sources};