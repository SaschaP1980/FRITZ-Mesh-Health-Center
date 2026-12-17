"""Real Chromium dashboard zoom and parallel-band layout contract."""
import pathlib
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
let dismissCount=0,allowDismiss=false,dismissRequest=null,manualCalls=[],manualFail=true;const ui=createDashboard2({get,node,svg,dismissReconnect:async q=>{dismissCount++;dismissRequest=q;if(!allowDismiss)throw Error('fixture save failure');return {dismissed:true,operation_id:q.operation_id}},label:(ds,id)=>id,shortName:(p,d)=>d.id,metricName:x=>x.metric,valueText:(m,v)=>String(v),unitText:m=>m.unit,dateText:x=>x||'',reasonText:x=>x||'',linkContext:()=>'',table:()=>node('div'),canRange:()=>false,readRange:()=>Promise.reject(),canEditManual:()=>true,saveManual:async q=>{manualCalls.push(q);if(manualFail)throw Error('fixture write failure');const v={state:'ready',revision:'q24-saved',entries:q.targets,can_edit:true};ui.setTargets(v,q24Identity(q.snapshot_run_id));return v}});
const p={state:'ready',run_id:'r',snapshot_run_id:'r',master_id:'a',devices:[{id:'a',role:'master',model:'A'},{id:'b',role:'slave',model:'B',parent_id:'a',parent_evidence:'inferred_unique_shortest_path'}],interfaces:[],links:[],series:[],frames:[]};
for(const [i,band] of ['2.4 GHz','5 GHz'].entries()){p.interfaces.push({id:'a'+i,device_id:'a',band,channel_context:'valid'},{id:'b'+i,device_id:'b',band,channel_context:'valid'});p.links.push({id:'l'+i,medium:'WLAN',endpoints:[{device_id:'a',interface_id:'a'+i},{device_id:'b',interface_id:'b'+i}]})}
ui.render(p,{run_id:'r',mode:'active_session',freshness:'recent_acquisition'});
const size=()=>get('mesh2-graph').querySelector('svg').getBoundingClientRect().width;
const baseWidth=Number(get('mesh2-graph').querySelector('svg').getAttribute('viewBox').split(' ')[2]);const a=size();get('mesh2-zoom-out').click();get('mesh2-zoom-out').click();const b=size();for(let i=0;i<6;i++)get('mesh2-zoom-in').click();const c=size();
get('mesh2-zoom-reset').click();const r=size();
const paths=[...document.querySelectorAll('.mesh2-edge-line')], labels=[...document.querySelectorAll('.mesh2-edge-text')].map(e=>e.textContent);
const pair=document.querySelector('.mesh2-pair');if(pair)pair.dispatchEvent(new MouseEvent('click',{bubbles:true}));
const bands=[...document.querySelectorAll('#mesh2-detail [data-mesh-focus]')].filter(e=>e.getAttribute('data-mesh-focus').startsWith('band|'));
const pairGraphicPass=document.querySelectorAll('#mesh2-detail .mesh2-connection-detail').length===1&&[...document.querySelectorAll('#mesh2-detail details')].every(e=>!e.open);
const q42Horizontal=get('mesh2-graph').querySelector('svg').getAttribute('data-layout')==='horizontal'&&paths.every(e=>/^M [\d.]+ [\d.]+ H [\d.]+ V [\d.]+ H [\d.]+$/.test(e.getAttribute('d')))&&[...document.querySelectorAll('.mesh2-node-card')][0].getAttribute('x')!==[...document.querySelectorAll('.mesh2-node-card')][1].getAttribute('x');
const basePass=q42Horizontal&&pairGraphicPass&&a<=get('mesh2-graph').clientWidth&&Math.abs((a-b)/baseWidth-.10)<.005&&Math.abs((c-a)/baseWidth-.20)<.005&&Math.abs(r-a)<=1&&paths.length===1&&labels.some(t=>t.includes('2,4 GHz'))&&labels.some(t=>t.includes('5 GHz'))&&bands.length===2&&bands[0].textContent.includes('2,4 GHz')&&bands[1].textContent.includes('5 GHz');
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
ui.setTargets(null,null);
const cid='dev-'+'1'.repeat(24),master='dev-'+'a'.repeat(24),ap='dev-'+'b'.repeat(24);
const p2={...p,master_id:master,devices:[{id:master,role:'master'},{id:ap,role:'slave',parent_id:master,parent_evidence:'inferred_unique_shortest_path'}],interfaces:[],links:[{id:'one',medium:'LAN',endpoints:[{device_id:master},{device_id:ap}]}]};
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
const q42Client=[...connection.querySelectorAll('[data-metric^="rate-"]')].length===2&&[...connection.querySelectorAll('[data-metric^="rate-"]')].every(e=>e.getAttribute('data-state')==='unknown')&&connection.querySelector('[data-metric="band"]')?.getAttribute('data-state')==='ok'&&connection.querySelector('[data-metric="ap"]')?.getAttribute('data-state')==='unknown';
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
 ui.setWatch({state:'ready',active:true,rows:[{...history,reconnect_dismissed:true,reconnect:{...history.reconnect,stage:'uncertain',allowed:false,reason:'previous_outcome_uncertain'}}]});
 const warningPass=!!document.querySelector('.mesh2-reconnect-result')&&!document.querySelector('[data-reconnect-dismiss=true]');
 get('mesh2-show-clients').checked=false;get('mesh2-show-clients').dispatchEvent(new Event('change'));
 const pass=q42Client&&q24Pass&&basePass&&overlayPass&&clientGraphicPass&&compactPass&&expandedPass&&collapsePass&&dismissPass&&failedPass&&clickPass&&hiddenPass&&newPass&&persistedPass&&warningPass&&!document.querySelector('.mesh2-client')&&document.querySelectorAll('.mesh2-device').length===2;
 document.body.setAttribute('data-layout',pass?'PASS':'FAIL');document.body.setAttribute('data-q42',[q42Horizontal,q42Client].join(','));
 document.body.setAttribute('data-widths',[a,b,c,r].join(','));
 document.body.setAttribute('data-cp11',[dismissPass,failedPass,clickPass,hiddenPass,newPass,persistedPass,warningPass].join(','));
}
await checkCP11();
})().catch(e=>{document.body.setAttribute('data-error',String(e));document.body.setAttribute('data-layout','FAIL')});
"""
        with tempfile.TemporaryDirectory() as d:
            html = pathlib.Path(d) / "layout.html"
            ids = ("mesh2-summary", "mesh2-caption", "mesh2-link-list", "mesh2-issues", "mesh2-detail", "mesh2-zoom-label", "manual-target-rows", "mesh2-export-feedback")
            buttons = ("mesh2-zoom-in", "mesh2-zoom-out", "mesh2-zoom-reset", "mesh2-export")
            markup = '<meta charset="utf-8"><style>' + css + '</style><body><div id="mesh2-graph" class="mesh2-map" style="width:700px"></div>'
            markup += "".join('<div id="' + x + '"></div>' for x in ids)
            markup += "".join('<button id="' + x + '"></button>' for x in buttons)
            markup += '<input type="checkbox" id="mesh2-show-clients" checked><div id="manual-targets"></div><p id="manual-feedback"></p><dialog id="manual-rule-dialog"><div id="manual-rule-host"></div><span id="manual-rule-status"></span><button id="manual-rule-x">X</button><button id="manual-rule-save">Save</button><button id="manual-rule-close">Close</button></dialog>'
            html.write_text(markup + '<script>' + js + '</script><script>' + fixture + '</script></body>', encoding="utf-8")
            output = subprocess.check_output([chrome, "--headless", "--no-sandbox", "--disable-gpu",
                "--no-first-run", "--disable-background-networking", "--user-data-dir=" + d + "/profile",
                "--dump-dom", html.as_uri()], stderr=subprocess.DEVNULL, timeout=30, text=True)
            import re
            self.assertTrue('data-layout="PASS"' in output, 'Browser state: ' + str(re.findall(r'<body[^>]*>', output)[:1]))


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
