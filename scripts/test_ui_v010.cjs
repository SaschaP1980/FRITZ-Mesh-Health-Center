'use strict';
const assert=require('node:assert/strict'),fs=require('node:fs'),vm=require('node:vm');
const html=fs.readFileSync('internal/webui/assets/index.html','utf8');
const js=fs.readFileSync('internal/webui/assets/dashboard2.js','utf8');
const app=fs.readFileSync('internal/webui/assets/app.js','utf8');
const managed=fs.readFileSync('internal/webui/assets/managed.js','utf8');
assert.ok(html.includes('id="settings-categories"'),'categorized settings navigation');
for(const id of ['general','security','system'])assert.ok(html.includes('id="settings-'+id+'"'));
assert.ok(html.includes('id="mesh2-layout-segments"'));
assert.ok(html.includes('id="watch-add-search"'));
assert.ok(html.includes('id="mesh2-network-filter"'));
assert.ok(js.includes('localInfrastructureTag('));
assert.ok(js.includes('fmhcPreviewGeometry('));
assert.ok(managed.includes('renderTrustHistory('));
assert.ok(app.includes('monitorPreferencesDirty('));
console.log('FMHC-99 UI contracts PASS');
const css=fs.readFileSync('internal/webui/assets/style.css','utf8');
assert.match(css,/#monitor-statistics\s*\{[^}]*width:min\(1400px,95vw\)/,'statistics uses desktop width');
assert.match(css,/\.mesh2-history-overview\s*\{[^}]*grid-template-columns:126px minmax\(0,1fr\)/,'donut has a full separate grid column');
assert.match(css,/\.mesh2-history-event>summary/,'event summary rules do not reach nested detail summaries');
assert.ok(js.includes('function fmhcStatusMark('),'reuse vector status marker');
assert.ok(js.includes('Math.min(-100,')&&js.includes('Math.max(-30,'),'fixed extensible RSSI reference scale');
assert.ok(html.includes('max="128" step="1"')&&html.includes('Maximaler Speicher (MiB, 1–128)'),'integer MiB retention input');
assert.ok(!html.includes('<details><summary>Grenzen des Speicherindex / der Rohdaten'),'retention is directly visible');
assert.ok(app.includes('bytes:storageMiB*1048576'),'convert exact MiB into bytes');
assert.ok(html.includes('class="fmhc-filter-overlay"'),'non-reflowing filter overlay');
console.log('FMHC-99 v0.10.1 UI regression contracts PASS');
assert.ok(html.includes('<select id="update-branch"')&&!html.includes('id="update-channel"'),'automatic branch selection');
assert.ok(app.includes("request('/api/update/check','POST',{branch:selected})"),'branch sent in authenticated JSON, not forbidden query');
assert.ok(html.includes('id="update-install" type="button" disabled'),'installation remains gated');
assert.match(app,/request\('\/api\/update\/branches'\)/);
console.log('FMHC-100 branch update UI contracts PASS');
// v0.10.2: executable model contracts plus source wiring assertions.
const model=vm.runInNewContext(js.slice(js.indexOf('function fmhcHistoryShare'),js.indexOf('function historyIcon'))+';({fmhcHistoryShare,fmhcRSSIAxis})');
assert.equal(model.fmhcHistoryShare(1,1020),100/1020);
assert.equal(model.fmhcHistoryShare(0,0),0);
assert.equal(model.fmhcHistoryShare(1020,1020),100);
assert.equal(model.fmhcHistoryShare(2,1),100);
assert.deepEqual(Array.from(model.fmhcRSSIAxis([-72,-40])),[-100,-90,-80,-70,-60,-50,-40,-30]);
assert.deepEqual(Array.from(model.fmhcRSSIAxis([-103,-27])),[-110,-100,-90,-80,-70,-60,-50,-40,-30,-20]);
assert.match(js,/chart\.append\(distribution,ranges\)/);
assert.match(js,/section\.append\(method\);root\.append\(section\)/);
assert.match(js,/historyIcon\('download'\)/);
assert.match(js,/historyIcon\(icon\)/);
assert.match(js,/fmhcHistoryShare\(n,total\)/);
assert.match(css,/--analysis-gap:16px/);
assert.match(css,/--analysis-gap:12px/);
assert.match(managed,/history2PolicyDirty\(\)/);
assert.match(app,/history2-policy-save'\)\.disabled=policyLocked\|\|!history2PolicyDirty\(\)/);
assert.match(app,/request\('\/api\/update\/check','POST',\{branch:selected\}\)/);
console.log('FMHC-99 v0.10.2 regression contracts PASS');
// v0.10.4: signal axis direction and geometric circle fit, not digit-count sizing.
const signal=vm.runInNewContext(js.slice(js.indexOf('const fmhcSignalLevels='),js.indexOf('function fmhcSignalField'))+';({fmhcSignalZones,fmhcSignalRange})');
assert.deepEqual(Array.from(signal.fmhcSignalZones(-100,-30),x=>x.name),['Schwach','Mittel','Gut','Ausgezeichnet']);
assert.deepEqual(Array.from(signal.fmhcSignalZones(-100,-30),x=>x.lo),[-100,-75,-67,-55]);
assert.equal(signal.fmhcSignalRange(-75,-55),'Mittel–Ausgezeichnet');
assert.equal(signal.fmhcSignalRange(null,-55),'—');
const fit=vm.runInNewContext(js.slice(js.indexOf('function fmhcDonutFontSize'),js.indexOf('function fmhcFitDonut'))+';fmhcDonutFontSize');
for(const number of ['978','1.398','12.450','123.456.789']){
 const measure=size=>({width:number.length*size*.61,height:size*1.1});
 const size=fit(69.44,4,30,measure),box=measure(size);
 assert.ok(Math.hypot(box.width,box.height)<=69.44-8);
 assert.ok(size===30||Math.hypot(measure(size+1).width,measure(size+1).height)>69.44-8);
}
assert.ok(!js.includes("element('small','Beobachtungen')"));
assert.ok(js.includes("'RSSI Min / Max','Signalqualität','Messungen','Anteil'"));
assert.match(css,/\.fmhc-stat-resources\{[^}]*grid-template-columns:repeat\(2,minmax\(0,1fr\)\)/);
assert.ok(!app.includes("meter(meters,'Cache-Trefferquote'"));
console.log('FMHC-99 v0.10.4 signal and monitoring contracts PASS');

assert.match(app,/fmhc-update-steps/);
assert.match(app,/fetch\('\/api\/update\/progress'/);
assert.ok(!html.includes('id="update-verify"')&&!html.includes('id="update-archive"'));
// Final historical detail contracts: local icons and explicit diagnosis semantics.
assert.match(js,/function historyDisclosure\(label,icon\)/);
assert.match(js,/historyDisclosure\('Vollständige Prüfspur/);
assert.match(js,/data-reconnect-diagnosis-evidence/);
assert.match(js,/historyDisclosure\('Technische Perioden/);
assert.match(js,/historyIcon\('download'\),element\('span','Reconnect-Diagnose exportieren'\)/);
assert.match(html,/id="server-mode" class="fmhc-settings-fact"/);
console.log('FMHC-94/96 detail and settings contracts PASS');

assert.match(app,/request\('\/api\/update\/execute','POST',\{confirmed:true,\.\.\.payload\}\)/);
assert.match(app,/request\('\/api\/update\/status'\)/);
const updateStep=vm.runInNewContext(app.slice(app.indexOf('function updateStepIndex'),app.indexOf('function rememberUpdateJob'))+';updateStepIndex');
for(const [i,p] of ['downloading','verifying','monitoring-stop','stopping','switching','starting','pending-verification'].entries())assert.equal(updateStep(p),i);
assert.equal(updateStep('rolling-back'),-1);
assert.match(app,/Dienst vorübergehend nicht erreichbar/);
assert.match(managed,/settingsHeading\('Standard-Zugangsdaten','key'\)/);
const tick=vm.runInNewContext(js.slice(js.indexOf('function fmhcHistoryTicks'),js.indexOf('function fmhcHistoryShare'))+';fmhcHistoryTicks');
assert.deepEqual(Array.from(tick(0,100,true)),[0,25,50,75,100]);assert.deepEqual(Array.from(tick(0,100,false)),[0,50,100]);assert.equal(tick(100,0,true).length,0);
console.log('FMHC-99 final settings, timeline and update phase contracts PASS');
assert.match(html,/id="monitor-session-timing"/);
assert.match(app,/m\?\.session_started_at/);
assert.match(app,/m\?\.session_duration_ms/);
for(const id of ['monitor-peer-every','monitor-peer-workers','monitor-peer-budget','monitor-peer-ops']){
 assert.match(html,new RegExp('id="'+id+'" type="range"'));
 assert.ok(html.includes('id="'+id+'-reset"'));
}
assert.ok(html.indexOf('id="managed-local-editor"')<html.indexOf('id="managed-settings"'),'reset in mesh management');
assert.equal((html.match(/id="managed-local-editor"/g)||[]).length,1);
assert.match(js,/Noch kein Aktionsverlauf geladen/);
assert.match(js,/Noch keine Auswertung gestartet/);
assert.match(js,/next\.window=select\.value;refreshHistory\(next\)/);
assert.match(managed,/Geändertes Zertifikat automatisch angenommen/);
assert.match(app,/update_channel_http_404/);
assert.match(app,/request\('\/api\/update\/history'\)/);
console.log('FMHC v0.10.5 settings, history and updater UI contracts PASS');
// v0.10.6: shared history boundary evidence and accessible settings.
assert.match(managed,/let trustPolicy=/);
assert.ok(!managed.includes('policy.l,choices'));
assert.match(managed,/let limit=10/);
assert.match(css,/\.fmhc-trust-choices input\[type=radio\]/);
assert.ok(html.indexOf('id="api-security-diagnostics"')>html.indexOf('id="managed-trust-history"'));
assert.match(html,/id="update-history-more"/);
assert.match(js,/evidence\.window_coverage/);
assert.match(js,/mesh2-preview-name/);
const checkViews=vm.runInNewContext(app.slice(app.indexOf('function updateCheckPresentation'),app.indexOf('function updateStateIcon'))+';({updateCheckPresentation,updateSourceLabel,updateVersionLabel})');
for(const [state,kind] of Object.entries({current:'success',older:'neutral',no_packages:'neutral',available:'available',incomplete:'warning',unavailable:'error'}))assert.equal(checkViews.updateCheckPresentation(state).kind,kind);
assert.equal(checkViews.updateSourceLabel({branch:'work/FMHC-99'}),'Branch: work/FMHC-99');
assert.equal(checkViews.updateSourceLabel({channel:'development'}),'Entwicklung · Branch unbekannt');
assert.equal(checkViews.updateVersionLabel('0.10.8',1),'0.10.8 CP1');
console.log('FMHC-99 v0.10.8 updater state and source contracts PASS');

// v0.10.9: auth loss must not masquerade as a completed update; export
// fetches both the authoritative status and current history before saving.
assert(app.includes("Dienst antwortet wieder. Bitte anmelden, um das tatsächliche Updateergebnis zu prüfen."));
assert(app.includes("if(!await refreshAudit()||!auditEntries)return"));
assert(app.includes("['Exitcode',entry.exit_code]"));
console.log('FMHC-99 v0.10.9 update audit contracts PASS');

// v0.10.10: lossless grouping by explicit job, no inferred terminal result.
const audit=vm.runInNewContext(app.slice(app.indexOf('function updateAuditGroups'),app.indexOf('function updateStateIcon'))+';({updateAuditGroups,updateAuditGroupState,updateAuditCommon})');
const event=(n,job_id,action,result,extra={})=>({at:new Date(n*1000).toISOString(),job_id,action,result,version:'0.10.10',...extra});
const raw=[event(4,'a','phase','rolled-back'),event(1,'a','service-stop','succeeded'),event(2,'b','service-start','succeeded'),event(3,'a','check','available'),event(5,'','verify','failed'),event(6,'a','rollback-start','succeeded',{exit_code:0}),event(7,'c','phase','committed'),event(8,undefined,'verify','prepared')];
const original=JSON.stringify(raw),groups=audit.updateAuditGroups(raw);
assert.equal(groups.length,6);
assert.equal(groups.flatMap(g=>g.entries).length,raw.length);
assert.equal(JSON.stringify(raw),original);
const a=groups.find(g=>g.job&&g.entries[0].job_id==='a');
assert.deepEqual(Array.from(a.entries,e=>e.action),['service-stop','phase','rollback-start']);
assert.equal(audit.updateAuditGroupState(a.entries).kind,'warning');
assert.equal(audit.updateAuditGroupState(groups.find(g=>g.job&&g.entries[0].job_id==='b').entries).kind,'neutral');
assert.equal(audit.updateAuditGroupState(groups.find(g=>g.job&&g.entries[0].job_id==='c').entries).kind,'success');
assert.equal(audit.updateAuditCommon(a.entries).version,'0.10.10');
assert.equal(groups.filter(g=>!g.job).length,3);
assert.ok(app.includes('JSON.stringify({entries:auditEntries,job:'));
const compact=js.slice(js.indexOf('function compactTopology'),js.indexOf('function widthEvidenceText'));
const unassigned=vm.runInNewContext('(entries,byID,tree,element,client)=>{'+compact.slice(compact.indexOf('const unassigned='),compact.indexOf('map.replaceChildren'))+'}');
for(const count of [0,1,3]){
 const entries=[{ap:'mapped'},...Array.from({length:count},(_,i)=>({id:i,ap:'missing'}))],rendered=[];
 unassigned(entries,new Map([['mapped',true]]),{append:x=>rendered.push(x)},(_tag,text)=>text,(_root,e)=>rendered.push(e.id));
 assert.equal(rendered.filter(x=>x==='Ohne belegte Zuordnung').length,count?1:0);
 assert.equal(rendered.length,count+(count?1:0));
}
console.log('FMHC-99 v0.10.10 grouped audit and topology regression contracts PASS');
