"""Real Chromium dashboard zoom and parallel-band layout contract."""
import pathlib
import re
import shutil
import subprocess
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]
ASSETS = ROOT / "internal/webui/assets"


class DashboardLayout(unittest.TestCase):
    def test_zoom_dimensions(self):
        chrome = next((p for n in ("google-chrome", "chromium", "chromium-browser") if (p := shutil.which(n))), None)
        self.assertIsNotNone(chrome, "Chrome/Chromium required")
        css = (ASSETS / "style.css").read_text()
        js = (ASSETS / "dashboard2.js").read_text()
        fixture = r"""
const get=id=>document.getElementById(id);
const node=(tag,text,cls)=>{const n=document.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n};
const svg=(tag,attrs)=>{const n=document.createElementNS('http://www.w3.org/2000/svg',tag);for(const [k,v] of Object.entries(attrs))n.setAttribute(k,v);return n};
window.addEventListener('error',e=>document.body.setAttribute('data-error',e.message));
(async()=>{
let dismissCount=0,allowDismiss=false,dismissRequest=null,manualCalls=[],manualFail=true,historyQueries=[];const ui=createDashboard2({get,node,svg,historyAlias:(m,id)=>m===master&&id===ap?{name:'Fixture AP alias',model:'Fixture AP model'}:null,readHistorical:async(kind,q)=>{historyQueries.push({kind,q});return {rows:kind==='reconnect'?[{id:'d'.repeat(32),at:q.to,state:'uncertain',verified:false,detail:{...history.reconnect,operation_id:'d'.repeat(32),stage:'uncertain',at:q.to,result:{...history.reconnect.result,dispatch_state:'accepted',settings_state:'unverified',settings_unchanged:false,master_settings_state:'unchanged',source_settings_state:'unverified'}}}]:[],observations:kind==='watch'?[{scope:{revision:'0123456789abcdef'},ap_id:ap,expected_ap:'dev-'+'9'.repeat(24),band:'5 GHz',band_match:'match',ap_match:'match',samples:1019,connectivity:'online',signal_samples:1019,signal_min:-72,signal_max:-40,first:q.from,last:q.to},{scope:{revision:'0123456789abcdef'},samples:1,connectivity:'unknown',band_match:'unknown',ap_match:'unknown',first:q.from,last:q.to}]:[],complete:false,coverage:'fixture',observation_state:'ready',deviation_state:'ready'}},dismissReconnect:async q=>{dismissCount++;dismissRequest=q;if(!allowDismiss)throw Error('fixture save failure');return {dismissed:true,operation_id:q.operation_id}},label:(ds,id)=>id,shortName:(p,d)=>d.id,metricName:x=>x.metric,valueText:(m,v)=>String(v),unitText:m=>m.unit,dateText:x=>x||'',reasonText:x=>x||'',linkContext:()=>'',table:()=>node('div'),canRange:()=>false,readRange:()=>Promise.reject(),canEditManual:()=>true,saveManual:async q=>{manualCalls.push(q);if(manualFail)throw Error('fixture write failure');const v={state:'ready',revision:'q24-saved',entries:q.targets,can_edit:true};ui.setTargets(v,q24Identity(q.snapshot_run_id));return v}});
const p={state:'ready',run_id:'r',snapshot_run_id:'r',master_id:'a',devices:[{id:'a',role:'master',model:'A'},{id:'b',role:'slave',model:'B',parent_id:'a',parent_evidence:'inferred_unique_shortest_path'}],interfaces:[],links:[],series:[],frames:[]};
for(const [i,band] of ['2.4 GHz','5 GHz'].entries()){p.interfaces.push({id:'a'+i,device_id:'a',band,channel_context:'valid'},{id:'b'+i,device_id:'b',band,channel_context:'valid'});p.links.push({id:'l'+i,medium:'WLAN',endpoints:[{device_id:'a',interface_id:'a'+i},{device_id:'b',interface_id:'b'+i}]})}
ui.render(p,{run_id:'r',mode:'active_session',freshness:'recent_acquisition'});
const size=()=>get('mesh2-graph').querySelector('svg').getBoundingClientRect().width;
const baseWidth=Number(get('mesh2-graph').querySelector('svg').getAttribute('viewBox').split(' ')[2]);const a=size();get('mesh2-zoom-out').click();get('mesh2-zoom-out').click();const b=size();for(let i=0;i<6;i++)get('mesh2-zoom-in').click();const c=size();
get('mesh2-zoom-reset').click();const r=size();
const paths=[...document.querySelectorAll('.mesh2-edge-line')], labels=[...document.querySelectorAll('.mesh2-edge-text')].map(e=>e.textContent);
const visibleWidth=get('mesh2-graph').clientWidth;const pair=document.querySelector('.mesh2-pair');if(pair)pair.dispatchEvent(new MouseEvent('click',{bubbles:true}));
const bands=[...document.querySelectorAll('#mesh2-detail [data-mesh-focus]')].filter(e=>e.getAttribute('data-mesh-focus').startsWith('band|'));
const pairGraphicPass=document.querySelectorAll('#mesh2-detail .mesh2-connection-detail').length===1&&[...document.querySelectorAll('#mesh2-detail details')].every(e=>!e.open);
const q42Horizontal=get('mesh2-graph').querySelector('svg').getAttribute('data-layout')==='horizontal'&&paths.every(e=>/^M [\d.]+ [\d.]+ H [\d.]+ V [\d.]+ H [\d.]+$/.test(e.getAttribute('d')))&&[...document.querySelectorAll('.mesh2-node-card')][0].getAttribute('x')!==[...document.querySelectorAll('.mesh2-node-card')][1].getAttribute('x');
const basePass=q42Horizontal&&pairGraphicPass&&a<=visibleWidth&&Math.abs((a-b)/baseWidth-.10)<.005&&Math.abs((c-a)/baseWidth-.20)<.005&&Math.abs(r-a)<=1&&paths.length===1&&labels.some(t=>t.includes('2,4 / 5 GHz'))&&bands.length===2&&bands[0].textContent.includes('2,4 GHz')&&bands[1].textContent.includes('5 GHz');
const q24Identity=run=>({master_id:'a',snapshot_run_id:run,rows:['a','b'].map(id=>({id,qualified:true,present:true,can_edit:true,evidence:'reported_mac'}))});
const q24Book={state:'ready',revision:'q24-old',entries:[],can_edit:true};
ui.setTargets(q24Book,q24Identity('r'));
const q24Edit=document.querySelector('[data-mesh-focus="manual-edit-pair"]');q24Edit?.click();
const q24Open=get('manual-rule-dialog').open&&get('manual-rule-host').querySelectorAll('.mesh2-target').length===2;
const q24Input=get('manual-target-rows').querySelector('input');if(q24Input){q24Input.focus();q24Input.value='321';q24Input.dispatchEvent(new Event('input'))}
ui.render({...p,run_id:'r2',snapshot_run_id:'r2'},{run_id:'r2',mode:'active_session',freshness:'recent_acquisition'});ui.setTargets(q24Book,q24Identity('r2'));
const q24Draft=get('manual-target-rows').querySelector('input')===q24Input&&document.activeElement===q24Input&&q24Input.value==='321';
ui.setTargets({...q24Book,revision:'q24-other'},q24Identity('r2'));
const q24Stale=get('manual-target-rows').querySelector('input')?.value==='321'&&get('manual-rule-save')?.disabled;
get('manual-rule-close').click();
const q24Close=!get('manual-rule-dialog').open&&get('manual-targets').contains(get('manual-target-rows'))&&get('manual-target-rows').querySelector('input')?.value==='';
// Reopen on the new revision. Both fields share a single save action.
document.querySelector('[data-mesh-focus="manual-edit-pair"]')?.click();
const q24Fields=[...get('manual-target-rows').querySelectorAll('input')],q24Select=get('manual-target-rows').querySelector('select');
q24Select?.focus();for(let i=0;i<5;i++){ui.setContext({monitor:{active:true,phase:i%2?'collecting':'waiting'}});ui.setTargets({...q24Book,revision:'q24-other'},q24Identity('r2'))}
const q24Focus=q24Select===get('manual-target-rows').querySelector('select')&&document.activeElement===q24Select;
get('manual-rule-x').click();
const q24X=!get('manual-rule-dialog').open;
document.querySelector('[data-mesh-focus="manual-edit-pair"]')?.click();
get('manual-rule-dialog').dispatchEvent(new Event('cancel',{cancelable:true}));
const q24ESC=!get('manual-rule-dialog').open;
ui.setContext(null);
document.querySelector('[data-mesh-focus="manual-edit-pair"]')?.click();
const q24SaveFields=[...get('manual-rule-host').querySelectorAll('input')];
q24SaveFields.forEach((f,i)=>{f.value=String(111+i*111);f.dispatchEvent(new Event('input'))});
const q24Button=get('manual-rule-save'),q24Enabled=!q24Button.disabled;
await q24Button.onclick();
const q24Failed=manualCalls.length===1&&get('manual-rule-dialog').open&&get('manual-rule-status').textContent.includes('fixture write failure')&&q24SaveFields.every((f,i)=>f.value===String(111+i*111));
manualFail=false;await q24Button.onclick();
const q24Saved=manualCalls.length===2&&manualCalls[1].revision==='q24-other'&&manualCalls[1].targets.length===2&&manualCalls[1].targets[0].min_rate_mbps===111&&manualCalls[1].targets[1].min_rate_mbps===222&&get('manual-rule-dialog').open&&q24Button.disabled&&get('manual-rule-status').textContent.includes('Alle Sollvorgaben gespeichert')&&q24SaveFields.every((f,i)=>get('manual-rule-host').querySelectorAll('input')[i]===f);
get('manual-rule-close').click();
const q24Pass=q24Open&&q24Draft&&q24Stale&&q24Close&&q24Focus&&q24X&&q24ESC&&q24Fields.length===2&&q24Enabled&&q24Failed&&q24Saved&&manualCalls.length===2;
document.body.setAttribute('data-q24',[q24Open,q24Draft,q24Stale,q24Close,q24Focus,q24X,q24ESC,q24Enabled,q24Failed,q24Saved].join(','));
ui.setTargets(null,null);ui.backMesh();
const cid='dev-'+'1'.repeat(24),master='dev-'+'a'.repeat(24),ap='dev-'+'b'.repeat(24);
const p2={...p,master_id:master,devices:[{id:master,role:'master'},{id:ap,role:'slave',parent_id:master,parent_evidence:'inferred_unique_shortest_path'}],interfaces:[],links:[{id:'one',medium:'LAN',endpoints:[{device_id:master},{device_id:ap}]}]};
get('mesh2-layout').value='topology';get('mesh2-layout').dispatchEvent(new Event('change'));
ui.render(p2,{run_id:'r',mode:'active_session',freshness:'recent_acquisition'});
const wrow=(id,parent)=>({profile:{master_id:master,client_id:id,name:'Fixture TV '+id.slice(-2),purpose:'streaming'},run_id:'r',band_match:'match',ap_match:'not_configured',observation:{client_id:id,state:'observed',ap_id:parent,medium:'WLAN',band:'5 GHz',fields:[{field:'cur_data_rate_tx',unit:'kbit/s',direction:'ap_to_client',source:'mesh_json',state:'reported',value:'1201000'},{field:'cur_data_rate_rx',unit:'kbit/s',direction:'client_to_ap',source:'mesh_json',state:'reported',value:'650000'}]}});
ui.setWatch({state:'ready',active:true,rows:[wrow(cid,ap),wrow('dev-'+'2'.repeat(24),ap),wrow('dev-'+'3'.repeat(24),ap),wrow('dev-'+'4'.repeat(24),master)]});
const client=document.querySelector('.mesh2-client'),connection=document.querySelector('.mesh2-client-connection');
const cards=[...document.querySelectorAll('.mesh2-node-card,.mesh2-client-card')].map(e=>e.getBoundingClientRect());
const overlap=cards.some((x,i)=>cards.slice(i+1).some(y=>x.left<y.right&&x.right>y.left&&x.top<y.bottom&&x.bottom>y.top));
const labels2=[...document.querySelectorAll('.mesh2-edge-label,.mesh2-client-label')].map(e=>e.getBoundingClientRect());
const labelOverlap=labels2.some((x,i)=>labels2.slice(i+1).some(y=>x.left<y.right&&x.right>y.left&&x.top<y.bottom&&x.bottom>y.top));
const labelCardOverlap=labels2.some(x=>cards.some(y=>x.left<y.right&&x.right>y.left&&x.top<y.bottom&&x.bottom>y.top));
const overlayPass=(size()<=get('mesh2-graph').clientWidth||size()/Number(get('mesh2-graph').querySelector('svg').getAttribute('viewBox').split(' ')[2])>=.649)&&!!client&&!!connection&&!overlap&&!labelOverlap&&!labelCardOverlap&&document.querySelectorAll('.mesh2-client-connection').length===4&&connection.getAttribute('data-ap-id')===ap;
client?.dispatchEvent(new MouseEvent('click',{bubbles:true}));
const q42Client=[...connection.querySelectorAll('[data-metric^="rate-"]')].length===1&&[...connection.querySelectorAll('[data-metric^="rate-"]')].every(e=>e.getAttribute('data-state')==='unknown')&&connection.querySelector('[data-metric="band"]')?.getAttribute('data-state')==='ok'&&connection.querySelector('[data-metric="ap"]')?.getAttribute('data-state')==='unknown';
const clientGraphicPass=document.querySelectorAll('#mesh2-detail .mesh2-connection-detail').length===1&&[...document.querySelectorAll('#mesh2-detail details')].every(e=>!e.open);
const selectedID=client?.getAttribute('data-client-id');
const history={...wrow(selectedID,ap),profile:{...wrow(selectedID,ap).profile,target_id:'b'.repeat(32)},reconnect:{operation_id:'a'.repeat(32),active:false,stage:'verified',at:new Date(Date.now()-120000).toISOString(),before_band:'2.4 GHz',result:{state:'reconnect_loss_return_observed',attempted:true,http_status:200,loss:true,return:true,settings_unchanged:true,after_band:'5 GHz',after_ap:ap}}};
ui.setWatch({state:'ready',active:true,rows:[history]});
const historyBody=document.querySelector('.mesh2-reconnect-history-body'),historyToggle=document.querySelector('[data-reconnect-toggle=true]');
const compactPass=!!historyBody&&!!historyToggle&&historyBody.hidden&&getComputedStyle(historyBody).display==='none'&&historyToggle.getAttribute('aria-expanded')==='false';
historyToggle?.click();
const expandedPass=!!historyBody&&!historyBody.hidden&&getComputedStyle(historyBody).display!=='none'&&historyToggle.getAttribute('aria-expanded')==='true'&&historyBody.textContent.includes('Technische Ausführungsdetails');
historyToggle?.click();
const collapsePass=!!historyBody&&historyBody.hidden&&getComputedStyle(historyBody).display==='none';
async function checkCP11(){
 const dismiss=document.querySelector('[data-reconnect-dismiss=true]');
 const dismissPass=!!dismiss&&dismiss.getAttribute('aria-label')==='Reconnect-Meldung ausblenden';
 dismiss?.click();await Promise.resolve();await Promise.resolve();
 const failedPass=dismissCount===1&&!!document.querySelector('.mesh2-reconnect-history')&&get('mesh2-detail').textContent.includes('konnte nicht dauerhaft ausgeblendet');
 allowDismiss=true;document.querySelector('[data-reconnect-dismiss=true]')?.click();await Promise.resolve();await Promise.resolve();
 const clickPass=dismissCount===2&&dismissRequest?.operation_id===history.reconnect.operation_id&&dismissRequest?.identity?.client_id===selectedID&&dismissRequest?.identity?.master_id===master&&dismissRequest?.target_id===history.profile.target_id&&!document.querySelector('.mesh2-reconnect-history');
 const hiddenPass=ui.evidence().client_overlay.rows[0].reconnect.operation_id===history.reconnect.operation_id;
 const newResult={...history,reconnect:{...history.reconnect,operation_id:'c'.repeat(32)}};
 ui.setWatch({state:'ready',active:true,rows:[newResult]});
 const newPass=!!document.querySelector('.mesh2-reconnect-history');
 ui.setWatch({state:'ready',active:true,rows:[{...newResult,reconnect_dismissed:true}]});
 const persistedPass=!document.querySelector('.mesh2-reconnect-history')&&ui.evidence().client_overlay.rows[0].reconnect.operation_id===newResult.reconnect.operation_id;
 ui.setWatch({state:'ready',active:true,rows:[{...history,reconnect_dismissed:true,reconnect:{...history.reconnect,stage:'uncertain',allowed:true,reason:''}}]});
 const warningPass=!!document.querySelector('.mesh2-reconnect-result')&&!document.querySelector('[data-reconnect-dismiss=true]');
 // Patch: acknowledged return does not change safety status, and full result is
 // available under Historie even after server-side dismissal is read back.
 const returned={...history,reconnect:{...history.reconnect,operation_id:'d'.repeat(32),stage:'uncertain',result:{...history.reconnect.result,dispatch_state:'accepted',settings_state:'unverified',settings_unchanged:false,master_settings_state:'unchanged',source_settings_state:'unverified'}}};
 ui.setWatch({state:'ready',active:true,rows:[returned]});
 const returnButton=document.querySelector('[data-reconnect-dismiss=true]'),returnBefore=!!returnButton&&get('mesh2-detail').textContent.includes('Sicherheitsnachweis unvollständig');
 returnButton?.click();await Promise.resolve();await Promise.resolve();
 const hiddenBeforeOpen=!document.querySelector('.mesh2-reconnect-history')&&!get('mesh2-detail').textContent.includes('Quittiertes Reconnect-Ergebnis')&&!document.querySelector('.mesh2-history-modal');
 const detailRect=get('mesh2-detail').getBoundingClientRect();
 get('mesh2-detail').querySelector('[data-mesh-focus="history-open-reconnect"]')?.click();
 const modal=()=>document.querySelector('.mesh2-history-modal');
 const initial=modal()?.getBoundingClientRect();const noAuto=historyQueries.length===0&&modal()?.open===true&&initial.height<400&&modal()?.textContent.includes('Noch kein Aktionsverlauf geladen');
 modal()?.querySelector('[data-mesh-focus="history-start-reconnect"]')?.click();await Promise.resolve();await Promise.resolve();
 const returnChecks=[hiddenBeforeOpen,noAuto,modal()?.textContent.includes('Historischer Sicherheitsnachweis noch unvollständig'),modal()?.querySelectorAll('.mesh2-history-event').length===1,modal()?.textContent.includes('Reconnect-Diagnose exportieren'),ui.evidence().client_overlay.rows[0].reconnect.stage==='uncertain'];document.body.setAttribute('data-history-contract',JSON.stringify({height:initial?.height,queries:historyQueries.length,checks:returnChecks}));const returnHidden=returnChecks.every(Boolean);
 const duringRect=get('mesh2-detail').getBoundingClientRect();
 const noGrowth=detailRect.width===duringRect.width&&detailRect.height===duringRect.height;
 modal()?.dispatchEvent(new Event('cancel',{cancelable:true}));
 const modalClosed=!modal();historyQueries.length=0;
 const actionLayout=()=>{const group=document.querySelector('.mesh2-client-actions'),head=document.querySelector('.mesh2-client-detail-head'),bs=group?[...group.querySelectorAll('button')]:[];if(bs.length!==2||!head)return false;const a=bs[0].getBoundingClientRect(),b=bs[1].getBoundingClientRect(),h=head.getBoundingClientRect();return bs[0].getAttribute('aria-label')==='Aus Monitoring entfernen'&&bs[1].getAttribute('aria-label')==='Reconnect'&&Math.abs(a.width-b.width)<1&&Math.abs(a.height-b.height)<1&&a.right<b.left&&Math.abs(a.top-b.top)<1&&Math.abs(b.right-h.right)<2};
 const layoutObserved=actionLayout();
 const fallback={...returned,reconnect_dismissed:true,observation:null};
 ui.setWatch({state:'ready',active:true,rows:[fallback]});
 ui.setContext({network:{state:'ready',master_id:master,run_id:'r',rows:[{id:selectedID,name:'Fixture TV same name',profile:fallback.profile,links:[{state:'observed',ap_id:ap,medium:'WLAN',band:'unknown',fields:[]}],reconnect:fallback.reconnect}]}});
 const layoutFallback=actionLayout()&&get('mesh2-detail').textContent.includes('Band unbekannt')&&!document.querySelector('.mesh2-reconnect-history')&&!get('mesh2-detail').textContent.includes('Quittiertes Reconnect-Ergebnis');
 // Export capture: only explicit start requests data. Two identically named
 // clients remain distinguished by exact IDs; absent AP cannot gain a name.
 const second='dev-'+'2'.repeat(24),other={...wrow(second,ap),profile:{...wrow(second,ap).profile,name:'Fixture TV same name'}};
 const first={...returned,profile:{...returned.profile,name:'Fixture TV same name'}};
 ui.setContext(null);ui.setWatch({state:'ready',active:true,rows:[first,other]});
 let captured=null,filename=null;
 const RealBlob=window.Blob,realURL=URL.createObjectURL,realClick=HTMLAnchorElement.prototype.click;
 window.Blob=class{constructor(parts){captured=JSON.parse(parts.join(''))}};URL.createObjectURL=()=> 'blob:fixture';HTMLAnchorElement.prototype.click=function(){filename=this.download};
 const loadExport=async()=>{get('mesh2-detail').querySelector('[data-mesh-focus="history-open-watch"]')?.click();const before=historyQueries.length,picker=modal().querySelector('select');picker.value='6h';picker.dispatchEvent(new Event('change'));if(historyQueries.length!==before)throw Error('history range selection triggered request');const btn=[...modal().querySelectorAll('button')].find(x=>x.textContent==='Auswertung starten');btn?.click();await Promise.resolve();await Promise.resolve();const quality=modal().querySelector('.mesh2-quality-grid'),method=modal().querySelector('.mesh2-history-method'),unknown=[...modal().querySelectorAll('.fmhc-share-track')].find(x=>x.getAttribute('aria-label')==='AP unbekannt');if(!quality||quality.firstElementChild.querySelector('h4')?.textContent!=='AP-Beobachtungen'||method!==method?.parentElement.lastElementChild||method?.open||!unknown||Math.abs(parseFloat(unknown.firstElementChild.style.width)-100/1020)>.001||!modal().querySelector('.fmhc-history-export svg'))throw Error('v0.10.2 quality hierarchy/share/method/toolbar regression');const ex=[...modal().querySelectorAll('button')].find(x=>x.textContent==='JSON exportieren');ex?.click();modal().dispatchEvent(new Event('cancel',{cancelable:true}));return {data:captured,file:filename}};
 const one=await loadExport();
 const firstPass=one.data?.scope?.client_id===selectedID&&one.data?.identity_context?.subject?.display_name==='Fixture TV same name'&&one.data?.identity_context?.devices?.find(d=>d.id===ap)?.alias==='Fixture AP alias'&&one.data?.identity_context?.devices?.find(d=>d.id==='dev-'+'9'.repeat(24))?.name_source==='unknown'&&one.data?.identity_context?.devices?.every(d=>d.historical_name===false)&&one.file?.includes('Fixture-TV-same-name');
 get('mesh2-graph').querySelector('.mesh2-client[data-client-id="'+second+'"]')?.dispatchEvent(new MouseEvent('click',{bubbles:true}));
 captured=null;filename=null;const two=await loadExport();
 document.body.setAttribute('data-patch094-export',JSON.stringify({subject:two.data?.identity_context?.subject?.id,file:two.file,queries:historyQueries.map(v=>v.q.identity?.client_id)}));
 const secondPass=two.data?.identity_context?.subject?.id===second&&two.file!==one.file&&historyQueries.length===2&&historyQueries[0].q.identity.client_id===selectedID&&historyQueries[1].q.identity.client_id===second;
 window.Blob=RealBlob;URL.createObjectURL=realURL;HTMLAnchorElement.prototype.click=realClick;
 const patchPass=returnBefore&&returnHidden&&noGrowth&&modalClosed&&layoutObserved&&layoutFallback&&firstPass&&secondPass;
 document.body.setAttribute('data-patch094',[returnBefore,returnHidden,layoutObserved,layoutFallback,firstPass,secondPass].join(','));
 ui.setContext(null);ui.backMesh();
 get('mesh2-show-clients').checked=false;get('mesh2-show-clients').dispatchEvent(new Event('change'));
 const pass=patchPass&&q42Client&&q24Pass&&basePass&&overlayPass&&clientGraphicPass&&compactPass&&expandedPass&&collapsePass&&dismissPass&&failedPass&&clickPass&&hiddenPass&&newPass&&persistedPass&&warningPass&&!document.querySelector('.mesh2-client')&&document.querySelectorAll('.mesh2-device').length===2;
 // FMHC-42: four depths, duplicate band instances, LAN, unbound evidence,
 // direct master clients and 24+ clients; no inferred edge for unknown paths.
 const ap2='dev-'+'c'.repeat(24),deep='dev-'+'d'.repeat(24),sibling='dev-'+'e'.repeat(24),orphan='dev-'+'f'.repeat(24);
 const devs=[{id:master,role:'master'},...[[ap,master],[ap2,ap],[deep,ap2],[sibling,master]].map(([id,parent_id])=>({id,role:'slave',parent_id,parent_evidence:'inferred_unique_shortest_path'})),{id:orphan,role:'slave',parent_evidence:'unknown'}];
 const ifs=[],ls=[],series=[],values={};
 function addLink(id,a,b,band){
  const medium=band==='LAN'?'LAN':'WLAN',endpoints=[a,b].map((device_id,i)=>({device_id,interface_id:id+'-'+i}));
  if(medium==='WLAN')for(const e of endpoints)ifs.push({id:e.interface_id,device_id:e.device_id,band,channel_context:'valid'});
  ls.push({id,medium,endpoints});
  return ls[ls.length-1];
 }
 const dual=addLink('dual2',master,ap,'2.4 GHz');
 const target=addLink('dual5',master,ap,'5 GHz');
 addLink('dual5b',master,ap,'5 GHz');addLink('dual6',master,ap,'6 GHz');
 addLink('cascadeLAN',ap,ap2,'LAN');addLink('deep5',ap2,deep,'5 GHz');
 addLink('side',master,sibling,'LAN');addLink('nonparent',ap,sibling,'5 GHz');addLink('unbound',ap2,orphan,'2.4 GHz');
 function rate(l,dir,value){const id=l.id+'-rate'+dir;series.push({id,scope:'directed_link',scope_id:l.id,metric:'link_rate',unit:'kbit/s',from_device_id:l.endpoints[dir].device_id,to_device_id:l.endpoints[1-dir].device_id,master_id:master});values[id]=value}
 rate(dual,0,0);rate(target,0,500000);rate(target,1,100000);
 const now='2026-12-17T12:00:00Z',p3={...p2,run_id:'r3',snapshot_run_id:'r3',acquired_at:now,devices:devs,interfaces:ifs,links:ls,series,frames:[{run_id:'r3',available:true,master_id:master,values,at:now}]},h3={run_id:'r3',mode:'active_session',freshness:'recent_acquisition'};
 const ident={master_id:master,snapshot_run_id:'r3',rows:devs.map(d=>({id:d.id,qualified:true,present:true,can_edit:true,evidence:'reported_mac'}))};
 const rule={state:'ready',revision:'q42',entries:[{master_id:master,link_id:target.id,band:'5 GHz',peers:[master,ap].sort(),min_rate_mbps:400,peer_width_mhz:80}],can_edit:true};
 const rows=Array.from({length:25},(_,i)=>{const id='dev-'+(i+1).toString(16).padStart(24,'0'),r=wrow(id,i>=22?'dev-'+'0'.repeat(24):i%3===0?master:i%3===1?ap:deep);return {...r,run_id:'r3',profile:{...r.profile,name:'Fixture Client '+String(i).padStart(2,'0')},band_match:i===0?'requirement_deviation':i===1?'not_configured':'match',ap_match:i===0?'preference_deviation':'not_configured'}});
 rows[2].observation.fields=[{field:'max_data_rate_tx',unit:'kbit/s',direction:'ap_to_client',source:'mesh_json',state:'reported',value:'999000'}];
 get('mesh2-layout').value='topology';get('mesh2-layout').dispatchEvent(new Event('change'));
 ui.render(p3,h3);ui.setTargets(rule,ident);ui.setWatch({state:'ready',active:true,rows});
 const widthLeft={id:'width-q42',metric:'peer_channel_width',scope:'peer',scope_id:target.id,device_id:master,peer_id:ap,band:'5 GHz',direction:'query_side',unit:'MHz',source:'tr064/GetSpecificAssociatedDeviceInfo',state:'verified_read',value:'80'};
 ui.collector({schema_version:1,master_id:master,run_id:'r3',acquired_at:now,peer_state:'partial',rows:[widthLeft]},{run_kind:'mesh_telemetry',run_id:'r3'});
 get('mesh2-show-clients').checked=true;get('mesh2-show-clients').dispatchEvent(new Event('change'));
 const map=get('mesh2-graph'),g=()=>map.querySelector('svg');
 const primary=()=>[...g().querySelectorAll('.mesh2-pair')].find(e=>e.getAttribute('aria-label').includes('Instanz 2'));
 const metricStates=(pair,key)=>[...pair.querySelectorAll('[data-metric="'+key+'"]')].map(e=>[e.textContent,e.getAttribute('data-state')]);
 const evaluation=ui.evidence().link_evaluations[ls.indexOf(target)];
 if(evaluation.observation_state!=='ok'||evaluation.checks.filter(c=>c.expected!=null).length!==2||evaluation.checks.filter(c=>c.expected!=null).some(c=>c.status!=='ok'))throw Error('Mesh direction regression: '+JSON.stringify(evaluation));
 const compactPair=primary(),compactHeight=Number(compactPair.querySelector('.mesh2-edge-label').getAttribute('height'));
 const q42Compact=compactPair.getAttribute('aria-expanded')==='false'&&metricStates(compactPair,'width-left').length===0&&metricStates(compactPair,'rate-forward').length===1&&metricStates(compactPair,'rate-forward')[0][0].includes('—')&&metricStates(compactPair,'rate-reverse').length===0&&compactHeight<=50&&compactPair.textContent.includes("80 MHz");
 compactPair.dispatchEvent(new MouseEvent('click',{bubbles:true}));
 const details=()=>get('mesh2-detail');
 const lanes=()=>[...details().querySelectorAll('.mesh2-connection-lane')];
 const q42Expanded=get('mesh2-overview').hidden&&!details().hidden&&lanes().length===4&&details().querySelectorAll('.mesh2-connection-detail').length===1;
 const criteria=lanes().some(n=>n.textContent.includes('0 Mbit/s'))&&lanes().some(n=>n.textContent.includes('500 Mbit/s'))&&lanes().some(n=>n.textContent.includes('6 GHz'))&&ui.evidence().link_evaluations[ls.indexOf(target)].checks.some(c=>c.actual===80&&c.expected===80);
 ui.setTargets({...rule,revision:'q42-poll'},ident);
 const q42Persist=get('mesh2-overview').hidden&&lanes().length===4;
 ui.backMesh();
 const disclose=()=>[...g().querySelectorAll('[data-mesh-focus]')].find(e=>e.getAttribute('data-mesh-focus')==='map-action|pair-disclosure|'+primary().getAttribute('data-mesh-focus').slice(5));
 const pencil=()=>g().querySelector('[data-mesh-focus^="map-action|pair-edit|"]');
 const noCollapsedPencil=!pencil();
 disclose()?.dispatchEvent(new MouseEvent('click',{bubbles:true}));
 const separateDisclosure=!get('mesh2-overview').hidden&&primary().getAttribute('aria-expanded')==='true'&&!!pencil();
 disclose()?.dispatchEvent(new MouseEvent('click',{bubbles:true}));
 const q42Collapse=noCollapsedPencil&&separateDisclosure&&!pencil()&&!get('mesh2-overview').hidden&&details().hidden&&metricStates(primary(),'width-left').length===0&&Number(primary().querySelector('.mesh2-edge-label').getAttribute('height'))===compactHeight;
 ui.collector({schema_version:1,master_id:master,run_id:'r3',acquired_at:now,peer_state:'partial',rows:[{...widthLeft,value:'40'}]},{run_kind:'mesh_telemetry',run_id:'r3'});
 const warning=primary().querySelector('.mesh2-hidden-detail-warning'),heading=primary().querySelector('.mesh2-link-heading');
 const q42HiddenWarning=warning?.getAttribute('data-state')==='alert'&&heading?.classList.contains('mesh2-link-heading')&&heading.getBoundingClientRect().right<=warning.getBoundingClientRect().left+.1&&metricStates(primary(),'width-left').length===0;
 primary().focus();primary().dispatchEvent(new KeyboardEvent('keydown',{key:'Enter',bubbles:true}));
 const q42Keyboard=get('mesh2-overview').hidden&&details().textContent.includes('Ist 40 MHz / Soll 80 MHz')&&document.activeElement===details();
 details().querySelector('[data-mesh-focus="back-mesh"]').click();
 const q42KeyboardCollapse=!get('mesh2-overview').hidden&&document.activeElement===primary();
 ui.collector({schema_version:1,master_id:master,run_id:'r3',acquired_at:now,peer_state:'partial',rows:[widthLeft]},{run_kind:'mesh_telemetry',run_id:'r3'});
 const nonparent=[...g().querySelectorAll('.mesh2-pair[data-hierarchy=unbound]')],rooted=[...g().querySelectorAll('.mesh2-pair[data-hierarchy=rooted]')];
 const hierarchy=nonparent.length===2&&nonparent.every(e=>!e.querySelector('.mesh2-edge-line'))&&rooted.length===4&&g().querySelectorAll('.mesh2-client').length===25&&g().querySelectorAll('.mesh2-client-connection').length===22;
 const orthogonal=[...g().querySelectorAll('.mesh2-edge-line,.mesh2-client-edge')].every(e=>/^M [\d.]+ [\d.]+ H [\d.]+ V [\d.]+ H [\d.]+$/.test(e.getAttribute('d')));
 const allRects=[...g().querySelectorAll('.mesh2-node-card,.mesh2-client-card,.mesh2-edge-label,.mesh2-client-label')].map(e=>e.getBoundingClientRect());
 const noOverlap=allRects.every((r,i)=>allRects.slice(i+1).every(s=>r.right<=s.left+.1||s.right<=r.left+.1||r.bottom<=s.top+.1||s.bottom<=r.top+.1));
 const allGeometry=hierarchy&&orthogonal&&noOverlap&&map.scrollHeight<=map.clientHeight+1&&map.clientHeight>=g().getBoundingClientRect().height-1;
 const rightCards=[...g().querySelectorAll('.mesh2-client[data-assignment=unknown] .mesh2-client-card')].map(e=>e.getBoundingClientRect());
 const assigned=[...g().querySelectorAll('.mesh2-node-card,.mesh2-client[data-assignment=observed] .mesh2-client-card')].map(e=>e.getBoundingClientRect());
 const q42Right=rightCards.length===3&&rightCards.every((r,i)=>assigned.every(a=>r.left>a.right)&&r.left===rightCards[0].left&&(i===0||r.top>rightCards[i-1].bottom))&&rightCards[0].top<Math.min(...assigned.map(r=>r.top))+80&&g().querySelectorAll('.mesh2-unbound-column').length===1;
 const c0=()=>g().querySelector('.mesh2-client-connection[data-client-id="'+rows[0].profile.client_id+'"]');
 const c2=()=>g().querySelector('.mesh2-client-connection[data-client-id="'+rows[2].profile.client_id+'"]');
 const clientCriteria=c0().querySelector('[data-metric=band]').getAttribute('data-state')==='alert'&&c0().querySelector('[data-metric=ap]').getAttribute('data-state')==='watch'&&[...c0().querySelectorAll('[data-metric^=rate-]')].every(e=>e.getAttribute('data-state')==='unknown')&&[...c2().querySelectorAll('[data-metric^=rate-]')].every(e=>e.textContent.includes('—')&&!e.textContent.includes('999'));
 const clientCompact=c0().getAttribute('aria-expanded')==='false'&&Number(c0().querySelector('.mesh2-client-label').getAttribute('height'))<52;
 c0().dispatchEvent(new MouseEvent('click',{bubbles:true}));
 const clientExpanded=get('mesh2-overview').hidden&&!details().hidden&&lanes().length===1&&ui.evidence().ui.selection.type==='client-link';
 const focusId=rows[0].profile.client_id;
 const moved={...rows[0],observation:{...rows[0].observation,ap_id:ap2}};
 ui.setWatch({state:'ready',active:true,rows:[moved,...rows.slice(1)]});
 const fixedLink=details().textContent.includes('Aktuell nicht beobachtet');
 ui.backMesh();
 const q42ClientDisclosure=clientCompact&&clientExpanded&&fixedLink&&c0().getAttribute('aria-expanded')==='false';
 g().querySelector('.mesh2-client[data-client-id="'+focusId+'"]').dispatchEvent(new MouseEvent('click',{bubbles:true}));
 ui.setWatch({state:'ready',active:true,rows});
 ui.setWatch({state:'ready',active:true,rows:[moved,...rows.slice(1)]});
 const roam=details().textContent.includes(ap2)&&ui.evidence().ui.selection.id===focusId;
 ui.backMesh();
 ui.collector({schema_version:1,master_id:master,run_id:'r3',acquired_at:now,peer_state:'complete',rows:[widthLeft,{...widthLeft,id:'width-q42-r',device_id:ap,peer_id:master,value:'40'}]},{run_kind:'mesh_telemetry',run_id:'r3'});
 primary().dispatchEvent(new MouseEvent('click',{bubbles:true}));
 const widthChecks=ui.evidence().link_evaluations[ls.indexOf(target)].checks.filter(c=>c.unit==='MHz');
 // Different verified query sides are preserved; only the rooted Mesh direction is normative.
 const conflict=widthChecks.length===2&&widthChecks.every(c=>c.sideDisagreement)&&widthChecks[0].actual===80&&widthChecks[0].expected===80&&widthChecks[0].status==='ok'&&!widthChecks[0].conflict&&widthChecks[1].actual===40&&widthChecks[1].expected===null&&widthChecks[1].informational&&widthChecks[1].status==='unknown';
 ui.backMesh();
 g().querySelector('.mesh2-client[data-client-id="'+focusId+'"]').dispatchEvent(new MouseEvent('click',{bubbles:true}));
 ui.render(p3,{...h3,mode:'historical',freshness:'stale'});
 const stale=details().textContent.includes('Historischer / pausierter Abruf')&&ui.evidence().ui.selection.id===focusId;
 ui.backMesh();
 map.style.width='360px';window.dispatchEvent(new Event('resize'));
 get('mesh2-layout').value='auto';get('mesh2-layout').dispatchEvent(new Event('change'));
 const narrow=!!map.querySelector('.mesh2-compact-tree')&&map.scrollWidth<=map.clientWidth+1&&map.querySelectorAll('.mesh2-compact-width').length===0&&[...map.querySelectorAll('.mesh2-compact-client-link')].every(e=>e.querySelector('svg')&&e.parentNode.classList.contains('mesh2-compact-card'));
 get('mesh2-layout').value='topology';get('mesh2-layout').dispatchEvent(new Event('change'));map.style.width='700px';window.dispatchEvent(new Event('resize'));
 get('mesh2-show-clients').checked=false;get('mesh2-show-clients').dispatchEvent(new Event('change'));
 const hidden=g().querySelectorAll('.mesh2-client').length===0&&g().querySelectorAll('.mesh2-device').length===devs.length;
 // Qualified two-band sum only; reverse is deliberately different.
 const p4={...p3,links:[dual,target],series:[...series,{id:'dual2-rate1',scope:'directed_link',scope_id:dual.id,metric:'link_rate',unit:'kbit/s',from_device_id:ap,to_device_id:master,master_id:master}],frames:[{run_id:'r3',available:true,master_id:master,values:{...values,'dual2-rate0':172000,'dual2-rate1':999000,'dual5-rate0':576000},at:now}]};
 ui.render(p4,h3);ui.setTargets({state:'ready',revision:'sum',entries:[],can_edit:true},ident);
 const sumPair=()=>g().querySelector('.mesh2-pair');
 const sumText=()=>metricStates(sumPair(),'rate-forward')[0]?.[0]||'';
 const q42Sum=sumText().includes('748 Mbit/s')&&!sumText().includes('1.099')&&metricStates(sumPair(),'rate-reverse').length===0&&sumPair().textContent.includes('2,4 / 5 GHz');
 const q42NoSummary=get('mesh2-summary').children.length===0&&getComputedStyle(get('mesh2-summary')).display==='none';
 const sw=get('mesh2-show-clients'),track=document.querySelector('.mesh2-switch-track'),toggleLabel=sw.closest('label');
 const toolbar=toggleLabel.closest('.mesh2-map-heading'),zoomTools=document.querySelector('.mesh2-overview-tools');
 const controlRow=zoomTools.closest('.mesh2-map-meta'),legendButton=get('mesh2-legend-toggle');
 const responsiveToolbar=!!controlRow&&controlRow.contains(legendButton)&&[1050,320].every(w=>{
   toolbar.style.width=w+'px';controlRow.style.width=w+'px';
   const legendVisible=legendButton.getClientRects().length?legendButton:get('mesh2-legend');
   const rects=[legendVisible,zoomTools].map(e=>e.getBoundingClientRect());
   return toolbar.scrollWidth<=w+1&&controlRow.scrollWidth<=w+1&&(w<1000||rects[0].right<=rects[1].left+1&&Math.abs(rects[0].top-rects[1].top)<2);
 });
 toolbar.style.width='';if(controlRow)controlRow.style.width='';
 const q42Toolbar=responsiveToolbar&&document.querySelectorAll('.mesh2-map-heading h2').length===1&&get('mesh2-heading').textContent==='Mesh-Übersicht'&&!document.querySelector('.mesh2-map-heading .eyebrow')&&!!document.querySelector('.mesh2-map-timing #mesh2-cycle-progress')&&!!document.querySelector('.mesh2-actions #monitor-action')&&!document.querySelector('.mesh2-actions #managed-telemetry')&&!!document.querySelector('.mesh2-shared .mesh2-map-timing #mesh2-last-read')&&!!document.querySelector('.mesh2-shared .mesh2-map-timing #mesh2-next-read')&&sw.getAttribute('role')==='switch'&&track.textContent==='01'&&!!document.querySelector('.mesh2-overview-tools #mesh2-zoom-reset')&&document.querySelectorAll('.mesh2-actions button').length===3;
 toggleLabel.click();const q42SwitchOn=sw.checked&&getComputedStyle(track).backgroundColor!=='';
 toggleLabel.click();const q42SwitchOff=!sw.checked;
 sumPair().dispatchEvent(new MouseEvent('click',{bubbles:true}));
 const sumExpanded=lanes();
 const q42SumExpanded=sumExpanded.length===2&&sumExpanded.some(n=>n.textContent.includes('172 Mbit/s'))&&sumExpanded.some(n=>n.textContent.includes('576 Mbit/s'));
 ui.backMesh();
 // CP10: history-window truncation is not missing snapshot evidence.
 const latest={...p4.frames[0],values:{...p4.frames[0].values,'dual2-rate0':309700,'dual5-rate0':288200}};
 const old={...latest,run_id:'r2',at:'2026-12-17T11:00:00Z',values:{...latest.values,'dual2-rate0':999000,'dual5-rate0':888000}};
 const native={...p4,truncated:true,series_limited:false,frames:[old,latest]};
 const sumRule={state:'ready',revision:'native-sum',entries:[dual,target].map(l=>({master_id:master,link_id:l.id,band:l.id===dual.id?'2.4 GHz':'5 GHz',peers:[master,ap].sort(),min_rate_mbps:l.id===dual.id?1:270}))};
 ui.render(native,h3,'native-history-window');ui.setTargets(sumRule,ident);
 const exactSum=()=>ui.evidence().logical_pairs[0].rates[0].sum_mbps;
 const q42NativeSum=sumText().includes('598 Mbit/s')&&metricStates(sumPair(),'rate-forward')[0][1]==='ok'&&exactSum()===597.9;
 ui.render({...native,truncated:false},h3,'same-frame-unlimited');
 const q42WindowInvariant=sumText().includes('598 Mbit/s')&&exactSum()===597.9;
 sumPair().dispatchEvent(new MouseEvent('click',{bubbles:true}));
 const nativeExpanded=lanes();
 const q42NativeExpanded=nativeExpanded.length===2&&nativeExpanded.some(n=>n.textContent.includes('309,7 Mbit/s'))&&nativeExpanded.some(n=>n.textContent.includes('288,2 Mbit/s'));
 ui.backMesh();
 const roundFrame={...latest,values:{...latest.values,'dual2-rate0':309400,'dual5-rate0':288400}};
 ui.render({...native,frames:[old,roundFrame]},h3,'round-after-addition');
 const q42RoundAfterSum=sumText().includes('598 Mbit/s')&&exactSum()===597.8;
 const missing={...latest,values:{...latest.values}};delete missing.values['dual5-rate0'];
 ui.render({...native,frames:[old,missing]},h3,'missing-latest');
 const q42NoBackfill=sumText().includes('—')&&exactSum()===null;
 ui.render({...native,frames:[old,latest,latest]},h3,'duplicate-frame');
 const q42DuplicateFrame=sumText().includes('—')&&exactSum()===null;
 ui.render({...native,series_limited:true},h3,'series-limited');
 const q42NoFalseSum=sumText().includes('—')&&exactSum()===null;
 ui.render(native,{...h3,mode:'historical',freshness:'stale'},'historical-snapshot');
 const q42HistoricalSum=sumText().includes('598 Mbit/s')&&metricStates(sumPair(),'rate-forward')[0][1]==='unknown'&&sumText().endsWith('H');
 const q42Chevron=[...g().querySelectorAll('.mesh2-map-chevron')].length>0&&[...g().querySelectorAll('.mesh2-map-chevron')].every(e=>e.tagName.toLowerCase()==='path'&&e.getAttribute('d')&&e.getAttribute('aria-hidden')==='true');
 // CP16: actual overview markup, one legend and visible non-routine context.
 const legend=document.querySelector('.mesh2-map-key'),meta=document.querySelector('.mesh2-map-meta'),grid=legend.querySelector('.mesh2-map-key-grid');
 const cp16Legend=document.querySelectorAll('.mesh2-map-key').length===1&&!document.querySelector('.mesh2-legend')&&[...grid.children].map(n=>n.textContent).join('|')==='✓ Im Soll|! Sollabweichung|× Anforderungsabweichung|— Ohne Soll|? Nicht bewertbar|H Historisch / pausiert'&&legend.textContent.includes('Endgeräte gestrichelt')&&legend.textContent.includes('PHY-Bruttoraten')&&legend.textContent.includes('Klick für Details');
 const cp16Colors=[...grid.children].map(n=>n.getAttribute('data-state')).join(',')==='ok,watch,alert,unknown,unknown,unknown';
 const cp16Stale=get('mesh2-caption').textContent.includes('Historische Topologie')&&getComputedStyle(get('mesh2-caption')).display!=='none';
 ui.render(native,h3,'cp16-live');
 const cp16Routine=get('mesh2-caption').textContent===''&&getComputedStyle(get('mesh2-caption')).display==='none'&&get('mesh2-link-list').textContent.includes('kein Paketpfadnachweis')&&get('mesh2-link-list').textContent.includes('Health nicht qualifiziert')&&get('mesh2-links-extra').open===false;
 get('mesh2-links-extra').open=true;const cp16Details=get('mesh2-link-list').getBoundingClientRect().height>0&&get('mesh2-link-list').textContent.includes('Abruf');get('mesh2-links-extra').open=false;
 const cp16Responsive=[960,620,340].every(w=>{meta.style.width=w+'px';meta.style.maxWidth='100%';const a=legend.getBoundingClientRect(),b=document.querySelector('.mesh2-map-timing').getBoundingClientRect();return (a.right<=b.left+.5||a.bottom<=b.top+.5||b.bottom<=a.top+.5)&&grid.scrollWidth<=grid.clientWidth+1&&meta.scrollWidth<=meta.clientWidth+1});meta.style.width='';
 // FMHC-50: addressable views, identity-based reload/history, no duplicate dashboard.
 const deviceEl=g().querySelector('.mesh2-device[data-mesh-focus="device|'+ap+'"]');
 get('mesh2-network-search').value='persisted search';get('mesh2-network-sort').value='desc';
 get('mesh2-zoom-out').click();const savedZoom=ui.evidence().ui.zoom;
 deviceEl.focus();deviceEl.dispatchEvent(new KeyboardEvent('keydown',{key:'Enter',bubbles:true}));
 const deviceHash=location.hash,routeDevice=deviceHash==='#/dashboard/'+master+'/device/'+ap;
 const routeExclusive=details().hidden===false&&get('mesh2-overview').hidden&&get('dashboard2-expert').hidden&&get('mesh2-last-read').getClientRects().length>0;
 const local=details().querySelector('svg[data-scope="'+ap+'"]');
 const scoped=!!local&&local.querySelectorAll('.mesh2-device').length===2&&local.querySelectorAll('.mesh2-client').length===rows.filter(r=>r.observation.ap_id===ap).length;
 const localFilter=()=>details().querySelector('[data-mesh-focus="local-client-filter"]');
 const localSvg=()=>details().querySelector('svg[data-scope="'+ap+'"]');
 const localButton=k=>details().querySelector('[data-mesh-focus="local-zoom-'+k+'"]');
 const ys=()=>[...localSvg().querySelectorAll('.mesh2-client')].map(e=>Number(e.querySelector('rect').getAttribute('y'))+43).sort((a,b)=>a-b);
 const center=id=>Number(localSvg().querySelector('[data-mesh-focus="device|'+id+'"] rect').getAttribute('y'))+43;
 const y=ys(),localCentered=y.length>1&&center(ap)===(y[0]+y[y.length-1])/2&&center(master)===center(ap);
 const initialWidth=Number(localSvg().getAttribute('width'));localButton('out').click();
 const localManual=Number(localSvg().getAttribute('width'))<initialWidth&&ui.evidence().ui.zoom===savedZoom;
 const manualWidth=Number(localSvg().getAttribute('width'));ui.render(native,h3,'local-update');
 const localRetained=Number(localSvg().getAttribute('width'))===manualWidth&&localFilter().value==='watched';
 localButton('reset').click();const localAuto=localButton('reset').getAttribute('aria-pressed')==='true';
 const localMap=details().querySelector('.mesh2-local-map'),localNoVerticalScroll=getComputedStyle(localMap).maxHeight==='none'&&localMap.scrollHeight<=localMap.clientHeight+1;
 const extraID='dev-'+'9'.repeat(24);ui.setContext({network:{state:'ready',master_id:master,run_id:'r3',rows:[{id:extraID,name:'Additional client',links:[{ap_id:ap,medium:'WLAN',band:'5 GHz',fields:[]}]}]}});
 const localWatched=localSvg().querySelectorAll('.mesh2-client').length===y.length;
 localFilter().value='all';localFilter().dispatchEvent(new Event('change'));
 const localAll=localSvg().querySelectorAll('.mesh2-client').length===y.length+1;
 localFilter().value='none';localFilter().dispatchEvent(new Event('change'));
 const localNone=localSvg().querySelectorAll('.mesh2-client').length===0;
 localFilter().value='watched';localFilter().dispatchEvent(new Event('change'));ui.setContext({});
 const nested=localSvg()?.querySelector('.mesh2-pair');nested?.dispatchEvent(new MouseEvent('click',{bubbles:true}));
 const nestedHash=location.hash,routeNested=nestedHash.includes('/pair/')&&nestedHash!==deviceHash;
 window.history.replaceState(null,'',deviceHash);window.dispatchEvent(new PopStateEvent('popstate'));
 const historyBack=ui.evidence().ui.selection.id===ap&&details().hidden===false;
 window.history.replaceState(null,'',nestedHash);window.dispatchEvent(new PopStateEvent('popstate'));
 const historyForward=ui.evidence().ui.selection.type==='pair';
 ui.render({...native,links:[]},h3,'missing');const missingEntity=details().textContent.includes('Aktuell nicht beobachtet')&&get('mesh2-overview').hidden;
 ui.render(native,h3,'reappeared');const reappeared=lanes().length===2;
 window.history.replaceState(null,'','#/dashboard/invalid');window.dispatchEvent(new PopStateEvent('popstate'));
 const badRoute=details().textContent.includes('Ansicht nicht verfügbar');
 ui.backMesh();
 const retained=(!get('mesh2-overview').hidden&&details().hidden&&get('mesh2-network-search').value==='persisted search'&&get('mesh2-network-sort').value==='desc'&&ui.evidence().ui.zoom===savedZoom);
 const navigation=[routeDevice,routeExclusive,scoped,localCentered,localManual,localRetained,localAuto,localNoVerticalScroll,localWatched,localAll,localNone,routeNested,historyBack,historyForward,missingEntity,reappeared,badRoute,retained];
 document.body.setAttribute('data-fmhc50',navigation.join(','));
 const q42Scale=[...navigation,cp16Legend,cp16Colors,cp16Stale,cp16Routine,cp16Details,cp16Responsive,q42Chevron,criteria,allGeometry,clientCriteria,roam,conflict,stale,narrow,hidden,q42Compact,q42Expanded,q42Persist,q42Collapse,q42Right,q42ClientDisclosure,q42HiddenWarning,q42Keyboard,q42KeyboardCollapse,!g().querySelector('.mesh2-unbound-column'),q42Sum,q42SumExpanded,q42NoFalseSum,q42NoSummary,q42Toolbar,q42SwitchOn,q42SwitchOff,q42NativeSum,q42WindowInvariant,q42NativeExpanded,q42RoundAfterSum,q42NoBackfill,q42DuplicateFrame,q42HistoricalSum];document.body.setAttribute('data-q42-scale',q42Scale.join(','));

 document.body.setAttribute('data-layout',pass&&q42Scale.every(Boolean)?'PASS':'FAIL');document.body.setAttribute('data-q42',[q42Horizontal,q42Client].join(','));
 document.body.setAttribute('data-widths',[a,b,c,r].join(','));
 document.body.setAttribute('data-cp11',[dismissPass,failedPass,clickPass,hiddenPass,newPass,persistedPass,warningPass].join(','));
}
await checkCP11();
})().catch(e=>{document.body.setAttribute('data-error',String(e.stack||e));document.body.setAttribute('data-layout','FAIL')});
"""
        with tempfile.TemporaryDirectory() as d:
            html = pathlib.Path(d) / "layout.html"
            index = (ASSETS / "index.html").read_text(encoding="utf-8")
            start = index.index('<div class="mesh2-shared">')
            end = index.index('<section id="managed-inventory"', start)
            markup = '<meta charset="utf-8"><style>' + css + '</style><body>' + index[start:end].replace('id="mesh2-graph" class="mesh2-map"', 'id="mesh2-graph" class="mesh2-map" style="width:700px"')
            markup += index[index.index('<details id="mesh2-links-extra">'):index.index('<details id="dashboard2-expert">')] + '<div id="dashboard2-expert"></div><div id="manual-target-rows"></div>'
            markup += '<div id="manual-targets"></div><p id="manual-feedback"></p><dialog id="manual-rule-dialog"><div id="manual-rule-host"></div><span id="manual-rule-status"></span><button id="manual-rule-x">X</button><button id="manual-rule-save">Save</button><button id="manual-rule-close">Close</button></dialog>'
            html.write_text(markup + '<script>' + js + '</script><script>' + fixture + '</script></body>', encoding="utf-8")
            output = subprocess.check_output([chrome, "--headless", "--no-sandbox", "--disable-gpu",
                "--no-first-run", "--disable-background-networking", "--user-data-dir=" + d + "/profile",
                "--dump-dom", html.as_uri()], stderr=subprocess.DEVNULL, timeout=30, text=True)
            import re
            self.assertTrue('data-layout="PASS"' in output, 'Browser state: ' + str(re.findall(r'<body[^>]*>', output)[:1]))

    def test_network_inventory_layout(self):
        chrome = next((p for n in ("google-chrome", "chromium", "chromium-browser") if (p := shutil.which(n))), None)
        self.assertIsNotNone(chrome, "Chrome/Chromium required")
        css = (ASSETS / "style.css").read_text()
        js = (ASSETS / "dashboard2.js").read_text()
        index = (ASSETS / "index.html").read_text()
        start = index.index('<section id="mesh2-network"')
        end = index.index('</section>', start) + len('</section>')
        fixture = r"""
const get=id=>document.getElementById(id)||Object.assign(document.body.appendChild(document.createElement('div')),{id});
const node=(tag,text,cls)=>{const n=document.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n};
const svg=(tag,attrs)=>{const n=document.createElementNS('http://www.w3.org/2000/svg',tag);for(const [k,v] of Object.entries(attrs))n.setAttribute(k,v);return n};
try{
 const ui=createDashboard2({get,node,svg,label:(ds,id)=>id,shortName:(p,d)=>d.id,metricName:x=>x.metric,valueText:(m,v)=>String(v),unitText:m=>m.unit,dateText:x=>x||'',reasonText:x=>x||'',linkContext:()=>'',table:()=>node('div'),canRange:()=>false,readRange:()=>Promise.reject(),requestReconnect:()=>Promise.reject()});
 const p={state:'ready',run_id:'r',snapshot_run_id:'r',master_id:'a',devices:[{id:'a',role:'master',model:'Fixture master'}],interfaces:[],links:[],series:[],frames:[]};
 ui.render(p,{run_id:'r',mode:'active_session',freshness:'recent_acquisition'});
 ui.setContext({monitor:{active:true,phase:'waiting',last_run_id:'r'},network:{state:'ready',master_id:'a',run_id:'r',rows:[{id:'c',name:'Fixture client with a very long name',ipv4:'192.168.10.11',links:[{state:'observed',medium:'WLAN',band:'5 GHz',ap_id:'a',fields:[{state:'reported',source:'mesh_json',field:'radio_width',value:'80 MHz'},{state:'reported',source:'mesh_json',field:'rx_rcpi',direction:'client_to_ap',unit:'dBm',value:'-61'}]}],can_enroll:true,reconnect:{allowed:true}},{id:'d',name:'Fixture LAN',links:[],reconnect:{allowed:false,reason:'wlan_required'}}]}});
 const root=get('mesh2-network-rows'),panel=get('mesh2-network'),buttons=[...root.querySelectorAll('.mesh2-network-icon-button')];
 const icons=buttons.length===7&&buttons.every(b=>b.textContent===''&&b.querySelector('svg')&&b.getAttribute('aria-label'));
 const contained=()=>[...panel.querySelectorAll('.mesh2-network-row,.mesh2-network-tools,input,select,.mesh2-network-actions')].every(e=>{const r=e.getBoundingClientRect(),p=panel.getBoundingClientRect();return !e.getClientRects().length||(r.left>=p.left-1&&r.right<=p.right+1)});
 const layout=contained()&&panel.scrollWidth<=panel.clientWidth+1;
 const disabled=root.querySelector('[data-network-focus="d-reconnect-reason"]');disabled.focus();
 const tip=getComputedStyle(disabled.querySelector('.mesh2-network-tooltip')).display==='block';
 root.querySelector('[data-network-focus="c-detail"]').click();
 const details=root.querySelector('.mesh2-network-extra')?.textContent.includes('-61 dBm');
 get('mesh2-network-search').value='192.168.10.11';get('mesh2-network-search').dispatchEvent(new Event('input'));
 const search=get('mesh2-network-count').textContent==='1 von 3 Geräten';
 get('mesh2-network-reset').click();
 const reset=get('mesh2-network-count').textContent==='3 von 3 Geräten'&&get('mesh2-network-search').value==='';
 const groups=[...root.querySelectorAll('.mesh2-network-group-toggle')];
 const grouping=groups.length===2&&groups.every(b=>b.textContent.endsWith('(1)'));
 groups[0].click();const collapse=!root.querySelector('[data-network-focus="c-open"]')&&!!root.querySelector('[data-network-focus="d-open"]');
 get('mesh2-network-search').dispatchEvent(new Event('input'));
 const preserved=root.querySelector('.mesh2-network-group-toggle').getAttribute('aria-expanded')==='false';
 root.querySelector('.mesh2-network-group-toggle').click();
 document.body.setAttribute('data-inventory',[icons,layout,tip,details,search,reset,grouping,collapse,preserved].join(','));
}catch(e){document.body.setAttribute('data-error',String(e))}
"""
        for width in (1120, 420):
            with self.subTest(width=width), tempfile.TemporaryDirectory() as d:
                html = pathlib.Path(d) / "inventory.html"
                html.write_text('<meta charset="utf-8"><style>'+css+'</style><body><main>'+index[start:end]+'</main><script>'+js+'</script><script>'+fixture+'</script></body>', encoding="utf-8")
                output = subprocess.check_output([chrome, "--headless", "--no-sandbox", "--disable-gpu",
                    "--no-first-run", "--disable-background-networking", "--user-data-dir=" + d + "/profile",
                    "--window-size="+str(width)+",900", "--dump-dom", html.as_uri()], stderr=subprocess.DEVNULL, timeout=30, text=True)
                self.assertTrue('data-inventory="true,true,true,true,true,true,true,true,true"' in output, 'Browser state: ' + str(re.findall(r'<body[^>]*>', output)[:1]))

    def test_rule_viewport_scrolled(self):
        chrome = next((p for n in ("google-chrome", "chromium", "chromium-browser") if (p := shutil.which(n))), None)
        self.assertIsNotNone(chrome, "Chrome/Chromium required")
        css = (ASSETS / "style.css").read_text()
        js = (ASSETS / "dashboard2.js").read_text()
        fixture = """
        window.scrollTo(0,600);
        const d=document.getElementById('manual-rule-dialog'),before=scrollY;
        fmhcOpenRuleDialog(d);
        const r=d.getBoundingClientRect(),v=visualViewport;
        const bounds=r.left>=v.offsetLeft && r.right<=v.offsetLeft+v.width+1 && r.top>=v.offsetTop && r.bottom<=v.offsetTop+v.height+1;
        const inner=d.querySelector('.rule-scroll'),footer=d.querySelector('.rule-footer').getBoundingClientRect();
        const locked=document.body.style.position==='fixed' && document.documentElement.style.overflow==='hidden';
        const scrollable=inner.scrollHeight>inner.clientHeight && footer.bottom<=r.bottom;
        d.close();d.fmhcRelease?.();
        document.body.dataset.ruleViewport=[bounds,locked,scrollable,Math.abs(scrollY-before)<2,document.body.style.position!=='fixed'].join(',');
        """
        for width,height in [(420,720),(850,360)]:
            with self.subTest(width=width,height=height), tempfile.TemporaryDirectory() as d:
                html=pathlib.Path(d)/"rule.html"
                html.write_text('<meta charset="utf-8"><style>'+css+'</style><body><div style="height:2500px"></div><dialog class="rule-dialog mesh2-reconnect-modal" id="manual-rule-dialog"><h3>Test</h3><button class="rule-x" autofocus>×</button><div class="rule-scroll"><div style="height:1800px">Long form</div></div><div class="rule-footer"><button>Close</button><button>Save</button></div></dialog><script>'+js+'</script><script>'+fixture+'</script></body>',encoding="utf-8")
                output=subprocess.check_output([chrome,"--headless","--no-sandbox","--disable-gpu","--no-first-run","--user-data-dir="+d+"/profile","--window-size="+str(width)+","+str(height),"--dump-dom",html.as_uri()],stderr=subprocess.DEVNULL,timeout=30,text=True)
                self.assertIn('data-rule-viewport="true,true,true,true,true"',output)

    def test_v0104_analysis_geometry(self):
        chrome = next((p for n in ("google-chrome", "chromium", "chromium-browser") if (p := shutil.which(n))), None)
        self.assertIsNotNone(chrome, "Chrome/Chromium required")
        css = (ASSETS / "style.css").read_text(encoding="utf-8")
        js = (ASSETS / "dashboard2.js").read_text(encoding="utf-8")
        helpers = js[js.index("function fmhcDonutFontSize"):js.index("function fmhcSignalField")]
        fixture = r"""
const card=document.querySelector('.mesh2-compact-card'),actions=card.querySelector('.mesh2-tile-actions'),edge=card.querySelector('.mesh2-compact-client-link');
const a=actions.getBoundingClientRect(),e=edge.getBoundingClientRect(),c=card.getBoundingClientRect();
const geometry=a.bottom>=e.bottom-.5&&e.right<=a.left+.5&&c.height<=100;
const values=['978','1.398','12.450','123.456.789'];
for(const value of values){const donut=document.createElement('div'),label=document.createElement('strong');donut.className='fmhc-ap-donut';label.textContent=value;donut.append(label);document.body.append(donut);
 const size=fmhcDonutFontSize(donut.getBoundingClientRect().width*.56,4,30,n=>{label.style.fontSize=n+'px';const r=label.getBoundingClientRect();return {width:r.width,height:r.height}});label.style.fontSize=size+'px';}
const fit=[...document.querySelectorAll('.fmhc-ap-donut')].every(d=>{const r=d.getBoundingClientRect(),l=d.querySelector('strong').getBoundingClientRect();return Math.hypot(l.width,l.height)<=r.width*.56-8+.25&&Math.abs((l.left+l.right-r.left-r.right)/2)<1&&Math.abs((l.top+l.bottom-r.top-r.bottom)/2)<1});
document.body.setAttribute('data-analysis-geometry',[geometry,fit].join(','));
"""
        markup = '<div class="mesh2-compact-branch" style="width:260px"><div class="mesh2-compact-card"><button class="mesh2-compact-name">Example</button><span class="mesh2-tag">✓</span><div class="mesh2-tile-actions"><button class="mesh2-pencil">A</button><button class="mesh2-compact-toggle">B</button></div><button class="mesh2-compact-client-link">5 GHz <strong>→ 1000</strong></button></div></div>'
        with tempfile.TemporaryDirectory() as d:
            html = pathlib.Path(d) / "analysis.html"
            html.write_text('<meta charset="utf-8"><style>'+css+'</style><body>'+markup+'<script>'+helpers+fixture+'</script></body>',encoding="utf-8")
            for width in (1120,420):
                output = subprocess.check_output([chrome,"--headless","--no-sandbox","--disable-gpu","--no-first-run","--user-data-dir="+d+"/profile","--window-size="+str(width)+",720","--dump-dom",html.as_uri()],stderr=subprocess.DEVNULL,timeout=30,text=True)
                self.assertIn('data-analysis-geometry="true,true"',output)

    def test_header_build_version(self):
        import re
        chrome = next((p for n in ("google-chrome", "chromium", "chromium-browser") if (p := shutil.which(n))), None)
        self.assertIsNotNone(chrome, "Chrome/Chromium required")
        css = (ASSETS / "style.css").read_text(encoding="utf-8")
        index = (ASSETS / "index.html").read_text(encoding="utf-8")
        app = (ASSETS / "app.js").read_text(encoding="utf-8")
        header = re.search(r'<header>.*?</header>', index, re.S)
        self.assertIsNotNone(header, "global header required")
        start = app.index("function renderBuildVersion(")
        end = app.index("let dashboardBuild=", start)
        fixture = r"""
const $=id=>document.getElementById(id);
const header=document.querySelector('header'),version=$('build-version');
renderBuildVersion('0.2.0');
const first=version.textContent==='v0.2.0'&&!version.hidden;
const widths=[1100,620,340,280];
const fits=widths.every(w=>{
 header.style.width=w+'px';
 header.style.padding='12px';
 const h=header.getBoundingClientRect(),v=version.getBoundingClientRect(),p=header.querySelector('#auth-logout').getBoundingClientRect();
 return header.scrollWidth<=header.clientWidth+1&&v.left>=h.left&&v.right<=h.right&&p.right<=h.right&&(v.right<=p.left+.5||v.bottom<=p.top+.5||p.bottom<=v.top+.5);
});
renderBuildVersion('dev');const dev=version.textContent==='dev';
renderBuildVersion('<b>bad</b>');const invalid=version.hidden&&version.textContent===''&&!version.querySelector('b');
document.body.setAttribute('data-header-version',[first,fits,dev,invalid].join(','));
"""
        with tempfile.TemporaryDirectory() as d:
            html = pathlib.Path(d) / "header-version.html"
            html.write_text('<meta charset="utf-8"><style>'+css+'</style><body>'+header.group(0)+'<script>'+app[start:end]+fixture+'</script></body>', encoding="utf-8")
            output = subprocess.check_output([chrome, "--headless", "--no-sandbox", "--disable-gpu",
                "--no-first-run", "--disable-background-networking", "--user-data-dir=" + d + "/profile",
                "--window-size=420,720", "--dump-dom", html.as_uri()], stderr=subprocess.DEVNULL, timeout=30, text=True)
            self.assertIn('data-header-version="true,true,true,true"', output, 'Browser state: ' + str(re.findall(r'<body[^>]*>', output)[:1]))


    def test_watch_removal_dialog(self):
        import re
        chrome = next((p for n in ("google-chrome", "chromium", "chromium-browser") if (p := shutil.which(n))), None)
        self.assertIsNotNone(chrome, "Chrome/Chromium required")
        css = (ASSETS / "style.css").read_text(encoding="utf-8")
        index = (ASSETS / "index.html").read_text(encoding="utf-8")
        app = (ASSETS / "app.js").read_text(encoding="utf-8")
        modal = re.search(r'<dialog id="watch-remove-dialog".*?</dialog>', index, re.S)
        self.assertIsNotNone(modal, "UX-14 application dialog required")
        start = app.index("function watchRemovalProfile(")
        end = app.index("$('watch-add').onclick=", start)
        handlers = app[start:end]
        fixture = r"""
const $=id=>document.getElementById(id);
let watchRemoval=null,watchData={state:'ready',revision:'r1',rows:[]},calls=0,allowed=true,resolver;
const profile={master_id:'m',client_id:'c',target_id:'t',name:'Fixture <b>tablet</b>'};
watchData.rows=[{profile}];
const meshViewSafeRevision=()=> 'scope';
const canRemoveWatchProfile=p=>allowed&&p===profile;
const watchEdit=(id,enabled)=>{if(id.master_id!=='m'||id.client_id!=='c'||enabled!==false)throw Error('wrong scope');calls++;return new Promise(r=>resolver=r)};
window.addEventListener('error',e=>document.body.setAttribute('data-error',e.message));
"""
        checks = r"""
(async()=>{
 const opener=$('opener'),dialog=$('watch-remove-dialog'),submit=$('watch-remove-confirm'),cancel=$('watch-remove-cancel');
 opener.focus();removeWatchProfile(profile);
 const open=dialog.open&&dialog.matches(':modal')&&document.activeElement===cancel&&$('watch-remove-name').textContent===profile.name&&!$('watch-remove-name').querySelector('b');
 const bounds=dialog.getBoundingClientRect(),layout=bounds.width<=innerWidth-16&&bounds.height<=innerHeight&&bounds.width>250;
 dialog.dispatchEvent(new Event('cancel',{cancelable:true}));
 const esc=!dialog.open&&document.activeElement===opener&&calls===0;
 removeWatchProfile(profile);$('watch-remove-x').click();const x=!dialog.open&&calls===0;
 removeWatchProfile(profile);allowed=false;refreshWatchRemoval();const lock=submit.disabled&&dialog.open;allowed=true;refreshWatchRemoval();
 const pending=submit.onclick();const busy=submit.disabled&&cancel.disabled&&$('watch-remove-x').disabled&&dialog.open;
 dialog.dispatchEvent(new Event('cancel',{cancelable:true}));await submit.onclick();const guard=dialog.open&&calls===1;
 $('watch-feedback').textContent='Profiländerung nicht bestätigt: fixture failure';resolver(false);await pending;
 const failed=dialog.open&&$('watch-remove-status').textContent.includes('fixture failure');
 cancel.click();removeWatchProfile(profile);const success=submit.onclick();watchData.rows=[];resolver(true);await success;
 const saved=!dialog.open&&calls===2;
 document.body.setAttribute('data-watch-remove',[open,layout,esc,x,lock,busy,guard,failed,saved].join(','));
})().catch(e=>document.body.setAttribute('data-error',String(e)));
"""
        with tempfile.TemporaryDirectory() as d:
            html = pathlib.Path(d) / "watch-remove.html"
            html.write_text('<meta charset="utf-8"><style>'+css+'</style><body><button id="opener">Open</button><button id="watch-add">Add</button><p id="watch-feedback"></p>'+modal.group(0)+'<script>'+fixture+handlers+checks+'</script></body>', encoding="utf-8")
            output = subprocess.check_output([chrome, "--headless", "--no-sandbox", "--disable-gpu",
                "--no-first-run", "--disable-background-networking", "--user-data-dir=" + d + "/profile",
                "--window-size=420,720", "--dump-dom", html.as_uri()], stderr=subprocess.DEVNULL, timeout=30, text=True)
            self.assertIn('data-watch-remove="true,true,true,true,true,true,true,true,true"', output, 'Browser state: ' + str(re.findall(r'<body[^>]*>', output)[:1]))


if __name__ == "__main__":
    unittest.main()
