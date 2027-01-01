'use strict';
// UI only holds the redacted view; passwords are accepted once on explicit
// edits and never hydrated from storage or used to build run requests.
let meshView={state:'loading'},meshTab='dashboard',meshResult=null,meshCandidates=[],meshCandidateScope='',meshDiagnostics=new Map();
const trustLabel=d=>({manual:'Unabhängig bestätigt',legacy_manual:'Bisheriger bestätigter Pin',automatic:'Automatisch angenommen (Identität nicht unabhängig bestätigt)',pending_manual:'Unabhängige Bestätigung erforderlich',none:'Kein Pin · reguläre PKI-Prüfung'}[d.trust_origin]||(d.fingerprint?'Zertifikat-Pin hinterlegt':'Kein Pin · reguläre PKI-Prüfung'));
const targetDiagnosticText=d=>d.error_class?(diagnosticText[d.error_class]||d.error_class):d.auth_outcome?(diagnosticText[d.auth_outcome]||d.auth_outcome):'TR-064: '+(d.transport||'nicht geprüft')+' · Authentifizierung nicht nachgewiesen';
// Named global function: safe for classic-script callers initialized before managed.js.
function managedActive(){return meshView.state==='ready'}
const meshBusy=()=>running||busy||startPending||monitorActive()||monitorPending||stopped||!token;
const meshMsg=(s,kind='persistent')=>setUIFeedback('managed-message',s,kind);
function meshButton(label,action,secondary=true){
 const b=node('button',label,secondary?'secondary':'');b.type='button';b.onclick=action;return b
}
function meshField(label,value='',type='text'){
 const l=node('label',label,'managed-field'),input=node('input');input.type=type;input.value=value;input.autocomplete='off';l.append(input);return {l,input}
}
function meshSelect(label,options,value){
 const l=node('label',label,'managed-field'),input=node('select');
 for(const [v,t] of options){const o=node('option',t);o.value=v;input.append(o)}
 input.value=value;l.append(input);return {l,input}
}
function meshNamedRow(d){
 if(!aliasData||aliasData.profile_revision!==meshView.revision)return null;
 const id=aliasData.bindings?.[d.id],r=(aliasData.rows||[]).find(x=>x.id===id&&x.qualified);
 if(!r||d.last_observation?.model&&d.last_observation.model!==r.model)return null;
 return r;
}
function meshLabel(d,i){const r=meshNamedRow(d);return r?((r.name||r.model+' · '+dashShort(r.id))+(r.conflict?' · Namenskonflikt':'')):(d.name||d.last_observation?.model||(i===0?'Mesh Master':'Gerät '+(i+1)))}
function meshRunTargetLabels(run,diagnostics){
 if(!managedActive())return [];
 const ids=new Set(diagnostics.filter(x=>x.run_id===run).map(x=>x.device_id));
 return meshView.devices.flatMap((d,i)=>ids.has(d.id)?[meshLabel(d,i)]:[]);
}
function meshEdits(){return meshView.devices.map(d=>({id:d.id,name:d.name,endpoint:d.endpoint,fingerprint:d.fingerprint,mode:d.mode,trust:false}))}
function meshEditBody(devices=meshEdits()){return {confirmed:true,revision:meshView.revision,devices,probe:meshView.probe,source_id:meshView.source_id||'',medium:meshView.medium||'unknown'}}
let settingsCategory='general',settingsDraftChecks=[],settingsRenderRevision=null,settingsApplyGates=()=>{},settingsRefreshPresentation=()=>{},settingsLocked=true;
function settingsPairValid(user,pass){const size=v=>new TextEncoder().encode(v).length;return !!user&&!!pass&&size(user)<=128&&size(pass)<=256&&!/[\r\n\x00]/.test(user)}
function settingsResetEditors(){for(const id of ['managed-credential-editor','managed-measurement-editor','managed-trust-editor','managed-trust-history','managed-local-editor'])$(id).replaceChildren();settingsDraftChecks=[];settingsRenderRevision=null;settingsApplyGates=()=>{};settingsRefreshPresentation=()=>{}}
function settingsCanLeave(){
 const dirty=(typeof monitorPreferencesDirty==='function'&&monitorPreferencesDirty())||(typeof history2PolicyDirty==='function'&&history2PolicyDirty())||settingsDraftChecks.some(check=>check())||['current','new','repeat'].some(id=>$('admin-password-'+id).value);
 return !dirty||confirm('Es gibt ungespeicherte Einstellungen. Navigation fortsetzen?');
}
function settingsCategorySelect(key){
 if(key!==settingsCategory&&!settingsCanLeave())return;
 settingsCategory=key;
 for(const k of ['general','security','system']){$('settings-'+k).hidden=k!==key;$('settings-nav-'+k).setAttribute('aria-pressed',String(k===key))}
 if(key==='system')history2PolicyOnEntry();
}
function meshNav(tab){
 meshTab=tab;
 for(const key of ['dashboard','inventory','diagnostics','settings']){
  const active=key===tab;
  $('nav-'+key).setAttribute('aria-current',active?'page':'false');
  if(key!=='diagnostics')$('managed-'+key).classList.toggle('hidden',!active);
 }
 // Results retain their original lifecycle gating. CSS hides them outside
 // diagnostics; do not modify their hidden flag or re-expose stale exports.
 document.body.classList.toggle('show-diagnostics',tab==='diagnostics');
 if(tab==='settings'&&settingsCategory==='system')history2PolicyOnEntry();
}
function managedToggle(locked){
 settingsLocked=locked;
 for(const id of ['managed-cards','managed-device-editor','managed-credential-editor','managed-measurement-editor','managed-trust-editor','managed-local-editor','managed-setup','managed-cert-result']){
  for(const n of $(id).querySelectorAll('button,input,select'))n.disabled=locked;
 }
 for(const id of ['managed-add','managed-certs','managed-discover','managed-telemetry','managed-extended','managed-peer-qualification'])$(id).disabled=locked||!managedActive();
 settingsApplyGates();
 $('managed-refresh').disabled=locked;
 $('managed-cancel').disabled=$('cancel').disabled;
 $('managed-exit').disabled=stopped;
 $('managed-show-results').disabled=running||busy||startPending||stopped||!lastRun||lastRun!==currentRun;
}
async function meshLoad(){
 const v=await(await request('/api/managed')).json();
 if(!['ready','legacy','none','blocked'].includes(v.state))throw Error('Ungültiger Profilstatus');
 if(meshView.revision!==v.revision)meshDiagnostics.clear();meshView=v;meshRender();
}
async function meshSave(body){
 if(meshBusy()||!managedActive())return false;
 setBusy(true);
 try{
  const v=await(await request('/api/managed/edit','POST',body)).json();
  if(v.state!=='ready')throw Error('Ungültige Speicherbestätigung');
  meshView=v;meshDiagnostics.clear();meshRender();meshMsg('Einrichtung lokal gespeichert. Kein Messlauf gestartet.','success');return true;
 }catch(ex){
  meshMsg('Änderung nicht gespeichert. Bisherige Einrichtung bleibt erhalten. '+ex.message);
  if(ex.httpStatus===409)try{await meshLoad()}catch{}
  return false
 }finally{setBusy(false)}
}
async function meshEnable(mode,endpoint=''){
 if(meshBusy()||credentialUnavailable())return;
 if(!confirm('Einrichtung dauerhaft über den aktiven Schutzanbieter lokal speichern? Gespeicherte Geräte, Zugangsdaten und Pins werden künftig automatisch geladen. Es startet keine Messung.'))return;
 setBusy(true);
 try{
  const v=await(await request('/api/managed/enable','POST',{confirmed:true,mode,endpoint})).json();
  if(v.state!=='ready')throw Error('Ungültige Speicherbestätigung');
  meshView=v;meshRender();meshMsg('Geschützte Einrichtung aktiviert.','success');meshNav('inventory')
 }catch(ex){meshMsg('Einrichtung konnte nicht aktiviert werden: '+ex.message)}finally{setBusy(false)}
}
function meshRender(){
 const ready=managedActive(),setup=$('managed-setup'),cards=$('managed-cards');
 setup.replaceChildren();cards.replaceChildren();
 $('managed-device-editor').replaceChildren();$('managed-cert-result').replaceChildren();
 const sameSettings=ready&&settingsRenderRevision===meshView.revision;
 if(!sameSettings){const lost=settingsDraftChecks.some(check=>check());settingsResetEditors();if(lost&&ready)meshMsg('Profil wurde geändert. Prüfe die Einstellungen erneut; nicht gespeicherte Entwürfe der vorherigen Revision wurden verworfen.')}
 if(!ready){
  if(meshView.state==='legacy'){
   setup.append(node('p',meshView.legacy_count+' Geräte in einer vorhandenen geschützten Einrichtung gefunden. Keine erneute Discovery oder Eingabe gespeicherter Zugangsdaten erforderlich.','muted'),meshButton('Vorhandene Einrichtung übernehmen',()=>meshEnable('legacy'),false));
  }else if(meshView.state==='none'){
   const ep=meshField('Mesh Master – HTTPS-Endpunkt','https://fritz.box:49443');
   setup.append(node('p','Einmalige Einrichtung. Danach bleiben Geräte und Zugangsdaten geschützt gespeichert.','muted'),ep.l,meshButton('Einrichtung aktivieren',()=>meshEnable('new',ep.input.value.trim()),false));
  }else setup.append(node('p','Geschützte Einrichtung nicht lesbar oder nicht verfügbar. Kein automatischer Ersatz oder ungeschützter Fallback.','hint'),meshButton('Erneut laden',async()=>{if(meshBusy())return;try{await meshLoad();meshMsg('Profilstatus aktualisiert.','success')}catch(ex){meshMsg(ex.message)}}));
  toggle(running);return
 }
 // A ready render is routine (including monitoring polls), not a new message.
 // Clear only the startup placeholder; never overwrite a warning on redraw.
 if($('managed-message').textContent==='Lokale Einrichtung wird geladen …')meshMsg('');
 for(const [i,d] of meshView.devices.entries()){
  const card=node('article',undefined,'mesh-card'),actions=node('div',undefined,'actions'),feedback=node('p',meshDiagnostics.has(d.id)?'Letzter Zielnachweis: '+targetDiagnosticText(meshDiagnostics.get(d.id)):'Noch kein aktueller Messnachweis','managed-note');
  card.append(node('h3',meshLabel(d,i)),node('p',i===0?'Mesh Master':'Mesh-Gerät','muted'),node('p',d.endpoint,'muted'),node('p',trustLabel(d)+(d.trust_at?' · '+new Date(d.trust_at).toLocaleString('de-DE'):'')+' · '+(d.configured?(d.mode==='shared'?'Standard-Zugang':'Individueller Zugang'):'Kein Zugang hinterlegt'),'managed-note'));
  const o=d.last_observation;
  if(o){const parent=meshView.devices.find(x=>x.id===o.parent_id);card.append(node('p',o.model+' · FRITZ!OS '+o.firmware,'managed-note'),node('p','Letzte Discovery: '+new Date(o.observed_at).toLocaleString('de-DE')+' · '+(parent?'Uplink '+o.uplink+' über '+meshLabel(parent,meshView.devices.indexOf(parent))+' (abgeleitet)':o.role==='master'?'Mesh Master':'Parent nicht eindeutig'),'managed-note'))}
  const fb={setRunFeedback:m=>{feedback.textContent=m;meshMsg(m)}};
  actions.append(meshButton('Authentifizierung',()=>meshRun('auth',d,fb)),meshButton('Latenz messen',()=>meshRun('latency',d,fb)),meshButton('Durchsatz messen',()=>meshRun('throughput',d,fb)),meshButton('Bearbeiten',()=>{meshNav('inventory');const el=$('managed-edit-'+d.id);if(el){el.open=true;el.scrollIntoView({block:'start'})}}));
  card.append(actions,feedback);cards.append(card);
  meshRenderDevice(d,i)
 }
 if(!sameSettings){meshRenderSettings();settingsRenderRevision=meshView.revision}else settingsRefreshPresentation();
 if(meshResult)managedCandidateRender(meshCandidates,meshCandidateScope);
 toggle(running)
}
function meshRenderDevice(d,i){
 const detail=node('details'),head=node('summary',meshLabel(d,i)+' · '+d.endpoint),body=node('div',undefined,'managed-editor');
 detail.id='managed-edit-'+d.id;
 const named=meshNamedRow(d),name=meshField('Vorläufige Bezeichnung (noch nicht zugeordnet)',d.name),ep=meshField('TR-064-Endpunkt',d.endpoint),pin=meshField('SHA-256-Fingerprint',d.fingerprint);
 const mode=meshSelect('Zugangsdaten',[['shared','Standard'],['override','Individuell'],['none','Ohne Zugangsdaten']],d.mode);
 const user=meshField('Individueller Benutzername (nur bei Änderung)'),pass=meshField('Individuelles Kennwort (nur bei Änderung)','','password');
 const cert=meshField('Einzelnes Zertifikat importieren','','file');cert.input.accept='.cer,.crt,.der,.pem';
 const trust=node('p','Pins werden bei jeder Verbindung erneut geprüft. Bei Änderung des Endpunkts werden Pin und Zugangsdatenzuordnung verworfen. '+trustLabel(d),'managed-note wide');
 const observed=node('p','','managed-note wide');
 const observe=meshButton('Angebotenes TR-064-Zertifikat auslesen',async()=>{
  if(meshBusy()||ep.input.value.trim()!==d.endpoint||!isHTTPS(d.endpoint))return;
  if(!confirm('Zertifikat dieses gespeicherten HTTPS-Endpunkts ohne Zugangsdaten auslesen? Die Beobachtung bestätigt nicht die Identität.'))return;
  setBusy(true);
  try{const info=await(await request('/api/observe-certificate','POST',{confirmed:true,endpoint:d.endpoint})).json();if(info.trust!=='unverified'||!info.fingerprint)throw Error(diagnosticText[info.error_class]||info.error_class||'Keine Beobachtung');observed.textContent='Angeboten (nicht verifiziert): '+info.fingerprint+' · gültig bis '+new Date(info.not_after).toLocaleString('de-DE');}catch(ex){observed.textContent='Zertifikat nicht ausgelesen: '+ex.message}finally{setBusy(false)}
 });
 cert.input.addEventListener('change',async()=>{
  const selected=cert.input.files?.[0];cert.input.value='';
  if(!selected||meshBusy())return;
  setBusy(true);
  try{const info=await meshInspect(selected);pin.input.value=info.fingerprint;meshMsg('Zertifikat gelesen. Zuordnung beim Übernehmen bestätigen.')}catch(ex){meshMsg(ex.message)}finally{setBusy(false)}
 });
 const apply=meshButton('Änderungen übernehmen',async()=>{
  if(meshBusy())return;
  const endpoint=ep.input.value.trim(),changed=endpoint!==d.endpoint,fp=pin.input.value.trim();
  if(changed&&!confirm('Endpunkt ändern? Bisheriger Pin, individuelle Zugangsdaten und Zugangsdatenzuordnung werden verworfen. Danach neu zuordnen.'))return;
  const reconfirm=!changed&&!!fp&&(d.trust_origin==='pending_manual'||d.trust_origin==='automatic');
  if(!changed&&(fp!==d.fingerprint||reconfirm)&&!confirm(fp?'Bestätige diesen Fingerprint nur, wenn er unabhängig für genau dieses Gerät geprüft wurde: '+endpoint+' · '+fp:'Pin entfernen? Künftig wird ausschließlich die reguläre PKI-Prüfung verwendet.'))return;
  const edits=meshEdits(),e=edits[i];e.name=named?d.name:name.input.value.trim();e.endpoint=endpoint;e.fingerprint=changed?'':fp;e.mode=changed?'none':mode.input.value;e.trust=!changed&&!!fp&&(fp!==d.fingerprint||reconfirm);
  if(!changed&&e.mode==='override'&&(user.input.value||pass.input.value))e.override={username:user.input.value,password:pass.input.value};
  if(await meshSave(meshEditBody(edits))){user.input.value='';pass.input.value=''}
 },false);
 const actions=node('div',undefined,'actions');actions.append(apply);
 if(i>0)actions.append(meshButton('Gerät entfernen',async()=>{if(!meshBusy()&&confirm('Dieses Gerät nur aus der lokalen Einrichtung entfernen?'))await meshSave(meshEditBody(meshEdits().filter(x=>x.id!==d.id)))}));
 body.append(named?node('p','Gerätename: '+meshLabel(d,i)+' · Namensverwaltung oben','managed-note wide'):name.l,ep.l,mode.l,user.l,pass.l,pin.l,cert.l,trust,observe,observed,actions);detail.append(head,body);$('managed-device-editor').append(detail)
}
async function meshSetTrust(policy){
 if(meshBusy()||!managedActive()||policy===(meshView.trust_policy||'manual'))return;
 const automatic=policy==='automatic';
 if(!confirm(automatic?'Automatische Zertifikatsannahme aktivieren? Neue und geänderte Zertifikate gespeicherter HTTPS-Geräte werden ohne unabhängige Identitätsprüfung akzeptiert. Ein Angreifer im Heimnetz könnte Zugangsdaten abfangen. HTTPS und exakter Pin-Abgleich bleiben aktiv.':'Manuelle Bestätigung wieder aktivieren? Automatisch akzeptierte Pins müssen unabhängig erneut bestätigt werden.'))return;
 setBusy(true);
 try{const v=await(await request('/api/managed/trust-policy','POST',{confirmed:true,revision:meshView.revision,policy,risk_acknowledged:automatic})).json();if(v.state!=='ready'||v.trust_policy!==policy)throw Error('Keine eindeutige Speicherbestätigung');meshView=v;meshDiagnostics.clear();meshRender();meshMsg('Vertrauenspolitik lokal gespeichert. Keine Geräteabfrage gestartet.','success')}catch(ex){meshMsg('Vertrauenspolitik nicht gespeichert: '+ex.message)}finally{setBusy(false)}
}
function credentialEye(show){const n=dashSVG('svg',{viewBox:'0 0 24 24',width:18,height:18,fill:'none',stroke:'currentColor','stroke-width':1.8,'stroke-linecap':'round','stroke-linejoin':'round','aria-hidden':'true'});n.append(dashSVG('path',{d:show?'M3 3l18 18 M10 10a3 3 0 0 0 4 4 M7 7C4 9 2 12 2 12s4 7 10 7c2 0 4-1 5-2 M11 5h1c6 0 10 7 10 7s-1 2-3 4':'M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12z M15 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0z'}));return n}
function credentialTrustIcon(ok){const n=dashSVG('svg',{viewBox:'0 0 24 24',width:16,height:16,fill:'none',stroke:'currentColor','stroke-width':1.8,'aria-hidden':'true'});n.append(dashSVG('path',{d:ok?'M4 12l5 5L20 6':'M12 3 2 21h20L12 3z M12 9v5 M12 17h.01'}));return n}
function settingsIcon(kind){
 const paths={general:'M4 6h16M4 12h16M4 18h16M8 3v6M16 9v6M10 15v6',security:'M12 22S4 18 4 10V5l8-3 8 3v5c0 8-8 12-8 12zM9 12l2 2 4-4',system:'M4 4h16v16H4zM8 8h8M8 12h8M8 16h4',server:'M3 4h18v7H3zM3 13h18v7H3zM7 7h.01M7 16h.01',monitor:'M3 12h4l3-7 4 14 3-7h4',measure:'M4 20V4m0 16h16M8 16l4-5 3 2 5-7',key:'M15 3a6 6 0 0 0-5 9L3 19v2h3l2-2v-2h2l3-3a6 6 0 1 0 2-11z',history:'M3 12a9 9 0 1 0 3-7M3 3v6h6M12 7v5l3 2',storage:'M4 7c0-5 16-5 16 0v10c0 5-16 5-16 0zM4 7c0 5 16 5 16 0M4 12c0 5 16 5 16 0',restart:'M20 7v5h-5M4 17v-5h5M4 12a8 8 0 0 1 14-5l2 5M20 12a8 8 0 0 1-14 5l-2-5',danger:'M12 3 2 21h20L12 3zM12 9v5M12 17h.01',download:'M12 3v12m-5-5 5 5 5-5M4 17v4h16v-4'};
 const svg=dashSVG('svg',{viewBox:'0 0 24 24',width:18,height:18,fill:'none',stroke:'currentColor','stroke-width':1.8,'stroke-linecap':'round','stroke-linejoin':'round','aria-hidden':'true'});svg.append(dashSVG('path',{d:paths[kind]}));return svg
}
function settingsHeading(label,kind,tag='h3'){const h=node(tag,undefined,'fmhc-settings-heading');h.append(settingsIcon(kind),node('span',label));return h}
function meshRenderSettings(){
 const username=meshField('Standard-Benutzername',meshView.common_username||''),password=meshField('Neues Standard-Kennwort','','password'),el=$('managed-credential-editor');
 const eye=meshButton('',()=>{const show=password.input.type==='password';password.input.type=show?'text':'password';eye.setAttribute('aria-pressed',String(show));eye.setAttribute('aria-label',show?'Passwort verbergen':'Passwort anzeigen');eye.replaceChildren(credentialEye(show))});
 eye.setAttribute('aria-label','Passwort anzeigen');eye.setAttribute('aria-pressed','false');eye.append(credentialEye(false));
 const passwordRow=node('div',undefined,'password-row');passwordRow.append(password.input,eye);password.l.append(passwordRow);
 const heading=settingsHeading('Standard-Zugangsdaten','key');
 el.append(heading,node('p',meshView.common_configured?'Kennwort ist geschützt hinterlegt. Nur zur Änderung neu eingeben.':'Noch kein Standard-Zugang hinterlegt.','muted'),username.l,password.l,meshButton('Standard-Zugang speichern',async()=>{
  if(meshBusy()||!settingsPairValid(username.input.value,password.input.value)){meshMsg('Benutzername und neues Kennwort vollständig eingeben.');return}
  const req=meshEditBody();req.common={username:username.input.value,password:password.input.value};
  if(!meshView.common_configured&&confirm('Standard-Zugang auch allen derzeit nicht zugeordneten HTTPS-Geräten zuweisen?'))for(const e of req.devices)if(e.mode==='none'&&isHTTPS(e.endpoint))e.mode='shared';
  if(await meshSave(req))password.input.value=''
 },false),meshButton('Standard-Zugang allen HTTPS-Geräten ohne Zugang zuordnen',async()=>{
  if(meshBusy()||!meshView.common_configured)return;
  if(!confirm('Standard-Zugang den derzeit nicht zugeordneten HTTPS-Geräten zuweisen? Individuelle Zugangsdaten und Pins bleiben unverändert.'))return;
  const edits=meshEdits();for(const e of edits)if(e.mode==='none'&&isHTTPS(e.endpoint))e.mode='shared';
  await meshSave(meshEditBody(edits))
 }),meshButton('Standard-Zugang entfernen',async()=>{
  if(meshBusy()||!meshView.common_configured||!confirm('Gemeinsamen Zugang aus der geschützten Einrichtung entfernen? Individuelle Zugangsdaten bleiben erhalten.'))return;
  const req=meshEditBody();req.common={username:'',password:''};await meshSave(req)
 }));
 const host=meshSelect('Messstandort',[['','Unbekannt'],...meshView.devices.map((d,i)=>[d.id,meshLabel(d,i)])],meshView.source_id||'');
 const medium=meshSelect('Anbindung',[['unknown','Unbekannt'],['LAN','LAN-Kabel'],['WLAN','WLAN']],meshView.medium||'unknown');
 const probe=node('input');probe.type='checkbox';probe.checked=meshView.probe;const l=node('label',undefined,'check');l.append(probe,node('span','Erreichbarkeit bei Netzwerkerkennung prüfen'));
 const policy=meshSelect('Zertifikatsvertrauen',[['manual','Manuelle unabhängige Bestätigung (Standard)'],['automatic','Automatische Annahme neuer und geänderter Zertifikate']],meshView.trust_policy||'manual');
 policy.l.hidden=true;
 const choices=node('fieldset',undefined,'fmhc-trust-choices');choices.append(node('legend','Vertrauensrichtlinie'));
 const radios=[];
 for(const [value,title,description] of [['manual','Manuell (Standard)','Neue oder geänderte Zertifikate unabhängig bestätigen.'],['automatic','Automatisch','Neue und geänderte Zertifikate qualifizierter gespeicherter Ziele automatisch annehmen.']]){
  const label=node('label'),radio=node('input');radio.type='radio';radio.name='fmhc-trust-choice';radio.value=value;radio.checked=policy.input.value===value;radios.push(radio);radio.onchange=()=>{if(radio.checked){policy.input.value=value;settingsApplyGates()}};const text=node('span');text.append(node('strong',title),node('small',description));label.append(radio,text);choices.append(label);
 }
 $('managed-trust-editor').append(settingsHeading('Zertifikatsvertrauen','security'),policy.l,choices,node('p','Automatische Annahme ist keine unabhängig bestätigte Geräteidentität. HTTPS und der Fingerabdruck-Abgleich bleiben aktiv.','hint fmhc-trust-warning'),meshButton('Vertrauenspolitik speichern',()=>meshSetTrust(policy.input.value),false));
 const refreshTrust=renderTrustHistory(meshView.trust_events||[]);
 settingsDraftChecks=[()=>!!password.input.value||username.input.value!==(meshView.common_username||''),()=>host.input.value!==(meshView.source_id||'')||medium.input.value!==(meshView.medium||'unknown')||probe.checked!==meshView.probe,()=>policy.input.value!==(meshView.trust_policy||'manual')];

 $('managed-measurement-editor').append(settingsHeading('Messkonfiguration','measure'),host.l,medium.l,l,node('p','Zusätzliche kurze Ping-Messungen zur Prüfung der Netzwerkverbindungen durchführen. Unabhängig von der ergänzenden Monitoring-Ping-Prüfung.','muted'),meshButton('Messkonfiguration übernehmen',async()=>{if(meshBusy()||!measurementValid()||!settingsDraftChecks[1]())return;const req=meshEditBody();req.source_id=host.input.value;req.medium=medium.input.value;req.probe=probe.checked;await meshSave(req)},false));$('managed-local-editor').append(settingsHeading('Mesh-Einrichtung zurücksetzen','danger'),node('p','Entfernt die gespeicherten Mesh-Geräte, Standard- und individuellen Zugangsdaten, Zertifikatszuordnungen, Vertrauenshistorie und Messkonfiguration. FMHC, der Dienst und FRITZ!-Geräte bleiben unverändert.','muted'),node('p','Historische Messdaten, Alias-, Überwachungs- und Sollvorgaben sowie Reconnect-Protokolle werden nicht direkt gelöscht. Nach neuer Einrichtung kann ihre Zuordnung fehlen. Eine frühere lokale Einrichtung bleibt erhalten und kann erneut zur Übernahme angeboten werden.','muted'),meshButton('Mesh-Einrichtung zurücksetzen',meshForget))
 const credentialButtons=el.querySelectorAll('button'),credentialSave=[...credentialButtons].find(b=>b.textContent==='Standard-Zugang speichern'),assign=[...credentialButtons].find(b=>b.textContent==='Standard-Zugang allen HTTPS-Geräten ohne Zugang zuordnen'),remove=[...credentialButtons].find(b=>b.textContent==='Standard-Zugang entfernen');
 for(const [b,copy] of [[credentialSave,'Speichert den Standard-Zugang. Bestehende individuelle Zugänge bleiben unverändert.'],[assign,'Ordnet den gespeicherten Standard-Zugang HTTPS-Geräten ohne Zugang zu.'],[remove,'Entfernt den Standard-Zugang; individuelle Zugangsdaten bleiben erhalten.']]){const group=node('div',undefined,'fmhc-credential-action');group.append(node('p',copy,'muted'),b);el.append(group)}
 const measurementSave=$('managed-measurement-editor').querySelectorAll('button')[0],trustSave=$('managed-trust-editor').querySelectorAll('button')[0];
 const measurementValid=()=>['unknown','LAN','WLAN'].includes(medium.input.value)&&(!host.input.value||meshView.devices.some(d=>d.id===host.input.value));
 const credentialFeedback=node('p','', 'managed-note'),measurementFeedback=node('p','','managed-note'),trustFeedback=node('p','','managed-note');el.append(credentialFeedback);$('managed-measurement-editor').append(measurementFeedback);$('managed-trust-editor').append(trustFeedback);
 const setGate=(b,allowed,status,dirty)=>{b.disabled=settingsLocked||!allowed;b.title=settingsLocked?'Monitoring zuerst stoppen oder laufende Aktion abwarten':!allowed?(dirty?'Ungültige Eingaben':'Keine Änderungen'):'';status.textContent=settingsLocked?'Änderung derzeit gesperrt.':dirty?(allowed?'Ungespeicherte Änderung.':'Eingaben prüfen.'):'Keine Änderungen.'};
 settingsApplyGates=()=>{
  for(const radio of radios){radio.checked=policy.input.value===radio.value;radio.disabled=settingsLocked;}
  const valid=settingsPairValid(username.input.value,password.input.value),changed=settingsDraftChecks[0]();
  setGate(credentialSave,changed&&valid,credentialFeedback,changed);
  const assignable=meshView.common_configured&&meshView.devices.some(d=>d.mode==='none'&&isHTTPS(d.endpoint));assign.disabled=settingsLocked||!assignable;assign.title=settingsLocked?'Änderung derzeit gesperrt':!assignable?'Keine zuordenbaren HTTPS-Geräte oder kein Standard-Zugang':'';
  remove.classList.add('fmhc-danger-action');remove.disabled=settingsLocked||!meshView.common_configured;remove.title=remove.disabled?'Kein Standard-Zugang verfügbar oder Änderung gesperrt':'';
  setGate(measurementSave,settingsDraftChecks[1]()&&measurementValid(),measurementFeedback,settingsDraftChecks[1]());
  setGate(trustSave,settingsDraftChecks[2]()&&['manual','automatic'].includes(policy.input.value),trustFeedback,settingsDraftChecks[2]());
 };
 username.input.oninput=password.input.oninput=host.input.onchange=medium.input.onchange=probe.onchange=policy.input.onchange=settingsApplyGates;
 settingsRefreshPresentation=()=>{for(const option of host.input.children){const d=meshView.devices.find(d=>d.id===option.value);if(d)option.textContent=meshLabel(d,meshView.devices.indexOf(d))}refreshTrust(meshView.trust_events||[]);settingsApplyGates()};
 settingsApplyGates();

}
function renderTrustHistory(events){
 const root=$('managed-trust-history'),details=node('details'),head=settingsHeading('Vertrauenshistorie','history','summary'),body=node('div',undefined,'body');details.append(head,body);root.append(details);
 const device=meshSelect('Gerät',[['','Alle Geräte']],'');
 const date=meshField('Datum','','date'),list=node('div'),stats=node('div',undefined,'fmhc-trust-counts'),more=meshButton('Weitere Ereignisse',()=>{limit+=30;draw()});
 body.append(device.l,date.l,stats,list,more);let limit=30;
 const names={policy_automatic:'Automatik aktiviert',policy_manual:'Manuell aktiviert',manual_confirmed:'Unabhängig bestätigt',automatic_accepted:'Neues Zertifikat automatisch angenommen',automatic_changed:'Geändertes Zertifikat automatisch angenommen',manual_required:'Erneute Bestätigung erforderlich'};
 function name(id){const d=meshView.devices.find(x=>x.id===id);if(!d)return id?'Historisches Gerät · '+dashShort(id):'Vertrauenspolitik';const label=meshLabel(d,meshView.devices.indexOf(d));return meshView.devices.filter((x,i)=>meshLabel(x,i)===label).length>1?label+' · '+dashShort(id):label}
 function options(){const old=device.input.value;device.input.replaceChildren();for(const id of ['',...new Set([...meshView.devices.map(d=>d.id),...events.map(e=>e.device_id).filter(Boolean)])]){const option=node('option',id?name(id):'Alle Geräte');option.value=id;device.input.append(option)}device.input.value=[...device.input.children].some(o=>o.value===old)?old:''}
 function draw(){
  list.replaceChildren();stats.replaceChildren();let lastDay='';
  const selected=events.slice().sort((a,b)=>Date.parse(b.at)-Date.parse(a.at)).filter(e=>(!device.input.value||device.input.value===e.device_id)&&(!date.input.value||new Date(e.at).toLocaleDateString('sv-SE')===date.input.value));
  for(const [key,label] of [['automatic_accepted','Neu angenommen'],['automatic_changed','Änderung angenommen'],['manual_confirmed','Manuell bestätigt']]){const card=node('div');card.append(node('strong',String(selected.filter(e=>e.action===key).length)),node('small',label));stats.append(card)}
  stats.setAttribute('aria-label','Ereignisse im gewählten Filter');
  for(const e of selected.slice(0,limit)){
   const t=new Date(e.at),day=t.toLocaleDateString('de-DE');if(day!==lastDay){list.append(node('h4',day));lastDay=day}
   const row=node('details',undefined,'fmhc-trust-event'),summary=node('summary');row.setAttribute('data-trust-state',e.action==='manual_confirmed'?'confirmed':['automatic_accepted','automatic_changed','manual_required'].includes(e.action)?'warning':'neutral');
   const event=node('span');event.append(credentialTrustIcon(e.action==='manual_confirmed'),node('span',names[e.action]||'Unbekanntes Vertrauensereignis'));
   summary.append(node('small',t.toLocaleTimeString('de-DE')),node('strong',name(e.device_id)),event);row.append(summary);
   const detail=node('div',undefined,'body');detail.append(node('p','Zeitpunkt: '+t.toLocaleString('de-DE')),node('p','Vertrauensentscheidung: '+(names[e.action]||'Unbekannt')),node('small','Technischer Ereignistyp: '+e.action));row.append(detail);list.append(row);
  }
  if(!selected.length)list.append(node('p','Keine passenden Ereignisse.','muted'));more.hidden=selected.length<=limit
 }
 device.input.onchange=date.input.onchange=()=>{limit=30;draw()};options();draw();
 let key=JSON.stringify([events,meshView.devices.map(meshLabel)]);return next=>{const nextKey=JSON.stringify([next,meshView.devices.map(meshLabel)]);if(nextKey===key)return;key=nextKey;events=next;options();draw()};
}
async function meshForget(){
 if(meshBusy()||!managedActive()||!confirm('Gespeicherte Mesh-Einrichtung mit Geräten, Kennwörtern, Zertifikaten und Messkonfiguration entfernen? Historische Daten und Einstellungen in separaten Speichern bleiben bestehen, ihre Wiederzuordnung ist nicht garantiert. FMHC und FRITZ!-Geräte bleiben unverändert. Eine erneute Einrichtung ist erforderlich.'))return;
 setBusy(true);
 try{await request('/api/managed/forget','POST',{confirmed:true,revision:meshView.revision});meshView={state:'loading'};meshDiagnostics.clear();await meshLoad();meshNav('dashboard');meshMsg('Mesh-Einrichtung zurückgesetzt. FMHC und FRITZ!-Geräte unverändert.')}catch(ex){meshMsg('Entfernen fehlgeschlagen: '+ex.message)}finally{setBusy(false)}
}
function meshAddForm(){
 if(meshBusy()||!managedActive())return;
 const ep=meshField('HTTPS-Endpunkt','https://'),name=meshField('Vorläufige Bezeichnung'),box=node('div',undefined,'target'),actions=node('div',undefined,'actions');
 actions.append(meshButton('Gerät hinzufügen und speichern',async()=>{
  const edits=meshEdits();edits.push({id:'',name:name.input.value.trim(),endpoint:ep.input.value.trim(),fingerprint:'',mode:'none',trust:false});
  await meshSave(meshEditBody(edits))
 },false),meshButton('Abbrechen',()=>box.remove()));
 box.append(name.l,ep.l,actions);$('managed-device-editor').append(box);ep.input.focus()
}
async function meshRun(kind,d,feedback){
 if(meshBusy()||!managedActive())return;
 if(kind==='extended'&&(!meshView.devices.length||meshView.devices.some(x=>!isHTTPS(x.endpoint)))){meshMsg('Extended Discovery benötigt ausschließlich gespeicherte HTTPS-Ziele.');return}
 if((kind==='telemetry'||kind==='peer_qualification')&&(!meshView.devices.length||!isHTTPS(meshView.devices[0].endpoint))){meshMsg('Mesh-Telemetrie benötigt den gespeicherten HTTPS-Master.');return}
 if(d&&kind!=='latency'&&!isHTTPS(d.endpoint)){meshMsg('Für diese Aktion ist ein HTTPS-Ziel erforderlich.');return}
 if(kind==='throughput'&&!d.configured){meshMsg('Zugangsdaten für dieses Gerät fehlen.');return}
 if(kind==='throughput'&&!confirm('Aktive TCP-Messung für '+d.endpoint+'? Bis zu 16 MiB / 5 Sekunden, kann laufende Verbindungen belasten. Nur bereits aktivierter lokaler Dienst.'))return;
 if(kind==='peer_qualification'&&!confirm('Einmalige lesende WLAN-Stationsquellen-Diagnose auf gespeicherten HTTPS-Mesh-Geräten starten? Bei bereits aktivierter automatischer Zertifikatsannahme können lokale Pins qualifizierter Ziele aktualisiert werden. Keine Geräteänderungen und keine Übernahme in die Überwachung.'))return;
 const req={confirmed:true,revision:meshView.revision,kind};
 if(d)req.device_id=d.id;
 if(kind==='throughput')req.throughput_confirmed=true;
 await startRun({confirmed:true,targets:[],mesh_only:kind==='telemetry'||kind==='peer_qualification',auth_only:kind==='auth',latency_only:kind==='latency',throughput_only:kind==='throughput'},[],feedback||{setRunFeedback:meshMsg},req);
 if(currentRun&&currentRun===expectedRun)meshNav('diagnostics')
}
function managedCandidateRender(candidates,scope=''){
 meshCandidates=candidates;meshCandidateScope=scope;
 const existing=new Set(meshView.devices.map(d=>endpointKey(d.endpoint))),seen=new Set();
 const fresh=candidates.filter(c=>{const key=endpointKey('https://'+c.address+':49443');if(existing.has(key)||seen.has(key))return false;seen.add(key);return true});
 const list=$('candidates');list.replaceChildren();
 const add=async cs=>{
  if(meshBusy()||meshView.devices.length+cs.length>16)return;
  if(!confirm(cs.length+' erkannte Geräte dauerhaft übernehmen? Pins und Zugangsdaten müssen anschließend zugeordnet werden.'))return;
  const edits=meshEdits();for(const c of cs)edits.push({id:'',name:c.model,endpoint:'https://'+c.address+':49443',fingerprint:'',mode:'none',trust:false});
  await meshSave(meshEditBody(edits))
 };
 if(fresh.length)list.append(meshButton('Alle neuen Geräte dauerhaft übernehmen',()=>add(fresh),false));
 for(const c of fresh){const line=node('div',undefined,'candidate');line.append(node('span',dashLabel(candidates,c.id,scope)+' · '+c.address),meshButton('Übernehmen',()=>add([c])));list.append(line)}
 if(!fresh.length)list.append(node('p','Keine neuen eindeutigen Geräte zum Übernehmen.','muted'))
}
async function meshInspect(file){
 if(!file||file.size<1||file.size>32768)throw Error('Nur gültige einzelne Zertifikate bis 32 KiB verwenden.');
 const bytes=new Uint8Array(await file.arrayBuffer());return (await request('/api/inspect-certificate','POST',{data:btoa(String.fromCharCode(...bytes))})).json()
}
// Matching uses exact fingerprints, never names, order or merely the observed
// certificate. Duplicate file/target matches are excluded.
function meshMatches(files,observed){
 const counts=new Map(),targets=new Map();
 for(const f of files)counts.set(f.fingerprint,(counts.get(f.fingerprint)||0)+1);
 for(const d of observed)if(d.fingerprint)targets.set(d.fingerprint,(targets.get(d.fingerprint)||0)+1);
 return observed.filter(d=>d.fingerprint&&counts.get(d.fingerprint)===1&&targets.get(d.fingerprint)===1)
}
async function meshBatch(files){
 if(meshBusy()||!managedActive()||!files.length||files.length>16)return;
 if(!confirm('Angebotene Zertifikate der gespeicherten HTTPS-Ziele ohne Zugangsdaten abrufen und mit deinen ausgewählten, unabhängig exportierten Zertifikaten vergleichen?'))return;
 const rev=meshView.revision,ds=meshView.devices.slice();setBusy(true);
 const parsed=[],observed=[];let invalid=0;
 try{
  for(const file of files){try{parsed.push(await meshInspect(file))}catch{invalid++}}
  for(const d of ds){
   if(!isHTTPS(d.endpoint))continue;
   try{const info=await(await request('/api/observe-certificate','POST',{confirmed:true,endpoint:d.endpoint})).json();if(info.trust==='unverified'&&info.fingerprint)observed.push({id:d.id,endpoint:d.endpoint,fingerprint:info.fingerprint})}catch{}
  }
 }finally{setBusy(false)}
 if(meshView.revision!==rev||meshBusy())return;
 const matches=meshMatches(parsed,observed),out=$('managed-cert-result');out.replaceChildren(node('p',matches.length+' eindeutige Treffer · '+invalid+' ungültige Dateien · nicht zugeordnete oder mehrdeutige Pins unverändert.','hint'));
 if(!matches.length)return;
 for(const m of matches)out.append(node('p',m.endpoint+' · '+m.fingerprint,'managed-note'));
 out.append(meshButton('Eindeutige Zuordnungen bestätigen und speichern',async()=>{
  if(meshBusy()||meshView.revision!==rev)return;
  if(!confirm('Bestätige, dass alle oben zugeordneten Zertifikate unabhängig aus den richtigen, vertrauenswürdigen Geräteoberflächen stammen. Geänderte Pins werden ersetzt.'))return;
  const edits=meshEdits();for(const e of edits){const m=matches.find(x=>x.id===e.id);if(m){e.fingerprint=m.fingerprint;e.trust=true}}
  await meshSave(meshEditBody(edits))
 },false))
}
let lastObservationRun='';
function managedObserveState(s){
 if(!managedActive()||(!s.inventory_update&&!s.target_diagnostics?.length)||lastObservationRun===s.run_id)return;
 lastObservationRun=s.run_id;
 for(const d of s.target_diagnostics||[])meshDiagnostics.set(d.device_id,d);
 if(s.inventory_update==='trust_saved'&&s.managed_view?.state==='ready'){meshView=s.managed_view;meshRender();meshMsg('Zertifikatsvertrauen lokal aktualisiert. Automatisch angenommene Pins sind nicht unabhängig verifiziert.')}else if(s.inventory_update==='saved'&&s.managed_view?.revision===meshView.revision){meshView=s.managed_view;meshRender()}else if(s.inventory_update==='not_saved')meshMsg('Messbericht vorhanden, Topologie konnte nicht gespeichert werden.');else if(s.target_diagnostics?.length)meshRender();
}
function managedResult(result){
 meshResult=result;
 // Results remain explicitly tied to the last run, not a live health status.
 // Keep Dashboard as default when the browser is reopened; explicit runs navigate.
}
async function initManaged(){
 for(const k of ['general','security','system'])$('settings-nav-'+k).onclick=()=>settingsCategorySelect(k);
 for(const tab of ['dashboard','inventory','diagnostics','settings'])$('nav-'+tab).onclick=()=>{if(meshTab==='settings'&&tab!=='settings'&&!settingsCanLeave())return;meshNav(tab);if(tab==='dashboard')dashboard2.backMesh()};
 $('managed-discover').onclick=()=>meshRun('discovery');
 $('managed-telemetry').onclick=()=>meshRun('telemetry');
 $('managed-extended').onclick=()=>meshRun('extended');
 $('managed-peer-qualification').onclick=()=>meshRun('peer_qualification');
 $('managed-refresh').onclick=async()=>{if(meshBusy())return;setBusy(true);try{await meshLoad()}catch(ex){meshMsg('Laden fehlgeschlagen: '+ex.message)}finally{setBusy(false)}};
 $('managed-add').onclick=meshAddForm;
 $('managed-cancel').onclick=()=>$('cancel').onclick();
 $('managed-exit').onclick=()=>$('exit').onclick();
 $('managed-show-results').onclick=()=>meshNav('diagnostics');
 $('managed-certs').addEventListener('change',async()=>{const files=Array.from($('managed-certs').files||[]);$('managed-certs').value='';await meshBatch(files)});
 meshNav('dashboard');
 if(typeof rememberedUpdateJob==='function'&&rememberedUpdateJob()){meshNav('settings');settingsCategorySelect('system')}
 try{await meshLoad();if(!managedActive())meshMsg(meshView.state==='legacy'?'Vorhandene Einrichtung kann einmalig übernommen werden.':meshView.state==='none'?'Einmalige Einrichtung erforderlich.':'Geschützte Einrichtung nicht verfügbar.')}
 catch(ex){meshView={state:'blocked'};meshRender();meshMsg('Einrichtung konnte nicht geladen werden: '+ex.message)}
}
