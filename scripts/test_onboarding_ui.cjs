'use strict';
// State/handler contract on a minimal synthetic DOM. Not a real browser test.
const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');
const cp53HTML=fs.readFileSync('internal/webui/assets/index.html','utf8');
assert.equal((cp53HTML.match(/id="build-version"/g)||[]).length,1,'FMHC-44: one build version slot');
assert.ok(cp53HTML.slice(cp53HTML.indexOf('<header>'),cp53HTML.indexOf('</header>')).includes('id="build-version"'),'FMHC-44: version in global header');
const cp53Inventory=cp53HTML.slice(cp53HTML.indexOf('<section id="managed-inventory"'),cp53HTML.indexOf('<section id="managed-settings"'));
assert.equal((cp53HTML.match(/id="managed-cards"/g)||[]).length,1,'CP5.3: single device-card instance');
assert.ok(cp53Inventory.includes('id="managed-cards"')&&cp53Inventory.indexOf('id="managed-cards"')<cp53Inventory.indexOf('id="managed-names"'),'CP5.3: device tests must be visible at top of Mesh Management');
// CP16: one status legend, six distinct meanings, no decorative bottom legend.
const cp16Overview=cp53HTML.slice(cp53HTML.indexOf('<section id="mesh2-overview"'),cp53HTML.indexOf('<details id="dashboard2-expert"'));
assert.equal((cp16Overview.match(/class="mesh2-map-key"/g)||[]).length,1,'CP16: exactly one upper legend');
assert.ok(!cp16Overview.includes('class="mesh2-legend"'),'CP16: remove redundant lower legend');
for(const label of ['✓ Im Soll','! Sollabweichung','× Anforderungsabweichung','— Ohne Soll','? Nicht bewertbar','H Historisch / pausiert','Endgeräte gestrichelt','PHY-Bruttoraten','Summe nur bei belegten getrennten Bändern','Klick für Details']){
 assert.ok(cp16Overview.includes(label),'CP16 legend meaning: '+label);
}
const source=fs.readFileSync('internal/webui/assets/dashboard2.js','utf8')+'\n'+fs.readFileSync('internal/webui/assets/app.js','utf8');
class Element {
 constructor(tag){this.tagName=tag;this.textContent='';this.children=[];this.handlers={};this.checked=false;this.disabled=false;this._value='';this.parent=null;this.classes=new Set();this.classList={add:x=>this.classes.add(x),remove:x=>this.classes.delete(x),contains:x=>this.classes.has(x),toggle:(x,v)=>{const on=v===undefined?!this.classes.has(x):v;if(on)this.classes.add(x);else this.classes.delete(x);return on}}}
 append(...nodes){for(const n of nodes){if(n.parent)n.remove();n.parent=this;this.children.push(n)}}
 replaceChildren(...nodes){for(const n of this.children)n.parent=null;this.children=[];if(this.tagName==='select')this._value='0';this.append(...nodes)}
 remove(){if(this.parent){this.parent.children=this.parent.children.filter(x=>x!==this);this.parent=null}}
 get value(){return this._value}
 set value(v){this._value=String(v)}
 get selected(){return this.parent?.value===this.value}
 set selected(v){if(v&&this.parent)this.parent.value=this.value}
 get selectedOptions(){return this.children.filter(n=>n.value===this.value)}
 get lastElementChild(){return this.children.at(-1)}
 get isConnected(){return !!this.parent}
 addEventListener(name,fn){this.handlers[name]=fn}
 querySelectorAll(selector){const tags=selector.split(',');return this.children.flatMap(n=>[...(tags.includes(n.tagName)?[n]:[]),...n.querySelectorAll(selector)])}
 scrollIntoView(){}
 showModal(){this.open=true}
 close(){this.open=false}
 setAttribute(k,v){this[k]=v}
 focus(){}
}
const elements=new Map();
const doc={body:new Element('body'),createElement:tag=>new Element(tag),createElementNS:(_,tag)=>new Element(tag),getElementById:id=>{if(!elements.has(id))elements.set(id,new Element(id.startsWith('vantage-')?'select':'div'));return elements.get(id)}};
const testTimeouts=new Map();let testTimeoutID=0;
const context=vm.createContext({document:doc,URL,TextEncoder,confirm:()=>true,fetch:()=>new Promise(()=>{}),console,testTimeouts,setTimeout(fn,delay){const id=++testTimeoutID;testTimeouts.set(id,{fn,delay});return id},clearTimeout(id){testTimeouts.delete(id)},setInterval(){}});
vm.runInContext(source+`
token='test-token';toggle(false);
const check=(condition,message)=>{if(!condition)throw Error(message)};
 check(fmhcOverallState(['ok','alert','unknown'],true)==='alert','Overall red outranks unknown');
 check(fmhcOverallState(['ok','watch','unknown'],true)==='watch','Overall warning outranks unknown');
 check(fmhcOverallState(['ok','unknown'],true,true)==='ok','Overall unknown individual does not override qualified coverage');
 check(fmhcOverallState(['ok','unknown'],true,false)==='unknown','Overall insufficient infrastructure remains unknown');
 check(fmhcOverallState(['unknown'],true,true)==='unknown','Overall no evaluable components remains unknown');
 check(fmhcOverallState(['alert','unknown'],true,false)==='alert','Known critical deviation survives insufficient coverage');
 check(fmhcOverallState(['none'],true)==='none','Overall no rules');
 check(fmhcOverallState(['ok','none'],true)==='ok','Overall qualified');
 check(fmhcOverallState(['alert'],false)==='historical','Overall never upgrades historical');
 check([-55,-56,-67,-68,-75,-76].map(x=>fmhcSignalLevel(x).name).join('|')==='Ausgezeichnet|Gut|Gut|Mittel|Mittel|Schwach','Historical and live RSSI exact thresholds');
 check(fmhcSignalRange(-72,-60)==='Mittel–Gut'&&fmhcSignalRange(-48,-41)==='Ausgezeichnet'&&fmhcSignalRange(null,-41)==='—','RSSI range labels never invent evidence');
 check(fmhcSignalZones(-100,-30).map(z=>[z.lo,z.hi].join(':')).join('|')==='-100:-75|-75:-67|-67:-55|-55:-30','RSSI zones use exact common axis');
 check(fmhcNetworkConnection({links:[{state:'observed',medium:'WLAN',ap_id:'a',band:'5 GHz'}]},true),'Observed client link');
 check(!fmhcNetworkConnection({links:[{state:'observed',medium:'WLAN',ap_id:'a',band:'5 GHz'}]},false),'Historical link not current');
 check(!fmhcNetworkConnection({links:[{state:'unknown',medium:'WLAN',ap_id:'a'}]},true),'Unknown not connected');
 check(!fmhcNetworkConnection({links:[{state:'observed',medium:'WLAN',ap_id:'a'},{state:'observed',medium:'WLAN',ap_id:'b'}]},true),'Ambiguous not connected');
 renderBuildVersion('0.2.0');check($('build-version').textContent==='v0.2.0'&&!$('build-version').hidden,'FMHC-44 version from supplied build');
 renderBuildVersion('12.3.4');check($('build-version').textContent==='v12.3.4','FMHC-44 not hardcoded');
 renderBuildVersion('dev');check($('build-version').textContent==='dev'&&!$('build-version').hidden,'FMHC-44 dev distinct');
 for(const invalid of [undefined,null,'','evil<img>','v0.2.0']){renderBuildVersion(invalid);check($('build-version').textContent===''&&$('build-version').hidden,'FMHC-44 invalid version hidden');}

 for(const [v,bars] of [[-48,4],[-55,4],[-55.1,3],[-67,3],[-67.1,2],[-75,2],[-75.1,1],[-100,1],[null,0],[NaN,0],[255,0],[-151,0]]){
  const level=fmhcSignalLevel(v);check((level?.bars||0)===bars,'UX-09 exact boundaries '+v);
  const n=fmhcSignal(v);check(n.children[0].querySelectorAll('i').filter(b=>b['data-filled']==='true').length===bars,'UX-09 colored bars');
  check(n.children[1].children.filter(r=>r['data-current']==='true').length===(bars?1:0),'UX-09 tooltip current level');
  n.children[0].onclick();check(n['data-open']==='true','UX-09 tap opens');n.children[0].onclick();check(n['data-open']==='false','UX-09 second tap closes')
 }
 check(fmhcSignalField({field:'rx_rcpi',unit:'dBm',value:'-53',state:'reported',source:'mesh_json'})===-53&&fmhcSignalField({field:'peer_signal_strength_raw',unit:'dBm',value:'-53',state:'verified_read',source:'tr064'})===null,'UX-09 qualified dBm only');
check($('client-refresh').disabled&&$('client-read').disabled,'client reads require managed profile');
check($('ad01-start').disabled&&$('ad01-cancel').disabled&&$('ad01-export').disabled,'AD01 requires managed profile and active selection');
check(ad01Ready({query_ready:true,test_ready:true,medium:'WLAN'})&&!ad01Ready({query_ready:true,test_ready:false,medium:'WLAN'})&&!ad01Ready({query_ready:true,test_ready:true,medium:'LAN'}),'AD01 address and WLAN gate');
const adStats=ad01Stats([{before:{metrics:{ap_to_client_kbit_s:0}},after:{metrics:{ap_to_client_kbit_s:1000}}},{before:{metrics:{}},after:{metrics:{ap_to_client_kbit_s:5000}}}],'ap_to_client_kbit_s');
check(adStats.count===1&&adStats.before===0&&adStats.delta===1000,'AD01 paired values preserve qualified zero, exclude missing values');

const adSeries=(before,after,pre,post,state='complete')=>{
 const start=Date.parse('2026-01-01T00:00:00Z'),sample=(v,n)=>({acquired_at:new Date(start+n*2000).toISOString(),metrics:v===null?{}:{ap_to_client_kbit_s:v,client_to_ap_kbit_s:v===72200?65000:v}});
 return {run_id:'fixture',scope:{id:'fixture',band:'2.4 GHz'},state,started_at:new Date(start).toISOString(),completed_pairs:before.length,mesh_reads:pre.length+post.length+before.length*2,echo_calls:before.length,pre:pre.map((v,i)=>sample(v,i+1)),pairs:before.map((v,i)=>({sequence:i+1,before:sample(v,i*2+3),after:sample(after[i],i*2+4),echo:{outcome:'echo_reply',rtt_ms:5}})),post:post.map((v,i)=>sample(v,before.length*2+3+i))};
};
const adRise=adSeries([1000,72200,1000,...Array(7).fill(72200)],[1000,1000,...Array(8).fill(72200)],[1000,1000],[72200,72200]);
const adText=n=>[n.textContent,...n.children.map(adText)].join(' ');
ad01Render(adRise);
check(ad01Stats(adRise.pairs,'ap_to_client_kbit_s').delta===0&&ad01Stats(adRise.pairs,'client_to_ap_kbit_s').delta===0,'CP6 fixture: paired median zero');
check(adText($('ad01-result')).includes('PHY-Anstieg beobachtet')&&!adText($('ad01-result')).includes('kein Anstieg beobachtet'),'CP6 sustained PHY increase must not be hidden by zero paired median');

const down='ap_to_client_kbit_s',up='client_to_ap_kbit_s';
adRise.pairs[0].after.metrics[up]=65000;
const adDown=ad01SeriesStats(adRise,down),adUp=ad01SeriesStats(adRise,up);
check(adDown.baseline===1000&&adDown.end===72200&&adDown.delta===71200&&adDown.paired.delta===0&&adDown.firstPhase==='2 vorher'&&adDown.firstElapsed===10&&adDown.tailCount===17&&adDown.tailMin===72200&&adDown.tailMax===72200&&adDown.tailSpan===32,'CP6 exact downlink series transition and tail');
check(adUp.baseline===1000&&adUp.end===65000&&adUp.delta===64000&&adUp.paired.delta===0&&adUp.firstPhase==='1 nachher'&&adUp.firstElapsed===8&&adUp.tailCount===17,'CP6 exact uplink series transition');
ad01Render(adRise);
const adRendered=adText($('ad01-result'));
check(adRendered.includes('Passiver Vorlauf')&&adRendered.includes('Passiver Nachlauf')&&adRendered.includes('Median gepaarter Differenzen')&&adRendered.includes('71,2 Mbit/s')&&adRendered.includes('64 Mbit/s')&&adRendered.includes('Erste beobachtete Stichprobe')&&adRendered.includes('Letzte aufeinanderfolgende Stichproben'),'CP6 detailed series summaries render');
const flat=Array(10).fill(1000),zeros=Array(10).fill(0);
const adFlat=ad01SeriesStats(adSeries(flat,flat,[1000,1000],[1000,1000]),down);
check(adFlat.verdict==='kein Anstieg beobachtet'&&adFlat.delta===0&&adFlat.firstElapsed===null&&adFlat.tailCount===0&&adFlat.tailSpan===null,'CP6 flat series no rise');
const adZero=ad01SeriesStats(adSeries(zeros,zeros,[0,0],[0,0]),down);
check(adZero.verdict==='kein Anstieg beobachtet'&&adZero.baseline===0&&adZero.end===0&&adZero.paired.count===10,'CP6 qualified zero remains present');
const adTransient=ad01SeriesStats(adSeries(flat,[72200,...flat.slice(1)],[1000,1000],[1000,1000]),down);
check(adTransient.verdict==='PHY-Anstieg beobachtet'&&adTransient.delta===0&&adTransient.tailCount===0&&adTransient.positive===1,'CP6 transient rise separate from sustained elevation');
const adMissing=adSeries(flat,flat,[1000,1000],[1000,null]);
check(ad01SeriesStats(adMissing,down).verdict==='nicht eindeutig bewertbar'&&ad01SeriesStats(adMissing,down).end===null,'CP6 missing post value not zero or definitive');
const adPartial=adSeries(flat.slice(0,3),flat.slice(0,3),[1000,1000],[],'partial');
check(ad01SeriesStats(adPartial,down).verdict==='nicht eindeutig bewertbar'&&ad01SeriesStats(adPartial,down).paired.count===3,'CP6 partial series retains pairs without verdict');
const adMissingDirection=adSeries(flat,flat,[1000,1000],[1000,1000]);delete adMissingDirection.pairs[4].after.metrics[up];
check(ad01SeriesStats(adMissingDirection,down).verdict==='kein Anstieg beobachtet'&&ad01SeriesStats(adMissingDirection,up).verdict==='nicht eindeutig bewertbar','CP6 direction coverage independent');
const adBadTime=adSeries(flat,Array(10).fill(72200),[1000,1000],[72200,72200]);adBadTime.pairs[0].after.acquired_at='unknown';
check(ad01SeriesStats(adBadTime,down).firstElapsed===null,'CP6 unknown acquisition time never fabricated');


check(clientValue({state:'unknown',unit:'kbit/s'})==='—','missing client telemetry is not zero');
check(clientValue({state:'reported',unit:'kbit/s',value:'585000'})==='585 Mbit/s','client PHY unit conversion');
check(!clientReadReady({query_ready:true,readiness:'ap_binding_missing'}),'CP5.1 structural readiness alone cannot enable read');
check(clientReadReady({query_ready:true,readiness:'eligible_fresh_pinned'})&&!clientReadReady({query_ready:false,readiness:'eligible_bound'}),'CP5.1 exact preflight plus association gate');
check(clientMetricLabel({field:'cur_data_rate_tx'},{medium:'LAN'})==='Aktuelle Linkrate','CP5.1 LAN label is not WLAN PHY');
check(clientValue({state:'reported_unqualified',unit:'kbit/s',value:'0'})==='0 Mbit/s (Rohwert)','CP5.2 preserve raw zero without capacity qualification');
check(clientStepMessage('tls_pin_mismatch')==='Zertifikat-Fingerabdruck stimmt nicht überein','CP5.2 concrete safe failure label');
check(clientReasonLabels.mlo_scope_unqualified.includes('MLO'),'CP5.2 association guard explanation');
const clientFixtureRow={id:'fixture-client',ap_id:'fixture-ap',name:'PRIVATE_CLIENT_NAME',band:'5 GHz',association_id:'fixture-assoc',link_id:'fixture-link'};
clientSnapshot={master_id:'fixture-master',ap_names:{'fixture-ap':'PRIVATE_AP_ALIAS'}};
check(clientAP(clientFixtureRow)==='PRIVATE_AP_ALIAS','CP5.3: current identity alias independent of dashboard revision');
clientSnapshot=null;
const clientFixtureExport=clientExportProjection({master_id:'fixture-master',rows:[clientFixtureRow],selected_scope:{id:'fixture-previous'},ap_names:{'fixture-ap':'PRIVATE_AP_ALIAS'},profile_revision:'PRIVATE_REVISION'},clientFixtureRow);
check(!JSON.stringify(clientFixtureExport).includes('PRIVATE_AP_ALIAS')&&!JSON.stringify(clientFixtureExport).includes('PRIVATE_REVISION'),'CP5.3 local names and revision omitted');
check(clientFixtureExport.selected_scope.id==='fixture-previous'&&clientFixtureExport.view_selection.id==='fixture-client'&&!JSON.stringify(clientFixtureExport).includes('PRIVATE_CLIENT_NAME'),'CP5.1 last requested and current selection distinct and private names omitted');
const master=targetRows()[0];
const masterInputs=master.querySelectorAll('input');
masterInputs[1].value='user';masterInputs[2].value='password';masterInputs[3].value='a'.repeat(64);masterInputs[3].handlers.input();
check(!master.pinReady(),'manual pin requires explicit confirmation');
masterInputs[5].checked=true;masterInputs[5].onchange();
check(master.pinReady(),'confirmed pin');
check(addCandidate({model:'FRITZ!Repeater 6000',address:'10.123.0.2'}),'candidate added');
check(!addCandidate({model:'FRITZ!Repeater 6000',address:'10.123.0.2'}),'duplicate suppressed');
const slave=targetRows()[1];
check(!slave.getTarget().fingerprint&&!slave.getTarget().password,'no auto credential or pin propagation');
$('share-credentials').onclick();
check(slave.getTarget().username==='user'&&slave.getTarget().password==='password'&&!slave.getTarget().fingerprint,'explicit credentials only');
const slaveInputs=slave.querySelectorAll('input');slaveInputs[1].value='override';
$('share-credentials').onclick();check(slave.getTarget().username==='override','individual override retained');
$('vantage-target').value='2';$('vantage-medium').value='LAN';
check(currentConfig().measurement_context.source_target===2,'declared attachment captured');
slaveInputs[0].value='https://10.123.0.3:49443';slaveInputs[0].handlers.input();
check(!slave.getTarget().username&&!slave.getTarget().password&&!slave.getTarget().fingerprint,'target edit invalidates secrets and pin');
check(currentConfig().measurement_context.source_target===0,'target edit invalidates old attachment');
addTarget('http://10.123.0.4:49000');$('share-credentials').onclick();
check(!targetRows()[2].getTarget().password,'HTTP never receives shared credentials');
toggle(false);check(!$('start').disabled,'run ready without ownership checkbox');setBusy(true);check($('start').disabled,'busy prevents discovery');setBusy(false);
check(!currentConfig().targets[1].fingerprint,'no observation trust propagation');
const authCfg=authTestConfig(slave);
check(!currentConfig().confirmed&&!authCfg.confirmed,'config assembly never authorizes a run');
check(authCfg.auth_only&&authCfg.targets.length===1&&authCfg.targets[0].endpoint===slave.getTarget().endpoint&&!authCfg.probe&&authCfg.measurement_context.source_target===0,'targeted auth mode scope');
check(authText({outcome:'auth_digest_rejected',initial_http_status:401,final_http_status:401,retry_attempted:true,scheme:'digest',algorithm:'SHA-256',qop:'auth'}).includes('401 → 401'),'auth diagnostic display');
check(authText({outcome:'read_without_challenge'}).includes('nicht geprüft'),'public read not mislabeled authenticated');
renderHistory2Storage({state:'ready',records:2,bytes:1024,pruned_this_process:0,last_write:'saved'});
$('history2-kind').value='collector';$('history2-window').value='30m';history2Toggle();
check(!$('history2-catalog').disabled&&$('history2-query').disabled,'range source ready but no selected series');
const h2meta={kind:'collector',master_id:'dev-'+'a'.repeat(24),id:'b'.repeat(64),metric:'peer_channel_width',unit:'MHz',scope:'peer',scope_id:'dev-'+'c'.repeat(24),from:'dev-'+'a'.repeat(24),to:'dev-'+'d'.repeat(24)};
history2Render({schema_version:1,request:{kind:'collector',window:'30m'},catalog:[h2meta],scanned:2,unscoped_gaps:0,truncated:true});
history2Toggle();
check(!$('history2-query').disabled&&$('history2-status').textContent.includes('nicht vollständig'),'range partial coverage and selection visible');
history2Render({schema_version:1,request:{kind:'collector',window:'30m',master_id:h2meta.master_id,series_id:h2meta.id},selected:h2meta,scanned:2,unscoped_gaps:0,bucket_seconds:60,buckets:[{segment:1,valid:2,missing:0,categories:{'80':1,'20':1}}],points:[]});
history2Toggle();
check(!$('history2-export').disabled&&$('history2-buckets').children.length===1,'discrete range result rendered and export ready');
history2Reset();check($('history2-export').disabled,'stale range export cleared on selection change');
renderHistory2Storage({state:'ready',records:2,bytes:1024,pruned_this_process:0,archive:{state:'ready',files:1,runs:2,bytes:512}});
$('history2-kind').value='archive_collector';$('history2-window').value='90d';history2Toggle();
check(!$('history2-catalog').disabled&&!$('history2-archive-build').disabled,'archive ready and manual build available');
history2Render({schema_version:1,request:{kind:'archive_collector',window:'90d',master_id:h2meta.master_id,series_id:h2meta.id},selected:h2meta,archived:true,archive_chunks:1,boundary_skipped:1,scanned:2,unscoped_gaps:0,bucket_seconds:3600,buckets:[{segment:1,valid:2,missing:0,categories:{'80':1,'20':1}}],points:[]});
check($('history2-status').textContent.includes('Keine Exaktwerte/Mediane')&&$('history2-status').textContent.includes('Randabschnitte ausgelassen: 1'),'archive limitations visible');
$('history2-kind').value='legacy';history2Reset();check($('history2-window').value==='30d','long window reset on raw source');
historyLong=true;$('history2-window').value='365d';history2Reset();check($('history2-window').value==='365d','OpenWrt long raw window preserved');historyLong=false;
history2Toggle();
check(!$('history2-policy-load').disabled&&$('history2-policy-save').disabled,'policy requires explicit load');
history2PolicyRender({active:{days:30,records:10000,bytes:134217728},next:{days:7,records:5000,bytes:67108864},revision:'a'.repeat(64),restart_required:true});
history2Toggle();
check($('history2-policy-save').disabled&&$('history2-policy-days').value==='7'&&$('history2-policy-status').textContent.includes('Neustart erforderlich'),'active and staged policy distinguished');
$('history2-policy-bytes').value='65';history2Toggle();check(!$('history2-policy-save').disabled&&history2PolicyDirty(),'valid changed retention enabled');
$('history2-policy-bytes').value='65.5';history2Toggle();check($('history2-policy-save').disabled,'fractional MiB blocked');
$('history2-policy-bytes').value='64';history2Toggle();check($('history2-policy-save').disabled&&!history2PolicyDirty(),'reverted retention disabled');
history2Toggle(true);
check($('history2-policy-save').disabled&&!$('history2-policy-load').disabled,'policy write locked, read available while monitoring');
history2Policy=null;history2Toggle();
renderHistory2Storage({state:'blocked',records:2,bytes:1024,pruned_this_process:0,archive:{state:'ready',files:1,runs:2,bytes:512,max_files:1,max_runs:100000,max_bytes:134217728,error:'history_archive_limit'}});
check($('history2-archive-status').textContent.includes('Archivgrenze erreicht'),'archive cap warning visible');
`,context);
assert.equal(elements.get('targets').children.length,3);
const html=fs.readFileSync('internal/webui/assets/index.html','utf8');
assert.doesNotMatch(html, /id="confirm"/);
assert.ok(html.indexOf('id="managed-names"')>html.indexOf('id="managed-inventory"')&&html.indexOf('id="alias-rows"')<html.indexOf('id="managed-device-editor"'));
assert.equal((html.match(/id="alias-rows"/g)||[]).length,1);
assert.equal((html.match(/id="history2-panel"/g)||[]).length,1);
assert.match(html, /id="monitor-interval"[^>]*value="1"/);
assert.match(html, /id="client-telemetry-panel"/);
const cp72Dash=html.slice(html.indexOf('id="managed-dashboard"'),html.indexOf('id="managed-inventory"'));
const cp72Mgmt=html.slice(html.indexOf('id="managed-inventory"'),html.indexOf('id="managed-settings"'));
const cp72Settings=html.slice(html.indexOf('id="managed-settings"'),html.indexOf('id="legacy-intro"'));
for(const id of ['client-telemetry-panel','watch-rows','managed-refresh','managed-discover','managed-extended','managed-setup'])assert.ok(!cp72Dash.includes('id="'+id+'"')&&cp72Mgmt.includes('id="'+id+'"'),id+' belongs to Mesh Management');
for(const id of ['monitor-interval','monitor-probe','monitor-peer-reads','history2-policy-save'])assert.ok(!cp72Dash.includes('id="'+id+'"')&&cp72Settings.includes('id="'+id+'"'),id+' belongs to Settings');
assert.ok(cp72Dash.indexOf('id="mesh2-detail"')<cp72Dash.indexOf('id="mesh2-overview"'));
assert.doesNotMatch(cp72Dash,/<details id="mesh2-links-extra">/);
assert.match(html,/<section id="diagnostic-mesh"[^>]*>[^]*<details id="mesh2-links-extra">/);
assert.doesNotMatch(cp72Dash,/<details id="mesh2-issues-extra">/);
assert.match(html,/<details id="mesh2-issues-extra">/);
const allIDs=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);assert.equal(new Set(allIDs).size,allIDs.length,'CP7.2 no duplicated controls');
assert.match(html, /id="client-refresh"[^>]*disabled/);
assert.match(html, /id="client-read"[^>]*disabled/);
assert.ok(html.indexOf('id="mesh2-overview"')<html.indexOf('id="dashboard2-expert"'),'topology before expert data');
assert.match(html, /<details id="dashboard2-expert">/);
assert.match(html, /<script src="\/dashboard2.js" defer>/);
assert.ok(!html.includes("noch keine Langzeithistorie"),"combined collector hint must not contradict History V2");
(async()=>{
 await vm.runInContext(`(async()=>{
  const check=(v,m)=>{if(!v)throw Error(m)};
  const reply=(data,status=200)=>({ok:status===200,status,json:async()=>data,text:async()=>String(data)});
  const id='a'.repeat(32),old='b'.repeat(32),row=targetRows()[1],inputs=row.querySelectorAll('input');
  const button=row.querySelectorAll('button').find(b=>b.textContent==='Authentifizierung testen');
  const oldReport={report:{run_id:old,completion_status:'complete',devices:[]}};
  fetch=async()=>reply({running:false,run_id:old,result:oldReport});
  await poll();
  inputs[1].value='';inputs[2].value='password';
  let posts=0,modals=0;confirm=()=>{modals++;return false};
  fetch=async()=>{posts++;return reply({},400)};
  await button.onclick();
  check(posts===0&&inputs[2].value==='password','missing credential pair rejected locally and preserved');
  inputs[1].value='user';
  let resolvePoll;
  fetch=(path,options)=>{
   if(path==='/api/status')return new Promise(resolve=>{resolvePoll=resolve});
   check(path==='/api/start','unexpected request');
   const cfg=JSON.parse(options.body);check(cfg.confirmed&&cfg.auth_only&&cfg.targets.length===1&&!cfg.probe,'click authorizes only selected read-only scope');
   posts++;return Promise.resolve(reply({started:true,run_id:id}));
  };
  const stale=poll();
  await button.onclick();
  check(posts===1&&modals===0,'direct auth click without ownership modal');
  check(!inputs[1].value&&!inputs[2].value,'credentials cleared only after accepted start');
  resolvePoll(reply({running:false,run_id:old,result:oldReport}));await stale;
  check($('exports').classList.contains('hidden'),'stale status cannot expose previous export after new start');
  fetch=async()=>reply({running:false,run_id:id,result:{report:{run_id:id,completion_status:'complete',devices:[]}}});
  await poll();
  check(!$('exports').classList.contains('hidden')&&$('result-context').textContent.includes(id),'new correlated result rendered');
  inputs[1].value='user';inputs[2].value='password';
  fetch=async(path)=>path==='/api/start'?reply('target_input_invalid',400):reply({running:false,run_id:id,result:{report:{run_id:id,completion_status:'complete',devices:[]}}});
  await button.onclick();
  check(inputs[1].value==='user'&&inputs[2].value==='password','rejected start preserves credentials');
  check(row.querySelectorAll('div').some(n=>n.textContent.includes('nicht gestartet')),'row-local rejection feedback');
  check($('result-context').textContent.includes('Vorheriger Bericht'),'previous report explicitly identified after rejected start');
  const next='c'.repeat(32);
  let cancelled=false;
  fetch=async(path,options)=>{
   if(path==='/api/start'){
    const cfg=JSON.parse(options.body);check(cfg.confirmed&&!cfg.auth_only&&cfg.targets.length===3,'discovery click authorizes selected list only');
    return reply({started:true,run_id:next});
   }
   if(path==='/api/cancel'){
    check(options.headers['X-FMHC-Run-ID']===next,'cancel bound to current run');
    cancelled=true;return reply({cancel_requested:true});
   }
   check(path==='/api/status','unexpected request during cancellation test');
   return reply(cancelled?{running:false,run_id:next,result:{report:{run_id:next,completion_status:'cancelled',devices:[]}}}:{running:true,run_id:next,progress:{phase:'device_discovery',total:3}});
  };
  await $('start').onclick();
  check(modals===0&&$('exports').classList.contains('hidden')&&!$('cancel').disabled,'discovery direct start and old export hidden');
  await $('cancel').onclick();
  check(cancelled,'cancel invoked');
  await poll();
  check($('run-status').textContent==='cancelled'&&$('cancel').disabled&&$('result-context').textContent.includes(next),'cancelled run result correctly associated');
  inputs[1].value='user';inputs[2].value='password';
  const speed=row.querySelectorAll('button').find(b=>b.textContent==='Durchsatz messen');
  let loadPosts=0;
  confirm=()=>false;
  fetch=async()=>{loadPosts++;throw Error('declined load must not send')};
  await speed.onclick();
  check(loadPosts===0&&inputs[2].value==='password','declined throughput keeps credentials and performs no request');
  confirm=()=>true;
  const loadID='d'.repeat(32);
  fetch=async(path,options)=>{
   if(path==='/api/throughput'){
    const cfg=JSON.parse(options.body);
    check(cfg.throughput_only&&cfg.throughput_confirmed&&cfg.confirmed&&cfg.targets.length===1&&!cfg.probe&&!cfg.auth_only,'separately confirmed single target load');
    loadPosts++;return reply({started:true,run_id:loadID});
   }
   check(path==='/api/status','unexpected load request');
   return reply({running:false,run_id:loadID,result:{report:{run_id:loadID,run_kind:'throughput_test',completion_status:'partial',devices:[],throughput:{outcome:'endpoint_disabled',bytes_written:0,receiver_evidence:'not_tested'}}}});
  };
  await speed.onclick();
  check(loadPosts===1&&$('result-title').textContent==='Begrenzte TCP-Durchsatzmessung','throughput result correlated with correct run');
  check($('throughput-result').children.some(n=>n.textContent.includes('deaktiviert')),'disabled endpoint explained rather than zero throughput');
 })()`,context);
 // Exercise the late classic-script binding after repeated pre-managed calls.
 vm.runInContext(`for(let i=0;i<100000;i++)clientToggle();if(!$('client-read').disabled||!$('client-export').disabled)throw Error('CP5.3 pre-managed controls must remain locked')`,context);
 vm.runInContext(fs.readFileSync('internal/webui/assets/managed.js','utf8'),context);
 await vm.runInContext(`(async()=>{
  const check=(v,m)=>{if(!v)throw Error(m)};
  const reply=(data,status=200)=>({ok:status===200,status,json:async()=>data,text:async()=>String(data)});
  const id='1'.repeat(32),rev='2'.repeat(32),next='3'.repeat(32),fp='a'.repeat(64);
  const dev={id,name:'Wohnzimmer',endpoint:'https://10.123.0.1:49443',fingerprint:fp,mode:'shared',configured:true};
  let view={state:'ready',revision:rev,devices:[dev],common_username:'fixture-user',common_configured:true,probe:true,medium:'LAN',source_id:id};
  let posts=0,gets=0;
  fetch=async(path,options)=>{check(path==='/api/managed'&&options.method==='GET','automatic initialization only local redacted GET');gets++;return reply(view)};
  await initManaged();
  check(gets===1&&meshTab==='dashboard'&&managedActive()&&$('managed-cards').children.length===1,'managed startup loads inventory without discovery');
  check(!$('managed-cards').querySelectorAll('input').length,'visible inventory cards contain no credential fields');
  const cp53Rev=meshView.revision,cp53Master='fixture-master',cp53AP='fixture-ap';
  const cp53Snapshot={schema_version:1,state:'ready',master_id:cp53Master,acquired_at:'2026-01-01T00:00:00Z',selected_state:'not_requested',operations:0,ap_names:{[cp53Master]:'Master Alias',[cp53AP]:'AP Alias'},rows:[{id:'unknown',medium:'unknown',band:'unknown',fields:[]},{id:'r',ap_id:cp53AP,medium:'WLAN',band:'5 GHz',name:'Client',fields:[]},{id:'m',ap_id:cp53Master,medium:'WLAN',band:'2.4 GHz',name:'Other',fields:[]}]};
  clientSnapshot=cp53Snapshot;clientRevision=cp53Rev;
  clientRenderOptions(cp53Snapshot,null);
  const cp53Groups=Array.from($('client-select').children).filter(n=>String(n.tagName).toLowerCase()==='optgroup');
  const cp53Labels=cp53Groups.map(g=>g.label);
  check(JSON.stringify(cp53Labels)===JSON.stringify(['Master Alias · 2,4 GHz','AP Alias · 5 GHz','AP nicht eindeutig']),'CP5.3 master/AP/band groups and unknown last: '+JSON.stringify(cp53Labels));
  check(cp53Groups.map(g=>g.children[0].value).join(',')==='2,1,0','CP5.3 grouped options preserve original row indices');
  check(clientSnapshot===cp53Snapshot,'CP5.3 rendering does not replace snapshot');
  // Explicit idle/available fixture: earlier cases deliberately alter lifecycle state.
  const cp53Previous={credentialProvider,monitorState,stopped};
  renderCredentialProvider({available:true,provider:'fixture'});renderMonitor(null);stopped=false;
  check(managedActive()&&meshView.revision===cp53Rev&&!credentialUnavailable()&&!monitorActive()&&!stopped,'CP5.3 ready render fixture preconditions');
  // Trace the exact Node VM lifecycle without replacing any product guard.
  // Synthetic values only; restore all wrappers before subsequent tests.
  const cp53Trace=[],cp53Fns={clear:clientClear,toggle:clientToggle,detail:clientDetail,options:clientRenderOptions};
  const cp53State=(stage)=>({stage,snapshot:clientSnapshot===cp53Snapshot,hasSnapshot:!!clientSnapshot,revision:clientRevision,profileRevision:meshView.revision,expected:cp53Rev,revisionMatches:meshView.revision===clientRevision,ready:managedActive(),stopped,monitor:monitorActive(),unavailable:credentialUnavailable(),groups:$('client-select').children.length});
  const cp53TraceCall=(stage,fn,args)=>{cp53Trace.push(cp53State(stage+':before'));try{return fn(...args)}finally{cp53Trace.push(cp53State(stage+':after'))}};
  clientClear=function(...args){cp53Trace.push({...cp53State('clear:caller'),stack:new Error().stack});return cp53TraceCall('clear',cp53Fns.clear,args)};
  clientToggle=function(...args){return cp53TraceCall('toggle',cp53Fns.toggle,args)};
  clientDetail=function(...args){return cp53TraceCall('detail',cp53Fns.detail,args)};
  clientRenderOptions=function(...args){return cp53TraceCall('options',cp53Fns.options,args)};
  try{
   cp53Trace.push(cp53State('render:before'));
   clientRender(cp53Snapshot,cp53Rev);
   cp53Trace.push(cp53State('render:after'));
   check(clientSnapshot===cp53Snapshot&&$('client-select').children.length===4,'CP5.3 complete render preserves ready scoped snapshot: '+JSON.stringify(cp53Trace));
  }finally{clientClear=cp53Fns.clear;clientToggle=cp53Fns.toggle;clientDetail=cp53Fns.detail;clientRenderOptions=cp53Fns.options}
  console.log('FMHC_CP53_READY_RENDER_TRACE='+JSON.stringify(cp53Trace));
  clientRender(cp53Snapshot,'stale-revision');
  check(clientSnapshot===null&&$('client-select').children.length===0,'CP5.3 revision guard clears stale snapshot');
  Object.assign(cp53Snapshot.rows[1],{query_ready:true,readiness:'eligible_fresh_pinned',test_ready:true,association_id:'fixture-assoc'});
  clientRender(cp53Snapshot,cp53Rev,{id:'r',ap_id:cp53AP,band:'5 GHz',association_id:'fixture-assoc'});
  ad01Render(adRise);
  const retainedResult=ad01Result,retainedStatus=$('client-status').textContent;
  for(const phase of ['starting','collecting','waiting','stopping']){
    monitorState={active:true,phase};clientToggle();
    check(clientSnapshot===cp53Snapshot&&clientSelected()===cp53Snapshot.rows[1],'HOTFIX: monitoring must retain manual snapshot and selection');
    check(ad01Result===retainedResult&&$('client-status').textContent===retainedStatus,'HOTFIX: historical evidence must survive monitoring');
    check($('client-refresh').disabled&&$('client-read').disabled&&$('ad01-start').disabled,'HOTFIX: active diagnostic requests remain locked');
  }
  monitorState={active:false,phase:'stopped'};clientToggle();
  check(clientSnapshot===cp53Snapshot&&clientSelected()===cp53Snapshot.rows[1]&&ad01Result===retainedResult,'HOTFIX: stopping monitor retains snapshot without scan');
  const cp7Previous={running,busy,startPending,monitorPending,clientPending,watchPending,token};
  running=busy=startPending=monitorPending=clientPending=watchPending=false;token='fixture';
  cp53Snapshot.acquired_at=new Date().toISOString();cp53Snapshot.rows[1].watch_eligible=true;cp53Snapshot.watch_aps={[cp53Master]:'Fixture master model',[cp53AP]:'Fixture AP model'};
  renderWatch({state:'ready',revision:'watch-rev',active:false,rows:[]});
  check(!$('watch-save').disabled&&$('watch-rows').children.length===0,'CP7 default OFF, explicit qualified selection '+JSON.stringify({locked:watchLocked(),conflict:watchDraftConflict,rev:clientRevision,safe:meshViewSafeRevision(),selected:clientSelected()?.id,profile:meshView.revision,ready:managedActive(),stopped,unavailable:credentialUnavailable(),save:$('watch-save').disabled}));
  $('watch-purpose').value='gaming';
  renderWatch({state:'ready',revision:'watch-rev',active:false,rows:[]});
  check($('watch-purpose').value==='gaming','CP7 polling must preserve unsaved profile draft');
  const wProfile={master_id:cp53Master,client_id:'r',name:'Client',purpose:'streaming',bands:['5 GHz'],band_policy:'required',preferred_ap:cp53AP,ap_policy:'preferred'};
  const wRow={profile:wProfile,observation:{state:'observed',ap_id:cp53AP,medium:'WLAN',band:'2.4 GHz',fields:[]},acquired_at:cp53Snapshot.acquired_at,band_match:'requirement_deviation',ap_match:'match'};
  renderWatch({state:'ready',revision:'watch-next',active:false,rows:[wRow]});
  check($('watch-purpose').value==='streaming'&&$('watch-band-5').checked&&$('watch-ap').value===cp53AP,'CP7 reload persisted profile values');
  monitorState={active:true,phase:'waiting'};renderWatch({state:'ready',revision:'watch-next',active:true,rows:[wRow]});
  check($('watch-save').disabled&&$('watch-rows').children.length===1&&clientSnapshot===cp53Snapshot,'CP7 live view independent of retained discovery');
  check(!('watch_aps' in clientExportProjection(cp53Snapshot,cp53Snapshot.rows[1])),'CP7 local AP labels not in anonymized evidence');
  monitorState={active:false,phase:'stopped'};
  wProfile.target_id=meshView.devices[0].id;
  clientClear();renderWatch({state:'ready',revision:'watch-saved',active:false,rows:[wRow]});
  $('watch-rows').querySelectorAll('button').find(n=>n.textContent==='Profil bearbeiten').onclick();
  check(clientSnapshot===null&&!$('watch-save').disabled&&$('watch-purpose').value==='streaming'&&$('watch-ap').value===cp53AP,'CP7.2 edit stored profile without new scan');
  monitorState={active:true,phase:'waiting'};
  renderWatch({state:'ready',revision:'watch-saved',active:true,rows:[wRow]});
  check(!$('watch-save').disabled,'Q24 existing explicit profile editor available during waiting');
  const cp6Alias=aliasData,cp6LastRun=monitorState.last_run_id;
  monitorState.last_run_id='cp6-run';
  aliasData={master_id:cp53Master,profile_revision:meshView.revision,snapshot_run_id:'cp6-run',rows:[{id:cp53AP,present:true,qualified:true,evidence:'reported_mac',name:'AP Ankleide'}]};
  check(fmhcAPAlias(cp53Master,cp53AP)==='AP Ankleide','Qualified alias resolution');
  aliasData.rows[0].model='FRITZ!Repeater 6000';aliasData.rows[0].qualified=false;
  check(fmhcAPAlias(cp53Master,cp53AP,'FRITZ!Repeater 6000')==='AP Ankleide'&&!fmhcAPAlias(cp53Master,cp53AP,'Other model'),'Same topology identity, independent of edit qualification');
  aliasData.rows[0].conflict=true;check(!fmhcAPAlias(cp53Master,cp53AP,'FRITZ!Repeater 6000'),'Conflicting alias rejected');
  aliasData.rows[0].conflict=false;aliasData.rows[0].qualified=true;
  watchToggle();
  const cp6Options=()=>$('watch-ap').children.filter(o=>o.value===cp53AP);
  check(cp6Options().length===1&&cp6Options()[0].textContent.startsWith('AP Ankleide')&&$('watch-ap').value===cp53AP,'FMHC50 CP6 qualified AP replaces historical fallback without duplicate or reselect');
  $('watch-ap').value='';$('watch-ap').onchange();
  aliasData=null;watchToggle();
  check(cp6Options().length===1&&cp6Options()[0].textContent.includes('nicht erneut belegt')&&$('watch-ap').value==='','FMHC50 CP6 historical fallback only when missing, preserve draft');
  aliasData=cp6Alias;monitorState.last_run_id=cp6LastRun;$('watch-ap').value=cp53AP;$('watch-ap').onchange();
  $('watch-purpose').value='gaming';$('watch-purpose').onchange();
  monitorState={active:true,phase:'collecting'};watchToggle();check($('watch-save').disabled&&$('watch-purpose').value==='gaming','Q24 draft retained while collecting');
  monitorState={active:true,phase:'waiting'};renderWatch({state:'ready',revision:'watch-other',active:true,rows:[wRow]});
  check($('watch-save').disabled&&$('watch-purpose').value==='gaming','Q24 stale revision never silently retargets draft');resetWatchDraft();watchToggle();
  check(!$('watch-rows').querySelectorAll('button').find(n=>n.textContent==='Überwachung deaktivieren').disabled,'Q24 live removal must be available at waiting boundary');
  // UX-14: real application handler, existing protected watch endpoint, synthetic DOM.
  const nativeConfirmBefore=confirm;let ux14Native=0,ux14Posts=0,ux14Resolve;
  confirm=()=>{ux14Native++;return false};
  fetch=(path,options)=>{
   check(path==='/api/clients/watch'&&options.method==='POST','UX-14 only existing local watch endpoint');
   const q=JSON.parse(options.body);check(q.confirmed===true&&q.enabled===false&&q.identity.master_id===wProfile.master_id&&q.identity.client_id===wProfile.client_id&&q.revision==='watch-other'&&q.profile_revision===meshView.revision,'UX-14 exact protected removal scope');
   ux14Posts++;return new Promise(resolve=>{ux14Resolve=resolve})
  };
  const ux14Open=()=>$('watch-rows').querySelectorAll('button').find(n=>n.textContent==='Überwachung deaktivieren').onclick();
  const ux14Dialog=$('watch-remove-dialog'),ux14Submit=$('watch-remove-confirm');
  ux14Open();check(ux14Dialog.open&&$('watch-remove-name').textContent===wProfile.name&&ux14Native===0&&ux14Posts===0,'UX-14 app modal before any mutation, not native confirm');
  $('watch-remove-cancel').onclick();check(!ux14Dialog.open&&ux14Posts===0,'UX-14 cancel no mutation');
  ux14Open();$('watch-remove-x').onclick();check(!ux14Dialog.open&&ux14Posts===0,'UX-14 X no mutation');
  ux14Open();let ux14Prevented=false;ux14Dialog.oncancel({preventDefault(){ux14Prevented=true}});check(ux14Prevented&&!ux14Dialog.open&&ux14Posts===0,'UX-14 ESC no mutation');
  ux14Open();monitorState={active:true,phase:'collecting'};watchToggle();
  check(ux14Submit.disabled&&ux14Dialog.open,'UX-14 wait during collection without dismissing dialog');
  await ux14Submit.onclick();check(ux14Posts===0,'UX-14 locked confirmation cannot send');
  monitorState={active:true,phase:'waiting'};watchToggle();check(!ux14Submit.disabled,'UX-14 waiting phase re-enables valid confirmation');
  renderWatch({state:'ready',revision:'watch-drift',active:true,rows:[wRow]});
  check(ux14Submit.disabled&&ux14Dialog.open,'UX-14 stale revision must not silently retarget');
  await ux14Submit.onclick();check(ux14Posts===0,'UX-14 stale confirmation cannot send');
  $('watch-remove-cancel').onclick();renderWatch({state:'ready',revision:'watch-other',active:true,rows:[wRow]});
  ux14Open();const ux14Failed=ux14Submit.onclick();
  check(ux14Posts===1&&ux14Submit.disabled&&$('watch-remove-cancel').disabled&&$('watch-remove-x').disabled&&ux14Dialog.open,'UX-14 pending prevents double submit and misleading cancellation');
  await ux14Submit.onclick();ux14Dialog.oncancel({preventDefault(){}});check(ux14Posts===1&&ux14Dialog.open,'UX-14 pending ESC and second submit blocked');
  ux14Resolve(reply('watch_save_failed',409));await ux14Failed;
  check(ux14Dialog.open&&$('watch-remove-status').textContent.includes('Geschützter Profilspeicher konnte nicht geschrieben werden.')&&watchData.rows.length===1,'UX-14 failed removal remains visible');
  $('watch-remove-cancel').onclick();ux14Open();const ux14Saved=ux14Submit.onclick();
  ux14Resolve(reply({state:'ready',revision:'watch-removed',active:true,rows:[]}));await ux14Saved;
  check(ux14Posts===2&&!ux14Dialog.open&&watchData.rows.length===0&&monitorState.active,'UX-14 closes after readback and retains active session');
  confirm=nativeConfirmBefore;renderWatch({state:'ready',revision:'watch-other',active:true,rows:[wRow]});
  // Open the actual picker while monitoring. No cached candidates may be
  // offered while the explicit read is pending; qualified list is sorted
  // by name and excludes already monitored and duplicate identities.
  let candidateRequests=0,resolveCandidates;
  const freshRows=[
   {...cp53Snapshot.rows[1],id:'z',name:'Zebra',watch_eligible:true},
   {...cp53Snapshot.rows[1],id:'a',name:'Alpha',watch_eligible:true},
   {...cp53Snapshot.rows[1],id:'r',name:'Already watched',watch_eligible:true},
   {...cp53Snapshot.rows[1],id:'duplicate',name:'Duplicate',watch_eligible:true},
   {...cp53Snapshot.rows[1],id:'duplicate',name:'Duplicate 2',watch_eligible:true}
  ];
  fetch=(path,options)=>{
   check(path==='/api/clients/snapshot'&&options.method==='POST'&&JSON.parse(options.body).enrollment===true,'Q24 explicit fresh discovery request');
   candidateRequests++;return new Promise(resolve=>{resolveCandidates=resolve});
  };
  const add= $('watch-add').onclick();
  check(candidateRequests===1&&$('watch-add-dialog').open&&$('watch-add-select').disabled&&$('watch-add-continue').disabled,'Q24 opening live picker starts read, disables stale selection');
  resolveCandidates(reply({...cp53Snapshot,acquired_at:new Date().toISOString(),rows:freshRows,profile_revision:cp53Rev}));
  await add;
  const offered=$('watch-add-select').children.slice(1).map(o=>o.textContent);
  check(offered.length===2&&offered[0].startsWith('Alpha')&&offered[1].startsWith('Zebra'),'Q24 only unmonitored unique devices sorted: '+offered.join('|'));
  $('watch-add-cancel').onclick();
  // CP3 stable network enrollment across completed cycles and real scope conflicts.
  const cp3Row={...freshRows[0],watch_eligible:true},cp3Session='cp3-session',cp3Run='cp3-run';
  const cp3Inventory={state:'ready',master_id:cp53Master,profile_revision:cp53Rev,run_id:cp3Run,acquired_at:new Date().toISOString(),watch_aps:{[cp53AP]:'Fixture AP'},rows:[{id:cp3Row.id,can_enroll:true,links:[cp3Row]}]};
  monitorState={active:true,phase:'waiting',session_id:cp3Session,last_run_id:cp3Run,interval_seconds:300};
  clientRender({...cp53Snapshot,acquired_at:cp3Inventory.acquired_at,rows:[cp3Row],watch_aps:cp3Inventory.watch_aps},cp53Rev);
  $('client-select').value='0';clientDetail();
  networkWatchLatest=cp3Inventory;networkWatchDraft={session:cp3Session,revision:cp53Rev,master:cp53Master,id:cp3Row.id,row:cp3Row};
  openWatchEditor(null,true);
  check($('watch-rule-dialog').open&&!$('watch-save').disabled,'CP3 network editor initially eligible');
  $('watch-purpose').value='gaming';$('watch-purpose').onchange();$('watch-band-5').checked=true;$('watch-band-5').onchange();$('watch-ap').value=cp53AP;$('watch-ap').onchange();
  monitorState={...monitorState,phase:'collecting',last_run_id:'cp3-next'};watchToggle();
  check($('watch-save').disabled&&$('watch-purpose').value==='gaming','CP3 current collection preserves draft');
  for(const next of ['cp3-next','cp3-next2']){
   monitorState={...monitorState,phase:'waiting',last_run_id:next};networkWatchLatest={...cp3Inventory,run_id:next,acquired_at:new Date().toISOString()};watchToggle();
   check(!$('watch-save').disabled&&$('watch-purpose').value==='gaming'&&$('watch-band-5').checked&&$('watch-ap').value===cp53AP&&!watchDraftConflict,'CP3 subsequent completed cycle retains all inputs');
  }
  const cp3Latest=networkWatchLatest;networkWatchLatest={...cp3Latest,watch_aps:{}};watchToggle();check($('watch-save').disabled,'CP3 AP no longer qualified');
  networkWatchLatest={...cp3Latest,rows:[]};watchToggle();check($('watch-save').disabled&&!watchDraftConflict,'CP3 missing identity temporarily blocks save');
  networkWatchLatest=cp3Latest;watchToggle();check(!$('watch-save').disabled,'CP3 recovery without reopening');
  monitorState={...monitorState,session_id:'other'};watchToggle();check($('watch-save').disabled,'CP3 reject replaced session');
  monitorState={...monitorState,session_id:cp3Session};watchToggle();
  let cp3Posts=0;fetch=async(path,options)=>{const q=JSON.parse(options.body);check(path==='/api/clients/watch'&&q.network_session_id===cp3Session&&q.enrollment_at===cp3Latest.acquired_at&&q.identity.client_id===cp3Row.id&&q.purpose==='gaming'&&q.bands.includes('5 GHz')&&q.preferred_ap===cp53AP,'CP3 latest proof and original inputs sent');cp3Posts++;return reply({state:'ready',revision:'cp3-saved',rows:[{profile:{...q.identity,target_id:meshView.devices[0].id,name:cp3Row.name,purpose:q.purpose,bands:q.bands,band_policy:q.band_policy,preferred_ap:q.preferred_ap,ap_policy:q.ap_policy}}]})};
  check(await watchEdit({master_id:cp53Master,client_id:cp3Row.id},true)&&cp3Posts===1&&!$('watch-rule-dialog').open,'CP3 save across completed cycles closes only on confirmation');
  monitorState={active:false,phase:'stopped'};
  renderWatch(null);
  ({running,busy,startPending,monitorPending,clientPending,watchPending,token}=cp7Previous);
  clientRender(cp53Snapshot,'stale-revision');
  check(clientSnapshot===null&&$('client-select').children.length===0,'HOTFIX: revision invalidation still clears evidence');
  renderCredentialProvider(cp53Previous.credentialProvider);renderMonitor(cp53Previous.monitorState);stopped=cp53Previous.stopped;
  clientClear();
  check($('managed-credential-editor').querySelectorAll('input').every(n=>n.type!=='password'||n.value===''),'saved password never hydrated');
  const matches=meshMatches([{fingerprint:fp},{fingerprint:'b'.repeat(64)}],[{id:'one',fingerprint:fp},{id:'two',fingerprint:'b'.repeat(64)},{id:'three',fingerprint:'b'.repeat(64)}]);
  check(matches.length===1&&matches[0].id==='one','ambiguous certificate mappings excluded');
  check(meshMatches([{fingerprint:fp},{fingerprint:fp}],[{id:'one',fingerprint:fp}]).length===0,'duplicate certificate files excluded');
  confirm=()=>false;
  fetch=async()=>{posts++;throw Error('declined load must not send')};
  await meshRun('throughput',dev);
  check(posts===0,'managed active throughput still requires separate consent');
  confirm=()=>true;
  const rids=['4'.repeat(32),'5'.repeat(32)];let runIndex=0,active='';
  fetch=async(path,options)=>{
   if(path==='/api/managed/start'){
    const cfg=JSON.parse(options.body);check(cfg.kind==='auth'&&cfg.revision===rev&&cfg.device_id===id&&cfg.confirmed&&!('targets' in cfg)&&!('password' in cfg),'server resolves credentials from stable ID and revision');posts++;active=rids[runIndex++];return reply({started:true,run_id:active});
   }
   check(path==='/api/status','unexpected managed run request');
   return reply({running:false,run_id:active,result:{report:{run_id:active,run_kind:'authentication_test',completion_status:'complete',devices:[]}}});
  };
  await meshRun('auth',dev);await meshRun('auth',dev);
  check(posts===2&&meshView.devices[0].configured&&meshView.revision===rev&&meshTab==='diagnostics','two consecutive managed runs without reentry');
  const lat='6'.repeat(32);
  fetch=async(path,options)=>{
   if(path==='/api/managed/start'){
    const cfg=JSON.parse(options.body);check(cfg.kind==='latency'&&cfg.device_id===id&&!('targets' in cfg)&&!cfg.throughput_confirmed,'direct latency request without credentials or discovery');
    return reply({started:true,run_id:lat});
   }
   check(path==='/api/status','unexpected direct latency request');
   return reply({running:false,run_id:lat,result:{report:{run_id:lat,run_kind:'latency_test',completion_status:'complete',devices:[],measurements:[]}}});
  };
  await meshRun('latency',dev);
  check($('result-title').textContent==='Gezielte Latenzmessung','direct latency result title');
  const tele='7'.repeat(32);
  let telemetryPosts=0;
  fetch=async(path,options)=>{
   if(path==='/api/managed/start'){
    const cfg=JSON.parse(options.body);check(cfg.kind==='telemetry'&&cfg.revision===rev&&cfg.confirmed&&!('device_id' in cfg)&&!('targets' in cfg)&&!('password' in cfg)&&!cfg.throughput_confirmed,'telemetry uses only managed master scope');
    telemetryPosts++;return reply({started:true,run_id:tele});
   }
   check(path==='/api/status','unexpected telemetry request');
   return reply({running:false,run_id:tele,result:{report:{run_id:tele,run_kind:'mesh_telemetry',completion_status:'complete',devices:[],started_at:'2026-12-13T10:00:00Z',ended_at:'2026-12-13T10:00:01Z',target_scope:{mesh_members:3,directly_verified_mesh_members:1,mesh_snapshot_available:true}}}});
  };
  check(!$('managed-telemetry').disabled,'collector action available after managed setup');
  await $('managed-telemetry').onclick();
  check(telemetryPosts===1&&$('result-title').textContent==='Mesh-Master-Telemetrie'&&$('auth-description').textContent.includes('Der Basissnapshot stammt vom Master')&&$('auth-description').textContent.includes('optionale Peer-Abfragen sind getrennte Evidenz'),'collector result and coverage explained');
  check(!$('telemetry-json').disabled&&!$('telemetry-json').classList.contains('hidden'),'normalized export available only for telemetry result');
  const history={state:'ready',records:3,bytes:12000,last_write:'saved',oldest_stored_at:'2026-12-13T10:00:00Z',newest_stored_at:'2026-12-13T10:01:00Z',pruned_this_process:0};
  fetch=async(path)=>{check(path==='/api/status','history status performs no acquisition');return reply({running:false,run_id:'',history})};
  await poll();check(!$('history-export').disabled&&$('history-status').textContent.includes('3 Datensätze'),'history export after restart without run');
  const hv=$('mesh2-history-validation'),firstStore={startup_id:'one',state:'ready',startup_total:20,startup_validated:20,startup_duration_ms:1000},secondStore={startup_id:'two',state:'validating',startup_total:100,startup_validated:40,startup_duration_ms:20000};
  renderDashboardHistoryProgress(firstStore,secondStore);
  check(!hv.hidden&&hv.children[0].textContent.includes('50 %')&&hv.children[2].textContent.includes('60 / 120')&&hv.children[2].textContent.includes('30 Sek.'),'weighted progress and phase ETA');
  renderDashboardHistoryProgress(firstStore,{state:'validating'});
  check(!hv.children[0].textContent.includes('%'),'unknown total');
  secondStore.state='ready';secondStore.startup_validated=100;
  renderDashboardHistoryProgress(firstStore,secondStore);
  check(!hv.hidden&&!hv.children.some(n=>n.tagName==='progress'||n.textContent.includes('%')),'success without bar');
  hv.children[2].onclick();renderDashboardHistoryProgress(firstStore,secondStore);check(hv.hidden,'dismiss success');
  renderDashboardHistoryProgress(firstStore,{...secondStore,startup_id:'next'});check(!hv.hidden,'new validation');
  renderDashboardHistoryProgress(firstStore,{state:'blocked'});check(!hv.hidden&&hv.children.length===1,'failure remains visible');
  const canonical={...history,startup_id:'v3-only',engine_version:3,canonical_source:'history-v2',legacy_v1_policy:'ignored',startup_total:3,startup_validated:3,startup_duration_ms:1000};
  renderDashboardHistoryProgress(canonical,canonical);check(!hv.hidden&&hv.children[1].textContent.includes('3 Datensätze')&&!hv.children[1].textContent.includes('6 Datensätze'),'single V2-only validation');
  fetch=async()=>reply({running:false,run_id:'',history:canonical,history_extended:canonical});
  await poll();check(!$('history-export').disabled&&$('history-status').textContent.includes('Speicher bereit'),'V2-only export after validation');
  fetch=async()=>reply({running:false,run_id:'',history:{...history,state:'blocked',error:'history_record_corrupt',last_write:'not_saved'}});
  await poll();check($('history-export').disabled&&$('history-status').textContent.includes('nicht gespeichert'),'blocked history visible');
  const stoppedMonitor={active:false,phase:'stopped',cycles:0,available:0,unavailable:0,interval_seconds:0};
  const monitorID='8'.repeat(32);
  let currentMonitor=stoppedMonitor,monitorPosts=0;
  fetch=async(path,options)=>{
   if(path==='/api/monitor/start'){
    const cfg=JSON.parse(options.body);check(cfg.confirmed&&cfg.revision===rev&&cfg.interval_seconds===60&&!cfg.probe&&!cfg.peer_reads&&!('targets' in cfg),'monitor explicit scope and interval');monitorPosts++;
    currentMonitor={active:true,phase:'waiting',session_id:monitorID,cycles:1,available:1,unavailable:0,interval_seconds:60};return reply(currentMonitor);
   }
   if(path==='/api/monitor/stop'){
    check(JSON.parse(options.body).session_id===monitorID,'session-correlated stop');monitorPosts++;currentMonitor={...currentMonitor,active:false,phase:'stopped'};return reply(currentMonitor);
   }
   check(path==='/api/status','monitor UI status reads only');return reply({running:false,run_id:'',history,monitor:currentMonitor});
  };
  await poll();check(!$('monitor-action').disabled&&$('monitor-action')['data-action']==='start'&&monitorPosts===0,'FMHC-42 CP12 single alternating monitor action, no autostart');
  renderMonitorPreferences({state:'ready',revision:'prefs-a',interval_minutes:5,probe:true,peer_reads:true});
  check($('monitor-interval').value==='5'&&$('monitor-probe').checked&&$('monitor-peer-reads').checked,'CP7.2 restore protected monitoring settings');
  $('monitor-interval').value='7';renderMonitorPreferences({state:'ready',revision:'prefs-a',interval_minutes:5,probe:true,peer_reads:true});
  check($('monitor-interval').value==='7','CP7.2 polling must not overwrite unsaved monitoring draft');
  renderMonitorPreferences({state:'ready',revision:'prefs-b',interval_minutes:1,probe:false,peer_reads:false});
  $('monitor-interval').value='1';$('monitor-peer-every').value='1';let routineModals=0;confirm=()=>{routineModals++;return false};await $('monitor-action').onclick();check(routineModals===0,'UX-01 direct monitoring click without modal');
  check(monitorPosts===1&&!$('monitor-action').disabled&&$('monitor-action')['data-action']==='stop'&&$('managed-telemetry').disabled&&$('start').disabled&&!$('history-export').disabled,'waiting session locks manual runs, permits history export and stop');
  await $('monitor-action').onclick();
  check(monitorPosts===2&&!$('monitor-action').disabled&&$('monitor-action')['data-action']==='start'&&!$('managed-telemetry').disabled,'stop releases controls');
  // Timing uses the published snapshot, never monitor.last_finished_at.
  const now42=Date.parse('2026-12-17T15:00:00Z');
  mapAcquiredAt=now42-12000;monitorState={active:true,phase:'waiting',next_at:new Date(now42+48000).toISOString(),last_finished_at:new Date(now42-12000).toISOString()};
  updateMapTiming(now42);
  check($('mesh2-last-read').textContent==='< 1 Min.'&&$('mesh2-next-read').textContent==='in 48 Sek.'&&Number($('mesh2-cycle-progress').value)===20,'FMHC-42 CP14 calm snapshot age, exact countdown and real waiting progress');
  const graph42=$('mesh2-graph').children[0];updateMapTiming(now42+1000);
  check($('mesh2-last-read').textContent==='< 1 Min.'&&$('mesh2-next-read').textContent==='in 47 Sek.'&&$('mesh2-graph').children[0]===graph42,'CP12 local tick without graph replacement');
  for(const [seconds,expected] of [[0,'gerade eben'],[9,'gerade eben'],[10,'< 1 Min.'],[59,'< 1 Min.'],[60,'vor 1 Minute'],[119,'vor 1 Minute'],[120,'vor 2 Minuten'],[3600,'vor 60 Minuten']]){
   mapAcquiredAt=now42-seconds*1000;updateMapTiming(now42);check($('mesh2-last-read').textContent===expected,'CP14 age boundary '+seconds);
  }
  mapAcquiredAt=now42+1000;updateMapTiming(now42);check($('mesh2-last-read').textContent==='Zeit nicht verifizierbar','CP14 future acquisition neutral');
  monitorState={...monitorState,phase:'collecting'};updateMapTiming(now42);check($('mesh2-next-read').textContent==='Läuft …'&&$('mesh2-cycle-progress').hidden===true,'CP14 collecting no fabricated progress');
  monitorState={...monitorState,phase:'reconnecting'};updateMapTiming(now42);check($('mesh2-next-read').textContent.endsWith('Pausiert'),'CP12 reconnect');
  monitorState={...monitorState,phase:'stopping'};monitorToggle();check($('monitor-action').disabled,'CP12 stop pending disabled');
  monitorState={active:false,phase:'stopped'};mapAcquiredAt=null;updateMapTiming(now42);
  check($('mesh2-last-read').textContent.endsWith('Noch kein Abruf')&&$('mesh2-next-read').textContent.endsWith('—'),'CP12 no fabricated time');
  monitorToggle();
  const msg42='watch-dashboard-feedback';
  setUIFeedback(msg42,'Überwachungsprofil gespeichert.','success');
  const stale42=[...testTimeouts.entries()].find(([id,t])=>id===feedbackTimers.get(msg42)&&t.delay===5000);
  check(stale42&&$('watch-dashboard-feedback').textContent==='Überwachungsprofil gespeichert.','CP14 success schedules five second dismissal');
  setUIFeedback(msg42,'Speichern fehlgeschlagen','persistent');stale42[1].fn();
  check(!feedbackTimers.has(msg42)&&$('watch-dashboard-feedback').textContent==='Speichern fehlgeschlagen','CP14 stale timer never clears newer error');
  setUIFeedback(msg42,'Überwachung deaktiviert.','success');
  const fresh42=feedbackTimers.get(msg42),timer42=testTimeouts.get(fresh42);testTimeouts.delete(fresh42);timer42.fn();
  check($('watch-dashboard-feedback').textContent===''&&!feedbackTimers.has(msg42),'CP14 success expires without stale timer');
  // #96: controls remain mounted over same-revision redraw; save gates follow validity and lock.
  const credentialInputs=$('managed-credential-editor').querySelectorAll('input'),credentialButtons=$('managed-credential-editor').querySelectorAll('button'),credentialSave=credentialButtons.find(b=>b.textContent==='Standard-Zugang speichern');
  const measurement=$('managed-measurement-editor'),measurementSave=measurement.querySelectorAll('button').find(b=>b.textContent==='Messkonfiguration übernehmen'),trust=$('managed-trust-editor'),trustSave=trust.querySelectorAll('button').find(b=>b.textContent==='Vertrauenspolitik speichern');
  check(credentialSave.disabled&&measurementSave.disabled&&trustSave.disabled,'#96 clean settings cannot be saved');
  credentialInputs[0].value='synthetic-user';credentialInputs[1].value='synthetic-password';credentialInputs[1].oninput();
  check(!credentialSave.disabled,'#96 changed valid credential pair');
  meshRender();check($('managed-credential-editor').querySelectorAll('input')[1]===credentialInputs[1]&&credentialInputs[1].value==='synthetic-password','#96 same-revision redraw retains draft');
  credentialInputs[0].value='x'.repeat(129);credentialInputs[0].oninput();check(credentialSave.disabled,'#96 credential byte boundary');
  credentialInputs[0].value='synthetic-user';credentialInputs[1].value='';credentialInputs[1].oninput();check(credentialSave.disabled,'#96 incomplete pair blocked');
  credentialInputs[0].value=meshView.common_username||'';credentialInputs[0].oninput();
  const mediumSetting=measurement.querySelectorAll('select')[1];mediumSetting.value=mediumSetting.value==='LAN'?'WLAN':'LAN';mediumSetting.onchange();check(!measurementSave.disabled,'#96 changed measurement configuration');
  managedToggle(true);check(measurementSave.disabled&&credentialSave.disabled&&trustSave.disabled,'#96 locks dominate all save gates');
  managedToggle(false);check(!measurementSave.disabled&&credentialSave.disabled,'#96 unlock retains dirty semantics');
  mediumSetting.value=meshView.medium||'unknown';mediumSetting.onchange();
  const trustRadios=trust.querySelectorAll('input').filter(x=>x.type==='radio');check(trustRadios.length===2&&!trust.querySelectorAll('select').length,'#96 single radio group');const trustPolicy=trustRadios.find(x=>!x.checked);trustPolicy.checked=true;trustPolicy.onchange();check(!trustSave.disabled,'#96 changed trust policy');
  const originalTrust=trustRadios.find(x=>x.value===(meshView.trust_policy||'manual'));originalTrust.checked=true;originalTrust.onchange();check(trustSave.disabled,'#96 reverting trust disables save');
  meshMsg('Lokale Einrichtung wird geladen …');meshRender();check($('managed-message').textContent==='','CP14 no routine ready banner');
  meshMsg('Geschützte Einrichtung nicht verfügbar.');meshRender();check($('managed-message').textContent==='Geschützte Einrichtung nicht verfügbar.','CP14 routine render preserves warning');meshMsg('');
  const observation={model:'FRITZ!Box 5690 Pro',firmware:'8.51',role:'master',observed_at:'2026-12-12T12:00:00Z',run_id:lat,parent_evidence:'mesh_master',uplink:'unknown'};
  const observed={...view,devices:[{...dev,last_observation:observation}]};
  managedObserveState({run_id:lat,inventory_update:'saved',managed_view:observed});
  check(meshView.devices[0].last_observation.model==='FRITZ!Box 5690 Pro','historical topology received from server');
  fetch=async(path,options)=>{
   check(path==='/api/managed/edit','edit only local API');
   const body=JSON.parse(options.body);check(body.revision===rev&&body.devices[0].name==='Neu'&&!('override' in body.devices[0]),'redacted edit preserves credentials');
   view={...view,revision:next,devices:[{...dev,name:'Neu'}]};return reply(view);
  };
  const edits=meshEdits();edits[0].name='Neu';
  check(await meshSave(meshEditBody(edits))&&meshView.revision===next,'committed edit updates revision');
  fetch=async()=>reply('failed',400);
  const bad=meshEdits();bad[0].name='Nicht gespeichert';
  check(!await meshSave(meshEditBody(bad))&&meshView.devices[0].name==='Neu','failed persistence leaves prior view');
  let trustPosts=0;confirm=()=>false;
  fetch=async()=>{trustPosts++;throw Error('declined trust must not send')};
  await meshSetTrust('automatic');check(trustPosts===0,'automatic trust requires explicit consent');
  confirm=()=>true;
  fetch=async(path,options)=>{check(path==='/api/managed/trust-policy','policy local request only');const body=JSON.parse(options.body);check(body.policy==='automatic'&&body.confirmed&&body.risk_acknowledged&&body.revision===next,'trust scope and consent');trustPosts++;return reply({...view,trust_policy:'automatic',revision:'9'.repeat(32)})};
  await meshSetTrust('automatic');check(trustPosts===1&&meshView.trust_policy==='automatic','persisted trust reflected');
  check(targetDiagnosticText({error_class:'tls_pin_mismatch'}).includes('Fingerabdruck'),'TLS error not rendered as untested auth');
  renderHealth({schema_version:1,state:'learning',reason:'insufficient_reference_samples',mode:'active_session',run_id:'health-run',window_records:3,continuity_records:3,devices:[],links:[]});
  check($('health-status').textContent.includes('Lernphase')&&$('health-status').textContent.includes('Abgeschlossener Monitoringzyklus'),'health learning and active session rendered');
  renderHealth({schema_version:1,state:'stale',reason:'acquisition_too_old',mode:'historical',run_id:'health-run',window_records:3,continuity_records:3});
  check($('health-status').textContent.includes('Veraltet')&&$('health-status').textContent.includes('kein Live-Status')&&$('health-details').children.length===0,'stale health does not expose live assessment');
  renderHealth(null);check($('health-status').textContent.includes('nicht verfügbar')&&$('health-details').children.length===0,'missing health clears prior assessment');
  const dashID='c'.repeat(32),deviceA='dev-a',deviceB='dev-b',seriesID='rate',linkID='link';
  const dash={schema_version:1,state:'ready',run_id:dashID,snapshot_run_id:dashID,acquired_at:'2026-12-13T10:00:00Z',devices:[{id:deviceA,model:'Repeater',role:'master'},{id:deviceB,model:'Repeater',role:'slave',parent_id:deviceA,parent_evidence:'inferred_unique_shortest_path'}],interfaces:[],links:[{id:linkID,medium:'WLAN',endpoints:[{device_id:deviceA},{device_id:deviceB}]}],series:[{id:seriesID,scope:'directed_link',scope_id:linkID,metric:'link_rate',unit:'kbit/s',from_device_id:deviceA,to_device_id:deviceB}],frames:[{run_id:'old',at:'2026-12-13T09:57:00Z',available:true,values:{rate:1000}},{run_id:'gap',at:'2026-12-13T09:58:00Z',available:false,boundary:'snapshot_gap',values:{}},{run_id:'new',at:'2026-12-13T09:59:00Z',available:true,boundary:'comparison_boundary',values:{rate:2000}},{run_id:dashID,at:'2026-12-13T10:00:00Z',available:true,values:{rate:3000}}]};
  check(dashValue({unit:'kbit/s'},432400)==='432,4'&&dashValue({unit:'kbit/s'},0)==='0'&&dashValue({unit:'kbit/s'},null)==='—','SI conversion and missing/zero distinct');
  check(dashLabel(dash.devices,deviceA)!==dashLabel(dash.devices,deviceB),'duplicate model disambiguation');
  check(dashLabel([dash.devices[0]],deviceA)===dashLabel(dash.devices,deviceA),'stable friendly identity even if duplicate disappears');
  check(dashSeriesLabel({...dash,links:[{id:linkID,medium:'LAN'}]},dash.series[0]).includes(' · LAN · '),'verified LAN label is not WLAN');
  check(dashSeriesLabel({...dash,links:[]},dash.series[0]).includes(' · Medium unbekannt · '),'missing historical medium is unknown');
  const radio={...dash,interfaces:[{id:'if-a',band:'5 GHz',channel_context:'valid'}],series:[...dash.series,{id:'chan',metric:'current_channel',interface_ids:['if-a']}],frames:dash.frames.map(f=>({...f,values:{...f.values,chan:36}}))};
  check(dashEndpoint(radio,'if-a')==='5 GHz · Kanal 36'&&dashEndpoint(radio,'missing')==='Band/Kanal unbekannt','verified interface channel, missing remains unknown');
  check(dashCoverage({medium:'WLAN',endpoints:[deviceA,deviceB],coverage:'rate_and_signal_both_directions',metrics:[]}).includes('2 RSNI nicht verfügbar'),'optional absent RSNI shown separately');
  check(dashExactValue({unit:'kbit/s'},432400)==='432,4 Mbit/s (432400 kbit/s)'&&dashExactDate('2026-12-13T10:00:00.123456Z').includes('.123456Z'),'exact raw value and UTC timestamp retained');
  renderDashboardHistory(dash);check($('dashboard-series').value===seriesID&&!$('dashboard-series').disabled,'series selection available');
  const svg=$('dashboard-chart').querySelectorAll('svg')[0];
  check(svg&&svg.querySelectorAll('circle').length===3&&svg.querySelectorAll('line').filter(n=>n.class==='dash-series-line').length===1,'chart never bridges gap or comparison boundary');
  check($('dashboard-points').querySelectorAll('td').some(n=>n.textContent==='Nicht verfügbar'),'missing value explicit in exact table');
  renderDashboardTopology(dash,{run_id:dashID,mode:'historical',state:'stale',devices:[]});check($('dashboard-topology-status').textContent.includes('kein Live-Status'),'historical topology not live');
  const scoped={...dash,master_id:deviceA,series:dash.series.map(s=>({...s,master_id:deviceA})),frames:dash.frames.map(f=>({...f,master_id:deviceA}))};
  const secondLink={...scoped.links[0],id:'link-2'};
  const graphFixture={...scoped,links:[...scoped.links,secondLink],devices:[...scoped.devices,{id:'dev-unbound',model:'Unbound',role:'slave',parent_evidence:'unknown'}]};
  const activeHealth={schema_version:1,run_id:dashID,mode:'active_session',freshness:'recent_acquisition',state:'watch',devices:[{id:deviceA,direct_state:'not_assessed'},{id:deviceB,direct_state:'watch'}],links:[{id:linkID,endpoints:[deviceA,deviceB],state:'watch',reason:'single_metric_persistent_deviation',metrics:[]}]};
  renderDashboardTopology(graphFixture,activeHealth);
  let graph=$('mesh2-graph').querySelectorAll('svg')[0];
  check(graph.querySelectorAll('g').filter(n=>n.class==='mesh2-device').length===3&&graph.querySelectorAll('g').filter(n=>n.class==='mesh2-pair').length===1,'CP4 D02: one logical edge for two observed links; no guessed edge');
  const linkButton=graph.querySelectorAll('g').find(n=>n.class==='mesh2-pair');
  check(linkButton['data-state']==='unknown','old M06 watch is not a manual target status');
  linkButton.onclick();
  check($('mesh2-detail').querySelectorAll('div').some(n=>n.className==='mesh2-connection-detail'),'CP7.2 graphical connection summary');
  check($('mesh2-overview').hidden&&!$('mesh2-detail').hidden&&$('dashboard2-expert').hidden,'FMHC50 pair replaces whole overview');
  check($('mesh2-detail').querySelectorAll('details').every(n=>!n.open),'CP7.2 technical details closed by default');
  check($('mesh2-detail').querySelectorAll('button').filter(n=>String(n['data-mesh-focus']).startsWith('band|')).length===2,'both physical links remain selectable');
  $('mesh2-detail').querySelectorAll('button').find(n=>n['data-mesh-focus']==='band|'+linkID).onclick();
  check($('mesh2-detail').querySelectorAll('button').some(n=>n['data-mesh-focus']==='group|link_rate'),'link-specific metric group');
  $('mesh2-detail').querySelectorAll('button').find(n=>n['data-mesh-focus']==='group|link_rate').onclick();
  $('mesh2-detail').querySelectorAll('button').find(n=>n['data-mesh-focus']==='metric|legacy|'+seriesID).onclick();
  check($('mesh2-detail').querySelectorAll('svg').filter(n=>n.class==='mesh2-chart').length===1,'metric drilldown contains actual recent values');
  graph.querySelectorAll('g').find(n=>n['data-mesh-focus']==='device|'+deviceB).onclick();
  check($('mesh2-detail').querySelectorAll('svg').some(n=>n['data-scope']===deviceB)&&$('mesh2-detail').querySelectorAll('details').every(n=>!n.open),'CP4 device view horizontal with folded evidence');
  linkButton.onclick();
  $('mesh2-detail').querySelectorAll('button').find(n=>n['data-mesh-focus']==='band|'+linkID).onclick();
  $('mesh2-detail').querySelectorAll('button').find(n=>n['data-mesh-focus']==='group|link_rate').onclick();
  $('mesh2-detail').querySelectorAll('button').find(n=>n['data-mesh-focus']==='metric|legacy|'+seriesID).onclick();
  const ifA='if-a',ifB='if-b',link2={...scoped.links[0],endpoints:[{device_id:deviceA,interface_id:ifA},{device_id:deviceB,interface_id:ifB}]};
  const manualFixture={...scoped,links:[link2],interfaces:[{id:ifA,device_id:deviceA,band:'5 GHz',channel_context:'valid'},{id:ifB,device_id:deviceB,band:'5 GHz',channel_context:'valid'}]};
  const identity={master_id:deviceA,snapshot_run_id:dashID,rows:[{id:deviceA,qualified:true,present:true,can_edit:true,name:'PRIVATE_ALIAS_FIXTURE'},{id:deviceB,qualified:true,present:true,can_edit:true,address:'192.168.10.2'}]};
  renderDashboardTopology(manualFixture,activeHealth);
  dashboard2.setTargets({state:'ready',revision:'fixture',entries:[{master_id:deviceA,link_id:linkID,band:'5 GHz',peers:[deviceA,deviceB],min_rate_mbps:400,peer_width_mhz:80}]},identity);
  graph=$('mesh2-graph').querySelectorAll('svg')[0];
  check(graph.querySelectorAll('g').find(n=>n.class==='mesh2-pair')['data-state']==='alert'&&graph.querySelectorAll('g').find(n=>n.class==='mesh2-pair')['data-health-state']==='unknown','D01: rate shortfall with unknown activity is not a health warning');
  check(dashboard2.evidence().link_evaluations[0].observation_state==='alert'&&dashboard2.evidence().link_evaluations[0].data_coverage==='partial','D01: manual shortfall and missing coverage remain visible');
  check($('mesh2-overview')['data-overall']==='alert','FMHC80 Overall mirrors required infra violation');
  const q42Metrics=()=> $('mesh2-graph').querySelectorAll('text').filter(n=>n['data-metric']);
  const q42Forward=q42Metrics().find(n=>n['data-metric']==='rate-forward');
  const q42Reverse=q42Metrics().find(n=>n['data-metric']==='rate-reverse');
  check(q42Forward?.['data-state']==='alert'&&!q42Reverse,'FMHC-42 CP8 only forward direction in map; reverse retained in detail evidence');
  check($('mesh2-summary').children.length===0,'FMHC-42 CP8 no statistics tiles in map header');
  check(graph.querySelectorAll('g').find(n=>n.class==='mesh2-pair')['aria-expanded']==='false'&&!q42Metrics().some(n=>String(n['data-metric']).startsWith('width-')),'FMHC-42 compact standard hides peer-width details until explicit click');
  check(graph.querySelectorAll('g').find(n=>n['data-mesh-focus']==='device|'+deviceA)['data-health-state']==='unknown','master not downgraded by idle-candidate PHY alone');
  dashboard2.setContext({build:{version:'0.1.0',source_commit:'a'.repeat(40)},monitor:{active:true,phase:'waiting',token:'PRIVATE_TOKEN',profile_revision:'PRIVATE_REVISION'},history:{records:4,endpoint:'https://192.168.10.2'}});
  dashboard2.setTargets({state:'ready',revision:'changed',entries:[{master_id:deviceA,link_id:linkID,band:'5 GHz',peers:[deviceA,deviceB],min_rate_mbps:400,effective_after:'2099-01-01T00:00:00Z'}]},identity);
  check(dashboard2.evidence().link_evaluations[0].observation_state==='alert','fresh retained evidence immediately compared with new target revision');
  const evidence=dashboard2.evidence(),serialized=JSON.stringify(evidence);
  check(evidence.coverage.private_names==='omitted'&&!serialized.includes('PRIVATE_')&&!serialized.includes('192.168.10.2'),'export excludes aliases, tokens and endpoints');
  dashboard2.setTargets({state:'ready',revision:'fixture2',entries:[{master_id:deviceA,link_id:linkID,band:'2.4 GHz',peers:[deviceA,deviceB],min_rate_mbps:400,peer_width_mhz:40}]},identity);
  check(dashboard2.evidence().link_evaluations[0].state==='unknown','different band must not reuse target');
  dashboard2.setTargets({state:'ready',revision:'old-link',entries:[{master_id:deviceA,link_id:'dev-'+'f'.repeat(24),band:'5 GHz',peers:[deviceA,deviceB],min_rate_mbps:400}]},identity);
  check(dashboard2.evidence().link_evaluations[0].observation_state==='unknown'&&adText($('mesh2-overall-content')).includes('frühere Link-ID'),'FMHC80 orphaned target is not silently reapplied or treated as no Soll');

  const reverse={...manualFixture.series[0],id:'reverse',from_device_id:deviceB,to_device_id:deviceA};
  const greenFixture={...manualFixture,series:[...manualFixture.series,reverse],frames:manualFixture.frames.map(f=>({...f,values:{...f.values,[seriesID]:500000,reverse:450000}}))};
  renderDashboardTopology(greenFixture,activeHealth);
  dashboard2.setTargets({state:'ready',revision:'fixture3',entries:[{master_id:deviceA,link_id:linkID,band:'5 GHz',peers:[deviceA,deviceB],min_rate_mbps:400,peer_width_mhz:80}]},identity);
  const peer={id:'width',metric:'peer_channel_width',scope:'peer',scope_id:linkID,device_id:deviceA,peer_id:deviceB,band:'5 GHz',direction:'query_side',unit:'MHz',source:'tr064/GetSpecificAssociatedDeviceInfo',state:'verified_read',value:'80',observed_at:greenFixture.acquired_at};
  dashboard2.collector({schema_version:1,master_id:deviceA,run_id:dashID,acquired_at:greenFixture.acquired_at,peer_state:'complete',rows:[peer]},{run_kind:'mesh_telemetry',run_id:dashID});
  check(dashboard2.evidence().link_evaluations[0].observation_state==='ok'&&dashboard2.evidence().link_evaluations[0].data_coverage==='complete','Mesh direction: omitted reverse query side does not block green');
  const peerReverse={...peer,id:'width2',device_id:deviceB,peer_id:deviceA};
  dashboard2.collector({schema_version:1,master_id:deviceA,run_id:dashID,acquired_at:greenFixture.acquired_at,peer_state:'complete',rows:[peer,{...peerReverse,state:'not_tested',value:undefined,reason:'peer_mac_ambiguous'}]},{run_kind:'mesh_telemetry',run_id:dashID});
  $('mesh2-graph').querySelectorAll('g').find(n=>n.class==='mesh2-pair').onclick();
  check(adText($('mesh2-detail')).includes('2 von 2 Anforderungen erfüllt'),'UX-14 exact configured coverage');
  check($('mesh2-detail').querySelectorAll('span,small').some(n=>String(n.title).includes('Peer-MAC-Adresse nicht eindeutig')),'UX-13 specific missing evidence tooltip');
  dashboard2.collector({schema_version:1,master_id:deviceA,run_id:dashID,acquired_at:greenFixture.acquired_at,peer_state:'complete',rows:[peer,{...peerReverse,state:'not_tested',value:undefined,reason:'peer_mac_ambiguous'}]},{run_kind:'mesh_telemetry',run_id:dashID},{width2:'remote_mld_alias_candidate',width:'no_verified_eligible_service_match'});
  check(adText($('mesh2-detail')).includes('virtueller MLD-Schnittstelle'),'DATA-01 MLD candidate diagnosis without granting a read');
  check(dashboard2.evidence().collector.rows.filter(x=>x.diagnostic_reason==='remote_mld_alias_candidate').length===1&&dashboard2.evidence().collector.rows.every(x=>x.state!=='verified_read'||!x.diagnostic_reason),'DATA-02 only skipped evidence gets transient reason');
  dashboard2.collector({schema_version:1,master_id:deviceA,run_id:dashID,acquired_at:greenFixture.acquired_at,peer_state:'complete',rows:[peer,peerReverse]},{run_kind:'mesh_telemetry',run_id:dashID});
  check(dashboard2.evidence().link_evaluations[0].state==='unknown'&&dashboard2.evidence().link_evaluations[0].observation_state==='ok'&&dashboard2.evidence().link_evaluations[0].data_coverage==='complete','manual references fulfilled without claiming health');
  check(dashboard2.evidence().device_evaluations.every(x=>x.state==='unknown'&&x.observation_state==='ok'),'master and repeater aggregate observations separately');
  check($('mesh2-link-list').querySelectorAll('button').length===1,'compact link overview stays navigable');
  check($('mesh2-caption').textContent===''&&adText($('mesh2-link-list')).includes('kein Paketpfadnachweis')&&adText($('mesh2-link-list')).includes('Health nicht qualifiziert')&&adText($('mesh2-link-list')).includes('Abgeschlossener Monitoringzyklus'),'CP16 routine caption removed; diagnostic context retained in disclosure');

  dashboard2.collector({schema_version:1,master_id:deviceA,run_id:dashID,acquired_at:greenFixture.acquired_at,peer_state:'partial',rows:[peer,{...peer,id:'width2',device_id:deviceB,peer_id:deviceA,value:'40'}]},{run_kind:'mesh_telemetry',run_id:dashID});
  check(dashboard2.evidence().link_evaluations[0].state==='unknown'&&dashboard2.evidence().link_evaluations[0].observation_state==='ok','opposite peer width does not override qualified Mesh reference');
  const widthMismatch={...peer,value:'40'};
  dashboard2.collector({schema_version:1,master_id:deviceA,run_id:dashID,acquired_at:greenFixture.acquired_at,peer_state:'complete',rows:[widthMismatch]},{run_kind:'mesh_telemetry',run_id:dashID});
  check(dashboard2.evidence().link_evaluations[0].observation_state==='alert'&&dashboard2.evidence().link_evaluations[0].state==='unknown','verified width deviation is an observation, not a qualified health verdict');
  check(adText($('mesh2-detail')).includes('Ist 40 MHz / Soll 80 MHz'),'UX-12 concrete width deviation visible in band graphic');
  $('mesh2-detail').querySelectorAll('button').find(n=>n['data-mesh-focus']==='band|'+linkID).onclick();
  $('mesh2-detail').querySelectorAll('button').find(n=>n['data-mesh-focus']==='group|link_rate').onclick();
  $('mesh2-detail').querySelectorAll('button').find(n=>n['data-mesh-focus']==='metric|legacy|'+seriesID).onclick();
  renderDashboardTopology(graphFixture,{...activeHealth,mode:'historical',freshness:'stale'});
  graph=$('mesh2-graph').querySelectorAll('svg')[0];
  check(graph.querySelectorAll('g').every(n=>n['data-state']==='unknown')&&$('mesh2-detail').querySelectorAll('svg').filter(n=>n.class==='mesh2-chart').length===1,'historical colours neutral; selection preserved');
  check($('mesh2-caption').textContent.includes('Historische Topologie')&&$('mesh2-caption').textContent.includes('kein Live-Status'),'CP16 historical status remains visible');

  // D02/D03: dynamic cascades, stable alias order, unique bands, no ambiguous sums.
  const a='dev-'+ 'a'.repeat(24),b='dev-'+ 'b'.repeat(24),z='dev-'+ 'c'.repeat(24),k='dev-'+ 'd'.repeat(24),u='dev-'+ 'e'.repeat(24);
  const pd=[{id:a,model:'Master',role:'master'},{id:b,model:'Zulu',role:'slave',parent_id:a,parent_evidence:'inferred_unique_shortest_path'},{id:z,model:'Alpha',role:'slave',parent_id:a,parent_evidence:'inferred_unique_shortest_path'},{id:k,model:'Keller',role:'slave',parent_id:b,parent_evidence:'inferred_unique_shortest_path'},{id:u,model:'Unklar',role:'slave',parent_evidence:'unknown'}];
  const pi=[],pl=[],ps=[],pv={};
  function edge(id,x,y,band,rate,reverseRate){const xi=id+'x',yi=id+'y';pi.push({id:xi,device_id:x,band,channel_context:'valid'},{id:yi,device_id:y,band,channel_context:'valid'});pl.push({id,medium:'WLAN',endpoints:[{device_id:y,interface_id:yi},{device_id:x,interface_id:xi}]});for(const [i,from,to,v] of [['f',x,y,rate],['r',y,x,reverseRate]]){ps.push({id:id+i,master_id:a,scope:'directed_link',scope_id:id,metric:'link_rate',unit:'kbit/s',from_device_id:from,to_device_id:to});if(v!==null)pv[id+i]=v}}
  edge('z5',a,b,'5 GHz',432400,576000);edge('k5',b,k,'5 GHz',130000,195000);edge('u5',u,b,'5 GHz',1000,6000);edge('z2',a,b,'2.4 GHz',172100,1000);edge('a5',a,z,'5 GHz',300000,null);
  const pf={...scoped,master_id:a,devices:pd,interfaces:pi,links:pl,series:ps,frames:[{run_id:dashID,master_id:a,available:true,at:scoped.acquired_at,values:pv}]};
  const ai={master_id:a,snapshot_run_id:dashID,rows:pd.map(d=>({id:d.id,present:true,qualified:true,can_edit:true}))};
  renderDashboardTopology(pf,activeHealth);dashboard2.setTargets({state:'ready',revision:'pair-fixture',entries:[]},ai);
  const ac={schema_version:1,master_id:a,run_id:dashID,source_commit:'a'.repeat(40),acquired_at:pf.acquired_at,peer_state:'budget_exhausted',rows:[]};
  const ar={run_kind:'mesh_telemetry',run_id:dashID};
  const au={schema_version:1,master_id:a,run_id:dashID,source_commit:ac.source_commit,acquired_at:ac.acquired_at,deadline_scope:'collector_extra',budget_stop:'context_deadline',elapsed_ms:8000,truncated:false,services:[{device_id:a,service_version:1,control_instance:7,stage:'matched',matched_links:['dev-'+'f'.repeat(24)],path:'PRIVATE_RAW_PATH'}]};
  const previousChecks=JSON.stringify(dashboard2.evidence().link_evaluations);
  dashboard2.collector(ac,ar,null,au);
  const auditExport=dashboard2.evidence().peer_service_audit;
  check(auditExport?.services[0].control_instance===7&&auditExport.budget_stop==='context_deadline'&&!JSON.stringify(auditExport).includes('PRIVATE_RAW_PATH'),'DATA07 service instance and redacted exact stop');
  check(JSON.stringify(dashboard2.evidence().link_evaluations)===previousChecks,'DATA07 audit does not change evaluations');
  for(const invalid of [{...au,run_id:'e'.repeat(32)},{...au,master_id:b},{...au,acquired_at:'2026-01-01T00:00:00Z'},{...au,budget_stop:'none'},{...au,services:[{...au.services[0],device_id:'PRIVATE'}]}]){
   dashboard2.collector(ac,ar,null,invalid);
   check(dashboard2.evidence().peer_service_audit===null,'DATA07 invalid audit rejected');
  }
  const correlation={bssid_state:'valid',channel_state:'valid',eligible_candidates:1,candidate_bssid_matches:1,candidate_channel_matches:1,stable_matches:1,observed_interfaces:2,observed_bssid_matches:1,observed_channel_matches:1,observed_ap_matches:1,observed_repeater_matches:0,observed_mld_matches:0,observed_other_matches:0,truncated:false,private:'PRIVATE_Q2'};
  const prefilter={device_id:a,eligible_candidates:1,unstable_candidates:0,identity_rejected:0,channel_rejected:0,other_rejected:0,mld_alias_candidates:0,truncated:false,private:'PRIVATE_Q2'};
  const q2={...au,services:[{...au.services[0],correlation}],candidate_prefilters:[prefilter]};
  dashboard2.collector(ac,ar,null,q2);
  const q2export=dashboard2.evidence().peer_service_audit;
  check(q2export?.services[0].correlation?.stable_matches===1&&q2export?.candidate_prefilters?.[0].eligible_candidates===1&&!JSON.stringify(q2export).includes('PRIVATE_Q2'),'DATA07 Q2 categorical diagnostic export');
  for(const bad of [{...correlation,bssid_state:'PRIVATE_Q2'},{...correlation,eligible_candidates:4097},{...correlation,candidate_channel_matches:2},{...correlation,observed_ap_matches:2},{...correlation,truncated:'false'}]){
   dashboard2.collector(ac,ar,null,{...q2,services:[{...au.services[0],correlation:bad}]});
   check(dashboard2.evidence().peer_service_audit===null,'DATA07 Q2 invalid correlation rejected');
  }
  for(const bad of [[{...prefilter,device_id:'PRIVATE_Q2'}],[{...prefilter,mld_alias_candidates:1}],[prefilter,prefilter],[{...prefilter,unstable_candidates:2}]]){
   dashboard2.collector(ac,ar,null,{...q2,candidate_prefilters:bad});
   check(dashboard2.evidence().peer_service_audit===null,'DATA07 Q2 invalid prefilter rejected');
  }
  check(JSON.stringify(dashboard2.evidence().link_evaluations)===previousChecks,'DATA07 Q2 diagnostic leaves evaluations unchanged');
  const alternatives={association_count:'contract_candidate',by_index:'contract_candidate',by_ip:'contract_rejected',device_list_path:'contract_candidate',caller_connection:'contract_candidate',caller_mlo_list:'contract_rejected',private:'PRIVATE_Q4'};
  const mld={affiliation_match:1,affiliation_different:0,affiliation_missing:0,affiliation_invalid:0,link_id_reported:1,link_id_missing:0,link_id_invalid:0,single_aggregate:1,multiple_aggregates:0,explicit_single_with_link_id:1,private:'PRIVATE_Q4'};
  const q4row={...q2.services[0],alternative_actions:alternatives};
  const q4prefilter={...prefilter,identity_rejected:1,mld_alias_candidates:1,mld_alias_context:mld};
  const q4={...q2,services:[q4row],candidate_prefilters:[q4prefilter]};
  dashboard2.collector(ac,ar,null,q4);
  const q4export=dashboard2.evidence().peer_service_audit;
  check(q4export?.services[0].alternative_actions?.by_index==='contract_candidate'&&q4export?.candidate_prefilters[0].mld_alias_context?.explicit_single_with_link_id===1&&!JSON.stringify(q4export).includes('PRIVATE_Q4'),'DATA07 Q4 bounded alternate-action and MLD context projection');
  for(const bad of [{...alternatives,by_ip:'PRIVATE_Q4'},{...alternatives,caller_connection:'not_advertised'},{...alternatives,caller_connection:'contract_rejected',caller_mlo_list:'contract_candidate'}]){
   dashboard2.collector(ac,ar,null,{...q4,services:[{...q4row,alternative_actions:bad}]});
   check(dashboard2.evidence().peer_service_audit===null,'DATA07 Q4 invalid action shape rejected');
  }
  const {correlation:ignoredCorrelation,...q4Uncorrelated}=q4row;
  dashboard2.collector(ac,ar,null,{...q4,services:[{...q4Uncorrelated,stage:'description_error',matched_links:[]}]});
  check(dashboard2.evidence().peer_service_audit===null,'DATA07 Q4 absent description cannot provide action context');
  for(const bad of [{...mld,affiliation_match:2},{...mld,link_id_reported:0},{...mld,single_aggregate:0,multiple_aggregates:1},{...mld,affiliation_invalid:-1},{...mld,explicit_single_with_link_id:4097}]){
   dashboard2.collector(ac,ar,null,{...q4,candidate_prefilters:[{...q4prefilter,mld_alias_context:bad}]});
   check(dashboard2.evidence().peer_service_audit===null,'DATA07 Q4 invalid MLD partition rejected');
  }
  const listSide={peer_id:b,link_id:au.services[0].matched_links[0],band:'5 GHz',mld_alias:false,state:'channel_candidate',mac_matches:1,channel_matches:1,candidate_width:'80',primary_compare:'match',private:'PRIVATE_Q5'};
  const listProbe={device_id:a,service_version:1,control_instance:7,state:'complete',operations:2,failure_class:'',row_count:1,sides:[listSide],private:'PRIVATE_Q5'};
  const listCollector={...ac,peer_state:'complete',operations:5,rows:[{scope:'peer',source:'tr064/GetSpecificAssociatedDeviceInfo',metric:'peer_channel_width',device_id:a,peer_id:b,scope_id:listSide.link_id,band:'5 GHz',state:'verified_read',value:'80',reason:'associated_peer_not_radio'}]};
  const q5={...q4,budget_stop:'none',wlan_list_probes:[listProbe]};
  dashboard2.collector(listCollector,ar,null,q5);
  check(dashboard2.evidence().peer_service_audit?.wlan_list_probes?.[0].sides[0].candidate_width==='80'&&!JSON.stringify(dashboard2.evidence().peer_service_audit).includes('PRIVATE_Q5'),'DATA07 Q5 scoped list evidence redacted');
  for(const bad of [{...listProbe,operations:3},{...listProbe,row_count:513},{...listProbe,failure_class:'PRIVATE_Q5'},{...listProbe,sides:[{...listSide,candidate_width:'0'}]},{...listProbe,sides:[{...listSide,link_id:b}]},{...listProbe,sides:[{...listSide,mld_alias:true}]},{...listProbe,sides:[{...listSide,primary_compare:'different'}]},{...listProbe,sides:[{...listSide,mac_matches:2}]}]){
   dashboard2.collector(listCollector,ar,null,{...q5,wlan_list_probes:[bad]});
   check(dashboard2.evidence().peer_service_audit===null,'DATA07 Q5 invalid scoped list evidence rejected');
  }
  const timingQ6={mesh_hop_count:2,wlan_hop_count:2,probe_budget_ms:1500,remaining_budget_ms:1700,total_elapsed_ms:901,parse_elapsed_ms:1,timeout_stage:'none',transport:{stage:'complete',soap_elapsed_ms:300,download_elapsed_ms:600,response_bytes:1000,private:'PRIVATE_Q6'},qualification:[{link_id:listSide.link_id,state:'same_side_reference_match',private:'PRIVATE_Q6'}],private:'PRIVATE_Q6'};
  const probeQ6={...listProbe,q6:timingQ6};
  dashboard2.collector(listCollector,ar,null,{...q5,wlan_list_probes:[probeQ6]});
  check(dashboard2.evidence().peer_service_audit?.wlan_list_probes?.[0].q6?.probe_budget_ms===1500&&!JSON.stringify(dashboard2.evidence().peer_service_audit).includes('PRIVATE_Q6'),'DATA07 Q6 redacted phase and qualification context');
  for(const bad of [{...timingQ6,wlan_hop_count:3},{...timingQ6,probe_budget_ms:700},{...timingQ6,remaining_budget_ms:8001},{...timingQ6,timeout_stage:'soap'},{...timingQ6,parse_elapsed_ms:902},{...timingQ6,transport:{...timingQ6.transport,stage:'soap'}},{...timingQ6,qualification:[{link_id:listSide.link_id,state:'verified_read'}]}]){
   dashboard2.collector(listCollector,ar,null,{...q5,wlan_list_probes:[{...probeQ6,q6:bad}]});
   check(dashboard2.evidence().peer_service_audit===null,'DATA07 Q6 invalid timing or unsupported qualification rejected');
  }
  const extendedBudget={...q5,configured_budget_ms:12000,effective_budget_ms:12000,operations_started:5,operations_succeeded:5,operations_failed:0,operations_aborted:0,operations_unknown:0,wlan_list_probes:[{...probeQ6,q6:{...timingQ6,remaining_budget_ms:9000}}]};
  dashboard2.collector(listCollector,ar,null,extendedBudget);
  check(dashboard2.evidence().peer_service_audit?.configured_budget_ms===12000,'v0.9.12 configured audit budget accepted');
  dashboard2.collector(listCollector,ar,null,{...extendedBudget,operations_succeeded:6});
  check(dashboard2.evidence().peer_service_audit===null,'v0.9.12 inconsistent operation counters rejected');
  const skippedQ6={...probeQ6,state:'skipped_after_deadline',operations:0,row_count:0,sides:[],q6:{mesh_hop_count:1,wlan_hop_count:1,probe_budget_ms:700,remaining_budget_ms:200,total_elapsed_ms:0,parse_elapsed_ms:-1,timeout_stage:'none',qualification:[]}};
  dashboard2.collector(listCollector,ar,null,{...q5,wlan_list_probes:[skippedQ6]});
  check(dashboard2.evidence().peer_service_audit?.wlan_list_probes?.[0].state==='skipped_after_deadline','DATA07 Q6 optional timeout skip distinct from primary');
  dashboard2.collector(listCollector,ar,null,q5);
  check(dashboard2.evidence().peer_service_audit?.wlan_list_probes?.[0].q6===undefined,'DATA07 Q6 accepts Q5 audit');
  dashboard2.collector(ac,ar,null,q2);
  check(dashboard2.evidence().peer_service_audit?.services[0].alternative_actions===undefined&&dashboard2.evidence().peer_service_audit?.candidate_prefilters[0].mld_alias_context===undefined,'DATA07 Q4 accepts prior audit without new fields');
  check(JSON.stringify(dashboard2.evidence().link_evaluations)===previousChecks,'DATA07 Q4 diagnostic leaves evaluations unchanged');
  dashboard2.collector(ac,ar);
  check(dashboard2.evidence().peer_service_audit===null,'DATA07 absent audit remains unavailable');
  const pairEvidence=dashboard2.evidence().logical_pairs;
  check(pairEvidence.map(x=>x.level).join(',')==='1,1,2,','rooted depth first; unknown last');
  check(pairEvidence[0].endpoints[1]===z&&pairEvidence[1].endpoints[0]===a&&pairEvidence[1].endpoints[1]===b&&pairEvidence[2].endpoints[0]===b,'same-level alphabetic and master-nearest first');
  check(pairEvidence[1].links.length===2&&pairEvidence[1].bands.join(',')==='2.4 GHz,5 GHz','ascending bands and exact members');
  check(pairEvidence[1].rates[0].sum_mbps===604.5&&pairEvidence[1].rates[1].sum_mbps===577,'same-direction sum only');
  const latest42={...pf.frames[0],values:{...pv,z2f:309700,z5f:288200}};
  const old42={...latest42,run_id:'old',values:{...latest42.values,z2f:999000,z5f:888000}};
  const native42={...pf,truncated:true,series_limited:false,frames:[old42,latest42]};
  const rate42=()=>dashboard2.evidence().logical_pairs[1].rates[0];
  renderDashboardTopology(native42,{...activeHealth,reason:'q42-truncated'});
  check(rate42().sum_mbps===597.9,'FMHC-42 CP10 history-window truncation must not suppress the complete latest-frame sum');
  const incomplete42={...latest42,values:{...latest42.values}};delete incomplete42.values.z5f;
  for(const [fixture,reason] of [[{...native42,frames:[old42,incomplete42]},'missing latest'],[{...native42,frames:[old42,latest42,latest42]},'duplicate latest frame'],[{...native42,series_limited:true},'series limited']]){
   renderDashboardTopology(fixture,{...activeHealth,reason});check(rate42().sum_mbps===null,'FMHC-42 CP10 no false sum: '+reason);
  }
  renderDashboardTopology(pf,activeHealth);
  check(pairEvidence[0].rates[1].sum_mbps===null&&pairEvidence[3].rates.length===0,'missing direction or unknown orientation never invents sum');
  const targetGroups=$('manual-target-rows').querySelectorAll('section');
  check(targetGroups.length===4&&targetGroups[1].querySelectorAll('input').length===2,'one editor group per device pair with two actual bands');
  check(targetGroups[1].querySelectorAll('h4')[0].textContent.includes('Master')&&targetGroups[1].querySelectorAll('h4')[0].textContent.includes('Zulu'),'group heading has stable endpoint direction');
  renderDashboardTopology({...pf,links:pl.slice().reverse(),devices:pd.slice().reverse()},{...activeHealth,reason:'reordered'});
  check(JSON.stringify(dashboard2.evidence().logical_pairs)===JSON.stringify(pairEvidence),'ordering independent of incoming arrays');
  const duplicate={...pl[0],id:'duplicate'};
  renderDashboardTopology({...pf,links:[...pl,duplicate]},{...activeHealth,reason:'duplicate'});
  check(dashboard2.evidence().logical_pairs[1].rates.every(x=>x.sum_mbps===null),'duplicate band/interface evidence suppresses summation');
  // CP7.1: selected clients are separate leaves, never mesh infrastructure.
  const ci='dev-'+ '1'.repeat(24),cj='dev-'+ '2'.repeat(24),foreign='dev-'+ '3'.repeat(24);
  const wr=(id,master,ap,run= dashID,match='match')=>({profile:{master_id:master,client_id:id,name:'PRIVATE_CLIENT_'+id,purpose:'streaming',bands:['5 GHz'],band_policy:'required',preferred_ap:z,ap_policy:'required'},run_id:run,acquired_at:pf.acquired_at,band_match:'match',ap_match:match,observation:{client_id:id,state:'observed',ap_id:ap,medium:'WLAN',band:'5 GHz',fields:[{field:'cur_data_rate_tx',direction:'ap_to_client',unit:'kbit/s',value:'72200',state:'reported',source:'mesh_json'}]}});
  const wv=rows=>({state:'ready',active:true,revision:'cp71',rows});
  const clientsIn=()=> $('mesh2-graph').querySelectorAll('g').filter(n=>n.class==='mesh2-client');
  const edgesIn=()=> $('mesh2-graph').querySelectorAll('g').filter(n=>n.class==='mesh2-client-connection');
  renderDashboardTopology(pf,activeHealth);
  const beforeOverlay=JSON.stringify(dashboard2.evidence().logical_pairs);
  dashboard2.setWatch(wv([wr(ci,a,z),wr(cj,a,b,'old'),wr(foreign,b,z)]));
  check(clientsIn().length===2&&edgesIn().length===1&&edgesIn()[0]['data-ap-id']===z,'CP7.1 only selected same-master, same-run evidence gets a link');
  check(clientsIn().find(n=>n['data-client-id']===cj)['data-state']==='unknown','CP7.1 mismatched observation neutral');
  check(JSON.stringify(dashboard2.evidence().logical_pairs)===beforeOverlay&&dashboard2.evidence().device_evaluations.length===pd.length,'CP7.1 infrastructure unaffected');
  check(!JSON.stringify(dashboard2.evidence()).includes('PRIVATE_CLIENT_')&&dashboard2.evidence().client_overlay.rows.length===2,'CP7.1 anonymous overlay export');
  const cp16Preferred=wr(ci,a,b,dashID,'preference_deviation');
  dashboard2.setWatch(wv([{...cp16Preferred,profile:{...cp16Preferred.profile,ap_policy:'preferred'}}]));
  check(clientsIn()[0]['data-state']==='watch'&&clientsIn()[0].querySelectorAll('text').some(n=>n.textContent==='Sollabweichung')&&dashboard2.evidence().client_overlay.rows[0].ap_match==='preference_deviation','CP16 compact label unified without changing preference evidence');
  dashboard2.setWatch(wv([wr(ci,a,z),wr(cj,a,b,'old'),wr(foreign,b,z)]));

  clientsIn().find(n=>n['data-client-id']===ci).onclick();
  check($('mesh2-detail').querySelectorAll('h3').some(n=>n.textContent.startsWith('PRIVATE_CLIENT_')),'CP7.1 independent client drilldown');
  check($('mesh2-overview').hidden&&!$('mesh2-detail').hidden,'FMHC50 device exclusive view');
  const apSurface=$('mesh2-detail').querySelectorAll('button').find(n=>n['data-mesh-focus']==='detail-device|'+z&&n.className==='mesh2-endpoint-nav');
  check(apSurface,'FMHC50 CP4: entire endpoint tile navigates directly');
  const unmonitored='dev-'+'4'.repeat(24);
  dashboard2.setContext({network:{state:'ready',master_id:a,run_id:dashID,rows:[{id:unmonitored,name:'Unmonitored fixture',can_enroll:false,links:[{ap_id:z,medium:'WLAN',band:'5 GHz',fields:[]}]}]}});
  $('mesh2-detail').querySelectorAll('button').find(n=>n['data-mesh-focus']==='detail-device|'+z).onclick();
  const localGraph=()=>$('mesh2-detail').querySelectorAll('svg').find(n=>n['data-scope']===z);
  check(localGraph()?.['data-layout']==='horizontal','FMHC50 CP4: AP detail renders horizontal local topology');
  const localClientsIn=()=>localGraph().querySelectorAll('g').filter(n=>n.class==='mesh2-client');
  const localFilter=()=>$('mesh2-detail').querySelectorAll('select').find(n=>n['data-mesh-focus']==='local-client-filter');
  check(localFilter().value==='watched'&&localClientsIn().map(n=>n['data-client-id']).join()===ci,'FMHC50 CP6 default only watched direct clients');
  localFilter().value='all';localFilter().onchange();
  check(localClientsIn().map(n=>n['data-client-id']).sort().join()=== [ci,unmonitored].sort().join(),'FMHC50 CP6 all direct clients only');
  const localY=n=>Number(n.querySelectorAll('rect')[0].y)+43;
  const localAP=localGraph().querySelectorAll('g').find(n=>n['data-mesh-focus']==='device|'+z);
  const localMaster=localGraph().querySelectorAll('g').find(n=>n['data-mesh-focus']==='device|'+a);
  check(localY(localAP)===(localY(localClientsIn()[0])+localY(localClientsIn()[1]))/2&&localY(localMaster)===localY(localAP),'FMHC50 CP6 local ancestors centered');
  const localButton=k=>$('mesh2-detail').querySelectorAll('button').find(n=>n['data-mesh-focus']===k);
  const localWidth=Number(localGraph().width),overviewZoom=dashboard2.evidence().ui.zoom;
  localButton('local-zoom-out').onclick();check(Number(localGraph().width)<localWidth&&dashboard2.evidence().ui.zoom===overviewZoom,'FMHC50 CP6 independent local zoom');
  localFilter().value='none';localFilter().onchange();check(localClientsIn().length===0,'FMHC50 CP6 hide all clients');
  localFilter().value='all';localFilter().onchange();
  check(localFilter().value==='all'&&localClientsIn().length===2,'FMHC50 CP6 all mode restored');
  const scopePair=localGraph().querySelectorAll('g').find(n=>n.class==='mesh2-pair');
  scopePair.onclick();
  check($('mesh2-detail').querySelectorAll('div').filter(n=>n.className==='mesh2-connection-endpoint').length===2&&!$('mesh2-detail').querySelectorAll('svg').some(n=>n['data-scope']),'FMHC50 CP4: connection view contains exactly two endpoints');
  $('mesh2-detail').querySelectorAll('button').find(n=>n['data-mesh-focus']==='detail-device|'+a).onclick();
  check(!$('mesh2-overview').hidden&&$('mesh2-detail').hidden,'FMHC50 CP4: master returns to full overview');
  clientsIn().find(n=>n['data-client-id']===ci).onclick();
  dashboard2.setContext({});

  check($('mesh2-detail').querySelectorAll('div').some(n=>n.className==='mesh2-connection-detail')&&$('mesh2-detail').querySelectorAll('details').every(n=>!n.open),'CP7.2 compact client overview with collapsed evidence');
  check($('mesh2-detail').querySelectorAll('span').some(n=>n['data-state']==='ok'),'UX-02 individual status pills');
  const rcButton=()=>$('mesh2-detail').querySelectorAll('button').find(n=>n['aria-label']==='Reconnect');
  check(rcButton().disabled,'FMHC21 unavailable reconnect disabled');
  dashboard2.setWatch(wv([{...wr(ci,a,z),reconnect:{allowed:true}}]));
  check(!rcButton().disabled,'FMHC21 qualified reconnect button enabled');
  rcButton().onclick();
  const rcDialog=()=>document.body.querySelectorAll('dialog').find(n=>n.className==='mesh2-reconnect-modal');
  const rcSubmit=()=>rcDialog().querySelectorAll('button').find(n=>n.textContent==='Risiko akzeptieren & Reconnect');
  check(rcDialog()&&!rcSubmit().disabled&&rcDialog().querySelectorAll('input').length===0,'Explicit action replaces checkbox');
  const rcDiagnose=()=>rcDialog().querySelectorAll('button').find(n=>n.textContent==='Testlauf');
  check(rcDiagnose()&&!rcDiagnose().disabled,'CP6 read-only diagnosis without risk acceptance');
  rcSubmit().onclick();check(rcDialog().querySelectorAll('button').some(n=>n.textContent==='Risiko akzeptieren und trennen'),'Second explicit confirmation for uncertain usage');
  dashboard2.setWatch(wv([{...wr(ci,a,z,'old'),reconnect:{allowed:true}}]));
  check(rcSubmit().disabled&&rcDiagnose().disabled,'CP3/6 open modal rejects stale selection');
  rcDialog().querySelectorAll('button').find(n=>n.textContent==='Abbrechen').onclick();
  check(!rcDialog(),'CP3 cancel without dispatch');
  const op='a'.repeat(32),activeRC={operation_id:op,active:true,stage:'master_preflight',before_band:'2.4 GHz',before_ap:z,allowed:false};
  const rcContext={build:{version:'0.1.0',source_commit:'a'.repeat(40)},monitor:{active:true,phase:'reconnecting',last_run_id:dashID}};
  dashboard2.setWatch(wv([{...wr(ci,a,z),ipv4:'192.168.10.22',reconnect:activeRC},wr(cj,a,b)]));
  const otherState=clientsIn().find(n=>n['data-client-id']===cj)['data-state'];
  const infraBefore=JSON.stringify(dashboard2.evidence().logical_pairs);
  dashboard2.setContext(rcContext);
  renderDashboardTopology(pf,{...activeHealth,mode:'historical',freshness:'stale'});
  check(clientsIn().find(n=>n['data-client-id']===ci)['data-state']==='unknown'&&clientsIn().find(n=>n['data-client-id']===cj)['data-state']===otherState,'CP3 reconnect only target neutral');
  check(JSON.stringify(dashboard2.evidence().logical_pairs)===infraBefore&&dashboard2.evidence().current===false&&dashboard2.evidence().reconnect_display_retained===true,'CP3 retained Soll not falsely current');
  check($('mesh2-caption').textContent.includes('Reconnect läuft')&&$('mesh2-caption').textContent.includes('Monitoring pausiert'),'CP16 reconnect pause remains visible');

  check(adText($('mesh2-detail')).includes('192.168.10.22')&&!JSON.stringify(dashboard2.evidence()).includes('192.168.10.22'),'CP3 local IPv4, anonymous export');
  const failure={...activeRC,active:false,stage:'preflight_blocked',result:{state:'reconnect_station_unqualified',attempted:false,diagnostic_scope:'master',station_diagnostic:{check:'mld_mac_addr',expected:'absent_or_empty',actual:'zero_mac',source:'wlan_list',counts:{matching:3,active:1,inactive:1,other_state:1,local:1,remote:1,unknown_scope:1,unqualified:1,private:'never-export'}}}};
  dashboard2.setContext({...rcContext,monitor:{active:true,phase:'waiting',last_run_id:dashID}});
  renderDashboardTopology(pf,activeHealth);
  dashboard2.setWatch(wv([{...wr(ci,a,z),reconnect:failure}]));
  check(adText($('mesh2-detail')).includes('Keine WLAN-Trennung ausgelöst')&&dashboard2.evidence().client_overlay.rows[0].reconnect.result.station_diagnostic.actual==='zero_mac','CP3 failure evidence visible and exportable');
  const counts=dashboard2.evidence().client_overlay.rows[0].reconnect.result.station_diagnostic.counts;
  check(counts.matching===3&&counts.active===1&&counts.inactive===1&&counts.other_state===1&&!Object.hasOwn(counts,'private')&&adText($('mesh2-detail')).includes('Passende Stationseinträge'),'CP5 bounded station counts visible and exported');
  const rotation={...failure,operation_id:'e'.repeat(32),at:new Date().toISOString(),result:{state:'reconnect_trust_refreshed',attempted:false}};
  dashboard2.setWatch(wv([{...wr(ci,a,z),reconnect:rotation}]));
  check(adText($('mesh2-detail')).includes('neue Bestätigung erforderlich')&&adText($('mesh2-detail')).includes('HTTPS-Fingerprint wurde')&&adText($('mesh2-detail')).includes('Keine WLAN-Trennung')&&dashboard2.evidence().client_overlay.rows[0].reconnect.result.state==='reconnect_trust_refreshed','FMHC-44 pin rotation is not dispatch, explicit fresh confirmation');
  const diagnostic={...failure,diagnose_only:true,stage:'diagnostic_ready',result:{state:'reconnect_diagnostic_ready',diagnose_only:true,attempted:false,preflight_trace:{steps:[{scope:'master',step:'host_correlation',outcome:'pass',rows:1,host_uids:{total:2,active:1,inactive:1,unknown:0,active_present:true,private:'never-export'},private:'never-export'},{scope:'master',step:'PRIVATE_STEP',outcome:'fail',reason:'PRIVATE_REASON'}],truncated:false}}};
  dashboard2.setWatch(wv([{...wr(ci,a,z),reconnect:diagnostic}]));
  const disclosures=$('mesh2-detail').querySelectorAll('details').filter(n=>n.className==='fmhc-history-disclosure');
  check(disclosures.length===2&&disclosures.every(n=>n.children.length===2&&n.children[0].tagName==='summary'),'shared reconnect disclosures retain one summary and body');
  check(adText($('mesh2-detail')).includes('Keine Ausführungsreservierung.'),'read-only diagnosis evidence explicitly separated');
  const trace=dashboard2.evidence().client_overlay.rows[0].reconnect.result.preflight_trace;
  check(trace.steps.length===1&&trace.truncated===true&&!JSON.stringify(trace).includes('PRIVATE')&&!JSON.stringify(trace).includes('never-export')&&adText($('mesh2-detail')).includes('Keine WLAN-Trennung'),'CP6 safe trace and read-only result');
  check(trace.steps[0].host_uids.total===2&&trace.steps[0].host_uids.active_present===true&&!Object.hasOwn(trace.steps[0].host_uids,'private')&&adText($('mesh2-detail')).includes('WLAN-UIDs: 2 gesamt'),'CP7 anonymous host UID counts visible and exported');
  const parentFailure={...diagnostic,stage:'preflight_blocked',result:{...diagnostic.result,state:'reconnect_parent_unqualified',preflight_trace:{steps:[{scope:'ap',step:'parent_correlation',outcome:'fail',reason:'parent_remote_uid_mismatch',parent_counts:{host_candidates_seen:1,mesh_uids:2,connected_wlan_seen:1,private:'PRIVATE_UID'}},{scope:'master_recheck',step:'parent_correlation',outcome:'fail',reason:'parent_topology_path_uid_mismatch',parent_counts:{host_candidates_seen:1,topology_self_seen:-1}},{scope:'ap',step:'parent_correlation',outcome:'fail',reason:'PRIVATE_REASON',parent_counts:{host_candidates_seen:100001,mesh_uids:'PRIVATE_UID'}}],truncated:false}}};
  dashboard2.setWatch(wv([{...wr(ci,a,z),reconnect:parentFailure}]));
  const pt=dashboard2.evidence().client_overlay.rows[0].reconnect.result.preflight_trace.steps;
  check(pt[0].reason==='parent_remote_uid_mismatch'&&pt[0].parent_counts?.host_candidates_seen===1&&pt[0].parent_counts.mesh_uids===2&&pt[0].parent_counts.connected_wlan_seen===1&&!Object.hasOwn(pt[0].parent_counts,'topology_self_seen')&&!Object.hasOwn(pt[0].parent_counts,'private'),'CP8 anonymous parent counts and actual rejection retained');
  check(pt[1].reason==='parent_topology_path_uid_mismatch'&&pt[1].parent_counts===null&&pt[2].reason===null&&pt[2].parent_counts===null&&!JSON.stringify(pt).includes('PRIVATE'),'CP8 invalid counts and arbitrary reasons excluded');
  check(adText($('mesh2-detail')).includes('parent_remote_uid_mismatch')&&adText($('mesh2-detail')).includes('AP-Kandidaten gesehen: 1'),'CP8 parent failure and partial count visible');
  const multiParent={...parentFailure,result:{...parentFailure.result,preflight_trace:{steps:[{scope:'ap',step:'parent_correlation',outcome:'pass',parent_counts:{mesh_mac_count:3,mesh_mac_conflicts:0,host_interface_mac_matches_seen:1,host_primary_mac_matches_seen:0,host_maclist_matches_seen:1,private:'PRIVATE_MAC'}},{scope:'master_recheck',step:'parent_correlation',outcome:'fail',reason:'parent_mesh_mac_conflict',parent_counts:{mesh_mac_conflicts:1}},{scope:'ap',step:'parent_correlation',outcome:'fail',reason:'parent_maclist_conflict',parent_counts:{host_maclist_matches_seen:-1}}],truncated:false}}};
  dashboard2.setWatch(wv([{...wr(ci,a,z),reconnect:multiParent}]));
  const mt=dashboard2.evidence().client_overlay.rows[0].reconnect.result.preflight_trace.steps;
  check(mt[0].parent_counts?.mesh_mac_count===3&&mt[0].parent_counts.host_interface_mac_matches_seen===1&&mt[0].parent_counts.host_primary_mac_matches_seen===0&&mt[0].parent_counts.host_maclist_matches_seen===1&&!Object.hasOwn(mt[0].parent_counts,'private'),'CP9 anonymous multi-MAC evidence retained');
  check(mt[1].reason==='parent_mesh_mac_conflict'&&mt[1].parent_counts?.mesh_mac_conflicts===1&&mt[2].reason==='parent_maclist_conflict'&&mt[2].parent_counts===null&&!JSON.stringify(mt).includes('PRIVATE'),'CP9 conflict reasons and invalid count projection');
  check(adText($('mesh2-detail')).includes('Qualifizierte Mesh-MACs: 3'),'CP9 multi-MAC counts visible');
  const dhcpFields={master_host:'reserved',master_ui:'reserved',ap_host:'missing',ap_ui:'dynamic'};
  const dhcpFailure={...parentFailure,result:{...parentFailure.result,state:'reconnect_dhcp_evidence_conflicting',preflight_trace:{steps:[{scope:'ap',step:'dhcp_agreement',outcome:'fail',reason:'reconnect_dhcp_evidence_conflicting',dhcp_evidence:{...dhcpFields,private:'PRIVATE_DHCP'}},{scope:'ap',step:'dhcp_agreement',outcome:'fail',dhcp_evidence:{...dhcpFields,ap_ui:'PRIVATE_DHCP'}},{scope:'master',step:'selection',outcome:'pass',dhcp_evidence:dhcpFields}],truncated:false}}};
  dashboard2.setWatch(wv([{...wr(ci,a,z),reconnect:dhcpFailure}]));
  const dt=dashboard2.evidence().client_overlay.rows[0].reconnect.result.preflight_trace.steps;
  check(JSON.stringify(dt[0].dhcp_evidence)===JSON.stringify(dhcpFields)&&dt[0].reason==='reconnect_dhcp_evidence_conflicting','FMHC-44 normalized DHCP evidence retained');
  check(dt[1].dhcp_evidence===null&&dt[2].dhcp_evidence===null&&!JSON.stringify(dt).includes('PRIVATE_DHCP'),'FMHC-44 invalid and unrelated DHCP evidence excluded');
  check(adText($('mesh2-detail')).includes('master_host: reserved')&&adText($('mesh2-detail')).includes('ap_ui: dynamic'),'FMHC-44 DHCP evidence visible');
  const roleTrace={...dhcpFailure,result:{...dhcpFailure.result,preflight_trace:{steps:[{scope:'ap',step:'dhcp_master_role',outcome:'pass'},{scope:'ap',step:'dhcp_ap_role',outcome:'fail',reason:'PRIVATE_ROLE_ERROR'},{scope:'local_recheck',step:'dhcp_master_role',outcome:'pass'},{scope:'local_recheck',step:'dhcp_ap_role',outcome:'pass'},{scope:'ap',step:'PRIVATE_ROLE_STEP',outcome:'pass'}],truncated:false}}};
  dashboard2.setWatch(wv([{...wr(ci,a,z),reconnect:roleTrace}]));
  const rt=dashboard2.evidence().client_overlay.rows[0].reconnect.result.preflight_trace.steps;
  check(rt.length===4&&rt[0].step==='dhcp_master_role'&&rt[1].step==='dhcp_ap_role'&&rt[1].outcome==='fail'&&rt[2].scope==='local_recheck'&&rt[3].outcome==='pass','FMHC-44 DHCP role checks and rechecks retained');
  check(!JSON.stringify(rt).includes('PRIVATE_ROLE'),'FMHC-44 DHCP role trace excludes private vocabulary');
  // CP10 result presentation is separate from durable safety/evidence.
  const realNow=Date.now;let clock=realNow();Date.now=()=>clock;
  const cp10Body=()=>$('mesh2-detail').querySelectorAll('div').find(n=>n.className==='mesh2-reconnect-history-body');
  const cp10Toggle=()=>$('mesh2-detail').querySelectorAll('button').find(n=>n['data-reconnect-toggle']==='true');
  const cp10Set=(v,run=dashID)=>dashboard2.setWatch(wv([{...wr(ci,a,z,run),reconnect:v},wr(cj,a,b)]));
  const cp10Evidence=()=>JSON.stringify(dashboard2.evidence().client_overlay.rows.find(r=>r.client_id===ci).reconnect);
  const recentOp='b'.repeat(32),startAt=new Date(clock-90000).toISOString();
  const recentActive={...activeRC,operation_id:recentOp,at:startAt};
  cp10Set(recentActive);
  check(!cp10Toggle()&&adText($('mesh2-detail')).includes('Sicherheitsprüfung'),'CP10 active result never collapsible');
  const success={...recentActive,active:false,stage:'verified',allowed:false,reason:'cooldown',band_match:'match',ap_match:'match',result:{state:'reconnect_loss_return_observed',attempted:true,http_status:200,loss:true,return:true,settings_unchanged:true,after_band:'5 GHz',after_ap:z,preflight_trace:{steps:[{scope:'master',step:'selection',outcome:'pass'}],truncated:false}}};
  cp10Set(success);
  check(cp10Toggle()&&cp10Body()?.hidden===false&&adText($('mesh2-detail')).includes('Technische Ausführungsdetails')&&!adText($('mesh2-detail')).includes('Technische Fehlerdetails'),'CP10 live completion initially expanded and success terminology');
  const beforeCollapse=cp10Evidence();
  const deadlineTimer=[...testTimeouts.values()].find(x=>x.delay===60000);
  check(deadlineTimer,'CP10 live result schedules sixty seconds from observed completion, not request time');
  clock+=59000;
  cp10Set({...success,reason:'busy'});
  check(cp10Body().hidden===false&&[...testTimeouts.values()].some(x=>x.delay===1000),'CP10 redraw does not restart countdown');
  clock+=1000;
  const finalTimer=[...testTimeouts.entries()].find(([,x])=>x.delay===1000);
  check(finalTimer,'CP10 deadline timer retained');testTimeouts.delete(finalTimer[0]);finalTimer[1].fn();
  check(cp10Body().hidden===true&&cp10Toggle()['aria-expanded']==='false'&&cp10Toggle()['aria-label']==='Details anzeigen'&&cp10Evidence()===beforeCollapse&&rcButton().disabled,'CP10 auto collapse preserves evidence and disabled safety control');
  cp10Toggle().onclick();
  check(cp10Body().hidden===false&&cp10Toggle()['aria-expanded']==='true'&&$('mesh2-detail').querySelectorAll('button').some(n=>adText(n).includes('Reconnect-Diagnose exportieren')),'CP10 historical details and export reopen');
  clock+=120000;cp10Set({...success,reason:'cooldown'});
  check(cp10Body().hidden===false,'CP10 manually reopened result remains open after polling');
  cp10Toggle().onclick();check(cp10Body().hidden===true,'CP10 manual collapse');
  clientsIn().find(n=>n['data-client-id']===cj).onclick();clientsIn().find(n=>n['data-client-id']===ci).onclick();
  check(cp10Body().hidden===true,'CP10 dismissal survives navigation');
  const historical={...success,operation_id:'c'.repeat(32),at:new Date(clock-60001).toISOString()};
  cp10Set(historical);
  check(cp10Body().hidden===true,'CP10 old persisted success is compact immediately');
  const failed={...failure,operation_id:'d'.repeat(32),at:new Date(clock-600000).toISOString()};
  cp10Set(failed);
  check(cp10Body().hidden===false&&adText($('mesh2-detail')).includes('Technische Fehlerdetails'),'CP10 preflight failure initially expanded');
  const failedEvidence=cp10Evidence();cp10Toggle().onclick();cp10Set({...failed,reason:'busy'});
  check(cp10Body().hidden===true&&cp10Evidence()===failedEvidence,'CP10 failure dismissal survives polling and preserves result');
  const uncertain={...success,operation_id:'e'.repeat(32),stage:'uncertain',allowed:true,reason:'',result:{...success.result,state:'reconnect_unverified',return:false}};
  cp10Set(uncertain);
  check(!cp10Toggle()&&!cp10Body()&&adText($('mesh2-detail')).includes('kein automatischer Wiederholungsversuch')&&!rcButton().disabled,'CP5 historical uncertain remains visible but does not block a fresh operation');
  cp10Set({...uncertain,stage:'reserved',result:null,allowed:false,reason:'cooldown',can_diagnose:true});
  check(!cp10Toggle()&&adText($('mesh2-detail')).includes('Kein automatischer Wiederholungsversuch')&&!rcButton().disabled,'CP5 reserved warning visible, diagnostic dialog accessible during cooldown');
  rcButton().onclick();
  check(rcSubmit().disabled&&!rcDiagnose().disabled,'CP5 cooldown allows only read-only diagnosis even with risk acknowledgement');
  rcDialog().querySelectorAll('button').find(n=>n.textContent==='Abbrechen').onclick();
  cp10Set({...recentActive,operation_id:'f'.repeat(32)});
  check(!cp10Toggle()&&adText($('mesh2-detail')).includes('Sicherheitsprüfung'),'CP10 new active operation cannot inherit dismissal');
  Date.now=realNow;
  dashboard2.setWatch(wv([{...wr(ci,a,z,'old'),reconnect:{allowed:true}}]));
  check(rcButton().disabled,'FMHC21 stale snapshot disables reconnect');
  dashboard2.setWatch(wv([wr(ci,a,k,dashID,'requirement_deviation')]));
  check(edgesIn()[0]['data-ap-id']===k&&clientsIn()[0]['data-state']==='alert','CP7.1 observed roam moves edge and marks deviation');
  // The chosen connection remains bound to its original AP after roaming.
  dashboard2.backMesh();check(!$('mesh2-overview').hidden&&$('mesh2-detail').hidden,'FMHC50 mesh return');
  edgesIn()[0].onclick();check(dashboard2.evidence().ui.selection.type==='client-link'&&$('mesh2-overview').hidden,'FMHC50 distinct connection route');
  dashboard2.setWatch(wv([wr(ci,a,z)]));check(adText($('mesh2-detail')).includes('Aktuell nicht beobachtet'),'FMHC50 connection does not follow roaming');
  dashboard2.setWatch(wv([wr(ci,a,k)]));check($('mesh2-detail').querySelectorAll('div').some(n=>n.className==='mesh2-connection-detail'),'FMHC50 connection reappearance');
  dashboard2.backMesh();clientsIn()[0].onclick();
  const deviation=wr(ci,a,k,dashID,'requirement_deviation'),through=deviation.acquired_at,since=new Date(Date.parse(through)-273*60000).toISOString();
  const episode={state:'requirement_deviation',since,through,seconds:273*60,samples:200,lower_bound:true};
  dashboard2.setWatch({...wv([{...deviation,durations:{ap_match:episode,aggregate:episode}}]),duration_history_state:'ready'});
  check($('mesh2-detail').querySelectorAll('span').some(n=>n.textContent.includes('mindestens 4 Std. 33 Min.')),'FMHC21 current observed duration rendered');
  check(dashboard2.evidence().client_overlay.rows[0].durations?.aggregate?.seconds===273*60,'FMHC21 duration evidence is exact scope');
  dashboard2.setWatch({...wv([{...deviation,durations:{ap_match:{...episode,through:'2020-01-01T00:00:00Z'},aggregate:{...episode,through:'2020-01-01T00:00:00Z'}}}]),duration_history_state:'ready'});
  check(!$('mesh2-detail').querySelectorAll('span').some(n=>n.textContent.includes('mindestens 4 Std. 33 Min.')),'FMHC21 stale duration not rendered');
  check(!dashboard2.evidence().client_overlay.rows[0].durations?.aggregate,'FMHC21 stale duration excluded from export');
  $('mesh2-show-clients').checked=false;$('mesh2-show-clients').onchange();
  check(clientsIn().length===0&&edgesIn().length===0&&dashboard2.evidence().client_overlay.rows.length===0,'CP7.1 hide overlay and leave infrastructure');
  $('mesh2-show-clients').checked=true;$('mesh2-show-clients').onchange();
  check(clientsIn().length===1,'CP7.1 show overlay');
  dashboard2.setWatch({...wv([wr(ci,a,k)]),active:false});
  check(clientsIn()[0]['data-state']==='unknown'&&edgesIn().length===1,'CP7.1 stopped matching evidence historical only');
  dashboard2.setWatch(wv([{profile:wr(ci,a,k).profile}]));
  check(clientsIn().length===1&&edgesIn().length===0,'CP7.1 saved profile before observation visible without guessed edge');
  dashboard2.setWatch(wv([]));
  check(clientsIn().length===0&&edgesIn().length===0,'CP7.1 disabled profile removed');
  dashboard2.setWatch(null);
  renderDashboardTopology(null,null);
  check($('mesh2-graph').children.length===0&&adText($('mesh2-detail')).includes('Aktuell nicht beobachtet'),'FMHC50 missing authoritative projection retains unavailable selection');dashboard2.backMesh();check($('mesh2-detail').hidden&&!$('mesh2-overview').hidden,'FMHC50 overview restored');

  const av={state:'ready',master_id:deviceA,snapshot_run_id:dashID,revision:'first',rows:[{id:deviceA,model:'Repeater',name:'Fixture Ankleide',source:'local',present:true,evidence:'reported_mac'},{id:deviceB,model:'Repeater',name:'Fixture Büro',source:'device_name',present:true,evidence:'reported_mac'}]};
  renderAliases(av);
  check(dashLabel(dash.devices,deviceA,deviceA).includes('Fixture Ankleide'),'local alias label');
  check(!dashLabel(dash.devices,deviceA,'other-master').includes('Fixture Ankleide'),'master isolation');
  check(!dashLabel([{id:deviceA,model:'replacement'}],deviceA,deviceA).includes('Fixture Ankleide'),'model conflict fallback');
  check(dashSeriesLabel(scoped,scoped.series[0]).includes('Fixture Büro'),'alias in series');
  renderDashboardHistory(scoped);
  renderAliases({...av,revision:'second',rows:[{...av.rows[0],name:'Fixture Renamed'},av.rows[1]]});
  renderDashboardHistory(scoped);
  check($('dashboard-series').value===seriesID&&$('dashboard-series').children[0].textContent.includes('Fixture Renamed'),'rename refreshes labels without changing series');
  const bound={...av,profile_revision:meshView.revision,bindings:{[meshView.devices[0].id]:deviceA},rows:[{...av.rows[0],qualified:true},av.rows[1]]};
  const provisional=meshView.devices[0].name;
  renderAliases(bound);
  check(meshLabel(meshView.devices[0],0)==='Fixture Ankleide'&&meshEdits()[0].name===provisional,'verified inventory label uses alias without modifying stored name');
  check(meshRunTargetLabels(dashID,[{run_id:dashID,device_id:meshView.devices[0].id}])[0]==='Fixture Ankleide','target diagnostics use central display label');
  renderAliases({...bound,profile_revision:'changed'});
  check(meshLabel(meshView.devices[0],0)===provisional,'profile revision mismatch rejects binding');
  renderAliases({...bound,bindings:{}});
  check(meshLabel(meshView.devices[0],0)===provisional,'no guessed name for unbound target');
  const editable={...av,revision:'third',rows:[{...av.rows[0],alias:'Fixture Ankleide',can_edit:true,qualified:true},av.rows[1]]};
  renderAliases(editable);
  const card=$('alias-rows').children[0],input=card.querySelectorAll('input')[0];
  input.value='Fixture Büro';input.handlers.input();
  check(card.children.some(x=>x.textContent.includes('Ungespeicherter Entwurf')),'draft explicitly unsaved');
  const save=card.querySelectorAll('button').find(x=>x.textContent==='Alias speichern');
  confirm=()=>true;
  fetch=async(path)=>path==='/api/aliases/edit'?reply('alias_name_collision',409):path==='/api/status'?reply({running:false,aliases:editable}):reply({});
  await save.onclick();
  const rejected=$('alias-rows').children[0];
  check(rejected.querySelectorAll('input')[0].value==='Fixture Ankleide','rejected draft resets to saved name');
  check(rejected.children.some(x=>x.textContent.includes('Nicht gespeichert.')&&x.textContent.includes('bereits einem anderen Gerät')),'visible card-local collision error');
  renderAliases(editable,true);
  check($('alias-rows').children[0].children.some(x=>x.textContent.includes('Nicht gespeichert.')),'error retained through render');
  renderAliases(null);
  check(!dashLabel(dash.devices,deviceA,deviceA).includes('Fixture Renamed'),'missing alias view clears names');
  let dashboardGets=0;
  fetch=async(path)=>{check(path==='/api/dashboard','dashboard read-only API');dashboardGets++;return reply(dash)};
  await syncDashboard({schema_version:1,run_id:dashID,mode:'historical'},epoch);await syncDashboard({schema_version:1,run_id:dashID,mode:'historical'},epoch);
  check(dashboardGets===1,'dashboard projection cached between status polls');
  const oldGraph=$('mesh2-graph').children[0],newID='f'.repeat(32),newDash={...dash,run_id:newID,snapshot_run_id:newID};
  let resolveDash;fetch=path=>new Promise(resolve=>{resolveDash=resolve});
  const pendingDash=syncDashboard({schema_version:1,run_id:newID,mode:'historical'},epoch);
  check($('mesh2-graph').children[0]===oldGraph,'UX-10 preserve old graph during asynchronous fetch');
  resolveDash(reply(newDash));await pendingDash;
  check(dashboard2.evidence().rendered_run_id===newID,'UX-10 commit matching new projection');
  const now=Date.now(),finished=new Date(now-30000).toISOString(),started=new Date(now-1000).toISOString();
  const live={...dash,master_id:deviceA,acquired_at:new Date(now-35000).toISOString()},liveH={schema_version:1,run_id:dashID,mode:'active_session',freshness:'recent_acquisition',max_age_seconds:135};
  const ms={active:true,session_id:'fixture-session',profile_revision:'fixture-revision',phase:'waiting',last_run_id:dashID,last_finished_at:finished,cycles:3,available:3,unavailable:0};
  const cycleHistory={state:'ready',last_write:'saved'};
  fetch=async()=>reply(live);
  await syncDashboard(liveH,epoch,{monitor:ms,running:false,run_id:dashID,history:cycleHistory});
  const inv={state:'ready',master_id:deviceA,run_id:dashID,acquired_at:live.acquired_at,profile_revision:ms.profile_revision,rows:[
   {id:'dev-0123456789abcdef01234567',name:'Fixture WLAN',links:[{medium:'WLAN',band:'5 GHz',ap_id:deviceA,fields:[]}],can_enroll:true,reconnect:{allowed:true}},
   {id:'dev-1123456789abcdef01234567',name:'Fixture LAN',observed_ipv4:['192.168.178.42'],enrollment_reasons:['enrollment_identity_not_qualified'],links:[{medium:'LAN',ap_id:deviceA,fields:[]}],can_enroll:false,reconnect:{allowed:false,reason:'wlan_required'}}
  ]};
  dashboard2.setContext({monitor:ms,network:inv});
  const inventory=$('mesh2-network-rows'),reconnects=inventory.querySelectorAll('button').filter(b=>b['aria-label']==='Reconnect');
  check(reconnects.length===2&&reconnects.filter(b=>b.disabled).length===1,'FMHC-46 visible reconnect for WLAN and LAN, one disabled');
  const privateDiagnostic=dashboard2.diagnosticEvidence(),wlanDiagnostic=privateDiagnostic.network_actions.find(r=>r.name==='Fixture WLAN'),lanDiagnostic=privateDiagnostic.network_actions.find(r=>r.name==='Fixture LAN');
  check(wlanDiagnostic?.can_enroll===true&&wlanDiagnostic.reconnect_button_enabled===true&&lanDiagnostic?.can_enroll===false&&lanDiagnostic.reconnect_button_enabled===false&&lanDiagnostic.server_reason==='wlan_required'&&lanDiagnostic.observed_ipv4[0]==='192.168.178.42'&&lanDiagnostic.enrollment_reasons[0]==='enrollment_identity_not_qualified','FMHC-70 export matches original names and action state');

  check(adText(inventory).includes('192.168.178.42 (nur beobachtet)'),'FMHC-70 unqualified observed address displayed');
  check(inventory.querySelectorAll('button').filter(b=>b['data-network-focus']?.startsWith('group-')!==true).every(b=>b['aria-label']&&b.textContent===''&&b.querySelectorAll('svg').length===1),'CP3 inventory actions are named icon-only controls');
  check(inventory.querySelectorAll('span').some(el=>el['aria-label']==='Nur aktuell beobachtete WLAN-Endgeräte.'),'FMHC-46 disabled reason accessible on wrapper');
  $('mesh2-network-search').value='Fixture LAN';$('mesh2-network-search').oninput();
  check(inventory.querySelectorAll('button').filter(b=>b['aria-label']==='Reconnect').length===1,'FMHC-46 search retains matching device');
  $('mesh2-network-search').value='';$('mesh2-network-search').oninput();
  dashboard2.setContext({monitor:ms,network:inv});
  const retained=$('mesh2-graph').children[0],inflight={running:true,run_id:newID,history:cycleHistory,monitor:{...ms,phase:'collecting',last_run_id:newID,last_started_at:started}};
  check(retainDashboardDuringCycle(inflight),'UX-10 real server LastRunID switches before collection');
  await syncDashboard({...liveH,mode:'historical'},epoch,inflight);
  check($('mesh2-graph').children[0]===retained&&$('mesh2-refresh-status').textContent.includes('Messung läuft'),'UX-10 same-session in-flight cycle keeps complete graph');
  await syncDashboard(null,epoch,{...inflight,monitor:{...inflight.monitor,phase:'probing',cycles:4,available:4}});
  check($('mesh2-graph').children[0]===retained,'UX-10 optional probe does not publish partially updated evidence');
  check(!retainDashboardDuringCycle({...inflight,monitor:{...inflight.monitor,reason:'snapshot_unavailable'}}),'UX-10 real failure never retains live colours');
  check(!retainDashboardDuringCycle({...inflight,history:{state:'blocked'}}),'UX-10 history failure clears continuity');
  displayedCycle.maxAge=1;check(!retainDashboardDuringCycle(inflight),'UX-10 freshness budget expiry');displayedCycle.maxAge=135;
  await syncDashboard(null,epoch,{...inflight,monitor:{...inflight.monitor,session_id:'other'}});
  check($('mesh2-graph').children.every(n=>n.className==='mesh2-topology-placeholder'),'UX-10 session change never retains stale live graph');
  let previewGets=0;fetch=async(path)=>{check(path==='/api/dashboard','startup preview read-only endpoint');previewGets++;return reply({schema_version:1,state:'unavailable',topology_preview:{profile_revision:'preview-revision',master_id:deviceA,nodes:[{id:deviceA,name:'Fixture preview master'},{id:deviceB,parent_id:deviceA,name:'Fixture AP',uplink:'WLAN 5 GHz'}]}})};
  const previewStatus={monitor:{active:true,phase:'collecting',session_id:'preview-session',profile_revision:'preview-revision'},history:{state:'validating'}};
  await syncDashboard(null,epoch,previewStatus);await syncDashboard(null,epoch,previewStatus);
  check(previewGets===1&&adText($('mesh2-graph')).includes('Fixture preview master')&&adText($('mesh2-graph')).includes('WLAN 5 GHz'),'startup preview precedes first run and is cached');
  await syncDashboard(null,epoch);check($('dashboard-series').disabled&&$('dashboard-chart').children.length===0&&$('dashboard-topology').children.length===0,'no stale projection after missing status');
 })()`,context);
 console.log('FMHC_MANAGED_UI_STATE=PASS (synthetic DOM, no real browser)');
 console.log('FMHC_ONBOARDING_UI_STATE=PASS (synthetic DOM, no real browser)');
})().catch(e=>{console.error(e);process.exitCode=1});

require("./test_ui_v010.cjs");
