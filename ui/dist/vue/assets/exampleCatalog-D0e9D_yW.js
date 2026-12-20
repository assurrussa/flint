import{$ as e,A as t,B as n,C as r,H as i,K as a,O as o,S as s,T as c,X as l,ct as u,dt as d,it as f,k as p,nt as m,ot as h,rt as g,st as _,v as ee,w as v,x as y,y as b}from"./vendor-B5mSRFDy.js";import{B as x,L as te,M as S,N as C,P as w,R as T,V as E,_t as D,a as O,at as k,c as A,d as j,f as M,gt as ne,j as N,l as P,lt as F,nt as I,o as re,ot as ie,s as ae,u as oe,ut as se,vt as ce,z as L}from"./flint-core-BXVOoCDL.js";import{a as R,c as z,o as B,s as V,t as H}from"./GalleryPage-BsIyP-1X.js";import{r as U,t as W}from"./BatchEditor-DPIH3gFx.js";import{a as G,i as le,n as ue,o as de,r as fe,s as pe,t as me}from"./EditorField-CRGKPgEX.js";import{n as he,t as ge}from"./datagrid-CGcKABJR.js";import{t as _e}from"./Form-Caa7MRR8.js";import{t as K}from"./Input-BJzGliYQ.js";import{t as ve}from"./ProfileForm-B_wL5LNO.js";import{J as ye,K as be,U as xe,V as Se,W as Ce,Y as we,q as Te,z as Ee}from"./list-DgHNnFNi.js";import{r as q}from"./formRules-DqaaRHR5.js";import{t as De}from"./sectionEditor-CtgipsxL.js";import{t as Oe}from"./SectionConflict-DKf2ksxS.js";import{n as ke,r as Ae}from"./composables-D9kUUVb5.js";var je=t({__name:`FileUpload`,props:{id:{},label:{},config:{},previewAside:{type:Boolean,default:!1},required:{type:Boolean},errorId:{},disabled:{type:Boolean,default:!1},readOnly:{type:Boolean,default:!1},current:{},selected:{},upload:{},pending:{},savedProcessing:{},removal:{},canProcess:{type:Boolean},processingRequired:{type:Boolean},retryProcessing:{}},emits:[`select`,`retry`,`adopt`,`toggle-removal`],setup(e,{emit:t}){let i=t;return(t,a)=>(n(),r(le,{id:e.id,label:e.label,config:e.config,"preview-aside":e.previewAside,required:e.required,"error-id":e.errorId,disabled:e.disabled,"read-only":e.readOnly,current:e.current,selected:e.selected,upload:e.upload,pending:e.pending,"saved-processing":e.savedProcessing,removal:e.removal,"can-process":e.canProcess,"processing-required":e.processingRequired,"retry-processing":e.retryProcessing,onSelect:a[0]||=(e,t)=>i(`select`,e,t),onRetry:a[1]||=e=>i(`retry`),onAdopt:a[2]||=e=>i(`adopt`),onToggleRemoval:a[3]||=e=>i(`toggle-removal`)},null,8,[`id`,`label`,`config`,`preview-aside`,`required`,`error-id`,`disabled`,`read-only`,`current`,`selected`,`upload`,`pending`,`saved-processing`,`removal`,`can-process`,`processing-required`,`retry-processing`]))}}),Me=t({__name:`RichTextEditor`,props:{id:{},modelValue:{},value:{},disabled:{type:Boolean,default:!1},required:{type:Boolean,default:!1},errorId:{},images:{},videoChoicesUrl:{},mediaUpload:{},preset:{}},emits:[`update:modelValue`,`change`],setup(e,{emit:t}){let i=e,a=t,o=y(()=>i.modelValue??i.value);function s(e){a(`update:modelValue`,e),a(`change`,e)}return(t,i)=>(n(),r(ue,{id:e.id,value:o.value,disabled:e.disabled,required:e.required,"error-id":e.errorId,images:e.images,"video-choices-url":e.videoChoicesUrl,"media-upload":e.mediaUpload,preset:e.preset,onChange:s},null,8,[`id`,`value`,`disabled`,`required`,`error-id`,`images`,`video-choices-url`,`media-upload`,`preset`]))}});function Ne(e){return`fields`in e&&Array.isArray(e.fields)}function Pe(e){return`type`in e&&e.type&&![`text`,`email`,`number`,`search`,`tel`,`url`,`date`,`datetime-local`,`month`,`week`,`time`].includes(e.type.toLowerCase())?!1:!(`kind`in e)||e.read&&[`text`,`integer`,`boolean`,`select`].includes(e.kind)}function J(e){return e===null||typeof e==`string`||typeof e==`number`||typeof e==`boolean`}function Fe(e,t,n,r){if(!e.conflict)return;let i=[];for(let a of n){if(!Pe(a))continue;let n=a.key,o=q(e.conflict.values,n),s=q(e.values,n);if(!J(o)||!J(s)||o===s)continue;let c=e=>{let i=q(r?.choices,n)?.find(t=>t.value===e);return i?k(t,i.label,i.labels):De(e,t,`currency`in a?a.currency:void 0)};i.push({key:n,label:k(t,a.label,a.labels),current:c(o),mine:c(s)})}return i}function Ie(e,t,n){let r=!n&&Ne(e.section)?e.section:void 0,i=n??r?.fields;if(!i)throw Error(`SectionEditor needs a SectionForm from flint.EditSections or explicit fields.`);function a(n){let r=q(e.errors,n);return r&&ie(t,r,q(e.errorCodes,n),q(e.errorParams,n))}let o=Object.keys(e.errors).find(e=>!i.some(t=>t.key===e));return{generalError:e.stopped?e.message:o?a(o):e.phase===`error`&&!Object.keys(e.errors).length?e.message:``,conflict:Fe(e,t,i,r),manual:n?.map(n=>({field:n,value:q(e.values,n.key),error:a(n.key),label:k(t,n.label,n.labels)})),automatic:r?.fields.map(n=>({field:n,value:q(e.values,n.key),error:a(n.key),choices:q(r.choices,n.key)?.map(e=>({...e,label:k(t,e.label,e.labels)}))}))}}var Le=[`id`,`type`,`value`,`placeholder`,`readonly`,`aria-invalid`,`aria-describedby`,`onInput`],Re={key:1,class:`flint-section-actions`},ze={class:`flint-actions`},Be=t({__name:`SectionEditor`,props:{section:{},fields:{},save:{},saveLabel:{},savedMessage:{default:`Section saved.`},useCurrentLabel:{},keepDraftLabel:{},stoppedMessage:{}},emits:[`saved`,`rebased`],setup(t,{emit:u}){let f=t,m=u,{locale:x,t:C}=S(),w=a(),{state:T,setValue:E,save:D,resolveConflict:O}=Ae(h(f,`section`),{get save(){return f.save},stoppedMessage:f.stoppedMessage,onRebased:e=>m(`rebased`,e),onSaved:(e,t)=>{f.savedMessage&&ne({type:`success`,message:C(f.savedMessage)}),m(`saved`,e,t)}});ke(()=>T.value.dirty||T.value.saving);let k=g();l(()=>T.value.validation,e=>{e&&te(k.value)},{flush:`post`});let A=y(()=>Ie(T.value,x.value.language,f.fields));return(a,l)=>(n(),c(`form`,{ref_key:`form`,ref:k,class:`flint-panel flint-form`,onSubmit:l[0]||=ee((...e)=>_(D)&&_(D)(...e),[`prevent`])},[(n(!0),c(b,null,i(A.value.automatic,({field:e,value:t,error:i,choices:a})=>(n(),r(me,{key:e.key,prefix:_(w)+`-`,field:e,choices:a,"model-value":t,error:i,disabled:_(T).stopped,"read-only-file":!1,"onUpdate:modelValue":t=>_(E)(e.key,t)},null,8,[`prefix`,`field`,`choices`,`model-value`,`error`,`disabled`,`onUpdate:modelValue`]))),128)),(n(!0),c(b,null,i(A.value.manual,({field:t,label:i,value:a,error:o})=>(n(),r(P,{key:t.key,id:`${_(w)}-${t.key}`,label:i,error:o,required:t.required},{default:e(()=>[s(`input`,{id:`${_(w)}-${t.key}`,type:t.type??`text`,value:String(a??``),placeholder:t.placeholder,readonly:_(T).stopped,"aria-invalid":!!o||void 0,"aria-describedby":o?`${_(w)}-${t.key}-error`:void 0,onInput:e=>_(E)(t.key,e.target.value)},null,40,Le)]),_:2},1032,[`id`,`label`,`error`,`required`]))),128)),A.value.generalError?(n(),r(M,{key:0,tone:`error`},{default:e(()=>[o(d(_(C)(A.value.generalError)),1)]),_:1})):v(``,!0),A.value.conflict?(n(),c(`div`,Re,[p(Oe,{rows:A.value.conflict,"use-current-label":t.useCurrentLabel,"keep-draft-label":t.keepDraftLabel,onResolve:_(O)},null,8,[`rows`,`use-current-label`,`keep-draft-label`,`onResolve`])])):v(``,!0),s(`footer`,ze,[p(j,{type:`submit`,disabled:!_(T).canSave,loading:_(T).saving},{default:e(()=>[o(d(t.saveLabel??_(C)(`Save`)),1)]),_:1},8,[`disabled`,`loading`])])],544))}}),Y=new WeakMap;function X({action:e,recordId:t,selectedIds:n},r){if(!e||t!==void 0==(n!==void 0))return;let i=n??[t];if(!i.length||i.length>100||new Set(i).size!==i.length||n&&!e.bulkUrl)return;let{action:a,bulkUrl:o}=e,s=new Map(e.rows.map(e=>[e.id,e])),c=Y.get(e);if(i.some(e=>s.get(e)?.stale||c?.has(e)))return{stale:!0};let l=i.map(e=>{let t=s.get(e);return t?.url?{id:e,values:{},revision:t.revision,recordActions:[{...t,key:a.key,url:t.url}]}:{id:e,values:{}}}),[u]=ye([{...a,bulkUrl:o}],n?l:l[0],r);if(u)return{control:u}}function Z(e,t,n){return T(e,t.records.map(e=>e.id),n)}function Q(e,t,n=L()){let r=X(e,t),i=r?.control;return i&&e.action&&Z(e.action.collectionUrl,i,n)&&(i.disabled=F(t,`Refresh the list before continuing.`)),r}function Ve(){let e=new Set,t={busy:!1},n,r,i,a={...t,pending:L()};function o(){a={...t,pending:L()};for(let t of e)t()}function s(){i?.(),i=void 0}function c(e){t=e,!e.busy&&!e.retry&&s(),o()}function l(){!t.busy&&!t.retry&&c({busy:!1})}async function u(n,i){if(t.busy||t.draft||t.retry||!n.action)return;let a=Q(n,I.getState().language)?.control;if(!a?.records.length||a.disabled)return;r={key:a.action.key,collectionUrl:n.action.collectionUrl,href:window.location.href};let o=Te(a,i),s=Ce(a,I.getState().language,i);if(!s)return c({busy:!1,draft:o});c({busy:!0});let l=await s;c({busy:!1}),l&&e.size&&await m(n,o)}function d(e,n){t.draft&&!t.busy&&c({busy:!1,draft:xe(t.draft,e,n)})}async function f(e,t,n){let a=window.location.href;try{let o=await e.onRefresh(t.reason);if(n.aborted)return;let s=t.review;if(a!==window.location.href||i&&a!==r?.href)return c({busy:!1});if(o&&i&&(o.collectionUrl!==r?.collectionUrl||o.action.key!==r.key))throw Error(`Unexpected action descriptor`);if(s&&o){let e=s.control.records.map(e=>e.id),t=X({action:o,...s.control.row?{recordId:e[0]}:{selectedIds:e}},I.getState().language);if(t?.stale)throw Error(`The refreshed records changed again`);let n=we(s,t?.control);if(n){c({busy:!1,draft:n});return}}c({busy:!1,message:s?`No records are available. Refresh your selection.`:void 0})}catch{n.aborted||c({busy:!1,retry:t,message:t.reason===`success`?`Selected records updated. Could not refresh the list.`:`Could not refresh the list.`})}}async function p(e){if(t.busy||t.draft)return;let r=t.retry??{reason:`stale`};n=new AbortController,c({...t,busy:!0}),await f(e,r,n.signal)}async function m(e,a){let o=a??t.draft;if(!o||!o.control.records.length||o.control.disabled||t.busy||!r)return;let u=e.action;if(window.location.href!==r.href||u?.action.key!==r.key||u.collectionUrl!==r.collectionUrl||Z(r.collectionUrl,o.control,L())||o.control.records.some(e=>Y.get(u)?.has(e.id)))return l();n=new AbortController;let{signal:d}=n;s(),c({busy:!0,draft:t.draft}),i=w(r.collectionUrl,o.control.records.map(e=>e.id));let p=await C(o.control.url,{method:`POST`,body:Se(o.control,o),signal:d}).catch(()=>void 0);if(d.aborted)return;if(window.location.href!==r.href){c({busy:!1});return}let m=p?.response.status??0,h=p?.data??{};if(m===422){let e=Ee(h,I.getState().language,o)||h.message||`Check the submitted fields.`;c(a?{busy:!1,message:e}:{busy:!1,draft:be(o,h,e)})}else if(m===409)a&&D(h.notification),await f(e,{reason:`conflict`,review:a?void 0:o},d);else if([401,403,404,419].includes(m)){let t=Y.get(u)??new Set;for(let e of o.control.records)t.add(e.id);Y.set(u,t),D(ce(h.notification)??se(m,p?.response.headers),h),await f(e,{reason:`denied`},d)}else p?.response.ok&&h.location===r.collectionUrl?(D(h.notification),await f(e,{reason:`success`},d)):c({busy:!1,retry:{reason:`unknown`},message:`The result could not be confirmed. Check the record before retrying.`})}return{begin:u,cancel:l,change:d,submit:e=>m(e),refresh:p,getState:()=>a,subscribe(t){e.add(t);let r=x(o);return a.pending!==L()&&o(),()=>{e.delete(t),r(),e.size||(n?.abort(),s())}}}}var He={key:0,class:`flint-action-retry`},Ue={role:`alert`},We=[`disabled`],Ge={key:0,role:`alert`},Ke=[`disabled`,`title`,`aria-label`,`aria-description`],qe={key:0},Je=t({__name:`RecordActionButton`,props:{action:{},recordId:{},selectedIds:{},onRefresh:{type:Function},focusFallback:{type:Function}},setup(e){let t=e,{locale:i,t:a}=S(),l=Ve(),p=f(l.getState());m(l.subscribe(()=>{p.value=l.getState()}));let h=y(()=>Q(t,i.value.language,p.value.pending)),g=y(()=>h.value?.control);return(i,f)=>(n(),c(b,null,[p.value.retry||h.value?.stale?(n(),c(`span`,He,[s(`span`,Ue,d(_(a)(p.value.message??`Refresh the list to review the changed selection.`)),1),s(`button`,{type:`button`,class:`flint-button flint-button-secondary`,disabled:p.value.busy,onClick:f[0]||=e=>_(l).refresh(t)},d(_(a)(`Refresh list`)),9,We)])):(n(),c(b,{key:1},[p.value.message?(n(),c(`span`,Ge,d(_(a)(p.value.message)),1)):v(``,!0),g.value?(n(),c(`button`,{key:1,type:`button`,class:u([`flint-record-action flint-button`,g.value.action.danger?`flint-button-danger`:`flint-button-secondary`]),disabled:p.value.busy||!!g.value.disabled,title:g.value.disabled,"aria-label":g.value.label,"aria-description":g.value.disabled,"aria-haspopup":`dialog`,onClick:f[1]||=e=>_(l).begin(t,e.currentTarget)},[g.value.icon?(n(),r(N,{key:0,name:g.value.icon},null,8,[`name`])):v(``,!0),s(`span`,null,[o(d(g.value.label),1),g.value.disabled?(n(),c(`small`,qe,d(g.value.disabled),1)):v(``,!0)])],10,Ke)):v(``,!0)],64)),p.value.draft?(n(),r(U,{key:2,draft:p.value.draft,busy:p.value.busy,"focus-fallback":e.focusFallback,onCancel:_(l).cancel,onChange:_(l).change,onSubmit:f[2]||=e=>_(l).submit(t)},null,8,[`draft`,`busy`,`focus-fallback`,`onCancel`,`onChange`])):v(``,!0)],64))}}),Ye=t({__name:`Alert`,setup(t){let i=g(!1);return(t,a)=>(n(),r(_(M),{tone:i.value?`success`:`info`,role:`status`},{actions:e(()=>[p(_(j),{variant:`secondary`,onClick:a[0]||=e=>i.value=!i.value},{default:e(()=>[o(d(i.value?`Reset`:`Mark as ready`),1)]),_:1})]),default:e(()=>[o(d(i.value?`Your draft is ready.`:`Waiting for review.`)+` `,1)]),_:1},8,[`tone`]))}}),Xe=t({__name:`Badge`,setup(t){let r=g(!1);return(t,i)=>(n(),c(b,null,[p(_(R),{modelValue:r.value,"onUpdate:modelValue":i[0]||=e=>r.value=e},{default:e(()=>[...i[1]||=[o(`Reviewed`,-1)]]),_:1},8,[`modelValue`]),p(_(E),{tone:r.value?`success`:`warning`},{default:e(()=>[o(d(r.value?`Ready`:`Pending`),1)]),_:1},8,[`tone`])],64))}}),Ze=t({__name:`BatchEditor`,setup(e){let t={columns:[{key:`title`,label:`Title`,kind:`text`}],rows:{7:{id:`7`,revision:`1`,values:{title:`Night train`}}},previewUrl:`preview`,applyUrl:`apply`},i=t;async function a(e,n){let{records:[r]}=n?.body,a=i.rows[r.id],o={title:{from:a.values.title,to:r.values.title}};if(e===`apply`){let e=String(Number(a.revision)+1);i={...t,rows:{7:{...a,values:r.values,revision:e}}}}return{response:{status:200,ok:!0},data:e===`preview`?{rows:[{id:a.id,revision:a.revision,changes:o}],confirmation:`reviewed`}:{updated:1,revisions:{7:i.rows[7].revision}}}}return(e,o)=>(n(),r(_(W),{edit:t,rows:[{id:`7`,label:`Post 7`}],request:a,"on-refresh":async()=>_(i)},null,8,[`on-refresh`]))}}),Qe=t({__name:`Checkbox`,setup(t){let i=g(!0);return(t,a)=>(n(),r(_(R),{modelValue:i.value,"onUpdate:modelValue":a[0]||=e=>i.value=e},{default:e(()=>[...a[1]||=[o(`Email me weekly`,-1)]]),_:1},8,[`modelValue`]))}}),$e=t({__name:`ChoicePicker`,setup(e){let t=[{label:`Anne`,value:`7`},{label:`Mark`,value:`9`}];async function i(e){return t.filter(t=>t.label.toLowerCase().includes(e.toLowerCase()))}let a=g(null);return(e,t)=>(n(),r(_(pe),{id:`author`,modelValue:a.value,"onUpdate:modelValue":t[0]||=e=>a.value=e,label:`Author`,source:i},null,8,[`modelValue`]))}}),et=t({__name:`DataGrid`,setup(e){let t=[{key:`title`,label:`Title`,sortable:!0}],i=[`Weekend`,`Night train`].map((e,t)=>({id:String(t),values:{title:e}})),a=g();function o(e){a.value=e}return(e,s)=>(n(),r(_(he),{columns:t,rows:a.value?.direction===`ascending`?[..._(i)].reverse():_(i),"empty-label":`No posts`,label:`Posts`,sort:a.value,"on-sort":o},null,8,[`rows`,`sort`]))}}),tt=t({__name:`Drawer`,setup(t){let r=g(!1);return(t,i)=>(n(),c(b,null,[p(_(j),{onClick:i[0]||=e=>r.value=!0},{default:e(()=>[...i[2]||=[o(`Read draft`,-1)]]),_:1}),p(_(oe),{title:`Night train`,open:r.value,onClose:i[1]||=e=>r.value=!1},{default:e(()=>[...i[3]||=[o(` The last train left the station at midnight. `,-1)]]),_:1},8,[`open`])],64))}}),nt=t({__name:`FileUpload`,setup(e){let t={mode:`multipart`,mediaTypes:[`text/plain`],maxBytes:1024},i=g();return(e,a)=>(n(),r(_(je),{id:`attachment`,label:`Text file`,config:t,selected:i.value?.name,onSelect:a[0]||=e=>i.value=e},null,8,[`selected`]))}}),rt=t({__name:`Form`,setup(t){let i=[{key:`title`,label:`Post title`,kind:`text`}],a=g(``),o=g(``),c=g(``);function l(){o.value=a.value.trim()?``:`Enter a title.`,c.value=a.value.trim()}return(t,u)=>(n(),r(_(_e),{fields:i,values:{title:a.value},errors:{title:o.value},onChange:u[0]||=(e,t)=>a.value=String(t),onSubmit:l},{default:e(()=>[u[1]||=s(`button`,{type:`submit`},`Save draft`,-1),s(`output`,null,d(c.value),1)]),_:1},8,[`values`,`errors`]))}}),it=t({__name:`FormField`,setup(t){let i=g(`A short story`),a=y(()=>i.value.trim()?``:`Enter a title.`);return(t,o)=>(n(),r(_(P),{label:`Post title`,error:a.value,required:``},{default:e(({fieldId:e,errorId:t})=>[p(_(K),{id:e,modelValue:i.value,"onUpdate:modelValue":o[0]||=e=>i.value=e,required:``,"aria-invalid":!!a.value,"aria-describedby":t},null,8,[`id`,`modelValue`,`aria-invalid`,`aria-describedby`])]),_:1},8,[`error`]))}}),at=t({__name:`GalleryEditor`,setup(e){let t={field:`attachments`,revision:`1`,canSave:!0,saveUrl:`reorder`,items:[`Introduction`,`Chapter one`].map((e,t)=>({id:String(t+1),label:e,kind:`file`,revision:`1`,position:t+1,previewUrl:``}))},i={async saveGallery(e,n){let{items:r,revision:i}=n,a=r.map(({id:e},n)=>({...t.items.find(t=>t.id===e),position:n+1}));return{status:200,data:{gallery:{...t,items:a,revision:String(Number(i)+1)}}}}};return(e,a)=>(n(),r(_(G),{id:`files`,label:`Chapters`,gallery:t,options:i}))}}),ot=t({__name:`GridLayoutEditor`,setup(e){let t=[{key:`title`,label:`Title`},{key:`author`,label:`Author`}],i=g({});function a(e){i.value=e}return(e,o)=>(n(),r(_(ge),{columns:t,layout:i.value,"on-layout-change":a},null,8,[`layout`]))}}),st=t({__name:`HtmlEditor`,setup(e){let t=g(`<p>Night train</p>`);return(e,i)=>(n(),r(_(fe),{id:`sample-html`,label:`Introduction`,value:t.value,onChange:i[0]||=e=>t.value=e},null,8,[`value`]))}}),ct=t({__name:`Icon`,setup(e){let t=g(!1);return(e,r)=>(n(),c(`button`,{type:`button`,class:`flint-button`,onClick:r[0]||=e=>t.value=!t.value},[p(_(N),{name:t.value?`moon`:`sun`},null,8,[`name`]),o(` `+d(t.value?`Night`:`Day`),1)]))}}),lt=t({__name:`IconButton`,setup(e){let t=g(!1);return(e,i)=>(n(),r(_(B),{icon:t.value?`check`:`star`,label:t.value?`Saved`:`Save for later`,"aria-pressed":t.value,onClick:i[0]||=e=>t.value=!t.value},null,8,[`icon`,`label`,`aria-pressed`]))}}),ut=t({__name:`Input`,setup(e){let t=g(`Night train`);return(e,r)=>(n(),c(b,null,[s(`label`,null,[r[1]||=o(` Title `,-1),p(_(K),{modelValue:t.value,"onUpdate:modelValue":r[0]||=e=>t.value=e},null,8,[`modelValue`])]),s(`output`,null,d(t.value.length)+` characters`,1)],64))}}),dt=t({__name:`Modal`,setup(t){let r=g(!1);return(t,i)=>(n(),c(b,null,[p(_(j),{onClick:i[0]||=e=>r.value=!0},{default:e(()=>[...i[2]||=[o(`Read draft`,-1)]]),_:1}),p(_(A),{title:`Night train`,open:r.value,onClose:i[1]||=e=>r.value=!1},{default:e(()=>[...i[3]||=[o(` The last train left the station at midnight. `,-1)]]),_:1},8,[`open`])],64))}}),ft=t({__name:`PageHeader`,setup(t){let i=g(2);return(t,a)=>(n(),r(_(ae),{title:`Articles`,hint:i.value+` drafts`},{default:e(()=>[p(_(j),{icon:`plus`,onClick:a[0]||=e=>i.value++},{default:e(()=>[...a[1]||=[o(`Add draft`,-1)]]),_:1})]),_:1},8,[`hint`]))}}),$=t({__name:`Panel`,setup(t){return(t,i)=>(n(),r(_(re),{title:`Delivery`},{default:e(()=>[...i[0]||=[s(`details`,null,[s(`summary`,null,`Delivery instructions`),o(` Leave the order at reception. `)],-1)]]),_:1}))}}),pt=t({__name:`ProfileForm`,setup(t){let i=g({name:`Anne`}),a=g(``);return(t,c)=>(n(),r(_(ve),{fields:[{key:`name`,label:`Display name`}],values:i.value,onChange:c[0]||=(e,t)=>i.value[e]=t,onSubmit:c[1]||=e=>a.value=String(i.value.name)},{default:e(()=>[p(_(j),{type:`submit`},{default:e(()=>[...c[2]||=[o(`Save name`,-1)]]),_:1}),s(`output`,null,d(a.value),1)]),_:1},8,[`values`]))}}),mt={key:0,role:`status`},ht=t({__name:`RecordActionButton`,setup(e){let t={collectionUrl:`/posts`,action:{key:`publish`,label:`Publish`},rows:[{id:`7`,revision:`1`,stale:!0}]},r=g(t);async function i(){return r.value={...t,rows:[]},r.value}return(e,t)=>(n(),c(b,null,[p(_(Je),{action:r.value,"record-id":`7`,"on-refresh":i},null,8,[`action`]),r.value.rows.length?v(``,!0):(n(),c(`p`,mt,`Already published`))],64))}}),gt=t({__name:`RichTextEditor`,setup(t){let i=g(``);return(t,a)=>(n(),r(_(P),{id:`sample-body`,label:`Article`},{default:e(()=>[p(_(Me),{id:`sample-body`,modelValue:i.value,"onUpdate:modelValue":a[0]||=e=>i.value=e},null,8,[`modelValue`])]),_:1}))}}),_t=t({__name:`SectionEditor`,setup(e){let t={key:`delivery`,saveUrl:``,snapshot:`1`,values:{note:`Reception`}},i=[{key:`note`,label:`Delivery note`}];async function a({values:e,version:t}){let n=String(e.note).trim();return n?{status:200,data:{values:{note:n},version:String(Number(t)+1)}}:{status:422,data:{errors:{note:`Enter a note.`}}}}return(e,o)=>(n(),r(_(Be),{section:t,fields:i,save:a}))}}),vt=t({__name:`Select`,setup(t){let r=g(`draft`);return(t,i)=>(n(),c(`label`,null,[i[2]||=o(` Visibility `,-1),p(_(z),{modelValue:r.value,"onUpdate:modelValue":i[0]||=e=>r.value=e},{default:e(()=>[...i[1]||=[s(`option`,{value:`draft`},`Draft`,-1),s(`option`,{value:`published`},`Published`,-1)]]),_:1},8,[`modelValue`])]))}}),yt=t({__name:`Tabs`,setup(t){let i=[{key:`draft`,label:`Drafts`},{key:`live`,label:`Published`}];return(t,a)=>(n(),r(_(O),{items:i,label:`Articles`},{default:e(({item:e})=>[o(d(e.key===`draft`?`Night train`:`A weekend by the coast`),1)]),_:1}))}}),bt=t({__name:`Tooltip`,setup(t){let r=g(0);return(t,i)=>(n(),c(b,null,[p(_(V),{text:`Reload the list`},{default:e(({id:e})=>[p(_(B),{icon:`refresh`,label:`Refresh`,"aria-describedby":e,onClick:i[0]||=e=>r.value++},null,8,[`aria-describedby`])]),_:1}),s(`output`,null,`Refreshes · `+d(r.value),1)],64))}}),xt=t({__name:`TreePicker`,setup(e){let t=async({parent:e})=>({nodes:e===`1`?[{id:`2`,parentId:`1`,label:`Travel`,hasChildren:!1,selectable:!0}]:[{id:`1`,label:`Articles`,hasChildren:!0,selectable:!1}]}),i=g(null);return(e,a)=>(n(),r(_(de),{id:`section`,modelValue:i.value,"onUpdate:modelValue":a[0]||=e=>i.value=e,label:`Section`,source:t},null,8,[`modelValue`]))}}),St=Object.assign({"./examples/Alert.tsx":`import { useState } from 'react'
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
`}),Ct=Object.assign({"../shared/examples/Alert.vue":Ye,"../shared/examples/Badge.vue":Xe,"../shared/examples/BatchEditor.vue":Ze,"../shared/examples/Checkbox.vue":Qe,"../shared/examples/ChoicePicker.vue":$e,"../shared/examples/DataGrid.vue":et,"../shared/examples/Drawer.vue":tt,"../shared/examples/FileUpload.vue":nt,"../shared/examples/Form.vue":rt,"../shared/examples/FormField.vue":it,"../shared/examples/GalleryEditor.vue":at,"../shared/examples/GridLayoutEditor.vue":ot,"../shared/examples/HtmlEditor.vue":st,"../shared/examples/Icon.vue":ct,"../shared/examples/IconButton.vue":lt,"../shared/examples/Input.vue":ut,"../shared/examples/Modal.vue":dt,"../shared/examples/PageHeader.vue":ft,"../shared/examples/Panel.vue":$,"../shared/examples/ProfileForm.vue":pt,"../shared/examples/RecordActionButton.vue":ht,"../shared/examples/RichTextEditor.vue":gt,"../shared/examples/SectionEditor.vue":_t,"../shared/examples/Select.vue":vt,"../shared/examples/Shell.vue":H,"../shared/examples/Tabs.vue":yt,"../shared/examples/Tooltip.vue":bt,"../shared/examples/TreePicker.vue":xt});export{Ct as previews,St as sources};