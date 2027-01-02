'use strict';

// Keep native top-layer modal semantics; lock only the background.
function fmhcOpenRuleDialog(d){
 if(typeof window==="undefined"){d.showModal();return}
 const vv=window.visualViewport,body=document.body,html=document.documentElement;
 const x=window.scrollX,y=window.scrollY,old=body.getAttribute('style'),oldHtml=html.style.overflow;
 const fit=()=>{const w=vv?.width??window.innerWidth,h=vv?.height??window.innerHeight;
  d.style.setProperty('--rule-vv-x',((vv?.offsetLeft??0)+w/2)+'px');
  d.style.setProperty('--rule-vv-y',((vv?.offsetTop??0)+h/2)+'px');
  d.style.setProperty('--rule-vv-width',Math.max(1,w-24)+'px');
  d.style.setProperty('--rule-vv-height',Math.max(1,h-24)+'px');
 };
 const release=()=>{if(d.fmhcRelease!==release)return;d.fmhcRelease=null;d.removeEventListener('close',onClose);vv?.removeEventListener('resize',fit);vv?.removeEventListener('scroll',fit);window.removeEventListener('resize',fit);
  if(old===null)body.removeAttribute('style');else body.setAttribute('style',old);
  html.style.overflow=oldHtml;window.scrollTo(x,y);d.removeAttribute('data-visual-viewport');};
 body.style.position='fixed';body.style.top=-y+'px';body.style.left=-x+'px';body.style.width='100%';html.style.overflow='hidden';
 d.setAttribute('data-visual-viewport','true');fit();
 vv?.addEventListener('resize',fit);vv?.addEventListener('scroll',fit);window.addEventListener('resize',fit);
 const onClose=()=>{if(!d.open)release()};d.fmhcRelease=release;d.addEventListener('close',onClose);try{d.showModal()}catch(e){release();throw e}
}
// Pure projections of the already acquired evidence; no new device requests.
function fmhcOverallState(states,current,coverage=true){
 if(!current)return states.length?'historical':'unknown';
 if(states.includes('alert'))return 'alert';
 if(states.includes('watch'))return 'watch';
 if(!coverage||!states.length)return 'unknown';
 if(states.includes('ok'))return 'ok';
 return states.includes('unknown')?'unknown':'none';
}
function fmhcNetworkConnection(device,current){
 const ls=Array.isArray(device?.links)?device.links:[];
 return current&&ls.length===1&&ls[0].state==='observed'&&!!ls[0].ap_id&&['LAN','WLAN','PLC'].includes(ls[0].medium);
}


// CP7.2 UX-09: informative dBm display, independent of all Soll/Health logic.
const fmhcSignalLevels=[
 {min:-55,name:'Ausgezeichnet',range:'Ab −55 dBm',description:'Sehr starkes Empfangssignal',bars:4},
 {min:-67,name:'Gut',range:'−67 bis unter −55 dBm',description:'Günstige Empfangsbedingungen',bars:3},
 {min:-75,name:'Mittel',range:'−75 bis unter −67 dBm',description:'Eingeschränkte Signalreserve',bars:2},
 {min:-150,name:'Schwach',range:'Unter −75 dBm',description:'Geringe Signalreserve',bars:1}
];
function fmhcSignalLevel(v){
 if(typeof v!=='number'||!Number.isFinite(v)||v < -150||v > 0)return null;
 return fmhcSignalLevels.find(l=>v>=l.min)
}
function fmhcSignalRange(min,max){const a=fmhcSignalLevel(min),b=fmhcSignalLevel(max);return !a||!b||min>max?'—':a===b?a.name:a.name+'–'+b.name}
function fmhcSignalZones(lo,hi){return fmhcSignalLevels.map((l,i)=>({name:l.name,bars:l.bars,lo:Math.max(lo,l.min),hi:Math.min(hi,i===0?0:fmhcSignalLevels[i-1].min)})).filter(z=>z.hi>z.lo).reverse()}
// Largest integer font size whose measured rectangle fits the inscribed circle.
function fmhcDonutFontSize(diameter,margin,maxSize,measure){
 const available=Math.max(0,diameter-2*margin);
 let lo=1,hi=maxSize,best=0;
 while(lo<=hi){const mid=Math.floor((lo+hi)/2),box=measure(mid);
  if(Math.hypot(box.width,box.height)<=available){best=mid;lo=mid+1}else hi=mid-1}
 return best;
}
function fmhcFitDonut(donut,label){
 if(typeof ResizeObserver==='undefined'||typeof label.getBoundingClientRect!=='function')return;
 const fit=()=>{if(!donut.isConnected){observer.disconnect();return}
  const box=donut.getBoundingClientRect();if(!box.width||!box.height)return;
  // CSS hole inset is 22% on each side.
  const size=fmhcDonutFontSize(Math.min(box.width,box.height)*.56,4,30,n=>{
   label.style.fontSize=n+'px';const r=label.getBoundingClientRect();return {width:r.width,height:r.height};
  });label.style.fontSize=Math.max(1,size)+'px';
 };
 const observer=new ResizeObserver(fit);observer.observe(donut);
}
function fmhcSignalField(f){
 return f&&['tx_rcpi','rx_rcpi'].includes(f.field)&&f.unit==='dBm'&&['reported','verified_read'].includes(f.state)&&f.source==='mesh_json'&&typeof f.value==='string'&&/^-?\d+(?:\.\d+)?$/.test(f.value)?Number(f.value):null;
}
function fmhcSignal(v,rangeHint=''){
 const el=(tag,text,cls)=>{const n=document.createElement(tag);if(text!==undefined)n.textContent=text;if(cls)n.className=cls;return n};
 const level=fmhcSignalLevel(v),root=el('span',undefined,'fmhc-signal'),button=el('button',undefined,'fmhc-signal-button'),tip=el('span',undefined,'fmhc-signal-tooltip');
 function bars(l){const n=el('span',undefined,'fmhc-signal-bars');n.setAttribute('aria-hidden','true');for(let i=0;i<4;i++){const b=el('i');b.setAttribute('data-filled',String(!!l&&i<l.bars));if(l&&i<l.bars)b.setAttribute('data-level',String(l.bars));n.append(b)}return n}
 root.setAttribute('data-quality',level?.name||'Unbekannt');button.type='button';button.setAttribute('aria-label','Empfangssignal: '+(level?v+' dBm, '+level.name:'nicht bewertbar')+'. Richtwerte anzeigen');button.setAttribute('aria-expanded','false');
 button.append(bars(level));tip.setAttribute('role','tooltip');
 tip.append(el('strong',level?'Empfangssignal: '+v+' dBm · '+level.name:'Empfangssignal: nicht bewertbar'));
 for(const l of fmhcSignalLevels){const row=el('span',undefined,'fmhc-signal-row'),text=el('span',undefined,'fmhc-signal-text');row.setAttribute('data-current',String(l===level));text.append(el('strong',l.name),el('small',l.description));row.append(bars(l),text,el('small',l.range));tip.append(row)}
 if(rangeHint)tip.append(el('small',rangeHint,'fmhc-signal-note'));
 tip.append(el('small','Richtwerte, keine Health-Bewertung.','fmhc-signal-note'));
 let pinned=false;
 function set(open){
  root.setAttribute('data-open',String(open));button.setAttribute('aria-expanded',String(open));
  if(open&&typeof button.getBoundingClientRect==='function'&&typeof window!=='undefined'){
   const r=button.getBoundingClientRect(),width=Math.min(380,Math.max(180,window.innerWidth-24));tip.style.width=width+'px';
   tip.style.left=Math.max(12,Math.min(r.left,window.innerWidth-width-12))+'px';
   const h=tip.getBoundingClientRect().height,below=r.bottom+6;
   tip.style.top=Math.max(8,below+h<=window.innerHeight-8?below:r.top-h-6)+'px'
  }
 }
 root.onpointerenter=e=>{if(e.pointerType==='mouse')set(true)};
 root.onpointerleave=e=>{if(e.pointerType==='mouse'&&!pinned)set(false)};
 button.onfocus=()=>set(true);button.onblur=()=>{pinned=false;set(false)};
 button.onclick=()=>{pinned=!pinned;set(pinned)};button.onkeydown=e=>{if(e.key==='Escape'){pinned=false;set(false);e.preventDefault()}};
 root.append(button,tip);return root;
}
function fmhcDecorateTable(t,values,col,count){const cells=t.querySelectorAll('td');values.forEach((v,i)=>{if(v!==undefined)cells[i*count+col]?.append(fmhcSignal(v))});return t}
// ZIP32, UTF-8 filenames, CRC32, optional browser-native raw DEFLATE.
// Store fallback also works on local HTTP and browsers without CompressionStream.
async function fmhcDiagnosticZIP(files){
 const enc=new TextEncoder(),parts=[],central=[];let offset=0,total=0;
 const limit=32*1024*1024;
 const crc=bytes=>{let v=0xffffffff;for(const b of bytes){v^=b;for(let i=0;i<8;i++)v=(v>>>1)^((v&1)?0xedb88320:0)}return (v^0xffffffff)>>>0};
 for(const [name,value] of Object.entries(files)){
  const filename=enc.encode(name),data=enc.encode(JSON.stringify(value,null,name==='history-window.json'?0:2));total+=data.length;
  if(total>limit)throw Error('Diagnose größer als 32 MiB; keine unvollständige Datei erzeugt.');
  let payload=data,method=0;
  if(typeof CompressionStream==='function'){
   try{const packed=new Uint8Array(await new Response(new Blob([data]).stream().pipeThrough(new CompressionStream('deflate-raw'))).arrayBuffer());if(packed.length<data.length){payload=packed;method=8}}catch{}
  }
  const checksum=crc(data),local=new Uint8Array(30),l=new DataView(local.buffer);
  l.setUint32(0,0x04034b50,true);l.setUint16(4,20,true);l.setUint16(6,0x800,true);l.setUint16(8,method,true);l.setUint16(12,33,true);l.setUint32(14,checksum,true);l.setUint32(18,payload.length,true);l.setUint32(22,data.length,true);l.setUint16(26,filename.length,true);
  const c=new Uint8Array(46),v=new DataView(c.buffer);
  v.setUint32(0,0x02014b50,true);v.setUint16(4,20,true);v.setUint16(6,20,true);v.setUint16(8,0x800,true);v.setUint16(10,method,true);v.setUint16(14,33,true);v.setUint32(16,checksum,true);v.setUint32(20,payload.length,true);v.setUint32(24,data.length,true);v.setUint16(28,filename.length,true);v.setUint32(42,offset,true);
  parts.push(local,filename,payload);central.push(c,filename);offset+=local.length+filename.length+payload.length;
 }
 const size=central.reduce((n,x)=>n+x.length,0),end=new Uint8Array(22),e=new DataView(end.buffer),count=central.length/2;
 e.setUint32(0,0x06054b50,true);e.setUint16(8,count,true);e.setUint16(10,count,true);e.setUint32(12,size,true);e.setUint32(16,offset,true);
 return new Blob([...parts,...central,end],{type:'application/zip'});
}
// Dashboard 2.0 is a presentation controller. It does not evaluate health,
// start device requests, infer link identities or mutate stored observations.
function createDashboard2(ui){
 const {get,node,svg,label,shortName,metricName,valueText,unitText,dateText,reasonText,linkContext,table,canRange,readRange}=ui;
 const arr=v=>Array.isArray(v)?v:[];
 const finite=v=>typeof v==='number'&&Number.isFinite(v);
 const cut=(s,n)=>String(s||'').length>n?String(s).slice(0,n-1)+'…':String(s||'');
 const tags={none:['none','Ohne Soll'],ok:['ok','Im Soll'],watch:['watch','Sollabweichung'],alert:['alert','Anforderungsabweichung'],unknown:['unknown','Nicht bewertbar']};
 const healthUnknown=['unknown','Health: nicht bewertbar'];
 const coverageText={complete:'Vollständig (Sollvergleich)',partial:'Unvollständig (Sollvergleich)',missing:'Keine gültige Sollwert-Evidenz',historical:'Nicht aktuell',unqualified:'Identität / Band nicht qualifiziert'};
 const groups={link_rate:'PHY-Linkrate',rcpi:'Empfangssignal',rsni:'Signal-Rausch-Abstand',peer_channel_width:'Peer-Kanalbreite',max_phy:'Maximale PHY-Rate',radio_channel_width:'Radio-Kanalbreite',channel_utilization:'Kanalauslastung',current_channel:'Funkkanal',primary_freq:'Primärfrequenz',streams:'Unterstützte Datenströme'};
 const states={reported:'Gemeldet',verified_read:'Lesend verifiziert',unknown:'Unbekannt',not_tested:'Nicht geprüft',conflicting:'Widersprüchlich',unsupported:'Nicht unterstützt',inaccessible:'Nicht zugänglich',error:'Fehler'};
 let p=null,h=null,c=null,aliasKey='',scope='',selection=null,group='',metric='',zoom=1,window='24h',range=null,rangeMessage='',generation=0,renderKey='',focusTargets=new Map();
 let manual=null,identity=null,context=null,exportReady=false,editorKey='',manualScope=null,manualModal=null;
 let centralRows=[];
 const manualDrafts=new Map();
 let reconnectPending=false,reconnectMessage=null,reconnectModal=null,reconnectCollapseTimer=null;
 const reconnectPresentation=new Map();
 let localClients=null,localZoom=1,localAutoZoom=true,localGraphSize=null;
 let layoutMode='auto',compactActive=false,lastGraphWidth=0;const collapsedBranches=new Set();
 let watched=null,showClients=true,batchDepth=0,drawPending=false,editorPending=false,autoZoom=true,graphSize=null,mapExpanded=null;
 function batch(fn){batchDepth++;try{fn()}finally{batchDepth--;if(!batchDepth){if(drawPending){drawPending=false;draw()}if(editorPending){editorPending=false;renderEditor()}}}}
 function isCurrent(){
  return !!p?.snapshot_run_id&&h?.run_id===p.snapshot_run_id&&p.run_id===h.run_id&&h.mode==='active_session'&&h.freshness==='recent_acquisition';
 }
 function reconnectPaused(){
  const m=context?.monitor;
  return !!p?.snapshot_run_id&&m?.active===true&&['reconnect_queued','reconnecting'].includes(m.phase)&&m.last_run_id===p.snapshot_run_id&&p.run_id===p.snapshot_run_id&&(watched?.active===true&&arr(watched.rows).some(r=>r.profile?.master_id===p.master_id&&r.run_id===p.snapshot_run_id&&r.reconnect?.active===true)||context?.network?.master_id===p.master_id&&context.network.run_id===p.snapshot_run_id&&arr(context.network.rows).some(r=>r.reconnect?.active===true));
 }
 function hasSollSnapshot(){return isCurrent()||reconnectPaused()}
 function devices(){return arr(p?.devices)}
 function links(){const ids=new Set(devices().map(d=>d.id));return arr(p?.links).filter(l=>l.id&&l.endpoints?.length===2&&l.endpoints[0].device_id!==l.endpoints[1].device_id&&l.endpoints.every(e=>ids.has(e.device_id)))}
 function dname(id){const d=devices().find(x=>x.id===id);return d?shortName(p,d):label(devices(),id,p?.master_id)}
 function endpoints(l){return l.endpoints.map(e=>e.device_id)}
 const compareId=(a,b)=>a<b?-1:a>b?1:0;
 const nameOrder=(a,b)=>dname(a).localeCompare(dname(b),'de',{sensitivity:'base',numeric:true})||compareId(a,b);
 const pairKey=l=>JSON.stringify(endpoints(l).slice().sort(compareId));
 // Only paths rooted at the observed master, with qualified parent evidence
 // and an actual observed edge at every hop, establish presentation depth.
 function rootedDepth(){
  const ds=devices(),ls=links(),depth=new Map();
  if(ds.filter(d=>d.id===p?.master_id&&d.role==='master').length!==1)return depth;
  depth.set(p.master_id,0);
  for(let n=0;n<ds.length;n++){
   let changed=false;
   for(const d of ds){
    if(depth.has(d.id)||d.role==='master'||d.parent_evidence!=='inferred_unique_shortest_path'||!depth.has(d.parent_id))continue;
    if(!ls.some(l=>endpoints(l).includes(d.id)&&endpoints(l).includes(d.parent_id)))continue;
    depth.set(d.id,depth.get(d.parent_id)+1);changed=true
   }
   if(!changed)break;
  }
  return depth
 }
 function orderedPeers(l,depth=rootedDepth()){
  const ids=endpoints(l).slice().sort(nameOrder),a=depth.get(ids[0]),b=depth.get(ids[1]);
  if(a!=null&&b!=null&&a!==b)return a<b?ids:ids.reverse();
  return ids
 }
 function linkName(l){return orderedPeers(l).map(dname).join(' ↔ ')}
 function pairName(pair){return pair.peers.map(dname).join(' ↔ ')}
 const bandRank=l=>({'2.4 GHz':0,'5 GHz':1,'6 GHz':2}[bandOf(l)]??(l.medium==='LAN'?3:4));
 function logicalPairs(ls=links()){
  const depth=rootedDepth(),pairs=new Map();
  for(const l of ls){const key=pairKey(l);if(!pairs.has(key)){
    const peers=orderedPeers(l,depth),a=depth.get(peers[0]),b=depth.get(peers[1]);
    pairs.set(key,{key,peers,level:a!=null&&b!=null&&a<b?b:null,links:[]})
   }pairs.get(key).links.push(l)}
  return [...pairs.values()].map(q=>({...q,links:q.links.slice().sort((a,b)=>bandRank(a)-bandRank(b)||compareId(a.id,b.id))})).sort((a,b)=>(a.level??Infinity)-(b.level??Infinity)||nameOrder(a.peers[0],b.peers[0])||nameOrder(a.peers[1],b.peers[1])||compareId(a.key,b.key))
 }
 function pairBandLabels(q){return [...new Set(q.links.map(bandLabel))]}
 function instanceLabel(q,l){
  const band=bandLabel(l),same=q.links.filter(x=>bandLabel(x)===band);
  return band+(same.length>1?' · Instanz '+(same.findIndex(x=>x.id===l.id)+1):'')
 }
 function rateFor(l,a,b){
  const ms=metricRows('link',l.id).filter(m=>m.kind==='legacy'&&m.group==='link_rate'&&m.unit==='kbit/s'&&m.from_device_id===a&&m.to_device_id===b);
  const m=ms.length===1?ms[0]:null,v=m?.valid?frame()?.values?.[m.id]:null;
  return {key:m?.key||'',id:m?.id||'',kbps:finite(v)&&v>=0?v:null,missingReason:ms.length>1?'Mehrere Messreihen für dieselbe Richtung.':'Keine gültige aktuelle PHY-Messung für diese Richtung.'}
 }
 // No sum of opposite directions, duplicate bands, shared interfaces,
 // incomplete snapshots, unknown orientations or unqualified link identities.
 // The history-window truncation flag is not a snapshot-completeness flag.
 // rateFor reads only the unique matching snapshot/master frame, never older frames.
 function pairRates(q){
  if(q.level===null)return [];
  const bands=q.links.map(bandOf),ifaces=q.links.flatMap(l=>l.endpoints.map(e=>e.interface_id));
  const disjoint=q.links.length>1&&bands.every(Boolean)&&new Set(bands).size===bands.length&&ifaces.every(Boolean)&&new Set(ifaces).size===ifaces.length&&new Set(q.links.map(l=>l.id)).size===q.links.length&&q.links.every(l=>qualified(l))&&!p?.series_limited;
  return [[q.peers[0],q.peers[1]],[q.peers[1],q.peers[0]]].map(([from,to])=>{
   const values=q.links.map(l=>rateFor(l,from,to)),valid=values.filter(x=>x.kbps!==null),complete=valid.length===q.links.length;
   const sum=disjoint&&complete&&new Set(valid.map(x=>x.id)).size===valid.length?valid.reduce((n,x)=>n+x.kbps,0)/1000:null;
   return {from,to,valid_links:valid.length,total_links:q.links.length,sum_mbps:sum,single_mbps:q.links.length===1&&complete?valid[0].kbps/1000:null}
  })
 }
 function rateSummary(q,r){
  const v=r.sum_mbps??r.single_mbps;
  if(v!=null)return (r.sum_mbps!=null?'Σ ':'')+v.toLocaleString('de-DE',{maximumFractionDigits:3})+' Mbit/s';
  return r.valid_links+'/'+r.total_links+' Werte · '+(q.links.length>1?'keine qualifizierte Summe':'nicht verfügbar')
 }

 function linkHealth(l){
  if(h?.run_id!==p?.snapshot_run_id)return null;
  const ids=endpoints(l);
  return arr(h.links).find(x=>x.id===l.id&&x.endpoints?.length===2&&ids.every(id=>x.endpoints.includes(id)))||null;
 }
 function deviceHealth(d){return h?.run_id===p?.snapshot_run_id?arr(h.devices).find(x=>x.id===d.id)||null:null}
 function bandOf(l){
  if(l.medium!=='WLAN')return '';
  const bands=l.endpoints.map(e=>{const a=arr(p?.interfaces).filter(i=>i.id===e.interface_id&&i.device_id===e.device_id&&i.channel_context==='valid');return a.length===1?a[0].band:''});
  return bands.length===2&&bands[0]===bands[1]&&['2.4 GHz','5 GHz','6 GHz'].includes(bands[0])?bands[0]:'';
 }
 function targetKey(t){return JSON.stringify([t.master_id,t.link_id,t.band,t.peers])}
 function linkTarget(l){const band=bandOf(l);return band?{master_id:p.master_id,link_id:l.id,band,peers:endpoints(l).slice().sort()}:null}
 function configured(l){
  const t=linkTarget(l);
  return t&&manual?.state==='ready'?arr(manual.entries).find(x=>targetKey(x)===targetKey(t))||null:null;
 }
 function unmatchedTargets(l){
  const t=linkTarget(l);
  return t&&manual?.state==='ready'?arr(manual.entries).filter(x=>x.master_id===t.master_id&&x.band===t.band&&JSON.stringify(x.peers)===JSON.stringify(t.peers)&&x.link_id!==t.link_id&&!arr(p?.links).some(other=>other.id===x.link_id)):[];
 }
 function qualified(l,edit=false){
  return identity?.master_id===p?.master_id&&identity?.snapshot_run_id===p?.snapshot_run_id&&[p.master_id,...endpoints(l)].every(id=>arr(identity.rows).filter(r=>r.id===id&&r.present&&r.qualified&&(!edit||(context?.monitor?.active?manual?.can_edit===true&&r.evidence==='reported_mac':r.can_edit))).length===1);
 }
 function peerReason(m){
  const messages={
   peer_mac_ambiguous:'Peer-MAC-Adresse nicht eindeutig; Abfrage nicht ausgeführt.',
   remote_mld_alias_candidate:'Peer-MAC mehrfach vorhanden: gleiche Geräteidentität mit zusätzlicher virtueller MLD-Schnittstelle als mögliche Ursache. Abfrage weiterhin gesperrt.',
   local_mac_ambiguous:'Lokale WLAN-Schnittstelle nicht eindeutig.',
   source_value_unavailable:m.state==='not_tested'?'Peer-Abfrage nicht ausgeführt; genauer Zuordnungsgrund noch nicht verfügbar.':'Kein verwendbarer Quellwert.',
   no_verified_eligible_service_match:'Kein eindeutig passender, qualifizierter WLAN-Service.',
   service_channel_missing_or_mismatch:'WLAN-Service meldet keinen passenden Kanal.',
   ambiguous_service_match:'Mehrere passende WLAN-Services; Abfrage nicht ausgeführt.',
   peer_reads_disabled:'Zusätzliche Peer-Abfragen deaktiviert.',
   peer_reads_blocked:'Peer-Abfragen wegen einer Sicherheits-/Zugriffsgrenze ausgesetzt.',
   peer_query_budget_exhausted:'Abfragebudget erschöpft.',
   association_not_authenticated:'WLAN-Assoziation nicht als authentifiziert bestätigt.',
   zero_missing_or_invalid:'Quelle liefert keinen gültigen Kanalbreitenwert.',
   endpoint_channel_context_disagrees:'Funkkanal-Kontexte der Endpunkte widersprechen sich.',
   transport_timeout:'Abfragezeit überschritten.'
  };
  return messages[m.diagnostic_reason||m.reason]||(m.state==='not_tested'?'Nicht geprüft; kein näher qualifizierter Grund.':'Keine verifizierte Peer-Kanalbreite.')
 }
 function checkExplanation(ev,x){
  if(x.informational)return 'Zusätzliche Gegenrichtung – nicht Teil der Mesh-Sollbewertung.'+(x.reason?' '+x.reason:'');
  if(x.expected==null)return 'Keine manuelle Sollvorgabe für diese Kennzahl.';
  if(!ev.eligible)return ev.why;
  if(x.conflict)return 'Widersprüchliche Peer-Kanalbreiten; keine eindeutige Bewertung.';
  if(x.status==='unknown')return x.reason||'Kein gültiger Messnachweis.';
  if(x.status==='alert')return x.unit==='Mbit/s'?'Konfigurierte Mindest-PHY-Linkrate unterschritten; Verbindungsaktivität unbekannt, keine Störungsdiagnose.':'Konfigurierte Peer-Kanalbreite weicht ab.';
  return 'Konfigurierte Vorgabe im letzten qualifizierten Abruf erfüllt.'
 }
 function coverageLine(ev){
  const expected=ev.checks.filter(x=>x.expected!=null);
  if(!expected.length)return ev.orphaned?'Sollvorgabe für frühere Link-ID vorhanden – Zuordnung nicht bestätigt.':'Keine manuellen Sollvorgaben.';
  const ok=ev.eligible?expected.filter(x=>x.status==='ok').length:0,watch=ev.eligible?expected.filter(x=>x.status==='alert').length:0;
  return ok+' von '+expected.length+' Anforderungen erfüllt · '+watch+' Sollabweichung(en) · '+(expected.length-ok-watch)+' nicht prüfbar'
 }
 function describeCheck(x){return x.title+': Ist '+(x.actual==null?'unbekannt':x.actual+' '+x.unit)+' / Soll '+(x.unit==='Mbit/s'?'≥ ':'')+x.expected+' '+x.unit}
 function assess(l){
  const t=configured(l),band=bandOf(l),rows=metricRows('link',l.id),checks=[];
  const put=(key,title,actual,expected,unit,match,reason='')=>checks.push({key,title,actual,expected,unit,reason,status:actual==null||expected==null?'unknown':match?'ok':'alert'});
  const peers=orderedPeers(l);
  for(const [a,b] of [[peers[0],peers[1]],[peers[1],peers[0]]]){
   const r=rateFor(l,a,b),v=r.kbps===null?null:r.kbps/1000;
   put(r.key,dname(a)+' → '+dname(b),v,t?.min_rate_mbps??null,'Mbit/s',v>=t?.min_rate_mbps,v==null?r.missingReason:'');
  }
  const widths=rows.filter(m=>m.kind==='collector'&&m.group==='peer_channel_width'&&m.unit==='MHz'&&m.band===band&&m.direction==='query_side'&&m.source==='tr064/GetSpecificAssociatedDeviceInfo');
  // Coverage is per query side, even if a collector row is absent.
  for(const [a,b] of [[peers[0],peers[1]],[peers[1],peers[0]]]){
   const ms=widths.filter(m=>m.device_id===a&&m.peer_id===b),m=ms.length===1?ms[0]:null;
   const v=m?.state==='verified_read'&&['20','40','80','160','320'].includes(m.value)?Number(m.value):null;
   const reason=ms.length>1?'Mehrere Peer-Messwerte für dieselbe Abfrageseite.':m?peerReason(m):context?.monitor?.peer_reads_enabled===false?'Zusätzliche Peer-Abfragen deaktiviert.':'Kein passender Peer-Nachweis für diese Abfrageseite im Abruf.';
   put(m?.key||'','Peer-Kanalbreite · '+dname(a)+' / '+dname(b),v,t?.peer_width_mhz??null,'MHz',v===t?.peer_width_mhz,v==null?reason:'')
  }
  const widthEvidence=checks.filter(x=>x.unit==='MHz'&&x.actual!=null).map(x=>x.actual);
  if(new Set(widthEvidence).size>1)for(const x of checks.filter(x=>x.unit==='MHz')){x.status='unknown';x.conflict=true;x.sideDisagreement=true}
  // Live comparison applies the saved target to the last qualified measurement.

  // Only the qualified upstream-to-downstream Mesh direction is normative.
  const child=devices().find(d=>d.id===peers[1]),depth=rootedDepth();
  const directed=depth.has(peers[0])&&depth.has(peers[1])&&child?.parent_id===peers[0]&&child.parent_evidence==='inferred_unique_shortest_path';
  for(const i of [1,3]){checks[i].expected=null;checks[i].status='unknown';checks[i].informational=true;delete checks[i].conflict}
  if(checks[2].conflict){delete checks[2].conflict;checks[2].status=checks[2].actual==null||checks[2].expected==null?'unknown':checks[2].actual===checks[2].expected?'ok':'alert'}
  const required=checks.filter(x=>x.expected!=null);
  const current=hasSollSnapshot(),eligible=current&&!!band&&qualified(l)&&directed,missing=required.some(x=>x.status==='unknown'),deviation=required.some(x=>x.status==='alert');
  const comparable=required.filter(x=>x.status!=='unknown').length;
  const coverage=!current?'historical':!eligible?'unqualified':!comparable?'missing':missing?'partial':'complete';
  const orphaned=!t&&unmatchedTargets(l).length>0;
  const observation=!current||orphaned?tags.unknown:!required.length?(manual?.state==='ready'&&band&&qualified(l)&&directed?tags.none:tags.unknown):eligible?(deviation?tags.alert:missing?tags.unknown:tags.ok):tags.unknown;
  const why=orphaned?'Gespeicherte Sollvorgabe für frühere Link-ID vorhanden. Identische Schnittstellen nicht nachgewiesen; Sollwerte für aktuelle Verbindung prüfen.':!current?'Kein aktueller abgeschlossener Monitoringzyklus.':!eligible?'Verbindungsidentität oder Frequenzband nicht eindeutig qualifiziert.':!t?'Keine manuellen Sollwerte hinterlegt.':deviation?(missing?'Sollwertabweichung bei unvollständiger Abdeckung.':'Mindestens ein manueller Sollwert weicht ab.'):(missing?'Sollwert oder gültige Messung fehlt.':'Alle erforderlichen manuellen Sollwerte im aktuellen Abruf erfüllt.');
  // Neither CP3 manual references nor M06 supply qualified health evidence.
  // Activity/actual performance are unknown. Never propagate a PHY-only alarm
  // (or a satisfied manual reference as proof of health).
  return {tag:healthUnknown,observation,coverage,activity:'unknown',checks,eligible,why,orphaned};
 }
 function linkTag(l){return assess(l).tag}
 function deviceTag(d){return healthUnknown}
 function aggregateObservations(ls){
  const states=ls.map(l=>assess(l).observation[0]);
  if(states.includes('alert'))return tags.alert;
  if(states.includes('watch'))return tags.watch;
  const required=states.filter(x=>x!=='none');
  if(required.length&&required.every(x=>x==='ok'))return tags.ok;
  if(states.length&&!required.length)return tags.none;
  return tags.unknown
 }
 function localInfrastructureTag(id){
  const d=devices().find(x=>x.id===id);
  if(!d)return tags.unknown;
  if(id===p?.master_id)return tags.none;
  if(!d.parent_id||!rootedDepth().has(id))return tags.unknown;
  const uplink=links().filter(l=>endpoints(l).includes(id)&&endpoints(l).includes(d.parent_id));
  return aggregateObservations(uplink);
 }
 function observationFacts(root,ls){
  const es=ls.map(assess),complete=es.filter(e=>e.coverage==='complete').length;
  facts(root,[['Healthstatus',healthUnknown[1]],['Manueller Sollvergleich',aggregateObservations(ls)[1]],['Sollwertabdeckung',complete+'/'+ls.length+' Links vollständig'],['Verbindungsaktivität','Unbekannt · nicht gemessen']]);
 }
 function element(tag,text,cls){return node(tag,text,cls)}
 function compactPill(t){const n=pill(t);n.textContent=!mapIsCurrent()?'H':({ok:'✓',watch:'!',alert:'×',none:'—',unknown:'?'})[t[0]]||'?';n.title=!mapIsCurrent()?'Historisch / pausiert':t[1];n.setAttribute('aria-label',n.title);return n}
 function pill(t){const n=element('span',t[1],'mesh2-tag');n.setAttribute('data-state',t[0]);return n}
 function activate(n,key,title,action){
  n.setAttribute('data-mesh-focus',key);focusTargets.set(key,n);
  n.onclick=action;n.setAttribute('aria-label',title);
  return n
 }
 function button(title,action,key=title){
  const b=element('button',title,'secondary mesh2-button');b.type='button';
  return activate(b,key,title,action)
 }
 function resetMetric(){group='';metric='';range=null;rangeMessage='';generation++}
 // URL contains only locally pseudonymised IDs, never names, IPs or snapshot indexes.
 const browser=typeof globalThis.window!=='undefined'?globalThis.window:null;
 const publicId=x=>typeof x==='string'&&/^dev-[0-9a-f]{24}$/.test(x);
 function routeFor(sel){
  if(!sel)return '#/dashboard';
  if(!publicId(sel.master)||!['device','client','link','pair','client-link'].includes(sel.type))return null;
  let ids=sel.type==='pair'?JSON.parse(sel.id):sel.type==='client-link'?JSON.parse(sel.id):[sel.id];
  if(sel.type==='client-link'){
   if(ids.length!==5||!ids.slice(0,2).every(publicId)||!['WLAN','LAN'].includes(ids[2])||!['2.4 GHz','5 GHz','6 GHz',''].includes(ids[3])||ids[4]&&!publicId(ids[4]))return null;
  }else if(!ids.every(publicId))return null;
  return '#/dashboard/'+sel.master+'/'+sel.type+'/'+ids.map(encodeURIComponent).join('/');
 }
 function parseRoute(hash){
  if(!hash||hash==='#/dashboard')return null;
  if(hash.length>400)return {type:'invalid'};
  try{
   const a=hash.split('/');if(a[0]!=='#'||a[1]!=='dashboard'||!publicId(a[2]))return {type:'invalid'};
   const type=a[3],ids=a.slice(4).map(decodeURIComponent);
   if(!['device','client','link','pair','client-link'].includes(type)||ids.length!==(type==='pair'?2:type==='client-link'?5:1))return {type:'invalid'};
   const result={type,master:a[2],id:ids.length===1?ids[0]:JSON.stringify(ids)};
   return routeFor(result)===hash?result:{type:'invalid'};
  }catch{return {type:'invalid'}}
 }
 let overviewScroll=null,overviewFocus=null,overviewExpanded=null;
 function switchView(next,write=true){
  const was=selection;
  closeHistoryDialog(false);
  if(!was&&next){overviewScroll={x:browser?.scrollX||0,y:browser?.scrollY||0,left:get('mesh2-graph').scrollLeft||0,top:get('mesh2-graph').scrollTop||0};overviewFocus=document.activeElement?.getAttribute?.('data-mesh-focus')||document.activeElement?.getAttribute?.('data-network-focus')}
  if(!was&&next){overviewExpanded=mapExpanded;localClients='watched';localZoom=1;localAutoZoom=true}
  selection=next;mapExpanded=next?null:was?overviewExpanded:mapExpanded;detailOpen.clear();resetMetric();get('mesh2-detail')?.replaceChildren();
  if(write&&browser?.history){const hash=routeFor(next);if(hash&&browser.location.hash!==hash)browser.history.pushState(null,'',hash)}
  draw(true);
  if(next){get('mesh2-detail')?.focus?.({preventScroll:true});browser?.scrollTo?.(0,0)}
  else if(was){
   const f=focusTargets.get(overviewFocus)||Array.from(get('mesh2-network-rows')?.querySelectorAll('button,span,a')||[]).find(x=>x.getAttribute?.('data-network-focus')===overviewFocus)||get('mesh2-heading');
   f?.focus?.({preventScroll:true});
   if(overviewScroll){get('mesh2-graph').scrollLeft=overviewScroll.left;get('mesh2-graph').scrollTop=overviewScroll.top;browser?.scrollTo?.(overviewScroll.x,overviewScroll.y)}
  }
 }
 function choose(type,id){ui.showDashboard?.();if(type==='device'&&id===p?.master_id){backMesh();return}switchView({type,id,master:p?.master_id||scope})}
 function toggleMapDetails(type,id){const key=type+'|'+id;mapExpanded=mapExpanded===key?null:key;draw(true)}
 function backMesh(){switchView(null)}
 function restoreRoute(){ui.showDashboard?.();const next=parseRoute(browser?.location.hash);if(next?.type==='device'&&next.master===p?.master_id&&next.id===p.master_id){browser?.history?.replaceState(null,'','#/dashboard');switchView(null,false)}else switchView(next,false)}
 function clientLinkKey(e){const o=e.observation;return JSON.stringify([e.id,e.ap,o?.medium,o?.medium==='LAN'?'':o?.band||'',o?.link_id||o?.association_id||''])}
 function chooseClientLink(e){
  const n=networkEntries().find(x=>x.id===e.id);
  const same=arr(n?.device.links).filter(l=>l.ap_id===e.ap&&l.medium===e.observation?.medium&&(l.medium==='LAN'||l.band===e.observation?.band));
  const exact=!e.network&&same.length===1&&publicId(same[0].link_id)?{...e,observation:same[0]}:e;
  choose('client-link',clientLinkKey(exact))
 }
 function syncView(){const detail=get('mesh2-detail'),overview=get('mesh2-overview'),expert=get('dashboard2-expert');if(overview)overview.hidden=!!selection;if(expert)expert.hidden=!!selection;if(detail){detail.hidden=!selection;detail.setAttribute('tabindex','-1')}}
 function chooseGroup(id){group=id;metric='';range=null;rangeMessage='';generation++;draw(true)}
 function chooseMetric(id){metric=id;range=null;rangeMessage='';generation++;draw(true)}
 function svgText(x,y,text,cls,attrs={}){
  const n=svg('text',{x,y,class:cls,...attrs});n.textContent=text;return n;
 }
 function svgButton(kind,id,title,tag,action){
  const key=kind+'|'+id,g=svg('g',{class:'mesh2-'+kind,role:'button',tabindex:0,'data-state':tag[0],'aria-pressed':String(selection?.type===kind&&selection.id===id)});
  activate(g,key,title,action);
  g.onkeydown=e=>{if(e.key==='Enter'||e.key===' '){e.preventDefault();action()}};
  const tip=svg('title',{});tip.textContent=title;g.append(tip);return g;
 }
 function bandLabel(l){
  return l.medium==='WLAN'?(bandOf(l).replace('.',',')||'Band unklar'):(l.medium||'Medium unbekannt');
 }
 
 // CP7.1: exact run/master join, independent of infrastructure graph and health.
 const clientID=id=>typeof id==='string'&&/^dev-[0-9a-f]{24}$/.test(id);
 const clientPurpose={streaming:'Streaming',gaming:'Gaming',custom:'Individuell'};
 const clientMatch={match:'Entspricht Vorgabe',not_configured:'Keine Vorgabe',unknown:'Unbekannt',preference_deviation:'Präferenzabweichung',requirement_deviation:'Anforderungsabweichung'};
 const clientFieldName={cur_data_rate_tx:'Aktuelle Linkrate',cur_data_rate_rx:'Aktuelle Linkrate',max_data_rate_tx:'Maximale Linkrate',max_data_rate_rx:'Maximale Linkrate',tx_rcpi:'Empfangssignal',rx_rcpi:'Empfangssignal',tx_rsni:'Signal-Rausch-Abstand',rx_rsni:'Signal-Rausch-Abstand'};
 const clientDirection={ap_to_client:'AP → Endgerät',client_to_ap:'Endgerät → AP'};
 function clientEntries(){
  if(watched?.state!=='ready'||!p?.master_id)return [];
  const rows=arr(watched.rows).filter(r=>r.profile?.master_id===p.master_id&&clientID(r.profile.client_id));
  if(rows.length>64)return [];
  return rows.filter(r=>rows.filter(x=>x.profile.client_id===r.profile.client_id).length===1).map(row=>{
   const profile=row.profile,o=row.observation,id=profile.client_id;
   const matched=!!p.snapshot_run_id&&p.run_id===p.snapshot_run_id&&row.run_id===p.snapshot_run_id&&
    o?.client_id===id&&o.state==='observed'&&clientID(o.ap_id)&&devices().filter(d=>d.id===o.ap_id).length===1&&
    (o.medium==='LAN'||o.medium==='WLAN'&&['2.4 GHz','5 GHz','6 GHz'].includes(o.band));
   return {id,profile,row,observation:matched?o:null,ap:matched?o.ap_id:null};
  }).sort((a,b)=>String(a.profile.name||'').localeCompare(String(b.profile.name||''),'de')||compareId(a.id,b.id));
 }
 function clientConnectivity(e){
  const o=e.row?.observation;
  const current=!!p?.snapshot_run_id&&p.run_id===p.snapshot_run_id&&e.row?.run_id===p.snapshot_run_id&&watched?.active&&mapIsCurrent();
  if(!current)return ['unknown','Zuordnung unbekannt'];
  if(o?.connectivity==='online')return ['online','Online'];
  if(!e.observation&&o?.connectivity==='offline')return ['offline','Offline'];
  return ['unknown','Zuordnung unbekannt'];
 }
 function clientTag(e){
  if(e.network&&!e.device?.profile)return ['none','Nicht überwacht'];
  if(e.network)return tags.unknown;
  if(!e.observation)return ['unknown',clientConnectivity(e)[1]];
  if(e.row.reconnect?.active===true&&reconnectPaused())return ['unknown','Reconnect läuft'];
  if(!watched.active||!hasSollSnapshot())return ['unknown','Historische Zuordnung'];
  const matches=[e.row.band_match,e.row.ap_match];
  if(matches.includes('requirement_deviation'))return ['alert','Anforderungsabweichung'];
  if(matches.includes('preference_deviation'))return ['watch','Präferenzabweichung'];
  if(matches.every(x=>x==='match'||x==='not_configured'))return ['ok',matches.includes('match')?'Im Soll':'Zulässig'];
  return ['unknown',matches.every(x=>x==='not_configured')?'Keine Sollvorgabe':'Nicht bewertbar'];
 }
 function clientCheck(e,key){
  const state=e.row[key];
  if(!e.observation||!watched.active||!hasSollSnapshot()||e.row.reconnect?.active===true&&reconnectPaused())return tags.unknown;
  return state==='requirement_deviation'?['alert','Anforderung nicht erfüllt']:state==='preference_deviation'?['watch','Präferenz nicht erfüllt']:state==='match'?['ok','Im Soll']:state==='not_configured'?['ok','Zulässig – keine Einschränkung']:tags.unknown
 }
 function statusTable(headers,rows){
  const t=table(headers,rows.map(r=>r.map((v,i)=>i===r.length-1?v[1]:v))),cells=t.querySelectorAll('td');
  t.classList.add('mesh2-responsive-status');cells.forEach((c,i)=>c.setAttribute('data-label',headers[i%headers.length]));
  rows.forEach((r,i)=>{const cell=cells[i*headers.length+headers.length-1],tag=r[r.length-1];if(cell){const b=pill(tag);if(tag[2]){b.setAttribute('title',tag[2]);b.setAttribute('aria-label',tag[1]+': '+tag[2]);b.setAttribute('tabindex','0');cell.setAttribute('title',tag[2]);if(tag[0]==='unknown'||tag[0]==='none')cell.replaceChildren(b,element('small',tag[2],'mesh2-check-reason'));else cell.replaceChildren(b)}else cell.replaceChildren(b)}});
  return t
 }
 function nodeName(x,y,name,width){
  const chars=Array.from(String(name)),first=chars.slice(0,23).join(''),second=chars.slice(23,46).join('')+(chars.length>46?'…':'');
  const label=(yy,txt)=>svgText(x,yy,txt,'mesh2-node-name',{'data-max-width':width});
  return second?[label(y-26,first),label(y-9,second)]:[label(y-15,first)]
 }
 function clientBand(e){return e.observation?.medium==='LAN'?'LAN':(['2.4 GHz','5 GHz','6 GHz'].includes(e.observation?.band)?e.observation.band.replace('.',','):'Band unbekannt')}
 function clientFields(e){return arr(e.observation?.fields).filter(f=>Object.hasOwn(clientFieldName,f.field)&&Object.hasOwn(clientDirection,f.direction)&&f.state==='reported'&&f.source==='mesh_json'&&typeof f.value==='string'&&/^-?\d+(?:\.\d+)?$/.test(f.value)&&Number.isFinite(Number(f.value))&&(f.unit==='kbit/s'?Number(f.value)>=0:['dBm','dB'].includes(f.unit)))}
 function clientValue(f){return (Number(f.value)/(f.unit==='kbit/s'?1000:1)).toLocaleString('de-DE',{maximumFractionDigits:3})+' '+(f.unit==='kbit/s'?'Mbit/s':f.unit)}
 function clientRate(e,dir){
  const fs=clientFields(e).filter(f=>f.field.startsWith('cur_data_rate_')&&f.unit==='kbit/s'&&f.direction===dir);
  return fs.length===1?clientValue(fs[0]).replace(' Mbit/s',''):'—';
 }
 function clientName(e){return e.profile.name||'Endgerät · '+e.id.slice(-6)}
 // FMHC-42: presentation only. A rooted tree uses the same observed parent
 // proof as rootedDepth; non-parent links remain selectable evidence, not paths.
 const mapColumn=580,mapCard=212,mapLabel=320,mapRootX=124;
 const mapIsExpanded=(type,id)=>mapExpanded===type+'|'+id;
 const mapLinkRows=l=>l.medium==='WLAN'?36:20;
 function compactWidthRows(q){return q.links.filter(l=>l.medium==='WLAN'&&assess(l).checks.slice(2).some(c=>c.actual!=null))}
 function pairLabelHeight(q,unbound=false){
  return 8+(mapIsExpanded('pair',q.key)?Math.max(52,q.links.reduce((sum,l)=>sum+mapLinkRows(l),0)):22+compactWidthRows(q).length*16)+(unbound?24:0);
 }
 function horizontalLayout(ds,entries,pairs,localRoot){
  const depth=rootedDepth(),byID=new Map(ds.map(d=>[d.id,d])),children=new Map(),incoming=new Map(),treeKeys=new Set(),pos=new Map(),sections=[],extraPos=new Map();
  const add=(parent,id)=>{if(!children.has(parent))children.set(parent,[]);children.get(parent).push(id)};
  for(const d of ds.slice().sort((a,b)=>nameOrder(a.id,b.id))){
   if(depth.has(d.id)&&d.id!==p.master_id&&byID.has(d.parent_id))add(d.parent_id,d.id);
  }
  for(const q of pairs){
   const [parent,child]=q.peers;
   if(depth.has(parent)&&depth.get(child)===depth.get(parent)+1&&byID.get(child)?.parent_id===parent){
    treeKeys.add(q.key);incoming.set(child,q);
   }
  }
  for(const e of entries)if(e.ap)add(e.ap,'client|'+e.id);
  let cursor=12,maxLevel=0;
  function heading(text){sections.push({text,y:cursor+16});cursor+=30}
  function forest(roots){
   for(const root of roots){
    const slots=[],nodes=[];
    // Every subtree owns a contiguous interval of leaf rows. Its root
    // shares the first child's row; each incoming label reserves its height.
    function visit(id,level){
     const kids=children.get(id)||[],childNodes=[];let slot;
     for(const child of kids){const next=visit(child,level+1);if(!slot)slot=next;childNodes.push(nodes[nodes.length-1])}
     if(!slot){slot={height:104};slots.push(slot)}
     const pair=incoming.get(id);
     slot.height=Math.max(slot.height,pair?pairLabelHeight(pair)+24:104);
     nodes.push({id,level,slot,childNodes});maxLevel=Math.max(maxLevel,level);
     return slot;
    }
    visit(root,0);
    for(const slot of slots){slot.y=cursor+slot.height/2;cursor+=slot.height}
    for(const n of nodes){
     const kids=n.childNodes;
     const y=localRoot&&kids.length?(pos.get(kids[0].id).y+pos.get(kids[kids.length-1].id).y)/2:n.slot.y;
     pos.set(n.id,{x:mapRootX+n.level*mapColumn,y});
    }
    cursor+=14;
   }
  }
  const root=localRoot||p.master_id;
  if(depth.has(root)&&byID.has(root))forest([root]);
  const unbound=ds.filter(d=>!depth.has(d.id)).sort((a,b)=>nameOrder(a.id,b.id));
  if(unbound.length){heading('Infrastruktur ohne belegten Master-Pfad');forest(unbound.map(d=>d.id))}
  const unknown=entries.filter(e=>!e.ap);
  const extras=pairs.filter(q=>!treeKeys.has(q.key));
  if(extras.length){
   heading('Beobachtete Verbindungen ohne eindeutigen hierarchischen Pfad');
   for(const q of extras){const height=pairLabelHeight(q,true);extraPos.set(q.key,{x:18+mapLabel/2,y:cursor+height/2});cursor+=height+18}
  }
  // Unknown clients are deliberately not roots of the connected tree. Give
  // them an independent, rightmost column beginning at the top of the map.
  const baseWidth=Math.max(790,mapRootX*2+maxLevel*mapColumn);
  let w=baseWidth,unknownColumn=null;
  if(unknown.length){
   const x=baseWidth+112,y=12;
   unknownColumn={x,y};
   unknown.forEach((e,i)=>pos.set('client|'+e.id,{x,y:y+72+i*104}));
   w=baseWidth+236;cursor=Math.max(cursor,y+72+(unknown.length-1)*104+61);
  }
  return {w,height:Math.max(160,cursor+8),pos,sections,extraPos,treeKeys,unknownColumn};
 }
 function fmhcPreviewGeometry(preview){
  const nodes=arr(preview.nodes),byId=new Map(nodes.map(n=>[n.id,n])),seen=new Set(),positions=new Map();let row=0,maxDepth=0;
  function visit(id,depth){
   if(seen.has(id)||!byId.has(id))return null;
   seen.add(id);maxDepth=Math.max(maxDepth,depth);
   const kids=nodes.filter(n=>n.parent_id===id).map(n=>visit(n.id,depth+1)).filter(Boolean);
   const y=kids.length?(kids[0].y+kids[kids.length-1].y)/2:65+row++*104;
   const pos={x:mapRootX+depth*mapColumn,y};positions.set(id,pos);return pos;
  }
  visit(preview.master_id,0);
  return {positions,width:Math.max(2*mapRootX+maxDepth*mapColumn,790),height:Math.max(160,row*104+24)};
 }
 function drawPreviewHorizontal(graph,preview){
  const {positions,width,height}=fmhcPreviewGeometry(preview);
  const view=svg('svg',{class:'mesh2-svg fmhc-preview-svg',viewBox:'0 0 '+width+' '+height,role:'img','aria-label':'Zuletzt bekannte Infrastruktur – schematisch, keine Live-Daten'});
  for(const d of arr(preview.nodes)){const a=positions.get(d.parent_id),b=positions.get(d.id);if(a&&b)view.append(svg('path',{d:horizontalRoute(a,b).path,class:'fmhc-preview-edge'}))}
  for(const d of arr(preview.nodes)){const pos=positions.get(d.id);if(!pos)continue;const {x,y}=pos;
   const g=svg('g',{}),title=svg('title',{});title.textContent=d.name;g.append(title,svg('rect',{x:x-106,y:y-43,width:212,height:86,rx:13,class:'mesh2-node-card','data-state':'unknown'}),...nodeName(x-87,y,d.name,174));
   if(d.uplink)g.append(svgText(x-87,y+24,d.uplink,'mesh2-node-sub'));view.append(g);
  }
  graph.append(view);
 }
 function horizontalRoute(parent,child){
  const start=parent.x+mapCard/2,trunk=start+20,end=child.x-mapCard/2;
  return {path:'M '+start+' '+parent.y+' H '+trunk+' V '+child.y+' H '+end,x:end-12-mapLabel/2,y:child.y};
 }
 const mapNeutral=(reason,symbol='?')=>({state:'unknown',reason,symbol});
 const mapStatus=(state,reason)=>({state,reason,symbol:{ok:'✓',watch:'!',alert:'×'}[state]||'?'});
 function mapIsCurrent(){return isCurrent()&&!reconnectPaused()}
 // Preserve CP3's last-completed aggregate status during a reconnect.
 // Per-metric presentation independently labels retained values historical.
 function mapDisplayTag(tag){
  if(!hasSollSnapshot()&&tag[0]!=='unknown')return ['unknown','Letzter Abruf · kein Live-Status'];
  // Same colour vocabulary in the legend and the compact cards; detailed
  // client evaluation and exported preference/requirement states are unchanged.
  return tag[0]==='watch'&&tag[1]==='Präferenzabweichung'?tags.watch:tag;
 }
 function mapCheck(ev,x){
  if(!mapIsCurrent())return mapNeutral('Historischer oder pausierter Abruf','H');
  if(x.conflict)return mapNeutral('Widersprüchliche Peer-Kanalbreiten');
  if(x.expected==null)return mapNeutral(x.informational?'Zusätzliche Gegenrichtung':'Keine manuelle Sollvorgabe','—');
  if(x.actual==null)return mapNeutral(x.reason||'Kein gültiger Messnachweis');
  if(!ev.eligible)return mapNeutral(ev.why);
  return x.status==='ok'||x.status==='alert'?mapStatus(x.status,checkExplanation(ev,x)):mapNeutral(checkExplanation(ev,x));
 }
 function mapClientCheck(e,key){
  if(!mapIsCurrent()||!watched.active)return mapNeutral('Historischer oder pausierter Abruf','H');
  if(!e.observation)return mapNeutral('Keine belegte Zuordnung');
  if(e.row[key]==='not_configured')return mapNeutral('Keine Sollvorgabe','—');
  const tag=clientCheck(e,key);
  return tag[0]==='unknown'?mapNeutral(tag[1]):mapStatus(tag[0],tag[1]);
 }
 function mapMetric(g,x,y,key,label,value,status,cls='mesh2-edge-text',limit=150){
  const text=[label,value].filter(Boolean).join(' '),description=text+' · '+status.reason;
  g.append(svgText(x,y,text+' '+status.symbol,cls+' mesh2-map-metric',{'data-metric':key,'data-state':status.state,'data-max-width':limit,'aria-label':description}));
  return description;
 }
 const mapRate=v=>v==null?'—':v.toLocaleString('de-DE',{maximumFractionDigits:3})+' Mbit/s';
 const mapWidth=v=>v==null?'—':v+' MHz';
 function compactPairBand(q){
  const bands=pairBandLabels(q),known=bands.filter(b=>['2,4 GHz','5 GHz','6 GHz'].includes(b));
  return [...(known.length?['WLAN '+known.map(b=>b.replace(' GHz','')).join(' / ')+' GHz']:[]),...bands.filter(b=>!known.includes(b))].join(' · ');
 }
 function mapAction(graph,key,title,x,y,action,disabled=false,kind='edit',height=32,tag=tags.unknown){
  const g=svgButton('map-action',key,title,tag,()=>{if(!disabled)action()});
  g.setAttribute('aria-disabled',String(disabled));g.setAttribute('data-action',kind);
  g.append(svg('rect',{x:x-16,y:y-height/2,width:32,height,rx:0,class:'mesh2-map-action-bg'}));
  if(kind==='minus'||kind==='plus')g.append(svg('circle',{cx:x,cy:y,r:7,class:'mesh2-map-action-icon'}),svg('path',{d:'M '+(x-4)+' '+y+' h 8'+(kind==='plus'?' M '+x+' '+(y-4)+' v 8':''),class:'mesh2-map-action-icon'}));
  if(kind==='edit')g.append(svg('path',{d:'M '+(x-6)+' '+(y+6)+' l 2 -6 8 -8 4 4 -8 8 -6 2 M '+(x+2)+' '+(y-5)+' l 4 4',class:'mesh2-map-action-icon'}));
  graph.append(g);return g
 }
 function mapActionDivider(g,x,top,height){g.append(svg('path',{d:'M '+x+' '+(top+2)+' v '+(height-4),class:'mesh2-map-action-divider'}))}
 function mapChevron(g,x,y,expanded){
  g.append(svg('path',{d:expanded?'m6 9 6 6 6-6':'m9 6 6 6-6 6',transform:'translate('+(x-10)+' '+(y-10)+') scale(.833333)',class:'mesh2-map-chevron','aria-hidden':'true'}));
 }
 // Presentation only: use the already qualified same-direction aggregation
 // contract, never combine opposite directions, incomplete or ambiguous links.
 function mapForwardSummary(q,unbound){
  const r=unbound?null:pairRates(q)[0],value=r?.sum_mbps??r?.single_mbps??null;
  const states=q.links.map(l=>{const ev=assess(l);return mapCheck(ev,ev.checks[0])});
  const reason=value==null?'Keine qualifizierte PHY-Summe bzw. kein eindeutiger Wert für diese Richtung.':r.sum_mbps!=null?'Summe belegter disjunkter PHY-Raten derselben Richtung; kein Nutzdatendurchsatz.':'Belegte PHY-Rate von links nach rechts.';
  let status;
  if(!mapIsCurrent())status=mapNeutral(reason+' Historischer oder pausierter Abruf','H');
  else if(value==null)status=mapNeutral(reason);
  else if(states.some(x=>x.state==='alert'))status=mapStatus('alert',reason+' Mindestens eine sichtbare PHY-Richtung weicht vom Soll ab.');
  else if(states.some(x=>x.state==='ok')&&states.every(x=>x.state==='ok'||x.symbol==='—'))status=mapStatus('ok',reason+' Alle enthaltenen PHY-Richtungen erfüllen ihr Soll.');
  else status=states.every(x=>x.symbol==='—')?mapNeutral(reason+' Keine Sollvorgabe','—'):mapNeutral(reason+' Sollabdeckung unvollständig');
  return {value,status,aggregate:r?.sum_mbps!=null};
 }
 function pairMapLabel(g,q,x,y,unbound){
  const expanded=mapIsExpanded('pair',q.key),height=pairLabelHeight(q,unbound),left=x-mapLabel/2+10,right=x+6,top=y-height/2,descriptions=[];
  g.setAttribute('aria-expanded',String(expanded));
  g.append(svg('rect',{x:x-mapLabel/2,y:top,width:mapLabel,height,rx:9,class:'mesh2-edge-label'}));
  let yy=top+17;
  if(unbound){g.append(svgText(left,yy,pairName(q),'mesh2-edge-text mesh2-link-heading',{'data-max-width':274}));yy+=24}
  if(!expanded){
   const {value,status,aggregate}=mapForwardSummary(q,unbound),band=compactPairBand(q);
   const hiddenDeviation=q.links.some(l=>{const ev=assess(l);return ev.checks.some((c,i)=>(i>0||value==null)&&mapCheck(ev,c).state==='alert')});
   g.append(svgText(left,yy,band,'mesh2-edge-text mesh2-link-heading',{'data-max-width':hiddenDeviation?126:140}));
   descriptions.push(band,...q.links.map(l=>instanceLabel(q,l)),...q.links.filter(l=>l.medium==='WLAN').map(widthEvidenceText));
   descriptions.push(mapMetric(g,left+150,yy,'rate-forward','→',mapRate(aggregate?Math.round(value):value),status,'mesh2-edge-text',116));
   for(const [i,l] of compactWidthRows(q).entries()){const checks=assess(l).checks.slice(2),label=bandLabel(l)+' · L '+mapWidth(checks[0].actual)+' / R '+mapWidth(checks[1].actual)+(mapIsCurrent()?'':' H');g.append(svgText(left,yy+16*(i+1),label,'mesh2-edge-text',{'data-max-width':274,'aria-label':widthEvidenceText(l)}))}
   if(hiddenDeviation){
    g.append(svgText(left+141,yy,'×','mesh2-map-metric mesh2-hidden-detail-warning',{'data-state':'alert','text-anchor':'end','aria-label':'Sollabweichung in weiteren Verbindungsdetails'}));
    descriptions.push('Sollabweichung in weiteren Verbindungsdetails');
   }
  }else for(const l of q.links){
   const ev=assess(l),checks=ev.checks,band=(l.medium==='WLAN'?'WLAN · ':'')+instanceLabel(q,l);
   g.append(svgText(left,yy,band,'mesh2-edge-text mesh2-link-heading',{'data-max-width':140}));
   descriptions.push(band);
   descriptions.push(mapMetric(g,left+150,yy,'rate-forward','→',mapRate(checks[0].actual),mapCheck(ev,checks[0]),'mesh2-edge-text',116));
   if(l.medium==='WLAN'){
    descriptions.push(mapMetric(g,left,yy+16,'width-left','L:',mapWidth(checks[2].actual),mapCheck(ev,checks[2])));
    descriptions.push(mapMetric(g,right,yy+16,'width-right','R:',mapWidth(checks[3].actual),mapCheck(ev,checks[3]),'mesh2-edge-text',116));
   }
   yy+=mapLinkRows(l);
  }
  const description=pairName(q)+(unbound?' · Hierarchischer Pfad ungeklärt; keine Summe':'')+' · '+descriptions.join(' · ')+' · '+'Detailansicht öffnen';
  g.setAttribute('aria-label',description);
  const title=g.querySelectorAll('title')[0];if(title)title.textContent=description;
 }
 function drawClients(graph,entries,pos){
  for(const e of entries){
   const b=pos.get('client|'+e.id),a=pos.get(e.ap),tag=mapDisplayTag(clientTag(e));
   if(a&&b){
    const {path,x,y}=horizontalRoute(a,b),left=x-mapLabel/2+10,right=x+6,expanded=mapIsExpanded('client',e.id),height=expanded?58:34,top=y-height/2;
    const g=svgButton('client-connection',e.id,dname(e.ap)+' ↔ '+clientName(e),tag,()=>e.multiple?choose('client',e.id):chooseClientLink(e));
    g.setAttribute('data-client-id',e.id);g.setAttribute('data-ap-id',e.ap);g.setAttribute('data-medium',e.observation.medium);
    g.setAttribute('aria-expanded',String(expanded));g.setAttribute('aria-pressed',String(selection?.type==='client'&&selection.id===e.id));
    g.append(svg('path',{d:path,class:'mesh2-client-edge'}),svg('path',{d:path,class:'mesh2-edge-hit'}),svg('rect',{x:x-mapLabel/2,y:top,width:mapLabel,height,rx:9,class:'mesh2-client-label'}));
    const descriptions=[],band=e.multiple?'Mehrere Verbindungen':(e.observation.medium==='WLAN'?'WLAN · ':'')+clientBand(e);
    descriptions.push(mapMetric(g,left,top+(expanded?17:13),'band',band,'',e.network?mapNeutral('Keine konfigurierte Sollbewertung','—'):mapClientCheck(e,'band_match'),'mesh2-client-edge-text',expanded?150:84));
    descriptions.push(mapMetric(g,expanded?right:left,top+(expanded?17:26),'ap','AP','',e.network?mapNeutral('Keine konfigurierte Sollbewertung','—'):mapClientCheck(e,'ap_match'),'mesh2-client-edge-text',expanded?116:84));
    const v=e.multiple?'—':clientRate(e,'ap_to_client'),status=!mapIsCurrent()||(!e.network&&!watched?.active)?mapNeutral('Historischer oder pausierter Abruf','H'):v==='—'?mapNeutral('Keine aktuelle PHY-Messung'):mapNeutral('Keine PHY-Sollvorgabe für Endgeräte','—');
    descriptions.push(mapMetric(g,expanded?left:left+150,top+(expanded?35:22),'rate-forward','→',v==='—'?v:v+' Mbit/s',status,'mesh2-client-edge-text',116));
    const description=dname(e.ap)+' ↔ '+clientName(e)+' · '+descriptions.join(' · ')+' · '+'Detailansicht öffnen';
    const title=g.querySelectorAll('title')[0];if(title)title.textContent=description;g.setAttribute('aria-label',description);
    mapActionDivider(g,x+128,top,height);graph.append(g);
    const disclosure=mapAction(graph,'client-disclosure|'+e.id,expanded?'Verbindungsdetails einklappen':'Verbindungsdetails ausklappen',x+144,y,()=>toggleMapDetails('client',e.id),false,'disclosure',height,tag);
    disclosure.setAttribute('aria-expanded',String(expanded));mapChevron(disclosure,x+144,y,expanded);
    
   }
  }
  for(const e of entries){
   const b=pos.get('client|'+e.id);if(!b)continue;
   const {x,y}=b,tag=mapDisplayTag(clientTag(e)),name=clientName(e),g=svgButton('client',e.id,name+' · '+tag[1],tag,()=>choose('client',e.id));
   g.setAttribute('data-client-id',e.id);g.setAttribute('data-assignment',e.ap?'observed':'unknown');
   const [connectivity,connectivityLabel]=clientConnectivity(e);
   g.setAttribute('data-connectivity',connectivity);
   g.setAttribute('aria-label',name+' · '+connectivityLabel+' · '+tag[1]);
   g.append(svg('rect',{x:x-106,y:y-43,width:212,height:86,rx:13,class:'mesh2-client-card'}),...nodeName(x-87,y,name,151),svgText(x-87,y+9,e.network&&!e.device?.profile?'Endgerät': 'Endgerät · '+(clientPurpose[e.profile.purpose]||'Individuell'),'mesh2-node-sub'),svgText(x-87,y+26,tag[1],'mesh2-node-state'));
   const statusIcon=svg('g',{transform:'translate('+(x+48)+' '+(y+12)+')',class:'mesh2-connectivity-icon',role:'img','aria-label':connectivityLabel});
   const statusTitle=svg('title',{});statusTitle.textContent=connectivityLabel;statusIcon.append(statusTitle);
   const path=connectivity==='offline'?'M5 7a4.5 4.5 0 0 0 0 9h9 M8 3a6 6 0 0 1 8 5 4 4 0 0 1 2 7 M1 1L19 19':connectivity==='online'?'M5 16a4 4 0 0 1-1-8 6 6 0 0 1 12 0 4 4 0 0 1 0 8Z M7 11l2 2 4-5':'M4 5a6 6 0 0 1 12 0c0 3-6 4-6 8 M10 17v1';
   statusIcon.append(svg('path',{d:path,fill:'none',stroke:'currentColor','stroke-width':2,'stroke-linecap':'round','stroke-linejoin':'round'}));
   g.append(statusIcon);mapActionDivider(g,x+74,y-43,86);
   graph.append(g);const profile=monitoredProfile(e),editor=clientEditor(e);
   if(profile){drawMapEdit(graph,editor,'client-edit|'+e.id,x+90,y-21.5,43,tag);mapAction(graph,'client-remove|'+e.id,'Aus Monitoring entfernen',x+90,y+21.5,()=>ui.removeWatch?.(profile),!ui.canRemoveWatch?.(profile),'minus',43,tag)}
   else mapAction(graph,'client-add|'+e.id,editor.title,x+90,y,editor.action,!editor.enabled,'plus',86,tag);
  }
 }

 // Compact graphical detail: only observed endpoints/links and existing qualified values.
 let detailOpen=new Set();
 function fold(root,key,title,fill){
  const el=element('details'),body=element('div',undefined,'body');el.open=detailOpen.has(key);
  el.ontoggle=()=>{if(el.open)detailOpen.add(key);else detailOpen.delete(key)};
  el.append(element('summary',title),body);fill(body);root.append(el);
 }
 function manualEditor(ls){
  const eligible=ls.filter(l=>linkTarget(l)&&qualified(l)),keys=eligible.map(manualDraftKey);
  const enabled=manual?.state==='ready'&&keys.length>0&&new Set(keys).size===keys.length&&logicalPairs(eligible).length===1;
  return {enabled:!!enabled,title:enabled?'Sollvorgaben bearbeiten':'Keine eindeutig qualifizierte WLAN-Verbindung oder Sollwertspeicher nicht verfügbar',action:()=>openManualEditor(ls)}
 }
 function deviceEditor(id){
  const d=devices().find(x=>x.id===id);
  if(!d||id===p?.master_id)return null;
  const depth=rootedDepth();
  return manualEditor(depth.has(id)?links().filter(l=>endpoints(l).includes(id)&&endpoints(l).includes(d.parent_id)):[])
 }
 const enrollmentReasonText={already_monitored:'Bereits überwacht.',watch_store_unavailable:'Überwachungsspeicher nicht verfügbar.',rule_edit_boundary_closed:'Wartephase abwarten.',watch_profile_limit:'Maximale Anzahl überwachter Geräte erreicht.',profile_revision_mismatch:'Konfiguration wurde geändert.',master_mismatch:'Mesh-Zuordnung stimmt nicht überein.',target_mismatch:'Zielgerät stimmt nicht überein.',acquisition_mismatch:'Abrufe stimmen nicht überein.',monitor_session_mismatch:'Monitoring-Sitzung stimmt nicht überein.',enrollment_identity_not_qualified:'Geräteidentität oder Verbindung nicht eindeutig qualifiziert.',snapshot_stale:'Neuen Abruf abwarten.'};
 function enrollmentReason(d){
  if(d?.profile)return 'Entfernen derzeit nicht möglich; Profilbezug und Zyklusgrenze prüfen.';
  const reasons=arr(d?.enrollment_reasons).map(x=>enrollmentReasonText[x]||x);
  return reasons.length?reasons.join(' '):'Keine eindeutige aktuelle Monitoring-Aufnahme möglich.';
 }
 function observedIPv4(d){
  return arr(d?.observed_ipv4).filter(ip=>typeof ip==='string'&&/^\d{1,3}(?:\.\d{1,3}){3}$/.test(ip)&&ip.split('.').every(n=>Number(n)<=255));
 }
 function networkIPLabel(d){
  if(d?.ipv4)return d.ipv4;
  const ips=observedIPv4(d);
  return ips.length?ips.join(', ')+' (nur beobachtet)':'';
 }
 function monitoredProfile(e){return e.network?e.device?.profile:e.profile}
 function clientEditor(e){
  const n=networkEntries().find(x=>x.id===e.id),profile=monitoredProfile(e);
  if(profile){const enabled=!!ui.canEditWatch?.(profile);return {enabled,title:enabled?'Sollvorgaben bearbeiten':'Überwachungsprofil momentan nicht bearbeitbar; aktuellen Profilbezug prüfen',action:()=>{if(ui.canEditWatch?.(profile))ui.editWatch?.(profile)}}}
  const enabled=!!n?.device.can_enroll;
  return {enabled,title:enabled?'Ins Monitoring aufnehmen und Sollvorgaben einstellen':enrollmentReason(n?.device),action:()=>{if(n?.device.can_enroll)ui.addNetworkWatch?.(context.network,e.id)}}
 }
 function drawMapEdit(graph,editor,key,x,y,height=32,tag=tags.unknown){if(editor)mapAction(graph,key,editor.title,x,y,editor.action,!editor.enabled,'edit',height,tag)}
 function editIcon(editor,key){
  if(!editor)return null;
  const b=button('',editor.action,key);b.className='secondary mesh2-pencil';b.disabled=!editor.enabled;b.title=editor.title;b.setAttribute('aria-label',editor.title);
  b.append(networkIcon('edit'));return b
 }
 function appendEdit(root,editor,key){const b=editIcon(editor,key);if(b)root.append(b)}
 function connectionGraphic(root,left,right,channels){
  const box=element('div',undefined,'mesh2-connection-detail');
  function endpoint(e){
   const n=element('div',undefined,'mesh2-connection-endpoint');if(e.tag)n.setAttribute('data-state',e.tag[0]);
   const surface=e.action?button('',e.action,e.key):element('div');
   surface.className='mesh2-endpoint-nav';if(e.action)surface.setAttribute('aria-label',e.name+' – Detailansicht öffnen');surface.append(element('strong',e.name),element('small',e.model||''));n.append(surface);appendEdit(n,e.editor,e.key+'-edit');return n
  }
  const middle=element('div',undefined,'mesh2-connection-bands');
  for(const band of channels){
   const lane=element('div',undefined,'mesh2-connection-lane');lane.setAttribute('data-state',band.tag[0]);
   const surface=band.action?button('',band.action,band.key):element('div');surface.className='mesh2-lane-nav';
   if(band.action)surface.setAttribute('aria-label',band.band+' – Verbindungsdetails öffnen');
   surface.append(element('strong',band.band));
   if(!band.compact||!['—','Unbekannt'].includes(band.forward))surface.append(element('span','→ '+band.forward));
   if(!band.compact||!['—','Unbekannt'].includes(band.reverse))surface.append(element('span','← '+band.reverse));
   if(band.compact&&['—','Unbekannt'].includes(band.forward)&&['—','Unbekannt'].includes(band.reverse))surface.append(element('small','PHY-Raten unbekannt'));
   if(!band.compact)surface.append(element('small',band.tag[1]));
   if(band.compact)lane.className+=' mesh2-connection-lane-compact';lane.append(surface);
   if(band.coverage)lane.append(element('small',band.coverage,'mesh2-band-coverage'));
   for(const issue of band.issues||[]){const n=element('small',issue.text,'mesh2-band-finding');n.setAttribute('title',issue.reason);n.setAttribute('data-state',issue.state);n.setAttribute('tabindex','0');lane.append(n)}
   for(const s of (band.compact&&band.signals?.some(s=>s.value!==null)?band.signals.filter(s=>s.value!==null):band.signals||[])){const info=element('small',s.label+': '+s.text,'fmhc-signal-value');info.append(fmhcSignal(s.value));lane.append(info)}
   appendEdit(lane,band.editor,band.key+'-edit');
   middle.append(lane);
  }
  box.append(endpoint(left),middle,endpoint(right));root.append(box)
 }
 function endpointCard(id){const obj=devices().find(d=>d.id===id);return {name:dname(id),model:obj?.model,action:()=>choose('device',id),key:'detail-device|'+id,editor:deviceEditor(id)}}
 function rateText(l,a,b){const r=rateFor(l,a,b);return r.kbps===null?'Unbekannt':(r.kbps/1000).toLocaleString('de-DE',{maximumFractionDigits:3})+' Mbit/s'}
 function metricSignal(m){
  if(m.group!=='rcpi'||m.unit!=='dBm'||!m.valid)return null;
  return m.kind==='legacy'?frame()?.values?.[m.id]:(/^-?\d+(?:\.\d+)?$/.test(m.value)?Number(m.value):null)
 }
 function linkSignals(l){
  const rows=metricRows('link',l.id).filter(m=>m.group==='rcpi'&&m.unit==='dBm'&&m.kind==='legacy');
  return orderedPeers(l).map((id,i)=>{const to=orderedPeers(l)[1-i],ms=rows.filter(m=>m.from_device_id===id&&m.to_device_id===to),v=ms.length===1?metricSignal(ms[0]):null;return {label:dname(id)+' → '+dname(to),text:fmhcSignalLevel(v)?v+' dBm':'Unbekannt',value:v}})
 }
 function clientSignals(e){
  if(e.observation?.medium!=='WLAN')return [];
  return Object.entries(clientDirection).map(([dir,label])=>{const fs=arr(e.observation.fields).filter(f=>['tx_rcpi','rx_rcpi'].includes(f.field)&&f.direction===dir),v=fs.length===1?fmhcSignalField(fs[0]):null;return {label,text:fmhcSignalLevel(v)?v+' dBm':'Unbekannt',value:v}})
 }
 function pairGraphic(root,q,ls=q.links){
  const tag=aggregateObservations(ls);connectionGraphic(root,{...endpointCard(q.peers[0]),tag:mapDisplayTag(localInfrastructureTag(q.peers[0]))},{...endpointCard(q.peers[1]),tag:mapDisplayTag(localInfrastructureTag(q.peers[1]))},ls.map(l=>{
   const ev=assess(l),issues=ev.checks.filter(x=>x.expected!=null&&(!ev.eligible||x.status!=='ok')).map(x=>({text:describeCheck(x),reason:checkExplanation(ev,x),state:ev.eligible?x.status:'unknown'}));
   return {band:instanceLabel(q,l),forward:rateText(l,q.peers[0],q.peers[1]),reverse:rateText(l,q.peers[1],q.peers[0]),tag:ev.observation,coverage:coverageLine(ev)+(l.medium==='WLAN'?' · '+widthEvidenceText(l):''),issues,signals:l.medium==='WLAN'?linkSignals(l):[],action:()=>choose('link',l.id),key:'graphic-band|'+l.id}
  }));
 }
 function compactChecks(root,ls){
  if(ls.length){const heading=element('div',undefined,'mesh2-rule-heading');heading.append(element('h4','Individuelle Sollvorgaben'));appendEdit(heading,manualEditor(ls),'manual-edit-pair');root.append(heading);
   for(const l of ls){const ev=assess(l),section=element('section',undefined,'mesh2-compact-checks');section.append(element('h5',bandLabel(l)));
    const rows=ev.checks.filter(x=>!x.informational).map(x=>[x.unit==='MHz'?'Mesh-Kanalbreite':'Mindest-PHY · '+x.title,x.expected==null?'—':(x.unit==='Mbit/s'?'≥ ':'')+x.expected+' '+x.unit,x.actual==null?'Unbekannt':x.actual+' '+x.unit,[...(x.expected==null?tags.none:ev.eligible?tags[x.status]:tags.unknown),checkExplanation(ev,x)]]);
    section.append(statusTable(['Kennzahl','Soll','Ist','Bewertung'],rows));
    for(const x of ev.checks.filter(x=>x.informational)){const info=element('p',(x.unit==='MHz'?'Kanalbreite Gegenrichtung':'PHY Gegenrichtung')+': '+(x.actual==null?'Unbekannt':x.actual+' '+x.unit),'mesh2-note');if(x.reason){const why=element('small',' · '+x.reason);why.setAttribute('title',x.reason);info.append(why)}section.append(info)}
    if(ev.orphaned)section.append(element('p',ev.why,'mesh2-note'));root.append(section)
   }
   root.append(element('p','— = keine Vorgabe; Gegenrichtung nur informativ.','mesh2-note'));
  }
  const tag=aggregateObservations(ls);
  root.append(pill(tag),element('p',ls.length?ls.map(l=>bandLabel(l)+' · '+coverageLine(assess(l))+' · '+assess(l).why).join(' · '):'Keine belegte Verbindung.','mesh2-note'),element('p','Health nicht qualifiziert · Verbindungsaktivität unbekannt · Abruf '+dateText(p.acquired_at),'mesh2-note'));
 }
 function clientFindings(e){
  const configured=[{key:'band_match',title:'Frequenzband',expected:arr(e.profile.bands).join(' / '),actual:e.observation?clientBand(e):'Unbekannt'},{key:'ap_match',title:'Access Point',expected:e.profile.preferred_ap?dname(e.profile.preferred_ap):'',actual:e.ap?dname(e.ap):'Unbekannt'}].filter(x=>x.expected);
  const items=configured.map(x=>({...x,tag:clientCheck(e,x.key)})),ok=items.filter(x=>x.tag[0]==='ok').length,notChecked=items.filter(x=>x.tag[0]==='unknown').length;
  return {coverage:items.length?ok+' von '+items.length+' Anforderungen erfüllt · '+(items.length-ok-notChecked)+' Abweichung(en) · '+notChecked+' nicht prüfbar':'Keine individuellen Einschränkungen.',issues:items.filter(x=>x.tag[0]!=='ok').map(x=>({text:x.title+': Ist '+x.actual+' / Soll '+x.expected,reason:x.tag[1],state:x.tag[0],title:x.title,expected:x.expected,actual:x.actual}))}
 }
 function qualifiedClientDuration(e,key,state){
  if(!['requirement_deviation','preference_deviation'].includes(state))return null;
  const d=e.row.durations?.[key],seconds=d?.seconds,first=Date.parse(d?.since),last=Date.parse(d?.through);
  if(!e.observation||!watched.active||!isCurrent()||e.row.reconnect?.active===true||watched.duration_history_state!=='ready'||d?.state!==state||d.through!==e.row.acquired_at||!Number.isSafeInteger(seconds)||seconds<0||seconds>30*86400||!Number.isSafeInteger(d.samples)||d.samples<1||typeof d.lower_bound!=='boolean'||!Number.isFinite(first)||!Number.isFinite(last)||last<first||Math.abs((last-first)/1000-seconds)>1.01)return null;
  return {state,since:d.since,through:d.through,seconds,samples:d.samples,lower_bound:d.lower_bound};
 }
 function clientDuration(e,key,state){
  const n=element('span','—','mesh2-note');
  if(!['requirement_deviation','preference_deviation'].includes(state))return n;
  const d=qualifiedClientDuration(e,key,state);
  if(!d){n.textContent=watched.duration_history_state==='blocked'?'Dauer nicht verfügbar – Speicherfehler':'Dauer nicht belegt';return n;}
  const seconds=d.seconds;
  const days=Math.floor(seconds/86400),hours=Math.floor(seconds%86400/3600),minutes=Math.floor(seconds%3600/60);
  const parts=[];if(days)parts.push(days+(days===1?' Tag':' Tagen'));if(hours)parts.push(hours+' Std.');if(minutes)parts.push(minutes+' Min.');
  n.textContent=parts.length?'Seit '+(d.lower_bound?'mindestens ':'')+parts.join(' '):'Seit weniger als 1 Min. beobachtet';
  n.setAttribute('title','Erste belegte Abweichung: '+dateText(d.since)+' · Letzter belegter Abruf: '+dateText(d.through));
  return n;
 }
 const reconnectReasons={reconnect_model_unqualified:'Das Router-/AP-Modell ist für diesen Reconnect-Pfad noch nicht qualifiziert.',ap_binding_missing:'Kein eindeutig eingerichteter AP-Zugang.',ap_identity_store_blocked:'AP-Identitätsspeicher blockiert.',ap_binding_master_mismatch:'AP-Bindung gehört nicht zu diesem Mesh.',ap_binding_conflict:'Widersprüchliche AP-Identität.',ap_address_unqualified:'AP-Adresse nicht eindeutig belegt.',ap_address_changed:'AP-Adresse hat sich geändert.',ap_target_ambiguous:'Mehrere mögliche AP-Ziele.',ap_https_required:'HTTPS-Zugang zum AP erforderlich.',ap_trust_pending:'AP-Zertifikat muss bestätigt werden.',ap_pin_missing:'AP-Zertifikat-Pin fehlt.',ap_credentials_missing:'AP-Zugangsdaten fehlen.',ap_unbound_requires_pin:'AP ohne Bindung benötigt bestätigten Pin.',association_not_qualified:'WLAN-Zuordnung nicht qualifiziert.',client_address_unqualified:"Keine eindeutige private IPv4-Adresse belegt.",monitor_inactive:'Monitoring starten.',busy:'Warten auf das Ende des aktuellen Vorgangs.',wlan_required:'Nur aktuell beobachtete WLAN-Endgeräte.',snapshot_stale:'Neuen Monitoringzyklus abwarten.',association_unqualified:'WLAN-Zuordnung nicht eindeutig.',audit_unavailable:'Geschütztes Aktionsprotokoll nicht verfügbar.',cooldown:'30 Sekunden Sicherheitsabstand für dieses Endgerät nach dem letzten Versuch.'};
 const reconnectStages={queued:'Angefordert',preflight:'Sicherheitsprüfung',master_preflight:'Mesh Master: HTTPS, Anmeldung und Stationsprüfung',ap_preflight:'Access Point: Identität, HTTPS und Stationsprüfung',association_preflight:'Authentifizierte WLAN-Zuordnung prüfen',dispatch_preflight:'Letzte Sicherheitsprüfung',observing_return:'Einzelversuch reserviert – WLAN-Rückkehr wird beobachtet',verifying_result:'Wiederverbindung und Sollvorgaben prüfen',verifying:'Wiederverbindung prüfen',reserved:'Versuch reserviert, Ergebnis ungeklärt',verified:'Trennung und Wiederverbindung nachgewiesen',uncertain:'Historisches Ergebnis nicht vollständig verifiziert',preflight_blocked:'Vorprüfung abgebrochen',diagnostic_ready:'Lesende Vorprüfung erfolgreich',cancelled:'Vor Ausführung abgebrochen'};
 const reconnectErrors={reconnect_station_unqualified:'WLAN-Station konnte nicht eindeutig qualifiziert werden.',reconnect_firmware_unqualified:'Gerät oder Firmware war für diesen früheren Reconnect nicht qualifiziert.',reconnect_device_info_unqualified:'Geräteinformationen fehlen oder stimmen nicht mit der aktuellen Geräteidentität überein.',reconnect_parent_unqualified:'Zuständiger Access Point nicht eindeutig bestätigt.',reconnect_selection_changed:'Gerätezuordnung hat sich geändert.',reconnect_association_coverage_unqualified:'Authentifizierte WLAN-Zuordnung nicht vollständig nachweisbar.',reconnect_preflight_changed:'Sicherheitsprüfung hat sich vor der Ausführung geändert.',reconnect_trust_refreshed:'HTTPS-Fingerprint wurde gemäß der aktiven automatischen Richtlinie aktualisiert. Der Reconnect wurde nicht ausgeführt; nach einem neuen Monitoringzyklus erneut bestätigen.',reconnect_preflight_unavailable:'Sicherheitsprüfung konnte nicht abgeschlossen werden.',reconnect_audit_blocked:'Geschützte Reservierung fehlgeschlagen.',reconnect_dhcp_evidence_missing:'DHCP-Reservierungsstatus nicht vollständig nachweisbar.',reconnect_dhcp_evidence_invalid:'DHCP-Reservierungsstatus konnte nicht eindeutig ausgewertet werden.',reconnect_dhcp_evidence_conflicting:'Widersprüchliche Angaben zum DHCP-Reservierungsstatus.',reconnect_host_settings_blocked:'Geräteeinstellungen verhindern die sichere Ausführung.',reconnect_ui_identity_blocked:'Geräteidentität in der Web-Oberfläche nicht bestätigt.',reconnect_ui_settings_blocked:'Web-Geräteeinstellungen nicht qualifiziert.',reconnect_ui_rules_blocked:'Vorhandene oder unbekannte Regeln verhindern den Reconnect.',reconnect_mac_filter_blocked:'MAC-Filter nicht sicher ausgeschlossen.',tls_pin_mismatch:'HTTPS-Fingerprint stimmt nicht überein.',tls_pin_invalid:'HTTPS-Fingerprint ungültig.',tls_untrusted_root:'HTTPS-Zertifikat nicht vertrauenswürdig.',tls_hostname_mismatch:'HTTPS-Zertifikatsname stimmt nicht überein.',tls_certificate_invalid:'HTTPS-Zertifikat ungültig.',auth_credentials_missing:'Zugangsdaten fehlen.',authentication_required_or_rejected:'Anmeldung wurde abgelehnt.',auth_digest_rejected:'Anmeldung wurde abgelehnt.',http_unauthorized:'Anmeldung nicht autorisiert.',http_forbidden:'Zugriff nicht erlaubt.',web_login_blocked:'Anmeldung vorübergehend gesperrt.',web_challenge_invalid:'Anmeldeverfahren nicht qualifiziert.',transport_timeout:'Zeitlimit bei Gerätekommunikation erreicht.',reconnect_unverified:'Wirkung des Reconnects nicht abschließend nachgewiesen.'};
 const reconnectActionOK=r=>!!r&&r.attempted===true&&r.http_status===200&&r.loss===true&&r.return===true&&!r.identity_conflict&&!!r.after_ap&&!!r.after_band;
 const reconnectTerminal=s=>['verified','uncertain','preflight_blocked','diagnostic_ready','cancelled','reserved'].includes(s);
 function stationCounts(v){
  const keys=['matching','active','inactive','other_state','local','remote','unknown_scope','unqualified'];
  if(!v||!keys.every(k=>Number.isSafeInteger(v[k])&&v[k]>=0&&v[k]<=512)||v.active+v.inactive+v.other_state!==v.matching||v.local+v.remote+v.unknown_scope!==v.matching||v.unqualified>v.matching)return null;
  return Object.fromEntries(keys.map(k=>[k,v[k]]));
 }
 const preflightSteps=["selection","firmware","device_info","web_origin","web_session","challenge_parse","challenge_response","http_challenge","http_login","http_logout","logout","http_lan","lan_parse","http_wlan","wlan_parse","station_selection","host_inactive_ip_history","host_correlation","http_item","item_parse","item_selection","item_uid_match","http_edit_device","page_edit_device","settings_identity","http_wSet","page_wSet","settings_mac_filter","setting_ipv4.dhcp.alwaysSameIp","setting_netAccess.kisi.isDeviceBlocked","setting_netAccess.portRules.ipv4.exposedHost","setting_netAccess.portRules.ipv6.exposedHost","setting_netAccess.portRules.ipv4.rules","setting_netAccess.portRules.ipv6.rules","setting_netAccess.portRules.ipv4.igd","settings_profile","settings","qualification","ap_route","ap_connect","ap_identity","ap_describe","parent_correlation","dhcp_agreement","dhcp_master_role","dhcp_ap_role","association_coverage","master_proof_match","local_proof_match","final_wlan_parse","final_item_parse","final_station_match","final_item_match","final_preflight","reservation","http_disconnect"];
 const preflightReasons=["json_duplicate_key","list_error_envelope","list_envelope","list_shape","list_count","list_row_shape","list_uid_format","list_duplicate_uid","host_ambiguous","host_mac_mismatch","host_ipv4_mismatch","host_wlan_uid_format","host_wlan_uid_count","host_wlan_uid_mismatch","host_wlan_uid_unknown","parent_input_unqualified","parent_mesh_mac_set_unqualified","parent_mesh_mac_conflict","parent_maclist_conflict","parent_host_ambiguous","parent_identity_mismatch","parent_host_inactive","parent_host_not_found","parent_mesh_uids_invalid","parent_mesh_uids_empty","parent_link_list_invalid","parent_link_entry_invalid","parent_remote_uid_invalid","parent_remote_uid_count","parent_remote_uid_mismatch","parent_remote_uid_conflict","parent_connected_link_count","parent_topology_path_uid_mismatch","parent_topology_path_shape","parent_topology_step_shape","parent_topology_parent_uid_mismatch","parent_topology_ap_ip_mismatch","parent_topology_self_count","parent_topology_peer_count","host_inactive","host_station_type","host_not_found","host_static_dhcp_blocked","reconnect_dhcp_evidence_missing","reconnect_dhcp_evidence_invalid","reconnect_dhcp_evidence_conflicting","host_blocked_blocked","host_forwardrules_UIDs_blocked","host_ipv6firewallrules_UIDs_blocked","settings_device_shape","settings_uid_mismatch","settings_mac_mismatch","settings_own_unqualified","settings_guest_unqualified","settings_device_type","page_shape_or_error","page_pid_mismatch","setting_not_zero","rules_not_empty_or_unknown","profile_unqualified","item_count","reconnect_station_unqualified","reconnect_host_settings_blocked","reconnect_ui_identity_blocked","reconnect_ui_settings_blocked","reconnect_ui_rules_blocked","reconnect_mac_filter_blocked","web_login_blocked","web_challenge_invalid","web_logout_unverified","invalid_response","target_not_approved","transport_error","authentication_required_or_rejected","action_not_allowlisted","response_limit","tls_untrusted_root","tls_hostname_mismatch","tls_certificate_invalid","tls_handshake_error","tls_pin_invalid","tls_pin_mismatch","trust_store_failed","transport_timeout","tcp_connection_refused","dns_resolution_error","http_redirect_denied","http_client_error","http_server_error","http_unexpected_status","http_unauthorized","http_forbidden","http_unavailable","auth_credentials_missing","auth_digest_rejected","auth_unsupported","auth_challenge_invalid","auth_suppressed","soap_fault","soap_unauthorized","cancelled","budget_exceeded"];
 function dhcpEvidence(v){
  const keys=['master_host','master_ui','ap_host','ap_ui'],states=['reserved','dynamic','missing','invalid'];
  if(!v||!keys.every(k=>states.includes(v[k])))return null;
  return Object.fromEntries(keys.map(k=>[k,v[k]]));
 }
 function hostUIDCounts(v){
  const keys=['total','active','inactive','unknown'];
  if(!v||!keys.every(k=>Number.isSafeInteger(v[k])&&v[k]>=0&&v[k]<=512)||v.active>1||v.active+v.inactive+v.unknown!==v.total||v.active_present!==(v.active===1))return null;
  return {total:v.total,active:v.active,inactive:v.inactive,unknown:v.unknown,active_present:v.active_present};
 }
 const parentCountLabels={"host_candidates_seen":"AP-Kandidaten gesehen","host_mac_matches_seen":"MAC-Übereinstimmungen gesehen","host_ip_matches_seen":"IP-Übereinstimmungen gesehen","host_active_seen":"Aktive AP-Kandidaten gesehen","mesh_uids":"Mesh-UIDs","link_containers":"Link-Container","connected_wlan_seen":"Verbundene WLAN-Links gesehen","topology_self_seen":"Client-Pfadtreffer gesehen","topology_peer_seen":"AP-Pfadtreffer gesehen","mesh_mac_count":"Qualifizierte Mesh-MACs","mesh_mac_conflicts":"Mehrdeutige Mesh-MACs","host_primary_mac_matches_seen":"Geräte-MAC-Treffer gesehen","host_interface_mac_matches_seen":"Schnittstellen-MAC-Treffer gesehen","host_missing_mac_seen":"Fehlende Host-MACs gesehen","host_invalid_mac_seen":"Ungültige Host-MACs gesehen","host_unmatched_mac_seen":"Abweichende Host-MACs gesehen","host_maclist_matches_seen":"Host-MAC-Listen mit Treffer gesehen","host_maclist_missing_seen":"Fehlende/leere Host-MAC-Listen gesehen","host_maclist_invalid_seen":"Ungültige Host-MAC-Listen gesehen","host_maclist_valid_seen":"Gültige Host-MAC-Listen gesehen"};
 function parentCounts(v){
  if(!v||typeof v!=='object'||Array.isArray(v))return null;
  const keys=Object.keys(parentCountLabels).filter(k=>Object.hasOwn(v,k));
  if(!keys.length||!keys.every(k=>Number.isSafeInteger(v[k])&&v[k]>=0&&v[k]<=100000))return null;
  return Object.fromEntries(keys.map(k=>[k,v[k]]));
 }
 function parentCountsText(v){
  return Object.keys(parentCountLabels).filter(k=>Object.hasOwn(v,k)).map(k=>parentCountLabels[k]+': '+v[k]).join(' / ');
 }
 function timingMS(v){return Number.isSafeInteger(v)&&v>=0&&v<=600000?v:null}
 function reconnectTiming(v){
  if(!v||typeof v!=='object')return null;
  const o=v.observation;
  return {engine_ms:timingMS(v.engine_ms),preflight_ms:timingMS(v.preflight_ms),master_settings_ms:timingMS(v.master_settings_ms),mesh_postflight_ms:timingMS(v.mesh_postflight_ms),observation:o?Object.fromEntries(['dispatch_ms','loss_observed_ms','return_observed_ms','observation_window_ms','protected_settings_ms'].map(k=>[k,timingMS(o[k])])):null}
 }
 function preflightTrace(v){
  if(!v||!Array.isArray(v.steps)||v.steps.length>160)return null;
  const steps=[];
  for(const s of v.steps){
   if(!['master','ap','master_recheck','local_recheck'].includes(s?.scope)||!preflightSteps.includes(s.step)||!['pass','fail'].includes(s.outcome))continue;
   steps.push({elapsed_ms:timingMS(s.elapsed_ms),http_duration_ms:timingMS(s.http_duration_ms),scope:s.scope,step:s.step,outcome:s.outcome,reason:preflightReasons.includes(s.reason)?s.reason:null,http_status:Number.isInteger(s.http_status)&&s.http_status>=100&&s.http_status<=599?s.http_status:null,rows:Number.isInteger(s.rows)&&s.rows>=0&&s.rows<=512?s.rows:null,counts:stationCounts(s.counts),host_uids:hostUIDCounts(s.host_uids),parent_counts:s.step==='parent_correlation'?parentCounts(s.parent_counts):null,dhcp_evidence:s.step==='dhcp_agreement'?dhcpEvidence(s.dhcp_evidence):null});
  }
  return {steps,truncated:v.truncated===true||steps.length!==v.steps.length};
 }
 function reconnectProjection(v){
  const c=x=>typeof x==='string'&&/^[a-zA-Z0-9_ -]{1,80}$/.test(x)?x:null;
  const one=(x,values)=>values.includes(x)?x:null;
  const id=x=>typeof x==='string'&&/^(?:dev-[0-9a-f]{24}|[0-9a-f]{32}|[0-9a-f]{40})$/.test(x)?x:null;
  const time=x=>typeof x==='string'&&/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)$/.test(x)?x:null;
  const band=x=>['2.4 GHz','5 GHz','6 GHz'].includes(x)?x:null;
  if(!v||!id(v.operation_id))return null;
  const deviceInfo=x=>x&&typeof x==='object'?{model:typeof x.model==='string'&&/^(?:unknown|FRITZ!?(?:Box|Repeater|Powerline) [0-9]{3,4}(?: (?:AX|Pro|Cable|Fiber|LTE|5G|International))?)$/.test(x.model)?x.model:null,firmware:typeof x.firmware==='string'&&/^(?:unknown|[0-9]{1,3}(?:[.][0-9]{1,3}){1,3}(?:-[0-9]{1,8})?)$/.test(x.firmware)?x.firmware:null}:null;
  const r=v.result,d=r?.station_diagnostic;
  const counts=stationCounts(d?.counts);
  return {operation_id:id(v.operation_id),at:time(v.at),active:v.active===true,diagnose_only:v.diagnose_only===true,stage:c(v.stage),last_check:c(v.last_check),before_band:band(v.before_band),before_ap:id(v.before_ap),band_match:c(v.band_match),ap_match:c(v.ap_match),return_evidence:v.return_evidence?{run_id:id(v.return_evidence.run_id),at:time(v.return_evidence.at),ap_id:id(v.return_evidence.ap_id),band:band(v.return_evidence.band)}:null,result:r?{timing:reconnectTiming(r.timing),state:c(r.state),dispatch_state:one(r.dispatch_state,['accepted','rejected','unknown']),settings_state:one(r.settings_state,['unchanged','changed','unverified']),return_source:one(r.return_source,['mesh_snapshot','monitoring']),mesh_postflight:one(r.mesh_postflight,['dispatch_rejected','identity_conflict','mesh_read_failed','mesh_parse_failed','client_parse_failed','identity_not_qualified','observed_without_loss','observed_after_loss']),mesh_observed_at:time(r.mesh_observed_at),master_settings_state:one(r.master_settings_state,['unchanged','changed','unverified']),source_settings_state:one(r.source_settings_state,['unchanged','changed','unverified']),identity_conflict:r.identity_conflict===true,diagnose_only:r.diagnose_only===true,preflight_trace:preflightTrace(r.preflight_trace),master_device_info:deviceInfo(r.master_device_info),ap_device_info:deviceInfo(r.ap_device_info),attempted:r.attempted===true,http_status:Number.isInteger(r.http_status)&&r.http_status>=100&&r.http_status<=599?r.http_status:null,loss:r.loss===true,return:r.return===true,settings_unchanged:r.settings_unchanged===true,other_missing:r.other_missing===true,incomplete:r.incomplete===true,after_band:band(r.after_band),after_ap:id(r.after_ap),diagnostic_scope:c(r.diagnostic_scope),station_diagnostic:d?{check:one(d.check,['unique_station','station_mac','station_uid','mld_mac_addr','is_ap','is_repeater','state','mlo_mode','is_remote','local_uid','item_uid']),expected:one(d.expected,['one','matching','matching_valid_uid','absent_or_empty','0','1','5','absent_empty_or_0','absent_empty_or_zero_mac','local_without_suffix','known_scope']),actual:one(d.actual,['none','multiple','missing_or_mismatched','mismatched','missing_or_invalid_format','nonempty_unqualified','valid_mac_present','zero_mac','missing','0','1','2','3','4','5','6','empty_or_non_scalar','other','remote_suffix','scope_conflict']),source:one(d.source,['wlan_list','wlan_item']),counts}:null}:null};
 }
 function exportReconnect(e,v){
  const safe=reconnectProjection(v);if(!safe)return;
  const descriptor={kind:'reconnect-diagnose',scope:{master_id:e.profile.master_id,client_id:e.id},rows:[{before_ap:safe.before_ap,after_ap:safe.result?.after_ap}]},meta=historyIdentityContext(descriptor);
  const payload={schema_version:1,exported_at:meta.resolved_at,identity_context:meta,build:{version:/^[0-9.]{1,30}$/.test(context?.build?.version||'')?context.build.version:null,source_commit:/^[0-9a-f]{40}$/.test(context?.build?.source_commit||'')?context.build.source_commit:null},master_id:e.profile.master_id,client_id:e.id,reconnect:safe};
  const blob=new Blob([JSON.stringify(payload,null,2)],{type:'application/json'}),url=URL.createObjectURL(blob),a=element('a');a.href=url;a.download=historyFilename(descriptor,meta);document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000);
 }
 // Result presentation is local to this dashboard, not the protected audit.
 // The persisted timestamp is request/reservation time, not completion time.
 // A live observed transition starts its own countdown; old loaded results
 // use their recorded timestamp. Manual choices survive redraw/navigation.
 function observeReconnectPresentation(row){
  const v=row?.reconnect,profile=row?.profile;
  if(!profile?.master_id||!profile?.client_id||typeof v?.operation_id!=='string'||!v.stage)return null;
  const key=JSON.stringify([profile.master_id,profile.client_id]),prev=reconnectPresentation.get(key);
  if(prev?.operation===v.operation_id&&prev.stage===v.stage&&prev.active===(v.active===true))return prev;
  const auto=!v.active&&['verified','diagnostic_ready'].includes(v.stage),now=Date.now(),recorded=Date.parse(v.at||'');
  const live=prev?.operation===v.operation_id&&prev.active;
  const deadline=auto?(live||!Number.isFinite(recorded)?now:Math.min(now,recorded))+60000:null;
  const state={operation:v.operation_id,stage:v.stage,active:v.active===true,deadline,collapsed:deadline!==null&&deadline<=now,manual:false};
  reconnectPresentation.delete(key);reconnectPresentation.set(key,state);
  if(reconnectPresentation.size>512)reconnectPresentation.delete(reconnectPresentation.keys().next().value);
  return state;
 }
 function clearReconnectCollapseTimer(){
  if(reconnectCollapseTimer!==null){clearTimeout(reconnectCollapseTimer);reconnectCollapseTimer=null}
 }
 function reconnectDismissible(v){
  if(v.active||!v.operation_id)return false;
  const r=v.result;
  if(v.stage==='verified')return !!r&&r.state==='reconnect_loss_return_observed'&&r.attempted===true&&r.http_status===200&&r.loss===true&&r.return===true&&r.settings_unchanged===true&&!r.other_missing&&!r.incomplete&&!!r.after_ap&&!!r.after_band;
  if(v.stage==='uncertain')return !!r&&r.state==='reconnect_loss_return_observed'&&reconnectActionOK(r)&&r.dispatch_state==='accepted'&&r.settings_state==='unverified'&&!r.settings_unchanged&&!r.other_missing&&!r.incomplete&&!r.diagnose_only&&['unchanged','unverified'].includes(r.master_settings_state)&&['unchanged','unverified'].includes(r.source_settings_state)&&[r.master_settings_state,r.source_settings_state].includes('unverified');
  if(v.stage==='diagnostic_ready')return !!r&&r.diagnose_only===true&&r.state==='reconnect_diagnostic_ready'&&r.attempted!==true;
  if(v.stage==='preflight_blocked')return !!r&&r.attempted!==true;
  return v.stage==='cancelled'&&r?.attempted!==true;
 }
 function reconnectHistoryCard(e,v){
  const collapsible=!v.active&&(['verified','diagnostic_ready','preflight_blocked','cancelled'].includes(v.stage)||(v.stage==='uncertain'&&reconnectDismissible(v)));
  const state=observeReconnectPresentation(e.row);
  if(!collapsible||!state)return reconnectResultCard(e,v);
  const dismissible=e.row.reconnect_dismissible??reconnectDismissible(v);
  if(dismissible&&(e.row.reconnect_dismissed===true||state.dismissed===true))return null;
  if(!state.manual&&state.deadline!==null&&Date.now()>=state.deadline)state.collapsed=true;
  const ok=v.stage==='diagnostic_ready'||v.stage==='verified'&&dismissible,box=element('div',undefined,'mesh2-reconnect-history'),head=element('div',undefined,'mesh2-reconnect-history-head'),copy=element('div',undefined,'mesh2-reconnect-history-copy');
  box.setAttribute('data-outcome',ok?'ok':'error');
  const label=v.stage==='uncertain'?'Letzter Reconnect: Rückkehr nachgewiesen, Sicherheitsnachweis unvollständig':v.stage==='verified'?(dismissible?'Letzter Reconnect: erfolgreich':'Letzter Reconnect: Rückkehr beobachtet, Sicherheitsnachweis unvollständig'):v.stage==='diagnostic_ready'?'Letzte Diagnose: Vorprüfung erfolgreich':v.stage==='cancelled'?'Letzter Vorgang: abgebrochen':v.result?.state==='reconnect_trust_refreshed'?'Reconnect: neue Bestätigung erforderlich':'Letzte Vorprüfung: fehlgeschlagen';
  copy.append(element('strong',label));
  const band=v.stage==='verified'&&v.before_band&&v.result?.after_band?v.before_band+' → '+v.result.after_band:null;
  const mismatch=v.stage==='verified'&&[v.band_match,v.ap_match].some(x=>x==='requirement_deviation'||x==='preference_deviation')?'Sollabweichung nach Reconnect':null;
  const caption=[v.at?dateText(v.at):null,band,mismatch].filter(Boolean).join(' · ');
  if(caption)copy.append(element('small',caption,'mesh2-note'));
  const toggle=button('',()=>{state.manual=true;state.collapsed=!state.collapsed;clearReconnectCollapseTimer();apply()},'client-reconnect-history');
  toggle.type='button';toggle.setAttribute('data-reconnect-toggle','true');
  const body=element('div',undefined,'mesh2-reconnect-history-body');body.id='mesh2-reconnect-history-body';toggle.setAttribute('aria-controls',body.id);
  const actions=element('div',undefined,'mesh2-reconnect-history-actions');actions.append(toggle);
  if(dismissible&&typeof ui.dismissReconnect==='function'){
   const dismiss=button('×',async()=>{
    if(state.dismissPending)return;
    const current=clientEntries().find(x=>x.id===e.id&&x.profile.master_id===e.profile.master_id&&x.profile.target_id===e.profile.target_id);
    if(!current||current.row.reconnect?.operation_id!==v.operation_id||!(current.row.reconnect_dismissible??reconnectDismissible(current.row.reconnect)))return;
    state.dismissPending=true;state.dismissError=false;draw(true);
    try{
     const response=await ui.dismissReconnect({operation_id:v.operation_id,identity:{master_id:e.profile.master_id,client_id:e.id},target_id:e.profile.target_id});
     if(response?.dismissed!==true||response.operation_id!==v.operation_id)throw Error('not confirmed');
     state.dismissed=true;
    }catch{state.dismissError=true}
    finally{state.dismissPending=false;draw(true);if(state.dismissed&&selection?.type==='client'&&selection.id===e.id)focusTargets.get('client-reconnect')?.focus({preventScroll:true})}
   },'client-reconnect-dismiss');
   dismiss.setAttribute('data-reconnect-dismiss','true');dismiss.setAttribute('aria-label','Reconnect-Meldung ausblenden');dismiss.title='Meldung dauerhaft ausblenden (Diagnose bleibt gespeichert)';dismiss.disabled=state.dismissPending===true;actions.append(dismiss);
  }
  if(v.stage==='verified'&&!dismissible)copy.append(element('small','Sicherheitshinweis bleibt sichtbar; Aktionsverlauf unter Historie.','mesh2-note'));
  body.append(reconnectResultCard(e,v));head.append(copy,actions);box.append(head,body);
  if(state.dismissError)box.append(element('p','Meldung konnte nicht dauerhaft ausgeblendet werden. Bitte erneut versuchen.','mesh2-note'));
  function apply(){
   if(state.collapsed&&body.contains?.(document.activeElement))toggle.focus({preventScroll:true});
   body.hidden=state.collapsed;toggle.textContent=state.collapsed?'Details anzeigen':'Meldung schließen';toggle.setAttribute('aria-expanded',String(!state.collapsed));toggle.setAttribute('aria-label',toggle.textContent);
   box.setAttribute('data-collapsed',String(state.collapsed));
  }
  apply();
  if(!state.manual&&!state.collapsed&&state.deadline!==null){
   clearReconnectCollapseTimer();
   const collapse=()=>{
    reconnectCollapseTimer=null;
    if(state.manual||state.collapsed||!box.isConnected)return;
    const remaining=state.deadline-Date.now();
    if(remaining>0){reconnectCollapseTimer=setTimeout(collapse,remaining);return}
    state.collapsed=true;apply();
   };
   reconnectCollapseTimer=setTimeout(collapse,Math.max(0,state.deadline-Date.now()));
  }
  return box;
 }
 function reconnectFollowupCard(e,v){
  const f=context?.network?.followup;if(!f||f.operation_id!==v.operation_id)return null;
  const box=element('div',undefined,'mesh2-reconnect-result');
  const state={not_run:'Folgeabruf nicht durchgeführt',waiting:'Nächster regulärer Abruf ausstehend',observed:'Endgerät im ersten Folgeabruf beobachtet',target_not_observed:'Endgerät im ersten Folgeabruf nicht eindeutig belegt',snapshot_unavailable:'Erster Folgeabruf ohne bestätigten Snapshot'};
  box.append(element('strong',state[f.state]||'Folgeabruf nicht bestätigt'));
  const detail=(rows)=>arr(rows).map(l=>{
   const fs=arr(l.fields).filter(q=>q.state==='reported'&&q.source==='mesh_json');
   const rate=dir=>{const r=fs.find(q=>q.field.startsWith('cur_data_rate_')&&q.direction===dir&&q.unit==='kbit/s');return r?clientValue(r):'—'};
   const signal=fs.find(q=>q.unit==='dBm'&&q.direction==='client_to_ap');
   return [l.ap_id?dname(l.ap_id):'AP unbekannt',l.band||l.medium,'↓ '+rate('ap_to_client')+' / ↑ '+rate('client_to_ap'),signal?signal.value+' dBm':null].filter(Boolean).join(' · ')
  }).join(' / ')||'Nicht belegt';
  facts(box,[['Vorher · '+dateText(f.before_at),detail(f.before)],['Folgeabruf · '+(f.after_at?dateText(f.after_at):'—'),detail(f.after)]]);
  return box
 }
 function reconnectText(code){
  const labels={reconnect_diagnostic_ready:'Lesende Vorprüfung erfolgreich',reconnect_loss_return_observed:'Trennung und Rückkehr beobachtet',accepted:'Auslöseanforderung akzeptiert',rejected:'Auslöseanforderung abgelehnt',unchanged:'Stichprobenartig unverändert',changed:'Änderung beobachtet',unverified:'Nicht bestätigt',master:'Mesh Master',ap:'Access Point',master_recheck:'Mesh Master · Nachprüfung',local_recheck:'Quellgerät · Nachprüfung',http_challenge:'Anmelde-Challenge abrufen',challenge_parse:'Anmelde-Challenge auswerten',challenge_response:'Challenge beantworten',web_session:'Web-Anmeldung prüfen',web_origin:'Web-Ursprung prüfen',logout:'Abmelden',device_info:'Geräteinformationen prüfen',ap_connect:'Verbindung zum Access Point',ap_describe:'Gerätebeschreibung abrufen',ap_identity:'Access-Point-Identität prüfen',ap_route:'Abfragepfad prüfen',parent_correlation:'Übergeordnetes Mesh-Gerät zuordnen',qualification:'Eignung prüfen',reservation:'Ausführung reservieren',selection:'Station auswählen',lan_parse:'LAN-Liste auswerten',wlan_parse:'WLAN-Liste auswerten',station_selection:'WLAN-Station zuordnen',host_correlation:'Host-Eintrag zuordnen',host_inactive_ip_history:'Historische inaktive IP-Einträge',item_parse:'Gerätedetails auswerten',item_selection:'Gerätedetails zuordnen',item_uid_match:'Gerätekennung abgleichen',dhcp_agreement:'DHCP-Angaben abgleichen',settings:'Einstellungen prüfen',settings_identity:'Geräteidentität in Einstellungen prüfen',settings_mac_filter:'MAC-Filter prüfen',settings_profile:'Geräteprofil prüfen',final_preflight:'Abschließende Vorprüfung',final_wlan_parse:'WLAN-Liste erneut auswerten',final_item_parse:'Gerätedetails erneut auswerten',final_item_match:'Geräteeintrag erneut abgleichen',final_station_match:'Station erneut abgleichen',local_proof_match:'Lokalen Nachweis abgleichen',master_proof_match:'Master-Nachweis abgleichen',monitoring:'Nachfolgendes Monitoring',pass:'Bestanden',fail:'Fehler'};
  return labels[code]||reconnectStages[code]||reconnectErrors[code]||'Technischer Nachweis (siehe Originaldaten)';
 }
 function reconnectResultCard(e,v,withExport=true,showStart=true){
  const box=element('div',undefined,'mesh2-reconnect-result'),r=v.result,terminal=reconnectTerminal(v.stage)&&!v.active;
  const actionOK=reconnectActionOK(r),rejected=r?.dispatch_state==='rejected';
  box.setAttribute('data-outcome',actionOK||v.stage==='verified'||v.stage==='diagnostic_ready'?'ok':terminal&&(rejected||!r?.attempted)?'error':'pending');
  box.append(element('strong',actionOK?'Reconnect erfolgreich – Wiederverbindung nachgewiesen':rejected?'Reconnect abgelehnt':terminal&&r?.attempted?'Reconnect ausgelöst – Wirkung noch nicht nachgewiesen':reconnectStages[v.stage]||'Reconnect in Bearbeitung'));
  if(v.at&&showStart)box.append(element('p',dateText(v.at),'mesh2-note'));
  if(v.active){
   box.append(element('p',v.diagnose_only?'Lesende Diagnose – keine WLAN-Trennung. Reguläre Erfassung vorübergehend pausiert.':'Reguläre Erfassung vorübergehend pausiert.','mesh2-note'));
   const route=v.before_ap&&v.before_ap===e.profile.master_id?['queued','preflight','master_preflight','dispatch_preflight','observing_return','verifying_result']:['queued','preflight','master_preflight','ap_preflight','dispatch_preflight','observing_return','verifying_result'];
   if(v.diagnose_only)route.splice(route.indexOf('observing_return'));
   const i=route.indexOf(v.stage),steps=element('ol',undefined,'mesh2-reconnect-steps');
   for(const [j,key] of route.entries()){const n=element('li',reconnectStages[key]||key);n.setAttribute('data-step',i===j?'active':i>j?'passed':'waiting');steps.append(n)}
   box.append(steps);
  }
  const connection=[];
  if(v.before_band||r?.after_band)connection.push(['Frequenzband',(v.before_band||'Unbekannt')+(v.diagnose_only?'':' → '+(r?.after_band||'Unbekannt'))]);
  if(v.before_ap||r?.after_ap)connection.push(['Access Point',(v.before_ap?dname(v.before_ap):'Unbekannt')+(v.diagnose_only?'':' → '+(r?.after_ap?dname(r.after_ap):'Unbekannt'))]);
  if(connection.length)facts(box,connection);
  if(r){
   if(v.audit_error)box.append(element('p','Speicherung des Prüfergebnisses nicht bestätigt. Reconnect bleibt gesperrt.','mesh2-note'));
   const diagnosed=v.stage==='diagnostic_ready'&&r.diagnose_only===true&&r.state==='reconnect_diagnostic_ready'&&r.attempted===false;
   if(diagnosed){
    const evidence=element('div',undefined,'fmhc-diagnosis-evidence');evidence.setAttribute('data-reconnect-diagnosis-evidence','true');
    for(const text of ['Alle bis zum Trennversuch erforderlichen Geräteprüfungen bestanden.','Keine Ausführungsreservierung.','Keine WLAN-Trennung.']){const line=element('p');line.append(historyIcon('online'),element('span',text));evidence.append(line)}
    evidence.append(element('p','Bei einem späteren Reconnect werden alle Prüfungen erneut durchgeführt.','mesh2-note'));box.append(evidence);
   }
   else if(v.stage!=='verified'&&!actionOK&&!r.attempted)box.append(element('p',reconnectErrors[r.state]||'Vorprüfung oder Wirkung nicht bestätigt.'));
   if(!diagnosed)box.append(element('p',r.attempted?'Trennversuch ausgelöst · Verlust: '+(r.loss?'beobachtet':'nicht belegt')+' · Rückkehr: '+(r.return?'beobachtet':'nicht belegt'):v.stage==='preflight_blocked'||v.stage==='cancelled'||v.stage==='diagnostic_ready'?'Keine WLAN-Trennung ausgelöst.':'Ausführung nicht sicher bestätigt.'));
   if(r.attempted)box.append(element('p','Einstellungen: '+(r.settings_unchanged?'stichprobenartig unverändert':r.settings_state==='changed'?'Änderung beobachtet':'nicht bestätigt'),'mesh2-note'));
   if(r.attempted&&!e.network)box.append(element('p','Band-Soll: '+(v.band_match==='match'?'erfüllt':v.band_match==='requirement_deviation'||v.band_match==='preference_deviation'?'abweichend':v.band_match==='not_configured'?'keine Vorgabe':'nicht belegt')+' · AP-Soll: '+(v.ap_match==='match'?'erfüllt':v.ap_match==='requirement_deviation'||v.ap_match==='preference_deviation'?'abweichend':v.ap_match==='not_configured'?'keine Vorgabe':'nicht belegt'),'mesh2-note'));
   if(v.stage==='uncertain')box.append(element('p',actionOK?'Wiederverbindung bestätigt. Historischer Sicherheitsnachweis noch unvollständig.':'Wirkung nicht vollständig nachgewiesen. Sicherheitsprotokoll prüfen; kein automatischer Wiederholungsversuch.'));
   if(r.return_source==='monitoring')box.append(element('p','Rückkehr im nachfolgenden Monitoring bestätigt.','mesh2-note'));
   if(r.attempted&&r.other_missing)box.append(element('p','Sicherheitshinweis: Andere Station zeitweise nicht beobachtet.','mesh2-note'));
   else if(v.stage==='preflight_blocked'&&r.state!=='reconnect_trust_refreshed')box.append(element('p',r.state?.startsWith('tls_')?'Zertifikatsvertrauen im Mesh Management prüfen.':'Diagnose exportieren und Ursache vor erneutem Versuch klären.','mesh2-note'));
   const {detail,body}=historyDisclosure((v.stage==='verified'||r.attempted)?'Technische Ausführungsdetails':v.stage==='diagnostic_ready'?'Technische Diagnosedetails':'Technische Fehlerdetails','clipboard');
   const fields=[['Ergebnis',r.state],['Letzte Prüfstufe',v.last_check],['Abfrageseite',r.diagnostic_scope],['Quelle',r.station_diagnostic?.source],['Prüfung',r.station_diagnostic?.check],['Erwartet',r.station_diagnostic?.expected],['Gemeldet',r.station_diagnostic?.actual],['HTTP-Status',r.http_status],['Auslösung',r.dispatch_state],['Rückkehrquelle',r.return_source],['Mesh-Nachprüfung',r.mesh_postflight],['Mesh-Beobachtung',r.mesh_observed_at?dateText(r.mesh_observed_at):null],['Master-Einstellungen',r.master_settings_state],['Quell-AP-Einstellungen',r.source_settings_state]];
   const available=fields.filter(([,value])=>value!==undefined&&value!==null&&value!==''&&value!==0);
   facts(body,available.map(([k,value])=>[k,k==='HTTP-Status'||k==='Mesh-Beobachtung'?value:reconnectText(value)]));
   if(r.attempted&&(!r.return_source||!r.settings_state))body.append(element('p','Ein Teil der erwarteten Nachweise fehlt.','mesh2-note'));
   const raw=element('details');raw.append(element('summary','Technische Originaldaten'),element('pre',JSON.stringify(r,null,2),'fmhc-reconnect-raw'));body.append(raw);
   const counts=stationCounts(r.station_diagnostic?.counts);if(counts)facts(body,[['Passende Stationseinträge',counts.matching],['Aktiv',counts.active],['Inaktiv',counts.inactive],['Anderer Status',counts.other_state],['Lokal',counts.local],['Remote',counts.remote],['Unklare Zuordnung',counts.unknown_scope],['Nicht qualifiziert',counts.unqualified]].map(([k,v])=>[k,String(v)]));box.append(detail);
   const trace=preflightTrace(r.preflight_trace);
   if(trace?.steps.length){
    const {detail:tr,body:tb}=historyDisclosure('Vollständige Prüfspur ('+trace.steps.length+' Schritte)','history');
    const rows=trace.steps.map(q=>[reconnectText(q.scope),reconnectText(q.step),q.outcome==='pass'?'Bestanden':'Fehler',[q.reason?reconnectText(q.reason):null,q.elapsed_ms!==null?'+'+q.elapsed_ms+' ms':null,q.http_duration_ms!==null?'HTTP-Dauer '+q.http_duration_ms+' ms':null,q.http_status?'HTTP '+q.http_status:null,q.rows!==null?q.rows+' Einträge':null,q.counts?q.counts.active+' aktiv / '+q.counts.inactive+' inaktiv / '+q.counts.unqualified+' nicht qualifiziert':null,q.host_uids?'WLAN-UIDs: '+q.host_uids.total+' gesamt / '+q.host_uids.active+' aktiv / '+q.host_uids.inactive+' inaktiv / '+q.host_uids.unknown+' unbekannt':null,q.parent_counts?parentCountsText(q.parent_counts):null,q.dhcp_evidence?Object.entries(q.dhcp_evidence).map(([k,v])=>k+': '+v).join(' / '):null].filter(Boolean).join(' · ')||'—']);
    tb.append(table(['Abfrageseite','Prüfschritt','Ergebnis','Details'],rows));
    if(trace.truncated)tb.append(element('p','Prüfspur begrenzt; weitere Schritte nicht enthalten.','mesh2-note'));
    box.append(tr);
   }
  }else if(v.stage==='reserved'||v.stage==='uncertain')box.append(element('p','Wirkung nicht bestätigt. Kein automatischer Wiederholungsversuch.'));
  if(e.network){const follow=reconnectFollowupCard(e,v);if(follow)box.append(follow)}
  if(withExport&&reconnectProjection(v)&&terminal){const b=element('button',undefined,'secondary fmhc-reconnect-export');b.type='button';b.append(historyIcon('download'),element('span','Reconnect-Diagnose exportieren'));b.onclick=()=>exportReconnect(e,v);box.append(b)}
  return box;
 }
 function closeReconnectModal(){
  const m=reconnectModal;if(!m)return;
  reconnectModal=null;if(typeof m.dialog.close==='function'&&m.dialog.open)m.dialog.close();m.dialog.remove();draw(true);focusTargets.get('client-reconnect')?.focus();
 }
 function reconnectEligibleFor(v,diagnoseOnly=false){return v?.allowed===true||(diagnoseOnly&&v?.can_diagnose===true)}
 function updateReconnectModal(){
  const m=reconnectModal;if(!m)return;
  let e=(m.network?networkEntries():clientEntries()).find(x=>x.id===m.id&&x.profile.master_id===m.master);
  const f=context?.network?.followup;if(!e&&m.network&&f?.identity?.client_id===m.id&&f.identity.master_id===m.master)e={id:m.id,profile:{master_id:m.master,client_id:m.id,name:f.name},row:{reconnect:f.reconnect},network:true};
  const v=e?.row.reconnect;
  if(m.phase==='confirm'){
   m.submit.disabled=!e||!m.valid();m.diagnose.disabled=!e||!m.valid(true);return;
  }
  const matches=v?.operation_id&&(m.operation?v.operation_id===m.operation:v.operation_id!==m.previous);
  if(!matches){if((!watched?.active||m.network&&context?.network?.run_id!==m.run)&&m.phase==='progress'){m.title.textContent='Ergebnis nicht bestätigt';m.body.replaceChildren(element('p','Monitoring oder aktuelle Statusverbindung nicht verfügbar. Keine erneute Aktion ohne Ergebnisprüfung.'));}return;}
  const key=JSON.stringify([v,m.network?context?.network?.followup:null]);if(key===m.key)return;m.key=key;
  m.body.replaceChildren(reconnectResultCard(e,v));
  m.title.textContent=v.diagnose_only?(v.active?'Lesende Diagnose läuft':'Diagnose-Ergebnis'):v.active?'Reconnect wird ausgeführt':v.stage==='verified'?'Reconnect abgeschlossen':reconnectTerminal(v.stage)?'Reconnect-Ergebnis':'Reconnect angefordert';
  m.close.textContent='Schließen';
 }
 function openReconnectModal(e,eligible){
  if(reconnectModal)return;
  const dialog=element('dialog',undefined,'mesh2-reconnect-modal'),title=element('h3','WLAN-Reconnect'),head=element('div',undefined,'mesh2-reconnect-head'),x=element('button','×','secondary'),body=element('div',undefined,'mesh2-reconnect-body'),footer=element('div',undefined,'mesh2-reconnect-footer'),close=element('button','Abbrechen','secondary'),submit=element('button','Risiko akzeptieren & Reconnect'),diagnose=element('button','Testlauf','secondary'),risk=element('input');
  title.id='mesh2-reconnect-title';dialog.setAttribute('aria-labelledby',title.id);x.type=close.type=submit.type=diagnose.type='button';x.setAttribute('aria-label','Schließen');head.append(title,x);footer.append(close,diagnose,submit);
  const target=element('div',undefined,'mesh2-reconnect-target');target.append(element('strong',clientName(e)));if(!e.network)target.append(element('p',(clientPurpose[e.profile.purpose]||'Individuell')+' · '+clientTag(e)[1],'mesh2-note'));

  const warn=element('div',undefined,'mesh2-reconnect-warning');warn.append(element('strong','Kurzzeitige Verbindungsunterbrechung'),element('p','Genau ein Trennversuch. Wiederverbindung, anderes Band oder anderer AP und unveränderte Geräteeinstellungen sind nicht garantiert. Kein automatischer Rollback.'),element('p','Nur eigenes, entbehrliches Endgerät; kein Verwaltungs-PC oder sicherheitskritisches Gerät. Router-Backup und unabhängigen LAN-Verwaltungszugang sicherstellen. Unbekannte AP-Einstellungen und IPv6-Zustand sind nicht als sicher verifiziert.'));
  const safety=element('details');safety.append(element('summary','Sicherheitshinweise'),warn);
  const rows=[['Access Point',e.profile.preferred_ap?dname(e.profile.preferred_ap):'Ohne Soll',dname(e.observation.ap_id)],['Frequenzband',arr(e.profile.bands).join(' / ')||'Ohne Soll',clientBand(e)],['PHY-Linkrate','—',clientRate(e,'ap_to_client')==='—'?'Unbekannt':clientRate(e,'ap_to_client')+' Mbit/s'],...clientSignals(e).map(x=>[x.label,'—',x.text])];
  target.replaceChildren(element('strong',clientName(e)),table(['Kennzahl','Soll','Ist'],rows));
  body.append(target,element('p','Dieses Gerät ist kurzzeitig nicht erreichbar.','mesh2-note'),element('p','Testlauf: Vorprüfung ohne Trennversuch.','mesh2-note'),safety);dialog.append(head,body,footer);document.body.append(dialog);
  const scope={confirmed:true,risk_acknowledged:true,revision:watched.revision,run_id:e.row.run_id,identity:{master_id:e.profile.master_id,client_id:e.profile.client_id}};
  const valid=(diagnoseOnly=false)=>eligible(diagnoseOnly)&&(e.network||selection?.type==='client'&&selection.id===e.id)&&watched?.revision===scope.revision&&(e.network?networkEntries():clientEntries()).some(x=>x.id===e.id&&x.row.run_id===scope.run_id&&reconnectEligibleFor(x.row.reconnect,diagnoseOnly)&&x.ap===e.ap&&x.observation?.band===e.observation.band);
  reconnectModal={dialog,title,body,close,submit,diagnose,risk,id:e.id,master:e.profile.master_id,previous:e.row.reconnect?.operation_id,phase:'confirm',valid,network:e.network,run:e.row.run_id};
  submit.disabled=true;x.onclick=close.onclick=closeReconnectModal;
  dialog.oncancel=ev=>{ev.preventDefault();closeReconnectModal()};dialog.onclose=()=>{if(reconnectModal?.dialog===dialog){reconnectModal=null;dialog.remove()}};
  const send=async diagnoseOnly=>{
   const m=reconnectModal;if(!m||m.dialog!==dialog||!valid(diagnoseOnly))return;
   m.phase='progress';reconnectPending=true;reconnectMessage={id:e.id,run:scope.run_id,text:'Anfrage wird gesendet …'};title.textContent=diagnoseOnly?'Lesende Diagnose angefordert':'Reconnect angefordert';body.replaceChildren(element('p','Anfrage wird gesendet …'));submit.remove();diagnose.remove();close.textContent='Schließen';draw(true);
   try{const response=await ui.requestReconnect({...scope,diagnose_only:diagnoseOnly,risk_acknowledged:!diagnoseOnly});m.operation=response.operation_id;reconnectMessage={id:e.id,run:scope.run_id,text:'Anfrage angenommen – noch kein Reconnect-Nachweis.'};if(reconnectModal===m)body.replaceChildren(element('p',reconnectMessage.text))}
   catch(error){reconnectMessage={id:e.id,run:scope.run_id,text:'Anfrage nicht bestätigt. Status abwarten, nicht blind wiederholen.'};if(reconnectModal===m){title.textContent='Anfrage nicht bestätigt';body.replaceChildren(element('p',error?.message||reconnectMessage.text),element('p','Status prüfen – nicht blind wiederholen.','mesh2-note'))}}
   finally{reconnectPending=false;m.key='';draw(true);updateReconnectModal()}
  };
  submit.onclick=()=>{if(!valid())return;const caution=element('div',undefined,'mesh2-reconnect-warning');caution.append(element('strong','Mögliche aktive Nutzung'),element('p','Die PHY-Linkrate ist kein Nutzdatendurchsatz. Eine aktive Nutzung oder Standby lässt sich nicht sicher feststellen. Jetzt wirklich trennen?'));const proceed=button('Risiko akzeptieren und trennen',()=>send(false),'reconnect-final'),back=button('Zurück',()=>{caution.remove();submit.hidden=false;diagnose.hidden=false},'reconnect-back');caution.append(back,proceed);body.append(caution);submit.hidden=true;diagnose.hidden=true;proceed.focus()};diagnose.onclick=()=>send(true);
  if(typeof dialog.showModal==='function')dialog.showModal();else dialog.open=true;
  updateReconnectModal();close.focus();
 }
 function watchedReconnectEligible(e,diagnoseOnly=false){
  return (!context?.monitor?.active||context.monitor.phase==='waiting')&&!reconnectPending&&!(reconnectMessage?.id===e.id&&reconnectMessage.run===e.row.run_id)&&watched?.active&&isCurrent()&&!reconnectPaused()&&e.observation?.medium==='WLAN'&&e.row.run_id===p.snapshot_run_id&&reconnectEligibleFor(e.row.reconnect,diagnoseOnly)&&typeof ui.requestReconnect==='function';
 }
 function clientActionGroup(remove,action){
  const head=element('div',undefined,'mesh2-client-actions');head.append(remove,action);return head;
 }
 function watchActions(e){
  const v=e.row.reconnect||{},eligible=(diagnoseOnly=false)=>watchedReconnectEligible(e,diagnoseOnly);
  const action=networkAction('reconnect','Reconnect','client-reconnect',!eligible(true),reconnectReasons[v.reason]||'Reconnect nur bei aktueller, qualifizierter WLAN-Beobachtung verfügbar.',()=>{if(eligible(true)&&selection?.type==='client'&&selection.id===e.id)openReconnectModal(e,eligible)});
  const actionButton=action.querySelectorAll('button')[0];actionButton.setAttribute('data-mesh-focus','client-reconnect');focusTargets.set('client-reconnect',actionButton);
  const remove=networkAction('minus','Aus Monitoring entfernen','watch-remove|'+e.id,!ui.canRemoveWatch?.(e.profile),'Entfernen derzeit nicht möglich; Profilbezug und Zyklusgrenze prüfen.',()=>{if(selection?.type==='client'&&selection.id===e.id&&ui.canRemoveWatch?.(e.profile))ui.removeWatch?.(e.profile)});
  return clientActionGroup(remove,action);
 }
 function appendWatchedReconnectResult(root,e){
  const v=e.row.reconnect||{};
  if(v.stage){const card=reconnectHistoryCard(e,v);if(card)root.append(card)}
  if(reconnectMessage?.id===e.id&&reconnectMessage.run===e.row.run_id&&!v.stage)root.append(element('p',reconnectMessage.text,'mesh2-note'));
 }
 function appendClientHistory(root,e){
  const scope={master_id:e.profile.master_id,client_id:e.profile.client_id};
  const section=element('section',undefined,'mesh2-history-launch');
  section.append(element('h4','Historie'));
  for(const [kind,title,short,desc,icon] of [['deviations','Historischer Verbindungsstatus','Verbindungsstatus','Einhaltung der Vorgaben','▥'],['watch','Historische Verbindungsqualität','Verbindungsqualität','Signal, Frequenzband und AP','⌁'],['reconnect','Historischer Reconnect-Verlauf','Reconnect-Verlauf','Wiederverbindungen und Ergebnisse','↻']]){
   const b=button('',()=>openHistoryDialog(kind,scope,title,e),'history-open-'+kind);b.setAttribute('aria-haspopup','dialog');b.setAttribute('aria-label',title);
   const text=element('span');text.append(element('strong',short),element('small',desc));b.append(element('span',icon,'mesh2-history-icon'),text,element('span','›','mesh2-history-chevron'));section.append(b);
  }
  root.append(section)
 }
 let historyDialog=null;
 function closeHistoryDialog(restore=true){
  const m=historyDialog;if(!m)return;
  historyDialog=null;
  const v=historical.get(historyKey(m.kind,m.scope));v?.controller?.abort();historical.delete(historyKey(m.kind,m.scope));
  if(m.dialog.open&&typeof m.dialog.close==='function')m.dialog.close();
  m.dialog.remove();if(restore)focusTargets.get('history-open-'+m.kind)?.focus?.({preventScroll:true});
 }
 function openHistoryDialog(kind,scope,title,e){
  closeHistoryDialog(false);
  const dialog=element('dialog',undefined,'mesh2-history-modal'),head=element('div',undefined,'mesh2-reconnect-head'),label=element('h3',title),close=element('button','×','secondary'),body=element('div',undefined,'mesh2-history-body');if(e)label.append(element('small',clientName(e),'mesh2-history-subject'));
  label.id='mesh2-history-title';dialog.setAttribute('aria-labelledby',label.id);close.type='button';close.setAttribute('aria-label','Schließen');close.onclick=()=>closeHistoryDialog();
  head.append(label,close);dialog.append(head,body);document.body.append(dialog);
  historyDialog={dialog,body,kind,scope,e,title};
  dialog.oncancel=ev=>{ev.preventDefault();closeHistoryDialog()};dialog.onclose=()=>{if(historyDialog?.dialog===dialog)closeHistoryDialog()};
  renderHistoryDialog();if(typeof dialog.showModal==='function')dialog.showModal();else dialog.open=true;
  close.focus?.();
 }
 function renderHistoryDialog(){
  const m=historyDialog;if(!m)return;
  m.body.replaceChildren();const state=historical.get(historyKey(m.kind,m.scope));m.dialog.setAttribute('data-history-state',state?.busy?'loading':state?.loaded?'loaded':'initial');historyControls(m.body,m.kind,m.scope,m.title,m.e);
 }
 function refreshHistory(v){
  if(historyDialog&&historyKey(historyDialog.kind,historyDialog.scope)===v.key)renderHistoryDialog();
  else if(v.kind==='page')draw(true);
 }
 // One bounded, in-memory selection cache. Requests only originate from
 // explicit buttons; routine redraws never retrieve historical data.
 const historical=new Map();let historyAbort=null;
 function historyLive(v){return historical.get(v.key)===v}
 const historyWindows=[['1h',3600000,'1 Stunde'],['6h',21600000,'6 Stunden'],['24h',86400000,'24 Stunden'],['7d',604800000,'7 Tage'],['30d',2592000000,'30 Tage'],['365d',31536000000,'365 Tage']];
 function historyKey(kind,scope){return JSON.stringify([kind,scope])}
 function historyState(kind,scope){
  const key=historyKey(kind,scope);
  if(!historical.has(key)){if(historical.size>=8)historical.delete(historical.keys().next().value);historical.set(key,{key,kind,scope,window:'24h',rows:[],loaded:false,message:'',busy:false,complete:false});}
  return historical.get(key);
 }
 // Name metadata is resolved only from the same current locally known
 // identity. Never pretend that a contemporary name was captured historically.
 function historyIdentityContext(v){
  const scope=v.scope||{},sameMaster=scope.master_id===p?.master_id;
  const ids=new Set([scope.master_id,scope.client_id,scope.device_id,v.series?.from,v.series?.to,v.series?.scope_id].filter(clientID));
  for(const r of arr(v.observations))for(const id of [r.ap_id,r.expected_ap])if(clientID(id))ids.add(id);
  for(const r of arr(v.rows)){
   for(const id of [r.before_ap,r.after_ap,r.topology?.device?.id,r.topology?.device?.parent_id])if(clientID(id))ids.add(id);
   for(const link of arr(r.topology?.links))for(const ep of arr(link.endpoints))if(clientID(ep.device_id))ids.add(ep.device_id);
  }
  const clean=x=>typeof x==='string'&&x.trim()&&x!=='unknown'?x.trim():null;
  const labels=[...ids].sort().map(id=>{
   const dm=sameMaster?devices().filter(d=>d.id===id):[],d=dm.length===1?dm[0]:null;
   const clients=sameMaster?clientEntries().filter(e=>e.id===id):[],c=clients.length===1?clients[0]:null;
   const entries=sameMaster?networkEntries().filter(e=>e.id===id):[],n=entries.length===1?entries[0].device:null;
   const a=sameMaster?ui.historyAlias?.(scope.master_id,id,d?.model):null;
   const alias=clean(a?.name)||clean(c?.profile.name),name=clean(n?.name)||alias;
   const model=clean(d?.model)||clean(a?.model)||clean(n?.model);
   return {id,name,alias,model,display_name:alias||name||null,name_source:name||alias?'local_identity_at_export':'unknown',historical_name:false};
  });
  const primary=scope.client_id||scope.device_id||v.series?.scope_id||scope.master_id;
  const subject=labels.find(x=>x.id===primary)||{id:primary||null,name:null,alias:null,model:null,display_name:null,name_source:'unknown',historical_name:false};
  return {resolved_at:new Date().toISOString(),subject,devices:labels,note:'Names resolved from local identity at export, not historical names.'};
 }
 function historyFilename(v,meta){
  const safe=x=>String(x||'').normalize('NFKD').replace(/[\u0300-\u036f]/g,'').replace(/[^a-zA-Z0-9_-]+/g,'-').replace(/^-+|-+$/g,'').slice(0,65);
  const name=safe(meta.subject.display_name||meta.subject.model)||'Unbekannt',id=safe(v.scope.series_id||meta.subject.id)||'scope';
  const type=v.kind==='deviations'?'Sollabweichungen':v.kind==='watch'?'Verbindungsqualitaet':v.kind==='reconnect'?'Reconnects':v.kind==='reconnect-diagnose'?'Reconnect-Diagnose':v.scope.kind==='topology'?'Topologie':'Messreihe';
  return 'fmhc-'+name+'-'+type+'-'+id+'.json';
 }
 function historyExport(v){
  const meta=historyIdentityContext(v),a=element('a');const blob=new Blob([JSON.stringify({schema_version:1,build:{version:context?.build?.version||null,source_commit:context?.build?.source_commit||null},kind:v.kind,scope:v.scope,exported_at:meta.resolved_at,identity_context:meta,from:v.from,to:v.to,complete:v.complete,coverage:v.coverage||null,rows:v.rows,observations:v.observations||[],observation_state:v.observationState||null,evidence:v.evidence||null,series:v.series||null},null,2)],{type:'application/json'});
  const url=URL.createObjectURL(blob);a.href=url;a.download=historyFilename(v,meta);document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000);
 }
 function calculateHistory(v){
  if(typeof Worker!=='function'){v.stats=null;return}
  try{const worker=new Worker('/history-worker.js');worker.onmessage=e=>{worker.terminate();if(historyLive(v)){v.stats=e.data;draw(true)}};worker.onerror=()=>{worker.terminate();if(historyLive(v)){v.message+=' Statistik-Worker nicht verfügbar.';draw(true)}};worker.postMessage(v.rows)}catch{v.stats=null}
 }
 async function loadHistorical(v,more=false){
  if(v.busy||!ui.readHistorical)return;
  historyAbort?.abort();const ctl=new AbortController();historyAbort=ctl;v.controller=ctl;
  if(!more){v.rows=[];v.observations=[];v.evidence=null;v.coverage=null;v.complete=false;v.next='';v.epoch=null;v.series=null;v.stats=null;v.to=new Date().toISOString();v.from=new Date(Date.parse(v.to)-historyWindows.find(x=>x[0]===v.window)[1]).toISOString()}
  v.busy=true;v.message='Historische Daten werden geladen …';refreshHistory(v);
  try{
   if(v.kind==='page'){
    let pages=0;
    while(pages++<24&&v.rows.length<10000){
     const x=await ui.readHistorical('page',{...v.scope,from:v.from,to:v.to,before:v.next||''},ctl.signal);
     if(!historyLive(v)||ctl.signal.aborted)return;
     if(v.epoch!==null&&v.epoch!==x.epoch)throw Error('Historiengeneration geändert. Neu starten.');
     v.epoch=x.epoch;
     if(v.series&&x.series&&JSON.stringify(v.series)!==JSON.stringify(x.series))throw Error('Messreihen-Kontext geändert.');
     v.series=v.series||x.series;
     const seen=new Set(v.rows.map(r=>r.run_id));for(const row of arr(x.rows)){if(seen.has(row.run_id))throw Error('Doppelter Historienlauf.');seen.add(row.run_id);v.rows.push(row)}
     v.next=x.next||'';v.complete=x.complete===true;v.loaded=true;
     if(v.complete||!v.next||x.reason==='record_unreadable_or_removed')break;
     if(x.reason==='time_budget'&&!x.rows.length)break;
    }
    v.message=v.complete?'Ausgewählter Rohdatenbereich abgefragt.':'Teilbereich geladen. Weitere Daten ausdrücklich nachladen; Messlücken bleiben unbekannt.';
    if(v.scope.kind!=='topology')calculateHistory(v);
   }else{
    const q={identity:v.scope,from:v.from,to:v.to};
    const x=await ui.readHistorical(v.kind==='deviations'?'watch':v.kind,q,ctl.signal);if(!historyLive(v)||ctl.signal.aborted)return;
    v.rows=arr(x.rows);v.observations=arr(x.observations);v.observationState=x.observation_state;v.coverage=x.coverage;v.loaded=true;v.complete=x.complete===true;
    v.evidence=v.kind!=='reconnect'?{deviation_state:x.deviation_state,observation_state:x.observation_state,segment_scan_complete:x.segment_scan_complete,observed_first:x.observed_first,observed_last:x.observed_last,raw_client_history_available:x.raw_client_history_available,observation_limit:x.observation_limit,deviation_limit:x.limit,window_coverage:x.window_coverage}:{retained_count:x.retained_count,retained_first:x.retained_first,retained_last:x.retained_last,attempt_limit:x.attempt_limit,diagnostic_limit:x.diagnostic_limit,segment_scan_complete:x.segment_scan_complete};
    v.message=v.kind!=='reconnect'?'Begrenzte gespeicherte Abweichungen und Endgerätebeobachtungen. Die Infrastruktur-Rohhistorie enthält keine Endgeräteverbindungen. Fehlende Beobachtungen bleiben unbekannt.':'Geschütztes, begrenztes Aktionsprotokoll zum gewählten Zeitraum; keine erneute Aktion.';
   }
  }catch(e){if(!ctl.signal.aborted){v.message='Abruf unterbrochen: '+e.message;v.loaded=v.rows.length>0}}
  finally{v.busy=false;if(historyLive(v)&&v.controller===ctl)refreshHistory(v)}
 }
 function fmhcHistoryTicks(from,to,wide){if(!Number.isFinite(from)||!Number.isFinite(to)||to<=from)return [];const count=wide?5:3;return Array.from({length:count},(_,i)=>from+(to-from)*i/(count-1))}
 function fmhcHistoryShare(n,total){return total>0?Math.max(0,Math.min(100,100*n/total)):0}
 function fmhcRSSIAxis(values){const lo=Math.floor(Math.min(-100,...values)/10)*10,hi=Math.ceil(Math.max(-30,...values)/10)*10;return Array.from({length:(hi-lo)/10+1},(_,i)=>lo+i*10)}
 function historyIcon(kind){
  const paths={clock:'M12 6v6l4 2 M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0',chart:'M3 3v18h18 M7 14l4-4 4 4 5-7',download:'M12 3v12m-5-5 5 5 5-5 M4 17v4h16v-4',history:'M3 12a9 9 0 1 0 3-7 M3 3v6h6 M12 7v5l3 2',clipboard:'M9 5H5v16h14V5h-4 M9 3h6v4H9z m-1 11 3 3 5-6',refresh:'M20 7v5h-5 M4 17v-5h5 M4 12a8 8 0 0 1 14-5l2 5 M20 12a8 8 0 0 1-14 5l-2-5',online:'M5 12l4 4L19 6',offline:'M6 6l12 12M18 6 6 18',unknown:'M9 9a3 3 0 1 1 4 3l-1 2 M12 18h.01'};
  const n=svg('svg',{viewBox:'0 0 24 24',width:16,height:16,fill:'none',stroke:'currentColor','stroke-width':1.7,'stroke-linecap':'round','stroke-linejoin':'round','aria-hidden':'true'});n.append(svg('path',{d:paths[kind]}));return n
 }
 function historyDisclosure(label,icon){
  const detail=element('details',undefined,'fmhc-history-disclosure'),summary=element('summary'),body=element('div',undefined,'body');summary.append(historyIcon(icon),element('span',label));detail.append(summary,body);return {detail,body};
 }
 function historyControls(root,kind,scope,title,client=null){
  // Separate client actions (watch history/reconnect) share a single selection
  // cache only when explicitly selected. No automatic request.
  const key=historyKey(kind,scope),v=historical.get(key)||null;
  const section=element('section',undefined,'mesh2-row mesh2-history-section');if(!client)section.append(element('h4',title));
  const controls=element('div',undefined,'mesh2-range-controls'),select=element('select');
  {select.setAttribute('aria-label','Historischer Zeitraum');for(const [id,,name] of historyWindows){const opt=element('option',name);opt.value=id;select.append(opt)}select.value=v?.window||'24h';select.onchange=()=>{const state=historyState(kind,scope);historyAbort?.abort();state.controller?.abort();historical.delete(key);const next=historyState(kind,scope);next.window=select.value;refreshHistory(next)};const field=element('label',undefined,'fmhc-history-select');field.append(historyIcon('clock'),select);controls.append(field)}
  const start=button(kind==='reconnect'?'Aktionsverlauf laden':'Auswertung starten',()=>{const state=historyState(kind,scope);state.window=select.value;loadHistorical(state)},'history-start-'+kind);start.disabled=!!v?.busy;start.textContent='';start.append(historyIcon(kind==='reconnect'?'history':'chart'),element('span',kind==='reconnect'?'Aktionsverlauf laden':'Auswertung starten'));controls.append(start);
  if(v?.busy)controls.append(button('Abbrechen',()=>v.controller?.abort(),'history-cancel'));
  if(v?.loaded&&!v.busy){const exp=button('JSON exportieren',()=>historyExport(v),'history-export');exp.classList.add('fmhc-history-export');exp.textContent='';exp.append(historyIcon('download'),element('span','JSON exportieren'));controls.append(exp);if(kind==='page'&&!v.complete&&v.next&&v.rows.length<10000)controls.append(button('Weitere Daten laden',()=>loadHistorical(v,true),'history-next'))}
  section.append(controls);
  if(client&&!v?.loaded){
   const empty=element('div',undefined,'fmhc-history-empty');
   empty.append(historyIcon(v?.busy?'refresh':kind==='reconnect'?'history':kind==='watch'?'chart':'clock'),element('strong',v?.busy?'Gespeicherte Daten werden ausgewertet …':kind==='reconnect'?'Noch kein Aktionsverlauf geladen':'Noch keine Auswertung gestartet'),element('small',v?.busy?'Bitte warten.':'Zeitraum wählen und Abruf starten.'));
   section.append(empty);
  }
  const method=element('details',undefined,'mesh2-history-method');method.append(element('summary','Datenbasis und Auswertung'));if(v?.message){if(v.loaded&&kind!=='page')method.append(element('p',v.message,'mesh2-note'));else section.append(element('p',v.message,'mesh2-note'))}
  if(v?.loaded){
   if(kind==='watch'||kind==='deviations'){
    const criteria=['Frequenzband','Access Point','Gesamt'];
    const evidence=v.evidence||{};
    method.append(element('p',evidence.observed_first?'Gespeicherte Beobachtungsgrenzen (ggf. überstehende Randperioden): '+dateText(evidence.observed_first)+' bis '+dateText(evidence.observed_last)+'. Keine Aussage über die Zeit davor, danach oder Messlücken.':'Keine gespeicherten Endgerätebeobachtungen im Suchbereich. Der frühere Ist-Zustand ist unbekannt.','mesh2-note'));
    if(evidence.deviation_state!=='ready'||evidence.observation_state!=='ready'||evidence.segment_scan_complete===false)section.append(element('p','Mindestens eine historische Quelle ist derzeit nicht verfügbar. Ergebnis unvollständig.','mesh2-note'));
    const label=x=>({match:'Im Soll',requirement_deviation:'Anforderungsabweichung',preference_deviation:'Sollabweichung',unknown:'Unbekannt',not_configured:'Keine Vorgabe',required:'Pflicht',preferred:'Bevorzugt'}[x]||'Nicht bewertbar');
    const status=x=>({online:'Online',offline:'Offline',unknown:'Unbekannt'}[x]||'Unbekannt');
    const isDeviation=x=>['requirement_deviation','preference_deviation'].includes(x);
    const observations=arr(v.observations);section.append(element('p','Auswertungszeitraum: '+dateText(v.from)+' – '+dateText(v.to),'mesh2-note'));
    // Periods crossing a requested boundary cannot be split into exact
    // samples. Exclude them from all summary counts; show them separately.
    const inside=observations.filter(r=>Date.parse(r.first)>=Date.parse(v.from)&&Date.parse(r.last)<=Date.parse(v.to)),counts={online:0,offline:0,unknown:0,match:0,deviation:0,unrated:0},aps=new Map(),apCounts=new Map();
    for(const r of inside){
     counts[r.connectivity]=(counts[r.connectivity]||0)+r.samples;
     const states=[r.band_match,r.ap_match];
     if(states.some(isDeviation))counts.deviation+=r.samples;
     else if(states.some(x=>x==='unknown')||states.every(x=>x==='not_configured'))counts.unrated+=r.samples;
     else counts.match+=r.samples;
     if(r.ap_id)apCounts.set(r.ap_id,(apCounts.get(r.ap_id)||0)+r.samples);
     if(r.ap_id&&r.signal_samples&&Number.isFinite(r.signal_min)&&Number.isFinite(r.signal_max)){const a=aps.get(r.ap_id)||{min:r.signal_min,max:r.signal_max,n:0};a.min=Math.min(a.min,r.signal_min);a.max=Math.max(a.max,r.signal_max);a.n+=r.signal_samples;aps.set(r.ap_id,a)}
    }
    const rated=counts.match+counts.deviation,total=counts.online+counts.offline+counts.unknown,exactPeriods=new Set(inside);
    if(kind==='watch'){
     const chart=element('div',undefined,'mesh2-quality-grid'),ranges=element('section',undefined,'fmhc-analysis-card'),distribution=element('section',undefined,'fmhc-analysis-card');ranges.append(element('h4','Empfangssignal · RSSI'));distribution.append(element('h4','AP-Beobachtungen'));
     const values=[...aps],fmt=n=>n.toLocaleString('de-DE'),palette=['#245ba7','#4390be','#78a9c5','#a8c6df','#758ca4'],colors=new Map([...apCounts.keys()].map((id,i)=>[id,palette[i%palette.length]])),apColor=id=>id?colors.get(id)||palette[0]:'#a4aeb9';
     if(values.length){const weak=values.reduce((a,b)=>a[1].min<=b[1].min?a:b),strong=values.reduce((a,b)=>a[1].max>=b[1].max?a:b);const extrema=element('div',undefined,'fmhc-rssi-extrema');for(const [title,entry,v] of [['Stärkstes Signal',strong,strong[1].max],['Schwächstes Signal',weak,weak[1].min]]){const k=element('div');k.append(element('small',title),element('strong',fmt(v)+' dBm · '+(fmhcSignalLevel(v)?.name||'—')),element('small',dname(entry[0])),fmhcSignal(v));extrema.append(k)}ranges.append(extrema);
      const ticks=fmhcRSSIAxis(values.flatMap(([,a])=>[a.min,a.max])),lo=ticks[0],hi=ticks.at(-1),span=hi-lo;const zones=fmhcSignalZones(lo,hi),zoneLegend=element('div',undefined,'fmhc-rssi-zones');for(const z of zones){const n=element('span',z.name);n.setAttribute('data-level',String(z.bars));n.style.flexBasis=100*(z.hi-z.lo)/span+'%';zoneLegend.append(n)}ranges.append(zoneLegend);
      ranges.append(element('p','Spannweite: '+fmt(strong[1].max-weak[1].min)+' dB · '+fmt(values.reduce((n,[,a])=>n+a.n,0))+' RSSI-Messungen'));
      for(const [id,a] of values){const row=element('div',undefined,'mesh2-rssi-range'),track=element('div',undefined,'mesh2-rssi-track'),bar=element('span');bar.style.left=100*(a.min-lo)/span+'%';bar.style.width=100*(a.max-a.min)/span+'%';bar.style.minWidth='3px';bar.style.background=apColor(id);for(const z of zones){const zone=element('i');zone.setAttribute('data-level',String(z.bars));zone.style.left=100*(z.lo-lo)/span+'%';zone.style.width=100*(z.hi-z.lo)/span+'%';track.append(zone)}track.append(bar);row.append(element('strong',dname(id)),element('small',fmt(a.min)+' bis '+fmt(a.max)+' dBm · '+fmhcSignalRange(a.min,a.max)+' · '+fmt(a.n)+' Messungen'),track);ranges.append(row)}
      const axis=element('div',undefined,'mesh2-rssi-axis');for(const tick of ticks)axis.append(element('span',fmt(tick)));ranges.append(axis,element('small','dBm · schwächer → stärker · gemeinsame Skala, kein zeitlicher Verlauf'));
     }else ranges.append(element('p','Keine belegten RSSI-Messwerte.','mesh2-note'));
     const known=[...apCounts.values()].reduce((a,b)=>a+b,0);const donut=element('div',undefined,'fmhc-ap-donut');if(total){let a=0;const segments=[...apCounts,['',Math.max(0,total-known)]].filter(([,n])=>n).map(([id,n],i)=>{const start=a;a+=100*n/total;return apColor(id)+' '+start+'% '+a+'%'});donut.style.background='conic-gradient('+segments.join(',')+')';const count=element('strong',fmt(total));donut.append(count);distribution.append(donut);fmhcFitDonut(donut,count)}for(const [id,n] of [...apCounts,['',Math.max(0,total-known)]]){if(!n)continue;const row=element('div',undefined,'mesh2-ap-share'),bar=element('div',undefined,'fmhc-share-track'),fill=element('span');fill.style.width=fmhcHistoryShare(n,total)+'%';fill.style.background=apColor(id);bar.append(fill);bar.setAttribute('role','meter');bar.setAttribute('aria-label',id?dname(id):'AP unbekannt');bar.setAttribute('aria-valuemin','0');bar.setAttribute('aria-valuemax',String(total));bar.setAttribute('aria-valuenow',String(n));row.append(element('strong',id?dname(id):'AP unbekannt'),element('span',fmt(n)+' / '+fmt(total)+' · '+fmt(Math.round(n/total*1000)/10)+' %'),bar);distribution.append(row)}
     if(!total)distribution.append(element('p','Keine zuordenbaren Stichproben.','mesh2-note'));distribution.append(element('small','Stichprobenanteile, keine zeitgewichtete Verteilung.'));chart.append(distribution,ranges);section.append(chart);
     if(total){const compare=element('table',undefined,'mesh2-ap-table'),header=element('tr');for(const h of ['Access Point','RSSI Min / Max','Signalqualität','Messungen','Anteil'])header.append(element('th',h));compare.append(header);
      for(const [id,n] of [...apCounts,['',Math.max(0,total-known)]]){if(!n)continue;const a=aps.get(id),row=element('tr'),name=element('td',id?dname(id):'AP unbekannt');name.style.borderLeft='4px solid '+apColor(id);const quality=element('td',a?fmhcSignalRange(a.min,a.max):'—');if(a&&fmhcSignalLevel(a.min)&&fmhcSignalLevel(a.max)&&a.min<=a.max)quality.append(fmhcSignal(a.min,'Das Symbol zeigt die schwächste gemessene Qualität der Spannweite.'));row.append(name,element('td',a?fmt(a.min)+' / '+fmt(a.max)+' dBm':'—'),quality,element('td',a?fmt(a.n):'—'),element('td',fmt(n)+' · '+fmt(Math.round(n/total*1000)/10)+' %'));compare.append(row)}const card=element('section',undefined,'fmhc-analysis-card');card.append(element('h4','Access-Point-Vergleich'),compare);section.append(card)}
     if(inside.length!==observations.length)section.append(element('p','Randperioden ausgeschlossen: '+(observations.length-inside.length),'mesh2-note'));section.append(method);root.append(section);return;
    }
    const rate=rated?Math.round(counts.match/rated*1000)/10:null;
    const ring=element('div',undefined,'mesh2-history-ring');ring.style.setProperty('--pct',(rate??0)+'%');const required=inside.filter(r=>[r.band_match,r.ap_match].includes('requirement_deviation')).reduce((n,r)=>n+r.samples,0);ring.style.setProperty('--prefEnd',(rated?100*(rated-required)/rated:0)+'%');ring.setAttribute('data-empty',String(!rated));ring.append(element('strong',rate==null?'—':rate.toLocaleString('de-DE')+' %'),element('small','Im Soll'));
    const overview=element('div',undefined,'mesh2-history-overview'),copy=element('div');copy.append(element('strong',!rated?'Keine bewertbaren Messungen':counts.deviation?counts.deviation+' abweichende Messungen':'Keine Sollabweichungen festgestellt'),element('p',counts.match.toLocaleString('de-DE')+' von '+rated.toLocaleString('de-DE')+' bewertbaren Messungen im Soll'),element('small',total.toLocaleString('de-DE')+' Stichproben'));overview.append(ring,copy);section.append(overview);const connectivity=element('div',undefined,'mesh2-history-counts');for(const [label,n,icon] of [['Online',counts.online,'online'],['Offline',counts.offline,'offline'],['Unbekannt',counts.unknown,'unknown']]){const item=element('div');item.append(historyIcon(icon),element('small',label),element('strong',n.toLocaleString('de-DE')));connectivity.append(item)}section.append(connectivity);
    if(counts.deviation){const criteria=element('section',undefined,'fmhc-analysis-card');criteria.append(element('h4','Abweichungen nach Kriterium'));for(const [key,name] of [['band_match','Frequenzband'],['ap_match','Access-Point-Zuordnung']]){const n=inside.filter(r=>isDeviation(r[key])).reduce((sum,r)=>sum+r.samples,0);if(!n)continue;const required=inside.filter(r=>r[key]==='requirement_deviation').reduce((sum,r)=>sum+r.samples,0),row=element('div',undefined,'fmhc-criterion'),bar=element('div',undefined,'fmhc-share-track'),req=element('span'),pref=element('span');req.style.width=fmhcHistoryShare(required,rated)+'%';req.style.background='var(--error)';pref.style.width=fmhcHistoryShare(n-required,rated)+'%';pref.style.background='var(--warn)';bar.append(req,pref);row.append(element('strong',name),element('small',(rated?(100*n/rated).toLocaleString('de-DE',{maximumFractionDigits:1}):'—')+' %'),bar,element('p',n.toLocaleString('de-DE')+' von '+rated.toLocaleString('de-DE')+' bewertbaren Messungen außerhalb der '+(key==='ap_match'?'AP-Vorgabe':'Bandvorgabe')+'.'));criteria.append(row)}criteria.append(element('small','Kriterien können sich überschneiden; Gesamtzahl ohne Doppelzählung.'));section.append(criteria)}
    section.append(element('p','Stichproben, keine zeitgewichtete Verfügbarkeit. Messlücken bleiben unbekannt.','mesh2-note'));
    if(inside.length!==observations.length){
     const c=evidence.window_coverage;
     const note=c?`In den gelesenen Perioden sind im Zeitraum ${c.min_samples.toLocaleString('de-DE')}–${c.max_samples.toLocaleString('de-DE')} Stichproben belegt bzw. möglich. ${c.exact_samples.toLocaleString('de-DE')} lassen sich exakt zuordnen. ${c.boundary_periods} Randperioden: genaue Anzahl, Verteilung und RSSI im Fenster sind nicht bestimmbar.`:'Randperioden vorhanden; genaue Anzahl und RSSI im Zeitraum nicht bestimmbar.';
     section.prepend(element('p',note,'fmhc-boundary-note'));
    }
    const periods=observations.slice().sort((a,b)=>Date.parse(a.first)-Date.parse(b.first)),groups=[];
    const key=r=>JSON.stringify([r.connectivity,r.ap_id,r.band,r.band_match,r.ap_match,r.expected_bands,r.expected_ap,r.band_policy,r.ap_policy]);
    for(const r of periods){let g=groups[groups.length-1];if(!g||g.key!==key(r)||!exactPeriods.has(r)||g.rows.some(x=>!exactPeriods.has(x))){g={key:key(r),rows:[],samples:0};groups.push(g)}g.rows.push(r);g.samples+=r.samples}
    const from=Date.parse(v.from),to=Date.parse(v.to),duration=to-from,bar=element('div',undefined,'mesh2-history-timeline'),legend=element('div',undefined,'mesh2-history-legend');for(const [key,name] of [['ok','Im Soll'],['watch','Sollabweichung'],['alert','Anforderungsabweichung'],['unknown','Unbekannt'],['gap','Keine Messdaten'],['boundary','Randperiode (Anzahl ungewiss)']]){const e=element('span',name);e.dataset.state=key;legend.append(e)}
    const state=r=>[r.band_match,r.ap_match].includes('requirement_deviation')?'alert':[r.band_match,r.ap_match].includes('preference_deviation')?'watch':r.connectivity==='unknown'||[r.band_match,r.ap_match].includes('unknown')?'unknown':r.connectivity==='online'&&[r.band_match,r.ap_match].includes('match')?'ok':'unknown';
    const detail=element('dialog',undefined,'mesh2-history-modal mesh2-period-modal');let opener=null;const returnToTimeline=()=>{detail.remove();opener?.focus?.()};detail.onclose=returnToTimeline;detail.oncancel=returnToTimeline;
    function show(g,range,source){
     opener=source;
     for(const segment of bar.querySelectorAll('[data-group]'))segment.setAttribute('aria-pressed',String(!!g&&segment.getAttribute('data-group')===String(groups.indexOf(g))));
     detail.replaceChildren();const head=element('div',undefined,'mesh2-reconnect-head'),close=button('Zurück',()=>{detail.close?.();returnToTimeline()},'period-close');head.append(element('h3',g?'Verbindungsdetails':'Keine Messdaten'),close);detail.append(head);
     const body=element('div',undefined,'mesh2-history-body');
     if(!g){body.append(element('p',dateText(range[0])+' – '+dateText(range[1])+': Keine belegte Beobachtung.'))}
     else{const r=g.rows[0],last=g.rows[g.rows.length-1];
      body.append(element('p',dateText(r.first)+' – '+dateText(last.last)));if(g.rows.some(x=>!exactPeriods.has(x)))body.append(element('p','Gesamte gespeicherte Randperiode, nicht auf den gewählten Zeitraum begrenzt. Messanzahl und RSSI beziehen sich ausschließlich auf die ganze Periode.','fmhc-boundary-note'));
      const signal=g.rows.filter(x=>x.signal_samples>0&&fmhcSignalLevel(x.signal_min)&&fmhcSignalLevel(x.signal_max)&&x.signal_min<=x.signal_max);
      const ticks=signal.length?fmhcRSSIAxis(signal.flatMap(x=>[x.signal_min,x.signal_max])):[],lo=ticks[0],hi=ticks.at(-1),span=hi-lo;
      const kpis=element('div',undefined,'fmhc-detail-kpis');for(const [k,v] of [['Messungen',g.samples],['Technische Perioden',g.rows.length],['RX-Spannweite',signal.length?Math.min(...signal.map(x=>x.signal_min))+' bis '+Math.max(...signal.map(x=>x.signal_max))+' dBm':'—']]){const kpi=element('div',undefined,'mesh2-fact');kpi.append(element('small',k),element('strong',String(v)));kpis.append(kpi)}body.append(kpis);
      facts(body,[['Verbindung',status(r.connectivity)],['AP Ist',r.ap_id?dname(r.ap_id):'Unbekannt'],['AP Soll',r.expected_ap?dname(r.expected_ap):'—'],['AP Bewertung',label(r.ap_match)],['Band Ist',r.band||'Unbekannt'],['Band Soll',arr(r.expected_bands).join(' / ')||'—'],['Band Bewertung',label(r.band_match)]]);
      if(g.rows.length>1)body.append(element('p','Mehrere technische Perioden; mögliche Messunterbrechungen bleiben getrennt.','mesh2-note'));
      const technical=historyDisclosure('Technische Perioden ('+g.rows.length+')','clipboard');technical.detail.open=true;
      for(const row of g.rows){const d=element('article',undefined,'fmhc-period-card');d.append(element('strong',dateText(row.first)+' – '+dateText(row.last)),element('span',row.samples+(row.samples===1?' Messung':' Messungen')));if(signal.includes(row)){const min=row.signal_min,max=row.signal_max,track=element('div',undefined,'mesh2-rssi-track fmhc-period-track'),fill=element('span');fill.style.left=100*(min-lo)/span+'%';fill.style.width=100*(max-min)/span+'%';fill.style.minWidth='3px';fill.style.background='#4582ba';track.setAttribute('aria-label',min+' bis '+max+' dBm');track.append(fill);d.append(element('small',min+' … '+max+' dBm'),track);const axis=element('div',undefined,'mesh2-rssi-axis');for(const tick of ticks)axis.append(element('span',String(tick)));d.append(axis)}else d.append(element('small','Keine belegten RSSI-Messwerte.'));d.append(element('p','Sollrevision '+(row.scope?.revision||'unbekannt'),'mesh2-note'));technical.body.append(d)}body.append(technical.detail);
     }detail.append(body);section.append(detail);if(typeof detail.showModal==='function')detail.showModal();else detail.open=true;close.focus?.();
    }
    function segment(a,b,kind,g){if(!(duration>0)||b<a)return;const n=button('',()=>show(g,[new Date(a).toISOString(),new Date(b).toISOString()],n),'timeline-'+a+'-'+kind);n.className='mesh2-timeline-segment';n.style.left=(100*(a-from)/duration)+'%';n.style.width=(100*(b-a)/duration)+'%';if(a===b)n.classList.add('mesh2-timeline-point');n.setAttribute('data-state',kind);if(g)n.setAttribute('data-group',String(groups.indexOf(g)));n.setAttribute('aria-label',(g?(kind==='boundary'?'Randperiode – Anzahl im Zeitraum ungewiss':g.samples+' Messungen · '+kind):'Keine Messdaten')+' · '+dateText(new Date(a).toISOString()));bar.append(n)}
    let cursor=from;
    for(const g of groups)for(const r of g.rows){const a=Math.max(from,Date.parse(r.first)),b=Math.min(to,Date.parse(r.last));if(a>cursor)segment(cursor,a,'gap',null);segment(a,b,exactPeriods.has(r)?state(r):'boundary',g);cursor=Math.max(cursor,b)}
    if(cursor<to)segment(cursor,to,'gap',null);
    const axis=element('div',undefined,'mesh2-history-axis');for(const t of fmhcHistoryTicks(from,to,true))axis.append(element('span',new Date(t).toLocaleString('de-DE',{day:'2-digit',month:'2-digit',hour:'2-digit',minute:'2-digit'})));const timeline=element('section',undefined,'fmhc-analysis-card');timeline.append(element('h4','Verbindungsverlauf'),bar,axis,legend);section.append(timeline);
   }else if(kind==='reconnect'){
    const evidence=v.evidence||{};
    section.append(element('p',v.rows.length+' gespeicherte Vorgänge im gewählten Zeitraum. Filter bezieht sich auf den Beginn des Vorgangs: '+dateText(v.from)+' bis '+dateText(v.to)+'.','mesh2-note'));
    if(evidence.segment_scan_complete===false)section.append(element('p','Das geschützte Archiv konnte nicht vollständig durchsucht werden.','mesh2-note'));
    if(!v.rows.length){section.append(element('p','Keine gespeicherten Reconnects oder Diagnosen in diesem Zeitraum. Wähle bei Bedarf einen längeren Zeitraum.','mesh2-note'));
     if(evidence.retained_first)section.append(element('p','Bekannter gespeicherter Bereich: '+dateText(evidence.retained_first)+' bis '+dateText(evidence.retained_last)+'.','mesh2-note'));const next=historyWindows[historyWindows.findIndex(x=>x[0]===v.window)+1];if(next)section.append(button('Längeren Zeitraum wählen',()=>{select.value=next[0];select.onchange()},'history-longer'))}
    const counts=element('div',undefined,'mesh2-history-counts'),diagnoses=v.rows.filter(r=>r.state==='diagnostic_ready'||r.detail?.diagnose_only===true).length,verified=v.rows.filter(r=>r.verified&&r.state!=='diagnostic_ready'&&r.detail?.diagnose_only!==true).length;
    for(const [name,count,icon] of [['Diagnosen',diagnoses,'clipboard'],['Verifizierte Reconnects',verified,'refresh'],['Weitere Vorgänge',Math.max(0,v.rows.length-diagnoses-verified),'history']]){const item=element('div');item.append(historyIcon(icon),element('small',name),element('strong',String(count)));counts.append(item)}section.append(counts);
    let lastDay='';
    for(const r of v.rows){
     const result=r.detail,details=element('details',undefined,'mesh2-history-event'),day=new Date(r.at).toLocaleDateString('de-DE');
     if(day!==lastDay){section.append(element('h4',day,'mesh2-history-day'));lastDay=day}
     const state=r.state==='diagnostic_ready'?'Diagnose erfolgreich':r.verified?'Erfolgreich verifiziert':r.state==='uncertain'?'Nicht vollständig verifiziert':reconnectStages[r.state]||'Nicht bestätigt';
     const summary=element('summary');summary.append(historyIcon(r.state==='diagnostic_ready'||result?.diagnose_only?'clipboard':'refresh'),element('strong',state),element('span',new Date(r.at).toLocaleTimeString('de-DE')),element('small',r.dismissed?'Quittiert':'Nicht quittiert'));details.append(summary);
     const body=element('div',undefined,'body');
     if(r.completed_at)body.append(element('p','Abgeschlossen: '+dateText(r.completed_at),'mesh2-note'));
     if(result&&client){const card=reconnectResultCard(client,result,true,!result.at||Date.parse(result.at)!==Date.parse(r.at));if(r.verified||r.state==='diagnostic_ready')card.classList.add('fmhc-history-result-inner');body.append(card)}else body.append(element('p','Weitere gespeicherte Details nicht verfügbar.','mesh2-note'));
     details.append(body);section.append(details);
    }
   }else if(v.scope.kind==='topology'){
    section.append(element('p','Gespeicherte Infrastrukturbeobachtungen; nicht beobachtet ist kein Offline-Nachweis. Historische Sollvorgaben sind hier nicht rekonstruiert.','mesh2-note'));
    section.append(table(['Abrufzeit','Status','Parent / Uplink','Verbindungen','Direkter Zugriff'],v.rows.slice(0,200).map(r=>[dateText(r.at),r.topology?'Beobachtet':'Nicht beobachtet / unbekannt',r.topology?.device?.parent_id?dname(r.topology.device.parent_id)+' / '+r.topology.device.uplink:'—',r.topology?String(r.topology.links.length)+(r.topology.truncated?' (begrenzt)':''):'—',r.topology?.device?.reachability||'Unbekannt'])));
   }else{
    if(v.stats){const z=v.stats;section.append(element('p','Numerische Stichproben: '+z.count+' · ohne Zahlenwert: '+z.missing,'mesh2-note'));facts(section,[['Min / Max',[z.min,z.max].map(x=>x??'—').join(' / ')],['Median / MAD',[z.median,z.mad].map(x=>x??'—').join(' / ')],['P10 / P90',[z.p10,z.p90].map(x=>x??'—').join(' / ')],['P90–P10',z.spread??'—']])}
    section.append(element('p','Stichproben: '+v.rows.length+' · letzte 200 unten. Kein interpolierter Verlauf; unbekannt ist nicht null.','mesh2-note'));
    section.append(table(['Abrufzeit','Wert','Status'],v.rows.slice(0,200).map(r=>[dateText(r.point?.at||r.at),r.point?.value??r.point?.category??'—',r.state])));
   }
  }
  if(v?.loaded&&kind!=='page')section.append(method);root.append(section)
 }
 function clientDetail(root,e){
  const o=e.observation,profile=e.profile;
  const ip=typeof e.row.ipv4==='string'&&/^\d{1,3}(?:\.\d{1,3}){3}$/.test(e.row.ipv4)&&e.row.ipv4.split('.').every(n=>Number(n)<=255)?e.row.ipv4:null;
  const ipLabel=o&&ip?ip+(!isCurrent()||reconnectPaused()?' (letzter Abruf)':''):(networkIPLabel(networkEntries().find(x=>x.id===e.id)?.device)||'Unbekannt');
  detailHeader(root,clientName(e),'Endgerät · '+(clientPurpose[profile.purpose]||'Individuell'),clientTag(e),{meta:ipLabel,actions:watchActions(e)});
  appendWatchedReconnectResult(root,e);
  if(e.row.reconnect?.reason&&!e.row.reconnect.allowed&&watchedReconnectEligible(e,true))root.append(element('p',reconnectReasons[e.row.reconnect.reason]||'Reconnect derzeit nicht freigegeben.','mesh2-note'));
  const aggregate=clientTag(e)[0]==='alert'?'requirement_deviation':clientTag(e)[0]==='watch'?'preference_deviation':'unknown';
  if(['requirement_deviation','preference_deviation'].includes(aggregate)){
   const duration=element('p','','mesh2-note');duration.append(element('strong','Außer Soll · '),clientDuration(e,'aggregate',aggregate));root.append(duration);
  }
  root.append(element('p',o?'Abruf '+dateText(e.row.acquired_at):'Kein passender Abruf','mesh2-note'));
  if(e.ap)connectionGraphic(root,{...endpointCard(e.ap),tag:mapDisplayTag(localInfrastructureTag(e.ap))},{name:clientName(e),model:'Endgerät',tag:clientTag(e),key:'detail-client|'+e.id,editor:clientEditor(e)},[{band:clientBand(e),forward:clientRate(e,'ap_to_client')==='—'?'Unbekannt':clientRate(e,'ap_to_client')+' Mbit/s',reverse:clientRate(e,'client_to_ap')==='—'?'Unbekannt':clientRate(e,'client_to_ap')+' Mbit/s',tag:clientTag(e),compact:true,...clientFindings(e),signals:clientSignals(e),action:()=>chooseClientLink(e),key:'detail-client-link|'+e.id}]);
  else root.append(element('p','Keine belegte AP-Zuordnung – kein Offline-Nachweis.','mesh2-note'));
  const comparisons=statusTable(['Eigenschaft','Soll','Ist','Bewertung'],[['Frequenzband',arr(profile.bands).join(' / ')||'Keine Vorgabe',o?clientBand(e):'Unbekannt',clientCheck(e,'band_match')],['Access Point',profile.preferred_ap?dname(profile.preferred_ap):'Keine Vorgabe',e.ap?dname(e.ap):'Unbekannt',clientCheck(e,'ap_match')]]);
  const comparisonRows=comparisons.querySelectorAll('tr');
  if(comparisonRows.length===3){
   comparisonRows[0].append(element('th','Außer Soll seit'));
   ['band_match','ap_match'].forEach((key,i)=>{const cell=element('td');cell.append(clientDuration(e,key,e.row[key]));comparisonRows[i+1].append(cell)});
  }
  root.append(element('h4','Individuelle Sollvorgaben'),comparisons);
  root.append(element('p',(!watched.active||!isCurrent()?'Historische Beobachtung, kein Live-Status.':'Band-/AP-Sollvergleich, kein Health-Urteil.'),'mesh2-note'));
  fold(root,'client-tech|'+e.id,'Technische Details',body=>{
   if(o&&clientFields(e).length){const fs=clientFields(e),matrix=element('table',undefined,'mesh2-direction-matrix'),head=element('tr');for(const t of ['Kennzahl','AP → Gerät','Gerät → AP'])head.append(element('th',t));matrix.append(head);
    for(const [name,fields] of [['PHY aktuell',['cur_data_rate_tx','cur_data_rate_rx']],['PHY max.',['max_data_rate_tx','max_data_rate_rx']],['SNR',['tx_rsni','rx_rsni']],['RSSI',['tx_rcpi','rx_rcpi']]]){const row=element('tr');row.append(element('th',name));for(const dir of Object.keys(clientDirection)){const matches=fs.filter(f=>fields.includes(f.field)&&f.direction===dir),f=matches.length===1?matches[0]:null,cell=element('td',f?clientValue(f):o.medium==='LAN'&&['SNR','RSSI'].includes(name)?'Nicht anwendbar':'Unbekannt');if(f&&name==='RSSI')cell.append(fmhcSignal(fmhcSignalField(f)));row.append(cell)}matrix.append(row)}body.append(matrix,element('p','SNR: Signal-Rausch-Abstand · RSSI: Empfangssignal','mesh2-note'))}
   else body.append(element('p','Keine qualifizierten Messwerte für diesen Topologieabruf.','mesh2-note'));
   body.append(element('p','PHY ist kein Nutzdatendurchsatz. Abrufzeit ist nicht Hersteller-Messzeit. Abweichungsdauer nur aus belegten Monitoringzyklen; keine Rückdatierung oder Fortschreibung über Messlücken.','mesh2-note'));
  });
  appendClientHistory(root,e);
 }

 function compactTopology(ds,ls,entries,pairs,map,localRoot=null,selectedID=null){
  const tree=element('div',undefined,'mesh2-compact-tree'),seen=new Set(),byID=new Map(ds.map(d=>[d.id,d])),children=new Map();
  const depths=rootedDepth();
  for(const d of ds){if(d.id!==(localRoot||p.master_id)&&byID.has(d.parent_id)&&depths.has(d.id)){const a=children.get(d.parent_id)||[];a.push(d);children.set(d.parent_id,a)}}
  const linkIcon=medium=>svg('svg',{viewBox:'0 0 24 24',width:18,height:18,fill:'none',stroke:'currentColor','stroke-width':1.8,'stroke-linecap':'round','aria-hidden':'true'});
  function connectionIcon(medium){const icon=linkIcon(medium);icon.append(svg('path',{d:medium==='LAN'?'M4 3h16v13H4z M8 16v5m8-5v5M8 7v4m4-4v4m4-4v4':medium==='WLAN'?'M2 8a15 15 0 0 1 20 0 M5 12a10 10 0 0 1 14 0 M9 16a5 5 0 0 1 6 0 M12 20h.01':'M5 12h14'}));return icon}
  const attach=(root,d)=>{
   if(seen.has(d.id))return;seen.add(d.id);
   const branch=element('div',undefined,'mesh2-compact-branch'),q=pairs.find(q=>q.peers.includes(d.id)&&q.peers.includes(d.parent_id));
   if(q){const a=button('',()=>choose('pair',q.key),'compact-pair|'+q.key),summary=mapForwardSummary(q,false),band=compactPairBand(q),rate=summary.value==null?'—':(summary.aggregate?'Σ ':'→ ')+mapRate(summary.value);a.className='mesh2-compact-client-link';a.append(connectionIcon(q.links.every(l=>l.medium==='LAN')?'LAN':q.links.every(l=>l.medium==='WLAN')?'WLAN':'unknown'),element('span',band.replace(/^WLAN /,'')),element('strong',rate));a.setAttribute('aria-label',band+' · '+rate+' · '+summary.status.reason);branch.append(a)}
   const card=element('div',undefined,'mesh2-compact-card'),name=button('',()=>choose('device',d.id),'device|'+d.id),tag=mapDisplayTag(localInfrastructureTag(d.id));name.className='mesh2-compact-name';name.append(networkIcon('router'),element('span',dname(d.id)));name.setAttribute('aria-label',dname(d.id)+' · '+tag[1]);card.append(name,compactPill(tag));card.setAttribute('data-state',tag[0]);if(d.id===selectedID)card.setAttribute('data-selected','true');const actions=element('div',undefined,'mesh2-tile-actions');appendEdit(actions,deviceEditor(d.id),'compact-edit|'+d.id);
   const kids=children.get(d.id)||[],clients=entries.filter(e=>e.ap===d.id);
   if(kids.length||clients.length){const expanded=!collapsedBranches.has(d.id),toggle=button('',()=>{if(expanded)collapsedBranches.add(d.id);else collapsedBranches.delete(d.id);draw(true)},'compact-toggle|'+d.id);toggle.className='mesh2-compact-toggle';toggle.append(networkIcon(expanded?'expanded':'details'));toggle.setAttribute('aria-expanded',String(expanded));toggle.setAttribute('aria-label',(expanded?'Zweig einklappen: ':'Zweig ausklappen: ')+dname(d.id));actions.append(toggle)}
   if(actions.children.length)card.append(actions);if(q)card.append(branch.firstChild);branch.append(card);root.append(branch);
   if((collapsedBranches.has(d.id))||!kids.length&&!clients.length)return;
   const nested=element('div',undefined,'mesh2-compact-children');branch.append(nested);
   for(const k of kids)attach(nested,k);
   for(const e of clients)client(nested,e);
  };
  function client(root,e){const branch=element('div',undefined,'mesh2-compact-branch'),card=element('div',undefined,'mesh2-compact-card mesh2-compact-client'),name=button('',()=>choose('client',e.id),'client|'+e.id),tag=mapDisplayTag(clientTag(e));name.className='mesh2-compact-name';name.append(networkIcon('device'),element('span',clientName(e)));card.append(name,compactPill(tag));card.setAttribute('data-state',tag[0]);const profile=monitoredProfile(e),editor=clientEditor(e),actions=element('div',undefined,'mesh2-tile-actions');if(profile){appendEdit(actions,editor,'compact-edit-client|'+e.id);actions.append(networkAction('minus','Aus Monitoring entfernen','compact-remove|'+e.id,!ui.canRemoveWatch?.(profile),'Entfernen derzeit nicht möglich',()=>ui.removeWatch?.(profile)))}else actions.append(networkAction('plus','Ins Monitoring aufnehmen','compact-add|'+e.id,!editor.enabled,editor.title,editor.action));card.append(actions);if(e.ap){const rate=clientRate(e,'ap_to_client'),edge=button('',()=>chooseClientLink(e),'compact-client-link|'+e.id);edge.className='mesh2-compact-client-link';edge.append(connectionIcon(clientBand(e)==='LAN'?'LAN':clientBand(e).includes('GHz')?'WLAN':'unknown'),element('span',clientBand(e)),element('strong',rate==='—'?'—':'→ '+rate+' Mbit/s'));card.append(edge)}branch.append(card);root.append(branch)}
  const master=byID.get(localRoot||p.master_id);if(master)attach(tree,master);
  for(const d of ds.filter(d=>!depths.has(d.id))){tree.append(element('small','Ohne belegten Uplink','mesh2-note'));attach(tree,d)}
  const unassigned=entries.filter(e=>!byID.has(e.ap));if(unassigned.length){tree.append(element('small','Ohne belegte Zuordnung','mesh2-note'));for(const e of unassigned)client(tree,e)}
  map.replaceChildren(tree);
 }
 function widthEvidenceText(l){
  const ev=assess(l),sides=ev.checks.filter(x=>x.unit==='MHz'),names=orderedPeers(l);
  return bandLabel(l)+' · '+sides.map((x,i)=>dname(names[i])+': '+(x.actual==null?'unbekannt':x.actual+' MHz')).join(' / ')+(ev.coverage==='historical'?' (historisch)':'')+(sides.some(x=>x.conflict||x.sideDisagreement)?' · widersprüchlich':'');
 }
 function fitWidth(map,w){const available=map.clientWidth;return available>0?Math.max(.01,Math.floor(Math.min(1,available/w)*100)/100):1}
 function zoomLabel(){
  const n=get('mesh2-zoom-label');n.textContent=(autoZoom?'Auto · ':'')+Math.round(zoom*100)+' %';
  get('mesh2-zoom-reset').setAttribute('aria-pressed',String(autoZoom));
 }
 function applyZoom(){
  if(!graphSize)return;
  const map=get('mesh2-graph'),{w,height,graph}=graphSize;
  if(autoZoom){
   if(!selection&&map.clientWidth>0)zoom=fitWidth(map,w)
  }
  graph.setAttribute('width',Math.max(1,Math.floor(w*zoom)));
  graph.setAttribute('height',Math.max(1,Math.floor(height*zoom)));
  zoomLabel()
 }
 function drawGraph(ds,ls,local=null){
  const entries=local?local.entries:showClients?clientEntries():[],pairs=logicalPairs(ls);
  const {w,height,pos,sections,extraPos,treeKeys,unknownColumn}=horizontalLayout(ds,entries,pairs,local?.root);
  const targetMap=local?local.map:get('mesh2-graph');
  if(!local){lastGraphWidth=w;const fit=fitWidth(targetMap,w);compactActive=layoutMode==='compact'||(layoutMode==='auto'&&autoZoom&&fit<.5);
   syncLayoutSegments(compactActive?'compact':'topology');
   if(compactActive){graphSize=null;compactTopology(ds,ls,entries,pairs,targetMap);get('mesh2-zoom-label').textContent='Kompakt';return}}
  if(local&&localAutoZoom&&fitWidth(targetMap,w)<.5){localGraphSize=null;compactTopology(ds,ls,entries,pairs,targetMap,local.root,local.id);if(local.controls)local.controls.hidden=true;return}
  const graph=svg('svg',{class:'mesh2-svg',viewBox:'0 0 '+w+' '+height,width:Math.round(w*zoom),height:Math.round(height*zoom),role:'group','aria-label':'Interaktive horizontale Mesh-Topologie','data-layout':'horizontal'});
  if(local)graph.setAttribute('data-scope',local.id);
  for(const section of sections)graph.append(svgText(18,section.y,section.text,'mesh2-client-unbound',{'data-max-width':w-36}));
  if(unknownColumn){const {x,y}=unknownColumn;graph.append(svgText(x-106,y,'Überwachte Endgeräte','mesh2-client-unbound mesh2-unbound-column',{'data-max-width':212}),svgText(x-106,y+16,'Ohne belegte Zuordnung','mesh2-map-legend-note',{'data-max-width':212}))}
  for(const q of pairs){
   const a=pos.get(q.peers[0]),b=pos.get(q.peers[1]),tag=mapDisplayTag(aggregateObservations(q.links)),unbound=!treeKeys.has(q.key);
   const route=unbound?extraPos.get(q.key):a&&b?horizontalRoute(a,b):null;
   if(!route)continue;
   const bands=pairBandLabels(q).join(' / '),g=svgButton('pair',q.key,pairName(q)+' · '+bands+' · '+tag[1],tag,()=>choose('pair',q.key));
   g.setAttribute('data-health-state','unknown');g.setAttribute('data-band',q.links.length===1?bandOf(q.links[0])||'unknown':'multiple');
   g.setAttribute('data-medium',q.links.every(l=>l.medium==='LAN')?'LAN':q.links.every(l=>l.medium==='WLAN')?'WLAN':'mixed');
   g.setAttribute('data-hierarchy',unbound?'unbound':'rooted');
   if(selection?.type==='link'&&q.links.some(l=>l.id===selection.id))g.setAttribute('aria-pressed','true');
   if(!unbound)g.append(svg('path',{d:route.path,class:'mesh2-edge-line'}),svg('path',{d:route.path,class:'mesh2-edge-hit'}));
   pairMapLabel(g,q,route.x,route.y,unbound);
   const expanded=mapIsExpanded('pair',q.key),top=route.y-pairLabelHeight(q,unbound)/2;mapActionDivider(g,route.x+128,top,pairLabelHeight(q,unbound));graph.append(g);
   const stripHeight=Math.max(22,pairLabelHeight(q,unbound)-(expanded?27:4)),stripY=top+2+stripHeight/2;
   const disclosure=mapAction(graph,'pair-disclosure|'+q.key,expanded?'Verbindungsdetails einklappen':'Verbindungsdetails ausklappen',route.x+144,stripY,()=>toggleMapDetails('pair',q.key),false,'disclosure',stripHeight,tag);
   const hit=disclosure.querySelectorAll('rect')[0];if(hit){hit.setAttribute('y',top+2);hit.setAttribute('height',stripHeight)}
   disclosure.setAttribute('aria-expanded',String(expanded));mapChevron(disclosure,route.x+144,stripY,expanded);
   if(expanded)drawMapEdit(graph,manualEditor(q.links),'pair-edit|'+q.key,route.x+144,top+pairLabelHeight(q,unbound)-13,26,tag);
  }
  for(const d of ds){
   if(!pos.has(d.id))continue;
   const {x,y}=pos.get(d.id),tag=mapDisplayTag(localInfrastructureTag(d.id)),name=dname(d.id);
   const full=label(ds,d.id,p.master_id),g=svgButton('device',d.id,full+(d.id===p.master_id?' · Zur Mesh-Übersicht':'')+' · Soll: '+tag[1]+' · Health nicht qualifiziert',tag,()=>choose('device',d.id));g.setAttribute('data-health-state','unknown');
   g.append(svg('rect',{x:x-106,y:y-43,width:212,height:86,rx:13,class:'mesh2-node-card'}));
   g.append(svg('circle',{cx:x-85,cy:y-20,r:6,class:'mesh2-node-dot'}));
   g.append(...nodeName(x-72,y,name,d.id===p.master_id?164:144));
   g.append(svgText(x-87,y+9,cut(d.role==='master'?'Mesh Master · '+(d.model||''):d.model||'Mesh-Gerät',30),'mesh2-node-sub'));
   g.append(svgText(x-87,y+26,tag[1],'mesh2-node-state'));
   const editor=deviceEditor(d.id);if(editor)mapActionDivider(g,x+74,y-43,86);graph.append(g);drawMapEdit(graph,editor,'device-edit|'+d.id,x+90,y,86,tag);
  }
  drawClients(graph,entries,pos);
  const map=local?local.map:get('mesh2-graph'),left=map.scrollLeft,top=map.scrollTop;map.replaceChildren(graph);map.scrollLeft=left;map.scrollTop=top;
  if(local){localGraphSize={w,height,graph,map,reset:local.reset};applyLocalZoom()}else{graphSize={w,height,graph};applyZoom()}
  for(const n of graph.querySelectorAll('text')){const limit=Number(n.getAttribute?.('data-max-width'));if(limit>0&&typeof n.getComputedTextLength==='function'&&n.getComputedTextLength()>limit){n.setAttribute('textLength',limit);n.setAttribute('lengthAdjust','spacingAndGlyphs')}}
 }
 function applyLocalZoom(){
  if(!localGraphSize)return;
  const {w,height,graph,map,reset}=localGraphSize;
  if(localAutoZoom){
   const available=map.clientWidth||w,vertical=(browser?.innerHeight||height)*.68;
   localZoom=Math.max(.01,Math.floor(Math.min(1,available/w)*100)/100);
  }
  graph.setAttribute('width',Math.max(1,Math.floor(w*localZoom)));
  graph.setAttribute('height',Math.max(1,Math.floor(height*localZoom)));
  reset.textContent=(localAutoZoom?'Auto · ':'')+Math.round(localZoom*100)+' %';
  reset.setAttribute('aria-pressed',String(localAutoZoom))
 }
 function drawLocalGraph(root,d){
  const all=devices(),depth=rootedDepth(),ls=links(),id=d.id;
  const parent=depth.has(id)?all.find(x=>x.id===d.parent_id):null;
  const children=all.filter(x=>depth.has(id)&&depth.get(x.id)===depth.get(id)+1&&x.parent_id===id);
  const ds=[...(parent?[parent]:[]),d,...children],ids=new Set(ds.map(x=>x.id));
  const edges=ls.filter(l=>endpoints(l).includes(id)&&endpoints(l).every(x=>ids.has(x)));
  const filter=localClients??'watched';
  const entries=filter==='none'?[]:clientEntries().filter(e=>e.ap===id);
  for(const n of filter==='none'?[]:networkEntries().filter(n=>filter==='all'||!!n.device.profile)){
   if(entries.some(e=>e.id===n.id))continue;
   const matched=arr(n.device.links).filter(l=>l.ap_id===id&&['LAN','WLAN'].includes(l.medium));
   if(matched.length===1)entries.push({...n,ap:id,observation:matched[0]});
   else if(matched.length>1)entries.push({...n,ap:id,observation:{medium:'',fields:[]},multiple:true});
  }
  entries.sort((a,b)=>clientName(a).localeCompare(clientName(b),'de')||compareId(a.id,b.id));
  const tools=element('div',undefined,'mesh2-overview-tools mesh2-local-tools'),label=element('label','Endgeräte','mesh2-local-filter'),select=element('select');
  select.setAttribute('aria-label','Endgeräte im AP-Ausschnitt');select.setAttribute('data-mesh-focus','local-client-filter');
  for(const [value,name] of [['watched','Überwachte'],['all','Alle verbundenen'],['none','Keine']]){const opt=element('option',name);opt.value=value;select.append(opt)}
  select.value=filter;select.onchange=()=>{localClients=select.value;if(mapExpanded?.startsWith('client|'))mapExpanded=null;draw(true)};
  label.append(select);
  const controls=element('div',undefined,'mesh2-zoom');
  controls.setAttribute('aria-label','Kartenzoom');
  const step=delta=>{localAutoZoom=false;localZoom=Math.max(.01,Math.min(1.8,Math.round((localZoom+delta)*100)/100));applyLocalZoom()};
  const minus=button('−',()=>step(-.05),'local-zoom-out'),reset=button('Auto',()=>{localAutoZoom=true;applyLocalZoom()},'local-zoom-reset'),plus=button('+',()=>step(.05),'local-zoom-in');
  minus.setAttribute('aria-label','Detailkarte verkleinern');reset.setAttribute('aria-label','Detailkarte automatisch einpassen');plus.setAttribute('aria-label','Detailkarte vergrößern');
  controls.append(minus,reset,plus);tools.append(label,controls);root.append(tools);
  const map=element('div',undefined,'mesh2-map mesh2-local-map');root.append(map);
  drawGraph(ds,edges,{id,root:parent?.id||id,entries,map,reset,controls});
  if(!depth.has(id))root.append(element('p','Uplink nicht eindeutig belegt.','mesh2-note'));
 }
 function appendPairRows(root,q,keyPrefix){
  for(const l of q.links){
   const ev=assess(l),row=element('div',undefined,'mesh2-link-row');
   row.append(button(instanceLabel(q,l),()=>choose('link',l.id),keyPrefix+'|'+l.id),pill(ev.observation));
   const metrics=element('div',undefined,'mesh2-link-measures');
   for(const x of ev.checks.filter(x=>x.unit==='Mbit/s'||l.medium==='WLAN')){
    const value=x.actual==null?'—':x.actual+' '+x.unit;
    metrics.append(element('span',x.title+': '+value+(x.conflict?' (widersprüchlich)':'')));
   }
   metrics.append(element('span',coverageLine(ev)));row.append(metrics);root.append(row)
  }
 }
 function levelHeading(root,level){root.append(element('h4',level===null?'Topologiezuordnung unklar':'Ebene '+level+' · '+(level===1?'Direkt am Mesh Master':'Nachgelagerte Verbindungen'),'mesh2-level'))}
 function linkOverview(ls,snapshotNote){
  const root=get('mesh2-link-list');root.replaceChildren(element('p',snapshotNote,'mesh2-note'));
  if(!ls.length)return;
  root.append(element('h3','Verbindungen im letzten Abruf'));
  let previous=-1;
  for(const q of logicalPairs(ls)){
   if(q.level!==previous){levelHeading(root,q.level);previous=q.level}
   const card=element('section',undefined,'mesh2-pair-card');
   card.append(button(pairName(q),()=>choose('pair',q.key),'overview|'+q.key),pill(aggregateObservations(q.links)),element('p',pairBandLabels(q).join(' / '),'mesh2-note'));
   for(const r of pairRates(q))card.append(element('p',dname(r.from)+' → '+dname(r.to)+': '+rateSummary(q,r),'mesh2-note'));
   root.append(card)
  }
  root.append(element('p','Σ = Summe belegter disjunkter PHY-Raten derselben Richtung, kein Nutzdatendurchsatz. Bänder und Einzelwerte per Drill-down.','mesh2-note'));
 }
 function issueList(ls){
  const root=get('mesh2-issues'),items=logicalPairs(ls).flatMap(q=>q.links.filter(l=>assess(l).observation[0]==='alert'));
  root.replaceChildren(element('h3','Soll/Ist – aktuelle Beobachtungen (kein Healthalarm)'));
  if(reconnectPaused())root.append(element('p','Reconnect läuft – Geräte-Sollfarben und Detailbefunde entsprechen dem letzten abgeschlossenen Abruf; einzelne Kennzahlen der Netzkarte sind historisch gekennzeichnet.','mesh2-note'));
  else if(!isCurrent())root.append(element('p','Keine aktuelle Bewertung. Die Karte zeigt den letzten gespeicherten Abruf.','mesh2-note'));
  if(!items.length)root.append(element('p',hasSollSnapshot()?'Keine belegte Sollwertabweichung. Unbekannte Links sind keine Entwarnung.':'Keine aktuelle Sollwertbewertung.','mesh2-note'));
  for(const l of items){
   const ev=assess(l),card=element('div',undefined,'mesh2-issue');
   card.append(pill(ev.observation),button(linkName(l)+' · '+bandLabel(l),()=>choose('link',l.id),'issue|'+l.id),element('p',ev.checks.filter(x=>x.status==='alert').map(x=>x.title+': '+x.actual+' / Soll '+x.expected+' '+x.unit).join(' · '),'mesh2-note'));root.append(card)
  }
  root.append(element('p','Verbindungsaktivität unbekannt. Niedrige PHY-Raten können auch im Leerlauf auftreten. Sollabweichungen sind keine Health- oder Störungsdiagnose.','mesh2-note'));
 }
 function showChecks(root,l,onlyKey=''){
  const ev=assess(l);root.append(element('h4','Soll/Ist – Beobachtung'),element('p',ev.why+' '+coverageLine(ev)+'. Aktivität unbekannt; Health nicht abschließend bewertbar.','mesh2-note'));
  for(const x of ev.checks.filter(x=>!onlyKey||x.key===onlyKey)){
   const row=element('div',undefined,'mesh2-row'),actual=x.actual==null?'Nicht verfügbar':x.actual+' '+x.unit,expected=x.expected==null?'Nicht festgelegt':(x.unit==='Mbit/s'?'mind. ':'')+x.expected+' '+x.unit;
   row.append(pill(ev.eligible?tags[x.status]:tags.unknown),element('strong',x.title),element('p','Ist: '+actual+' · Soll: '+expected+' · '+checkExplanation(ev,x),'mesh2-note'));
   if(x.key)row.append(button('Messreihe öffnen',()=>{group=x.unit==='MHz'?'peer_channel_width':'link_rate';chooseMetric(x.key)},'check|'+x.key));root.append(row)
  }
 }
 function previousEvidence(root,l){
  const ev=linkHealth(l),ms=arr(ev?.metrics).filter(m=>['persistent','unscaled','trend','single_deviation'].includes(m.state));
  if(!ms.length)return;
  const detail=element('details'),body=element('div',undefined,'body');detail.append(element('summary','Frühere M06-Beobachtung – nur technische Evidenz'));
  for(const m of ms){
   const fmt=v=>finite(v)?valueText(m,v)+' '+unitText(m):'Nicht verfügbar';
   body.append(element('p',dname(m.from_device_id)+' → '+dname(m.to_device_id)+' · '+metricName(m)+' · '+reasonText(m.reason),'mesh2-note'),element('p','Jüngste Werte: '+arr(m.recent).map(fmt).join(' / ')+' · Referenzmedian '+fmt(m.median)+' · '+m.baseline_samples+' Referenzwerte · '+(m.mad===0?'Null-MAD; keine skalierte Grenze':'Grenze '+fmt(m.lower_bound)),'mesh2-note'));
  }
  body.append(element('p','Diese frühere rollierende Auswertung steuert die Ampel nicht.','mesh2-note'));detail.append(body);root.append(detail);
 }
 function matchingCollector(){return c&&p?.master_id&&c.master_id===p.master_id&&c.run_id===p.snapshot_run_id&&c.acquired_at===p.acquired_at?c:null}
 function frame(){const fs=arr(p?.frames).filter(f=>f.run_id===p.snapshot_run_id&&f.available&&f.master_id===p.master_id);return fs.length===1?fs[0]:null}
 function groupFor(m){return m.metric.startsWith('supported_streams_at_')?'streams':m.metric.startsWith('max_data_rate_')?'max_phy':m.metric}
 function metricRows(type,id){
  const l=type==='link'?links().find(x=>x.id===id):null;
  const rows=[];
  for(const m of arr(p?.series)){
   if(!p.master_id||m.master_id!==p.master_id||!groups[groupFor(m)])continue;
   if(type==='link'?(m.scope!=='directed_link'||m.scope_id!==id||!endpoints(l).includes(m.from_device_id)||!endpoints(l).includes(m.to_device_id)):(m.scope==='directed_link'||!arr(m.device_ids).includes(id)))continue;
   const v=frame()?.values?.[m.id];
   rows.push({...m,kind:'legacy',key:'legacy|'+m.id,group:groupFor(m),display:finite(v)?valueText(m,v)+' '+unitText(m):'Nicht verfügbar',valid:finite(v)});
  }
  for(const m of arr(matchingCollector()?.rows)){
   if(!groups[groupFor(m)])continue;
   if(type==='link'?(!['peer','link'].includes(m.scope)||m.scope_id!==id||!endpoints(l).includes(m.device_id)||!endpoints(l).includes(m.peer_id)):(m.scope!=='interface'||m.device_id!==id))continue;
   const valid=['reported','verified_read'].includes(m.state)&&typeof m.value==='string'&&m.value!=='';
   const display=valid?(m.unit==='kbit/s'?valueText(m,Number(m.value))+' '+unitText(m):m.unit==='width_text'?m.value:m.value+' '+m.unit):states[m.state]||'Nicht verfügbar';
   rows.push({...m,master_id:p.master_id,kind:'collector',key:'collector|'+m.id,group:groupFor(m),display,valid});
  }
  return rows.sort((a,b)=>a.group.localeCompare(b.group)||a.key.localeCompare(b.key))
 }
 function metricScope(m){
  if(m.kind==='legacy'){
   if(m.scope==='directed_link')return dname(m.from_device_id)+' → '+dname(m.to_device_id);
   const contexts=arr(m.interface_ids).map(id=>arr(p.interfaces).find(i=>i.id===id)).filter(Boolean);
   return [...new Set(contexts.map(i=>(i.band||'Band unbekannt')+' · '+i.id.slice(-8)))].join(' / ')||'Schnittstellenkontext unbekannt';
  }
  const pair=dname(m.device_id)+(m.peer_id?' / '+dname(m.peer_id):'');
  const direction={query_side:'Abfrageseite → Gegenstelle',node1_to_node2:'Node 1 → Node 2',node2_to_node1:'Node 2 → Node 1',tx:'TX (unterstützt)',rx:'RX (unterstützt)'}[m.direction]||'';
  return pair+' · '+(m.band||'Band unbekannt')+(direction?' · '+direction:'')+' · '+m.scope_id.slice(-8);
 }
 function metricTitle(m){
  if(m.group==='streams')return 'Unterstützte Streams bei '+m.metric.slice('supported_streams_at_'.length).replaceAll('_',' ');
  if(m.group==='max_phy')return m.metric==='max_data_rate_tx'?'Max. PHY TX':'Max. PHY RX';
  return groups[m.group]||metricName(m);
 }
 function metricButton(m){const b=button(metricTitle(m)+' · '+m.display,()=>chooseMetric(m.key),'metric|'+m.key);return b}
 function groupList(root,rows){
  const grouped=new Map();
  for(const m of rows){if(!grouped.has(m.group))grouped.set(m.group,[]);grouped.get(m.group).push(m)}
  const grid=element('div',undefined,'mesh2-metric-grid');
  for(const [key,ms] of grouped){
   const b=button(groups[key],()=>chooseGroup(key),'group|'+key);b.className='mesh2-metric';
   b.replaceChildren(element('strong',groups[key]),element('span',ms.length===1?ms[0].display:ms.filter(m=>m.valid).length+'/'+ms.length+' Werte verfügbar'),element('small',ms.length===1?metricScope(ms[0]):'Richtungen und Funkkontexte öffnen →'));
   grid.append(b);if(key==='rcpi'&&ms.length===1){const signal=element('div',undefined,'fmhc-signal-inline');signal.append(fmhcSignal(metricSignal(ms[0])));grid.append(signal)}
  }
  if(grouped.size)root.append(grid);else root.append(element('p','Keine eindeutig zugeordneten Messreihen in diesem Abruf.','mesh2-note'))
 }
 function facts(root,items){const list=element('div',undefined,'mesh2-facts');for(const [k,v] of items){const box=element('div',undefined,'mesh2-fact');box.append(element('small',k),element('strong',v));list.append(box)}root.append(list)}
 function technical(root,items){const d=element('details'),b=element('div',undefined,'body');d.append(element('summary','Technische Evidenz'));for(const [k,v] of items)b.append(element('p',k+': '+String(v??'Nicht verfügbar'),'mesh2-note'));d.append(b);root.append(d)}
 function graphChart(m,records,from,to,caption,category=false){
  if(!finite(from)||!finite(to)||to<=from||!records.length)return element('p','Keine darstellbaren Werte im ausgewählten Zeitraum.','mesh2-note');
  const values=records.flatMap(r=>[r.min,r.max,r.median]).filter(finite);
  const cats=category?[...new Set(records.flatMap(r=>Object.keys(r.categories||{})))].sort((a,b)=>parseFloat(a)-parseFloat(b)||a.localeCompare(b)):[];
  if(category?!cats.length:!values.length)return element('p','Keine gültigen Werte. Fehlend ist nicht null.','mesh2-note');
  let low=category?0:Math.min(...values),high=category?Math.max(1,cats.length-1):Math.max(...values);
  if(low===high){const pad=Math.max(1,Math.abs(low)*.05);low-=pad;high+=pad}
  const x=t=>68+(t-from)/(to-from)*615,y=v=>174-(v-low)/(high-low)*142;
  const chart=svg('svg',{viewBox:'0 0 720 218',class:'mesh2-chart',role:'img','aria-label':caption});
  const axis=category?cats.map((v,i)=>[i,v]):Array.from({length:5},(_,i)=>{const v=low+(high-low)*i/4;return [v,valueText(m,v)]});
  for(const [v,t] of axis){chart.append(svg('line',{x1:68,x2:683,y1:y(v),y2:y(v),class:'dash-gridline'}),svgText(60,y(v)+4,t,'dash-axis',{'text-anchor':'end'}))}
  for(const r of records){
   if(!finite(r.time)||r.time<from||r.time>to)continue;
   const xx=x(r.time);
   if(category){
    for(const [v,count] of Object.entries(r.categories||{})){const i=cats.indexOf(v);if(i<0||!finite(count)||count<=0)continue;const dot=svg('circle',{cx:xx,cy:y(i),r:Math.min(7,3+Math.log2(count)),class:'dash-point'}),tip=svg('title',{});tip.textContent=dateText(new Date(r.time).toISOString())+' · '+v+' · '+count+' Werte';dot.append(tip);chart.append(dot)}
   }else if(finite(r.min)&&finite(r.max)){
    chart.append(svg('line',{x1:xx,x2:xx,y1:y(r.min),y2:y(r.max),class:'mesh2-range-band'}));
    if(finite(r.median)){const dot=svg('circle',{cx:xx,cy:y(r.median),r:3.4,class:'dash-point'}),tip=svg('title',{});tip.textContent=dateText(new Date(r.time).toISOString())+' · '+valueText(m,r.median)+' '+unitText(m);dot.append(tip);chart.append(dot)}
   }
  }
  chart.append(svgText(68,200,dateText(new Date(from).toISOString()),'dash-axis'),svgText(683,200,dateText(new Date(to).toISOString()),'dash-axis',{'text-anchor':'end'}));
  const wrap=element('div',undefined,'mesh2-chart-wrap');wrap.append(chart,element('p',caption,'mesh2-note'));return wrap
 }
 function shortHistory(root,m){
  if(m.kind!=='legacy')return;
  const fs=arr(p.frames).filter(f=>f.master_id===p.master_id&&finite(Date.parse(f.at)));
  const points=fs.flatMap(f=>{const v=f.available?f.values?.[m.id]:null;return finite(v)?[{time:Date.parse(f.at),min:v,max:v,median:v}]:[]});
  if(!points.length){root.append(element('p','Keine gültigen Werte im jüngsten V1-Fenster.','mesh2-note'));return}
  const from=Math.min(...fs.map(f=>Date.parse(f.at))),to=Math.max(...fs.map(f=>Date.parse(f.at)));
  root.append(graphChart(m,points,from===to?from-1000:from,to===from?to+1000:to,points.length+'/'+fs.length+' gültige Werte · jüngstes V1-Fenster · Einzelpunkte, keine Interpolation über Lücken.'));
 }
 function displayRange(root,m){
  if(rangeMessage)root.append(element('p',rangeMessage,'mesh2-note'));
  if(!range)return;
  if(!range.selected){root.append(element('p','Keine belegte Reihe im Zeitraum.','mesh2-note'));return}
  const bs=arr(range.buckets),category=bs.some(b=>Object.keys(b.categories||{}).length>0);
  const rec=bs.map(b=>({time:Date.parse(b.start),min:b.min,max:b.max,median:b.median,categories:b.categories}));
  root.append(element('p','Auswertung: '+dateText(range.from)+' – '+dateText(range.to)+' · '+range.scanned+' geprüfte Läufe · '+range.unscoped_gaps+' ungeklärte Snapshot-Lücken'+(range.truncated?' · Budget erreicht, nicht vollständig':''),'mesh2-note'));
  root.append(graphChart(m,rec,Date.parse(range.from),Date.parse(range.to),category?'Diskrete beobachtete Werte je Zeitfenster; Punktgröße = Häufigkeit, keine Zwischenwerte.':'Min/Max und Median je UTC-Zeitfenster ('+range.bucket_seconds/60+' min), keine interpolierten Lücken.',category));
  const evidence=element('details'),body=element('div',undefined,'body');
  evidence.append(element('summary','Exakte Werte und Aggregationsnachweis'));
  body.append(table(['UTC-Fenster','Segment','Gültig','Fehlend','Min','Median','Max','Kategorien'],bs.map(b=>[b.start,b.segment,b.valid,b.missing,b.min??'—',b.median??'—',b.max??'—',Object.entries(b.categories||{}).map(([v,n])=>v+': '+n).join(' · ')||'—'])));
  body.append(table(['Zeit (UTC)','Segment','Status','Wert'],arr(range.points).map(r=>[r.at,r.segment,r.state,r.category||(r.value??'—')])));
  evidence.append(body);root.append(evidence);
 }
 async function loadMetricRange(m){
  if(!canRange(m.kind))return;
  const q={kind:m.kind,window,master_id:p.master_id,series_id:m.id},ticket=++generation;
  range=null;rangeMessage='Gespeicherte Reihe wird ausgewertet …';draw(true);
  try{
   const v=await readRange(q);
   if(ticket!==generation||!p||p.master_id!==q.master_id||metric!==m.key)return;
   if(v.selected&&(v.selected.id!==m.id||v.selected.master_id!==q.master_id||v.selected.metric!==m.metric||v.selected.scope_id!==m.scope_id||v.selected.unit!==m.unit))throw Error('Messreihen-Evidenz stimmt nicht überein.');
   range=v;rangeMessage='';
  }catch(e){if(ticket===generation)rangeMessage='Verlauf nicht verfügbar: '+e.message}
  finally{if(ticket===generation)draw(true)}
 }
 function detailHeader(root,title,kind,tag,client=null){
  const head=element('div',undefined,'mesh2-detail-header'),copy=element('div',undefined,'mesh2-detail-title');
  const back=button('← Mesh-Übersicht',backMesh,'back-mesh');back.setAttribute('aria-label','Zur Mesh-Übersicht');
  copy.append(element('small',kind),element('h3',title));
  if(client){head.className+=' mesh2-client-detail-head';copy.append(element('small','IPv4: '+client.meta,'mesh2-client-ip'));const right=element('div',undefined,'mesh2-client-detail-right');right.append(pill(tag),client.actions);head.append(back,copy,right)}
  else head.append(back,copy,pill(tag));root.append(head);
  if(p?.snapshot_run_id&&!mapIsCurrent())root.append(element('p','Historischer / pausierter Abruf · '+dateText(p.acquired_at),'mesh2-note'));
 }
 function networkDetail(root,e){
  const d=e.device,v=d.reconnect||{},n=context?.network;
  const actions=clientActionGroup(networkAction(d.profile?'minus':'plus',d.profile?'Aus Monitoring entfernen':'Ins Monitoring aufnehmen',d.id+'-watch',d.profile?!ui.canRemoveWatch?.(d.profile):!d.can_enroll,enrollmentReason(d),()=>d.profile?ui.removeWatch?.(d.profile):ui.addNetworkWatch?.(n,d.id)),networkAction('reconnect','Reconnect',d.id+'-reconnect',!networkEligible(e,true),reconnectReasons[v.reason]||'Aktueller qualifizierter WLAN-Abruf erforderlich.',()=>{if(networkEligible(e,true))openReconnectModal(e,mode=>networkEligible(e,mode))}));
  detailHeader(root,clientName(e),'Endgerät'+(d.profile?' · Überwacht':''),tags.unknown,{meta:networkIPLabel(d)||'Unbekannt',actions});
  if(!d.profile&&!d.can_enroll)root.append(element('p',enrollmentReason(d),'mesh2-note'));
  if(!arr(d.links).length)root.append(element('p','Aktuell nicht beobachtet – kein Offline-Nachweis.','mesh2-note'));
  for(const l of arr(d.links)){
   const entry={...e,observation:l,ap:l.ap_id};
   if(l.ap_id&&devices().filter(x=>x.id===l.ap_id).length===1)connectionGraphic(root,endpointCard(l.ap_id),{name:clientName(e),model:'Endgerät',key:'detail-client|'+e.id,editor:clientEditor(e)},[{band:clientBand(entry)||l.medium,forward:clientRate(entry,'ap_to_client')==='—'?'—':clientRate(entry,'ap_to_client')+' Mbit/s',reverse:clientRate(entry,'client_to_ap')==='—'?'—':clientRate(entry,'client_to_ap')+' Mbit/s',tag:tags.unknown,compact:true,signals:clientSignals(entry),action:()=>chooseClientLink(entry),key:'detail-network-link|'+clientLinkKey(entry)}]);
   else root.append(element('p','AP-Zuordnung nicht belegt.','mesh2-note'));
  }
  const watch=clientEntries().find(x=>x.id===e.id&&x.profile.master_id===e.profile.master_id&&x.profile.target_id===e.profile.target_id);
  if(watch){appendWatchedReconnectResult(root,watch);appendClientHistory(root,watch);}
  else if(v.stage)root.append(reconnectResultCard(e,v));
 }
 function drilldown(){
  const root=get('mesh2-detail'),focus=document.activeElement,inside=root.contains?.(focus);
  const localKey=n=>n.getAttribute?.('data-mesh-focus')||n.getAttribute?.('data-network-focus')||n.getAttribute?.('aria-label')||n.textContent;
  const disclosures=Array.from(root.querySelectorAll('details')).map(n=>({label:n.querySelector?.('summary')?.textContent,open:n.open}));
  const focusKey=inside?localKey(focus):null;
  const scrollX=browser?.scrollX,scrollY=browser?.scrollY,oldMap=root.querySelector?.('.mesh2-local-map'),mapLeft=oldMap?.scrollLeft||0,mapTop=oldMap?.scrollTop||0;
  root.replaceChildren();localGraphSize=null;
  try{renderDetail(root)}finally{
   const newMap=root.querySelector?.('.mesh2-local-map');if(newMap){newMap.scrollLeft=mapLeft;newMap.scrollTop=mapTop}
   const fresh=Array.from(root.querySelectorAll('details'));
   for(let i=0;i<fresh.length;i++)if(disclosures[i]?.label===fresh[i].querySelector?.('summary')?.textContent&&disclosures[i]?.open)fresh[i].open=true;
   if(inside&&focusKey&&!reconnectModal){const candidate=Array.from(root.querySelectorAll('button,select,input,summary,a,span,g')).find(n=>localKey(n)===focusKey);if(candidate&&!candidate.disabled)candidate.focus?.({preventScroll:true});else root.focus?.({preventScroll:true})}
   if(selection&&Number.isFinite(scrollY)&&browser.scrollY!==scrollY)browser.scrollTo(scrollX,scrollY);
  }
 }
 function renderDetail(root){
  if(!selection)return;
  const unavailable=()=>{detailHeader(root,'Aktuell nicht beobachtet','Geräte- oder Verbindungsdetail',tags.unknown);root.append(element('p','Für die gewählte Identität liegen im aktuellen Abruf keine eindeutigen Daten vor. Das ist kein Offline-Nachweis.','mesh2-note'))};
  if(selection.type==='invalid'){detailHeader(root,'Ansicht nicht verfügbar','Ungültiger Link',tags.unknown);return}
  if(p?.state!=='ready'||!p.snapshot_run_id||selection.master&&selection.master!==p.master_id){unavailable();return}
  if(selection.type==='client'){
   const e=clientEntries().find(x=>x.id===selection.id),n=networkEntries().find(x=>x.id===selection.id);
   if(e?.observation)clientDetail(root,e);else if(n)networkDetail(root,n);else if(e){clientDetail(root,e);root.append(element('p','Aktuell nicht beobachtet – kein Offline-Nachweis.','mesh2-note'))}else unavailable();
   return;
  }
  if(selection.type==='client-link'){
   const watchedMatches=clientEntries().filter(x=>x.observation&&clientLinkKey(x)===selection.id),networkMatches=networkEntries().flatMap(n=>arr(n.device.links).map(l=>({...n,observation:l,ap:l.ap_id}))).filter(x=>x.observation&&clientLinkKey(x)===selection.id);
   const e=watchedMatches.length===1?watchedMatches[0]:!watchedMatches.length&&networkMatches.length===1?networkMatches[0]:null;
   if(!e||!e.ap||devices().filter(d=>d.id===e.ap).length!==1){unavailable();return}
   detailHeader(root,dname(e.ap)+' ↔ '+clientName(e),'Verbindung · '+clientBand(e),clientTag(e));
   connectionGraphic(root,endpointCard(e.ap),{name:clientName(e),model:'Endgerät',action:()=>choose('client',e.id),key:'detail-client|'+e.id,editor:clientEditor(e)},[{band:clientBand(e),forward:clientRate(e,'ap_to_client')==='—'?'—':clientRate(e,'ap_to_client')+' Mbit/s',reverse:clientRate(e,'client_to_ap')==='—'?'—':clientRate(e,'client_to_ap')+' Mbit/s',tag:clientTag(e),signals:clientSignals(e),key:'client-link|'+e.id}]);return
  }
  if(selection.type==='pair'){
   const q=logicalPairs().find(x=>x.key===selection.id);
   if(!q){unavailable();return}
   detailHeader(root,pairName(q),'Verbindung · '+pairBandLabels(q).join(' / '),aggregateObservations(q.links));root.append(element('p',q.level===null?'Topologiezuordnung unklar; keine abgeleitete Richtung.':'Ebene '+q.level+' · Master-näheres Gerät zuerst.','mesh2-note'));
   pairGraphic(root,q);compactChecks(root,q.links);
   fold(root,'pair-tech|'+q.key,'Technische Details',body=>{observationFacts(body,q.links);for(const r of pairRates(q))facts(body,[[dname(r.from)+' → '+dname(r.to),rateSummary(q,r)]]);appendPairRows(body,q,'band')});return
  }
  const matches=(selection.type==='device'?devices():links()).filter(x=>x.id===selection.id),obj=matches.length===1?matches[0]:null;
  if(!obj){unavailable();return}
  const type=selection.type,id=selection.id,name=type==='device'?dname(id):linkName(obj),tag=type==='device'?deviceTag(obj):linkTag(obj),ev=type==='device'?deviceHealth(obj):linkHealth(obj);
  const nav=element('nav',undefined,'mesh2-crumb');nav.setAttribute('aria-label','Drill-down');
  detailHeader(root,type==='device'?name:name+' · '+bandLabel(obj),type==='device'?(obj.role==='master'?'Mesh Master':'AP / Router')+' · '+(obj.model||'Modell unbekannt'):'Verbindung',type==='device'?mapDisplayTag(localInfrastructureTag(id)):tag);
  if(type==='link'){const q=logicalPairs().find(x=>x.key===pairKey(obj));if(q)nav.append(button(pairName(q),()=>choose('pair',q.key),'back-pair'))}
  if(group)nav.append(button(type==='link'?bandLabel(obj):name,()=>{resetMetric();draw(true)},'back-object'));
  if(metric)nav.append(button(groups[group]||'Messreihen',()=>chooseGroup(group),'back-group'));
  if(nav.children.length)root.append(nav);if(group)root.append(element('h4',groups[group]||name));
  const rows=metricRows(type,id);
  if(metric){
   const m=rows.find(x=>x.key===metric);
   if(!m){root.append(element('p','Die gewählte Reihe ist im letzten Abruf nicht verfügbar. Keine Gegenrichtung oder Nullwert wird ergänzt.','mesh2-note'));return}
   root.append(element('h4',metricTitle(m)),element('p',metricScope(m),'mesh2-note'));
   facts(root,[[isCurrent()?'Letzter abgeschlossener Zyklus':'Letzter gespeicherter Abruf',m.display],['Abrufzeit',dateText(m.observed_at||p.acquired_at)]]);if(m.group==='rcpi')root.append(fmhcSignal(metricSignal(m)));
   const hm=type==='link'?arr(ev?.metrics).find(x=>x.series_id===m.id):null;
   if(type==='link'&&['link_rate','peer_channel_width'].includes(m.group))showChecks(root,obj,m.key);
   else root.append(element('p','Für diese Kennzahl ist kein manueller Sollwert vorgesehen.','mesh2-note'));
   if(m.group==='link_rate'||m.group==='max_phy')root.append(element('p','PHY-Rate ist nicht tatsächlicher Nutzdatendurchsatz.','mesh2-note'));
   if(m.group==='streams')root.append(element('p','Unterstützte Datenströme sind keine aktuell aktiven Datenströme.','mesh2-note'));
   if(m.group==='peer_channel_width'||m.group==='radio_channel_width')root.append(element('p','Peer- und Radio-Breite bleiben getrennt. Die Sollbreite gilt nur für die eindeutig belegte Peer-Breite.','mesh2-note'));
   shortHistory(root,m);
   historyControls(root,'page',{kind:m.kind,master_id:p.master_id,series_id:m.id},'Historischer Rohdatenverlauf');
   const controls=element('div',undefined,'mesh2-range-controls'),select=element('select');select.setAttribute('aria-label','Verlaufszeitraum');
   for(const [key,name] of [['30m','30 Minuten'],['6h','6 Stunden'],['24h','24 Stunden'],['7d','7 Tage'],['30d','30 Tage']]){const opt=element('option',name);opt.value=key;select.append(opt)}
   select.value=window;select.onchange=()=>{window=select.value;range=null;rangeMessage='';generation++;draw(true)};
   const load=button('Zeitraum auswerten',()=>loadMetricRange(m),'range-load');load.disabled=!canRange(m.kind);
   controls.append(select,load);root.append(controls);
   if(load.disabled)root.append(element('p','Erweiterte Historienabfrage nur bei gestopptem Monitoring und verfügbarem Speicher. Jüngstes V1-Fenster bleibt sichtbar.','mesh2-note'));
   displayRange(root,m);
   technical(root,[['Reihen-ID',m.id],['Master',p.master_id],['Scope',m.scope+' · '+m.scope_id],['Quelle',m.source||'Normalisierter Master-Snapshot'],['Status',m.kind==='collector'?states[m.state]||m.state:m.valid?'Verifizierter Gruppenwert':'Nicht verfügbar'],['Richtung',m.direction||metricScope(m)],['Referenzumfang (M06)',hm?.baseline_samples],['Median (M06)',hm?.median],['MAD (M06)',hm?.mad]]);
   return;
  }
  if(group){
   for(const m of rows.filter(x=>x.group===group)){const card=element('div',undefined,'mesh2-row');card.append(metricButton(m),element('p',metricScope(m),'mesh2-note'));if(m.group==='rcpi')card.append(fmhcSignal(metricSignal(m)));root.append(card)}
   if(!rows.some(x=>x.group===group))root.append(element('p','Keine passende Reihe in diesem Abruf.','mesh2-note'));
   return;
  }
  const related=logicalPairs().filter(q=>q.peers.includes(id));
  if(type==='device'){
   root.append(element('p',(obj.model||'Unbekannt')+' · '+(obj.role==='master'?'Mesh Master':'Mesh-Gerät'),'mesh2-note'));
   drawLocalGraph(root,obj);
  }else{
   const q=logicalPairs().find(x=>x.key===pairKey(obj));
   if(q)pairGraphic(root,q,[obj]);
   compactChecks(root,[obj]);
  }
  fold(root,'metrics|'+type+'|'+id,'Messwertverläufe und Kennzahlen',body=>{
   groupList(body,rows);
   if(!matchingCollector())body.append(element('p','Erweiterte Telemetrie des passenden Abrufs nicht im Arbeitsspeicher verfügbar.','mesh2-note'));
  });
  fold(root,'tech|'+type+'|'+id,'Technische Details',body=>{
  if(type==='device'){
   const parent=devices().find(d=>d.id===obj.parent_id);
   facts(body,[['Modell',obj.model||'Unbekannt'],['Uplink',obj.role==='master'?'Mesh Master':obj.parent_evidence==='inferred_unique_shortest_path'&&parent?dname(parent.id)+' · '+(obj.uplink||'Medium unklar'):'Parent nicht eindeutig'],['Gerätezugriff',obj.reachability==='verified_read'?'Direkter Lesezugriff belegt':obj.reachability==='not_tested'?'Nicht direkt geprüft':'Nicht belegt'],['Letzter Abruf',dateText(p.acquired_at)]]);
   body.append(element('p','Zusammenfassung der direkt beobachteten Verbindungen, auch beim Mesh Master. Kein eigenständiger Hardware-Health- oder Erreichbarkeitsnachweis.','mesh2-note'));
   if(ev?.upstream_hints?.length)body.append(element('p','Vorgelagerte Beobachtungen vorhanden; keine automatische Übertragung eines Defekts.','mesh2-note'));
   const related=logicalPairs().filter(q=>q.peers.includes(id));observationFacts(body,related.flatMap(q=>q.links));
   body.append(element('h4','Verbindungen'));
   for(const q of related){const row=element('div',undefined,'mesh2-row');row.append(button(pairName(q)+' · '+pairBandLabels(q).join(' / '),()=>choose('pair',q.key),'technical-related|'+q.key),pill(aggregateObservations(q.links)));body.append(row)}
  }else{
   facts(body,[['Verbindung',bandLabel(obj)],['Band / Kanal',linkContext(p,obj)],['Letzter Abruf',dateText(p.acquired_at)],['Bewertung',tag[1]]]);
   observationFacts(body,[obj]);showChecks(body,obj);previousEvidence(body,obj);
   body.append(element('p','Eine Sollwertabweichung allein beweist weder Nutzerbeeinträchtigung noch Gerätefehler.','mesh2-note'));
  }

  if(!matchingCollector())body.append(element('p','Erweiterte Telemetrie des passenden Abrufs nicht im aktuellen Arbeitsspeicher verfügbar. Gespeicherte Reihen sind in der Experten-Historie abrufbar.','mesh2-note'));
  technical(body,type==='device'?[['Geräte-ID',id],['Firmware',obj.firmware],['Parent-Evidenz',obj.parent_evidence],['Abrufstatus',obj.reachability]]:[['Link-ID',id],['Endpunkte',endpoints(obj).join(' ↔ ')],['Familienabdeckung',ev?.coverage],['Frühere M06-Evidenz (nicht Ampelgrund)',ev?.reason]]);
  });
  if(type==='device')fold(root,'infra-history|'+id,'Historie',body=>historyControls(body,'page',{kind:'topology',master_id:p.master_id,device_id:id},'Historischer Infrastrukturverlauf'));
 }
 function networkEntries(){
  const n=context?.network;
  if(n?.state!=='ready'||n.master_id!==p?.master_id||n.run_id!==p?.snapshot_run_id)return [];
  return arr(n.rows).map(d=>{
   const o=arr(d.links).length===1?d.links[0]:null;
   const name=d.name||d.profile?.name||'Endgerät';
   const profile={...(d.profile||{master_id:n.master_id,client_id:d.id,bands:[]}),name:(!d.name||arr(n.rows).filter(x=>x.name===d.name).length>1)?name+' · '+d.id.slice(-6):name};
   return {id:d.id,profile,observation:o,ap:o?.ap_id,row:{run_id:n.run_id,reconnect:d.reconnect},device:d,network:true}
  })
 }
 function networkEligible(e,diagnoseOnly=false){
  const n=context?.network;
  return (!context?.monitor?.active||context.monitor.phase==='waiting')&&!reconnectPending&&!(reconnectMessage?.id===e.id&&reconnectMessage.run===e.row.run_id)&&n?.run_id===e.row.run_id&&networkEntries().some(x=>x.id===e.id&&reconnectEligibleFor(x.row.reconnect,diagnoseOnly))&&typeof ui.requestReconnect==='function';
 }
 const networkExpanded=new Set(),networkResults=new Set(),networkCollapsed=new Set();let networkKey='';
 function networkIcon(kind){
  const paths={router:'M3 16h18v4H3z M7 16V9 M17 16V9 M7 18h.01 M11 18h.01 M12 4a8 8 0 0 1 5 2 M12 4a8 8 0 0 0-5 2',device:'M4 5h16v12H4z M9 21h6 M12 17v4',plus:'M12 8v8 M8 12h8',minus:'M8 12h8',reconnect:'M20 7v5h-5 M4 17v-5h5 M4 12a8 8 0 0 1 14-5l2 5 M20 12a8 8 0 0 1-14 5l-2-5',details:'m9 6 6 6-6 6',expanded:'m6 9 6 6 6-6',result:'M5 4h14v16H5z M8 8h8 M8 12h8 M8 16h4',watch:'m5 12 4 4L19 6',edit:'M4 20l5-1L20 8l-4-4L5 15z M13 7l4 4'};
  const n=svg('svg',{viewBox:'0 0 24 24',width:20,height:20,fill:'none',stroke:'currentColor','stroke-width':1.7,'stroke-linecap':'round','stroke-linejoin':'round','aria-hidden':'true'});
  if(kind==='plus'||kind==='minus')n.append(svg('circle',{cx:12,cy:12,r:9}));
  n.append(svg('path',{d:paths[kind]}));return n
 }
 function networkAction(kind,label,focus,disabled,reason,click,expanded=null){
  const wrap=element('span',undefined,'mesh2-network-action-tip'),b=element('button',undefined,'secondary mesh2-network-icon-button');
  b.type='button';b.disabled=!!disabled;b.append(networkIcon(kind));b.setAttribute('aria-label',label);b.setAttribute('data-network-focus',focus);
  if(expanded!==null)b.setAttribute('aria-expanded',String(expanded));
  if(disabled){wrap.tabIndex=0;wrap.setAttribute('data-network-focus',focus+'-reason');wrap.setAttribute('aria-label',reason||label)}
  const tip=element('span',disabled&&reason?reason:label,'mesh2-network-tooltip');tip.setAttribute('role','tooltip');wrap.append(b,tip);
  b.onclick=()=>{if(!b.disabled)click()};return wrap
 }
 function drawNetwork(){
  const root=get('mesh2-network-rows');if(!root)return;
  const n=context?.network,search=(get('mesh2-network-search')?.value||'').trim().toLocaleLowerCase('de'),medium=get('mesh2-network-medium')?.value||'',watch=get('mesh2-network-watch')?.value||'',reverse=get('mesh2-network-sort')?.value==='desc';
  const reset=get('mesh2-network-reset');if(reset){reset.disabled=!search&&!medium&&!watch&&!reverse;reset.hidden=false}get('mesh2-network-filter-count').textContent=medium||watch?String(Number(!!medium)+Number(!!watch)):'';get('mesh2-network-sort-label').textContent=reverse?'Name Z–A':'Name A–Z';const chips=get('mesh2-network-chips');chips.replaceChildren();for(const [id,value,label] of [['medium',medium,medium],['watch',watch,watch==='yes'?'Überwacht':'Nicht überwacht']])if(value){const chip=element('button',label+' ×','secondary');chip.onclick=()=>{get('mesh2-network-'+id).value='';drawNetwork()};chips.append(chip)}
  const matches=(...names)=>!search||names.some(name=>String(name||'').toLocaleLowerCase('de').includes(search));
  const order=(a,b)=>(reverse?-1:1)*a.localeCompare(b,'de',{numeric:true,sensitivity:'base'});
  const toggle=(set,id)=>{if(set.has(id))set.delete(id);else{if(set.size>=512)set.clear();set.add(id)}drawNetwork()};
  const line=(name,rates)=>{const box=element('div',undefined,'mesh2-network-link');box.append(element('span',name,'mesh2-network-link-name'));if(rates)box.append(element('span',rates,'mesh2-network-rate'));return box};
  const row=(name,meta,connections,actions,kind,monitored=false,id)=>{
   const r=element('div',undefined,'mesh2-network-row'),identity=element('div',undefined,'mesh2-network-identity'),copy=element('div',undefined,'mesh2-network-name'),detail=element('div',undefined,'mesh2-network-connections'),act=element('div',undefined,'mesh2-network-actions');
   const icon=element('span',undefined,'mesh2-network-device-icon');icon.append(networkIcon(kind));
   const title=element('a',name,'mesh2-network-name-link');title.href=id===p?.master_id?'#/dashboard':routeFor({type:kind==='router'?'device':'client',id,master:p?.master_id})||'#/dashboard';title.setAttribute('data-network-focus',id+'-open');title.onclick=ev=>{ev?.preventDefault?.();choose(kind==='router'?'device':'client',id)};copy.append(title);if(meta)copy.append(element('small',meta));
   if(monitored){const mark=element('span',undefined,'mesh2-network-monitored');mark.append(networkIcon('watch'),element('span','Überwacht'));copy.append(mark)}
   identity.append(icon,copy);detail.append(...connections);act.append(...actions);r.append(identity,detail,act);return r
  };
  const key=JSON.stringify([p?.snapshot_run_id,aliasKey,matchingCollector()?.run_id,matchingCollector()?.rows,n,search,medium,watch,reverse,mapIsCurrent(),[...networkCollapsed],[...networkExpanded],[...networkResults],ui.ruleActionsKey?.(),reconnectPending,reconnectMessage]);if(key===networkKey)return;networkKey=key;
  const active=document.activeElement?.getAttribute?.('data-network-focus');
  root.replaceChildren();
  const header=element('div',undefined,'mesh2-network-row mesh2-network-header');header.append(element('strong','Gerät'),element('strong','Verbindung / PHY'),element('strong','Aktionen'));root.append(header);
  const infra=devices().slice().sort((a,b)=>(a.role==='master'?-1:b.role==='master'?1:order(dname(a.id),dname(b.id))));
  const all=networkEntries();
  let infraCount=0;
  root.append(element('h3','APs / Router','mesh2-network-group'));
  for(const d of infra){
   if(!matches(dname(d.id),d.model,d.ipv4))continue;
   const uplinks=links().filter(l=>endpoints(l).includes(d.id)&&endpoints(l).includes(d.parent_id));
   if(medium&&!uplinks.some(l=>l.medium===medium)&&d.role!=='master'&&!(medium==='unknown'&&!uplinks.length))continue;
   infraCount++;const extra=[],details=uplinks.map(l=>{
    const a=d.parent_id,b=d.id,band=bandOf(l)||l.medium,ws=metricRows('link',l.id).filter(m=>m.kind==='collector'&&m.group==='peer_channel_width'&&m.state==='verified_read'&&m.band===band&&m.unit==='MHz'&&m.direction==='query_side'&&m.source==='tr064/GetSpecificAssociatedDeviceInfo'&&['20','40','80','160','320'].includes(m.value));
    const widths=[a,b].flatMap(id=>{const ms=ws.filter(x=>x.device_id===id);return ms.length===1?[dname(id)+': '+ms[0].value+' MHz']:[]});
    const signals=l.medium==='WLAN'?linkSignals(l).filter(x=>x.value!=null).map(x=>x.label+': '+x.text):[];
    extra.push(line(dname(a)+' · '+band,[widths.join(' / '),signals.join(' / ')].filter(Boolean).join(' · ')||'Keine weiteren belegten Kennzahlen'));
    return line(dname(a)+' · '+band,'↓ '+rateText(l,a,b)+'  ↑ '+rateText(l,b,a))
   });
   const id='infra:'+d.id,expanded=networkExpanded.has(id);
   root.append(row(dname(d.id),[d.role==='master'?'Mesh Master':null,d.model,d.ipv4].filter(Boolean).join(' · '),details.length?details:[line(d.role==='master'?'Mesh Master':'Uplink nicht belegt')],[networkAction(expanded?'expanded':'details',expanded?'Details ausblenden':'Details anzeigen',id+'-detail',false,'',()=>toggle(networkExpanded,id),expanded)],'router',false,d.id));
   if(expanded){const box=element('div',undefined,'mesh2-network-extra');box.append(line('Firmware',d.firmware||'Nicht belegt'),line('Gerätezugriff',d.reachability==='verified_read'?'Direkter Lesezugriff belegt':d.reachability==='not_tested'?'Nicht direkt geprüft':'Nicht belegt'),...extra);root.append(box)}
  }
  if(!infraCount)root.append(element('p','Keine passenden APs / Router.','mesh2-note'));
  if(n?.acquired_at&&(!isCurrent()||reconnectPaused()))root.append(element('p','Letzter Abruf: '+dateText(n.acquired_at)+' · keine neuen Messwerte','mesh2-note'));
  const es=all.filter(e=>matches(clientName(e),e.device.ipv4,...observedIPv4(e.device))&&(!medium||arr(e.device.links).some(l=>l.medium===medium)||medium==='unknown'&&!arr(e.device.links).length)&&(!watch||(watch==='yes')===!!e.device.profile)).sort((a,b)=>order(clientName(a),clientName(b)));
  const count=get('mesh2-network-count');if(count)count.textContent=(infraCount+es.length)+' von '+(infra.length+all.length)+' Geräten';
  if(!es.length)root.append(element('p',n?.run_id===p?.snapshot_run_id?'Keine passenden Endgeräte.':'Keine Geräteliste für diesen Abruf verfügbar. Monitoring starten.','mesh2-note'));
  for(const [group,connected] of [['belegt',true],['nicht belegt',false]]){
   const members=es.filter(e=>fmhcNetworkConnection(e.device,mapIsCurrent()&&!reconnectPaused())===connected);
   const expanded=!networkCollapsed.has(group),heading=element('button',undefined,'secondary mesh2-network-group-toggle');heading.append(element('span','Verbindung '+group),element('span','('+members.length+')','mesh2-network-group-count'));
   heading.type='button';heading.setAttribute('aria-expanded',String(expanded));heading.setAttribute('data-network-focus','group-'+group);
   heading.onclick=()=>toggle(networkCollapsed,group);root.append(heading);
   if(!expanded)continue;
   for(const e of members){
   const d=e.device,v=d.reconnect||{},extra=[],details=arr(d.links).map(l=>{
    const fields=arr(l.fields).filter(f=>f.state==='reported'&&f.source==='mesh_json');
    const field=(k,dir)=>fields.find(f=>f.field===k&&(!dir||f.direction===dir));
    const rate=dir=>{const f=fields.find(f=>f.field.startsWith('cur_data_rate_')&&f.direction===dir&&f.unit==='kbit/s');return f?clientValue(f):'—'};
    const width=field('client_interface_width')||field('radio_width'),signal=fields.find(f=>f.unit==='dBm'&&f.direction==='client_to_ap');
    const band=l.medium==='WLAN'?(l.band==='unknown'?'WLAN · Band unbekannt':l.band):l.medium==='unknown'?'Verbindung nicht belegt':l.medium;
    const label=[l.ap_id?dname(l.ap_id):null,band].filter(Boolean).join(' · ');
    extra.push(line(label,[width?width.value+' ('+(width.field==='radio_width'?'AP-Kanalbreite':'Interface-Breite')+')':null,signal?signal.value+' dBm':null,field('channel')?'Kanal '+field('channel').value:null].filter(Boolean).join(' · ')||'Keine weiteren belegten Kennzahlen'));
    const down=rate('ap_to_client'),up=rate('client_to_ap');return line(label,down==='—'&&up==='—'?'': '↓ '+down+'  ↑ '+up);
   });
   const expanded=networkExpanded.has(d.id),result=networkResults.has(d.id);
   const actions=[networkAction(d.profile?'minus':'plus',d.profile?'Aus Monitoring entfernen':'Ins Monitoring aufnehmen',d.id+'-watch',d.profile?!ui.canRemoveWatch?.(d.profile):!d.can_enroll,enrollmentReason(d),()=>d.profile?ui.removeWatch?.(d.profile):ui.addNetworkWatch?.(n,d.id)),
    networkAction('reconnect','Reconnect',d.id+'-reconnect',!networkEligible(e,true),reconnectReasons[v.reason]||'Aktueller, eindeutig qualifizierter WLAN-Abruf erforderlich.',()=>{if(networkEligible(e,true))openReconnectModal(e,mode=>networkEligible(e,mode))}),
    networkAction(expanded?'expanded':'details',expanded?'Details ausblenden':'Details anzeigen',d.id+'-detail',false,'',()=>toggle(networkExpanded,d.id),expanded)];
   const watchedRow=arr(watched?.rows).find(row=>row.profile?.client_id===d.id&&row.profile?.master_id===n.master_id&&row.reconnect?.operation_id===v.operation_id);const presentation=watchedRow?observeReconnectPresentation(watchedRow):null;const visibleResult=v.stage&&(v.active||!(watchedRow?.reconnect_dismissed||presentation?.dismissed));actions.splice(2,0,visibleResult?networkAction('result',v.active?'Reconnect läuft':'Reconnect-Ergebnis',d.id+'-result',false,'',()=>toggle(networkResults,d.id),result):element('span',undefined,'fmhc-empty-action'));
   root.append(row(clientName(e),networkIPLabel(d),details.length?details:[line('Verbindung nicht belegt')],actions,'device',!!d.profile,d.id));
   if(expanded){const box=element('div',undefined,'mesh2-network-extra');box.append(...extra);if(!extra.length)box.append(line('Keine weiteren belegten Kennzahlen'));root.append(box)}
   if(visibleResult&&result)root.append(reconnectResultCard(e,v));
  }}
  const f=n?.followup;if(f?.reconnect?.stage&&!all.some(x=>x.id===f.identity.client_id)){const e={id:f.identity.client_id,profile:{master_id:f.identity.master_id,client_id:f.identity.client_id,name:f.name},network:true};root.append(element('h3','Letzte Reconnect-Aktion: '+(f.name||'Endgerät')),reconnectResultCard(e,f.reconnect))}
  if(active&&!reconnectModal)Array.from(root.querySelectorAll('button,span,a')).find(x=>x.getAttribute?.('data-network-focus')===active)?.focus({preventScroll:true});
 }
 function fmhcStatusMark(state){
  const mark=svg('svg',{viewBox:'0 0 24 24',width:23,height:23,fill:'none',stroke:'currentColor','stroke-width':1.8,'stroke-linecap':'round','stroke-linejoin':'round','aria-hidden':'true'});
  mark.append(svg('circle',{cx:12,cy:12,r:9.5}),svg('path',{d:({ok:'m7 12 3 3 7-7',watch:'M12 11v5m0-8h.01',alert:'m8 8 8 8m0-8-8 8',none:'M8 12h8',unknown:'M9 9a3 3 0 1 1 4 3c-1 .6-1 1-1 2m0 3h.01',historical:'M8 8v8m8-8v8m-8-4h8'})[state]}));return mark;
 }
 function drawOverall(ls,valid){
  const trigger=get('mesh2-overall-trigger'),box=get('mesh2-overall-content'),graph=get('mesh2-overview');
  if(!trigger||!box||!graph)return;
  const items=[],seen=new Set();
  for(const l of ls){if(seen.has(l.id))continue;seen.add(l.id);const ev=assess(l);items.push({name:linkName(l)+' · '+bandLabel(l),state:ev.observation[0],target:ev.checks.some(x=>x.expected!=null)||ev.orphaned?true:ev.observation[0]==='none'?false:null,reasons:ev.orphaned?[ev.why]:[ev.why],checks:ev.orphaned?[]:ev.checks.filter(x=>x.expected!=null&&(!ev.eligible||x.status!=='ok')).map(x=>({title:x.title,expected:(x.unit==='Mbit/s'?'≥ ':'')+x.expected+' '+x.unit,actual:x.actual==null?'Unbekannt':x.actual+' '+x.unit}))})}
  for(const e of clientEntries()){const required=arr(e.profile.bands).length||e.profile.preferred_ap,tag=required?clientTag(e):tags.none;const issues=required?clientFindings(e).issues:[];items.push({name:clientName(e),state:tag[0],target:!!required,reasons:issues.map(x=>x.reason),checks:issues.map(x=>({title:x.title,expected:x.expected,actual:x.actual}))})}
  const current=valid&&mapIsCurrent(),infra=ls.map(assess),depth=rootedDepth();
  const coverage=depth.has(p?.master_id)&&(devices().length===1||infra.some(e=>e.eligible&&(!e.orphaned)&&(e.observation[0]==='ok'||e.observation[0]==='none')));
  const state=fmhcOverallState(items.map(x=>x.state),current,coverage),label=state==='historical'?'Historisch / pausiert':state==='watch'?'Warnung':state==='alert'?'Außerhalb Soll':tags[state][1];
  trigger.replaceChildren(fmhcStatusMark(state));
  trigger.setAttribute('data-state',state);trigger.setAttribute('aria-label','Mesh-Gesamtstatus: '+label+' – Details');graph.setAttribute('data-overall',state);box.setAttribute('data-state',state);
  const oldScroll=box.scrollTop;box.replaceChildren(element('strong',label,'mesh2-overall-title'),element('p','Zählbasis: Infrastrukturverbindungen (je Link und Band) und überwachte Endgeräte.','mesh2-note'));
  if(current)box.append(element('p',state==='ok'?'Alle bewertbaren Komponenten entsprechen ihren Sollvorgaben.':!coverage?'Keine ausreichende aktuelle Infrastruktur-Bewertungsgrundlage.':'Bewertung anhand der belegten Sollabweichungen.','mesh2-note'),element('p','Bewertungsabdeckung: '+items.filter(x=>['ok','watch','alert'].includes(x.state)).length+' von '+items.length+' Komponenten bewertet; '+items.filter(x=>x.state==='unknown').length+' nicht bewertbar; '+items.filter(x=>x.state==='none').length+' ohne Sollvorgabe.','mesh2-note'));
  if(current){const withTarget=items.filter(x=>x.target===true).length,rated=items.filter(x=>x.target===true&&['ok','watch','alert'].includes(x.state)).length;if(withTarget&&!items.some(x=>x.target===null))box.append(element('p','Bewertbar mit Sollvorgabe: '+rated+' / '+withTarget+' ('+(100*rated/withTarget).toLocaleString('de-DE',{maximumFractionDigits:1})+' %).','mesh2-note'));}
  if(!current)box.append(element('p','Keine aktuelle Gesamtbewertung. Letzter bekannter Stand, keine Live-Aussage.','mesh2-note'));
  else{
   const counts=element('div',undefined,'mesh2-overall-counts');box.append(counts);
   for(const key of ['alert','watch','unknown','ok','none']){const group=items.filter(x=>x.state===key);const row=element('div',undefined,'mesh2-overall-row');row.setAttribute('data-state',key);row.append(fmhcStatusMark(key),element('strong',String(group.length)),element('small',tags[key][1]));counts.append(row);
    if(group.length&&['alert','watch','unknown'].includes(key)){const section=element('section',undefined,'mesh2-overall-group');section.append(element('h4',tags[key][1]+' · '+group.length));
     for(const x of group){const card=element('div',undefined,'mesh2-overall-device');card.append(element('strong',x.name));if(x.checks?.length){const matrix=element('table',undefined,'fmhc-overall-matrix'),header=element('tr');for(const col of ['Eigenschaft','Soll','Ist'])header.append(element('th',col));matrix.append(header);for(const c of x.checks){const row=element('tr');for(const value of [c.title,c.expected,c.actual])row.append(element('td',value));matrix.append(row)}card.append(matrix)}for(const reason of [...new Set(x.reasons)])card.append(element('span',reason));if(!x.reasons.length&&!x.checks?.length)card.append(element('span','Keine weiteren belegten Details'));section.append(card)}box.append(section)}}
  }if(Number.isFinite(oldScroll))box.scrollTop=oldScroll;
 }
 function draw(force=false){
  if(batchDepth){drawPending=true;return}
  const key=JSON.stringify([p?.run_id,p?.snapshot_run_id,p?.topology_preview,h?.run_id,h?.mode,h?.state,h?.freshness,h?.reason,aliasKey,manual?.state,manual?.revision,identity?.snapshot_run_id,arr(identity?.rows).map(r=>[r.id,r.qualified,r.present,r.can_edit]),matchingCollector()?.run_id,matchingCollector()?.peer_state,matchingCollector()?.rows,watched,reconnectPaused(),showClients,mapExpanded,selection,group,metric,window,canRange('legacy'),canRange('collector'),ui.ruleActionsKey?.(),manual?.can_edit,context?.monitor?.phase,context?.network]);
  if(!force&&key===renderKey){updateReconnectModal();return}renderKey=key;clearReconnectCollapseTimer();
  const focused=document.activeElement?.getAttribute?.('data-mesh-focus');syncView();focusTargets=new Map();
  const status=get('mesh2-summary'),caption=get('mesh2-caption');
  const valid=p?.state==='ready'&&p.snapshot_run_id&&devices().length;
  for(const id of ['mesh2-zoom-in','mesh2-zoom-out','mesh2-zoom-reset'])get(id).disabled=!valid;
  zoomLabel();
  get('mesh2-show-clients').checked=showClients;
  if(!valid){drawOverall([],false);graphSize=null;const starting=!selection&&(context?.monitor?.active===true||['running','collecting','starting'].includes(context?.monitor?.phase));status.replaceChildren(element('p',starting?'Mesh-Übersicht wird aufgebaut. Der erste qualifizierte Abruf läuft …':'Noch keine verifizierte gespeicherte Mesh-Topologie. Richte das Mesh im Mesh-Management ein und starte das Monitoring.','mesh2-note'));const graph=get('mesh2-graph');graph.replaceChildren();if(starting&&p?.topology_preview?.nodes?.length){const preview=p.topology_preview,root=element('div',undefined,'mesh2-compact-tree mesh2-preview-tree');root.append(element('p','Zuletzt bekannte Infrastruktur – schematisch, keine Live-Daten.','mesh2-note'));const wide=layoutMode==='topology'||(layoutMode==='auto'&&Number(graph.clientWidth||0)>=600);syncLayoutSegments(wide?'topology':'compact');if(wide){graph.append(root);drawPreviewHorizontal(graph,preview)}const seen=new Set();const attach=(parent,id)=>{if(seen.has(id))return;seen.add(id);const d=preview.nodes.find(n=>n.id===id);if(!d)return;const branch=element('div',undefined,'mesh2-compact-branch'),card=element('div',undefined,'mesh2-compact-card');const name=element('span',undefined,'mesh2-compact-name mesh2-preview-name');name.append(networkIcon('router'),element('span',d.name));card.append(name);if(d.uplink)card.append(element('small',d.uplink));if(id===preview.master_id)card.setAttribute('data-preview-master','true');branch.append(card);parent.append(branch);const kids=preview.nodes.filter(n=>n.parent_id===id);if(kids.length){const nested=element('div',undefined,'mesh2-compact-children');branch.append(nested);kids.forEach(n=>attach(nested,n.id))}};if(!wide){attach(root,preview.master_id);graph.append(root)}}else if(starting){const placeholder=element('div',undefined,'mesh2-topology-placeholder');placeholder.setAttribute('role','status');for(const [title,count] of [['Mesh Master',1],['Access Points',2],['Endgeräte',3]]){const col=element('div',undefined,'mesh2-skeleton-column');col.append(element('strong',title));for(let i=0;i<count;i++){const card=element('div',undefined,'mesh2-skeleton-card');card.append(element('span'),element('span'),element('span'));col.append(card)}placeholder.append(col)}graph.append(placeholder)}get('mesh2-link-list').replaceChildren();get('mesh2-issues').replaceChildren();drilldown();caption.textContent='';drawNetwork();renderEditor();return}
  const ds=devices(),ls=links();drawOverall(ls,true);
  // Keep the empty-state message, not the redundant overview statistic tiles.
  status.replaceChildren();
  const snapshotStatus=h?.reason==='history_validating'?(context?.monitor?.reason==='history_validation_capacity'?'Aktueller Abruf – Speicherung ausstehend; keine historische Bewertung':'Aktueller Abruf – historische Bewertung noch nicht verfügbar'):reconnectPaused()?'Reconnect läuft – letzter abgeschlossener Abruf, Monitoring pausiert':isCurrent()?'Abgeschlossener Monitoringzyklus':'Historische Topologie – kein Live-Status';
  // Routine context belongs in the existing connection disclosure; non-live
  // states stay visible even when the disclosure is closed.
  caption.textContent=mapIsCurrent()?'':snapshotStatus+' · Abruf '+dateText(p.acquired_at);
  let snapshotNote=snapshotStatus+' · Abruf '+dateText(p.acquired_at)+' · Beobachtete Verbindungen; Parent-Pfade abgeleitet, kein Paketpfadnachweis. Health nicht qualifiziert.';
  if(showClients&&clientEntries().length)snapshotNote+=' · '+clientEntries().length+' überwachte Endgeräte separat; nur zu diesem Abruf belegte AP-Verbindungen.';
  const activeExpanded=mapExpanded;if(selection)mapExpanded=overviewExpanded;drawGraph(ds,ls);mapExpanded=activeExpanded;linkOverview(ls,snapshotNote);issueList(ls);drilldown();drawNetwork();renderEditor();
  updateReconnectModal();
  if(focused&&!reconnectModal&&!historyDialog){const f=focusTargets.get(focused);if(f&&(!f.closest||!f.closest('[hidden]')))f.focus({preventScroll:true})}
 }
 function render(data,health,key=''){
  p=data;h=health;aliasKey=key;
  if(p?.master_id&&scope&&p.master_id!==scope){mapExpanded=null;resetMetric();c=null}
  if(p?.master_id)scope=p.master_id;
  if(selection?.type==='device'&&selection.id===p?.master_id&&(!selection.master||selection.master===p.master_id)){selection=null;browser?.history?.replaceState(null,'','#/dashboard')}
  // Do not discard selection during the transient fetch of the next snapshot.
  // Never draw cached data while the authoritative projection is absent.
  draw();
 }
 function collector(v,r,diagnostics,audit){
  if(v?.schema_version===1&&r?.run_kind==='mesh_telemetry'&&v.run_id===r.run_id){
   c={...v,peer_service_audit:audit||null,rows:arr(v.rows).map(row=>{
    const code=diagnostics&&Object.hasOwn(diagnostics,row.id)?diagnostics[row.id]:null;
    const valid=row.scope==='peer'&&row.metric==='peer_channel_width'&&row.state==='not_tested'&&((code==='remote_mld_alias_candidate'&&row.reason==='peer_mac_ambiguous')||(code==='no_verified_eligible_service_match'&&row.reason==='source_value_unavailable'));
    return valid?{...row,diagnostic_reason:code}:row
   })};draw()}
  else if(c&&c.run_id!==p?.snapshot_run_id){c=null;draw()}
 }

 function manualDraftKey(l){
  const t=linkTarget(l);return t?JSON.stringify([targetKey(t),l.endpoints.map(e=>[e.device_id,e.interface_id]).sort()]):''
 }
 // The modal owns its original exact link instances and input nodes.
 // Polls update only the evidence/status text and commit gate; never remount
 // an open select/input, even while the next snapshot is being published.
 function manualValues(t){return [t?.min_rate_mbps??null,t?.peer_width_mhz??null]}
 function sameManualValues(a,b){return a[0]===b[0]&&a[1]===b[1]}
 function readManualFields(f){
  const raw=String(f.rate.value).trim(),min=raw===''?null:Number(raw),width=f.width.value===''?null:Number(f.width.value);
  const valid=!f.rate.validity?.badInput&&(min===null||finite(min)&&min>0&&min<=1000000)&&(width===null||f.options.includes(width));
  return {valid,values:[min,width]}
 }
 function modalLinks(){
  return manualModal?.fields.map(f=>{const same=links().filter(l=>manualDraftKey(l)===f.key);return same.length===1?same[0]:null})||[]
 }
 function manualObservation(f,l){
  if(!l||!qualified(l)||p?.truncated||p?.series_limited){
   f.rateEvidence.textContent=f.widthEvidence.textContent='Letzte Beobachtung: nicht eindeutig qualifiziert';return
  }
  const ev=assess(l),age=isCurrent()?'Letzter Abruf':'Historisch';
  const lines=unit=>ev.checks.filter(x=>x.unit===unit).map(x=>(x.informational?'Gegenrichtung':'Mesh')+': '+(x.actual==null?'nicht qualifiziert':Number(x.actual).toLocaleString('de-DE',{maximumFractionDigits:3})+' '+unit+(x.conflict?' · widersprüchlich':'')));
  f.rateEvidence.textContent=age+' · '+lines('Mbit/s').join(' · ');
  f.widthEvidence.textContent=age+' · '+lines('MHz').join(' · ');
 }
 function refreshManualModal(){
  const m=manualModal;if(!m)return;
  const ls=modalLinks(),values=m.fields.map(readManualFields),dirty=values.some((v,i)=>!sameManualValues(v.values,m.fields[i].baseline)||!v.valid);
  const stale=manual?.state!=='ready'||manual.revision!==m.revision||p?.master_id!==m.master||ls.some(l=>!l||!qualified(l));
  const locked=!ui.canEditManual?.()||(context?.monitor?.active&&manual?.can_edit!==true)||ls.some(l=>!l||!qualified(l,true));
  const saving=m.saving||ui.manualSaving?.();
  m.fields.forEach((f,i)=>{f.rate.disabled=!!saving;f.width.disabled=!!saving;manualObservation(f,ls[i])});
  get('manual-rule-save').disabled=!!saving||stale||locked||!dirty||values.some(v=>!v.valid);
  get('manual-rule-close').disabled=!!saving;get('manual-rule-x').disabled=!!saving;
  const status=saving?'Speicherung läuft …':stale?'Verbindung oder Sollrevision geändert – Entwurf erhalten; schließen und erneut öffnen.':values.some(v=>!v.valid)?'Ungültige Sollwerte.':m.error?'Speicherung nicht bestätigt: '+m.error:locked&&dirty?'Speichern erst an der sicheren Zyklusgrenze möglich. Eingaben bleiben erhalten.':dirty?'Ungespeicherte Änderungen':m.saved?'Alle Sollvorgaben gespeichert. Bewertung anhand verfügbarer qualifizierter Messwerte.':'Keine ungespeicherten Änderungen';
  if(get('manual-rule-status').textContent!==status)get('manual-rule-status').textContent=status;
 }
 function openManualEditor(ls){
  const eligible=ls.filter(l=>linkTarget(l)&&qualified(l)),keys=eligible.map(manualDraftKey);
  if(manualModal||!keys.length||new Set(keys).size!==keys.length||manual?.state!=='ready')return;
  const root=get('manual-target-rows'),q=logicalPairs(eligible)[0];
  if(!q||logicalPairs(eligible).length!==1)return;
  manualScope=new Set(keys);manualModal={master:p.master_id,revision:manual.revision,fields:[],saved:false,error:'',saving:false,returnFocus:document.activeElement};
  get('manual-rule-host').append(root);
  root.replaceChildren();
  const head=element('div',undefined,'rule-endpoints');
  const endpoint=id=>{const n=element('span'),d=devices().find(x=>x.id===id);n.append(element('strong',dname(id)),element('small',d?.model?' · '+d.model:id===p.master_id?' · Mesh Master':''));return n};
  head.append(endpoint(q.peers[0]),element('strong','↔'),endpoint(q.peers[1]));root.append(head);
  for(const l of q.links){
   const t=linkTarget(l),base=manualValues(configured(l)),row=element('div',undefined,'mesh2-target'),fields=element('div',undefined,'mesh2-target-fields');
   const rateLabel=element('label','Mindest-PHY-Linkrate in Mesh-Richtung','managed-field'),rate=element('input'),unit=element('div',undefined,'rule-unit');
   rate.type='number';rate.placeholder='Keine Vorgabe';rate.min='0.001';rate.max='1000000';rate.step='any';rate.value=base[0]??'';unit.append(rate,element('small','Mbit/s'));rateLabel.append(unit);
   const widthLabel=element('label','Erwartete Kanalbreite','managed-field'),width=element('select');
   const options=t.band==='2.4 GHz'?[20,40]:t.band==='5 GHz'?[20,40,80,160]:[20,40,80,160,320];
   for(const v of ['',...options]){const opt=element('option',v===''?'Nicht festgelegt':v+' MHz');opt.value=String(v);width.append(opt)}
   width.value=String(base[1]??'');widthLabel.append(width);
   const rateEvidence=element('p','','rule-observation'),widthEvidence=element('p','','rule-observation');
   rateLabel.append(rateEvidence);widthLabel.append(widthEvidence);
   const f={key:manualDraftKey(l),target:t,rate,width,options,baseline:base,rateEvidence,widthEvidence};
   manualModal.fields.push(f);rate.oninput=width.onchange=()=>{manualModal.saved=false;manualModal.error='';refreshManualModal()};
   fields.append(rateLabel,widthLabel);row.append(element('h4',instanceLabel(q,l)),fields);if(!configured(l)&&unmatchedTargets(l).length)row.append(element('p','Eine frühere Link-ID hat gespeicherte Sollwerte. Keine automatische Übernahme; aktuelle Verbindung prüfen.','mesh2-note'));root.append(row)
  }
  refreshManualModal();fmhcOpenRuleDialog(get('manual-rule-dialog'));get('manual-rule-x').focus?.({preventScroll:true})
 }
 function closeManualEditor(){
  if(!manualModal||manualModal.saving||ui.manualSaving?.())return;
  const focus=manualModal.returnFocus,key=focus?.getAttribute?.('data-mesh-focus');manualModal=null;manualScope=null;
  get('manual-targets').append(get('manual-target-rows'));
  if(get('manual-rule-dialog').open)get('manual-rule-dialog').close();get('manual-rule-dialog').fmhcRelease?.();
  renderEditor(true);(focus?.isConnected?focus:focusTargets.get(key)||focusTargets.get('manual-edit-pair'))?.focus?.({preventScroll:true})
 }
 function rebaseOwnDrafts(before,after,committed){
  if(!before||!after||after.state!=='ready')return;
  for(const [key,d] of manualDrafts){
   if(d.revision!==before.revision||committed.has(key)||!d.baseline)continue;
   const ls=links().filter(l=>manualDraftKey(l)===key);if(ls.length!==1||!qualified(ls[0]))continue;
   const t=linkTarget(ls[0]),old=arr(before.entries).find(x=>targetKey(x)===targetKey(t)),now=arr(after.entries).find(x=>targetKey(x)===targetKey(t));
   if(sameManualValues(d.baseline,manualValues(old))&&sameManualValues(d.baseline,manualValues(now)))d.revision=after.revision;
  }
 }
 async function saveManualModal(){
  const m=manualModal;if(!m||m.saving)return;refreshManualModal();if(get('manual-rule-save').disabled)return;
  const ls=modalLinks(),values=m.fields.map(readManualFields),before=manual;
  if(ls.some(l=>!l||!qualified(l,true))||values.some(v=>!v.valid)||before.revision!==m.revision)return;
  const targets=ls.map((l,i)=>({...linkTarget(l),min_rate_mbps:values[i].values[0],peer_width_mhz:values[i].values[1]}));
  m.saving=true;m.error='';m.saved=false;refreshManualModal();
  try{
   const v=await ui.saveManual({confirmed:true,revision:m.revision,snapshot_run_id:p.snapshot_run_id,targets});
   if(manualModal!==m||v?.state!=='ready'||!v.revision||v.revision===m.revision||
    targets.some(t=>!sameManualValues(manualValues(t),manualValues(arr(v.entries).find(x=>targetKey(x)===targetKey(t))))))throw Error('Gemeinsamer Readback nicht bestätigt');
   m.revision=v.revision;m.fields.forEach((f,i)=>{f.baseline=values[i].values});m.saved=true;
   // Other drafts may follow only our own confirmed transition, never an
   // unrelated poll. A draft for an edited link remains stale.
   rebaseOwnDrafts(before,v,new Set(m.fields.map(f=>f.key)));
  }catch(e){m.error=e.message||'Unbekannter Fehler'}
  finally{m.saving=false;refreshManualModal()}
 }
 get('manual-rule-save').onclick=saveManualModal;
 get('manual-rule-close').onclick=closeManualEditor;
 get('manual-rule-x').onclick=closeManualEditor;
 get('manual-rule-dialog').oncancel=e=>{e.preventDefault();closeManualEditor()};
 function renderEditor(force=false){
  if(batchDepth){editorPending=true;return}
  if(manualModal){refreshManualModal();return}
  const root=get('manual-target-rows'),key=JSON.stringify([p?.state,p?.master_id,manual?.state,manual?.revision,logicalPairs().map(q=>[q.level,pairName(q),q.links.map(manualDraftKey)])]);
  const locked=!ui.canEditManual?.()||(context?.monitor?.active&&manual?.can_edit!==true);
  if(!force&&key===editorKey){centralRows.forEach(update=>update());return}
  editorKey=key;centralRows=[];root.replaceChildren();
  if(!p||p.state!=='ready'||manual?.state!=='ready'){root.append(element('p','Sollwertspeicher oder eindeutige Mesh-Topologie nicht verfügbar.','mesh2-note'));return}
  let previous=-1;
  for(const q of logicalPairs()){
   const eligible=q.links.filter(l=>linkTarget(l)&&(!manualScope||manualScope.has(manualDraftKey(l))));
   if(!eligible.length)continue;
   if(q.level!==previous){levelHeading(root,q.level);previous=q.level}
   const section=element('section',undefined,'mesh2-target-group');
   section.append(element('h4',pairName(q)));
   for(const l of eligible){
   const t=linkTarget(l),draftKey=manualDraftKey(l),draft=manualDrafts.get(draftKey);
   const old=configured(l),row=element('div',undefined,'mesh2-target'),title=element('h5',instanceLabel(q,l)),fields=element('div',undefined,'mesh2-target-fields');
   const rateLabel=element('label','Mindest-PHY-Linkrate in Mesh-Richtung (Mbit/s)','managed-field'),rate=element('input');rate.type='number';rate.placeholder='Keine Vorgabe';rate.min='0.001';rate.max='1000000';rate.step='any';rate.value=draft?.rate??old?.min_rate_mbps??'';rateLabel.append(rate);
   const widthLabel=element('label','Erwartete Mesh-Kanalbreite','managed-field'),width=element('select');
   const options=t.band==='2.4 GHz'?[20,40]:t.band==='5 GHz'?[20,40,80,160]:[20,40,80,160,320];
   for(const v of ['',...options]){const opt=element('option',v===''?'Nicht festgelegt':v+' MHz');opt.value=String(v);width.append(opt)}
   width.value=String(draft?.width??old?.peer_width_mhz??'');widthLabel.append(width);
   const stale=!!draft&&draft.revision!==manual.revision;
   const remember=()=>{const d=manualDrafts.get(draftKey);manualDrafts.set(draftKey,{revision:d?.revision??manual.revision,baseline:d?.baseline??manualValues(old),rate:rate.value,width:width.value})};
   rate.oninput=remember;width.onchange=remember;
   const feedback=element('p',stale?'Sollrevision geändert – Entwurf erhalten. Vor erneutem Speichern verwerfen.':'','mesh2-note'),save=button('Sollwerte speichern',async()=>{
    const same=links().filter(x=>manualDraftKey(x)===draftKey);
    if(!ui.canEditManual?.()||same.length!==1||!qualified(same[0],true)||stale||manualDrafts.get(draftKey)&&manualDrafts.get(draftKey).revision!==manual.revision)return;
    const min=String(rate.value).trim()===''?null:Number(rate.value),mhz=width.value===''?null:Number(width.value);
    if(min!=null&&(!finite(min)||min<=0||min>1000000)||mhz!=null&&!options.includes(mhz)){feedback.textContent='Ungültige Sollwerte.';return}
    try{const before=manual,target={...t,min_rate_mbps:min,peer_width_mhz:mhz};const v=await ui.saveManual({confirmed:true,revision:before.revision,snapshot_run_id:p.snapshot_run_id,target});if(v?.state!=='ready'||!sameManualValues(manualValues(target),manualValues(arr(v.entries).find(x=>targetKey(x)===targetKey(target)))))throw Error('Readback nicht bestätigt');manualDrafts.delete(draftKey);rebaseOwnDrafts(before,v,new Set([draftKey]));renderEditor(true);get('manual-feedback').textContent='Sollwerte lokal gespeichert. Bewertung anhand verfügbarer qualifizierter Messwerte.'}
    catch(e){feedback.textContent='Nicht gespeichert: '+e.message;get('manual-feedback').textContent=feedback.textContent}
   },'save|'+l.id);
   const discard=button('Entwurf verwerfen',()=>{manualDrafts.delete(draftKey);renderEditor(true)},'discard|'+l.id);
   const update=()=>{const same=links().filter(x=>manualDraftKey(x)===draftKey),conflict=manualDrafts.has(draftKey)&&manualDrafts.get(draftKey).revision!==manual?.revision,blocked=!ui.canEditManual?.()||(context?.monitor?.active&&manual?.can_edit!==true)||same.length!==1||!qualified(same[0],true);
    rate.disabled=width.disabled=!!ui.manualSaving?.()||conflict;save.disabled=blocked||conflict;discard.disabled=!!ui.manualSaving?.();
    if(conflict)feedback.textContent='Sollrevision geändert – Entwurf erhalten. Vor erneutem Speichern verwerfen.';
    else if(blocked)feedback.textContent='Speichern erst an sicherer Zyklusgrenze und bei eindeutiger Verbindung möglich.';
   };centralRows.push(update);update();
   fields.append(rateLabel,widthLabel);row.append(title,fields,save,discard,feedback);section.append(row)
   }
   root.append(section)
  }
  if(!root.children.length)root.append(element('p',manualScope?'Ausgewählte Verbindung nicht mehr eindeutig vorhanden. Kein Speichern auf anderen Link möglich.':'Keine eindeutig zugeordneten WLAN-Bänder.','mesh2-note'));
  else if(manualScope&&[...manualScope].some(k=>!links().some(l=>manualDraftKey(l)===k)))root.append(element('p','Mindestens eine ausgewählte Linkinstanz fehlt im aktuellen Snapshot; dafür ist kein Speichern möglich.','mesh2-note'));
 }
 function setWatch(v){watched=v||null;for(const row of arr(watched?.rows))observeReconnectPresentation(row);draw()}
 function setTargets(v,a){manual=v||null;identity=a||null;draw();renderEditor()}
 function setContext(v){const paused=reconnectPaused(),oldNetwork=context?.network,oldMonitor=context?.monitor?.active;context=v;const state=get('mesh2-monitor-state');if(state)state.textContent=v?.monitor?v.monitor.active?'Monitoring aktiv':'Monitoring inaktiv':'Monitoringstatus unbekannt';exportReady=!!v;get('mesh2-export').disabled=!exportReady||diagnosticExportPending;if(paused!==reconnectPaused()||oldMonitor!==v?.monitor?.active||selection&&['device','client','client-link'].includes(selection.type)&&JSON.stringify(oldNetwork)!==JSON.stringify(v?.network))draw();else updateReconnectModal();drawNetwork();renderEditor()}
 function evidence(){
  const id=x=>typeof x==='string'&&/^(?:dev-[0-9a-f]{24}|[0-9a-f]{32}|[0-9a-f]{40}|[0-9a-f]{64})$/.test(x)?x:null;
  const code=x=>typeof x==='string'&&/^[a-zA-Z0-9_+./ !-]{1,100}$/.test(x)&&!/[\d]{1,3}(?:\.[\d]{1,3}){3}/.test(x)?x:null;
  const time=x=>typeof x==='string'&&/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)$/.test(x)?x:null;
  const pick=(o,fields)=>{const v={};for(const [k,fn] of Object.entries(fields)){if(o?.[k]!==undefined)v[k]=fn(o[k])}return v};
  const num=x=>finite(x)?x:null,bool=x=>x===true,list=(fn)=>x=>arr(x).map(fn),ids=list(id);
  const target=x=>pick(x,{master_id:id,link_id:id,band:code,peers:ids,min_rate_mbps:num,peer_width_mhz:num});
  const metricFields={id,series_id:id,scope:code,scope_id:id,metric:code,unit:code,from_device_id:id,to_device_id:id,interface_ids:ids,device_ids:ids,master_id:id,device_id:id,peer_id:id,band:code,direction:code,source:code,state:code,reason:code,diagnostic_reason:x=>['remote_mld_alias_candidate','no_verified_eligible_service_match'].includes(x)?x:null,observed_at:time,baseline_samples:num,recent:list(num),median:num,mad:num,lower_bound:num,trend:code,value:x=>typeof x==='string'&&/^(?:\d+(?:\.\d+)?(?: MHz)?|80\+80 MHz)$/.test(x)?x:null};
  const metricProjection=x=>pick(x,metricFields);
  const store=x=>x?pick(x,{state:code,last_write:code,error:code,records:num,bytes:num,oldest_stored_at:time,newest_stored_at:time,pruned_this_process:num,export_limit:num,limits:y=>pick(y,{days:num,records:num,bytes:num}),archive:y=>pick(y,{state:code,error:code,files:num,runs:num,bytes:num,max_files:num,max_runs:num,max_bytes:num})}):null;
  const monitor=x=>x?pick(x,{active:bool,session_id:id,phase:code,interval_seconds:num,probe_enabled:bool,peer_reads_enabled:bool,peer_reads_blocked:bool,cycles:num,available:num,unavailable:num,last_run_id:id,last_started_at:time,last_finished_at:time,next_at:time,last_duration_ms:num,reason:code,last_error_class:code,last_probe:y=>pick(y,{target_position:num,at:time,status:code,run_status:code,sent:num,received:num,timeouts:num,errors:num,mean_rtt_ms:num,loss_percent:num})}):null;
  const meta=x=>pick(x,{kind:code,master_id:id,id,metric:code,unit:code,scope:code,scope_id:id,from:id,to:id,band:code,direction:code,source:code});
  const categories=x=>Object.fromEntries(Object.entries(x||{}).filter(([k,v])=>/^(?:(20|40|80|160|320)( MHz)?|80\+80 MHz)$/.test(k)&&finite(v)));
  const rangeProjection=r=>pick(r,{schema_version:num,request:y=>pick(y,{kind:code,window:code,master_id:id,series_id:id}),from:time,to:time,bucket_seconds:num,scanned:num,unscoped_gaps:num,truncated:bool,points_truncated:bool,oldest_scanned:time,newest_scanned:time,selected:meta,buckets:list(y=>pick(y,{start:time,end:time,first:time,last:time,segment:num,valid:num,missing:num,min:num,max:num,median:num,categories,context:id,source_commit:id,archive_chunk:id})),points:list(y=>pick(y,{run_id:id,at:time,state:code,segment:num,value:num,category:code})),archived:bool,archive_chunks:num,boundary_skipped:num,status:store});
  const selectedRange=range&&p&&range.request?.master_id===p.master_id&&metric===range.request.kind+'|'+range.request.series_id?rangeProjection(range):null;
  const er=ui.expertRange?.(),expertRange=er?.request?.master_id&&er.request.master_id===p?.master_id&&er.request.series_id?rangeProjection(er):null;
  function serviceAuditProjection(cc){
   const a=cc?.peer_service_audit,dev=x=>typeof x==='string'&&/^dev-[0-9a-f]{24}$/.test(x),bounded=x=>Number.isInteger(x)&&x>=0&&x<=99;
   if(!a||a.schema_version!==1||!dev(a.master_id)||a.master_id!==cc.master_id||!id(a.run_id)||a.run_id!==cc.run_id||!id(a.source_commit)||a.source_commit!==cc.source_commit||!time(a.acquired_at)||a.acquired_at!==cc.acquired_at||!['collector_extra','parent_reserve'].includes(a.deadline_scope)||!['none','operation_limit','query_limit','context_deadline','context_cancelled'].includes(a.budget_stop)||((cc.peer_state==='budget_exhausted')!==(a.budget_stop!=='none'))||!Number.isSafeInteger(a.elapsed_ms)||a.elapsed_ms<0||typeof a.truncated!=='boolean'||!Array.isArray(a.services)||a.services.length>256)return null;
   const configured=a.configured_budget_ms??8000,effective=a.effective_budget_ms??configured;
   if(!Number.isInteger(configured)||configured<8000||configured>15000||!Number.isInteger(effective)||effective<0||effective>configured)return null;
   const stages=['not_examined','unsupported_type','duplicate_control','description_error','action_contract_rejected','info_not_examined','info_error','no_candidate_match','matched'];
   const q2count=x=>Number.isInteger(x)&&x>=0&&x<=4096;
   const q2states=['missing','invalid','valid'];
   const correlationKeys=["eligible_candidates","candidate_bssid_matches","candidate_channel_matches","stable_matches","observed_interfaces","observed_bssid_matches","observed_channel_matches","observed_ap_matches","observed_repeater_matches","observed_mld_matches","observed_other_matches"];
   const prefilterKeys=["eligible_candidates","unstable_candidates","identity_rejected","channel_rejected","other_rejected","mld_alias_candidates"];
   const alternativeKeys=["association_count","by_index","by_ip","device_list_path","caller_connection","caller_mlo_list"];
   const alternativeStates=["not_advertised","contract_candidate","contract_rejected"];
   const mldKeys=["affiliation_match","affiliation_different","affiliation_missing","affiliation_invalid","link_id_reported","link_id_missing","link_id_invalid","single_aggregate","multiple_aggregates","explicit_single_with_link_id"];
   const services=[];
   for(const row of a.services){
    if(!row||!dev(row.device_id)||!bounded(row.service_version)||!bounded(row.control_instance)||!stages.includes(row.stage)||!Array.isArray(row.matched_links)||row.matched_links.length>64||!row.matched_links.every(dev)||new Set(row.matched_links).size!==row.matched_links.length||(row.stage!=='matched'&&row.matched_links.length))return null;
    const service={device_id:row.device_id,service_version:row.service_version,control_instance:row.control_instance,stage:row.stage,matched_links:[...row.matched_links]};
    if(Object.hasOwn(row,'correlation')){
     const q=row.correlation;
     if(!q||!['matched','no_candidate_match'].includes(row.stage)||!q2states.includes(q.bssid_state)||!q2states.includes(q.channel_state)||!correlationKeys.every(k=>q2count(q[k]))||typeof q.truncated!=='boolean'||(q.truncated&&!a.truncated)||q.candidate_bssid_matches>q.eligible_candidates||q.candidate_channel_matches>q.candidate_bssid_matches||q.stable_matches>q.candidate_channel_matches||q.stable_matches<row.matched_links.length||(row.stage==='matched')!==(q.stable_matches>0)||q.observed_bssid_matches>q.observed_interfaces||q.observed_channel_matches>q.observed_bssid_matches||q.observed_ap_matches+q.observed_repeater_matches+q.observed_mld_matches+q.observed_other_matches!==q.observed_bssid_matches||(q.bssid_state!=='valid'&&(q.candidate_bssid_matches!==0||q.observed_bssid_matches!==0))||(q.channel_state!=='valid'&&(q.candidate_channel_matches!==0||q.observed_channel_matches!==0)))return null;
     service.correlation={bssid_state:q.bssid_state,channel_state:q.channel_state,...Object.fromEntries(correlationKeys.map(k=>[k,q[k]])),truncated:q.truncated};
    }
    if(Object.hasOwn(row,'alternative_actions')){
     const q=row.alternative_actions;
     if(!q||!['action_contract_rejected','info_not_examined','info_error','no_candidate_match','matched'].includes(row.stage)||!alternativeKeys.every(k=>alternativeStates.includes(q[k]))||((q.caller_connection==='not_advertised')!==(q.caller_mlo_list==='not_advertised'))||(q.caller_mlo_list==='contract_candidate'&&q.caller_connection!=='contract_candidate'))return null;
     service.alternative_actions=Object.fromEntries(alternativeKeys.map(k=>[k,q[k]]));
    }
    services.push(service);
   }
   const result={schema_version:1,run_id:a.run_id,master_id:a.master_id,source_commit:a.source_commit,acquired_at:a.acquired_at,deadline_scope:a.deadline_scope,budget_stop:a.budget_stop,elapsed_ms:a.elapsed_ms,truncated:a.truncated,services};
   if(a.configured_budget_ms!==undefined){
    const keys=['operations_started','operations_succeeded','operations_failed','operations_aborted','operations_unknown'];
    if(!keys.every(k=>Number.isInteger(a[k])&&a[k]>=0&&a[k]<=48)||a.operations_started!==keys.slice(1).reduce((sum,k)=>sum+a[k],0))return null;
    Object.assign(result,{configured_budget_ms:configured,effective_budget_ms:effective},Object.fromEntries(keys.map(k=>[k,a[k]])));
   }

   if(Object.hasOwn(a,'candidate_prefilters')){
    if(!Array.isArray(a.candidate_prefilters)||a.candidate_prefilters.length>256)return null;
    const seen=new Set(),prefilters=[];
    for(const q of a.candidate_prefilters){
     if(!q||!dev(q.device_id)||seen.has(q.device_id)||!prefilterKeys.every(k=>q2count(q[k]))||typeof q.truncated!=='boolean'||(q.truncated&&!a.truncated)||q.unstable_candidates>q.eligible_candidates||q.mld_alias_candidates>q.identity_rejected)return null;
     seen.add(q.device_id);
     const prefilter={device_id:q.device_id,...Object.fromEntries(prefilterKeys.map(k=>[k,q[k]])),truncated:q.truncated};
     if(Object.hasOwn(q,'mld_alias_context')){
      const m=q.mld_alias_context,n=q.mld_alias_candidates;
      if(!m||n<1||!mldKeys.every(k=>q2count(m[k]))||m.affiliation_match+m.affiliation_different+m.affiliation_missing+m.affiliation_invalid!==n||m.link_id_reported+m.link_id_missing+m.link_id_invalid!==n||m.single_aggregate+m.multiple_aggregates!==n||m.explicit_single_with_link_id>Math.min(m.affiliation_match,m.link_id_reported,m.single_aggregate))return null;
      prefilter.mld_alias_context=Object.fromEntries(mldKeys.map(k=>[k,m[k]]));
     }
     prefilters.push(prefilter);
    }
    result.candidate_prefilters=prefilters;
   }
   if(Object.hasOwn(a,'wlan_list_probes')){
    if(!Array.isArray(a.wlan_list_probes)||a.wlan_list_probes.length>5||!Number.isInteger(cc.operations)||cc.operations<0||cc.operations>96)return null;
    const seen=new Set(),probes=[];
    let ops=0;
    for(const q of a.wlan_list_probes){
     if(!q||!dev(q.device_id)||seen.has(q.device_id)||!bounded(q.service_version)||!bounded(q.control_instance)||!['skipped_primary','skipped_budget','skipped_after_deadline','skipped_after_terminal','terminal_error','deadline','read_error','invalid_list','scope_unavailable','complete'].includes(q.state)||!Number.isInteger(q.operations)||q.operations<0||q.operations>2||!Number.isInteger(q.row_count)||q.row_count<0||q.row_count>512||!Array.isArray(q.sides)||q.sides.length>64)return null;
     if(!services.some(s=>s.device_id===q.device_id&&s.service_version===q.service_version&&s.control_instance===q.control_instance&&['matched','no_candidate_match'].includes(s.stage)&&s.alternative_actions?.device_list_path==='contract_candidate'))return null;
     if(q.state==='complete'?(q.operations!==2||q.sides.length===0):(q.row_count!==0||q.sides.length!==0))return null;
     if(q.state.startsWith('skipped_')&&q.operations!==0||['invalid_list','scope_unavailable'].includes(q.state)&&q.operations!==2)return null;
     const failureCodes=['target_not_approved','transport_error','invalid_response','authentication_required_or_rejected','action_not_allowlisted','response_limit','tls_untrusted_root','tls_hostname_mismatch','tls_certificate_invalid','tls_handshake_error','tls_pin_invalid','tls_pin_mismatch','trust_store_failed','transport_timeout','tcp_connection_refused','dns_resolution_error','http_redirect_denied','http_client_error','http_server_error','http_unexpected_status','http_unauthorized','auth_credentials_missing','auth_challenge_unsupported','auth_challenge_invalid','auth_digest_rejected','auth_retry_suppressed','http_forbidden','http_service_unavailable','soap_fault','soap_not_authorized','cancelled','budget_exceeded'];
     if(['terminal_error','deadline','read_error'].includes(q.state)?!failureCodes.includes(q.failure_class):q.failure_class!=='')return null;
     seen.add(q.device_id);ops+=q.operations;
     const sides=[],links=new Set();
     for(const s of q.sides){
      if(!s||!dev(s.peer_id)||s.peer_id===q.device_id||!dev(s.link_id)||links.has(s.link_id)||!['2.4 GHz','5 GHz','6 GHz'].includes(s.band)||typeof s.mld_alias!=='boolean'||!['no_mac_match','ambiguous','channel_mismatch','inactive_or_guest','width_unavailable','channel_candidate'].includes(s.state)||!Number.isInteger(s.mac_matches)||!Number.isInteger(s.channel_matches)||s.channel_matches<0||s.mac_matches<s.channel_matches||s.mac_matches>q.row_count||!['not_available','match','different'].includes(s.primary_compare))return null;
      const expected=s.mac_matches===0?'no_mac_match':s.mac_matches>1?'ambiguous':s.channel_matches===0?'channel_mismatch':null;
      if(expected?expected!==s.state:!['inactive_or_guest','width_unavailable','channel_candidate'].includes(s.state))return null;
      if(s.state==='channel_candidate'?!['20','40','80','160','320'].includes(s.candidate_width):s.candidate_width!==''||s.primary_compare!=='not_available')return null;
      const rows=arr(cc.rows).filter(r=>r.scope==='peer'&&r.source==='tr064/GetSpecificAssociatedDeviceInfo'&&r.metric==='peer_channel_width'&&r.device_id===q.device_id&&r.peer_id===s.peer_id&&r.scope_id===s.link_id&&r.band===s.band);
      if(rows.length!==1||s.mld_alias!==(rows[0].reason==='peer_mac_ambiguous'&&rows[0].diagnostic_reason==='remote_mld_alias_candidate'))return null;
      const compare=s.state==='channel_candidate'&&rows[0].state==='verified_read'?(rows[0].value===s.candidate_width?'match':'different'):'not_available';
      if(s.primary_compare!==compare)return null;
      links.add(s.link_id);sides.push({peer_id:s.peer_id,link_id:s.link_id,band:s.band,mld_alias:s.mld_alias,state:s.state,mac_matches:s.mac_matches,channel_matches:s.channel_matches,candidate_width:s.candidate_width,primary_compare:s.primary_compare});
     }
     const probe={device_id:q.device_id,service_version:q.service_version,control_instance:q.control_instance,state:q.state,operations:q.operations,failure_class:q.failure_class,row_count:q.row_count,sides};
     if(Object.hasOwn(q,'q6')){
      const x=q.q6,integer=(v,min,max)=>Number.isInteger(v)&&v>=min&&v<=max;
      if(!x||!integer(x.mesh_hop_count,-1,31)||!integer(x.wlan_hop_count,-1,31)||x.wlan_hop_count>x.mesh_hop_count||((x.mesh_hop_count===-1)!==(x.wlan_hop_count===-1))||x.probe_budget_ms!==(x.wlan_hop_count>=2?1500:700)||!integer(x.remaining_budget_ms,0,effective)||!integer(x.total_elapsed_ms,0,30000)||!integer(x.parse_elapsed_ms,-1,x.total_elapsed_ms)||!['none','unknown','preflight','soap','download','complete','parse'].includes(x.timeout_stage)||((q.state==='deadline')===(x.timeout_stage==='none'))||!Array.isArray(x.qualification)||x.qualification.length!==sides.length)return null;
      if(q.state.startsWith('skipped_')&&(x.total_elapsed_ms!==0||x.parse_elapsed_ms!==-1||x.transport!==undefined))return null;
      const out={mesh_hop_count:x.mesh_hop_count,wlan_hop_count:x.wlan_hop_count,probe_budget_ms:x.probe_budget_ms,remaining_budget_ms:x.remaining_budget_ms,total_elapsed_ms:x.total_elapsed_ms,parse_elapsed_ms:x.parse_elapsed_ms,timeout_stage:x.timeout_stage,qualification:[]};
      for(let i=0;i<sides.length;i++){
       const s=sides[i],v=x.qualification[i];
       const expected=s.state!=='channel_candidate'?'no_candidate':s.primary_compare==='different'?'primary_conflict':s.mld_alias?'mld_link_identity_unproven':s.primary_compare==='match'?'same_side_reference_match':'link_scope_unproven';
       if(!v||v.link_id!==s.link_id||v.state!==expected)return null;
       out.qualification.push({link_id:v.link_id,state:v.state});
      }
      if(Object.hasOwn(x,'transport')){
       const t=x.transport;
       if(!t||!['preflight','soap','download','complete'].includes(t.stage)||!integer(t.soap_elapsed_ms,-1,x.total_elapsed_ms)||!integer(t.download_elapsed_ms,-1,x.total_elapsed_ms)||!integer(t.response_bytes,0,4194304))return null;
       if(t.stage==='preflight'?(t.soap_elapsed_ms!==-1||t.download_elapsed_ms!==-1):t.stage==='soap'?(t.soap_elapsed_ms<0||t.download_elapsed_ms!==-1):(t.soap_elapsed_ms<0||t.download_elapsed_ms<0))return null;
       if(t.stage!=='complete'&&t.response_bytes!==0)return null;
       out.transport={stage:t.stage,soap_elapsed_ms:t.soap_elapsed_ms,download_elapsed_ms:t.download_elapsed_ms,response_bytes:t.response_bytes};
      }
      probe.q6=out;
     }
     probes.push(probe);
    }
    if(ops>cc.operations)return null;
    result.wlan_list_probes=probes;
   }
   return result;
  }
  const hc=h&&p&&h.run_id===p.run_id?h:null,cc=matchingCollector();
  const projection=p?pick(p,{schema_version:num,state:code,run_id:id,snapshot_run_id:id,master_id:id,acquired_at:time,truncated:bool,series_limited:bool,events_limited:bool,devices:list(x=>pick(x,{id,model:code,firmware:code,role:code,parent_id:id,uplink:code,parent_evidence:code,reachability:code})),interfaces:list(x=>pick(x,{id,device_id:id,radio_ids:ids,mode:code,band:code,channel_context:code})),links:list(x=>pick(x,{id,medium:code,endpoints:list(e=>pick(e,{device_id:id,interface_id:id}))})),series:list(metricProjection),frames:list(x=>pick(x,{run_id:id,at:time,available:bool,reason:code,boundary:code,master_id:id,values:y=>Object.fromEntries(Object.entries(y||{}).filter(([k,v])=>id(k)&&finite(v))),events:list(e=>pick(e,{kind:code,entity:code,id,at:time}))}))}):null;
  const clientOverlay={visible:showClients,duration_history_state:code(watched?.duration_history_state),rows:showClients?clientEntries().map(e=>({client_id:id(e.id),master_id:id(e.profile.master_id),purpose:code(e.profile.purpose),bands:arr(e.profile.bands).map(code),band_policy:code(e.profile.band_policy),preferred_ap:id(e.profile.preferred_ap),ap_policy:code(e.profile.ap_policy),ap_id:id(e.ap),run_id:e.observation?id(e.row.run_id):null,acquired_at:e.observation?time(e.row.acquired_at):null,medium:e.observation?code(e.observation.medium):null,band:e.observation?code(e.observation.band):null,band_match:e.observation?code(e.row.band_match):'unknown',ap_match:e.observation?code(e.row.ap_match):'unknown',display_state:clientTag(e)[0],reconnect:reconnectProjection(e.row.reconnect),durations:Object.fromEntries(['band_match','ap_match','aggregate'].map(key=>[key,qualifiedClientDuration(e,key,key==='aggregate'?(clientTag(e)[0]==='alert'?'requirement_deviation':clientTag(e)[0]==='watch'?'preference_deviation':'unknown'):e.row[key])]).filter(([,v])=>v).map(([k,v])=>[k,pick(v,{state:code,since:time,through:time,seconds:num,samples:num,lower_bound:bool})])),fields:clientFields(e).map(f=>pick(f,{field:code,direction:code,unit:code,value:x=>Number(x),state:code,source:code,acquired_at:time}))})):[]};
  return {client_overlay:clientOverlay,peer_service_audit:serviceAuditProjection(cc),schema_version:1,exported_at:new Date().toISOString(),build:pick(context?.build,{version:code,source_commit:id}),rendered_run_id:id(p?.run_id),snapshot_run_id:id(p?.snapshot_run_id),master_id:id(p?.master_id),current:isCurrent()&&!reconnectPaused(),reconnect_display_retained:reconnectPaused(),monitor:monitor(context?.monitor),history_v1:store(context?.history),history_v2:store(context?.history_extended),projection,display_names:devices().map((d,i)=>({id:id(d.id),display_name:'Gerät '+(i+1),role:code(d.role)})),manual_targets:arr(manual?.entries).filter(t=>t.master_id===p?.master_id).map(target),manual_state:code(manual?.state),identity_evidence:identity?.master_id===p?.master_id&&identity?.snapshot_run_id===p?.snapshot_run_id?pick(identity,{master_id:id,snapshot_run_id:id,state:code,rows:list(x=>pick(x,{id,qualified:bool,present:bool,conflict:bool,source:code,evidence:code}))}):null,evaluation_semantics:'mesh_direction_manual_observation_v3_health_separate',device_evaluations:devices().map(d=>({id:id(d.id),state:deviceTag(d)[0],observation_state:aggregateObservations(links().filter(l=>endpoints(l).includes(d.id)))[0],links:links().filter(l=>endpoints(l).includes(d.id)).map(l=>id(l.id))})),logical_pairs:logicalPairs().map(q=>({endpoints:q.peers.map(id),level:q.level,links:q.links.map(l=>id(l.id)),bands:[...new Set(q.links.map(bandOf).filter(Boolean))],rates:pairRates(q).map(r=>({...r,from:id(r.from),to:id(r.to)})),observation_state:aggregateObservations(q.links)[0],state:'unknown'})),link_evaluations:links().map(l=>{const ev=assess(l);return {id:id(l.id),band:bandOf(l),state:ev.tag[0],observation_state:ev.observation[0],data_coverage:ev.coverage,activity:ev.activity,qualified:qualified(l),why:ev.why,checks:ev.checks.map(x=>({series_id:id(x.key.split('|')[1]),actual:x.actual,expected:x.expected,unit:x.unit,status:x.status,eligible:ev.eligible,conflict:!!x.conflict,informational:!!x.informational,sideDisagreement:!!x.sideDisagreement}))}}),health:hc?pick(hc,{schema_version:num,state:code,reason:code,run_id:id,acquired_at:time,window_records:num,continuity_records:num,boundary:code,history_truncated:bool,pause_seconds:num,max_age_seconds:num,age_seconds:num,freshness:code,mode:code,device_sample_time_known:bool,correlation:code,links:list(x=>pick(x,{id,medium:code,endpoints:ids,state:code,reason:code,coverage:code,metrics:list(metricProjection)})),devices:list(x=>pick(x,{id,model:code,parent_id:id,direct_state:code,path_state:code,direct_links:ids,upstream_hints:ids})),channel_utilization:list(x=>pick(x,{series_id:id,scope_id:id,device_ids:ids,percent:num}))}):null,collector:cc?pick(cc,{schema_version:num,run_id:id,master_id:id,source_commit:id,state:code,reason:code,acquired_at:time,peer_state:code,peer_queries:num,operations:num,truncated:bool,rows:list(metricProjection)}):null,ui:{selection:selection?{type:code(selection.type),id:['pair','client-link'].includes(selection.type)?null:id(selection.id),endpoints:selection.type==='pair'?(logicalPairs().find(q=>q.key===selection.id)?.peers||[]).map(id):undefined}:null,group:code(group),metric:metric?{kind:code(metric.split('|')[0]),id:id(metric.split('|')[1])}:null,zoom,window},range:selectedRange,expert_range:expertRange,coverage:{projection:p?'rendered':'unavailable',health:hc?'matching':'missing_or_unmatched',collector:cc?'matching':'missing_or_unmatched',range:selectedRange?'loaded_matching_selection':'not_loaded_or_unmatched',expert_range:expertRange?'loaded_matching_master':'not_loaded_or_unmatched',private_names:'omitted',history:'bounded_rendered_projection_only'}};
 }
 function diagnosticEvidence(){
  const ev=evidence(),n=context?.network,visible=networkEntries();
  ev.display_names=devices().map(d=>({id:d.id,display_name:dname(d.id),role:d.role,ipv4:d.ipv4||null}));
  ev.coverage.private_names='original_display_names_included';
  ev.monitor=context?.monitor||null;
  ev.ui.selection=selection?{type:selection.type,id:selection.id,master:selection.master}:null;
  ev.ui.network_filters=Object.fromEntries(['search','medium','watch','sort'].map(k=>[k,get('mesh2-network-'+k)?.value||'']));
  ev.ui.network_expanded=[...networkExpanded];ev.ui.network_results=[...networkResults];
  ev.ui.show_clients=showClients;ev.ui.local_zoom=localZoom;ev.ui.map_expanded=mapExpanded;
  ev.network_actions=arr(n?.rows).map(d=>{
   const e=visible.find(x=>x.id===d.id),v=d.reconnect||{};
   return {id:d.id,name:d.name||d.profile?.name||null,ipv4:d.ipv4||null,observed_ipv4:observedIPv4(d),enrollment_reasons:arr(d.enrollment_reasons),links:arr(d.links).map(l=>({id:l.id,ap_id:l.ap_id||null,link_id:l.link_id||null,state:l.state,medium:l.medium,band:l.band,readiness:l.readiness||null,watch_eligible:l.watch_eligible===true})),
    list_snapshot_matches:!!e,monitoring:!!d.profile,can_enroll:d.can_enroll===true,can_remove:!!d.profile&&!!ui.canRemoveWatch?.(d.profile),
    reconnect_button_enabled:!!e&&networkEligible(e,true),reconnect_execution_enabled:!!e&&networkEligible(e,false),server_reconnect_allowed:v.allowed===true,server_can_diagnose:v.can_diagnose===true,server_reason:v.reason||null,
    reconnect_pending:reconnectPending,reconnect_message_blocks:!!e&&reconnectMessage?.id===d.id&&reconnectMessage.run===e.row.run_id,reconnect_handler_available:typeof ui.requestReconnect==='function'};
  });
  ev.client_overlay.rows=ev.client_overlay.rows.map(r=>{const e=clientEntries().find(e=>e.id===r.client_id);return {...r,display_name:e?.profile.name||null,ipv4:e?.row.ipv4||null}});
  ev.watched_actions=clientEntries().map(e=>({id:e.id,name:e.profile.name,active:watched?.active===true,current:isCurrent(),paused:reconnectPaused(),observation_medium:e.observation?.medium||null,run_matches:e.row.run_id===p?.snapshot_run_id,reconnect_button_enabled:!!watchedReconnectEligible(e,true),reconnect_execution_enabled:!!watchedReconnectEligible(e,false),server_reason:e.row.reconnect?.reason||null,can_edit:!!ui.canEditWatch?.(e.profile),can_remove:!!ui.canRemoveWatch?.(e.profile)}));
  ev.rule_action_state=ui.diagnosticRuleState?.()||null;ev.requested_client_snapshot=ui.diagnosticClientEvidence?.()||null;
  return ev;
 }
 let diagnosticExportPending=false;
 get('mesh2-export').onclick=async()=>{
  if(!exportReady||diagnosticExportPending)return;
  diagnosticExportPending=true;get('mesh2-export').disabled=true;
  const feedback=(message,kind)=>{if(ui.feedback)ui.feedback('mesh2-export-feedback',message,kind);else get('mesh2-export-feedback').textContent=message};
  try{
   const started=performance.now();feedback('Diagnosedaten werden zusammengestellt …','info');
   const rendered=diagnosticEvidence(),networkRun=context?.network?.run_id||null,backend=await ui.readDiagnostics(),snapshotMS=Math.round(performance.now()-started);
   if(backend?.schema_version!==1)throw Error('Backend-Diagnose nicht verfügbar');
   const ids=[...new Set([...arr(rendered.projection?.frames).map(f=>f.run_id),...arr(backend.dashboard_cached?.frames).map(f=>f.run_id)].filter(id=>typeof id==='string'&&/^[0-9a-f]{32}$/.test(id)))];
   let historyWindow={schema_version:1,state:'unavailable',requested_run_ids:ids,records:[],missing:Object.fromEntries(ids.map(id=>[id,'history_read_unavailable']))};
   if(!ids.length)historyWindow={...historyWindow,state:'not_requested_no_frames'};
   else try{feedback('Historienläufe werden geprüft · 0 / '+ids.length,'info');const result=await ui.readDiagnosticHistory(ids,(done,total)=>feedback('Historienläufe werden geprüft · '+done+' / '+total,'info'));if(result?.schema_version===1)historyWindow=result}catch{}
   const historyMS=Math.round(performance.now()-started)-snapshotMS;
   const manifest={schema_version:1,exported_at:new Date().toISOString(),contains_private_network_data:true,
    files:['dashboard.json','backend.json','history-window.json'],history_window_state:historyWindow.state,rendered_run_id:rendered.rendered_run_id,backend_run_id:backend.run_id,
    rendered_network_run_id:networkRun,backend_network_run_id:backend.network?.run_id||null,
    timing:{snapshot_ms:snapshotMS,history_ms:historyMS,before_zip_ms:Math.round(performance.now()-started)},
    note:'Zeitpunkte und Run-IDs vergleichen. Fehlende Daten werden nicht durch neue Geräteabfragen ersetzt. Nur privat weitergeben.'};
   feedback('Diagnose-ZIP wird erstellt …','info');const zipStart=performance.now();const blob=await fmhcDiagnosticZIP({'manifest.json':manifest,'dashboard.json':rendered,'backend.json':backend,'history-window.json':historyWindow});
   const zipMS=Math.round(performance.now()-zipStart);const url=URL.createObjectURL(blob),a=element('a');a.href=url;a.download='fmhc-diagnose.zip';document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000);
   if(historyWindow.state==='partial')feedback('Diagnose-ZIP exportiert · '+historyWindow.records.length+' von '+ids.length+' Historienläufen enthalten. Gründe in history-window.json.','warning');else feedback('Diagnose-ZIP erstellt · '+((performance.now()-started)/1000).toFixed(1)+' s bis Downloadstart · ZIP-Erzeugung '+(zipMS/1000).toFixed(2)+' s (private Netzwerkdaten enthalten).','success');
  }catch(e){feedback('Export fehlgeschlagen: '+e.message)}
  finally{diagnosticExportPending=false;get('mesh2-export').disabled=!exportReady}
 };


 for(const [id,delta] of [['mesh2-zoom-in',.05],['mesh2-zoom-out',-.05]])get(id).onclick=()=>{autoZoom=false;if(compactActive){layoutMode='topology';draw(true)}zoom=Math.max(.01,Math.min(1.8,Math.round((zoom+delta)*100)/100));applyZoom()};
 get('mesh2-zoom-reset').onclick=()=>{autoZoom=true;layoutMode='auto';const mode=get('mesh2-layout');if(mode)mode.value='topology';draw(true)};
 const legendToggle=get('mesh2-legend-toggle'),legend=get('mesh2-legend');
 if(legendToggle&&legend){const closeLegend=()=>{legendToggle.setAttribute('aria-expanded','false');legend.hidden=true};closeLegend();
 legendToggle.onclick=()=>{if(!legend.hidden){closeLegend();return}legend.hidden=false;legendToggle.setAttribute('aria-expanded','true')};
 document.addEventListener?.('keydown',e=>{if(e.key==='Escape'&&!legend.hidden){closeLegend();legendToggle.focus()}});
 document.addEventListener?.('click',e=>{if(!legend.hidden&&!legend.contains(e.target)&&!legendToggle.contains(e.target))closeLegend()});}
 function syncLayoutSegments(mode){get('mesh2-layout').value=mode;get('mesh2-overview-zoom').hidden=mode==='compact';for(const key of ['topology','compact'])get('mesh2-mode-'+key).setAttribute('aria-pressed',String(key===mode))}
 for(const mode of ['topology','compact'])get('mesh2-mode-'+mode).onclick=()=>{layoutMode=mode;autoZoom=true;syncLayoutSegments(mode);draw(true)};
 const layoutSelect=get('mesh2-layout');if(layoutSelect)layoutSelect.onchange=()=>{layoutMode=layoutSelect.value||'auto';autoZoom=true;draw(true)};
 function resizeGraph(){if(!autoZoom||selection||!lastGraphWidth)return;const next=layoutMode==='compact'||(layoutMode==='auto'&&fitWidth(get('mesh2-graph'),lastGraphWidth)<.5);if(next!==compactActive)draw(true);else applyZoom()}
 if(typeof ResizeObserver==='function'){const observer=new ResizeObserver(()=>{resizeGraph()});observer.observe(get('mesh2-graph'))}
 if(typeof window!=='undefined'&&window.addEventListener)window.addEventListener('resize',()=>{resizeGraph();if(localAutoZoom&&selection)draw(true);else if(localAutoZoom)applyLocalZoom()});
 get('mesh2-show-clients').checked=true;
 get('mesh2-show-clients').onchange=()=>{showClients=get('mesh2-show-clients').checked;if(!showClients){if(mapExpanded?.startsWith('client|'))mapExpanded=null;}draw(true)};
 const networkReset=get('mesh2-network-reset');if(networkReset)networkReset.onclick=()=>{for(const id of ['mesh2-network-search','mesh2-network-medium','mesh2-network-watch'])get(id).value='';get('mesh2-network-sort').value='asc';drawNetwork()};
 const filterMenu=get('mesh2-network-filter'),sortMenu=get('mesh2-network-sort-menu'),filterReset=get('mesh2-network-filter-reset');
 if(filterReset)filterReset.onclick=()=>{get('mesh2-network-medium').value='';get('mesh2-network-watch').value='';drawNetwork()};
 if(filterMenu&&sortMenu){
  filterMenu.ontoggle=()=>{if(filterMenu.open)sortMenu.open=false};
  sortMenu.ontoggle=()=>{if(sortMenu.open)filterMenu.open=false};
  if(typeof document.addEventListener==='function'){
   document.addEventListener('click',e=>{for(const menu of [filterMenu,sortMenu])if(menu.open&&!menu.contains(e.target))menu.open=false});
   document.addEventListener('keydown',e=>{if(e.key==='Escape'){for(const menu of [filterMenu,sortMenu])if(menu.open){menu.open=false;menu.querySelector('summary')?.focus();e.preventDefault();break}}});
  }
 }
 for(const id of ['mesh2-network-search','mesh2-network-medium','mesh2-network-watch','mesh2-network-sort']){const el=get(id);if(el){el.oninput=drawNetwork;el.onchange=()=>{drawNetwork();if(id==='mesh2-network-sort'&&sortMenu){sortMenu.open=false;sortMenu.querySelector('summary')?.focus()}}}}
 if(browser?.addEventListener){browser.addEventListener('popstate',restoreRoute);browser.addEventListener('hashchange',()=>{if(routeFor(selection)!==browser.location.hash)restoreRoute()});selection=parseRoute(browser.location.hash);syncView()}
 return {render,collector,setWatch,setTargets,setContext,renderEditor,evidence,diagnosticEvidence,batch,backMesh,focusControl:key=>{const target=focusTargets.get(key);if(!target||target.closest?.('[hidden]'))return false;target.focus?.({preventScroll:true});return true},refreshActions:()=>draw()};
}
