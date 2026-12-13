'use strict';
const $=id=>document.getElementById(id);
let token='',running=false,stopped=false,lastRun='',polling=false,busy=false;
let lastKind='',historyReady=false;
let monitorState=null,monitorPending=false;
const monitorActive=()=>monitorState?.active===true;
function monitorToggle(){
 const busyUI=busy||startPending||monitorPending||stopped||!token;
 const canStart=!!monitorState&&!monitorActive()&&!running&&!busyUI&&historyReady&&typeof managedActive==='function'&&managedActive()&&!credentialUnavailable();
 $('monitor-start').disabled=!canStart;
 $('monitor-stop').disabled=busyUI||!monitorActive()||monitorState.phase==='stopping';
 $('monitor-interval').disabled=!canStart;$('monitor-probe').disabled=!canStart;
}
function renderMonitor(m){
 monitorState=m||null;
 const phase={stopped:'Gestoppt',starting:'Startet',collecting:'Mesh Master wird abgefragt',probing:'Ergänzende ICMP-Prüfung',waiting:'Wartet auf nächsten Zyklus',stopping:'Stop angefordert',blocked:'Angehalten'};
 const reasons={stop_requested:'Vom Benutzer gestoppt',shutdown:'Anwendung wird beendet',history_unavailable:'Historie nicht verfügbar',history_write_failed:'Speichern fehlgeschlagen – Monitoring angehalten',configuration_changed:'Einrichtung geändert oder nicht lesbar – Monitoring angehalten',master_invalid:'Master-Konfiguration ungültig',master_access_blocked:'Master-Zugriff blockiert – Einrichtung prüfen, dann erneut ausdrücklich starten',run_id_unavailable:'Lauf-ID nicht verfügbar',snapshot_unavailable:'Kein vollständiger Mesh-Snapshot'};
 const fmt=t=>t?new Date(t).toLocaleString('de-DE'):'–';
 $('monitor-status').textContent=m?(phase[m.phase]||'Unbekannt')+' · '+m.cycles+' Zyklen · '+m.available+' verfügbar · '+m.unavailable+' Datenlücken'+(m.reason?' · '+(reasons[m.reason]||m.reason):'')+(m.last_error_class?' · '+m.last_error_class:''):'Monitoringstatus nicht verfügbar.';
 $('monitor-times').textContent=m&&m.session_id?'Intervall: '+(m.interval_seconds/60)+' Min. · Letzter Start: '+fmt(m.last_started_at)+' · Letztes Ende: '+fmt(m.last_finished_at)+' · Nächster Abruf: '+fmt(m.next_at)+(m.last_finished_at?' · Dauer: '+(m.last_duration_ms/1000).toFixed(2)+' s':''):'';
 const p=m?.last_probe;
 $('monitor-probe-status').textContent=p?'Letzte ICMP-Prüfung · Inventarposition '+p.target_position+' · '+fmt(p.at)+' · '+p.status+' · '+p.received+'/'+p.sent+' Antworten'+(p.mean_rtt_ms!=null?' · Ø '+p.mean_rtt_ms.toFixed(2)+' ms':'')+(p.loss_percent!=null?' · '+p.loss_percent.toFixed(1)+' % Verlust':'')+' · Pfad/Identität nicht verifiziert':m?.probe_enabled?'Noch kein ergänzender ICMP-Nachweis.':'Ergänzende ICMP-Prüfung deaktiviert.';
 monitorToggle();
}
let credentialProvider=null;
const credentialUnavailable=()=>credentialProvider?.available===false;
function renderCredentialProvider(info){
 credentialProvider=info||null;
 const description=info?.provider==='windows_dpapi'&&info.available?'Windows DPAPI schützt die Datei für den aktuellen Benutzer.':info?.available?'Der aktive Plattformanbieter schützt die Profildatei.':'Kein geschützter Profilspeicher für diese Plattform verfügbar. Kein Klartext-Fallback.';
 $('credential-provider').textContent=description;$('managed-provider').textContent=description;
}
let epoch=0,startPending=false,currentRun='',expectedRun='',priorReportID='',activeRow=null;
const targetRows=()=>[...$('targets').children];
function endpointKey(value){try{const u=new URL(value);return u.protocol+'//'+u.host.toLowerCase()}catch{return value.trim()}}
function isHTTPS(value){try{return new URL(value).protocol==='https:'}catch{return false}}
function refreshVantage(){
 const prior=$('vantage-target').selectedOptions[0]?.rowRef;
 const list=targetRows(),unknown=node('option','Unbekannt / nicht in der Liste');unknown.value='0';
 $('vantage-target').replaceChildren(unknown);
 list.forEach((row,i)=>{const o=node('option',(i+1)+' · '+row.getTarget().endpoint);o.value=String(i+1);o.rowRef=row;$('vantage-target').append(o);if(row===prior)o.selected=true});
 if(!prior||!list.includes(prior))$('vantage-target').value='0';
}
function currentConfig(){return {targets:targetRows().map(r=>r.getTarget()),confirmed:false,probe:$('probe').checked,measurement_context:{source_target:Number($('vantage-target').value)||0,medium:$('vantage-medium').value}}}
function pinsReady(){return targetRows().every(r=>r.pinReady())}
function authTestConfig(row){return {targets:[row.getTarget()],confirmed:false,probe:false,auth_only:true,measurement_context:{source_target:0,medium:'unknown'}}}
function authText(a){
 if(!a)return 'Nicht geprüft';
 const fields=[diagnosticText[a.outcome]||a.outcome];
 if(a.initial_http_status)fields.push('HTTP '+a.initial_http_status+(a.retry_attempted?' → '+(a.final_http_status||'keine Antwort'):''));
 if(a.scheme&&a.scheme!=='none')fields.push('Verfahren: '+a.scheme);
 if(a.algorithm)fields.push('Algorithmus: '+a.algorithm);
 if(a.qop)fields.push('qop: '+a.qop);
 if(a.retry_attempted)fields.push('Ein Digest-Anmeldeversuch');
 if(a.soap_fault_code)fields.push('SOAP-Fehlercode: '+a.soap_fault_code);
 return fields.join(' · ');
}
function setBusy(value){busy=value;toggle(running)}
function addCandidate(c){
 const ep='https://'+c.address+':49443';
 if(targetRows().some(r=>endpointKey(r.getTarget().endpoint)===endpointKey(ep)))return false;
 if(targetRows().length>=16)return false;
 addTarget(ep,false,{},c.model);return true;
}
function node(tag,text,cls){const n=document.createElement(tag);if(text!==undefined)n.textContent=String(text);if(cls)n.className=cls;return n}
function err(s){$('error').textContent=s||''}
function field(name,type,placeholder,value){const label=node('label',name);const input=node('input');input.type=type;input.placeholder=placeholder||'';input.value=value||'';input.autocomplete='off';label.append(input);return {label,input}}
function addTarget(endpoint='',master=false,initial={},model=''){
 if($('targets').children.length>=16){err('Maximal 16 bestätigte Geräte pro Lauf.');return}
 const row=node('div',undefined,'target'),head=node('div',undefined,'target-head');
 head.append(node('strong',master?'Mesh Master':model||'Weiteres Gerät'));
 if(!master){const remove=node('button','Entfernen','secondary');remove.type='button';remove.onclick=()=>{if(!running&&!busy){row.remove();refreshVantage();toggle(false)}};head.append(remove)}
 const inputs=node('div',undefined,'inputs'),e=field('TR-064-Endpunkt','text','https://fritz.box:49443',endpoint),u=field('Benutzername','text','optional'),p=field('Kennwort','password','optional',initial.password),f=field('Verifizierter SHA-256-Fingerabdruck (optional)','text','64 Hex-Zeichen, nur für HTTPS',initial.fingerprint);
 u.input.value=initial.username||'';
 const pinCheck=node('input');pinCheck.type='checkbox';pinCheck.checked=!!initial.fingerprint;
 const pinLabel=node('label',undefined,'check');pinLabel.append(pinCheck,node('span','Fingerabdruck unabhängig für genau diesen Endpunkt bestätigt.'));
 const observe=node('button','Angebotenes Zertifikat anzeigen','secondary');observe.type='button';
 const observation=node('div',undefined,'hint hidden');let observed='';
 observe.onclick=async()=>{
  if(running||busy||!token)return;
  const endpointAtObservation=e.input.value.trim();
  if(!isHTTPS(endpointAtObservation)||!confirm('Zertifikat dieses eigenen lokalen HTTPS-Ziels ohne Zugangsdaten abrufen? Dies ist noch keine Identitätsprüfung.'))return;
  setBusy(true);observation.classList.remove('hidden');observation.textContent='Zertifikat wird gelesen …';observed='';
  try{
   const result=await(await request('/api/observe-certificate','POST',{endpoint:endpointAtObservation,confirmed:true})).json();
   if(!row.isConnected||e.input.value.trim()!==endpointAtObservation)return;
   if(result.error_class){observation.textContent=diagnosticText[result.error_class]||result.error_class;return}
   if(result.trust!=='unverified'||!result.fingerprint)throw Error('Ungültige Zertifikatsbeobachtung');
   observed=result.fingerprint;
   observation.textContent='NICHT VERIFIZIERT · SHA-256: '+observed+' · Gültig bis: '+result.not_after+'. Vergleiche mit einem unabhängig bestätigten Gerätezertifikat. Kein automatischer Import.';
  }catch(ex){observation.textContent='Zertifikatsbeobachtung fehlgeschlagen: '+ex.message}finally{setBusy(false)}
 };
 const certLabel=node('label','Zertifikat aus vertrauter Geräteoberfläche importieren'),file=node('input');file.type='file';file.accept='.cer,.crt,.der,.pem';certLabel.append(file);
 const note=node('p','Nur ein zuvor unabhängig bestätigtes Gerätezertifikat auswählen. Kein automatischer Vertrauensaufbau.','hint');
 e.input.addEventListener('input',()=>{row.setRunFeedback('');f.input.value='';file.value='';pinCheck.checked=false;u.input.value='';p.input.value='';observed='';observation.classList.add('hidden');note.textContent='Endpunkt geändert: Zertifikat und Zugangsdaten erneut bestätigen.';if($('vantage-target').selectedOptions[0]?.rowRef===row)$('vantage-target').value='0';refreshVantage();toggle(running)});
 f.input.addEventListener('input',()=>{pinCheck.checked=false;note.textContent='Manueller Fingerabdruck: nur nach unabhängiger Bestätigung verwenden.';toggle(running)});
 pinCheck.onchange=()=>toggle(running);
 file.addEventListener('change',async()=>{
  const selected=file.files[0],endpointAtImport=e.input.value.trim();file.value='';
  if(!selected)return;
  if(running||busy||!isHTTPS(endpointAtImport)||selected.size<1||selected.size>32768){err('Nur ein einzelnes HTTPS-Gerätezertifikat bis 32 KiB importieren.');return}
  setBusy(true);
  try{
   const bytes=new Uint8Array(await selected.arrayBuffer());
   const info=await(await request('/api/inspect-certificate','POST',{data:btoa(String.fromCharCode(...bytes))})).json();
   if(running||!row.isConnected||e.input.value.trim()!==endpointAtImport)return;
   if(observed&&observed!==info.fingerprint){err('Importiertes Zertifikat weicht vom zuletzt angebotenen Zertifikat ab. Ziel und Zertifikat prüfen; kein Pin gesetzt.');return}
   if(!confirm('Ziel: '+endpointAtImport+'\nSHA-256: '+info.fingerprint+'\nGültig bis: '+info.not_after+'\nBestätige nur, wenn du dieses Zertifikat unabhängig für genau dieses Gerät geprüft hast.'))return;
   f.input.value=info.fingerprint;pinCheck.checked=true;note.textContent='Für diesen Endpunkt bestätigt. Serveridentität wird beim Verbindungsaufbau erneut geprüft.';
  }catch(e){err('Zertifikat konnte nicht importiert werden. Nur gültiges einzelnes DER-/PEM-Zertifikat verwenden.')}finally{setBusy(false)}
 });
 const authButton=node('button','Authentifizierung testen','secondary');authButton.type='button';
 const feedback=node('div',undefined,'hint hidden');feedback.role='status';
 row.setRunFeedback=msg=>{feedback.textContent=msg||'';if(msg)feedback.classList.remove('hidden');else feedback.classList.add('hidden')};
 authButton.onclick=async()=>{
  if(running||busy||stopped||!token)return;
  if(!row.pinReady()||!isHTTPS(e.input.value.trim())){row.setRunFeedback('Nicht gestartet: HTTPS-Ziel und eingetragenen Fingerabdruck prüfen.');return}
  await startRun({...authTestConfig(row),confirmed:true},[row],row);
 };
 const throughputButton=node('button','Durchsatz messen','secondary');throughputButton.type='button';
 throughputButton.onclick=async()=>{
  if(running||busy||stopped||!token)return;
  const t=row.getTarget();
  if(!row.pinReady()||!isHTTPS(t.endpoint)||!t.username||!t.password){row.setRunFeedback('Nicht gestartet: HTTPS, Zertifikat und vollständige Zugangsdaten erforderlich.');return}
  if(!confirm('Aktive TCP-Messung für '+t.endpoint+'? Bis zu 16 MiB / 5 Sekunden Datenübertragung (ein Ziel). Kann laufende Verbindungen belasten. Nur bereits aktivierter lokaler Speedtest-Dienst, keine Konfigurationsänderung.'))return;
  await startRun({targets:[t],confirmed:true,probe:false,throughput_only:true,throughput_confirmed:true,measurement_context:{source_target:0,medium:'unknown'}},[row],row);
 };
 inputs.append(e.label,u.label,p.label,f.label,certLabel);row.append(head,inputs,pinLabel,observe,authButton,throughputButton,feedback,observation,note);
 row.getTarget=()=>({endpoint:e.input.value.trim(),username:u.input.value,password:p.input.value,fingerprint:f.input.value.trim()});
 row.pinReady=()=>!f.input.value.trim()||pinCheck.checked;
 row.copyCredentials=(user,pass)=>{if(!isHTTPS(e.input.value.trim())||u.input.value||p.input.value)return false;u.input.value=user;p.input.value=pass;return true};
 row.clearSecret=()=>{p.input.value='';u.input.value=''};
 $('targets').append(row);refreshVantage();toggle(running);
}
function toggle(v){running=v;const locked=v||busy||startPending||monitorPending||stopped||!token,manualLocked=locked||monitorActive();$('start').disabled=manualLocked||!pinsReady();$('cancel').disabled=!v||monitorActive()||stopped||startPending||!currentRun;$('add').disabled=manualLocked;
 for(const id of ['json','markdown','raw'])$(id).disabled=locked||!lastRun||lastRun!==currentRun;
 $('telemetry-json').disabled=locked||!lastRun||lastRun!==currentRun||lastKind!=='mesh_telemetry';
 $('history-export').disabled=locked||!historyReady;
 for(const n of $('targets').querySelectorAll('input,button'))n.disabled=manualLocked;
 for(const id of ['probe','vantage-target','vantage-medium','share-credentials'])$(id).disabled=manualLocked;
 for(const id of ['save-profile','load-profile','delete-profile','keep-credentials'])$(id).disabled=manualLocked||credentialUnavailable();
 for(const n of $('candidates').querySelectorAll('button'))n.disabled=manualLocked;
 if(typeof managedToggle==='function')managedToggle(manualLocked);
 monitorToggle();
}
const startErrors={
 latency_requires_one_target_without_credentials:"Latenztest benötigt genau ein Ziel ohne Zugangsdaten.",
 mesh_telemetry_requires_one_https_master:'Mesh-Telemetrie benötigt genau einen gespeicherten HTTPS-Master.',
 managed_credentials_missing:'Gespeicherte Zugangsdaten fehlen. Bitte unter Einstellungen ergänzen.',
 managed_stale:'Einrichtung wurde geändert. Bitte neu laden.',
 confirm_own_network_and_targets:'Mindestens ein eigenes Ziel muss ausgewählt sein.',
 throughput_requires_confirmed_https_target:'Durchsatzmessung benötigt eine separate Bestätigung, genau ein HTTPS-Ziel und vollständige Zugangsdaten.',
 auth_test_requires_one_https_target:'Der Authentifizierungstest erfordert genau ein HTTPS-Ziel ohne ICMP.',
 measurement_context_invalid:'Messstandort ist ungültig.',
 target_input_invalid:'Endpunkt, Zertifikat oder Eingaben prüfen.',
 provide_both_username_and_password_or_neither:'Benutzername und Kennwort gemeinsam eingeben oder beide leer lassen.',
 run_busy:'Ein anderer Lauf ist aktiv oder die Anwendung wird beendet.',
 run_id_unavailable:'Der Server konnte keine Lauf-ID erzeugen.'
};
async function request(path,method='GET',body,runID=''){
 const headers={'X-FMHC-Token':token};if(runID)headers['X-FMHC-Run-ID']=runID;
 const options={method,headers,cache:'no-store',credentials:'omit'};
 if(body!==undefined){headers['Content-Type']='application/json';options.body=JSON.stringify(body)}
 const r=await fetch(path,options);
 if(!r.ok){
  let message='Anfrage fehlgeschlagen (HTTP '+r.status+').';
  if(path==='/api/start'||path==='/api/throughput'||path==='/api/managed/start'){const code=(await r.text()).trim();if(Object.hasOwn(startErrors,code))message=startErrors[code]}
  const ex=Error(message);ex.httpStatus=r.status;throw ex
 }
 return r;
}
function table(headers,rows){const wrap=node('div',undefined,'scroll'),t=node('table'),thead=node('thead'),hr=node('tr');headers.forEach(x=>hr.append(node('th',x)));thead.append(hr);t.append(thead);const body=node('tbody');rows.forEach(row=>{const tr=node('tr');row.forEach((value,i)=>{const td=node('td',value??'—');if(value==='verified_read')td.className='verified_read';if(value==='error'||value==='inaccessible')td.className='inaccessible';tr.append(td)});body.append(tr)});t.append(body);wrap.append(t);return wrap}
function stat(label,value){const n=node('div',undefined,'stat');n.append(node('strong',value),node('span',label));return n}
const diagnosticText={
 tls_untrusted_root:'Zertifikat nicht vertrauenswürdig. Zertifikat aus der vertrauten Geräteoberfläche importieren.',
 tls_hostname_mismatch:'Zertifikat passt nicht zum Zielnamen. Endpunkt und unabhängig bestätigtes Gerätezertifikat prüfen.',
 tls_certificate_invalid:'Zertifikat ungültig oder abgelaufen. Datum und Gerätezertifikat prüfen.',
 tls_pin_invalid:'Fingerabdruck ungültig. SHA-256 oder Zertifikatsdatei prüfen.',
 tls_pin_mismatch:'Gerätezertifikat stimmt nicht mit dem bestätigten Fingerabdruck überein oder eine unabhängige Bestätigung fehlt. Im Mesh-Management das angebotene Zertifikat auslesen und unabhängig abgleichen.',
 trust_store_failed:'Zertifikat konnte nicht geschützt gespeichert werden. Zugriff wurde blockiert.',
 tls_handshake_error:'TLS-Handshake fehlgeschlagen.',
 tcp_connection_refused:'TCP-Verbindung abgewiesen. Lokalen Endpunkt prüfen.',
 transport_timeout:'Zeitlimit bei der Kommunikation überschritten.',
 dns_resolution_error:'Lokaler Zielname konnte nicht aufgelöst werden.',
 http_redirect_denied:'HTTP-Weiterleitung wurde blockiert.',
 http_client_error:'HTTP-Clientfehler beim Lesezugriff.',
 http_server_error:'Gerät meldet einen HTTP-Serverfehler.',
 http_unexpected_status:'Unerwarteter HTTP-Status.',
 not_tested:'Nicht getestet.',
 not_advertised:'DeviceInfo/GetInfo nicht angeboten.',
 read_authentication_unknown:'Lesezugriff erfolgreich; Authentifizierungsnachweis fehlt.',
 read_without_challenge:'Lesezugriff ohne Digest-Challenge erfolgreich; Zugangsdaten nicht geprüft.',
 digest_read_verified:'Digest-Anmeldeversuch und Lesezugriff erfolgreich.',
 digest_http_200:'HTTP 200 nach Digest; SOAP-Erfolg nicht belegt.',
 http_200_without_challenge:'HTTP 200 ohne Digest; SOAP-Erfolg nicht belegt.',
 http_unauthorized:'HTTP 401: nicht autorisiert.',
 auth_credentials_missing:'HTTP 401: Benutzername oder Kennwort fehlt.',
 auth_challenge_unsupported:'Digest-Verfahren nicht unterstützt; keine unsichere Alternative verwendet.',
 auth_challenge_invalid:'Digest-Challenge fehlt, ist ungültig oder mehrdeutig.',
 auth_digest_rejected:'HTTP 401 nach Digest-Anmeldeversuch. Zugangsdaten, Rechte oder Protokollkompatibilität noch ungeklärt.',
 auth_retry_suppressed:'Weitere Anmeldung nach endgültigem Fehler unterdrückt.',
 http_forbidden:'HTTP 403: Zugriff verweigert; genaue Ursache offen.',
 http_service_unavailable:'HTTP 503: Dienst nicht verfügbar. Weitere SOAP-Abfragen dieses Geräts gestoppt.',
 soap_fault:'SOAP-Fehler; HTTP-Status und SOAP-Code sind getrennt.',
 soap_not_authorized:'SOAP meldet fehlende Autorisierung.',
 authentication_required_or_rejected:'Lesezugriff nicht autorisiert. Zugangsdaten und vorhandene Berechtigungen prüfen.',
 target_not_approved:'Ziel oder Lese-Pfad nicht zugelassen.',
 transport_error:'Nicht näher klassifizierter Transportfehler.'
};
function renderLinksAndRadios(ds){
 const labels=new Map(ds.map(d=>[d.id,d.model+' · '+d.id]));
 const links=new Map(),radios=new Map(),interfaces=new Map();
 for(const d of ds)for(const c of d.capabilities||[]){
  if(c.peer_id&&c.instance){
   const key=d.id+'|'+c.instance,entry=links.get(key)||{device:d.id,peer:c.peer_id,id:c.instance,medium:c.link_medium,fields:{},ctx:c.interface,conflict:false};
   entry.fields[c.field]=c.status==='verified_read'?c.value??null:null;
   entry.conflict ||= c.limits==='conflicting_link_evidence';links.set(key,entry)
  }
  if(c.interface&&!c.peer_id){
   const key=d.id+'|'+c.interface.id,entry=interfaces.get(key)||{device:d.id,ctx:c.interface,fields:{}};
   entry.fields[c.field]=c.status==='verified_read'?c.value??c.text??null:null;interfaces.set(key,entry);
   for(const id of c.interface.radio_ids||[]){const rk=d.id+'|'+id,group=radios.get(rk)||{device:d.id,id,members:new Set()};group.members.add(c.interface.id);radios.set(rk,group)}
  }
 }
 const rate=v=>typeof v==='number'?(v/1000).toFixed(1):'—';
 $('links').replaceChildren(table(['Gerät','Gegenstelle','Medium / Link','TX Mbit/s','RX Mbit/s','RCPI dBm','RSNI dB','Funkband / Evidenz'],[...links.values()].map(l=>[labels.get(l.device)||l.device,labels.get(l.peer)||l.peer,l.medium+' · '+l.id,rate(l.fields.current_link_rate_tx),rate(l.fields.current_link_rate_rx),l.fields.rcpi,l.fields.rsni,[l.ctx?.band,l.conflict?'Widersprüchliche Linkdaten':''].filter(Boolean).join(' · ')||'—'])));
 $('radios').replaceChildren(table(['Gerät','Gemeldete Radio-ID','Zugeordnete logische Schnittstellen'],[...radios.values()].map(g=>[labels.get(g.device)||g.device,g.id,[...g.members].join(', ')])),table(['Gerät','Logische Schnittstelle','Modus','Radio-Zuordnung','Band / Kontext','Kanal','Auslastung %','Breite'],[...interfaces.values()].map(i=>[labels.get(i.device)||i.device,i.ctx.id,i.ctx.mode,(i.ctx.radio_ids||[]).join(', ')||'unbekannt',i.ctx.band+' / '+i.ctx.channel_context,i.fields.current_channel,i.fields.channel_utilization,i.fields.channel_width])));
}
function render(result){
 const r=result.report,ds=r.devices||[],ms=r.measurements||[];
 $('results').classList.remove('hidden');$('exports').classList.remove('hidden');
 $('result-context').textContent=(r.run_id===priorReportID?'Vorheriger Bericht (kein neuer Lauf bestätigt) · ':'Lauf · ')+r.run_id;
 $('export-context').textContent=$('result-context').textContent;
 if(r.run_id===lastRun)return;lastRun=r.run_id;lastKind=r.run_kind;
 for(const id of ['telemetry-json','telemetry-export-hint'])$(id).classList.toggle('hidden',lastKind!=='mesh_telemetry');
 $('run-status').textContent=r.completion_status;
 const caps=ds.flatMap(d=>d.capabilities||[]);
 $('summary').replaceChildren(stat('Mesh-Mitglieder',r.target_scope?.mesh_members||0),stat('Lesend verifiziert',caps.filter(c=>c.status==='verified_read').length),stat('Angeboten',caps.filter(c=>c.status==='advertised').length),stat('Unbekannt / Fehler',caps.filter(c=>!['verified_read','advertised'].includes(c.status)).length));
 const scope=r.target_scope||{};if(scope.mesh_snapshot_available)$('summary').append(stat('Mesh direkt geprüft',scope.directly_verified_mesh_members+' / '+scope.mesh_members));
 $('summary').append(stat('Mesh-Schema',r.mesh_schema||'—'));
 $('result-title').textContent=r.run_kind==='mesh_telemetry'?'Mesh-Master-Telemetrie':r.run_kind==='latency_test'?'Gezielte Latenzmessung':r.run_kind==='throughput_test'?'Begrenzte TCP-Durchsatzmessung':r.run_kind==='authentication_test'?'Gezielter Authentifizierungstest':'Capability-Matrix';
 $('auth-description').textContent=r.run_kind==='mesh_telemetry'?'Nur der Master wurde abgefragt. Authentifizierung bezieht sich auf den Mesh-List-SOAP-Aufruf, nicht auf Repeater. Abrufzeit ist nicht Geräte-Messzeit.':'Die erste DeviceInfo/GetInfo-Abfrage dient als Vorprüfung. Ein erfolgreicher Zugriff ohne Challenge belegt keine Prüfung der Zugangsdaten. Nach endgültiger Ablehnung werden weitere geschützte Aufrufe übersprungen; HTTP 503 beendet weitere SOAP-Aufrufe des Ziels.';
 if(r.run_kind==='mesh_telemetry')$('summary').append(stat('Abrufdauer (s)',((new Date(r.ended_at)-new Date(r.started_at))/1000).toFixed(2)));
 const t=r.throughput;
 $('throughput-result').replaceChildren();
 if(t){
  const labels={complete:'TCP-Übertragung abgeschlossen',endpoint_disabled:'TCP-Messdienst deaktiviert',endpoint_not_advertised:'Messdienst nicht angeboten',endpoint_unsafe:'Lokaler Messport oder WAN-Status nicht sicher bestätigt',authentication_unverified:'Authentifizierung nicht verifiziert',preflight_failed:'Vorprüfung fehlgeschlagen',counter_unavailable:'Empfangszähler nicht verfügbar',transfer_incomplete:'Übertragung nicht vollständig',time_limited:'Zeitlimit erreicht (begrenzte Messung)',cancelled:'Abgebrochen'};
  $('throughput-result').append(node('p',labels[t.outcome]||t.outcome,'hint'),table(['Messgröße','Wert'],[['TCP-Bytes an Socket übergeben',t.bytes_written],['Schreibdauer (s)',t.write_seconds??'—'],['Sender-Schreibrate (Mbit/s)',typeof t.sender_kbit_s==='number'?(t.sender_kbit_s/1000).toFixed(2):'—'],['Empfänger-Zählerdifferenz (Bytes)',t.receiver_delta_bytes??'—'],['Empfänger-Messfenster (s)',t.receiver_window_seconds??'—'],['Aggregierte Empfangsrate (Mbit/s)',typeof t.receiver_aggregate_kbit_s==='number'?(t.receiver_aggregate_kbit_s/1000).toFixed(2):'—'],['Empfangsevidenz',t.receiver_evidence]]),node('p','Keine verifizierte Nutzdatenrate eines einzelnen Streams. Empfängerstatistik umfasst ggf. andere Tests und Protokoll-Overhead. Kein Nachweis der maximalen Pfadkapazität.','muted'));
 }
 $('auth-summary').replaceChildren(table(['Gerät','Authentifizierungsvorprüfung','Unterdrückte Abfragen'],ds.map(d=>[d.model+' · '+d.id,authText(d.auth_preflight),(d.capabilities||[]).filter(c=>['auth_blocked','service_unavailable'].includes(c.limits)).length])));
 renderLinksAndRadios(ds);
 $('devices').replaceChildren();
 for(const d of ds){
  const detail=node('details'),s=node('summary',(d.model||'unknown')+' · '+d.role+' · '+d.reachability+' · '+d.id);
  const b=node('div',undefined,'body');b.append(node('p','Firmware: '+d.firmware+' · Parent: '+(d.parent_id||'—')+' · Uplink: '+d.uplink+' · Evidenz: '+d.parent_evidence,'muted'));
  const failures=[...new Set((d.capabilities||[]).map(c=>c.error_class).filter(x=>diagnosticText[x]))];for(const code of failures)b.append(node('p',diagnosticText[code]+' ('+code+')','hint'));
  b.append(node('p','Authentifizierung: '+authText(d.auth_preflight),'hint'));
  b.append(table(['Service','Action / Feld','Status','Wert','Einheit','Instanz / Grenze','Authentifizierung'],(d.capabilities||[]).map(c=>[c.service,c.action+(c.field?' / '+c.field:''),c.status,c.value??c.text??'—',c.unit||'—',[c.source,c.evidence_ref,c.direction,c.limits,c.error_class,c.peer_id,c.interface?.mode,c.interface?.band].filter(Boolean).join(' · '),c.authentication?authText(c.authentication):'—'])));detail.append(s,b);$('devices').append(detail)
 }
 $('candidates').replaceChildren();
 const masterIDs=new Set(ds.filter(d=>d.role==='master').map(d=>d.id));
 const candidates=(result.candidates||[]).filter(c=>!masterIDs.has(c.id));
 if(typeof managedActive==='function'&&managedActive()){managedCandidateRender(candidates)}else{
 if(candidates.length){
  const all=node('button','Alle erkannten Mesh-Geräte übernehmen','secondary');
  all.onclick=()=>{if(!running&&!busy){const count=candidates.filter(c=>addCandidate(c)).length;err(count?count+' zusätzliche Ziele übernommen. Zertifikate individuell prüfen.':'Keine weiteren eindeutigen Ziele hinzuzufügen.');toggle(false)}};
  $('candidates').append(all);
 }
 for(const c of candidates){const row=node('div',undefined,'candidate'),label=node('span',c.model+' · '+c.address+' · '+c.id),b=node('button','Zur Zielliste','secondary');b.onclick=()=>{if(!running&&!busy){if(addCandidate(c))$('targets').lastElementChild.scrollIntoView({block:'center',behavior:'smooth'});else err('Ziel bereits vorhanden oder Zielliste voll.')}};row.append(label,b);$('candidates').append(row)}
 if(!candidates.length)$('candidates').append(node('p','Keine zusätzlichen eindeutigen lokalen Kandidaten gefunden. Manuelle Ziele sind möglich.','muted'));
 }
 const modelLabels=new Map(ds.map(d=>[d.id,d.model]));
 $('attempts').replaceChildren(table(['Ziel-Nr.','Mesh-Kandidat','Versuchs-ID','Identitätsevidenz','TR-064-Beschreibung','Fehler','ICMP'],(r.target_attempts||[]).map(a=>[a.index,a.candidate_id?(modelLabels.get(a.candidate_id)||'')+' · '+a.candidate_id:'—',a.device_id,a.identity_evidence,a.tr064_status,diagnosticText[a.error_class]||a.error_class,a.probe_status])));
 const mc=r.measurement_context||{};
 $('vantage-result').textContent=mc.source_target?'Messstandort: Ziel '+mc.source_target+' · '+mc.medium+' (Nutzerangabe, kein verifizierter Paketpfad).':'Messstandort nicht angegeben.';
 toggle(running);
 const fmt=v=>typeof v==='number'?v.toFixed(2):'—';
 $('measurements').replaceChildren(table(['Gerät','Status','Versuche','Gesendet','Antworten','Timeouts','Fehler','Ø RTT (ms)','Verlust (%)','Ø Δ RTT (ms)'],ms.map(m=>[m.device_id,m.status,m.attempted,m.sent,m.received,m.timeouts,m.errors,fmt(m.mean_rtt_ms),fmt(m.loss_percent),fmt(m.mean_adjacent_variation_ms)])));
 $('limits').replaceChildren(...(r.limitations||[]).map(l=>node('li',l)));
 if(typeof managedResult==='function')managedResult(result);
}
function validRunID(id){return typeof id==='string'&&/^[a-f0-9]{32}$/.test(id)}
function hideReport(){$('results').classList.add('hidden');$('exports').classList.add('hidden')}
function renderHistory(h){
 historyReady=h?.state==='ready';
 if(!h){$('history-status').textContent='Lokale Historie nicht verfügbar.';$('history-range').textContent='';return}
 const states={saved:'Letzter Lauf gespeichert.',duplicate:'Lauf bereits gespeichert.',not_saved:'Letzter Lauf nicht gespeichert.',committed_with_error:'Lauf geschrieben, Speicherprüfung oder Bereinigung fehlgeschlagen.'};
 const errors={history_locked_or_unavailable:'Historie ist gesperrt oder nicht zugänglich (gegebenenfalls läuft eine zweite Instanz).',history_record_corrupt:'Beschädigte Historie erkannt. Keine vorhandenen Datensätze überschrieben.',history_schema_unsupported:'Nicht unterstützte Historienversion. Keine vorhandenen Datensätze überschrieben.',history_write_failed:'Lokaler Schreibvorgang fehlgeschlagen.',history_retention_failed:'Aufbewahrungsgrenze konnte nicht durchgesetzt werden.'};
 $('history-status').textContent=(historyReady?'Speicher bereit':'Speicher blockiert oder nicht verfügbar')+' · '+h.records+' Datensätze · '+(h.bytes/1048576).toFixed(2)+' MiB'+(h.last_write?' · '+(states[h.last_write]||h.last_write):'')+(h.error?' · '+(errors[h.error]||'Speicherfehler: '+h.error):'');
 $('history-range').textContent=h.oldest_stored_at&&h.newest_stored_at?'Gespeichert: '+new Date(h.oldest_stored_at).toLocaleString('de-DE')+' – '+new Date(h.newest_stored_at).toLocaleString('de-DE')+' · Entfernt seit Start: '+h.pruned_this_process:'Noch keine gespeicherten Läufe.';
}
let lastHealthRenderKey='';
function renderHealth(h){
 const status=$('health-status'),details=$('health-details');
 const states={unknown:'Nicht bewertbar',stale:'Veraltet',learning:'Lernphase',observed:'Keine anhaltende untere Abweichung beobachtet',watch:'Beobachtungshinweis',correlated_deviation:'Korrelierte Abweichung',not_assessed:'Nicht direkt bewertet',persistent:'Anhaltend unter Referenzgrenze',unscaled:'Anhaltend niedriger, Streuung null',trend:'Fallender Trend',single_deviation:'Einzelne Abweichung'};
 const reasons={no_history_records:'Keine gespeicherten Messungen',history_unavailable:'Historie nicht verfügbar',history_write_failed:'Speichern fehlgeschlagen',history_latest_run_mismatch:'Historie nicht dem jüngsten Lauf zugeordnet',latest_snapshot_unavailable:'Letzter Snapshot nicht verfügbar',clock_not_ordered:'Zeit nicht geordnet',acquisition_too_old:'Abruf zu alt',no_eligible_links:'Keine geeigneten Verbindungen',no_eligible_metrics:'Keine geeigneten Messreihen',incomplete_metric_evidence:'Messwerte unvollständig',insufficient_reference_samples:'Zu wenige Referenzwerte',insufficient_contiguous_samples:'Zu wenige zusammenhängende Werte',same_direction_rate_and_signal_persistent:'Rate und Signal derselben Richtung anhaltend unter Referenz',isolated_or_unscaled_observation:'Einzelmetrik oder nicht skalierbare Abweichung',no_persistent_lower_deviation_observed:'Kein anhaltender Rückgang in bewerteten Reihen',missing_or_conflicting_value:'Wert fehlt oder widersprüchlich',three_below_reference_bound:'Drei Werte unter Referenzgrenze',zero_mad_persistent_lower_values:'Referenzstreuung null; schwacher Hinweis',decreasing_recent_values:'Drei jüngste Werte fallen',latest_below_reference_bound:'Letzter Wert unter Referenzgrenze',no_persistent_lower_deviation:'Kein anhaltender unterer Rückgang',invalid_statistic:'Statistik ungültig'};
 const boundary={snapshot_gap:'Datenlücke',comparison_boundary:'Neue Vergleichskette (z. B. Neustart oder Konfigurationswechsel)',topology_or_source_changed:'Topologie oder Quelle geändert',firmware_or_channel_changed:'Firmware oder Kanalkontext geändert',acquisition_gap:'Abrufabstand zu groß oder Zeit ungeordnet'};
 if(!h||h.schema_version!==1){status.textContent='Health-Bewertung nicht verfügbar.';details.replaceChildren();lastHealthRenderKey='';return}
 const fmt=v=>typeof v==='number'&&Number.isFinite(v)?v.toLocaleString('de-DE',{maximumFractionDigits:2}):'—';
 status.textContent=(states[h.state]||'Nicht bewertbar')+' · '+(h.mode==='active_session'?'Abgeschlossener Monitoringzyklus':'Historischer Befund, kein Live-Status')+' · '+(reasons[h.reason]||'Bewertungsgrund unbekannt')+' · '+h.continuity_records+'/'+h.window_records+' zusammenhängende Abrufe'+(h.history_truncated?' · Fenster begrenzt':'')+(h.boundary?' · '+(boundary[h.boundary]||'Vergleichsgrenze'):'')+(h.acquired_at?' · Abruf '+new Date(h.acquired_at).toLocaleString('de-DE')+' · Alter '+fmt(h.age_seconds)+' s / Budget '+fmt(h.max_age_seconds)+' s':'');
 const key=JSON.stringify([h.run_id,h.state,h.reason,h.mode,h.freshness,h.continuity_records,h.boundary]);
 if(key===lastHealthRenderKey)return;lastHealthRenderKey=key;details.replaceChildren();
 const devices=h.devices||[],links=h.links||[];
 const label=id=>{const d=devices.find(x=>x.id===id);return (d?.model||'Gerät')+' · '+String(id||'').slice(-8)};
 if(h.correlation)details.append(node('p','Mehrere auffällige Verbindungen im selben Snapshot. Gemeinsame Quelle oder Messpfad nicht ausgeschlossen. Keine Ursachenfeststellung.','muted'));
 if(devices.length)details.append(table(['Gerät (historische ID)','Direkte Uplink-Beobachtung','Gemeldeter Parent-Pfad','Vorgelagerte Hinweise'],devices.map(d=>[label(d.id),states[d.direct_state]||'Nicht bewertbar',d.path_state==='master'?'Master':d.path_state==='upstream_observation'?'Vorgelagerte Beobachtung':d.path_state==='reported_parent_chain'?'Gemeldete Parent-Kette':'Unklar',(d.upstream_hints||[]).map(id=>String(id).slice(-8)).join(', ')||'—'])));
 for(const l of links){
  const cover={partial:'Abdeckung unvollständig',rate_and_signal_both_directions:'Rate und Signal beider Richtungen',rate_both_directions_only:'Nur Rate beider Richtungen'};
  details.append(node('h4',l.endpoints.map(label).join(' ↔ ')+' · '+l.medium+' · Link '+String(l.id).slice(-8)),node('p',(states[l.state]||'Nicht bewertbar')+' · '+(reasons[l.reason]||'Bewertung unklar')+' · '+(cover[l.coverage]||'Abdeckung unklar'),'muted'));
  if(l.metrics?.length)details.append(table(['Richtung','Messreihe','Bewertung','Referenz n','Median','MAD','Untere Grenze','Letzte Werte'],l.metrics.map(m=>[label(m.from_device_id)+' → '+label(m.to_device_id),m.metric+' ('+m.unit+')',(states[m.state]||'Nicht bewertbar')+' · '+(reasons[m.reason]||'Unklar'),m.baseline_samples,fmt(m.median),fmt(m.mad),fmt(m.lower_bound),(m.recent||[]).map(fmt).join(' / ')||'—'])));
 }
 if(h.channel_utilization?.length)details.append(node('p','Gemeldete Kanalauslastung (nur Kontext; keine Aussage zur tatsächlichen Clientlast): '+h.channel_utilization.map(u=>(u.device_ids||[]).map(label).join(', ')+' '+fmt(u.percent)+' %').join(' · '),'muted'));
}
async function poll(){if(stopped||polling||startPending||monitorPending||!token)return;polling=true;const at=epoch;
 try{
  const s=await(await request('/api/status')).json();
  if(stopped||startPending||monitorPending||at!==epoch)return;
  const id=validRunID(s.run_id)?s.run_id:'';
  if(expectedRun&&id!==expectedRun){
   if(activeRow)activeRow.setRunFeedback('Der bestätigte Lauf ist nicht mehr der aktuelle Serverlauf.');
   activeRow=null;expectedRun='';$('start-feedback').textContent='Der Server meldet einen anderen Lauf. Ergebnisse sind diesem zugeordnet.';
  }
  currentRun=id;renderHistory(s.history);renderMonitor(s.monitor);renderHealth(s.health);toggle(s.running);
  const p=s.progress||{};$('counter').textContent=(p.completed||0)+' / '+(p.total||0);$('progress').max=Math.max(1,p.total||0);$('progress').value=p.completed||0;
  $('status').textContent=s.running?(p.phase==='mesh_telemetry'?'Mesh-Telemetrie läuft':p.phase==='latency_test'?'Latenzmessung läuft':p.phase==='throughput_test'?'Durchsatzmessung läuft':p.phase==='authentication_test'?'Authentifizierungstest läuft':'Lesender Test läuft'):s.result?'Lauf beendet':'Bereit';$('phase').textContent=p.phase||'Noch kein Lauf gestartet.';
  if(!s.running&&id&&s.result?.report?.run_id===id){
   render(s.result);
   if(activeRow&&expectedRun===id){activeRow.setRunFeedback('Lauf beendet ('+s.result.report.completion_status+') · '+id+' · '+ (s.result.report.throughput?.outcome||(s.result.report.run_kind==='mesh_telemetry'?'Mesh-Snapshot · '+(s.result.report.target_scope?.mesh_members||0)+' Mitglieder · '+(s.result.report.target_attempts?.[0]?.error_class||'nur Master abgefragt'):s.result.report.run_kind==='latency_test'?'ICMP · '+(s.result.report.measurements?.[0]?.received??0)+' Antworten':(s.result.report.target_attempts?.[0]?.error_class?(diagnosticText[s.result.report.target_attempts[0].error_class]||s.result.report.target_attempts[0].error_class):authText(s.result.report.devices?.[0]?.auth_preflight)))));activeRow=null}
   if(typeof managedObserveState==='function')managedObserveState(s);
   if(s.monitor?.active&&s.monitor.profile_revision&&typeof managedActive==='function'&&managedActive()&&meshView.revision!==s.monitor.profile_revision){await meshLoad();if(stopped||at!==epoch)return;}
  }else hideReport();
  toggle(s.running)
 }catch(e){if(!stopped&&at===epoch&&!startPending){hideReport();currentRun='';historyReady=false;renderMonitor(null);renderHealth(null);toggle(running);err('Lokaler Server nicht erreichbar oder Sitzung abgelaufen.');if(typeof meshMsg==='function')meshMsg('Lokaler Server nicht erreichbar oder Sitzung abgelaufen.')}}finally{polling=false}
}
async function download(path,name,body){
 const id=lastRun,at=epoch;
 if(running||busy||startPending||stopped||!validRunID(id)||id!==currentRun)return;
 try{const r=await request(path,body===undefined?'GET':'POST',body,id),blob=await r.blob();if(at!==epoch||lastRun!==id||currentRun!==id||running||stopped)return;const url=URL.createObjectURL(blob),a=node('a');a.href=url;a.download=name;document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000)}catch(e){err(e.message)}
}
$('add').onclick=()=>addTarget();
$('share-credentials').onclick=()=>{
 const rows=targetRows(),master=rows[0].getTarget();
 if(running||busy)return;
 if(!master.username||!master.password){err('Zuerst Benutzername und Kennwort des Masters eingeben.');return}
 if(!confirm('Zugangsdaten des Masters für alle derzeit leeren HTTPS-Zugangsfelder übernehmen? Individuelle Angaben bleiben erhalten. Zertifikate werden nicht übernommen.'))return;
 const count=rows.slice(1).filter(r=>r.copyCredentials(master.username,master.password)).length;err(count+' Ziele mit gemeinsamen Zugangsdaten vorbereitet.');
};
$('save-profile').onclick=async()=>{
 if(running||busy||!pinsReady()){err('Zuerst alle eingetragenen Fingerabdrücke bestätigen.');return}
 const keep=$('keep-credentials').checked;
 if(!confirm('Aktuelle Einrichtung lokal im geschützten lokalen Profil speichern und ein vorhandenes Profil ersetzen? '+(keep?'Zugangsdaten werden durch den aktiven Schutzanbieter mitgespeichert.':'Zugangsdaten werden nicht gespeichert.')+' Die Konfiguration wird beim nächsten Lauf erneut geprüft.'))return;
 setBusy(true);
 try{await request('/api/profile/save','POST',{confirmed:true,keep_credentials:keep,config:currentConfig()});err('Lokale Einrichtung gespeichert.')}catch(e){err('Speichern fehlgeschlagen: '+e.message)}finally{setBusy(false)}
};
$('load-profile').onclick=async()=>{
 if(running||busy||!confirm('Gespeicherte lokale Einrichtung laden? Die aktuelle Zielliste wird ersetzt; es startet kein Lauf.'))return;
 setBusy(true);
 try{const cfg=await(await request('/api/profile/load','POST',{confirmed:true})).json();
  $('targets').replaceChildren();cfg.targets.forEach((t,i)=>addTarget(t.endpoint,i===0,t));$('probe').checked=!!cfg.probe;
  $('vantage-target').value=String(cfg.measurement_context?.source_target||0);$('vantage-medium').value=cfg.measurement_context?.medium||'unknown';$('keep-credentials').checked=false;err('Profil geladen. Zielzuordnung und Zugangsdaten vor dem Lauf prüfen.');
 }catch(e){err('Laden fehlgeschlagen: '+e.message)}finally{setBusy(false)}
};
$('delete-profile').onclick=async()=>{
 if(running||busy||!confirm('Nur die lokal gespeicherte Einrichtung löschen? Geräte bleiben unverändert.'))return;
 setBusy(true);try{await request('/api/profile/delete','POST',{confirmed:true});err('Lokales Profil gelöscht. Aktuelle Zielliste bleibt erhalten.')}catch(e){err(e.message)}finally{setBusy(false)}
};
async function startRun(cfg,rows,feedbackRow=null,managedRequest=null){
 if(running||busy||startPending||monitorActive()||monitorPending||stopped||!token||!cfg.confirmed)return;
 const feedback=msg=>{$('start-feedback').textContent=msg;if(feedbackRow)feedbackRow.setRunFeedback(msg)};
 const incomplete=cfg.targets.findIndex(t=>!!t.username!==!!t.password);
 if(incomplete>=0){priorReportID=lastRun;if(lastRun){$('result-context').textContent='Vorheriger Bericht (kein neuer Lauf bestätigt) · '+lastRun;$('export-context').textContent=$('result-context').textContent}feedback('Lauf nicht gestartet: Ziel '+(incomplete+1)+' – '+startErrors.provide_both_username_and_password_or_neither);rows[incomplete].setRunFeedback('Lauf nicht gestartet: '+startErrors.provide_both_username_and_password_or_neither);return}
 const at=++epoch;startPending=true;priorReportID=lastRun;
 targetRows().forEach(r=>r.setRunFeedback(''));
 if(lastRun){$('result-context').textContent='Vorheriger Bericht · neuer Start wird geprüft · '+lastRun;$('export-context').textContent=$('result-context').textContent}
 err('');setBusy(true);feedback('Start wird geprüft …');$('status').textContent='Start wird geprüft';
 try{
  const ack=await(await request(managedRequest?'/api/managed/start':cfg.throughput_only?'/api/throughput':'/api/start','POST',managedRequest||cfg)).json();
  if(stopped||at!==epoch)return;
  if(ack.started!==true||!validRunID(ack.run_id))throw Error('Keine eindeutige Startbestätigung erhalten.');
  rows.forEach(r=>r.clearSecret());currentRun=expectedRun=ack.run_id;priorReportID='';activeRow=feedbackRow;
  hideReport();toggle(true);feedback('Lauf angenommen · '+ack.run_id);$('status').textContent=cfg.mesh_only?'Mesh-Telemetrie läuft':cfg.latency_only?'Latenzmessung läuft':cfg.throughput_only?'Durchsatzmessung läuft':cfg.auth_only?'Authentifizierungstest läuft':'Lesender Test läuft';$('phase').textContent='Start bestätigt · '+ack.run_id;
 }catch(e){
  if(stopped||at!==epoch)return;
  const rejected=e.httpStatus>=400&&e.httpStatus<500;
  feedback((rejected?'Lauf nicht gestartet: ':'Startstatus unklar: ')+e.message);
  if(lastRun){$('result-context').textContent='Vorheriger Bericht (kein neuer Lauf bestätigt) · '+lastRun;$('export-context').textContent=$('result-context').textContent}
  if(!rejected){currentRun='';hideReport()}
  expectedRun='';activeRow=null;toggle(false)
 }finally{
  if(at===epoch){startPending=false;setBusy(false)}
 }
 if(!stopped&&at===epoch)await poll()
}
$('start').onclick=async()=>{if(running||busy||!pinsReady()||stopped||!token)return;await startRun({...currentConfig(),confirmed:true},targetRows())};
$('cancel').onclick=async()=>{const id=currentRun,at=epoch;if(!running||monitorActive()||!id||startPending||stopped)return;try{await request('/api/cancel','POST',{},id);if(at===epoch&&currentRun===id)$('phase').textContent='Abbruch angefordert.'}catch(e){if(at===epoch){err(e.message);if(typeof meshMsg==='function')meshMsg(e.message)}}};
$('exit').onclick=async()=>{if(!confirm('Anwendung und eventuell aktiven Lauf beenden?'))return;try{await request('/api/shutdown','POST',{});stopped=true;epoch++;hideReport();toggle(true);$('status').textContent='Anwendung beendet';$('phase').textContent='Dieser Browser-Tab kann geschlossen werden.'}catch(e){err(e.message)}};
$('json').onclick=()=>download('/api/export/json','fmhc-report.json');
$('telemetry-json').onclick=()=>{if(lastKind==='mesh_telemetry')return download('/api/export/telemetry','fmhc-telemetry.json')};
$('monitor-start').onclick=async()=>{
 if($('monitor-start').disabled)return;
 const minutes=Number($('monitor-interval').value);
 if(!Number.isInteger(minutes)||minutes<1||minutes>60){$('monitor-feedback').textContent='Bitte 1 bis 60 ganze Minuten wählen.';return}
 const probe=$('monitor-probe').checked;
 if(!confirm('Lesendes Monitoring für die gespeicherte Einrichtung starten? Erster Abruf sofort, danach '+minutes+' Minuten Pause.'+(probe?' Zusätzlich rotierende ICMP-Prüfung.':'')))return;
 const at=++epoch;monitorPending=true;toggle(running);$('monitor-feedback').textContent='Start wird geprüft …';
 try{const m=await(await request('/api/monitor/start','POST',{confirmed:true,revision:meshView.revision,interval_seconds:minutes*60,probe})).json();if(at!==epoch||stopped)return;if(!m.active||!validRunID(m.session_id))throw Error('Keine eindeutige Startbestätigung.');expectedRun='';activeRow=null;renderMonitor(m);$('monitor-feedback').textContent='Monitoring gestartet.'}
 catch(e){if(at===epoch&&!stopped)$('monitor-feedback').textContent='Start nicht bestätigt: '+e.message}
 finally{if(at===epoch){monitorPending=false;toggle(running)}}
 if(!stopped&&at===epoch)await poll();
};
$('monitor-stop').onclick=async()=>{
 if($('monitor-stop').disabled||!monitorState?.session_id)return;
 const at=++epoch,id=monitorState.session_id;monitorPending=true;toggle(running);$('monitor-feedback').textContent='Stop wird angefordert …';
 try{const m=await(await request('/api/monitor/stop','POST',{session_id:id})).json();if(at!==epoch||stopped)return;renderMonitor(m);$('monitor-feedback').textContent='Stop angefordert. Laufender Zyklus wird beendet.'}
 catch(e){if(at===epoch&&!stopped)$('monitor-feedback').textContent='Stop nicht bestätigt: '+e.message}
 finally{if(at===epoch){monitorPending=false;toggle(running)}}
 if(!stopped&&at===epoch)await poll();
};
$('history-export').onclick=async()=>{
 if(!historyReady||running||busy||startPending||stopped||!token)return;
 const at=epoch;setBusy(true);
 try{const r=await request('/api/export/history'),blob=await r.blob();if(at!==epoch||stopped||running)return;const url=URL.createObjectURL(blob),a=node('a');a.href=url;a.download='fmhc-history.json';document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000)}catch(e){err(e.message);$('history-status').textContent='Historienexport fehlgeschlagen. Speicherstatus erneut prüfen.'}finally{setBusy(false)}
};
$('markdown').onclick=()=>download('/api/export/markdown','fmhc-report.md');
$('raw').onclick=()=>{if(confirm('Dieser lokale Export kann private IP- und MAC-Adressen enthalten. Nicht weitergeben oder hochladen. Fortfahren?'))download('/api/export/local','fmhc-local-private.json',{confirmed:true})};
addTarget('https://fritz.box:49443',true);
(async()=>{try{const session=await(await request('/api/session')).json();token=session.token;renderCredentialProvider(session.credential_provider);toggle(false);if(typeof initManaged==='function')await initManaged();await poll();setInterval(poll,700)}catch(e){err('Sitzung konnte nicht initialisiert werden.')}})();