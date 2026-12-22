import{C as e,I as t,J as n,K as r,M as i,O as a,Q as o,S as s,T as c,U as l,V as u,W as d,at as f,ct as p,dt as m,g as h,it as g,j as _,k as v,lt as y,nt as b,ot as x,pt as S,q as ee,tt as C,ut as w,v as te,w as T,x as E,y as D}from"./vendor-YIy5nkIs.js";import{A as O,B as k,Et as A,I as ne,L as j,M,Mt as re,N as ie,Nt as N,Pt as ae,R as P,St as oe,Tt as se,a as ce,c as F,d as I,j as L,l as le,o as ue,p as de,s as fe,u as R,vt as z,xt as B,z as V}from"./flint-core-Bh5jIxQ8.js";import{a as H,o as U,s as pe,t as me}from"./GalleryPage-BPCBzwTN.js";import{t as he}from"./BatchEditor-DgCKFpM1.js";import{t as ge}from"./ChoicePicker-DmcWQR8s.js";import{n as _e,t as ve}from"./datagrid-DhI9vc1O.js";import{a as ye,i as be,n as xe,o as Se,r as Ce,s as we,t as Te}from"./Rating-DSsdZLW9.js";import{t as W}from"./SelectionForm-DSqYkRUJ.js";import{t as G}from"./Input-Dul75o8W.js";import{t as Ee}from"./GalleryEditor-DQ-Gf9Pc.js";import{t as De}from"./ProfileForm-DF4TkAJK.js";import{J as Oe,K as ke,U as Ae,V as je,W as Me,Y as Ne,q as Pe,z as Fe}from"./list-B2pemDYy.js";import{t as Ie}from"./ActionDialog-Qpib5oBo.js";import{a as K,r as q}from"./formRules-D_gMcEgj.js";import{a as Le,i as Re,n as ze,r as Be,t as Ve}from"./WizardActions-BWNqJyjN.js";import{a as He,t as Ue}from"./sectionEditor-qaYQzojA.js";import{n as We,r as Ge}from"./composables-Bjwfl0uc.js";var Ke=_({__name:`FileUpload`,props:{id:{},label:{},config:{},previewAside:{type:Boolean,default:!1},required:{type:Boolean},errorId:{},disabled:{type:Boolean,default:!1},readOnly:{type:Boolean,default:!1},current:{},selected:{},upload:{},pending:{},savedProcessing:{},removal:{},canProcess:{type:Boolean},processingRequired:{type:Boolean},retryProcessing:{}},emits:[`select`,`retry`,`adopt`,`toggle-removal`],setup(t,{emit:n}){let r=n;return(n,i)=>(u(),e(ye,{id:t.id,label:t.label,config:t.config,"preview-aside":t.previewAside,required:t.required,"error-id":t.errorId,disabled:t.disabled,"read-only":t.readOnly,current:t.current,selected:t.selected,upload:t.upload,pending:t.pending,"saved-processing":t.savedProcessing,removal:t.removal,"can-process":t.canProcess,"processing-required":t.processingRequired,"retry-processing":t.retryProcessing,onSelect:i[0]||=(e,t)=>r(`select`,e,t),onRetry:i[1]||=e=>r(`retry`),onAdopt:i[2]||=e=>r(`adopt`),onToggleRemoval:i[3]||=e=>r(`toggle-removal`)},null,8,[`id`,`label`,`config`,`preview-aside`,`required`,`error-id`,`disabled`,`read-only`,`current`,`selected`,`upload`,`pending`,`saved-processing`,`removal`,`can-process`,`processing-required`,`retry-processing`]))}}),qe=_({__name:`RichTextEditor`,props:{id:{},modelValue:{},value:{},disabled:{type:Boolean,default:!1},required:{type:Boolean,default:!1},errorId:{},images:{},videoChoicesUrl:{},mediaUpload:{},preset:{}},emits:[`update:modelValue`,`change`],setup(t,{emit:n}){let r=t,i=n,a=E(()=>r.modelValue??r.value);function o(e){i(`update:modelValue`,e),i(`change`,e)}return(n,r)=>(u(),e(Ce,{id:t.id,value:a.value,disabled:t.disabled,required:t.required,"error-id":t.errorId,images:t.images,"video-choices-url":t.videoChoicesUrl,"media-upload":t.mediaUpload,preset:t.preset,onChange:o},null,8,[`id`,`value`,`disabled`,`required`,`error-id`,`images`,`video-choices-url`,`media-upload`,`preset`]))}});function Je(e){return`fields`in e&&Array.isArray(e.fields)}function Ye(e){return`type`in e&&e.type&&![`text`,`email`,`number`,`search`,`tel`,`url`,`date`,`datetime-local`,`month`,`week`,`time`].includes(e.type.toLowerCase())?!1:!(`kind`in e)||e.read&&[`text`,`textarea`,`integer`,`boolean`,`select`].includes(e.kind)}function J(e){return e===null||typeof e==`string`||typeof e==`number`||typeof e==`boolean`}function Xe(e,t,n,r){if(!e.conflict)return;let i=[];for(let a of n){if(!Ye(a))continue;let n=a.key,o=q(e.conflict.values,n),s=q(e.values,n);if(!J(o)||!J(s)||o===s)continue;let c=(e,i)=>{if(q(i.relations,n))return He(i,n,e,t)??`—`;let o=q(r?.choices,n)?.find(t=>t.value===e);return o?B(t,o.label,o.labels):Ue(e,t,`currency`in a?a.currency:void 0)};i.push({key:n,label:B(t,a.label,a.labels),...q(e.conflict.lockedRatings,n)&&{locked:!0},current:c(o,e.conflict),mine:c(s,e.section)})}return i}function Ze(e,t,n){let r=!n&&Je(e.section)?e.section:void 0,i=n??r?.fields;if(!i)throw Error(`SectionEditor needs a SectionForm from flint.EditSections or explicit fields.`);function a(n){let r=q(e.errors,n);return r&&oe(t,r,q(e.errorCodes,n),q(e.errorParams,n))}let o=Object.keys(e.errors).find(e=>!i.some(t=>t.key===e)),s=e.stopped?e.message:o?a(o):e.phase===`error`&&!Object.keys(e.errors).length?e.message:``;return{generalError:s,conflict:Xe(e,t,i,r),manual:n?.map(n=>({field:n,value:q(e.values,n.key),error:a(n.key),label:B(t,n.label,n.labels)})),inline:r?.inline?{title:B(t,r.title??``,r.titles),section:r,fields:r.fields.map(t=>K(t,e.values)),choices:r.choices,dirty:e.dirty,saving:e.saving,busy:e.saving||e.loading,conflict:!!e.conflict,stopped:e.stopped,failed:!!s}:void 0,automatic:r?.fields.map(n=>{let i=q(r.relations,n.key),o=i?.some(t=>q(e.values,t)!==q(r.values,t)),s=q(r.relationChoices,n.key)??q(r.choices,n.key);return{field:K(n,e.values),value:q(e.values,n.key),error:a(n.key),disabled:e.stopped||!!q(e.conflict?.lockedRatings??r.lockedRatings,n.key)||!!i?.some(t=>!q(e.values,t)),searchUrl:Le(r,n.key,e.values),choices:o?[]:s?.map(e=>({...e,label:B(t,e.label,e.labels)}))}})}}var Qe=[`id`,`type`,`value`,`placeholder`,`readonly`,`aria-invalid`,`aria-describedby`,`onInput`],$e={key:1,class:`flint-section-actions`},et={class:`flint-actions`},tt=_({__name:`SectionEditor`,props:{section:{},fields:{},save:{},saveLabel:{},savedMessage:{default:`Section saved.`},useCurrentLabel:{},keepDraftLabel:{},stoppedMessage:{}},emits:[`saved`,`rebased`],setup(i,{emit:d}){let m=i,h=d,{locale:g,t:_}=L(),b=n(),{state:x,setValue:w,save:O,resolveConflict:k,sync:A}=Ge(p(m,`section`),{get save(){return m.save},stoppedMessage:m.stoppedMessage,onRebased:e=>h(`rebased`,e),onSaved:(e,t)=>{m.savedMessage&&re({type:`success`,message:_(m.savedMessage)}),h(`saved`,e,t)}});We(()=>x.value.dirty||x.value.saving);let j=f();o(()=>x.value.validation,e=>{e&&ne(j.value)},{flush:`post`});let M=E(()=>Ze(x.value,g.value.language,m.fields));return(n,o)=>(u(),c(`form`,{ref_key:`form`,ref:j,class:`flint-panel flint-form`,onSubmit:o[0]||=te((...e)=>y(O)&&y(O)(...e),[`prevent`])},[(u(),e(r(M.value.inline?Re:`div`),t(M.value.inline??{style:`display: contents`},ee(M.value.inline?{change:y(w),save:y(O),cancel:()=>y(A)(y(x).conflict??y(x).section)}:{})),{default:C(()=>[(u(!0),c(D,null,l(M.value.automatic,({field:t,value:n,error:r,choices:i,searchUrl:a,disabled:o})=>(u(),e(xe,{key:t.key,prefix:y(b)+`-`,field:t,choices:i,"model-value":n,error:r,disabled:o,"search-url":a,"read-only-file":!1,"onUpdate:modelValue":e=>y(w)(t.key,e)},null,8,[`prefix`,`field`,`choices`,`model-value`,`error`,`disabled`,`search-url`,`onUpdate:modelValue`]))),128)),(u(!0),c(D,null,l(M.value.manual,({field:t,label:n,value:r,error:i})=>(u(),e(F,{key:t.key,id:`${y(b)}-${t.key}`,label:n,error:i,required:t.required},{default:C(()=>[s(`input`,{id:`${y(b)}-${t.key}`,type:t.type??`text`,value:String(r??``),placeholder:t.placeholder,readonly:y(x).stopped,"aria-invalid":!!i||void 0,"aria-describedby":i?`${y(b)}-${t.key}-error`:void 0,onInput:e=>y(w)(t.key,e.target.value)},null,40,Qe)]),_:2},1032,[`id`,`label`,`error`,`required`]))),128)),M.value.generalError?(u(),e(I,{key:0,tone:`error`},{default:C(()=>[a(S(y(_)(M.value.generalError)),1)]),_:1})):T(``,!0),M.value.conflict?(u(),c(`div`,$e,[v(Be,{rows:M.value.conflict,"use-current-label":i.useCurrentLabel,"keep-draft-label":i.keepDraftLabel,onResolve:y(k)},null,8,[`rows`,`use-current-label`,`keep-draft-label`,`onResolve`])])):T(``,!0),s(`footer`,et,[v(R,{type:`submit`,disabled:!y(x).canSave,loading:y(x).saving},{default:C(()=>[a(S(i.saveLabel??y(_)(`Save`)),1)]),_:1},8,[`disabled`,`loading`])])]),_:1},16))],544))}}),Y=new WeakMap;function X({action:e,recordId:t,selectedIds:n},r){if(!e||t!==void 0==(n!==void 0))return;let i=n??[t];if(!i.length||i.length>100||new Set(i).size!==i.length||n&&!e.bulkUrl)return;let{action:a,bulkUrl:o}=e,s=new Map(e.rows.map(e=>[e.id,e])),c=Y.get(e);if(i.some(e=>s.get(e)?.stale||c?.has(e)))return{stale:!0};let l=i.map(e=>{let t=s.get(e);return t?.url?{id:e,values:{},revision:t.revision,recordActions:[{...t,key:a.key,url:t.url}]}:{id:e,values:{}}}),[u]=Oe([{...a,bulkUrl:o}],n?l:l[0],r);if(u)return{control:u}}function Z(e,t,n){return j(e,t.records.map(e=>e.id),n)}function Q(e,t,n=P()){let r=X(e,t),i=r?.control;return i&&e.action&&Z(e.action.collectionUrl,i,n)&&(i.disabled=se(t,`Refresh the list before continuing.`)),r}function nt(){let e=new Set,t={busy:!1},n,r,i,a={...t,pending:P()};function o(){a={...t,pending:P()};for(let t of e)t()}function s(){i?.(),i=void 0}function c(e){t=e,!e.busy&&!e.retry&&s(),o()}function l(){!t.busy&&!t.retry&&c({busy:!1})}async function u(n,i){if(t.busy||t.draft||t.retry||!n.action)return;let a=Q(n,z.getState().language)?.control;if(!a?.records.length||a.disabled)return;r={key:a.action.key,collectionUrl:n.action.collectionUrl,href:window.location.href};let o=Pe(a,i),s=Me(a,z.getState().language,i);if(!s)return c({busy:!1,draft:o});c({busy:!0});let l=await s;c({busy:!1}),l&&e.size&&await m(n,o)}function d(e,n){t.draft&&!t.busy&&c({busy:!1,draft:Ae(t.draft,e,n)})}async function f(e,t,n){let a=window.location.href;try{let o=await e.onRefresh(t.reason);if(n.aborted)return;let s=t.review;if(a!==window.location.href||i&&a!==r?.href)return c({busy:!1});if(o&&i&&(o.collectionUrl!==r?.collectionUrl||o.action.key!==r.key))throw Error(`Unexpected action descriptor`);if(s&&o){let e=s.control.records.map(e=>e.id),t=X({action:o,...s.control.row?{recordId:e[0]}:{selectedIds:e}},z.getState().language);if(t?.stale)throw Error(`The refreshed records changed again`);let n=Ne(s,t?.control);if(n){c({busy:!1,draft:n});return}}c({busy:!1,message:s?`No records are available. Refresh your selection.`:void 0})}catch{n.aborted||c({busy:!1,retry:t,message:t.reason===`success`?`Selected records updated. Could not refresh the list.`:`Could not refresh the list.`})}}async function p(e){if(t.busy||t.draft)return;let r=t.retry??{reason:`stale`};n=new AbortController,c({...t,busy:!0}),await f(e,r,n.signal)}async function m(e,a){let o=a??t.draft;if(!o||!o.control.records.length||o.control.disabled||t.busy||!r)return;let u=e.action;if(window.location.href!==r.href||u?.action.key!==r.key||u.collectionUrl!==r.collectionUrl||Z(r.collectionUrl,o.control,P())||o.control.records.some(e=>Y.get(u)?.has(e.id)))return l();n=new AbortController;let{signal:d}=n;s(),c({busy:!0,draft:t.draft}),i=ie(r.collectionUrl,o.control.records.map(e=>e.id));let p=await M(o.control.url,{method:`POST`,body:je(o.control,o),signal:d}).catch(()=>void 0);if(d.aborted)return;if(window.location.href!==r.href){c({busy:!1});return}let m=p?.response.status??0,h=p?.data??{};if(m===422){let e=Fe(h,z.getState().language,o)||h.message||`Check the submitted fields.`;c(a?{busy:!1,message:e}:{busy:!1,draft:ke(o,h,e)})}else if(m===409)a&&N(h.notification),await f(e,{reason:`conflict`,review:a?void 0:o},d);else if([401,403,404,419].includes(m)){let t=Y.get(u)??new Set;for(let e of o.control.records)t.add(e.id);Y.set(u,t),N(ae(h.notification)??A(m,p?.response.headers),h),await f(e,{reason:`denied`},d)}else p?.response.ok&&h.location===r.collectionUrl?(N(h.notification),await f(e,{reason:`success`},d)):c({busy:!1,retry:{reason:`unknown`},message:`The result could not be confirmed. Check the record before retrying.`})}return{begin:u,cancel:l,change:d,submit:e=>m(e),refresh:p,getState:()=>a,subscribe(t){e.add(t);let r=V(o);return a.pending!==P()&&o(),()=>{e.delete(t),r(),e.size||(n?.abort(),s())}}}}var rt={key:0,class:`flint-action-retry`},it={role:`alert`},at=[`disabled`],ot={key:0,role:`alert`},st=[`disabled`,`title`,`aria-label`,`data-flint-tooltip`,`aria-description`],ct={key:0},lt=_({__name:`RecordActionButton`,props:{action:{},recordId:{},selectedIds:{},onRefresh:{type:Function},focusFallback:{type:Function}},setup(t){let n=t,{locale:r,t:i}=L(),o=nt(),l=x(o.getState());g(o.subscribe(()=>{l.value=o.getState()}));let d=E(()=>Q(n,r.value.language,l.value.pending)),f=E(()=>d.value?.control);return(r,p)=>(u(),c(D,null,[l.value.retry||d.value?.stale?(u(),c(`span`,rt,[s(`span`,it,S(y(i)(l.value.message??`Refresh the list to review the changed selection.`)),1),s(`button`,{type:`button`,class:`flint-button flint-button-secondary`,disabled:l.value.busy,onClick:p[0]||=e=>y(o).refresh(n)},S(y(i)(`Refresh list`)),9,at)])):(u(),c(D,{key:1},[l.value.message?(u(),c(`span`,ot,S(y(i)(l.value.message)),1)):T(``,!0),f.value?(u(),c(`button`,{key:1,type:`button`,class:w([`flint-record-action flint-button`,f.value.action.danger?`flint-button-danger`:`flint-button-secondary`]),disabled:l.value.busy||!!f.value.disabled,title:f.value.disabled,"aria-label":f.value.label,"data-flint-tooltip":!f.value.disabled&&f.value.action.tooltip?y(i)(f.value.action.tooltip):void 0,"aria-description":f.value.disabled,"aria-haspopup":`dialog`,onClick:p[1]||=e=>y(o).begin(n,e.currentTarget)},[f.value.icon?(u(),e(O,{key:0,name:f.value.icon},null,8,[`name`])):T(``,!0),s(`span`,null,[a(S(f.value.label),1),f.value.disabled?(u(),c(`small`,ct,S(f.value.disabled),1)):T(``,!0)])],10,st)):T(``,!0)],64)),l.value.draft?(u(),e(Ie,{key:2,draft:l.value.draft,busy:l.value.busy,"focus-fallback":t.focusFallback,onCancel:y(o).cancel,onChange:y(o).change,onSubmit:p[2]||=e=>y(o).submit(n)},null,8,[`draft`,`busy`,`focus-fallback`,`onCancel`,`onChange`])):T(``,!0)],64))}}),ut=_({__name:`Form`,props:{fields:{},values:{},errors:{},disabled:{type:Boolean},translateLimit:{type:Function}},emits:[`change`,`submit`],setup(n,{emit:r}){let i=n,a=r;return(n,r)=>(u(),e(W,t(i,{onChange:r[0]||=(e,t)=>a(`change`,e,t),onSubmit:r[1]||=e=>a(`submit`)}),{default:C(()=>[d(n.$slots,`default`)]),_:3},16))}}),dt=[`aria-busy`],ft=_({__name:`Wizard`,props:{steps:{},step:{},busy:{type:Boolean},saveDraft:{type:Boolean},labels:{},onAction:{type:Function}},setup(e){let t=e;return(n,r)=>(u(),c(`div`,{class:`flint-wizard`,"aria-busy":e.busy},[v(ze,m(i(t)),null,16),d(n.$slots,`default`),v(Ve,m(i(t)),null,16)],8,dt))}}),pt=_({__name:`Alert`,setup(t){let n=f(!1);return(t,r)=>(u(),e(y(I),{tone:n.value?`success`:`info`,role:`status`},{actions:C(()=>[v(y(R),{variant:`secondary`,onClick:r[0]||=e=>n.value=!n.value},{default:C(()=>[a(S(n.value?`Reset`:`Mark as ready`),1)]),_:1})]),default:C(()=>[a(S(n.value?`Your draft is ready.`:`Waiting for review.`)+` `,1)]),_:1},8,[`tone`]))}}),mt=_({__name:`Badge`,setup(e){let t=f(!1);return(e,n)=>(u(),c(D,null,[v(y(H),{modelValue:t.value,"onUpdate:modelValue":n[0]||=e=>t.value=e},{default:C(()=>[...n[1]||=[a(`Reviewed`,-1)]]),_:1},8,[`modelValue`]),v(y(k),{tone:t.value?`success`:`warning`},{default:C(()=>[a(S(t.value?`Ready`:`Pending`),1)]),_:1},8,[`tone`])],64))}}),ht=_({__name:`BatchEditor`,setup(t){let n={columns:[{key:`title`,label:`Title`,kind:`text`}],rows:{7:{id:`7`,revision:`1`,values:{title:`Night train`}}},previewUrl:`preview`,applyUrl:`apply`},r=n;async function i(e,t){let{records:[i]}=t?.body,a=r.rows[i.id],o={title:{from:a.values.title,to:i.values.title}};if(e===`apply`){let e=String(Number(a.revision)+1);r={...n,rows:{7:{...a,values:i.values,revision:e}}}}return{response:{status:200,ok:!0},data:e===`preview`?{rows:[{id:a.id,revision:a.revision,changes:o}],confirmation:`reviewed`}:{updated:1,revisions:{7:r.rows[7].revision}}}}return(t,a)=>(u(),e(y(he),{edit:n,rows:[{id:`7`,label:`Post 7`}],request:i,"on-refresh":async()=>y(r)},null,8,[`on-refresh`]))}}),gt=_({__name:`Checkbox`,setup(t){let n=f(!0);return(t,r)=>(u(),e(y(H),{modelValue:n.value,"onUpdate:modelValue":r[0]||=e=>n.value=e},{default:C(()=>[...r[1]||=[a(`Email me weekly`,-1)]]),_:1},8,[`modelValue`]))}}),_t=_({__name:`ChoicePicker`,setup(t){let n=[{label:`Anne`,value:`7`},{label:`Mark`,value:`9`}];async function r(e){return n.filter(t=>t.label.toLowerCase().includes(e.toLowerCase()))}let i=f(null);return(t,n)=>(u(),e(y(ge),{id:`author`,modelValue:i.value,"onUpdate:modelValue":n[0]||=e=>i.value=e,label:`Author`,source:r},null,8,[`modelValue`]))}}),vt=_({__name:`DataGrid`,setup(t){let n=[{key:`title`,label:`Title`,sortable:!0}],r=[`Weekend`,`Night train`].map((e,t)=>({id:String(t),values:{title:e}})),i=f();function a(e){i.value=e}return(t,o)=>(u(),e(y(_e),{columns:n,rows:i.value?.direction===`ascending`?[...y(r)].reverse():y(r),"empty-label":`No posts`,label:`Posts`,sort:i.value,"on-sort":a},null,8,[`rows`,`sort`]))}}),yt=_({__name:`Drawer`,setup(e){let t=f(!1);return(e,n)=>(u(),c(D,null,[v(y(R),{onClick:n[0]||=e=>t.value=!0},{default:C(()=>[...n[2]||=[a(`Read draft`,-1)]]),_:1}),v(y(le),{title:`Night train`,open:t.value,onClose:n[1]||=e=>t.value=!1},{default:C(()=>[...n[3]||=[a(` The last train left the station at midnight. `,-1)]]),_:1},8,[`open`])],64))}}),bt=_({__name:`FileUpload`,setup(t){let n={mode:`multipart`,mediaTypes:[`text/plain`],maxBytes:1024},r=f();return(t,i)=>(u(),e(y(Ke),{id:`attachment`,label:`Text file`,config:n,selected:r.value?.name,onSelect:i[0]||=e=>r.value=e},null,8,[`selected`]))}}),xt=_({__name:`Form`,setup(t){let n=[{key:`title`,label:`Post title`,kind:`text`}],r=f(``),i=f(``),a=f(``);function o(){i.value=r.value.trim()?``:`Enter a title.`,a.value=r.value.trim()}return(t,c)=>(u(),e(y(ut),{fields:n,values:{title:r.value},errors:{title:i.value},onChange:c[0]||=(e,t)=>r.value=String(t),onSubmit:o},{default:C(()=>[c[1]||=s(`button`,{type:`submit`},`Save draft`,-1),s(`output`,null,S(a.value),1)]),_:1},8,[`values`,`errors`]))}}),St=_({__name:`FormField`,setup(t){let n=f(`A short story`),r=E(()=>n.value.trim()?``:`Enter a title.`);return(t,i)=>(u(),e(y(F),{label:`Post title`,error:r.value,required:``},{default:C(({fieldId:e,errorId:t})=>[v(y(G),{id:e,modelValue:n.value,"onUpdate:modelValue":i[0]||=e=>n.value=e,required:``,"aria-invalid":!!r.value,"aria-describedby":t},null,8,[`id`,`modelValue`,`aria-invalid`,`aria-describedby`])]),_:1},8,[`error`]))}}),Ct=_({__name:`GalleryEditor`,setup(t){let n={field:`attachments`,revision:`1`,canSave:!0,saveUrl:`reorder`,items:[`Introduction`,`Chapter one`].map((e,t)=>({id:String(t+1),label:e,kind:`file`,revision:`1`,position:t+1,previewUrl:``}))},r={async saveGallery(e,t){let{items:r,revision:i}=t,a=r.map(({id:e},t)=>({...n.items.find(t=>t.id===e),position:t+1}));return{status:200,data:{gallery:{...n,items:a,revision:String(Number(i)+1)}}}}};return(t,i)=>(u(),e(y(Ee),{id:`files`,label:`Chapters`,gallery:n,options:r}))}}),wt=_({__name:`GridLayoutEditor`,setup(t){let n=[{key:`title`,label:`Title`},{key:`author`,label:`Author`}],r=f({});function i(e){r.value=e}return(t,a)=>(u(),e(y(ve),{columns:n,layout:r.value,"on-layout-change":i},null,8,[`layout`]))}}),Tt=_({__name:`HtmlEditor`,setup(t){let n=f(`<p>Night train</p>`);return(t,r)=>(u(),e(y(be),{id:`sample-html`,label:`Introduction`,value:n.value,onChange:r[0]||=e=>n.value=e},null,8,[`value`]))}}),Et=_({__name:`Icon`,setup(e){let t=f(!1);return(e,n)=>(u(),c(`button`,{type:`button`,class:`flint-button`,onClick:n[0]||=e=>t.value=!t.value},[v(y(O),{name:t.value?`moon`:`sun`},null,8,[`name`]),a(` `+S(t.value?`Night`:`Day`),1)]))}}),Dt=_({__name:`IconButton`,setup(t){let n=f(!1);return(t,r)=>(u(),e(y(U),{icon:n.value?`check`:`star`,label:n.value?`Saved`:`Save for later`,"aria-pressed":n.value,onClick:r[0]||=e=>n.value=!n.value},null,8,[`icon`,`label`,`aria-pressed`]))}}),Ot=_({__name:`Input`,setup(e){let t=f(`Night train`);return(e,n)=>(u(),c(D,null,[s(`label`,null,[n[1]||=a(` Title `,-1),v(y(G),{modelValue:t.value,"onUpdate:modelValue":n[0]||=e=>t.value=e},null,8,[`modelValue`])]),s(`output`,null,S(t.value.length)+` characters`,1)],64))}}),kt=_({__name:`Modal`,setup(e){let t=f(!1);return(e,n)=>(u(),c(D,null,[v(y(R),{onClick:n[0]||=e=>t.value=!0},{default:C(()=>[...n[2]||=[a(`Read draft`,-1)]]),_:1}),v(y(de),{title:`Night train`,open:t.value,onClose:n[1]||=e=>t.value=!1},{default:C(()=>[...n[3]||=[a(` The last train left the station at midnight. `,-1)]]),_:1},8,[`open`])],64))}}),At=_({__name:`PageHeader`,setup(t){let n=f(2);return(t,r)=>(u(),e(y(fe),{title:`Articles`,hint:n.value+` drafts`},{default:C(()=>[v(y(R),{icon:`plus`,onClick:r[0]||=e=>n.value++},{default:C(()=>[...r[1]||=[a(`Add draft`,-1)]]),_:1})]),_:1},8,[`hint`]))}}),jt=_({__name:`Panel`,setup(t){return(t,n)=>(u(),e(y(ue),{title:`Delivery`},{default:C(()=>[...n[0]||=[s(`details`,null,[s(`summary`,null,`Delivery instructions`),a(` Leave the order at reception. `)],-1)]]),_:1}))}}),Mt=_({__name:`ProfileForm`,setup(t){let n=f({name:`Anne`}),r=f(``);return(t,i)=>(u(),e(y(De),{fields:[{key:`name`,label:`Display name`}],values:n.value,onChange:i[0]||=(e,t)=>n.value[e]=t,onSubmit:i[1]||=e=>r.value=String(n.value.name)},{default:C(()=>[v(y(R),{type:`submit`},{default:C(()=>[...i[2]||=[a(`Save name`,-1)]]),_:1}),s(`output`,null,S(r.value),1)]),_:1},8,[`values`]))}}),Nt=_({__name:`Rating`,setup(t){let n=f(`3`);return(t,r)=>(u(),e(y(Te),{label:`Quality`,value:n.value,confirm:``,onChange:r[0]||=e=>n.value=e},null,8,[`value`]))}}),$={key:0,role:`status`},Pt=_({__name:`RecordActionButton`,setup(e){let t={collectionUrl:`/posts`,action:{key:`publish`,label:`Publish`},rows:[{id:`7`,revision:`1`,stale:!0}]},n=f(t);async function r(){return n.value={...t,rows:[]},n.value}return(e,t)=>(u(),c(D,null,[v(y(lt),{action:n.value,"record-id":`7`,"on-refresh":r},null,8,[`action`]),n.value.rows.length?T(``,!0):(u(),c(`p`,$,`Already published`))],64))}}),Ft=_({__name:`RichTextEditor`,setup(t){let n=f(``);return(t,r)=>(u(),e(y(F),{id:`sample-body`,label:`Article`},{default:C(()=>[v(y(qe),{id:`sample-body`,modelValue:n.value,"onUpdate:modelValue":r[0]||=e=>n.value=e},null,8,[`modelValue`])]),_:1}))}}),It=_({__name:`SectionEditor`,setup(t){let n={key:`delivery`,saveUrl:``,snapshot:`1`,values:{note:`Reception`}},r=[{key:`note`,label:`Delivery note`}];async function i({values:e,version:t}){let n=String(e.note).trim();return n?{status:200,data:{values:{note:n},version:String(Number(t)+1)}}:{status:422,data:{errors:{note:`Enter a note.`}}}}return(t,a)=>(u(),e(y(tt),{section:n,fields:r,save:i}))}}),Lt=_({__name:`Select`,setup(e){let t=f(`draft`);return(e,n)=>(u(),c(`label`,null,[n[2]||=a(` Visibility `,-1),v(y(pe),{modelValue:t.value,"onUpdate:modelValue":n[0]||=e=>t.value=e},{default:C(()=>[...n[1]||=[s(`option`,{value:`draft`},`Draft`,-1),s(`option`,{value:`published`},`Published`,-1)]]),_:1},8,[`modelValue`])]))}}),Rt=_({__name:`SelectionForm`,setup(t){let n=[{key:`title`,label:`Title`,kind:`text`},{key:`services`,label:`Services`,kind:`multiselect`,choices:[{value:`delivery`,label:`Delivery`},{value:`setup`,label:`Setup`}]}],r=f(``),i=f([]),a=f(``);return(t,o)=>(u(),e(y(W),{fields:n,values:{title:r.value,services:i.value},onChange:o[0]||=(e,t)=>r.value=String(t),onSelection:o[1]||=(e,t)=>i.value=t,onSubmit:o[2]||=e=>a.value=[r.value,...i.value].join(` · `)},{default:C(()=>[o[3]||=s(`button`,{type:`submit`},`Save draft`,-1),s(`output`,null,S(a.value),1)]),_:1},8,[`values`]))}}),zt=_({__name:`Tabs`,setup(t){let n=[{key:`draft`,label:`Drafts`},{key:`live`,label:`Published`}];return(t,r)=>(u(),e(y(ce),{items:n,label:`Articles`},{default:C(({item:e})=>[a(S(e.key===`draft`?`Night train`:`A weekend by the coast`),1)]),_:1}))}}),Bt=_({__name:`Tooltip`,setup(e){let t=f(0);return(e,n)=>(u(),c(D,null,[v(y(we),{text:`Reload the list`},{default:C(({id:e})=>[v(y(U),{icon:`refresh`,label:`Refresh`,"aria-describedby":e,onClick:n[0]||=e=>t.value++},null,8,[`aria-describedby`])]),_:1}),s(`output`,null,`Refreshes · `+S(t.value),1)],64))}}),Vt=_({__name:`TreePicker`,setup(t){let n=async({parent:e})=>({nodes:e===`1`?[{id:`2`,parentId:`1`,label:`Travel`,hasChildren:!1,selectable:!0}]:[{id:`1`,label:`Articles`,hasChildren:!0,selectable:!1}]}),r=f(null);return(t,i)=>(u(),e(y(Se),{id:`section`,modelValue:r.value,"onUpdate:modelValue":i[0]||=e=>r.value=e,label:`Section`,source:n},null,8,[`modelValue`]))}}),Ht={key:0},Ut={key:1},Wt={key:2},Gt=_({__name:`Wizard`,setup(t){let n=[{key:`venue`,title:`Venue`},{key:`review`,title:`Review`}],r=f(`venue`),i=f(`Harbour Hall`),o=f(``);function l(e){e===`finish`&&(o.value=i.value),r.value=e===`next`?`review`:`venue`}return(t,d)=>(u(),e(y(ft),{steps:n,step:r.value,"on-action":l},{default:C(()=>[r.value===`venue`?(u(),c(`label`,Ht,[d[1]||=a(`Venue name `,-1),b(s(`input`,{"onUpdate:modelValue":d[0]||=e=>i.value=e},null,512),[[h,i.value]])])):(u(),c(`p`,Ut,S(i.value),1)),o.value?(u(),c(`output`,Wt,`Confirmed `+S(o.value),1)):T(``,!0)]),_:1},8,[`step`]))}}),Kt=Object.assign({"./examples/Alert.tsx":`import { useState } from 'react'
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
`}),qt=Object.assign({"../shared/examples/Alert.vue":pt,"../shared/examples/Badge.vue":mt,"../shared/examples/BatchEditor.vue":ht,"../shared/examples/Checkbox.vue":gt,"../shared/examples/ChoicePicker.vue":_t,"../shared/examples/DataGrid.vue":vt,"../shared/examples/Drawer.vue":yt,"../shared/examples/FileUpload.vue":bt,"../shared/examples/Form.vue":xt,"../shared/examples/FormField.vue":St,"../shared/examples/GalleryEditor.vue":Ct,"../shared/examples/GridLayoutEditor.vue":wt,"../shared/examples/HtmlEditor.vue":Tt,"../shared/examples/Icon.vue":Et,"../shared/examples/IconButton.vue":Dt,"../shared/examples/Input.vue":Ot,"../shared/examples/Modal.vue":kt,"../shared/examples/PageHeader.vue":At,"../shared/examples/Panel.vue":jt,"../shared/examples/ProfileForm.vue":Mt,"../shared/examples/Rating.vue":Nt,"../shared/examples/RecordActionButton.vue":Pt,"../shared/examples/RichTextEditor.vue":Ft,"../shared/examples/SectionEditor.vue":It,"../shared/examples/Select.vue":Lt,"../shared/examples/SelectionForm.vue":Rt,"../shared/examples/Shell.vue":me,"../shared/examples/Tabs.vue":zt,"../shared/examples/Tooltip.vue":Bt,"../shared/examples/TreePicker.vue":Vt,"../shared/examples/Wizard.vue":Gt});export{qt as previews,Kt as sources};