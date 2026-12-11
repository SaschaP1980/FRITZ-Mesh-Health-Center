'use strict';
const $=id=>document.getElementById(id);
let token='',running=false,stopped=false,lastRun='',polling=false;
function node(tag,text,cls){const n=document.createElement(tag);if(text!==undefined)n.textContent=String(text);if(cls)n.className=cls;return n}
function err(s){$('error').textContent=s||''}
function field(name,type,placeholder,value){const label=node('label',name);const input=node('input');input.type=type;input.placeholder=placeholder||'';input.value=value||'';input.autocomplete='off';label.append(input);return {label,input}}
function addTarget(endpoint='',master=false){
 if($('targets').children.length>=16){err('Maximal 16 bestätigte Geräte pro Lauf.');return}
 const row=node('div',undefined,'target'),head=node('div',undefined,'target-head');
 head.append(node('strong',master?'Mesh Master':'Weiteres Gerät'));
 if(!master){const remove=node('button','Entfernen','secondary');remove.type='button';remove.onclick=()=>row.remove();head.append(remove)}
 const inputs=node('div',undefined,'inputs'),e=field('TR-064-Endpunkt','text','https://fritz.box:49443',endpoint),u=field('Benutzername','text','optional'),p=field('Kennwort','password','optional'),f=field('Verifizierter SHA-256-Fingerabdruck (optional)','text','64 Hex-Zeichen, nur für HTTPS');
 const certLabel=node('label','Zertifikat aus vertrauter Geräteoberfläche importieren'),file=node('input');file.type='file';file.accept='.cer,.crt,.der,.pem';certLabel.append(file);
 const note=node('p','Nur ein zuvor unabhängig bestätigtes Gerätezertifikat auswählen. Kein automatischer Vertrauensaufbau.','hint');
 e.input.addEventListener('input',()=>{f.input.value='';file.value='';note.textContent='Endpunkt geändert: Zertifikat erneut bestätigen.'});
 f.input.addEventListener('input',()=>{note.textContent='Manueller Fingerabdruck: nur nach unabhängiger Bestätigung verwenden.'});
 file.addEventListener('change',async()=>{
  const selected=file.files[0],endpointAtImport=e.input.value.trim();file.value='';
  if(!selected)return;
  if(running||!endpointAtImport.startsWith('https://')||selected.size<1||selected.size>32768){err('Nur ein einzelnes HTTPS-Gerätezertifikat bis 32 KiB importieren.');return}
  try{
   const bytes=new Uint8Array(await selected.arrayBuffer());
   const info=await(await request('/api/inspect-certificate','POST',{data:btoa(String.fromCharCode(...bytes))})).json();
   if(running||!row.isConnected||e.input.value.trim()!==endpointAtImport)return;
   if(!confirm('Ziel: '+endpointAtImport+'\nSHA-256: '+info.fingerprint+'\nGültig bis: '+info.not_after+'\nBestätige nur, wenn du dieses Zertifikat unabhängig für genau dieses Gerät geprüft hast.'))return;
   f.input.value=info.fingerprint;note.textContent='Für diesen Endpunkt im laufenden Browser-Tab bestätigt. Serveridentität wird beim Verbindungsaufbau geprüft.';
  }catch(e){err('Zertifikat konnte nicht importiert werden. Nur gültiges einzelnes DER-/PEM-Zertifikat verwenden.')}
 });
 inputs.append(e.label,u.label,p.label,f.label,certLabel);row.append(head,inputs,note);$('targets').append(row);
 row.getTarget=()=>({endpoint:e.input.value.trim(),username:u.input.value,password:p.input.value,fingerprint:f.input.value.trim()});
 row.clearSecret=()=>{p.input.value='';u.input.value=''};
 if(running)toggle(true);
}
function toggle(v){running=v;$('start').disabled=v||!$('confirm').checked||!token;$('cancel').disabled=!v;$('add').disabled=v;
 for(const n of $('targets').querySelectorAll('input,button'))n.disabled=v;
 $('confirm').disabled=v;$('probe').disabled=v;
}
async function request(path,method='GET',body){
 const headers={'X-FMHC-Token':token};const options={method,headers,cache:'no-store',credentials:'omit'};
 if(body!==undefined){headers['Content-Type']='application/json';options.body=JSON.stringify(body)}
 const r=await fetch(path,options);if(!r.ok)throw Error('Anfrage fehlgeschlagen (HTTP '+r.status+').');return r;
}
function table(headers,rows){const wrap=node('div',undefined,'scroll'),t=node('table'),thead=node('thead'),hr=node('tr');headers.forEach(x=>hr.append(node('th',x)));thead.append(hr);t.append(thead);const body=node('tbody');rows.forEach(row=>{const tr=node('tr');row.forEach((value,i)=>{const td=node('td',value??'—');if(value==='verified_read')td.className='verified_read';if(value==='error'||value==='inaccessible')td.className='inaccessible';tr.append(td)});body.append(tr)});t.append(body);wrap.append(t);return wrap}
function stat(label,value){const n=node('div',undefined,'stat');n.append(node('strong',value),node('span',label));return n}
const diagnosticText={
 tls_untrusted_root:'Zertifikat nicht vertrauenswürdig. Zertifikat aus der vertrauten Geräteoberfläche importieren.',
 tls_hostname_mismatch:'Zertifikat passt nicht zum Zielnamen. Endpunkt und unabhängig bestätigtes Gerätezertifikat prüfen.',
 tls_certificate_invalid:'Zertifikat ungültig oder abgelaufen. Datum und Gerätezertifikat prüfen.',
 tls_pin_invalid:'Fingerabdruck ungültig. SHA-256 oder Zertifikatsdatei prüfen.',
 tls_pin_mismatch:'Gerätezertifikat stimmt nicht mit dem bestätigten Fingerabdruck überein. Nicht ungeprüft erneut bestätigen.',
 tls_handshake_error:'TLS-Handshake fehlgeschlagen.',
 tcp_connection_refused:'TCP-Verbindung abgewiesen. Lokalen Endpunkt prüfen.',
 transport_timeout:'Zeitlimit bei der Kommunikation überschritten.',
 dns_resolution_error:'Lokaler Zielname konnte nicht aufgelöst werden.',
 http_redirect_denied:'HTTP-Weiterleitung wurde blockiert.',
 http_client_error:'HTTP-Clientfehler beim Lesezugriff.',
 http_server_error:'Gerät meldet einen HTTP-Serverfehler.',
 http_unexpected_status:'Unerwarteter HTTP-Status.',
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
 const r=result.report,ds=r.devices||[],ms=r.measurements||[];if(r.run_id===lastRun)return;lastRun=r.run_id;
 $('results').classList.remove('hidden');$('exports').classList.remove('hidden');$('run-status').textContent=r.completion_status;
 const caps=ds.flatMap(d=>d.capabilities||[]);
 $('summary').replaceChildren(stat('Geräte',ds.length),stat('Lesend verifiziert',caps.filter(c=>c.status==='verified_read').length),stat('Angeboten',caps.filter(c=>c.status==='advertised').length),stat('Unbekannt / Fehler',caps.filter(c=>!['verified_read','advertised'].includes(c.status)).length));
 const scope=r.target_scope||{};if(scope.mesh_snapshot_available)$('summary').append(stat('Mesh direkt geprüft',scope.directly_verified_mesh_members+' / '+scope.mesh_members));
 $('summary').append(stat('Mesh-Schema',r.mesh_schema||'—'));
 renderLinksAndRadios(ds);
 $('devices').replaceChildren();
 for(const d of ds){
  const detail=node('details'),s=node('summary',(d.model||'unknown')+' · '+d.role+' · '+d.reachability+' · '+d.id);
  const b=node('div',undefined,'body');b.append(node('p','Firmware: '+d.firmware+' · Parent: '+(d.parent_id||'—')+' · Uplink: '+d.uplink+' · Evidenz: '+d.parent_evidence,'muted'));
  const failures=[...new Set((d.capabilities||[]).map(c=>c.error_class).filter(x=>diagnosticText[x]))];for(const code of failures)b.append(node('p',diagnosticText[code]+' ('+code+')','hint'));
  b.append(table(['Service','Action / Feld','Status','Wert','Einheit','Instanz / Grenze'],(d.capabilities||[]).map(c=>[c.service,c.action+(c.field?' / '+c.field:''),c.status,c.value??c.text??'—',c.unit||'—',[c.source,c.evidence_ref,c.direction,c.limits,c.error_class,c.peer_id,c.interface?.mode,c.interface?.band].filter(Boolean).join(' · ')])));detail.append(s,b);$('devices').append(detail)
 }
 $('candidates').replaceChildren();
 for(const c of result.candidates||[]){const row=node('div',undefined,'candidate'),label=node('span',c.model+' · '+c.address+' · '+c.id),b=node('button','Zur Zielliste','secondary');b.onclick=()=>{if(!running){addTarget('https://'+c.address+':49443');$('targets').lastElementChild.scrollIntoView({block:'center',behavior:'smooth'})}};row.append(label,b);$('candidates').append(row)}
 if(!(result.candidates||[]).length)$('candidates').append(node('p','Keine eindeutigen lokalen Kandidaten gefunden. Manuelle Ziele sind möglich.','muted'));
 const fmt=v=>typeof v==='number'?v.toFixed(2):'—';
 $('measurements').replaceChildren(table(['Gerät','Status','Versuche','Gesendet','Antworten','Timeouts','Fehler','Ø RTT (ms)','Verlust (%)','Ø Δ RTT (ms)'],ms.map(m=>[m.device_id,m.status,m.attempted,m.sent,m.received,m.timeouts,m.errors,fmt(m.mean_rtt_ms),fmt(m.loss_percent),fmt(m.mean_adjacent_variation_ms)])));
 $('limits').replaceChildren(...(r.limitations||[]).map(l=>node('li',l)));
}
async function poll(){if(stopped||polling||!token)return;polling=true;
 try{const s=await(await request('/api/status')).json();toggle(s.running);
 const p=s.progress||{};$('counter').textContent=(p.completed||0)+' / '+(p.total||0);$('progress').max=Math.max(1,p.total||0);$('progress').value=p.completed||0;
 $('status').textContent=s.running?'Discovery läuft':s.result?'Lauf beendet':'Bereit';$('phase').textContent=p.phase||'Noch kein Lauf gestartet.';
 if(s.result)render(s.result)
 }catch(e){if(!stopped)err('Lokaler Server nicht erreichbar oder Sitzung abgelaufen.')}finally{polling=false}
}
async function download(path,name,body){
 try{const r=await request(path,body===undefined?'GET':'POST',body),blob=await r.blob(),url=URL.createObjectURL(blob),a=node('a');a.href=url;a.download=name;document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000)}catch(e){err(e.message)}
}
$('add').onclick=()=>addTarget();$('confirm').onchange=()=>toggle(running);
$('start').onclick=async()=>{err('');const rows=[...$('targets').children],cfg={targets:rows.map(r=>r.getTarget()),confirmed:$('confirm').checked,probe:$('probe').checked};
 toggle(true);lastRun='';$('results').classList.add('hidden');$('exports').classList.add('hidden');
 try{await request('/api/start','POST',cfg);rows.forEach(r=>r.clearSecret());$('confirm').checked=false;await poll()}catch(e){err(e.message);toggle(false)}
};
$('cancel').onclick=async()=>{try{await request('/api/cancel','POST',{});$('phase').textContent='Abbruch angefordert.'}catch(e){err(e.message)}};
$('exit').onclick=async()=>{if(!confirm('Anwendung und eventuell aktiven Lauf beenden?'))return;try{await request('/api/shutdown','POST',{});stopped=true;toggle(true);$('status').textContent='Anwendung beendet';$('phase').textContent='Dieser Browser-Tab kann geschlossen werden.'}catch(e){err(e.message)}};
$('json').onclick=()=>download('/api/export/json','fmhc-report.json');
$('markdown').onclick=()=>download('/api/export/markdown','fmhc-report.md');
$('raw').onclick=()=>{if(confirm('Dieser lokale Export kann private IP- und MAC-Adressen enthalten. Nicht weitergeben oder hochladen. Fortfahren?'))download('/api/export/local','fmhc-local-private.json',{confirmed:true})};
addTarget('https://fritz.box:49443',true);
(async()=>{try{token=(await(await request('/api/session')).json()).token;toggle(false);await poll();setInterval(poll,700)}catch(e){err('Sitzung konnte nicht initialisiert werden.')}})();