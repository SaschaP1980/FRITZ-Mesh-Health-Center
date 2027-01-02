'use strict';
const $=id=>document.getElementById(id);
// Explicit feedback semantics; a replaced notification owns a new timer.
const feedbackTimers=new Map();
function setUIFeedback(id,message,kind='persistent'){
 if(feedbackTimers.has(id)){clearTimeout(feedbackTimers.get(id));feedbackTimers.delete(id)}
 const el=$(id);if(!el)return;
 el.textContent=message;
 if(message&&(kind==='success'||kind==='completed')){
  const timer=setTimeout(()=>{
   if(feedbackTimers.get(id)!==timer)return;
   feedbackTimers.delete(id);
   if(el.textContent===message)el.textContent='';
  },5000);
  feedbackTimers.set(id,timer);
 }
}
let token='',running=false,stopped=false,lastRun='',polling=false,busy=false;
let lastKind='',historyReady=false,historyCollectReady=false;
let historyLong=false,history2Long=false;
let history2Ready=false,history2ArchiveReady=false,history2Pending=false,history2Catalog=[],history2Result=null;
let history2Policy=null;
let monitorState=null,monitorPending=false,mapAcquiredAt=null;
// The binary/session is the only version authority. Unknown builds do not
// get a fabricated version; development builds are explicitly marked.
let adminChanging=false;
function fmhcConfirm(title,message,notice,action,warning=false){
 return new Promise(resolve=>{
  const dialog=node('dialog',undefined,'mesh2-reconnect-modal fmhc-confirm'),head=node('div',undefined,'mesh2-reconnect-head'),heading=node('h3',title),x=node('button','×','secondary'),body=node('div',undefined,'mesh2-reconnect-body'),footer=node('div',undefined,'mesh2-reconnect-footer'),cancel=node('button','Abbrechen','secondary'),ok=node('button',action);
  heading.id='fmhc-confirm-title';dialog.setAttribute('aria-labelledby',heading.id);x.setAttribute('aria-label','Schließen');head.append(heading,x);body.append(node('p',message));if(notice)body.append(node('p',notice,warning?'mesh2-reconnect-warning':'mesh2-note'));footer.append(cancel,ok);dialog.append(head,body,footer);document.body.append(dialog);
  const finish=value=>{dialog.close();dialog.remove();resolve(value)};x.onclick=cancel.onclick=()=>finish(false);ok.onclick=()=>finish(true);dialog.oncancel=e=>{e.preventDefault();finish(false)};dialog.showModal();cancel.focus();
 });
}
function renderAdminPassword(mode){
 const panel=$('admin-security'),feedback=$('admin-password-status'),submit=$('admin-password-save');
 if(!panel||!feedback||!submit)return;
 panel.hidden=false;
 const current=$('admin-password-current'),next=$('admin-password-new'),repeat=$('admin-password-repeat');
 const validate=()=>{const value=next.value;const valid=current.value&&value.length>0&&value===repeat.value&&current.value!==value;submit.disabled=adminChanging||!valid;return valid};
 for(const [name,field] of [['current',current],['new',next],['repeat',repeat]]){
  field.oninput=()=>{const valid=validate();feedback.textContent=valid?'': 'Neues Passwort: nicht leer, muss sich unterscheiden und mit der Bestätigung übereinstimmen.'};
  const toggle=$('admin-toggle-'+name);
  const editEye=show=>{toggle.textContent='';toggle.setAttribute('aria-label',show?'Passwort verbergen':'Passwort anzeigen');toggle.setAttribute('title',show?'Passwort verbergen':'Passwort anzeigen');toggle.setAttribute('aria-pressed',String(show));const eye=document.createElementNS('http://www.w3.org/2000/svg','svg');for(const [k,v] of Object.entries({viewBox:'0 0 24 24',fill:'none',stroke:'currentColor','stroke-width':'1.8','stroke-linecap':'round','stroke-linejoin':'round','aria-hidden':'true'}))eye.setAttribute(k,v);const path=document.createElementNS('http://www.w3.org/2000/svg','path');path.setAttribute('d',show?'M3 3l18 18 M10 10a3 3 0 0 0 4 4 M7 7C4 9 2 12 2 12s4 7 10 7c2 0 4-1 5-2 M11 5h1c6 0 10 7 10 7s-1 2-3 4':'M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12z M15 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0z');eye.append(path);toggle.append(eye)};
  editEye(false);toggle.onclick=()=>{const show=field.type==='password';field.type=show?'text':'password';editEye(show)};
 }
 $('admin-password-relogin').onclick=()=>location.replace('/');
 $('auth-logout').onclick=async()=>{const b=$('auth-logout');if(b.disabled)return;b.disabled=true;if(!await fmhcConfirm('Abmelden?','Möchtest du dich vom FRITZ!Mesh Health Center abmelden?','Das Monitoring läuft im Hintergrund weiter.','Abmelden')){b.disabled=false;return}try{await request('/api/logout','POST');location.replace('/')}catch(e){b.disabled=false;feedback.textContent=e.message}};
 $('security-export').onclick=async()=>{
  try{const response=await request('/api/export/security'),blob=await response.blob(),url=URL.createObjectURL(blob),a=document.createElement('a');a.href=url;a.download='fmhc-api-security.json';document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000)}catch(e){feedback.textContent=e.message}
 };
 submit.onclick=async()=>{
  if(!validate())return;
  adminChanging=true;submit.disabled=true;
  const body={current:current.value,password:next.value,confirmation:repeat.value};
  current.value=next.value=repeat.value='';
  try{
   const result=await(await request('/api/admin/password','POST',body)).json();
   if(result.changed!==true)throw Error('Keine eindeutige Speicherbestätigung.');
   feedback.textContent='Passwort geändert. Bitte mit dem neuen Passwort erneut anmelden.';
   $('admin-password-relogin').hidden=false;
  }catch(e){
   adminChanging=false;validate();
   feedback.textContent=e.httpStatus===401?'Aktuelles Passwort stimmt nicht.':e.httpStatus===429?'Bitte nach der Sperrzeit erneut versuchen.':e.message;
  }
 };
}
function settingsFacts(root,rows){
 root.replaceChildren();for(const [label,value] of rows){const item=node('div',undefined,'fmhc-settings-metric');item.append(node('small',label),node('strong',value==null?'—':String(value)));root.append(item)}
}
// A transaction is authoritative only through its durable server job, never
// an HTTP success or a stored browser marker.
function updateJobView(phase){
 const stages=['stopping','switching','starting','pending-verification'];
 const terminal=['committed','rolled-back','recovery-required','failed'].includes(phase);
 return {terminal,active:stages.includes(phase)||phase==='rolling-back',step:stages.includes(phase)?stages.indexOf(phase)+1:phase==='committed'?4:null};
}
function updateStepIndex(phase){return ({checking:0,downloading:0,verifying:1,'monitoring-stop':2,stopping:3,switching:4,starting:5,'pending-verification':6,committed:6})[phase]??-1}
function updateCheckPresentation(state){return ({
 current:{title:'Software ist aktuell',kind:'success',text:'Die installierte Version ist in dieser Quelle aktuell.'},
 older:{title:'Keine neuere Version verfügbar',kind:'neutral',text:'Diese Quelle enthält nur eine ältere Version. Kein Update erforderlich.'},
 no_packages:{title:'Keine Updatepakete vorhanden',kind:'neutral',text:'In diesem Branch wurde noch kein Versionspaket abgelegt.'},
 available:{title:'Update verfügbar',kind:'available',text:'Eine neuere Version kann installiert werden.'},
 incomplete:{title:'Updatepaket unvollständig',kind:'warning',text:'Paket oder Prüfdaten fehlen oder sind ungültig. Eine Installation ist nicht möglich.'},
 unavailable:{title:'Updateprüfung fehlgeschlagen',kind:'error',text:'Die Quelle konnte nicht zuverlässig geprüft werden. Bitte erneut versuchen.'}
 })[state]||null}
function updateSourceLabel(entry){return entry.branch?'Branch: '+entry.branch:entry.channel==='stable'?'Stabil · Branch unbekannt':entry.channel==='development'?'Entwicklung · Branch unbekannt':entry.channel?'Branch: '+entry.channel:'Quelle unbekannt'}
function updateVersionLabel(version,cp){return version?version+(Number(cp)>0?' CP'+cp:''):'—'}
// Group only explicit installation job IDs; checks and missing IDs stay separate.
function updateAuditGroups(entries){
 const groups=[],byJob=new Map();
 for(const entry of entries.slice().sort((a,b)=>Date.parse(a.at)-Date.parse(b.at))){
  const id=entry.action!=='check'&&typeof entry.job_id==='string'&&entry.job_id.trim()?entry.job_id:null;
  if(!id){groups.push({entries:[entry],job:false});continue}
  let group=byJob.get(id);if(!group){group={entries:[],job:true};byJob.set(id,group);groups.push(group)}
  group.entries.push(entry);
 }
 return groups.sort((a,b)=>Date.parse(b.entries.at(-1).at)-Date.parse(a.entries.at(-1).at));
}
function updateAuditGroupState(entries){
 const phase=entries.slice().reverse().find(e=>e.action==='phase')?.result;
 const kind=phase==='committed'?'success':['rolled-back','recovery-required','rolling-back'].includes(phase)?'warning':phase==='failed'?'error':'neutral';
 return {phase,kind};
}
function updateAuditCommon(entries){
 const keys=['branch','channel','version','checkpoint','build_id','job_id'];
 return Object.fromEntries(keys.filter(k=>entries.every(e=>e[k]===entries[0][k])).map(k=>[k,entries[0][k]]));
}
function updateStateIcon(kind){const svg=dashSVG('svg',{viewBox:'0 0 24 24',width:18,height:18,fill:'none',stroke:'currentColor','stroke-width':1.8,'stroke-linecap':'round','stroke-linejoin':'round','aria-hidden':'true'});svg.append(dashSVG('path',{d:({success:'M4 12l5 5L20 6',available:'M12 3v12m-5-5 5 5 5-5M4 17v4h16v-4',neutral:'M5 12h14',error:'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18M9 9l6 6m0-6-6 6',warning:'M12 3 2 21h20L12 3z M12 9v5 M12 17h.01'})[kind]||'M5 12h14'}));return svg}
function rememberUpdateJob(id){try{if(id)sessionStorage.setItem('fmhc-update-job',id);else sessionStorage.removeItem('fmhc-update-job')}catch{}}
function rememberedUpdateJob(){try{return sessionStorage.getItem('fmhc-update-job')||''}catch{return ''}}
function renderServerMode(mode){
 const panel=document.getElementById('server-settings'),status=document.getElementById('server-mode'),url=document.getElementById('server-url'),copy=document.getElementById('server-url-copy'),feedback=document.getElementById('server-copy-status');
 if(!mode||!panel||!status||!url||!copy||!feedback)return;
 panel.hidden=false;
 renderAdminPassword(mode);
 const updatePanel=$('software-update'),updateCheck=$('update-check');
 if(updatePanel&&updateCheck){
  updatePanel.hidden=mode.update_supported!==true;
  $('update-installed').textContent=(dashboardBuild?.version||'—')+(Number(dashboardBuild?.checkpoint)>0?' CP'+dashboardBuild.checkpoint:'');
  $('update-build').textContent=dashboardBuild?.source_commit?.slice(0,12)||'—';
  const branch=$('update-branch'),install=$('update-install');let candidate=null,job=null,busy=false;
  let auditEntries=null;
  const resetUpdate=()=>{delete $('update-status').dataset.state;$('update-status').classList.remove('fmhc-update-state');candidate=null;install.disabled=true;$('update-available').textContent='Noch nicht geprüft';$('update-size').textContent='';$('update-notes').hidden=true;$('update-status').textContent='Quelle noch nicht geprüft.'};
  branch.onchange=resetUpdate;
  const loadBranches=async()=>{
   try{const names=await(await request('/api/update/branches')).json();if(!Array.isArray(names)||!names.length)throw Error('Keine Branches verfügbar.');
    const saved=job?.branch||sessionStorage.getItem('fmhc-update-branch');branch.replaceChildren(...names.map(name=>{const o=node('option',name);o.value=name;return o}));
    branch.value=names.includes(saved)?saved:names.includes('main')?'main':names[0];branch.disabled=updateCheck.disabled=false;resetUpdate();
   }catch(e){$('update-status').textContent='Branches konnten nicht geladen werden. Erneut auf Updates prüfen.';updateCheck.disabled=false}
  };
  updateCheck.onclick=async()=>{
   if(busy)return;if(!branch.value){await loadBranches();if(!branch.value)return}
   const selected=branch.value;sessionStorage.setItem('fmhc-update-branch',selected);
   candidate=null;install.disabled=true;busy=true;updateCheck.disabled=branch.disabled=true;
   const status=$('update-status');delete status.dataset.state;status.classList.remove('fmhc-update-state');status.textContent='Updatequelle prüfen …';$('update-available').textContent='—';$('update-size').textContent='';$('update-notes').hidden=true;
   try{
    const v=await(await request('/api/update/check','POST',{branch:selected})).json();
    $('update-last-check').textContent='Letzte Prüfung: '+new Date(v.checked_at).toLocaleString('de-DE');
    const view=updateCheckPresentation(v.state)||updateCheckPresentation('unavailable');
    const description=node('span');description.append(node('strong',view.title),node('span',view.text,'fmhc-update-source'),node('span',updateSourceLabel({branch:selected}),'fmhc-update-source'));
    status.classList.add('fmhc-update-state');status.dataset.state=view.kind;status.replaceChildren(updateStateIcon(view.kind),description);
    $('update-available').textContent=updateVersionLabel(v.version,v.checkpoint);$('update-size').textContent=v.size>0?(v.size/1048576).toFixed(2)+' MiB':'';
    $('update-notes-text').textContent=v.notes||'';$('update-notes').hidden=!v.notes;
    candidate=v.install_available&&v.state==='available'?{branch:selected,sha256:v.package_sha256,archive_commit:v.archive_commit,version:v.version}:null;install.disabled=!candidate;

   }catch(e){status.classList.add('fmhc-update-state');status.dataset.state='error';status.replaceChildren(updateStateIcon('error'),node('span','Updateprüfung fehlgeschlagen. Bitte erneut versuchen.'))}finally{busy=false;updateCheck.disabled=branch.disabled=false;refreshAudit()}
  };
  const phases={'awaiting-confirmation':'Paket geprüft und vorbereitet.','staging':'Vorbereitung noch nicht abgeschlossen.','stopping':'FMHC-Dienst wird beendet.','switching':'Programmversion wird gewechselt.','starting':'FMHC-Dienst startet.','pending-verification':'Start und Daten werden geprüft.','committed':'Update erfolgreich installiert.','rolling-back':'Vorherige Version wird wiederhergestellt.','rolled-back':'Vorherige Version wiederhergestellt.','recovery-required':'Wiederherstellung erfordert eine manuelle Prüfung.','failed':'Update fehlgeschlagen.'};
  let auditLimit=10,auditEpoch=0;
  const drawAudit=()=>{
   if(!auditEntries)return;
   const out=$('update-history-events'),status=$('update-history-status');out.replaceChildren();let lastDay='';
   const titles={check:'Updateprüfung',verify:'Paketprüfung',archive:'Vorgang abgeschlossen',phase:'Installationsphase','repository-check':'Quelle prüfen','archive-previous':'Vorherigen Vorgang archivieren','download-verify':'Download und SHA-256-Prüfung','package-staging':'Paket vorbereiten','monitoring-stop':'Monitoring beenden','helper-launch':'Updatehelfer starten','helper-exit':'Updatehelfer beendet','helper-preflight':'Updatehelfer prüfen','release-promote':'Version bereitstellen','service-stop':'Dienst stoppen','release-switch':'Version wechseln','service-start':'Dienst starten',readiness:'Neue Version prüfen','rollback-stop':'Rollback: Dienst stoppen','rollback-select':'Rollback: alte Version wählen','rollback-start':'Rollback: Dienst starten','rollback-readiness':'Rollback: alte Version prüfen'},results={current:'Aktuell',available:'Update verfügbar',prepared:'Paket vorbereitet',failed:'Fehlgeschlagen',started:'Gestartet',succeeded:'Erfolgreich'};
   const rows=updateAuditGroups(auditEntries);
   const fields=entry=>[['Branch',entry.branch],['Kanal',entry.channel],['Version',entry.version],['Checkpoint',entry.checkpoint],['Build-ID',entry.build_id],['Vorgang',entry.job_id],['Dauer',entry.duration_ms!=null?entry.duration_ms+' ms':''],['Exitcode',entry.exit_code],['Technischer Status',entry.result],['Grund',entry.reason]];
   const facts=(body,values)=>{for(const [label,value] of values)if(value!==null&&value!==undefined&&value!=='')body.append(node('p',label+': '+value))};
   for(const group of rows.slice(0,auditLimit)){
    const entries=group.entries,entry=entries.at(-1);
    const t=new Date(entry.at),day=t.toLocaleDateString('de-DE');if(day!==lastDay){out.append(node('h4',day,'fmhc-audit-day'));lastDay=day}
    const row=node('details',undefined,'fmhc-audit-event fmhc-update-event'),head=node('summary'),view=entry.action==='check'?updateCheckPresentation(entry.result):null;
    const state=group.job?updateAuditGroupState(entries):null,common=group.job?updateAuditCommon(entries):{};
    const message=group.job?(state.phase?(updateJobView(state.phase).terminal?phases[state.phase]||state.phase:'Letzte belegte Phase: '+(phases[state.phase]||state.phase)):'Gesamtergebnis nicht belegt'):(view?.title||results[entry.result]||phases[entry.result]||(entry.action==='check'?'Updateprüfung fehlgeschlagen':'Updatevorgang – Details prüfen'));
    const kind=state?.kind||view?.kind||(['current','prepared','committed','succeeded'].includes(entry.result)?'success':['rolled-back','recovery-required','rolling-back'].includes(entry.result)?'warning':['started','available','staging','awaiting-confirmation','stopping','switching','starting','pending-verification'].includes(entry.result)?'neutral':'error');
    row.dataset.auditState=kind;
    const event=node('span');event.append(updateStateIcon(kind),node('span',message));const label=node('span');label.style.display='block';
    if(group.job){
     const first=new Date(entries[0].at),elapsed=t-first,versions=[...new Set(entries.filter(e=>e.version).map(e=>updateVersionLabel(e.version,e.checkpoint)))],sources=[...new Set(entries.filter(e=>e.branch||e.channel).map(updateSourceLabel))];
     label.append(node('span','Update · '+(versions.join(' / ')||'—')),node('small',(sources.join(' / ')||'Quelle unbekannt')+' · '+entries.filter(e=>e.action==='phase').length+' Phasen · '+entries.length+' Ereignisse','fmhc-update-source'));
     label.append(node('small',first.toLocaleString('de-DE')+' – '+t.toLocaleString('de-DE')+(Number.isFinite(elapsed)&&elapsed>=0?' · '+Math.round(elapsed/1000)+' s beobachtet':''),'fmhc-update-source'));
    }else label.append(node('span',titles[entry.action]||'Updatevorgang'),node('small',updateSourceLabel(entry),'fmhc-update-source'));
    head.append(node('small',t.toLocaleTimeString('de-DE')),label,event);row.append(head);
    const body=node('div',undefined,'body');
    if(group.job){
     facts(body,fields(common));
     for(const step of entries){
      const detail=node('section',undefined,'fmhc-update-audit-step');
      detail.append(node('strong',new Date(step.at).toLocaleString('de-DE')+' · '+(titles[step.action]||step.action)));
      detail.append(node('small',step.at+' · '+step.action,'fmhc-update-source'));
      const own={...step};for(const k of Object.keys(common))delete own[k];
      facts(detail,fields(own));body.append(detail);
     }
    }else facts(body,fields(entry));
    row.append(body);out.append(row);
   }
   status.textContent=auditEntries.length?rows.length+' Einträge · '+auditEntries.length+' gespeicherte Ereignisse.':'Noch keine gespeicherten Updateereignisse.';
   $('update-history-more').hidden=rows.length<=auditLimit;
  };
  const refreshAudit=async()=>{
   const epoch=++auditEpoch,status=$('update-history-status');
   try{
    const rows=await(await request('/api/update/history')).json();if(!Array.isArray(rows))throw Error('invalid history');if(epoch!==auditEpoch)return;
    auditEntries=rows;drawAudit();$('update-history-refresh').hidden=true;
    const last=rows.slice().reverse().find(e=>e.action==='check');if(last&&$('update-last-check').textContent==='Letzte Prüfung: —')$('update-last-check').textContent='Letzte Prüfung: '+new Date(last.at).toLocaleString('de-DE');
    $('update-history-export').disabled=false;return true;
   }catch(e){if(epoch!==auditEpoch)return;status.textContent='Updateverlauf derzeit nicht verfügbar.';$('update-history-refresh').hidden=false;$('update-history-export').disabled=true;auditEntries=null;return false}
  };
  $('update-history-refresh').onclick=refreshAudit;
  $('update-history-more').onclick=()=>{auditLimit+=10;drawAudit()};
  $('update-history-panel').ontoggle=()=>{if($('update-history-panel').open)refreshAudit()};
  $('update-history-export').onclick=async()=>{try{const current=await(await request('/api/update/status')).json();job=current.phase==='idle'?null:current}catch{$('update-history-status').textContent='Aktueller Updatezustand nicht verfügbar.';return}if(!await refreshAudit()||!auditEntries)return;const url=URL.createObjectURL(new Blob([JSON.stringify({entries:auditEntries,job:job?{phase:job.phase,version:job.version,checkpoint:job.checkpoint}:null},null,2)],{type:'application/json'})),a=node('a');a.href=url;a.download='fmhc-update-diagnose.json';document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000)};
  const refreshJob=async()=>{try{job=await(await request('/api/update/status')).json();if(job.phase==='idle')job=null;if(!busy&&!$('update-status').dataset.state&&job&&['committed','rolled-back','failed','recovery-required'].includes(job.phase))$('update-status').textContent=phases[job.phase];return job}catch{return null}};
  install.onclick=async()=>{
   if(busy||!candidate)return;const selected=candidate;
   if(!await fmhcConfirm('Software-Update bestätigen',dashboardBuild.version+' → '+selected.version+' · '+selected.branch,'Monitoring und Dienst werden kurz unterbrochen. Danach ist eine erneute Anmeldung erforderlich.','Update ausführen',true))return;
   if(candidate!==selected||busy)return;
   busy=true;install.disabled=branch.disabled=updateCheck.disabled=true;
   const dialog=node('dialog',undefined,'mesh2-reconnect-modal fmhc-confirm'),head=node('div',undefined,'mesh2-reconnect-head'),body=node('div',undefined,'mesh2-reconnect-body'),footer=node('div',undefined,'mesh2-reconnect-footer'),close=node('button','Schließen','secondary');
   head.append(node('h3','Software-Update'));body.append(node('p',dashboardBuild.version+' → '+selected.version+' · '+selected.branch));
   const labels=['Paket herunterladen','Integrität prüfen','Monitoring beenden','Dienst herunterfahren','Neue Version installieren','Dienst starten','Weboberfläche wieder verbinden'];
   const list=node('ol',undefined,'fmhc-update-steps'),rows=labels.map(label=>{const x=node('li',label);list.append(x);return x});
   const feedback=node('p','Update wird vorbereitet …','muted');feedback.setAttribute('role','status');body.append(list,feedback);close.disabled=true;footer.append(close);dialog.append(head,body,footer);document.body.append(dialog);dialog.showModal();dialog.oncancel=e=>e.preventDefault();
   const finish=message=>{feedback.textContent=message;close.disabled=false;close.onclick=()=>{rememberUpdateJob('');dialog.close();dialog.remove();busy=false;branch.disabled=updateCheck.disabled=false;resetUpdate();refreshJob();refreshAudit()}};
   const show=(phase)=>{const index=updateStepIndex(phase);if(index<0)return;rows.forEach((row,i)=>row.dataset.state=i<index?'done':i===index?'active':'pending');feedback.textContent=labels[index]+' …'};
   rememberUpdateJob(selected.version);
   const {version,...payload}=selected;
   try{await request('/api/update/execute','POST',{confirmed:true,...payload})}catch(e){finish('Update konnte nicht gestartet werden: '+e.message);return}
   
   for(let i=0;i<600;i++){
    await new Promise(r=>setTimeout(r,1500));
    try{
     const response=await fetch('/api/update/progress',{headers:{'X-FMHC-Token':token},cache:'no-store',credentials:'same-origin',signal:AbortSignal.timeout(2500)});
     if(response.status===401||response.status===403){feedback.textContent='Dienst antwortet wieder. Bitte anmelden, um das tatsächliche Updateergebnis zu prüfen.';close.textContent='Zur Anmeldung';close.disabled=false;close.onclick=()=>location.replace('/');return}
     if(!response.ok)throw Error('offline');
     const p=await response.json();

     if(p.phase==='failed'){const t=await refreshJob();finish(t&&t.version===selected.version&&updateJobView(t.phase).terminal?phases[t.phase]:'Update fehlgeschlagen: '+updateReasonText(p.reason));return}
     show(p.phase);
     if(p.phase==='stopping'||p.phase==='idle'){const t=await refreshJob();if(t&&t.version===selected.version){show(t.phase);if(t.phase==='committed'){rememberUpdateJob('');location.replace('/');return}if(['failed','rolled-back','recovery-required'].includes(t.phase)){finish(phases[t.phase]);return}}}
    }catch{feedback.textContent='Dienst vorübergehend nicht erreichbar. Warte auf Wiederverbindung …';rows.forEach(row=>{if(row.dataset.state==='active')row.dataset.state='pending'})}
   }
   finish('Der Dienst konnte noch nicht erreicht werden. Bitte Status prüfen; das Update nicht erneut ausführen.');
  };
  if(mode.update_supported===true){refreshJob().then(()=>loadBranches()).then(()=>{if(job){$('update-status').textContent=phases[job.phase]||'Updatezustand unbekannt.';if(job.branch&&Array.from(branch.options).some(o=>o.value===job.branch))branch.value=job.branch}});refreshAudit();const resume=async()=>{if(busy)return;const t=await refreshJob();if(t&&updateJobView(t.phase).active)setTimeout(resume,2000);else if(t&&updateJobView(t.phase).terminal){rememberUpdateJob('');refreshAudit()}};setTimeout(resume,2000)}

 }

 const restart=$('service-restart'),restartStatus=$('service-restart-status'),restartControls=$('service-restart-controls');
 if(restart&&restartStatus&&restartControls){
  restartControls.hidden=mode.service_restart!==true;
  restart.onclick=async()=>{
   if(restart.disabled)return;restart.disabled=true;
   if(!await fmhcConfirm('FMHC-Dienst neu starten?','Möchtest du den FMHC-Dienst neu starten?','Monitoring wird unterbrochen. Nach dem Neustart ist eine erneute Anmeldung erforderlich. Anschließend wird die Historie vollständig validiert.','Neu starten',true)){restart.disabled=false;return}
   try{
    const v=await(await request('/api/service/restart','POST',{confirmed:true})).json();
    if(v.restart_requested!==true)throw Error('Keine eindeutige Anforderung.');
    stopped=true;restartStatus.textContent='Neustart angefordert. Warte auf den Webserver …';
    // No repeat restart requests. Wait for old process to disappear, then
    // test reachability with bounded backoff and return to normal login.
    let unavailable=false;
    for(let i=0;i<30;i++){
     await new Promise(resolve=>setTimeout(resolve,Math.min(10000,1500+i*500)));
     try{
      const response=await fetch('/api/session',{cache:'no-store',credentials:'same-origin',signal:AbortSignal.timeout(3500)});
      if(response.status===401||response.status===403||unavailable&&response.ok){location.replace('/');return}
     }catch{unavailable=true}
    }
    restartStatus.textContent='Wiederverbindung nicht bestätigt. Bitte Serverstatus prüfen und Seite neu laden.';
   }catch(e){restart.disabled=false;restartStatus.textContent='Neustart nicht bestätigt. Kritische Arbeit oder ein Monitoringabruf läuft möglicherweise noch. '+e.message}
  };
 }
 settingsFacts(status,[['Netzwerkzugriff',mode.localhost_only===true?'Nur lokal':mode.localhost_only===false?'LAN':'—'],['Protokoll',mode.https===true?'HTTPS':mode.https===false?'HTTP':'—'],['Authentifizierung',mode.localhost_only===false?'Administratorpasswort':mode.localhost_only===true?'Lokaler Zugriff':'—'],['Serverbindung',mode.bind],['Firewall',mode.firewall==='not_needed'?'Nicht erforderlich':mode.firewall==='manual_not_verified'?'Manuell · nicht geprüft':'Nicht bestätigt']]);
 const addresses=[...new Set([...(mode.lan_urls||[]),mode.url].filter(v=>typeof v==='string'&&v.trim()))];
 url.replaceChildren();const single=$('server-url-single');single.hidden=addresses.length>1;single.textContent=addresses[0]||'Keine Zugriffsadresse verfügbar';url.hidden=addresses.length<=1;copy.disabled=!addresses.length;
 for(const address of addresses){const option=document.createElement('option');option.value=address;option.textContent=address;url.appendChild(option)}
 if(addresses.length===1)url.value=addresses[0];
 copy.onclick=async()=>{if(!addresses.length)return;try{if(!navigator.clipboard||!navigator.clipboard.writeText)throw Error('copy');await navigator.clipboard.writeText(url.value);feedback.textContent='Adresse kopiert.'}catch(e){feedback.textContent=url.value}};
}
function renderBuildVersion(version){
 const el=$('build-version');
 const known=typeof version==='string'&&/^\d+\.\d+\.\d+$/.test(version);
 el.textContent=known?'v'+version:version==='dev'?'dev':'';
 el.hidden=!el.textContent;
 el.title=known?'Build-Version '+version:version==='dev'?'Entwicklungsbuild':'';
}
let dashboardBuild={},manualPending=false;
let clientSnapshot=null,clientRevision='',clientPending=false,clientChoice=null;
let watchData=null,watchPending=false,watchDraftKey='',watchSavedChoice=null;
let watchRemoval=null;
let watchDraftRevision='',watchDraftScope='',watchDraftDirty=false,watchDraftConflict=false,watchDialogMode=false;
let watchAPOptionsKey='',watchAPOptionsSignature='';
let networkWatchDraft=null,networkWatchLatest=null;
let watchNewChoice=null,watchAddState='idle',watchAddError='',watchAddKey='',watchReturnFocus=null;
let monitorPreferences=null,monitorPreferencesPending=false;
let ad01ID='',ad01Result=null,ad01Pending=false,ad01CancelPending=false;
const monitorActive=()=>monitorState?.active===true;
// Browser-local time display only; never starts a measurement or redraws SVG.
function mapTimeSpan(seconds){
 const s=Math.max(0,Math.floor(seconds)),days=Math.floor(s/86400),hours=Math.floor(s%86400/3600),minutes=Math.floor(s%3600/60),rest=s%60;
 if(days)return days+' T. '+hours+' Std.';
 if(hours)return hours+' Std. '+minutes+' Min.';
 return minutes?minutes+' Min. '+rest+' Sek.':rest+' Sek.';
}
function updateMapTiming(now=Date.now()){
 let age=mapAcquiredAt===null?'Noch kein Abruf':'Zeit nicht verifizierbar';
 if(Number.isFinite(mapAcquiredAt)&&mapAcquiredAt<=now){
  const seconds=Math.floor((now-mapAcquiredAt)/1000),minutes=Math.floor(seconds/60);
  age=seconds<10?'gerade eben':seconds<60?'< 1 Min.':minutes===1?'vor 1 Minute':'vor '+minutes+' Minuten';
 }
 let next='—',progress=null;
 if(monitorState?.active){
  const phase=monitorState.phase,at=Date.parse(monitorState.next_at||'');
  if(['reconnect_queued','reconnecting'].includes(phase))next='Pausiert';
  else if(phase==='stopping')next='—';
  else if(monitorState.reason==='history_validation_capacity')next='Wartet · Historie';
  else if(['starting','collecting','probing'].includes(phase))next='Läuft …';
  else if(phase==='waiting'&&Number.isFinite(at)){
   next=at>now?'in '+mapTimeSpan(Math.ceil((at-now)/1000)):'Fällig';
   const finished=Date.parse(monitorState.last_finished_at||'');
   if(Number.isFinite(finished)&&finished<at&&now>=finished)progress=Math.max(0,Math.min(100,(now-finished)/(at-finished)*100));
  }
 }
 const last=$('mesh2-last-read'),upcoming=$('mesh2-next-read');
 if(last.textContent!==age)last.textContent=age;
 if(upcoming.textContent!==next)upcoming.textContent=next;
 const bar=$('mesh2-cycle-progress');
 bar.hidden=progress===null;
 if(progress!==null)bar.value=progress;
 last.title=Number.isFinite(mapAcquiredAt)?new Date(mapAcquiredAt).toLocaleString('de-DE'):'Kein verifizierter Snapshot';
 upcoming.title=monitorState?.active&&monitorState.phase==='waiting'&&Number.isFinite(Date.parse(monitorState.next_at||''))?new Date(monitorState.next_at).toLocaleString('de-DE'):'';
}
function monitorPreferencesDirty(){
 const v=monitorPreferences;if(v?.state!=='ready')return false;
 return Number($('monitor-interval').value)!==v.interval_minutes||$('monitor-probe').checked!==(v.probe===true)||$('monitor-peer-reads').checked!==(v.peer_reads===true)||Number($('monitor-peer-every').value)!==(v.peer_every||1)||Number($('monitor-peer-workers').value)!==(v.peer_workers||(v.parallel_lists===false?1:2))||Number($('monitor-peer-budget').value)!==(v.peer_budget_seconds||8)||Number($('monitor-peer-ops').value)!==(v.peer_max_ops||48)||$('monitor-peer-cache').checked!==(v.service_cache!==false)
}
function monitorPreferencesValid(){
 return [['monitor-interval',1,60,1],['monitor-peer-every',1,60,1],['monitor-peer-workers',1,5,1],['monitor-peer-budget',8,15,1],['monitor-peer-ops',32,96,8]].every(([id,min,max,step])=>{const n=Number($(id).value);return Number.isInteger(n)&&n>=min&&n<=max&&(n-min)%step===0})
}
function monitorToggle(){
 const busyUI=busy||startPending||monitorPending||stopped||!token;
 const canStart=!!monitorState&&!monitorActive()&&!running&&!busyUI&&historyCollectReady&&typeof managedActive==='function'&&managedActive()&&!credentialUnavailable();
 const action=$('monitor-action'),active=monitorActive(),ending=active&&monitorState.phase==='stopping';
 action.disabled=active?(busyUI||ending):!canStart;
 action.setAttribute('data-action',active?'stop':'start');
 action.classList.toggle('mesh2-monitor-stop',active);
 const label=monitorPending?(active?'Monitoring stoppt …':'Monitoring startet …'):ending?'Monitoring stoppt …':active?'Monitoring stoppen':'Monitoring starten';
 $('monitor-action-label').textContent=label;
 $('monitor-action-icon').setAttribute('d',active?'M6 6h12v12H6z':'M8 5l12 7-12 7z');
 action.setAttribute('aria-label',label);action.title=label;
 updateMapTiming();
 $('monitor-interval').disabled=!canStart;$('monitor-probe').disabled=!canStart;$('monitor-peer-reads').disabled=!canStart;for(const id of ['monitor-peer-every','monitor-peer-workers','monitor-peer-budget','monitor-peer-ops','monitor-peer-cache'])$(id).disabled=!canStart;
 for(const id of ['monitor-peer-every','monitor-peer-workers','monitor-peer-budget','monitor-peer-ops'])$(id+'-reset').disabled=!canStart;
 $('monitor-peer-reset').disabled=!canStart;
 $('monitor-preferences-save').disabled=!canStart||monitorPreferencesPending||monitorPreferences?.state!=='ready'||!monitorPreferencesDirty()||!monitorPreferencesValid();
 $('monitor-preferences-save').title=!canStart?'Monitoring zuerst stoppen':!monitorPreferencesValid()?'Ungültige Eingaben':!monitorPreferencesDirty()?'Keine Änderungen':'';
}
function renderMonitor(m){
 monitorState=m||null;
 const phase={stopped:'Gestoppt',starting:'Startet',collecting:'Mesh Master wird abgefragt',probing:'Ergänzende ICMP-Prüfung',waiting:'Wartet auf nächsten Zyklus',reconnect_queued:'Reconnect angefordert',reconnecting:'Manueller Reconnect – Monitoring pausiert',stopping:'Stop angefordert',blocked:'Angehalten'};
 const reasons={monitor_preferences_unavailable:'Autostart: Monitoring-Einstellungen nicht verfügbar',managed_stale:'Autostart: Mesh-Einrichtung fehlt oder ist nicht lesbar',monitor_master_invalid:'Autostart: Master-Konfiguration ungültig',monitor_probe_no_target:'Autostart: Kein Ziel für ergänzende ICMP-Prüfung',monitor_history_unavailable:'Autostart: Historie nicht verfügbar',stop_requested:'Vom Benutzer gestoppt',shutdown:'Anwendung wird beendet',history_unavailable:'Historie nicht verfügbar',history_validation_capacity:'Warte auf Historienvalidierung',history_write_failed:'Speichern fehlgeschlagen – Monitoring angehalten',configuration_changed:'Einrichtung geändert oder nicht lesbar – Monitoring angehalten',master_invalid:'Master-Konfiguration ungültig',master_access_blocked:'Master-Zugriff blockiert – Einrichtung prüfen, dann erneut ausdrücklich starten',run_id_unavailable:'Lauf-ID nicht verfügbar',snapshot_unavailable:'Kein vollständiger Mesh-Snapshot'};
 const fmt=t=>t?new Date(t).toLocaleString('de-DE'):'–';
 $('monitor-status').textContent=m?(phase[m.phase]||'Unbekannt')+(m.reason?' · '+(reasons[m.reason]||m.reason):'')+(m.last_error_class?' · '+m.last_error_class:''):'Monitoringstatus nicht verfügbar.';
 settingsFacts($('monitor-diagnosis-kpis'),[['Zyklen',m?.cycles],['Verfügbar',m?.available],['Datenlücken',m?.unavailable]]);
 settingsFacts($('monitor-times'),m&&m.session_id?[['Intervall',(m.interval_seconds/60)+' Min.'],['Letzter Start',fmt(m.last_started_at)],['Letztes Ende',fmt(m.last_finished_at)],['Nächster Abruf',fmt(m.next_at)],['Dauer',m.last_finished_at?(m.last_duration_ms/1000).toFixed(2)+' s':'—']]:[]);
 const session=$('monitor-session-timing');if(session){
 const start=Date.parse(m?.session_started_at);
 const span=Number.isFinite(m?.session_duration_ms)?Math.max(0,Math.floor(m.session_duration_ms/1000)):null;
 session.textContent=Number.isFinite(start)?'Seit '+new Date(start).toLocaleString('de-DE')+' · '+(span===null?'Dauer unbekannt':Math.floor(span/3600)+' h '+Math.floor(span%3600/60)+' min '+span%60+' s'):'Sitzungsbeginn unbekannt';
 }
 const stats=$('monitor-statistics-data');if(stats){
  const seconds=n=>Number.isFinite(n)?(n/1000).toLocaleString('de-DE',{minimumFractionDigits:2,maximumFractionDigits:2})+' s':'Nicht verfügbar',mib=n=>Number.isFinite(n)?(n/1024).toLocaleString('de-DE',{maximumFractionDigits:1})+' MiB':'Nicht verfügbar',percent=n=>Number.isFinite(n)?n.toLocaleString('de-DE',{maximumFractionDigits:1})+' %':'Nicht verfügbar';
  const cycles=m?.completed_cycles||0,peer=m?.last_peer,a=peer?.audit,r=m?.resources,slow=m?.slowest_regular_cycle,regular=m?.regular_duration;
  const signature=JSON.stringify(m);if(stats.fmhcSignature!==signature){stats.fmhcSignature=signature;const oldScroll=stats.scrollTop;const focusedSection=document.activeElement?.closest?.('summary')?.parentElement?.dataset?.section;const opened=new Set([...stats.querySelectorAll('details[open]')].map(e=>e.dataset.section));stats.replaceChildren();
  if(!cycles){stats.append(node('p','Noch keine abgeschlossenen Zyklen.'));}else{
   const statIcon=kind=>{const paths={check:'M5 12l4 4L19 6',clock:'M12 7v5l3 2 M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20',wifi:'M2 8a15 15 0 0 1 20 0 M5 12a10 10 0 0 1 14 0 M9 16a5 5 0 0 1 6 0 M12 20h.01',budget:'M12 8v4m0 4h.01 M12 3 2 21h20z',cpu:'M7 7h10v10H7z M9 2v5m6-5v5M9 17v5m6-5v5M2 9h5m-5 6h5m10-6h5m-5 6h5',chart:'M3 3v18h18 M7 15l4-4 4 2 5-7'};const n=dashSVG('svg',{viewBox:'0 0 24 24',width:18,height:18,fill:'none',stroke:'currentColor','stroke-width':1.7,'stroke-linecap':'round','stroke-linejoin':'round','aria-hidden':'true'});n.append(dashSVG('path',{d:paths[kind]||paths.chart}));return n};
   const grid=node('div',undefined,'fmhc-stat-grid');
   for(const [label,value,extra] of [['Verfügbarkeit',m.available+'/'+cycles,m.unavailable+' Datenlücken'],['Letzter Zyklus',seconds(m.last_duration_ms),'Ø regulär '+seconds(regular?.mean_ms)],['WLAN-Listen',a?.lists?a.lists.completed+'/'+a.lists.eligible:'—','Letzter Zyklus'],['Budgetabbrüche',m.budget_stops+'/'+m.audit_cycles,'Peer-Zyklen']]){const k=node('div'),heading=node('small',undefined,'fmhc-stat-icon-label');heading.append(statIcon(({Verfügbarkeit:'check','Letzter Zyklus':'clock','WLAN-Listen':'wifi',Budgetabbrüche:'budget'})[label]),node('span',label));k.append(heading,node('strong',value),node('small',extra));grid.append(k)}stats.append(grid);
   const fields=(root,rows)=>{for(const [k,v] of rows){const row=node('div',undefined,'fmhc-stat-row');row.append(node('span',k),node('strong',v??'Nicht verfügbar'));root.append(row)}};

   const ratio=(n,d)=>Number.isFinite(n)&&Number.isFinite(d)&&d>0?100*n/d:null;
   const meter=(root,label,value,display=percent(value))=>{const row=node('div',undefined,'fmhc-resource-meter');row.append(node('span',label),node('strong',display));if(Number.isFinite(value)&&value>=0){const bar=node('progress');bar.max=Math.max(100,value);bar.value=value;bar.setAttribute('aria-label',label);row.append(bar)}root.append(row)};
   const ramRatio=ratio(r?.system_mem_available_kib,r?.system_mem_total_kib),cacheRatio=ratio(m.cache_hits,m.cache_hits+m.cache_misses);
   const meters=node('div',undefined,'fmhc-stat-resources');stats.append(node('h4','Systemressourcen'),meters);
   meter(meters,'System-CPU',r?.system_cpu_percent);
   meter(meters,'RAM verfügbar',ramRatio,mib(r?.system_mem_available_kib)+(ramRatio==null?'':' · '+percent(ramRatio)));

   const detailsGrid=node('div',undefined,'fmhc-stat-details');stats.append(detailsGrid);let sectionParent=detailsGrid;
   const section=(id,title,rows=[])=>{const d=node('details');d.dataset.section=id;d.open=opened.has(id);const summary=node('summary'),label=node('span',undefined,'fmhc-stat-icon-label');label.append(statIcon(({peer:'wifi',collector:'chart',resources:'cpu',startup:'clock',slow:'clock',regular:'chart',all:'chart'})[id]),node('span',title));summary.append(label);d.append(summary);fields(d,rows);sectionParent.append(d);return d};
   const peerSection=section('peer','Peer-Abfragen und Budget · '+(a?a.succeeded+'/'+a.started+' · '+seconds(a.elapsed_ms):'—'));
   const kpis=(root,rows)=>{const grid=node('div',undefined,'fmhc-stat-grid fmhc-detail-kpis');for(const [label,value,icon] of rows){const item=node('div'),heading=node('small',undefined,'fmhc-stat-icon-label');heading.append(statIcon(icon),node('span',label));item.append(heading,node('strong',value??'—'));grid.append(item)}root.append(grid)};
   kpis(peerSection,[['Operationen erfolgreich / gestartet',a?a.succeeded+'/'+a.started:'—','check'],['Budgetstatus',m.last_budget_stop==='none'?'Kein Budgetabbruch':m.last_budget_stop,'budget'],['Cache-Trefferquote (Sitzung)',percent(cacheRatio),'chart']]);
   const budget=node('div',undefined,'fmhc-stat-pair');const operations=node('div'),timeBudget=node('div');budget.append(operations,timeBudget);peerSection.append(node('h4','Budgetauslastung'),budget);
   meter(operations,'Operationslimit (gestartet)',ratio(a?.started,a?.operation_limit),a?a.started+' / '+a.operation_limit+' · '+percent(ratio(a.started,a.operation_limit)):'Nicht verfügbar');
   meter(timeBudget,'Zeitbudget (effektiv)',ratio(a?.elapsed_ms,a?.effective_budget_ms),seconds(a?.elapsed_ms)+' / '+seconds(a?.effective_budget_ms)+' · '+percent(ratio(a?.elapsed_ms,a?.effective_budget_ms)));
   fields(operations,[['Rechnerischer Abstand',a?Math.max(0,a.operation_limit-a.started)+' Ops':'—']]);fields(timeBudget,[['Rechnerischer Abstand',a?seconds(Math.max(0,a.effective_budget_ms-a.elapsed_ms)):'—'],['Konfiguriertes Zeitbudget',seconds(a?.configured_budget_ms)]]);peerSection.append(node('small','Rechnerischer Abstand garantiert keine weitere Abfragemöglichkeit.'));
   const results=node('div'),workerGroup=node('div'),peerGroups=node('div',undefined,'fmhc-stat-pair');results.append(node('h4','Operationsergebnisse'));workerGroup.append(node('h4','Worker'));peerGroups.append(results,workerGroup);peerSection.append(peerGroups);fields(results,[['Fehler / abgebrochen / unklar',a?a.failed+' / '+a.aborted+' / '+a.unknown:'—'],['Cache Treffer / Nichttreffer (Sitzung)',m.cache_hits+' / '+m.cache_misses],...Object.entries(a?.lists?.not_completed_by_reason||{})]);
   const workers=node('table',undefined,'fmhc-worker-table'),head=node('tr');for(const v of ['Worker','Zuletzt','Sitzungsspitze'])head.append(node('th',v));workers.append(head);for(const [k,last,peak] of [['Primär',a?.primary_peak,m.primary_peak_workers],['WLAN-Listen',a?.list_peak,m.list_peak_workers]]){const row=node('tr');for(const v of [k,last,peak])row.append(node('td',v??'—'));workers.append(row)}workerGroup.append(workers);
   const labels={capture_mesh:'Mesh-Datenerfassung',device_description:'Gerätebeschreibung',extended_finalize:'Erweiterte Datenaufbereitung',finalization:'Abschlussverarbeitung',master_identity_validation:'Mesh-Master-Identitätsprüfung',mesh_download:'Mesh-Datenabruf',mesh_soap:'Mesh-SOAP-Abfrage',network_watch_projection:'Endgeräte-Datenaufbereitung',peer_reads:'Peer-Abfragen',service_description:'Dienstbeschreibung',connect:'Verbindungsaufbau',description:'Gerätebeschreibung',mesh_parse:'Mesh-Verarbeitung',identity:'Identität',network:'Netzwerkgeräte',peer:'Peer-Abfragen',other:'Übrige Zeit'};
   const profile=m.last_collector_profile,phases=Object.entries(profile?.phases_ms||{}).map(([k,v])=>[labels[k]||k,v]);if(Number.isFinite(profile?.other_ms)&&profile.other_ms>=0)phases.push(['Sonstige Dauer',profile.other_ms]);
   const collector=section('collector','Erfassungsphasen · '+seconds(profile?.total_ms)),maxPhase=Math.max(0,...phases.map(([,v])=>Number.isFinite(v)?v:0));
   for(const [k,v] of phases){const row=node('div',undefined,'fmhc-phase-meter');row.append(node('span',k));const bar=node('progress');bar.max=100;const part=ratio(v,maxPhase);if(Number.isFinite(part)&&part>=0)bar.value=part;else{bar.hidden=true}bar.setAttribute('aria-label',k);row.append(bar,node('strong',seconds(v)));collector.append(row)}if(phases.length)collector.append(node('small','Balken relativ zur längsten Einzelphase.'));
   const resources=section('resources','Ressourcenverbrauch · RSS '+mib(r?.process_rss_kib));
   const cpuTime=v=>Number.isFinite(v)?Math.floor(v/60000)+' Min. '+Math.floor(v/1000)%60+' Sek.':'Nicht verfügbar';
   kpis(resources,[['CPU Prozess je logischer CPU',percent(r?.process_cpu_percent),'cpu'],['Kumulierte Prozess-CPU-Zeit',cpuTime(r?.process_cpu_time_ms),'clock'],['System-RAM gesamt',mib(r?.system_mem_total_kib),'chart']]);resources.append(node('h4','Prozessspeicher (RSS)'));
   meter(resources,'RSS aktuell',ratio(r?.process_rss_kib,r?.system_mem_total_kib),mib(r?.process_rss_kib)+' · '+percent(ratio(r?.process_rss_kib,r?.system_mem_total_kib)));meter(resources,'RSS Spitze',ratio(r?.process_peak_rss_kib,r?.system_mem_total_kib),mib(r?.process_peak_rss_kib)+' · '+percent(ratio(r?.process_peak_rss_kib,r?.system_mem_total_kib)));
   const cycleTime=c=>c?new Date(c.started_at).toLocaleString('de-DE',{year:'numeric',month:'2-digit',day:'2-digit',hour:'2-digit',minute:'2-digit',second:'2-digit',timeZoneName:'short'}):'—';
   const cycle=(id,title,c,first)=>{const d=section(id,title+' · '+seconds(c?.duration_ms),[['Zeitpunkt',cycleTime(c)]]);if(!c)return;
    const values=[['Erfassung (Collector)',c.collect_ms],['Historienwartezeit',c.history_wait_ms],['Historie',c.history_ms],['Endgeräteüberwachung',c.watch_ms],['Health-Auswertung',c.health_ms],['Rest',c.other_ms]];
    const valid=Number.isFinite(c.duration_ms)&&c.duration_ms>0&&values.every(([,v])=>Number.isFinite(v)&&v>=0)&&values.reduce((n,[,v])=>n+v,0)===c.duration_ms;
    if(valid){const bar=node('div',undefined,'fmhc-cycle-bar');bar.setAttribute('role','img');bar.setAttribute('aria-label',values.map(([k,v])=>k+' '+seconds(v)).join(', '));values.forEach(([k,v],i)=>{if(!v)return;const segment=node('span');segment.setAttribute('data-phase',String(i));segment.style.flexGrow=String(v);segment.title=k+' '+seconds(v);bar.append(segment)});d.append(bar)}
    values.forEach(([k,v],i)=>{const row=node('div',undefined,'fmhc-stat-row'),name=node('span'),dot=node('i',undefined,'fmhc-phase-dot');dot.setAttribute('data-phase',String(i));name.append(dot,node('span',k));row.append(name,node('strong',seconds(v)+(valid?' · '+percent(ratio(v,c.duration_ms)):'')));d.append(row);if(i===4&&first!=null){const sub=node('div',undefined,'fmhc-stat-row fmhc-stat-sub');sub.append(node('span','Erster Health-Durchlauf (Teilmenge)'),node('strong',seconds(first)));d.append(sub)}})
   };
   const comparison=node('div',undefined,'fmhc-stat-comparison');comparison.append(node('h4','Zyklusdetails'));detailsGrid.append(comparison);sectionParent=comparison;
   cycle('startup','Startzyklus',m.startup_cycle,m.first_health_ms);cycle('slow','Langsamster regulärer Zyklus',slow);
   const durationGrid=(root,values,note)=>{const grid=node('div',undefined,'fmhc-duration-grid');['Durchschnitt','Minimum','Maximum','P95'].forEach((label,i)=>{const item=node('div');const heading=node('small',undefined,'fmhc-stat-icon-label');heading.append(statIcon(['clock','chart','chart','chart'][i]),node('span',label));item.append(heading,node('strong',seconds(values[i])));grid.append(item)});root.append(grid,node('small',note))};
   const durations=node('div',undefined,'fmhc-stat-comparison');durations.append(node('h4','Zyklusstatistik'));detailsGrid.append(durations);sectionParent=durations;
   durationGrid(section('regular','Reguläre Zyklen · '+(regular?.count??'—')),[regular?.mean_ms,regular?.min_ms,regular?.max_ms,regular?.p95_ms],'Ohne Startzyklus');
   durationGrid(section('all','Alle Zyklen · '+cycles),[Number.isFinite(m.completed_duration_ms)?m.completed_duration_ms/cycles:null,m.min_duration_ms,m.max_duration_ms,m.recent_p95_ms],'Inklusive Startzyklus');durations.append(node('small','P95: 95 % der berücksichtigten Laufzeiten liegen höchstens bei diesem Wert (begrenztes jüngstes Fenster).','fmhc-stat-method'));

  }
  if(Number.isFinite(oldScroll))stats.scrollTop=oldScroll;if(focusedSection)[...stats.querySelectorAll('details')].find(e=>e.dataset.section===focusedSection)?.querySelector('summary')?.focus({preventScroll:true});
 }}
 const p=m?.last_probe;
 $('monitor-probe-status').textContent=p?'Letzte ICMP-Prüfung · Inventarposition '+p.target_position+' · '+fmt(p.at)+' · '+p.status+' · '+p.received+'/'+p.sent+' Antworten'+(p.mean_rtt_ms!=null?' · Ø '+p.mean_rtt_ms.toFixed(2)+' ms':'')+(p.loss_percent!=null?' · '+p.loss_percent.toFixed(1)+' % Verlust':'')+' · Pfad/Identität nicht verifiziert':m?.probe_enabled?'Noch kein ergänzender ICMP-Nachweis.':'Ergänzende ICMP-Prüfung deaktiviert.';
 $('monitor-peer-status').textContent=m?.peer_reads_blocked?'Zusätzliche Peer-Abfragen für diese Sitzung ausgesetzt. Master-Monitoring läuft unabhängig weiter.'+(m.peer_blocked_reason?' ('+[m.peer_blocked_stage,m.peer_blocked_reason,m.peer_blocked_device_id].filter(Boolean).join(' · ')+')':''):m?.peer_reads_enabled?'Peer-Abfragen: alle '+(m.peer_every||1)+' Zyklen · '+(m.peer_read_state==='cadence_skip'?'Kadenzpause':(m.peer_read_state==='complete'?'Abfrage abgeschlossen':m.peer_read_state==='partial'?'Teilweise abgeschlossen':m.peer_read_state||'noch kein Ergebnis'))+' · '+(m.peer_queries||0)+' Peer-Queries / '+(m.peer_operations||0)+' Operationen.':'Zusätzliche Peer-Breitenabfragen deaktiviert.';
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
 $('extended-json').disabled=locked||!lastRun||lastRun!==currentRun||lastKind!=='extended_discovery';
 $('peer-qualification-json').disabled=locked||!lastRun||lastRun!==currentRun||lastKind!=='peer_qualification';
 $('history-export').disabled=locked||!historyReady;
 history2Toggle(manualLocked);
 $('collector-json').disabled=locked||!lastCollectorRun||lastCollectorRun!==currentRun;
 for(const n of $('targets').querySelectorAll('input,button'))n.disabled=manualLocked;
 for(const id of ['probe','vantage-target','vantage-medium','share-credentials'])$(id).disabled=manualLocked;
 for(const id of ['save-profile','load-profile','delete-profile','keep-credentials'])$(id).disabled=manualLocked||credentialUnavailable();
 for(const n of $('candidates').querySelectorAll('button'))n.disabled=manualLocked;
 if(typeof managedToggle==='function')managedToggle(manualLocked);
 aliasControlsLocked(manualLocked);
 monitorToggle();
 dashboard2.renderEditor();
 clientToggle();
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
async function request(path,method='GET',body,runID='',signal){
 const headers={'X-FMHC-Token':token};if(runID)headers['X-FMHC-Run-ID']=runID;
 // Cookie session and per-session CSRF stay on the same origin.
 const options={method,headers,cache:'no-store',credentials:'same-origin',mode:'same-origin',referrerPolicy:'same-origin'};
 if(body!==undefined){headers['Content-Type']='application/json';options.body=JSON.stringify(body)}
 if(signal)options.signal=signal;
 const r=await fetch(path,options);
 if(!r.ok){
  let message='Anfrage fehlgeschlagen (HTTP '+r.status+').';
  const reason=r.headers?.get?.('X-FMHC-Reason');
  if(reason)message+=' '+reason;
  if((reason==='AUTH_REQUIRED'||reason==='SESSION_INVALID')&&typeof location!=='undefined')location.replace('/');
  if(path==='/api/aliases/edit'){const code=(await r.text()).trim();const messages={alias_name_collision:'Dieser Alias ist bereits einem anderen Gerät zugeordnet.',alias_name_invalid:'Der Name ist ungültig (maximal 100 UTF-8-Bytes, keine Steuerzeichen).',alias_identity_unverified:'Die Geräteidentität ist nicht eindeutig belegt.',alias_stale_or_unconfirmed:'Die Zuordnung ist veraltet. Erneut abrufen und bestätigen.',alias_profile_changed:'Das verwaltete Profil hat sich geändert. Neue Mesh-Telemetrie abrufen.',alias_save_failed:'Der geschützte Alias-Speicher konnte nicht geschrieben werden.'};if(Object.hasOwn(messages,code))message=messages[code]}
  if(path==='/api/clients/watch'||path==='/api/manual-targets/edit'){const c=(await r.text()).trim(),labels={watch_scope_or_revision_changed:'Profilrevision oder Vorgang geändert. Aktuellen Stand prüfen; zwischen Monitoringzyklen speichern.',watch_identity_unqualified:'Identität, bevorzugter AP oder Erkennung nicht mehr eindeutig / aktuell. Erneut erkennen bzw. aktuellen Zyklus abwarten.',watch_save_failed:'Geschützter Profilspeicher konnte nicht geschrieben werden.',watch_readback_failed:'Speicherinhalt konnte nicht bestätigt werden. Änderungen gesperrt.',watch_not_selected:'Überwachungsprofil nicht mehr vorhanden.',watch_invalid:'Ungültige Sollvorgaben.',manual_scope_or_revision_changed:'Verbindung, Snapshot, Revision oder Vorgang geändert. Aktuellen Stand prüfen; zwischen Monitoringzyklen speichern.',manual_save_failed:'Geschützter Sollwertspeicher konnte nicht geschrieben werden.',manual_readback_failed:'Speicherinhalt konnte nicht bestätigt werden. Änderungen gesperrt.',manual_invalid:'Ungültige Sollwerte.'};if(Object.hasOwn(labels,c))message=labels[c]}
  if(path==='/api/clients/reconnect'){const c=(await r.text()).trim(),labels={reconnect_invalid:'Bestätigung oder Ziel ungültig.',reconnect_stale:'Auswahl veraltet. Neuen Abruf abwarten.',reconnect_not_eligible:'Reconnect derzeit nicht zulässig. Sperrgrund prüfen.'};if(Object.hasOwn(labels,c))message=labels[c]}
  if(path==='/api/update/verify'){const code=(await r.text()).trim();const messages={update_requires_idle_service:'Monitoring stoppen und laufende Vorgänge beenden.',update_candidate_changed_or_unavailable:'Updatequelle hat sich geändert. Erneut nach Updates suchen.',update_storage_insufficient:'Nicht genügend freier Speicher auf dem USB-Datenträger.',update_storage_unavailable:'USB-Datenträger nicht verfügbar.',update_check_busy:'Eine Updateprüfung läuft bereits.',update_package_digest_invalid:'Paketgröße oder Prüfsumme stimmt nicht.'};message=messages[code]||message}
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
function renderLinksAndRadios(ds,master=''){
 const labels=new Map(ds.map(d=>[d.id,dashLabel(ds,d.id,master)+' · '+d.id]));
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
function renderExtended(report,scope=''){
 const root=$('extended-result');root.replaceChildren();root.classList.toggle('hidden',!report);if(!report)return;
 const fields=report.fields||[],devices=report.devices||[];
 const states={reported:'Gemeldet',verified_read:'Lesend verifiziert',unknown:'Unbekannt',not_tested:'Nicht geprüft',unsupported:'Nicht unterstützt',conflicting:'Widersprüchlich',inaccessible:'Nicht zugänglich',error:'Fehler'};
 root.append(node('h3','Erweiterter Feldkatalog'),node('p','Mesh-Schema: '+(report.mesh_schema||'—')+' · '+report.mesh_state+' · '+fields.length+' Felder · '+(report.peer_queries||0)+' gezielte Peer-Abfragen'+(report.truncated?' · Fenster begrenzt':''),'muted'),node('p','Radio- und Peer-Kanalbreite sind verschiedene Messgrößen. Unterstützte Streams sind keine aktiven Streams. Peer-Speed/Signal-Rohwerte sind noch nicht skalen-/richtungsqualifiziert; Kandidaten-Präsenz ist kein Messwert. AP-Service-Eigenschaften sind keine Peer-Aushandlung. Aliase bleiben im ausdrücklich bestätigten lokalen Export. Keine Health-Bewertung.','hint'));
 root.append(table(['Status','Anzahl'],Object.entries(states).map(([k,v])=>[v,fields.filter(f=>f.state===k).length])));
 for(const d of devices){const rows=fields.filter(f=>f.device_id===d.id),details=node('details'),head=node('summary',dashLabel(devices,d.id,scope)+' · '+d.firmware+' · '+d.id+' · '+rows.length+' Felder'),body=node('div',undefined,'body');body.append(table(['Scope / Band','Feld','Status','Wert','Quelle / Grenze','Abruf (UTC)'],rows.map(f=>[[f.scope,f.band,f.scope_id,f.peer_id].filter(Boolean).join(' · '),[f.field,f.direction].filter(Boolean).join(' · '),states[f.state]||f.state,f.value?[f.value,f.unit].filter(Boolean).join(' '):'—',[f.source,f.limit].filter(Boolean).join(' · '),f.observed_at+' · '+f.duration_ms+' ms'])));details.append(head,body);root.append(details)}
}
let lastCollectorRun='',collectorRenderKey='';
function renderCollector(v,r,updateDashboard=true){
 if(updateDashboard)dashboard2.collector(v,r);
 const current=v&&r&&v.run_id===r.run_id&&r.run_kind==='mesh_telemetry';
 const key=current?JSON.stringify([v.run_id,v.state,v.peer_state,aliasLabelKey]):'none';
 lastCollectorRun=current?v.run_id:'';
 if(key===collectorRenderKey)return;collectorRenderKey=key;
 const root=$('collector-rows');root.replaceChildren();
 if(!current){$('collector-status').textContent='Noch keine erweiterten Messdaten im aktuellen Abruf.';return}
 const states={available:'Verfügbar',partial:'Teilweise verfügbar',unavailable:'Nicht verfügbar',reported:'Gemeldet',verified_read:'Lesend verifiziert',unknown:'Unbekannt',not_tested:'Nicht geprüft',conflicting:'Widersprüchlich',inaccessible:'Nicht zugänglich',error:'Fehler',unsupported:'Nicht unterstützt'};
 const peerStates={disabled:'Deaktiviert',complete:'Abfragepass abgeschlossen (keine Vollständigkeitsgarantie)',partial:'Teilweise',blocked:'Ausgesetzt',budget_exhausted:'Budget erreicht',identity_unverified:'Identität unklar',no_eligible_read:'Keine geeignete Abfrage'};
 const rows=v.rows||[],scope=v.master_id||'',label=id=>dashLabel(r.devices||[],id,scope);
 $('collector-status').textContent=(states[v.state]||v.state)+' · '+rows.filter(x=>x.state==='reported'||x.state==='verified_read').length+' / '+rows.length+' Werte · Peer: '+(peerStates[v.peer_state]||v.peer_state)+' · '+v.peer_queries+' Peer-Abfragen · '+v.operations+' logische Operationen'+(v.truncated?' · Fenster begrenzt':'')+(v.reason?' · '+v.reason:'');
 const metric=x=>x.metric==='peer_channel_width'?'Peer-Kanalbreite':x.metric==='radio_channel_width'?'Radio-Kanalbreite':x.metric==='max_data_rate_tx'?'Max. PHY TX (Node 1 → 2)':x.metric==='max_data_rate_rx'?'Max. PHY RX (Node 2 → 1)':x.metric.startsWith('supported_streams_at_')?'Unterstützte Streams bei '+x.metric.slice(21).replaceAll('_',' '):x.metric;
 const value=x=>x.value?(x.unit==='kbit/s'?String(Number(x.value)/1000)+' Mbit/s':x.unit==='width_text'?x.value:x.value+' '+x.unit):'—';
 for(const [title,subset] of [['Peer-Breiten (Abfrageseite → Gegenstelle)',rows.filter(x=>x.scope==='peer')],['Radio-Breiten, PHY-Maximum und Stream-Fähigkeiten',rows.filter(x=>x.scope!=='peer')]]){
  const d=node('details'),head=node('summary',title+' · '+subset.length),body=node('div',undefined,'body');
  body.append(table(['Gerät / Gegenstelle','Band / Scope','Messgröße / Richtung','Status','Wert','Quelle / Grenze','Abruf (UTC)'],subset.map(x=>[label(x.device_id)+(x.peer_id?' → '+label(x.peer_id):''),x.band+' · '+x.scope+' · '+x.scope_id,metric(x)+(x.direction?' · '+x.direction:''),states[x.state]||x.state,value(x),x.source+' · '+x.reason,x.observed_at])));d.append(head,body);root.append(d)
 }
}
$('collector-json').onclick=()=>download('/api/export/collector','fmhc-collector.json');
function render(result,targetDiagnostics=[]){
 const r=result.report,ds=r.devices||[],ms=r.measurements||[];
 const master=ds.filter(d=>d.role==='master');const aliasScope=master.length===1&&master[0].id===aliasData?.master_id?master[0].id:'';
 const deviceLabel=id=>dashLabel(ds,id,aliasScope);
 $('results').classList.remove('hidden');$('exports').classList.remove('hidden');
 const targetLabels=typeof meshRunTargetLabels==='function'?meshRunTargetLabels(r.run_id,targetDiagnostics):[];
 $('result-context').textContent=(r.run_id===priorReportID?'Vorheriger Bericht (kein neuer Lauf bestätigt) · ':'Lauf · ')+r.run_id+(targetLabels.length?' · Konfigurierte Ziele (kein zusätzlicher Identitätsnachweis): '+targetLabels.join(', '):'');
 $('export-context').textContent=$('result-context').textContent;
 if(r.run_id===lastRun&&lastReportAliasKey===aliasLabelKey)return;lastRun=r.run_id;lastKind=r.run_kind;lastReportAliasKey=aliasLabelKey;
 for(const id of ['telemetry-json','telemetry-export-hint'])$(id).classList.toggle('hidden',lastKind!=='mesh_telemetry');
 $('extended-json').classList.toggle('hidden',lastKind!=='extended_discovery');
 $('peer-qualification-json').classList.toggle('hidden',lastKind!=='peer_qualification'||!result.peer_qualification);
 renderExtended(lastKind==='extended_discovery'?result.extended:null,aliasScope);
 $('run-status').textContent=r.completion_status;
 const caps=ds.flatMap(d=>d.capabilities||[]);
 $('summary').replaceChildren(stat('Mesh-Mitglieder',r.target_scope?.mesh_members||0),stat('Lesend verifiziert',caps.filter(c=>c.status==='verified_read').length),stat('Angeboten',caps.filter(c=>c.status==='advertised').length),stat('Unbekannt / Fehler',caps.filter(c=>!['verified_read','advertised'].includes(c.status)).length));
 const scope=r.target_scope||{};if(scope.mesh_snapshot_available)$('summary').append(stat('Mesh direkt geprüft',scope.directly_verified_mesh_members+' / '+scope.mesh_members));
 $('summary').append(stat('Mesh-Schema',r.mesh_schema||'—'));
 if(r.run_kind==='peer_qualification'){
  const q=result.peer_qualification;
  $('summary').append(stat('Q7-Quellenstatus',q?.state||'Nicht verfügbar'),stat('Geräteversuche',q?.devices?.length||0),stat('Diagnostische Link-Seiten',(q?.devices||[]).reduce((n,d)=>n+(d.sides?.length||0),0)),node('p','Keine qualifizierten Messwerte: ausschließlich Quellen- und Identitätsevidenz. Collector, Historie und Soll/Ist-Bewertung bleiben unverändert.','muted'));
 }
 $('result-title').textContent=r.run_kind==='peer_qualification'?'Q7 · WLAN-Stationsquellen':r.run_kind==='extended_discovery'?'Extended Capability Discovery':r.run_kind==='mesh_telemetry'?'Mesh-Master-Telemetrie':r.run_kind==='latency_test'?'Gezielte Latenzmessung':r.run_kind==='throughput_test'?'Begrenzte TCP-Durchsatzmessung':r.run_kind==='authentication_test'?'Gezielter Authentifizierungstest':'Capability-Matrix';
 $('auth-description').textContent=r.run_kind==='mesh_telemetry'?'Der Basissnapshot stammt vom Master; optionale Peer-Abfragen sind getrennte Evidenz. Authentifizierung des Basisberichts bezieht sich auf den Mesh-List-SOAP-Aufruf, nicht auf Repeater. Abrufzeit ist nicht Geräte-Messzeit.':'Die erste DeviceInfo/GetInfo-Abfrage dient als Vorprüfung. Ein erfolgreicher Zugriff ohne Challenge belegt keine Prüfung der Zugangsdaten. Nach endgültiger Ablehnung werden weitere geschützte Aufrufe übersprungen; HTTP 503 beendet weitere SOAP-Aufrufe des Ziels.';
 if(r.run_kind==='mesh_telemetry')$('summary').append(stat('Abrufdauer (s)',((new Date(r.ended_at)-new Date(r.started_at))/1000).toFixed(2)));
 const t=r.throughput;
 $('throughput-result').replaceChildren();
 if(t){
  const labels={complete:'TCP-Übertragung abgeschlossen',endpoint_disabled:'TCP-Messdienst deaktiviert',endpoint_not_advertised:'Messdienst nicht angeboten',endpoint_unsafe:'Lokaler Messport oder WAN-Status nicht sicher bestätigt',authentication_unverified:'Authentifizierung nicht verifiziert',preflight_failed:'Vorprüfung fehlgeschlagen',counter_unavailable:'Empfangszähler nicht verfügbar',transfer_incomplete:'Übertragung nicht vollständig',time_limited:'Zeitlimit erreicht (begrenzte Messung)',cancelled:'Abgebrochen'};
  $('throughput-result').append(node('p',labels[t.outcome]||t.outcome,'hint'),table(['Messgröße','Wert'],[['TCP-Bytes an Socket übergeben',t.bytes_written],['Schreibdauer (s)',t.write_seconds??'—'],['Sender-Schreibrate (Mbit/s)',typeof t.sender_kbit_s==='number'?(t.sender_kbit_s/1000).toFixed(2):'—'],['Empfänger-Zählerdifferenz (Bytes)',t.receiver_delta_bytes??'—'],['Empfänger-Messfenster (s)',t.receiver_window_seconds??'—'],['Aggregierte Empfangsrate (Mbit/s)',typeof t.receiver_aggregate_kbit_s==='number'?(t.receiver_aggregate_kbit_s/1000).toFixed(2):'—'],['Empfangsevidenz',t.receiver_evidence]]),node('p','Keine verifizierte Nutzdatenrate eines einzelnen Streams. Empfängerstatistik umfasst ggf. andere Tests und Protokoll-Overhead. Kein Nachweis der maximalen Pfadkapazität.','muted'));
 }
 $('auth-summary').replaceChildren(table(['Gerät','Authentifizierungsvorprüfung','Unterdrückte Abfragen'],ds.map(d=>[deviceLabel(d.id)+' · '+d.id,authText(d.auth_preflight),(d.capabilities||[]).filter(c=>['auth_blocked','service_unavailable'].includes(c.limits)).length])));
 renderLinksAndRadios(ds,aliasScope);
 $('devices').replaceChildren();
 for(const d of ds){
  const detail=node('details'),s=node('summary',deviceLabel(d.id)+' · '+d.role+' · '+d.reachability+' · '+d.id);
  const b=node('div',undefined,'body');b.append(node('p','Firmware: '+d.firmware+' · Parent: '+(d.parent_id?deviceLabel(d.parent_id)+' · '+d.parent_id:'—')+' · Uplink: '+d.uplink+' · Evidenz: '+d.parent_evidence,'muted'));
  const failures=[...new Set((d.capabilities||[]).map(c=>c.error_class).filter(x=>diagnosticText[x]))];for(const code of failures)b.append(node('p',diagnosticText[code]+' ('+code+')','hint'));
  b.append(node('p','Authentifizierung: '+authText(d.auth_preflight),'hint'));
  b.append(table(['Service','Action / Feld','Status','Wert','Einheit','Instanz / Grenze','Authentifizierung'],(d.capabilities||[]).map(c=>[c.service,c.action+(c.field?' / '+c.field:''),c.status,c.value??c.text??'—',c.unit||'—',[c.source,c.evidence_ref,c.direction,c.limits,c.error_class,c.peer_id,c.interface?.mode,c.interface?.band].filter(Boolean).join(' · '),c.authentication?authText(c.authentication):'—'])));detail.append(s,b);$('devices').append(detail)
 }
 $('candidates').replaceChildren();
 const masterIDs=new Set(ds.filter(d=>d.role==='master').map(d=>d.id));
 const candidates=(result.candidates||[]).filter(c=>!masterIDs.has(c.id));
 if(typeof managedActive==='function'&&managedActive()){managedCandidateRender(candidates,aliasScope)}else{
 if(candidates.length){
  const all=node('button','Alle erkannten Mesh-Geräte übernehmen','secondary');
  all.onclick=()=>{if(!running&&!busy){const count=candidates.filter(c=>addCandidate(c)).length;err(count?count+' zusätzliche Ziele übernommen. Zertifikate individuell prüfen.':'Keine weiteren eindeutigen Ziele hinzuzufügen.');toggle(false)}};
  $('candidates').append(all);
 }
 for(const c of candidates){const row=node('div',undefined,'candidate'),label=node('span',c.model+' · '+c.address+' · '+c.id),b=node('button','Zur Zielliste','secondary');b.onclick=()=>{if(!running&&!busy){if(addCandidate(c))$('targets').lastElementChild.scrollIntoView({block:'center',behavior:'smooth'});else err('Ziel bereits vorhanden oder Zielliste voll.')}};row.append(label,b);$('candidates').append(row)}
 if(!candidates.length)$('candidates').append(node('p','Keine zusätzlichen eindeutigen lokalen Kandidaten gefunden. Manuelle Ziele sind möglich.','muted'));
 }
 const modelLabels=new Map(ds.map(d=>[d.id,deviceLabel(d.id)]));
 $('attempts').replaceChildren(table(['Ziel-Nr.','Mesh-Kandidat','Versuchs-ID','Identitätsevidenz','TR-064-Beschreibung','Fehler','ICMP'],(r.target_attempts||[]).map(a=>[a.index,a.candidate_id?(modelLabels.get(a.candidate_id)||'')+' · '+a.candidate_id:'—',a.device_id,a.identity_evidence,a.tr064_status,diagnosticText[a.error_class]||a.error_class,a.probe_status])));
 const mc=r.measurement_context||{};
 $('vantage-result').textContent=mc.source_target?'Messstandort: Ziel '+mc.source_target+' · '+mc.medium+' (Nutzerangabe, kein verifizierter Paketpfad).':'Messstandort nicht angegeben.';
 toggle(running);
 const fmt=v=>typeof v==='number'?v.toFixed(2):'—';
 $('measurements').replaceChildren(table(['Gerät','Status','Versuche','Gesendet','Antworten','Timeouts','Fehler','Ø RTT (ms)','Verlust (%)','Ø Δ RTT (ms)'],ms.map(m=>[ds.some(d=>d.id===m.device_id)?deviceLabel(m.device_id)+' · '+m.device_id:m.device_id,m.status,m.attempted,m.sent,m.received,m.timeouts,m.errors,fmt(m.mean_rtt_ms),fmt(m.loss_percent),fmt(m.mean_adjacent_variation_ms)])));
 $('limits').replaceChildren(...(r.limitations||[]).map(l=>node('li',l)));
 if(typeof managedResult==='function')managedResult(result);
}
function validRunID(id){return typeof id==='string'&&/^[a-f0-9]{32}$/.test(id)}
function hideReport(){$('results').classList.add('hidden');$('exports').classList.add('hidden')}
let hiddenValidation='';
async function diagnosticChunks(ids,read,progress=()=>{}){
 const out={schema_version:1,state:'ready',requested_run_ids:ids,records:[],missing:{},limited:false,chunks:[]};
 const records=new Map(),start=performance.now(),enc=new TextEncoder();
 let bytes=16384;const retryIDs=[];
 async function chunk(group,retry){
  const left=75000-(performance.now()-start);
  if(left<=0||bytes>=8388608){
   for(const id of group)out.missing[id]=left<=0?'export_deadline':'export_byte_limit';
   out.limited=true;return
  }
  const controller=new AbortController(),timer=setTimeout(()=>controller.abort(),Math.min(11000,left));
  const began=performance.now();
  let result,reason='history_read_unavailable';
  try{result=await read(group,controller.signal)}
  catch(e){reason=controller.signal.aborted?'request_deadline':e.httpStatus?'http_'+e.httpStatus:'history_read_unavailable'}
  finally{clearTimeout(timer)}
  const ok=result?.schema_version===1&&Array.isArray(result.records);
  out.chunks.push({requested:group.length,retry,elapsed_ms:Math.round(performance.now()-began),verify_ms:result?.verify_ms,encode_ms:result?.encode_ms});
  if(ok)for(const record of result.records){
   const id=record?.batch?.snapshot?.run_id;
   if(!group.includes(id)||records.has(id))continue;
   const size=enc.encode(JSON.stringify(record)).length+1;
   if(bytes+size>8388608){out.missing[id]='export_byte_limit';out.limited=true;continue}
   bytes+=size;records.set(id,record);delete out.missing[id]
  }
  for(const id of group)if(!records.has(id)){
   const why=out.missing[id]==='export_byte_limit'?'export_byte_limit':result?.missing?.[id]||(ok?'record_missing_in_response':reason);
   out.missing[id]=why;
   if(why==='export_byte_limit')out.limited=true;
   if(!retry&&['request_deadline','history_read_unavailable','record_missing_in_response'].includes(why))retryIDs.push(id)
  }
  progress(records.size,ids.length);
 }
 if(ids.length>40)throw Error('Zu viele Historienläufe');
 for(let i=0;i<ids.length;i+=4)await chunk(ids.slice(i,i+4),false);
 for(const id of retryIDs)if(!records.has(id))await chunk([id],true);
 out.records=ids.filter(id=>records.has(id)).map(id=>records.get(id));
 if(out.records.length!==ids.length)out.state='partial';
 return out
}
function renderDashboardHistoryProgress(v1,v2){
 const el=$('mesh2-history-validation');if(!el)return;
 const stores=v1?.engine_version===3?[v1]:[v1,v2];
 const failed=stores.find(h=>h?.state==='blocked');
 const complete=stores.every(h=>h?.state==='ready'&&h.startup_id);
 const id=stores.map(h=>h?.startup_id).join('/'),key='fmhc.validation.dismissed';
 try{hiddenValidation=localStorage.getItem(key)||hiddenValidation}catch{}
 el.hidden=!failed&&(complete?hiddenValidation===id:!stores.some(h=>h?.state==='validating'));
 if(el.hidden)return;
 const signature=JSON.stringify(stores.map(h=>[h?.startup_id,h?.state,h?.error,h?.startup_total,h?.startup_validated,h?.startup_duration_ms,h?.startup_phase,h?.startup_archive_total,h?.startup_archive_validated,h?.startup_archive_ms]));
 if(el.validationSignature===signature)return;
 el.validationSignature=signature;
 el.replaceChildren();
 el.setAttribute('data-state',failed?'blocked':complete?'ready':'running');
 if(failed){el.append(node('strong','Historienvalidierung fehlgeschlagen · '+(failed.error||'Speicher gesperrt')));return}
 const sum=k=>stores.reduce((n,h)=>n+(h?.[k]||0),0);
 const total=sum('startup_total'),done=sum('startup_validated');
 const duration=ms=>{const s=Math.ceil(ms/1000);return ms<1000?ms+' ms':(s>=60?Math.floor(s/60)+' Min. ':'')+s%60+' Sek.'};
 if(complete){
  const close=node('button','×');close.type='button';close.setAttribute('aria-label','Validierungsmeldung ausblenden');
  close.onclick=()=>{hiddenValidation=id;el.hidden=true;try{localStorage.setItem(key,id)}catch{}};
  el.append(node('strong','✓ Historienvalidierung erfolgreich abgeschlossen'),node('span',done+' Datensätze geprüft · '+duration(sum('startup_duration_ms'))),close);
  setTimeout(()=>{if(el.validationSignature===signature&&!el.hidden){hiddenValidation=id;el.hidden=true;try{localStorage.setItem(key,id)}catch{}}},12000);
  return
 }
 const known=total>0&&stores.every(h=>Number.isSafeInteger(h?.startup_total)&&h.startup_total>=0);
 const phases={cold_index:'Kaltbestand wird geprüft',archive_validation:'Langzeitarchiv wird validiert',finalizing:'Validierung wird abgeschlossen'};
 const phase=stores.find(h=>h?.state==='validating'&&phases[h.startup_phase])?.startup_phase;
 const archiveTotal=sum('startup_archive_total'),archiveDone=sum('startup_archive_validated'),archiveMS=sum('startup_archive_ms');
 const archiveKnown=phase==='archive_validation'&&archiveTotal>0;
 const title=node('strong',phase?phases[phase]+(archiveKnown?' · '+Math.floor(100*archiveDone/archiveTotal)+' %':''):'Historienvalidierung läuft'+(known?' · '+Math.min(100,Math.floor(done*100/total))+' %':''));
 const icon=document.createElementNS('http://www.w3.org/2000/svg','svg');
 for(const [k,v] of Object.entries({width:20,height:20,viewBox:'0 0 24 24',fill:'none',stroke:'currentColor','aria-hidden':true}))icon.setAttribute(k,v);
 const path=document.createElementNS(icon.namespaceURI,'path');
 path.setAttribute('d','M3 5a9 3 0 1 0 18 0 9 3 0 1 0-18 0v14a9 3 0 0 0 18 0V5M3 12a9 3 0 0 0 18 0');icon.append(path);title.append(icon);
 const bar=node('progress');bar.max=100;if(known&&!phase)bar.value=Math.min(100,100*done/total);else if(archiveKnown)bar.value=100*archiveDone/archiveTotal;
 bar.setAttribute('aria-label','Historienvalidierung');
 let eta=phase?'Dauer dieser Phase ist noch nicht bekannt':'Restdauer wird ermittelt …';
 // A waiting phase has no measured rate. Do not extrapolate V1 costs to V2.
 const remaining=stores.filter(h=>h?.state==='validating'&&h.startup_total>0);
 if(!phase&&known&&remaining.length&&remaining.every(h=>h.startup_validated>=5&&h.startup_duration_ms>=1000&&h.startup_total>h.startup_validated)){
  const ms=remaining.reduce((t,h)=>t+(h.startup_total-h.startup_validated)*h.startup_duration_ms/h.startup_validated,0);
  eta='Restdauer ca. '+duration(Math.ceil(ms/1000)*1000)
 }
 if(archiveKnown){if(archiveDone>=3&&archiveMS>=1000&&archiveDone<archiveTotal)eta='Restdauer ca. '+duration(Math.ceil((archiveTotal-archiveDone)*archiveMS/archiveDone/1000)*1000);el.append(title,bar,node('span',archiveDone+' / '+archiveTotal+' Archivdateien geprüft · '+eta))}else el.append(title,bar,node('span',done+(known?' / '+total:'')+' Datensätze geprüft · '+eta))
}
function renderHistory(h){
 historyLong=!!h?.hot_limits;historyReady=h?.state==='ready';historyCollectReady=h?.state==='ready'||(h?.state==='validating'&&typeof h.append_ready==='boolean'&&!h.error);
 if(h?.state==='validating'){$('history-status').textContent='Historie wird im Hintergrund validiert … '+(h.startup_validated||0)+' / '+(h.startup_total||0)+' · '+(h.append_ready?'Neue Messungen möglich':'Warte auf Historienvalidierung');$('history-range').textContent='';return}
 if(!h){$('history-status').textContent='Lokale Historie nicht verfügbar.';$('history-range').textContent='';return}
 const states={saved:'Letzter Lauf gespeichert.',duplicate:'Lauf bereits gespeichert.',not_saved:'Letzter Lauf nicht gespeichert.',committed_with_error:'Lauf geschrieben, Speicherprüfung oder Bereinigung fehlgeschlagen.'};
 const errors={history_locked_or_unavailable:'Historie ist gesperrt oder nicht zugänglich (gegebenenfalls läuft eine zweite Instanz).',history_record_corrupt:'Beschädigte Historie erkannt. Keine vorhandenen Datensätze überschrieben.',history_schema_unsupported:'Nicht unterstützte Historienversion. Keine vorhandenen Datensätze überschrieben.',history_write_failed:'Lokaler Schreibvorgang fehlgeschlagen.',history_retention_failed:'Aufbewahrungsgrenze konnte nicht durchgesetzt werden.'};
 $('history-status').textContent=(historyReady?'Speicher bereit':'Speicher blockiert oder nicht verfügbar')+' · '+h.records+' Datensätze · '+(h.bytes/1048576).toFixed(2)+' MiB'+(h.last_write?' · '+(states[h.last_write]||h.last_write):'')+(h.error?' · '+(errors[h.error]||'Speicherfehler: '+h.error):'');
 $('history-range').textContent=h.oldest_stored_at&&h.newest_stored_at?'Gespeichert: '+new Date(h.oldest_stored_at).toLocaleString('de-DE')+' – '+new Date(h.newest_stored_at).toLocaleString('de-DE')+' · Entfernt seit Start: '+h.pruned_this_process+(h.hot_limits?' · 365 Tage Rohdaten · '+(h.cold_records||0)+' ausgelagert · 32 GiB gemeinsames Speicherbudget'+(h.cold_retention_error?' · Aufbewahrung: '+h.cold_retention_error:''):''):'Noch keine gespeicherten Läufe.';
}

let lastDashboardValidation=false;
let lastHealthRenderKey='',dashboardData=null,lastTopologyKey='',lastHistoryKey='',dashboardSelection='';
const expandedHealth=new Set();
const dashStates={unknown:'Nicht bewertbar',stale:'Veraltet',learning:'Lernphase',observed:'Keine anhaltende untere Abweichung beobachtet',watch:'Beobachtungshinweis',correlated_deviation:'Korrelierte Abweichung',not_assessed:'Nicht direkt bewertet',persistent:'Anhaltend unter Referenzgrenze',unscaled:'Anhaltend niedriger, Streuung null',trend:'Fallender Trend',single_deviation:'Einzelne Abweichung'};
const dashReasons={no_history_records:'Keine gespeicherten Messungen',history_unavailable:'Historie nicht verfügbar',history_validating:'Historie wird im Hintergrund geprüft',history_write_failed:'Speichern fehlgeschlagen',history_latest_run_mismatch:'Historie nicht dem jüngsten Lauf zugeordnet',latest_snapshot_unavailable:'Letzter Snapshot nicht verfügbar',clock_not_ordered:'Zeit nicht geordnet',acquisition_too_old:'Abruf zu alt',no_eligible_links:'Keine geeigneten Verbindungen',no_eligible_metrics:'Keine geeigneten Messreihen',incomplete_metric_evidence:'Messwerte unvollständig',insufficient_reference_samples:'Zu wenige Referenzwerte',insufficient_contiguous_samples:'Zu wenige zusammenhängende Werte',same_direction_rate_and_signal_persistent:'Rate und Signal derselben Richtung anhaltend unter Referenz',isolated_or_unscaled_observation:'Einzelmetrik oder nicht skalierbare Abweichung',no_persistent_lower_deviation_observed:'Kein anhaltender Rückgang in bewerteten Reihen',missing_or_conflicting_value:'Wert fehlt oder widersprüchlich',three_below_reference_bound:'Drei Werte unter Referenzgrenze',zero_mad_persistent_lower_values:'Referenzstreuung null; schwacher Hinweis',decreasing_recent_values:'Drei jüngste Werte steigen nicht und liegen insgesamt niedriger; letzter Wert unter Referenzmedian',latest_below_reference_bound:'Letzter Wert unter Referenzgrenze',no_persistent_lower_deviation:'Kein anhaltender unterer Rückgang',invalid_statistic:'Statistik ungültig'};
const dashBoundary={window_start:'Beginn des Historienfensters',snapshot_gap:'Datenlücke',comparison_boundary:'Neue Vergleichskette (z. B. Neustart oder Konfigurationswechsel)',topology_or_source_changed:'Topologie oder Quelle geändert',firmware_or_channel_changed:'Firmware oder Kanalkontext geändert',acquisition_gap:'Abrufabstand zu groß oder Zeit ungeordnet'};
const dashState=x=>dashStates[x]||'Nicht bewertbar';
const dashReason=x=>dashReasons[x]||'Bewertungsgrund unbekannt';
const dashBound=x=>dashBoundary[x]||'Vergleichsgrenze';
const dashNumber=v=>typeof v==='number'&&Number.isFinite(v);
const dashFmt=v=>dashNumber(v)?v.toLocaleString('de-DE',{maximumFractionDigits:3}):'—';
const dashDate=v=>v&&!Number.isNaN(Date.parse(v))?new Date(v).toLocaleString('de-DE'):'Zeit unbekannt';
const dashExactDate=v=>v&&!Number.isNaN(Date.parse(v))?String(v):'Zeit unbekannt';
const dashShort=id=>String(id||'').slice(-8)||'—';
function dashUnit(m){return m.unit==='kbit/s'?'Mbit/s':m.unit==='kHz'?'MHz':m.unit==='percent'?'%':m.unit||'—'}
function dashScale(m,v){return dashNumber(v)?(m.unit==='kbit/s'||m.unit==='kHz'?v/1000:v):null}
function dashValue(m,v){return dashFmt(dashScale(m,v))}
function dashExactValue(m,v){if(!dashNumber(v))return 'Nicht verfügbar';const converted=m.unit==='kbit/s'||m.unit==='kHz';return converted?dashValue(m,v)+' '+dashUnit(m)+' ('+String(v)+' '+m.unit+')':String(v)+' '+dashUnit(m)}
function dashMetric(m){return ({link_rate:'Linkrate',rcpi:'Empfangssignal (RCPI)',rsni:'Signal/Rausch-Abstand (RSNI)',channel_utilization:'Kanalauslastung',current_channel:'Kanal',primary_freq:'Primärfrequenz'})[m.metric]||'Messwert'}
let aliasData=null,aliasRenderKey='',aliasLabelKey='',lastReportAliasKey='',aliasPending=false;
const aliasErrors=new Map();
const aliasSourceText={local:'Lokaler Alias',device_name:'FRITZ!OS-Gerätename',device_friendly_name:'FRITZ!OS-Anzeigename',fallback:'Technische Kennung'};
const aliasEvidenceText={reported_mac:'Eindeutig gemeldete MAC-Basis',historical:'Historische Zuordnung – nicht aktuell bestätigt',unverified:'Identität nicht eindeutig',identity_conflict:'Identitätskonflikt',name_collision:'Namenskollision – bitte lokal benennen',not_present:'Nicht im letzten Snapshot – keine automatische Übertragung'};
function aliasCardKey(v,r){return v.master_id+'|'+r.id}
function aliasControlsLocked(locked){
 for(const el of $('alias-rows').querySelectorAll('input,button'))el.disabled=locked||el.aliasDisabled===true;
}
function renderAliases(v,force=false){
 aliasData=v||null;
 const previous=aliasLabelKey;
 aliasLabelKey=JSON.stringify([v?.master_id,v?.profile_revision,v?.bindings,(v?.rows||[]).map(r=>[r.id,r.model,r.name,r.source,r.qualified,r.conflict])]);
 const key=JSON.stringify(v||null);
 if(key===aliasRenderKey&&!force)return;
 aliasRenderKey=key;
 const root=$('alias-rows');root.replaceChildren();
 $('alias-status').textContent=v?.state==='blocked'?'Geschützter Namensspeicher blockiert – keine Überschreibung.':v?.state!=='ready'?'Geschützter Namensspeicher nicht verfügbar.':!v.master_id?'Zuerst eine erfolgreiche Mesh-Telemetrie abrufen.':'Lokale Zuordnungen · '+v.master_id;
 for(const r of v?.rows||[]){
  const card=node('article',undefined,'dash-device'),errorKey=aliasCardKey(v,r),feedback=node('p',aliasErrors.get(errorKey)||'','alias-error');
  feedback.setAttribute('role','alert');
  card.append(node('strong',(r.name||r.model)+' · '+(aliasSourceText[r.source]||r.source)),node('p',r.model+' · '+r.id,'dash-id'),node('p',(aliasEvidenceText[r.evidence]||r.evidence)+(r.historical?' · historisch':'')+(r.address?' · IP (Hinweis): '+r.address:''),'muted'));
  if(r.reported_name)card.append(node('p','Gemeldet: '+r.reported_name+' · '+(aliasSourceText[r.reported_source]||r.reported_source)+(r.historical?' (historisch)':'')+(r.reported_at?' · '+new Date(r.reported_at).toLocaleString('de-DE'):''),'muted'));
  if(r.conflict)card.append(node('p','Namenskonflikt mit einem anderen Gerät. Zuordnung anhand der technischen ID prüfen.','alias-error'));
  if(r.alias&&r.alias!==r.name)card.append(node('p','Reservierter lokaler Alias: '+r.alias,'muted'));
  if(r.can_edit){
   const f=field('Lokaler Alias','text','z. B. AP Büro',r.alias||r.reported_name||'');f.input.maxLength=100;f.input.aliasDisabled=!r.present&&!r.qualified;
   const actions=node('div',undefined,'actions'),save=node('button','Alias speichern','secondary'),clear=node('button','Alias entfernen','secondary');
   save.type=clear.type='button';save.aliasDisabled=f.input.aliasDisabled;clear.aliasDisabled=!r.alias;
   const saved=node('p',r.alias?'Gespeichert: '+r.alias:'Kein lokaler Alias gespeichert.','muted');
   f.input.addEventListener('input',()=>{saved.textContent=(f.input.value.trim()===(r.alias||r.reported_name||'')?(r.alias?'Gespeichert: '+r.alias:'Kein lokaler Alias gespeichert.'):'Ungespeicherter Entwurf · '+(r.alias?'Gespeichert: '+r.alias:'kein lokaler Alias'))});
   save.onclick=()=>editAlias(v,r,f.input.value.trim());clear.onclick=()=>editAlias(v,r,'');
   actions.append(save,clear);card.append(f.label,saved,actions);
  }
  card.append(feedback);root.append(card);
 }
 aliasControlsLocked(running||busy||startPending||monitorPending||monitorActive()||stopped||!token);
 if(previous!==aliasLabelKey&&typeof meshRender==='function'&&typeof managedActive==='function'&&managedActive())meshRender();
}
async function editAlias(v,r,name){
 if(aliasPending||busy||running||startPending||monitorPending||monitorActive()||stopped||!token||!r.can_edit||!aliasData||v.revision!==aliasData.revision||v.snapshot_run_id!==aliasData.snapshot_run_id)return;
 aliasPending=true;const at=++epoch,errorKey=aliasCardKey(v,r);setBusy(true);
 try{
  const result=await(await request('/api/aliases/edit','POST',{confirmed:true,revision:v.revision,snapshot_run_id:v.snapshot_run_id,master_id:v.master_id,device_id:r.id,alias:name})).json();
  if(at===epoch&&!stopped){aliasErrors.delete(errorKey);renderAliases(result,true);clientUpdateNames(result);$('alias-feedback').textContent='Lokale Zuordnung gespeichert. Mess-IDs unverändert.';renderDashboardHistory(dashboardData)}
 }catch(e){if(at===epoch&&!stopped){aliasErrors.set(errorKey,'Nicht gespeichert. '+e.message+' Der bisherige Name bleibt erhalten.');$('alias-feedback').textContent='Zuordnung nicht gespeichert.';renderAliases(aliasData,true)}}
 finally{aliasPending=false;setBusy(false)}
 if(at===epoch&&!stopped)await poll();
}
// One display-only resolver for the topology and profile editor. Exact IDs
// stay untouched; a conflicting or mismatched alias is never substituted.
function fmhcAPAlias(master,id,model){
 const rows=master&&master===aliasData?.master_id?(aliasData.rows||[]).filter(a=>a.id===id&&a.name&&!a.conflict):[];
 if(rows.length!==1)return null;
 const a=rows[0];
 return model?(a.model===model?a.name:null):(a.present&&a.qualified?a.name:null);
}
function dashLabel(ds,id,scope=''){
 const a=scope&&scope===aliasData?.master_id?(aliasData.rows||[]).find(x=>x.id===id):null;
 const d=ds.find(x=>x.id===id);
 if(!d)return (a&&!a.present&&a.name?a.name+' · '+a.model:'Gerät')+' · '+dashShort(id)+(a?.conflict?' · Namenskonflikt':'');
 const model=d.model&&d.model!=='unknown'?d.model:'Mesh-Gerät';
 const suffix=dashShort(id);
 return (a&&a.model===d.model&&a.name?a.name+' · ':'')+model+' · '+(ds.filter(x=>dashShort(x.id)===suffix).length>1?id:suffix)+(a&&a.model===d.model&&a.conflict?' · Namenskonflikt':'');
}
function dashTable(headers,rows){
 const t=table(headers,rows);t.className='scroll dash-table';return t;
}
function dashTag(state){return node('span',dashState(state),'dash-tag dash-'+(['watch','correlated_deviation','unknown','stale','learning','observed','not_assessed'].includes(state)?state:'unknown'))}
function dashLatest(p){return p?.frames?.find(f=>f.run_id===p.snapshot_run_id)}
function dashEndpoint(p,id){
 const i=p?.interfaces?.find(x=>x.id===id);
 if(!i||i.channel_context!=='valid')return 'Band/Kanal unbekannt';
 const frame=dashLatest(p),channels=(p.series||[]).filter(s=>s.metric==='current_channel'&&s.interface_ids?.includes(i.id)&&dashNumber(frame?.values?.[s.id]));
 const values=[...new Set(channels.map(s=>frame.values[s.id]))];
 return (i.band&&i.band!=='unknown'?i.band:'Band unbekannt')+' · '+(values.length===1?'Kanal '+dashFmt(values[0]):'Kanal unbekannt');
}
function dashLinkContext(p,l){
 const original=p?.links?.find(x=>x.id===l.id);
 if(!original)return l.medium||'Medium unbekannt';
 if(original.medium!=='WLAN')return original.medium||'Medium unbekannt';
 return 'WLAN · '+original.endpoints.map(e=>dashEndpoint(p,e.interface_id)).join(' ↔ ');
}
function dashSeriesLabel(p,s){
 const ds=p.devices||[];
 if(s.scope==='directed_link')return dashMetric(s)+' · '+dashLabel(ds,s.from_device_id,s.master_id)+' → '+dashLabel(ds,s.to_device_id,s.master_id)+' · '+dashLinkContext(p,{id:s.scope_id})+' · '+dashShort(s.scope_id);
 const ids=(s.device_ids||[]).map(id=>dashLabel(ds,id,s.master_id)).join(', ')||'Gerät unbekannt';
 const bands=[...new Set((s.interface_ids||[]).map(id=>dashEndpoint(p,id)))].join(' / ');
 return dashMetric(s)+' · '+ids+' · '+(bands||'Funkkontext unbekannt')+' · '+dashShort(s.scope_id);
}
function dashCoverage(l){
 const count=l.medium==='WLAN'&&l.endpoints?.length===2?[[l.endpoints[0],l.endpoints[1]],[l.endpoints[1],l.endpoints[0]]].filter(([from,to])=>!(l.metrics||[]).some(m=>m.metric==='rsni'&&m.from_device_id===from&&m.to_device_id===to&&m.state!=='unknown')).length:0;
 const cover={partial:'Familienabdeckung unvollständig',rate_and_signal_both_directions:'Rate und mindestens eine Signalmetrik je Richtung',rate_both_directions_only:'Rate beider Richtungen'};
 return (cover[l.coverage]||'Abdeckung unklar')+(count?' · '+count+' RSNI nicht verfügbar (optionale Signalmetrik; M06-Urteil unverändert)':'');
}
const dashboard2=createDashboard2({
 get:$,node,svg:dashSVG,label:dashLabel,feedback:setUIFeedback,showDashboard:()=>{if(typeof meshNav==='function')meshNav('dashboard')},shortName:(p,d)=>{
  const alias=fmhcAPAlias(p.master_id,d.id,d.model);
  return alias||((d.model&&d.model!=='unknown'?d.model:'Mesh-Gerät')+' · '+dashShort(d.id))
 },metricName:dashMetric,valueText:dashValue,unitText:dashUnit,dateText:dashDate,reasonText:dashReason,linkContext:dashLinkContext,table:dashTable,
 historyAlias:(master,id,model)=>{
  if(aliasData?.state!=='ready'||aliasData.master_id!==master)return null;
  const rows=(aliasData.rows||[]).filter(a=>a.id===id&&a.qualified===true&&!a.conflict&&(!model||a.model===model));
  return rows.length===1?{name:rows[0].name,model:rows[0].model}:null;
 },
 canRange:canReadHistoryRange,readRange:requestHistoryRange,
 readHistorical:(kind,q,signal)=>request('/api/history/'+kind,'POST',q,'',signal).then(r=>r.json()),
 readDiagnostics:async()=>await(await request('/api/export/diagnostics')).json(),
 readDiagnosticHistory:(ids,progress)=>diagnosticChunks(ids,async(run_ids,signal)=>await(await request('/api/export/diagnostic-history','POST',{run_ids},'',signal)).json(),progress),
 diagnosticClientEvidence:()=>clientSnapshot?{schema_version:clientSnapshot.schema_version,state:clientSnapshot.state,master_id:clientSnapshot.master_id,acquired_at:clientSnapshot.acquired_at,profile_revision:clientRevision,ap_names:clientSnapshot.ap_names||{},watch_aps:clientSnapshot.watch_aps||{},rows:clientSnapshot.rows.map(r=>({id:r.id,name:r.name||null,ap_id:r.ap_id||null,ap_model:r.ap_model||null,interface_id:r.interface_id||null,association_id:r.association_id||null,link_id:r.link_id||null,state:r.state,medium:r.medium,band:r.band,readiness:r.readiness||null,query_ready:r.query_ready===true,watch_eligible:r.watch_eligible===true,test_ready:r.test_ready===true,fields:(r.fields||[]).map(f=>({field:f.field,value:f.value,unit:f.unit,direction:f.direction,state:f.state,source:f.source,limit:f.limit,acquired_at:f.acquired_at})),association_checks:(r.association_checks||[]).map(c=>({check:c.check,state:c.state,reason:c.reason}))})),selected:clientSelectionProjection(clientSelected(),clientSnapshot.master_id),selected_state:clientSnapshot.selected_state,binding_state:clientSnapshot.binding_state,operations:clientSnapshot.operations,read_steps:clientSnapshot.read_steps,client_timing:clientSnapshot.client_timing}:null,
 diagnosticRuleState:()=>({rule_ui_locked:ruleUILocked(),watch_locked:watchLocked(),watch_dialog_open:!!watchDialogMode,profile_revision:meshViewSafeRevision(),manual_pending:manualPending}),
 requestReconnect:async q=>{const v=await(await request('/api/clients/reconnect','POST',q)).json();if(v.accepted!==true)throw Error('Reconnect nicht bestätigt');return v},
 dismissReconnect:async q=>{const v=await(await request('/api/clients/reconnect/dismiss','POST',q)).json();if(v.dismissed!==true||v.operation_id!==q.operation_id)throw Error('Ausblendung nicht bestätigt');return v},
 expertRange:()=>history2Result,
 canEditManual:()=>!ruleUILocked()&&!manualPending,
 manualSaving:()=>manualPending,
 canEditWatch:p=>canEditWatchProfile(p),
 canRemoveWatch:p=>canRemoveWatchProfile(p),
 editWatch:p=>openWatchEditor(p,true),
 removeWatch:p=>removeWatchProfile(p),
 addNetworkWatch:(snapshot,id)=>{
  if(ruleUILocked()||watchDialogMode||snapshot.profile_revision!==meshViewSafeRevision())return;
  const d=snapshot.rows.find(x=>x.id===id&&x.can_enroll);if(!d)return;
  const rows=snapshot.rows.flatMap(x=>x.links||[]);
  const i=rows.findIndex(x=>x.id===id&&x.watch_eligible===true);if(i<0)return;
  clientRender({schema_version:1,state:"ready",master_id:snapshot.master_id,acquired_at:snapshot.acquired_at,rows,watch_aps:snapshot.watch_aps},snapshot.profile_revision);
  $("client-select").value=String(i);clientDetail();
  networkWatchLatest=snapshot;networkWatchDraft={session:monitorState?.session_id,revision:snapshot.profile_revision,master:snapshot.master_id,id,row:rows[i]};
  openWatchEditor(null,true);if(!watchDialogMode)networkWatchDraft=null;
 },
 ruleActionsKey:()=>JSON.stringify([ruleUILocked(),watchLocked(),meshViewSafeRevision()]),
 saveManual:async q=>{
  if(ruleUILocked()||manualPending)throw Error('Sollwertänderung erst an der sicheren Zyklusgrenze möglich.');
  manualPending=true;epoch++;setBusy(true);
  try{const v=await(await request('/api/manual-targets/edit','POST',q)).json();if(v.state!=='ready')throw Error('Speicherbestätigung fehlt');dashboard2.setTargets(v,aliasData);return v}
  finally{manualPending=false;setBusy(false)}
 }
});
function renderHealth(h,p=null){
 const status=$('health-status'),details=$('health-details');
 if(!h||h.schema_version!==1){status.textContent='Health-Bewertung nicht verfügbar.';details.replaceChildren();lastHealthRenderKey='';return}
 status.textContent=dashState(h.state)+' · '+(h.mode==='active_session'?'Abgeschlossener Monitoringzyklus':'Historischer Befund, kein Live-Status')+' · '+dashReason(h.reason)+' · '+h.continuity_records+'/'+h.window_records+' zusammenhängende Abrufe'+(h.history_truncated?' · Fenster begrenzt':'')+(h.boundary?' · '+dashBound(h.boundary):'')+(h.acquired_at?' · Abruf '+dashDate(h.acquired_at)+' · Alter '+dashFmt(h.age_seconds)+' s / Budget '+dashFmt(h.max_age_seconds)+' s':'');
 const key=JSON.stringify([h.run_id,h.state,h.reason,h.mode,h.freshness,h.continuity_records,h.boundary,p?.run_id,aliasLabelKey]);
 if(key===lastHealthRenderKey)return;
 lastHealthRenderKey=key;details.replaceChildren();
 const links=h.links||[],devices=h.devices||[];
 if(!links.length&&!devices.length)return;
 for(const id of expandedHealth)if(!links.some(l=>l.id===id))expandedHealth.delete(id);
 const ds=p?.snapshot_run_id===h.run_id?p.devices||devices:devices;
 const label=id=>dashLabel(ds,id,p?.snapshot_run_id===h.run_id?p.master_id:'');
 const stats=node('div',undefined,'stats dash-stats');
 for(const [name,n] of [['Verbindungen',links.length],['Korrelierte Abweichung',links.filter(l=>l.state==='correlated_deviation').length],['Beobachtungshinweis',links.filter(l=>l.state==='watch').length],['Offen / Lernphase',links.filter(l=>l.state==='unknown'||l.state==='learning').length]]){
  const card=node('div',undefined,'stat');card.append(node('strong',n),node('span',name));stats.append(card)
 }
 details.append(stats);
 if(h.correlation)details.append(node('p','Mehrere auffällige Verbindungen. Gemeinsame Quelle oder Messpfad nicht ausgeschlossen. Keine Ursachenfeststellung.','muted'));
 const sorted=links.slice().sort((a,b)=>{const rank={correlated_deviation:0,watch:1,unknown:2,learning:3,observed:4};return (rank[a.state]??5)-(rank[b.state]??5)||a.id.localeCompare(b.id)});
 for(const l of sorted){
  const d=node('details',undefined,'dash-link'),summary=node('summary'),title=node('div',undefined,'dash-link-title');
  title.append(node('strong',l.endpoints.map(label).join(' ↔ ')),node('span',dashLinkContext(p,l),'muted'));
  summary.append(title,dashTag(l.state));d.append(summary);d.open=expandedHealth.has(l.id);d.ontoggle=()=>{if(d.open)expandedHealth.add(l.id);else expandedHealth.delete(l.id)};
  const b=node('div',undefined,'body');b.append(node('p',dashReason(l.reason)+' · '+dashCoverage(l),'muted'),node('p','Link-ID: '+l.id,'dash-id'));
  const ms=(l.metrics||[]).slice().sort((x,y)=>x.from_device_id.localeCompare(y.from_device_id)||x.metric.localeCompare(y.metric));
  if(ms.length)b.append(dashTable(['Richtung','Messreihe','Bewertung / Begründung','Referenz n','Median','MAD','Untere Grenze','Letzte Werte'],ms.map(m=>[label(m.from_device_id)+' → '+label(m.to_device_id),dashMetric(m)+' ('+dashUnit(m)+')',dashState(m.state)+' · '+dashReason(m.reason),m.baseline_samples,dashValue(m,m.median),dashValue(m,m.mad),dashValue(m,m.lower_bound),(m.recent||[]).map(v=>dashValue(m,v)).join(' / ')||'—'])));
  d.append(b);details.append(d)
 }
}
function renderDashboardTopology(p,h){
 dashboard2.render(p,h,aliasLabelKey);
 const stamp=p?.state==='ready'&&p.snapshot_run_id&&p.devices?.length?Date.parse(p.acquired_at||''):NaN;
 mapAcquiredAt=Number.isFinite(stamp)?stamp:null;updateMapTiming();
 const target=$('dashboard-topology'),status=$('dashboard-topology-status');
 if(!p||p.state!=='ready'||!p.snapshot_run_id){status.textContent='Keine verifizierte gespeicherte Topologie verfügbar.';target.replaceChildren();lastTopologyKey='';return}
 const current=p.snapshot_run_id===h?.run_id&&h.mode==='active_session'&&h.freshness==='recent_acquisition'&&h.devices?.length>0;
 status.textContent=(current?'Topologie des abgeschlossenen Monitoringzyklus':'Historische Topologie, kein Live-Status')+' · Abruf '+dashDate(p.acquired_at)+' · '+(p.devices||[]).length+' Geräte / '+(p.links||[]).length+' Verbindungen';
 const key=JSON.stringify([p.run_id,h?.state,h?.mode,h?.freshness,h?.run_id,aliasLabelKey]);
 if(key===lastTopologyKey)return;
 lastTopologyKey=key;target.replaceChildren();
 const ds=p.devices||[],links=p.links||[],healthDevices=p.snapshot_run_id===h?.run_id?h.devices||[]:[];
 const label=id=>dashLabel(ds,id,p.master_id),byID=new Map(ds.map(d=>[d.id,d])),visited=new Set();
 const root=node('ul',undefined,'dash-tree');
 function addDevice(d,parent){
  if(visited.has(d.id))return;visited.add(d.id);
  const li=node('li'),card=node('article',undefined,'dash-device'),head=node('div',undefined,'dash-device-head');
  const evidence=healthDevices.find(x=>x.id===d.id);
  head.append(node('strong',label(d.id)),dashTag(evidence?.direct_state||'unknown'));
  card.append(head,node('p',(d.role==='master'?'Mesh Master':d.parent_evidence==='inferred_unique_shortest_path'&&byID.has(d.parent_id)?'Abgeleiteter Parent: '+label(d.parent_id)+' · '+(d.uplink||'Medium unbekannt'):'Parent nicht eindeutig')+' · FRITZ!OS '+(d.firmware||'unbekannt'),'muted'));
  if(evidence?.upstream_hints?.length)card.append(node('p','Vorgelagerte Beobachtung (kein Defektvererben): '+evidence.upstream_hints.map(id=>{const l=links.find(x=>x.id===id);return l?l.endpoints.map(e=>label(e.device_id)).join(' ↔ ')+' · '+dashShort(id):dashShort(id)}).join(' / '),'dash-note'));
  const identity=node('details'),identityBody=node('div',undefined,'body');identity.append(node('summary','Identität und Evidenz'));identityBody.append(node('p','Mess-ID: '+d.id,'dash-id'),node('p','Parent-Evidenz: '+(d.parent_evidence||'unknown')+' · Abrufstatus: '+(d.reachability||'unknown'),'muted'));identity.append(identityBody);card.append(identity);li.append(card);parent.append(li);
  const children=ds.filter(x=>x.parent_id===d.id&&x.parent_evidence==='inferred_unique_shortest_path'&&!visited.has(x.id));
  if(children.length){const ul=node('ul');li.append(ul);for(const x of children)addDevice(x,ul)}
 }
 for(const d of ds.filter(x=>x.role==='master'))addDevice(d,root);
 for(const d of ds.filter(x=>!visited.has(x.id)))addDevice(d,root);
 target.append(root,node('p','Abgeleitete Parent-Ketten, keine verifizierten Paketpfade. Modellbezeichnung und ID-Suffix unterscheiden gleichartige Geräte; keine geratene Zuordnung zu Inventarnamen.','muted'));
 if(links.length){
  target.append(node('h4','Einzelne beobachtete Verbindungen'));
  target.append(dashTable(['Endpunkt A','Endpunkt B','Medium / Link-ID'],links.map(l=>[label(l.endpoints[0].device_id)+(l.medium==='WLAN'?' · '+dashEndpoint(p,l.endpoints[0].interface_id):''),label(l.endpoints[1].device_id)+(l.medium==='WLAN'?' · '+dashEndpoint(p,l.endpoints[1].interface_id):''),l.medium+' · '+l.id])));
 }
 const f=dashLatest(p),radio=(p.series||[]).filter(s=>s.metric==='channel_utilization'&&s.interface_ids?.some(id=>(p.interfaces||[]).some(i=>i.id===id)));
 if(radio.length){target.append(node('h4','Gemeldete Kanalauslastung'),node('p','Funk-/Schnittstellenzuordnung, keine Aussage zur tatsächlichen Clientlast oder Anzahl physischer Funkmodule.','muted'));
  target.append(dashTable(['Gerät','Funkkontext','Auslastung','Gruppen-ID'],radio.map(s=>[(s.device_ids||[]).map(label).join(', ')||'—',[...new Set((s.interface_ids||[]).map(id=>dashEndpoint(p,id)))].join(' / ')||'—',dashNumber(f?.values?.[s.id])?dashFmt(f.values[s.id])+' %':'Nicht verfügbar',s.scope+' · '+dashShort(s.scope_id)])));
 }
}
function dashSVG(tag,attrs){const n=document.createElementNS('http://www.w3.org/2000/svg',tag);for(const [k,v] of Object.entries(attrs))n.setAttribute(k,String(v));return n}
function renderDashboardChart(p,id){
 const chart=$('dashboard-chart'),points=$('dashboard-points');chart.replaceChildren();points.replaceChildren();
 const s=p?.series?.find(x=>x.id===id);
 if(!s){chart.append(node('p','Keine Messreihe ausgewählt oder verfügbar.','muted'));return}
 const frames=p.frames||[],values=frames.map(f=>f.available?dashScale(s,f.values?.[id]):null),finite=values.filter(dashNumber);
 const rows=frames.map((f,i)=>[i+1,dashExactDate(f.at),f.available?'Abruf':'Fehlender Snapshot',f.available?dashExactValue(s,f.values?.[id]):'Nicht verfügbar',f.boundary?dashBound(f.boundary):'—',f.run_id]);
 points.append(dashTable(['Nr.','Abruf / Laufende (UTC)','Status','Wert','Vergleichsgrenze','Run-ID'],rows));
 if(!finite.length){chart.append(node('p','Keine verifizierten Werte in diesem Fenster. Fehlende Werte werden nicht als null dargestellt.','muted'));return}
 let low=Math.min(...finite),high=Math.max(...finite);
 if(low===high){const padding=Math.max(1,Math.abs(low)*0.05);low-=padding;high+=padding}
 if(!Number.isFinite(high-low)||high<=low){chart.append(node('p','Wertebereich nicht grafisch darstellbar. Exakte Werte in der Tabelle.','muted'));return}
 const x=i=>58+(frames.length===1?305:i*610/(frames.length-1)),y=v=>170-138*(v-low)/(high-low);
 const svg=dashSVG('svg',{viewBox:'0 0 700 212',role:'img','aria-label':dashSeriesLabel(p,s)+'; '+finite.length+' von '+frames.length+' verifizierte Werte; exakte Werte in der Tabelle'});
 for(let k=0;k<=4;k++){const v=low+(high-low)*k/4,yy=y(v);svg.append(dashSVG('line',{x1:58,x2:668,y1:yy,y2:yy,class:'dash-gridline'}));const label=dashSVG('text',{x:50,y:yy+4,'text-anchor':'end',class:'dash-axis'});label.textContent=dashFmt(v);svg.append(label)}
 for(let i=0;i<frames.length;i++){
  const xx=x(i),v=values[i];
  if(frames[i].boundary&&i>0)svg.append(dashSVG('line',{x1:xx-3,x2:xx-3,y1:21,y2:175,class:'dash-boundary'}));
  if(!dashNumber(v)){svg.append(dashSVG('line',{x1:xx,x2:xx,y1:164,y2:178,class:'dash-gap'}));continue}
  if(i>0&&dashNumber(values[i-1])&&!frames[i].boundary)svg.append(dashSVG('line',{x1:x(i-1),y1:y(values[i-1]),x2:xx,y2:y(v),class:'dash-series-line'}));
  const point=dashSVG('circle',{cx:xx,cy:y(v),r:3.5,class:'dash-point'}),tip=dashSVG('title',{});tip.textContent=dashDate(frames[i].at)+' · '+dashFmt(v)+' '+dashUnit(s);point.append(tip);svg.append(point);
 }
 for(const i of [...new Set([0,Math.floor((frames.length-1)/2),frames.length-1])]){const label=dashSVG('text',{x:x(i),y:194,'text-anchor':'middle',class:'dash-axis'});label.textContent='#'+(i+1);svg.append(label)}
 chart.append(node('p',dashMetric(s)+' · '+dashUnit(s)+' · '+finite.length+'/'+frames.length+' Werte','dash-note'),svg,node('p','Gestrichelt: Vergleichsgrenze · Markierung unten: fehlender Wert. Achse: gespeicherte Abrufe in Reihenfolge.','muted'))
}
function renderDashboardHistory(p){
 const select=$('dashboard-series'),status=$('dashboard-history-status'),events=$('dashboard-events');
 if(!p||p.state!=='ready'){status.textContent='Keine gespeicherte Verlaufsansicht verfügbar.';select.replaceChildren();select.disabled=true;$('dashboard-chart').replaceChildren();$('dashboard-points').replaceChildren();events.replaceChildren();lastHistoryKey='';return}
 const fs=p.frames||[],series=p.series||[];
 status.textContent=fs.length+' gespeicherte Läufe · '+fs.filter(f=>f.available).length+' verfügbare Snapshots · '+series.length+' Messreihen'+(p.truncated?' · Historienfenster begrenzt':'')+(p.series_limited?' · Messreihenauswahl begrenzt':'')+(p.events_limited?' · Ereignisfenster begrenzt':'')+' · ausschließlich historische Abrufe';
 const historyKey=p.run_id+'|'+aliasLabelKey;
 if(lastHistoryKey===historyKey)return;
 lastHistoryKey=historyKey;select.replaceChildren();
 const sorted=series.slice().sort((a,b)=>dashSeriesLabel(p,a).localeCompare(dashSeriesLabel(p,b))||a.id.localeCompare(b.id));
 for(const s of sorted){const option=node('option',dashSeriesLabel(p,s)+' ('+dashUnit(s)+')');option.value=s.id;select.append(option)}
 select.disabled=!sorted.length;
 if(!sorted.some(s=>s.id===dashboardSelection))dashboardSelection=(sorted.find(s=>s.metric==='link_rate'&&fs.some(f=>dashNumber(f.values?.[s.id])))||sorted.find(s=>fs.some(f=>dashNumber(f.values?.[s.id])))||sorted[0])?.id||'';
 select.value=dashboardSelection;select.onchange=()=>{dashboardSelection=select.value;renderDashboardChart(p,dashboardSelection)};renderDashboardChart(p,dashboardSelection);
 const rows=[];
 const kinds={missing_from_snapshot:'Nicht im Snapshot enthalten (kein Offline-Nachweis)',observed_change:'Beobachtete Änderung',newly_observed:'Neu beobachtet',new_in_snapshot:'Neu im Snapshot'};
 for(const f of fs.slice().reverse()){
  if(!f.available)rows.push([dashExactDate(f.at),'Datenlücke',dashReason(f.reason)+' · '+(f.reason||'unknown'),f.run_id]);
  else if(f.boundary&&f.boundary!=='window_start')rows.push([dashExactDate(f.at),'Vergleichsgrenze',dashBound(f.boundary),f.run_id]);
  for(const e of f.events||[])rows.push([dashExactDate(e.at),kinds[e.kind]||e.kind,e.entity+' · '+(e.entity==='device'?dashLabel(p.devices||[],e.id,f.master_id)+' · ':'')+e.id,f.run_id]);
 }
 events.replaceChildren(node('p',rows.length?'Beobachtungen im begrenzten Historienfenster, kein Offline- oder Ursachennachweis.':'Keine Ereignisse oder Datenlücken in diesem Fenster beobachtet.','muted'));
 if(rows.length)events.append(dashTable(['Zeit (UTC)','Ereignis','Evidenz / Grund','Run-ID'],rows))
}
let displayedCycle=null,startupPreviewKey='',startupPreview=null;
function clearDashboard(){
 displayedCycle=null;dashboardData=null;startupPreviewKey='';startupPreview=null;$('mesh2-refresh-status').textContent='';renderDashboardTopology(null,null);renderDashboardHistory(null);
}
// Keep only a proven same-session completed observation, within the server's
// original freshness budget. This is display continuity, never fresh telemetry.
function retainDashboardDuringCycle(s){
 const m=s?.monitor,d=displayedCycle,p=dashboardData;
 if(!s?.running||!m?.active||!['collecting','probing'].includes(m.phase)||!d||!p||!m.session_id||m.session_id!==d.session||!validRunID(m.last_run_id)||s.run_id!==m.last_run_id||m.last_run_id===d.run||p.snapshot_run_id!==d.run||p.master_id!==d.master||m.reason||m.last_error_class)return false;
 // LastRunID points to the in-flight run; LastFinishedAt remains the last
 // completed cycle. During probing the new observation has been counted,
 // but its result has not yet been published by the server.
 if(!d.lastFinished||m.last_finished_at!==d.lastFinished||!(Date.parse(m.last_started_at)>Date.parse(d.lastFinished)))return false;
 const added=m.phase==='probing'?1:0;
 if(m.cycles!==d.cycles+added||m.available!==d.available+added||m.unavailable!==d.unavailable)return false;
 if(s.history?.state!=='ready'||['not_saved','committed_with_error'].includes(s.history.last_write))return false;
 if(s.aliases?.master_id&&s.aliases.master_id!==d.master)return false;
 if(d.profile&&m.profile_revision!==d.profile)return false;
 const age=(Date.now()-Date.parse(p.acquired_at))/1000;
 return Number.isFinite(age)&&age>=0&&Number.isFinite(d.maxAge)&&d.maxAge>0&&age<=d.maxAge;
}
async function syncDashboard(h,at,s=null){
 const pending=()=>stopped||at!==epoch||startPending||monitorPending;
 if(pending())return false;
 const m=s?.monitor,d=displayedCycle,p=dashboardData;
 if(m?.active&&['reconnect_queued','reconnecting'].includes(m.phase)&&d&&p&&m.session_id===d.session&&m.profile_revision===d.profile&&m.last_run_id===d.run&&p.snapshot_run_id===d.run&&p.master_id===d.master&&m.last_finished_at===d.lastFinished&&m.cycles===d.cycles&&m.available===d.available&&m.unavailable===d.unavailable&&s.history?.state==='ready'){
  $('mesh2-refresh-status').textContent='Reconnect läuft – Messpause. Anzeige: letzter abgeschlossener Abruf '+dashDate(p.acquired_at)+'.';
  dashboard2.batch(()=>{renderWatch(s.client_watch);dashboard2.setContext({build:dashboardBuild,monitor:m,history:s.history,history_extended:s.history_extended,network:s.network_devices})});
  return false
 }
 if(retainDashboardDuringCycle(s)){
  $('mesh2-refresh-status').textContent='Messung läuft … Anzeige: letzter abgeschlossener Abruf '+dashDate(dashboardData.acquired_at)+'.';
  dashboard2.batch(()=>{if(watchData?.rows?.some(r=>r.reconnect?.active===true)&&s.client_watch?.rows?.every(r=>!r.run_id||r.run_id===dashboardData.snapshot_run_id))renderWatch(s.client_watch);dashboard2.setContext({build:dashboardBuild,monitor:s.monitor,history:s.history,history_extended:s.history_extended,network:s.network_devices})});
  return false
 }
 const publish=(p,health)=>{
  dashboardData=p;displayedCycle=null;
  if(s?.monitor?.active&&s.monitor.phase==='waiting'&&s.running===false&&s.monitor.session_id&&s.monitor.last_finished_at&&p?.master_id&&p.snapshot_run_id===health?.run_id&&p.run_id===health.run_id&&s.monitor.last_run_id===health.run_id&&health.mode==='active_session'&&health.freshness==='recent_acquisition'){
   displayedCycle={session:s.monitor.session_id,profile:s.monitor.profile_revision,run:p.snapshot_run_id,master:p.master_id,maxAge:health.max_age_seconds,lastFinished:s.monitor.last_finished_at,cycles:s.monitor.cycles,available:s.monitor.available,unavailable:s.monitor.unavailable}
  }
  $('mesh2-refresh-status').textContent=p?'':'Keine bestätigten aktuellen Dashboard-Daten.';
  if(s)dashboard2.batch(()=>{
   renderDashboardTopology(p,health);
   renderWatch(s.client_watch);dashboard2.setTargets(s.manual_targets,s.aliases);
   dashboard2.collector(s.result?.collector,s.result?.report,s.result?.peer_diagnostics,s.result?.peer_service_audit);
   dashboard2.setContext({build:dashboardBuild,monitor:s.monitor,history:s.history,history_extended:s.history_extended,network:s.network_devices});
  });
  else renderDashboardTopology(p,health);
  renderDashboardHistory(p);
 };
 if(!h||h.schema_version!==1||!validRunID(h.run_id)){
  // The protected preview has its own lifecycle, independent of the first history run ID.
  if(m?.active&&m.session_id&&m.profile_revision&&['starting','collecting','probing','waiting'].includes(m.phase)&&!m.last_finished_at){
   const key=m.session_id+'|'+m.profile_revision;
   if(startupPreviewKey!==key){
    try{
     const v=await(await request('/api/dashboard')).json();if(pending())return false;
     startupPreview=v?.schema_version===1&&v.topology_preview?.profile_revision===m.profile_revision?{schema_version:1,state:'unavailable',topology_preview:v.topology_preview}:null;
     startupPreviewKey=key;
    }catch(e){if(pending())return false;if(e.httpStatus===401||e.httpStatus===403)throw e;}
   }
   publish(startupPreview,null);return true;
  }
  startupPreviewKey='';startupPreview=null;publish(null,null);return true;
 }
 let next=dashboardData;
 if(next?.run_id!==h.run_id||lastDashboardValidation!==(h.reason==='history_validating')){
  $('mesh2-refresh-status').textContent='Neue Dashboard-Daten werden geladen …';
  try{
   const p=await(await request('/api/dashboard')).json();
   if(pending())return false;
   next=p.schema_version===1&&p.state==='ready'&&p.run_id===h.run_id?p:null;
  }catch(e){if(pending())return false;if(e.httpStatus===401||e.httpStatus===403)throw e;$('mesh2-refresh-status').textContent='Dashboard-Abruf fehlgeschlagen – letzter Stand möglicherweise veraltet.';return false}
 }
 lastDashboardValidation=h.reason==='history_validating';
 publish(next,next?h:null);
 if(!next)$('dashboard-history-status').textContent='Historienansicht konnte nicht geladen werden.';
 return true
}


function clientAP(r){
 return clientSnapshot?.ap_names?.[r.ap_id]||((r.ap_model||'AP nicht eindeutig')+(r.ap_id?' · '+r.ap_id.slice(-6):''))
}
function clientUpdateNames(v){
 if(!clientSnapshot||v?.master_id!==clientSnapshot.master_id||v.profile_revision!==clientRevision)return;
 const choice=clientSelectionProjection(clientSelected(),clientSnapshot.master_id),names={...clientSnapshot.ap_names};
 for(const a of v.rows||[]){
  if(!clientSnapshot.rows.some(r=>r.ap_id===a.id&&r.ap_model===a.model))continue;
  if(a.qualified&&a.present&&!a.conflict&&a.name)names[a.id]=a.name;
  else if(a.conflict||a.qualified&&a.present)delete names[a.id];
 }
 if(JSON.stringify(names)!==JSON.stringify(clientSnapshot.ap_names||{})){
  clientSnapshot={...clientSnapshot,ap_names:names};clientRenderOptions(clientSnapshot,choice);clientDetail();clientToggle()
 }
}
function clientLabel(r){const name=r.name||'Endgerät';return !r.name||clientSnapshot?.rows?.filter(x=>x.name===r.name).length>1?name+' · '+r.id.slice(-6):name}
function clientSelected(){return clientSnapshot?.rows?.find((r,i)=>String(i)===$('client-select').value)||null}
function clientReadReady(r){return !!r?.query_ready&&['eligible_master','eligible_bound','eligible_fresh_pinned'].includes(r.readiness)}
function clientSelectionProjection(r,master){
 return r?{id:r.id,master_id:master,ap_id:r.ap_id||'',band:r.band,association_id:r.association_id||'',link_id:r.link_id||''}:null
}
function clientExportProjection(snap,row){
 const {ap_names,profile_revision,watch_aps,...evidence}=snap;
 return {...evidence,rows:snap.rows.map(({name,...r})=>r),view_selection:clientSelectionProjection(row,snap.master_id),coverage:'temporary_requested_snapshot_not_history'}
}
function clientClear(){
 clientSnapshot=null;clientChoice=null;clientRevision='';$('client-select').replaceChildren();$('client-detail').replaceChildren();$('client-status').textContent='Noch kein Endgeräteabruf.';
 if(!ad01Pending)ad01Clear();
}
function clientToggle(){
 const ready=typeof managedActive==='function'&&managedActive()&&!credentialUnavailable();
 // A manual snapshot is historical evidence, not live monitoring data.
 if(clientSnapshot&&(!ready||meshView.revision!==clientRevision||stopped))clientClear();
 const locked=running||busy||startPending||monitorPending||monitorActive()||clientPending||stopped||!token||!ready;
 $('client-refresh').disabled=locked;$('client-clear').disabled=clientPending||!clientSnapshot;$('client-export').disabled=locked||!clientSnapshot;
 $('client-select').disabled=locked||!clientSnapshot?.rows?.length;$('client-read').disabled=locked||!clientReadReady(clientSelected());
 ad01Toggle(locked);
 watchToggle(locked);
}
const clientFieldLabels={cur_data_rate_tx:'Aktuelle PHY-Rate',cur_data_rate_rx:'Aktuelle PHY-Rate',max_data_rate_tx:'Maximale PHY-Rate',max_data_rate_rx:'Maximale PHY-Rate',tx_rcpi:'Empfangssignal',rx_rcpi:'Empfangssignal',tx_rsni:'Signal-Rausch-Abstand',rx_rsni:'Signal-Rausch-Abstand',channel:'Funkkanal',radio_width:'Radio-Kanalbreite (AP)',peer_channel_width:'Peer-Kanalbreite',peer_speed_raw:'TR-064 Speed (Rohwert)',peer_signal_strength_raw:'TR-064 SignalStrength (Rohwert)',supported_streams_tx:'Unterstützte Sendedatenströme',supported_streams_rx:'Unterstützte Empfangsdatenströme',interface_phy_modes:'WLAN-Modi der Schnittstelle',interface_security:'Verschlüsselung der Schnittstelle',client_interface_width:'Kanalbreite der Endgeräte-Schnittstelle',negotiated_standard:'Ausgehandelter WLAN-Standard',active_streams_tx:'Aktive Sendedatenströme',active_streams_rx:'Aktive Empfangsdatenströme','11k_friendly':'802.11k – Schnittstelleneigenschaft','11v_friendly':'802.11v – Schnittstelleneigenschaft',rrm_compliant:'RRM – Schnittstelleneigenschaft',stbc:'STBC',ldpc:'LDPC',pmf:'PMF',mu_mimo:'MU-MIMO',wds:'WDS',dualband:'Dualbandfähigkeit',wmm:'WMM',peer_encryption:'Peer-Verschlüsselung',peer_traffic_bytes:'Verkehrsbytes',peer_traffic_packets:'Verkehrspakete',retransmissions:'Wiederholungen',transmission_errors:'Übertragungsfehler'};
const clientDirections={ap_to_client:'AP → Endgerät',client_to_ap:'Endgerät → AP',ap_interface:'AP-Schnittstelle',client_interface:'Endgerät-Schnittstelle',client_tx:'Endgerät TX',client_rx:'Endgerät RX'};
const clientStates={reported:'Gemeldet',reported_unqualified:'Rohwert · Semantik ungeklärt',verified_read:'Lesend verifiziert',unknown:'Unbekannt',conflicting:'Widersprüchlich',not_tested:'Nicht geprüft',observed:'Beobachtet',association_ambiguous:'Mehrdeutige Zuordnung',association_missing:'Keine verbundene Link-Instanz belegt',association_unqualified:'Zuordnung nicht belegt',interface_unqualified:'Schnittstelle nicht eindeutig'};
const clientReadStates={not_requested:'Keine ergänzende TR-064-Abfrage',verified_read:'Ausgewählte Assoziation lesend geprüft',selection_changed_or_unqualified:'Auswahl hat sich geändert oder ist nicht eindeutig',ap_not_configured_or_bound:'AP nicht eindeutig mit gespeicherter Einrichtung verbunden',ap_identity_changed:'AP-Identität nicht bestätigt',ap_read_failed:'AP-Abruf fehlgeschlagen',no_eligible_service:'Keine eindeutig passende WLAN-Schnittstelle',ambiguous_service_match:'Mehrere passende WLAN-Schnittstellen',service_inspection_incomplete:'Dienstprüfung unvollständig',association_read_failed:'Assoziationsabfrage fehlgeschlagen',association_not_authenticated:'Assoziationsstatus nicht bestätigt',budget_exhausted:'Abfragebudget erreicht',blocked:'Authentifizierungs-/Vertrauensgrenze erreicht'};
const clientRouteLabels={
 eligible_master:'Vorprüfung bestanden · Mesh Master',
 eligible_bound:'Vorprüfung bestanden · gespeicherte AP-Bindung',
 eligible_fresh_pinned:'Vorprüfung bestanden · eindeutiger gespeicherter IP-Endpunkt mit Zertifikat-Pin',
 not_applicable:'Nicht anwendbar (LAN/PLC)',
 association_not_qualified:'WLAN-Assoziation nicht eindeutig qualifiziert',
 ap_identity_store_blocked:'Geschützte Identitätsevidenz nicht lesbar oder blockiert',
 ap_binding_master_mismatch:'Gespeicherte Bindung gehört zu anderem Mesh Master',
 ap_binding_conflict:'Widersprüchliche gespeicherte AP-Identität',
 ap_address_unqualified:'Aktuelle AP-Adresse/Identität nicht eindeutig belegt',
 ap_address_changed:'Gespeicherte AP-Adresse stimmt nicht mit aktuellem Mesh überein',
 ap_target_ambiguous:'Mehrere gespeicherte AP-Endpunkte passen',
 ap_binding_missing:'Kein eindeutig passender gespeicherter AP-Endpunkt; Mesh-Einrichtung / vollständige Geräteerkennung prüfen',
 ap_https_required:'Gespeicherter AP-Endpunkt verwendet kein HTTPS',
 ap_trust_pending:'Manuelle Zertifikatsfreigabe des APs ausstehend',
 ap_pin_missing:'Gespeicherter Zertifikat-Pin fehlt (automatische Vertrauenspolicy)',
 ap_credentials_missing:'Konfigurierte AP-Zugangsdaten fehlen',
 ap_unbound_requires_pin:'Keine gespeicherte AP-Bindung und kein bestehender Zertifikat-Pin'
};
function clientRouteText(state){return clientRouteLabels[state]||'Vorprüfung nicht verfügbar'}
function clientMetricLabel(f,r){
 if(r.medium!=='WLAN'&&/^(cur|max)_data_rate_/.test(f.field))return f.field.startsWith('cur')?'Aktuelle Linkrate':'Maximale Linkrate';
 return clientFieldLabels[f.field]||f.field
}
function clientValue(f){
 if(f.state==='reported_unqualified'&&f.value==='0'&&f.unit==='kbit/s')return '0 Mbit/s (Rohwert)';
 if(!['reported','verified_read'].includes(f.state)||f.value==null||f.value==='')return '—';
 return f.unit==='kbit/s'?(Number(f.value)/1000).toLocaleString('de-DE',{maximumFractionDigits:3})+' Mbit/s':String(f.value)+(f.unit?' '+f.unit:'')
}
const clientCheckLabels={ap_mld:'AP MLD',client_mld:'Client MLD',ap_link_id:'AP Link-ID',client_link_id:'Client Link-ID',link_interfaces:'Link-Schnittstellen',channel_context:'Band und Kanal',client_node_identity:'Geräteidentität',network_context:'Netzkontext',ap_interface_identity:'AP-Schnittstellenidentität',client_interface_identity:'Client-Schnittstellenidentität',distinct_interface_identity:'Getrennte Schnittstellenidentitäten',ap_mode:'AP-Betriebsmodus',client_mode:'Client-Betriebsmodus',mlo_scope:'MLO-Kontext',single_association:'Einzelne Verbindung',connected_link:'Verbundene Link-Instanz'};
const clientReasonLabels={ap_interface_mac_absent:'AP-Schnittstellen-MAC fehlt',ap_interface_mac_duplicate:'AP-Schnittstellen-MAC mehrfach vorhanden',client_interface_mac_absent:'Client-Schnittstellen-MAC fehlt',client_interface_mac_duplicate:'Client-Schnittstellen-MAC mehrfach vorhanden',ap_mld_present:'AP meldet MLD-Kontext',ap_mld_absent:'Kein AP-MLD-Kontext gemeldet',client_mld_present:'Client meldet MLD-Kontext',client_mld_absent:'Kein Client-MLD-Kontext gemeldet',ap_link_id_present:'AP meldet Link-ID',ap_link_id_absent:'Keine AP-Link-ID gemeldet',client_link_id_present:'Client meldet Link-ID',client_link_id_absent:'Keine Client-Link-ID gemeldet',link_interfaces_unqualified:'Link-Schnittstellen nicht eindeutig',channel_context_unqualified:'Band/Kanal fehlt oder ist widersprüchlich',client_node_mac_missing_or_duplicate:'Geräte-MAC fehlt oder ist mehrfach vorhanden',guest_or_unknown_network:'Gastnetz oder unklarer Netzkontext',ap_interface_mac_missing_or_duplicate:'AP-Schnittstellen-MAC fehlt oder ist mehrfach vorhanden',client_interface_mac_missing_or_duplicate:'Client-Schnittstellen-MAC fehlt oder ist mehrfach vorhanden',same_interface_mac:'AP und Client melden dieselbe Schnittstellen-MAC',ap_mode_unqualified:'AP-Betriebsmodus nicht qualifiziert',client_mode_unqualified:'Client-Betriebsmodus nicht qualifiziert',mlo_scope_unqualified:'MLO-/Link-ID-Kontext nicht eindeutig unterstützt',multiple_or_unqualified_associations:'Mehrere oder nicht eindeutig zuordenbare Verbindungen',association_missing:'Keine verbundene Link-Instanz',association_unqualified:'Keine qualifizierte AP-Zuordnung'};
const clientStageLabels={selection:'Aktuelle Auswahl',route:'AP-Zielplanung',ap_trust_prepare:'Zertifikat nach bestehender Vertrauenspolitik vorbereiten',ap_connect:'Transport initialisieren',ap_transport_scope:'Transport-/Adressprüfung vor Zugriff',ap_address_identity:'AP-Identität aus Mesh',ap_describe:'AP-Gerätebeschreibung (GET)',ap_description_identity:'Identität aus Gerätebeschreibung',ap_verified_trust:'Vertrauensprüfung',association_reader:'Lesefunktion',wlan_service_describe:'WLAN-Dienstbeschreibung',wlan_action_contract:'WLAN-Aktionsvertrag',wlan_get_info:'WLAN GetInfo / BSSID / Kanal',wlan_service_match:'Eindeutiger WLAN-Dienst',association_read:'Assoziationsabfrage',budget:'Zeit-/Operationsbudget'};
const clientDiagnosticLabels={observed:'Beobachtet',pass:'Bestanden',blocked:'Blockiert',failed:'Fehlgeschlagen',skipped:'Übersprungen'};
const clientErrorLabels={trust_policy_applied:'Bestehende Automatikpolicy angewendet',tls_pin_mismatch:'Zertifikat-Fingerabdruck stimmt nicht überein',tls_pin_invalid:'Zertifikat-Pin ungültig',tls_untrusted_root:'Zertifikatskette nicht vertrauenswürdig',tls_hostname_mismatch:'Zertifikatsname stimmt nicht überein',tls_certificate_invalid:'Zertifikat ungültig',tls_handshake_error:'TLS-Handshake fehlgeschlagen',trust_store_failed:'Vertrauensspeicher nicht verfügbar',auth_credentials_missing:'Zugangsdaten fehlen',auth_digest_rejected:'Digest-Authentifizierung abgelehnt',auth_challenge_unsupported:'Authentifizierungsverfahren nicht unterstützt',auth_challenge_invalid:'Authentifizierungs-Challenge ungültig',auth_retry_suppressed:'Weitere Authentifizierung unterbunden',http_unauthorized:'HTTP 401 – Zugriff nicht autorisiert',http_forbidden:'HTTP 403 – Zugriff verboten',http_service_unavailable:'HTTP-Dienst nicht verfügbar',soap_not_authorized:'SOAP-Zugriff nicht autorisiert',http_redirect_denied:'HTTP-Weiterleitung gesperrt',transport_address_unqualified:'Zieladresse nicht qualifiziert',transport_trust_mode_unqualified:'Vertrauensmodus nicht qualifiziert',transport_initialized:'Transport initialisiert – noch kein Verbindungsnachweis',transport_timeout:'Transport-Zeitüberschreitung',tcp_connection_refused:'TCP-Verbindung abgelehnt',invalid_response:'Antwort ungültig oder Fehlerklasse nicht weiter bestimmt'};
function clientStepMessage(code){return code?(clientErrorLabels[code]||clientRouteLabels[code]||clientReadStates[code]||code):'—'}
function clientDetail(){
 const root=$('client-detail');root.replaceChildren();const r=clientSelected();
 const steps=clientSnapshot?.read_steps;
 if(Array.isArray(steps)&&steps.length){
  const detail=node('details'),body=node('div',undefined,'body'),q=clientSnapshot.selected_scope;
  detail.append(node('summary','Diagnose des letzten TR-064-Abrufs'+(q?.id?' · '+q.id.slice(-6):'')));
  if(clientSnapshot.selected_state!=='verified_read')detail.open=true;
  body.append(node('p','Letzte angefragte Auswahl, unabhängig von der aktuellen Geräteauswahl. Operationszahl = logische Abfrageversuche.','muted'));
  body.append(table(['Prüfstufe','Ergebnis','Ursache / Code','Operation'],steps.map(s=>[clientStageLabels[s.stage]||s.stage,clientDiagnosticLabels[s.state]||s.state,clientStepMessage(s.code)+(s.code?' ('+s.code+')':''),s.operations])));
  detail.append(body);root.append(detail);
 }
 if(!r)return;
 const manage=node('button','Mesh-Management · Gerätetests und Zertifikate','secondary');manage.type='button';manage.onclick=()=>meshNav('inventory');root.append(manage);
 root.append(node('h3',clientLabel(r)),node('p',clientAP(r)+' · '+r.medium+(r.medium==='WLAN'?' · '+(r.band==='unknown'?'Band unklar':r.band.replace('.',',')):'')+' · '+(clientStates[r.state]||r.state),'muted'));
 root.append(node('p','TR-064: '+clientRouteText(r.readiness)+(clientReadReady(r)?' · tatsächlicher Abruf noch nicht garantiert.':''),'muted'));
 root.append(node('p',ad01Ready(r)?'Endgerätetest: private Zielbindung vorqualifiziert; erneute Prüfung im Test.':'Endgerätetest blockiert: WLAN-Zuordnung oder eindeutige private IPv4-Adresse nicht qualifiziert.','muted'));
 if(Array.isArray(r.association_checks)&&r.association_checks.length){
  const d=node('details'),body=node('div',undefined,'body');d.append(node('summary','Einzelprüfungen der WLAN-Assoziation'));
  if(r.association_checks.some(c=>c.state==='blocked'))d.open=true;
  body.append(table(['Prüfung','Ergebnis','Grund'],r.association_checks.map(c=>[clientCheckLabels[c.check]||c.check,clientDiagnosticLabels[c.state]||c.state,c.reason?(clientReasonLabels[c.reason]||c.reason):'—'])));
  d.append(body);root.append(d);
 }
 const primary=['cur_data_rate_tx','cur_data_rate_rx','max_data_rate_tx','max_data_rate_rx','tx_rcpi','rx_rcpi','tx_rsni','rx_rsni','channel','radio_width','peer_channel_width'];
 const fs=Array.isArray(r.fields)?r.fields:[],facts=fs.filter(f=>primary.includes(f.field));
 if(fs.some(f=>f.limit==='repeater_uplink_zero_semantics_unqualified'))root.append(node('p','Repeater-Uplink: 0 Mbit/s ist ein gemeldeter Rohwert mit ungeklärter Semantik, kein bestätigter Kapazitäts- oder Offline-Nachweis.','muted'));
 if(!fs.length){root.append(node('p','Keine qualifizierte Verbindungstelemetrie vorhanden. Kein Offline-Nachweis.','muted'));return}
 root.append(fmhcDecorateTable(table(['Kennzahl','Richtung / Scope','Wert','Evidenz'],facts.map(f=>[clientMetricLabel(f,r),clientDirections[f.direction]||'—',clientValue(f),clientStates[f.state]||f.state])),facts.map(f=>f.field.endsWith('rcpi')?fmhcSignalField(f):undefined),2,4));
 root.append(node('p',(r.medium==='WLAN'?'PHY-Bruttoraten sind kein Nutzdatendurchsatz. Empfangswerte gelten am jeweiligen Richtungsempfänger.':'Linkraten sind kein Nutzdatendurchsatz. WLAN-Werte sind nicht anwendbar.')+' Fehlende Werte sind keine Nullwerte.','muted'));
 const extra=node('details'),body=node('div',undefined,'body');extra.append(node('summary','Technische Eigenschaften und vollständige Quellen-Evidenz'));
 body.append(fmhcDecorateTable(table(['Feld','Richtung / Scope','Wert','Status','Quelle','Abruf (UTC)','Grenze'],fs.map(f=>[clientMetricLabel(f,r),clientDirections[f.direction]||'—',clientValue(f),clientStates[f.state]||f.state,f.source,f.acquired_at,f.limit])),fs.map(f=>f.field.endsWith('rcpi')?fmhcSignalField(f):undefined),2,7));extra.append(body);root.append(extra);
}
function clientRender(v,rev,choice=null){
 if(v?.schema_version!==1||v.state!=='ready'||!Array.isArray(v.rows)||v.rows.length>512||!v.master_id||!v.acquired_at)throw Error('Keine gültige Endgeräteprojektion.');
 if(!watchDialogMode){watchSavedChoice=null;resetWatchDraft()}
 clientSnapshot=v;clientRevision=rev;clientChoice=choice;
 clientRenderOptions(v,choice);
 $('client-status').textContent=new Set(v.rows.map(r=>r.id)).size+' erkannte Endgeräte · '+v.rows.length+' Beobachtungen · Abruf '+new Date(v.acquired_at).toLocaleString('de-DE')+' · '+(clientReadStates[v.selected_state]||clientRouteText(v.selected_state))+' · '+v.operations+' Zusatzoperationen. Manuelle Momentaufnahme – kein Live- oder Offline-Nachweis.';
 clientDetail();clientToggle();
}
function clientRenderOptions(v,choice){
 const s=$('client-select');s.replaceChildren();
 const empty=node('option','Endgerät auswählen');empty.value='';s.append(empty);
 const rank=r=>!r.ap_id?2:r.ap_id===v.master_id?0:1;
 const bandRank=r=>({'2.4 GHz':0,'5 GHz':1,'6 GHz':2}[r.band]??(r.medium==='LAN'?3:4));
 const order=v.rows.map((r,i)=>({r,i})).sort((a,b)=>rank(a.r)-rank(b.r)||clientAP(a.r).localeCompare(clientAP(b.r),'de')||(a.r.ap_id||'').localeCompare(b.r.ap_id||'')||bandRank(a.r)-bandRank(b.r)||clientLabel(a.r).localeCompare(clientLabel(b.r),'de')||a.i-b.i);
 let selected='',group=null,groupKey='';
 for(const {r,i} of order){
  const key=(r.ap_id||'unknown')+'|'+r.band+'|'+r.medium;
  if(!group||groupKey!==key){group=node('optgroup');group.label=clientAP(r)+(r.ap_id?' · '+(r.band==='unknown'?r.medium:r.band.replace('.',',')):'');s.append(group);groupKey=key}
  const o=node('option',clientLabel(r)+(clientReadReady(r)?' · TR-064 bereit (Vorprüfung)':''));o.value=String(i);group.append(o);
  if(choice&&r.id===choice.id&&r.ap_id===choice.ap_id&&r.band===choice.band&&r.association_id===choice.association_id&&v.rows.filter(x=>x.id===r.id).length===1)selected=String(i)
 }
 s.value=selected;
}
async function clientLoad(selected,enrollment=false){
 if(enrollment?watchOpenLocked():clientPending||running||busy||startPending||monitorPending||monitorActive()||stopped||!token||typeof managedActive!=='function'||!managedActive())return false;
 const r=clientSelected();
 if(selected&&!clientReadReady(r))return;
 const choice=selected?{id:r.id,master_id:clientSnapshot.master_id,ap_id:r.ap_id,band:r.band,association_id:r.association_id}:null;
 const rev=meshView.revision,at=++epoch;
 clientPending=true;setBusy(true);$('client-status').textContent='Lesender Abruf läuft …';$('client-detail').replaceChildren();
 try{
  const v=await(await request('/api/clients/snapshot','POST',{confirmed:true,revision:rev,selection:choice,...(enrollment?{enrollment:true}:{})})).json();
  if(stopped||at!==epoch||meshView.revision!==rev)return false;
  if(v.profile_revision&&v.profile_revision!==rev){await meshLoad();if(stopped||at!==epoch||meshView.revision!==v.profile_revision)throw Error('Profilrevision nicht bestätigt. Bitte erneut erkennen.');}
  clientRender(v,v.profile_revision||rev,choice);return true;
 }catch(e){if(!stopped&&at===epoch){clientClear();if(e.httpStatus===409)try{await meshLoad()}catch{}$('client-status').textContent='Endgeräteabruf nicht verfügbar: '+e.message;if(enrollment)watchAddError=e.message}return false}
 finally{clientPending=false;setBusy(false)}
}
$('client-refresh').onclick=()=>clientLoad(false);
$('client-read').onclick=()=>clientLoad(true);
$('client-select').onchange=()=>{watchSavedChoice=null;resetWatchDraft();clientDetail();clientToggle()};
$('client-clear').onclick=()=>{clientClear();clientToggle()};
$('client-export').onclick=()=>{
 if(!clientSnapshot||$('client-export').disabled)return;
 // Explicitly omit local display names. Server projection has no raw
 // addresses, MACs, endpoints, credentials or opaque manufacturer objects.
 const v=clientExportProjection(clientSnapshot,clientSelected());
 const blob=new Blob([JSON.stringify(v,null,2)],{type:'application/json'});
 if(blob.size>8*1024*1024){$('client-status').textContent='Exportgrenze erreicht; keine unvollständige Datei erzeugt.';return}
 const url=URL.createObjectURL(blob),a=node('a');a.href=url;a.download='fmhc-client-evidence.json';document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000);
};


// CP7 is deliberately separate from manual discovery, AD01 and health.
const watchBands=[['watch-band-24','2.4 GHz'],['watch-band-5','5 GHz'],['watch-band-6','6 GHz'],['watch-band-lan','LAN']];
const watchPurpose={streaming:'Streaming',gaming:'Gaming',custom:'Individuell'};
const watchMatch={not_configured:'Keine Vorgabe',unknown:'Unbekannt',match:'Entspricht Vorgabe',preference_deviation:'Präferenzabweichung',requirement_deviation:'Anforderungsabweichung'};
const ruleUILocked=()=>running||busy||startPending||monitorPending||clientPending||watchPending||stopped||!token||(monitorActive()&&monitorState.phase!=='waiting');
const watchLocked=()=>ruleUILocked();
const watchOpenLocked=()=>busy||startPending||monitorPending||clientPending||watchPending||stopped||!token||credentialUnavailable()||typeof managedActive!=='function'||!managedActive()||
 (monitorActive()? !['waiting','starting','collecting','probing'].includes(monitorState.phase):running);
const watchCandidateKey=r=>JSON.stringify([clientRevision,clientSnapshot?.master_id,clientSnapshot?.acquired_at,r.id,r.ap_id,r.band,r.association_id]);
// The editor owns a stable identity; a regular inventory refresh is not a new selection.
function currentNetworkWatch(){
 const d=networkWatchDraft,n=networkWatchLatest,m=monitorState;
 if(!d||!d.session||!m?.active||m.phase!=='waiting'||m.session_id!==d.session||meshViewSafeRevision()!==d.revision||n?.state!=='ready'||n.master_id!==d.master||n.profile_revision!==d.revision||n.run_id!==m.last_run_id)return null;
 const age=Date.now()-Date.parse(n.acquired_at),rows=(n.rows||[]).filter(x=>x.id===d.id);
 return Number.isFinite(age)&&age>=0&&age<=(m.interval_seconds+75)*1000&&rows.length===1&&rows[0].can_enroll===true&&rows[0].links?.length===1&&rows[0].links[0].watch_eligible===true?n:null
}
function watchCandidateRow(){
 if(watchDialogMode&&networkWatchDraft)return networkWatchDraft.row;
 if(!watchDialogMode||!watchNewChoice)return clientSelected();
 const rows=(clientSnapshot?.rows||[]).filter(r=>watchCandidateKey(r)===watchNewChoice);
 return rows.length===1?rows[0]:null
}
const meshViewSafeRevision=()=>typeof managedActive==='function'&&managedActive()?meshView.revision||'':'';
function canEditWatchProfile(p){
 return !!p&&watchData?.state==='ready'&&!watchOpenLocked()&&typeof managedActive==='function'&&managedActive()&&p.target_id===meshView.devices?.[0]?.id&&
 (watchData.rows||[]).filter(r=>r.profile.master_id===p.master_id&&r.profile.client_id===p.client_id&&r.profile.target_id===p.target_id).length===1
}
function canRemoveWatchProfile(p){return !ruleUILocked()&&canEditWatchProfile(p)}
function resetWatchDraft(){watchAPOptionsKey='';watchAPOptionsSignature='';watchDraftKey='';watchDraftRevision='';watchDraftScope='';watchDraftDirty=false;watchDraftConflict=false}
function currentWatchCandidates(){
 if(watchData?.state!=='ready'||!clientSnapshot||clientRevision!==meshViewSafeRevision())return [];
 const age=Date.now()-Date.parse(clientSnapshot.acquired_at);
 if(!Number.isFinite(age)||age<0||age>135000)return [];
 return (clientSnapshot.rows||[]).flatMap((r,i)=>r.watch_eligible===true&&
  clientSnapshot.rows.filter(x=>x.id===r.id).length===1&&!(watchData.rows||[]).some(x=>x.profile.master_id===clientSnapshot.master_id&&x.profile.client_id===r.id)?[{r,i,key:watchCandidateKey(r)}]:[])
  .sort((a,b)=>(a.r.name||'Endgerät').localeCompare(b.r.name||'Endgerät','de',{sensitivity:'base'})||clientAP(a.r).localeCompare(clientAP(b.r),'de')||String(a.r.band).localeCompare(String(b.r.band),'de')||a.r.id.localeCompare(b.r.id))
}
function renderWatchAdd(){
 const root=$('watch-add-select'),old=root.value,rows=watchAddState==='ready'?currentWatchCandidates():[];
 const key=JSON.stringify(rows.map(({r,key})=>[key,clientLabel(r),clientAP(r)]));
 if(key!==watchAddKey){
  watchAddKey=key;root.replaceChildren();
  const empty=node('option','Endgerät auswählen');empty.value='';root.append(empty);
  for(const {r,key} of rows){const o=node('option',clientLabel(r)+' · '+clientAP(r)+' · '+(r.band==='unknown'?r.medium:r.band)+' · '+r.id.slice(-6));o.value=key;root.append(o)}
  root.value=rows.some(x=>x.key===old)?old:'';
 }
 const list=$('watch-add-list'),search=$('watch-add-search').value.trim().toLocaleLowerCase('de');
 const shown=rows.filter(({r})=>[clientLabel(r),clientAP(r),r.band,r.medium].some(x=>String(x||'').toLocaleLowerCase('de').includes(search)));
 const scroll=list.scrollTop;list.replaceChildren();
 for(const {r,key} of shown){const btn=node('button',undefined,'secondary fmhc-picker-row');btn.type='button';btn.setAttribute('aria-pressed',String(root.value===key));btn.append(node('strong',r.name||clientLabel(r)),node('small',clientAP(r)+' · '+(r.band==='unknown'?r.medium:r.band)+(rows.filter(x=>x.r.name===r.name).length>1?' · '+r.id.slice(-6):'')));btn.onclick=()=>{root.value=key;renderWatchAdd()};list.append(btn)}
 if(!shown.length)list.append(node('p',search?'Keine Treffer':'Keine qualifizierten Endgeräte','muted'));
 list.scrollTop=scroll;
 const locked=watchOpenLocked()||watchData?.state!=='ready';
 $('watch-add').disabled=locked;$('watch-add').title=locked?'Aufnahme derzeit nicht verfügbar; anderen Vorgang abschließen.':'Endgerät ausdrücklich für lokale Überwachung auswählen';
 $('watch-add-scan').disabled=locked||watchAddState==='loading';
 root.disabled=watchAddState!=='ready'||!rows.length;
 $('watch-add-continue').disabled=locked||watchAddState!=='ready'||!rows.some(x=>x.key===root.value);
 $('watch-add-status').textContent=watchAddState==='loading'?'Endgeräte werden aktualisiert … ggf. Abschluss des laufenden Monitoringzyklus abwarten.':watchAddState==='error'?'Endgeräteabruf fehlgeschlagen: '+(watchAddError||'Kein bestätigter aktueller Abruf.'):rows.length?shown.length+' von '+rows.length+' eindeutig zugeordneten Endgeräten.':'Keine aktuellen zulässigen Endgeräte.';
}
async function refreshWatchCandidates(){
 if(watchOpenLocked()||watchData?.state!=='ready')return;
 watchAddState='loading';watchAddError='';renderWatchAdd();
 const ok=await clientLoad(false,true);
 watchAddState=ok?'ready':'error';renderWatchAdd();
}
function openWatchEditor(p,dialog=false){
 if(p&&!canEditWatchProfile(p))return;
 if(!p&&watchOpenLocked())return;
 watchSavedChoice=p?{master_id:p.master_id,client_id:p.client_id,target_id:p.target_id}:null;
 watchNewChoice=!p&&dialog&&clientSelected()?watchCandidateKey(clientSelected()):null;
 resetWatchDraft();
 $('client-telemetry-panel').open=true;
 if(dialog){
  watchReturnFocus=document.activeElement;watchDialogMode=true;
  $('watch-rule-host').append($('watch-profile-editor'));
  $('watch-rule-footer').append($('watch-save'));
  $('watch-reset-draft').hidden=true;
  watchToggle();fmhcOpenRuleDialog($('watch-rule-dialog'));
  $('watch-rule-x').focus?.({preventScroll:true});
 }else{watchToggle();$('watch-selection-status').scrollIntoView({block:'start'})}
}
function closeWatchEditor(){
 if(watchPending)return;
 if(watchDialogMode){
  watchDialogMode=false;$('watch-profile-anchor').append($('watch-profile-editor'));
  $('watch-profile-actions').append($('watch-save'));$('watch-reset-draft').hidden=false;
  if($('watch-rule-dialog').open)$('watch-rule-dialog').close();$('watch-rule-dialog').fmhcRelease?.();
  if(watchReturnFocus?.isConnected)watchReturnFocus.focus?.({preventScroll:true});else if(!dashboard2.focusControl(watchReturnFocus?.getAttribute?.('data-mesh-focus')))$('watch-add').focus?.({preventScroll:true});watchReturnFocus=null;
 }
 networkWatchDraft=null;watchNewChoice=null;watchSavedChoice=null;resetWatchDraft();watchToggle()
}
function watchRemovalProfile(){
 const m=watchRemoval;
 if(!m||watchData?.state!=='ready'||watchData.revision!==m.revision||meshViewSafeRevision()!==m.scope)return null;
 const matches=(watchData.rows||[]).filter(r=>r.profile.master_id===m.master_id&&r.profile.client_id===m.client_id&&r.profile.target_id===m.target_id&&r.profile.name===m.name);
 return matches.length===1?matches[0].profile:null
}
function refreshWatchRemoval(){
 const m=watchRemoval;if(!m)return;
 const submit=$('watch-remove-confirm'),status=$('watch-remove-status');
 $('watch-remove-cancel').disabled=m.pending;$('watch-remove-x').disabled=m.pending;
 submit.textContent=m.pending?'Wird entfernt …':'Entfernen';
 if(m.pending){submit.disabled=true;status.textContent='Überwachung wird deaktiviert …';status.classList.remove('error');return}
 const p=watchRemovalProfile();
 if(!p)m.stale=true;
 const allowed=!m.stale&&canRemoveWatchProfile(p);
 submit.disabled=!allowed;
 const reason=m.stale?'Profil oder Einrichtung geändert. Dialog schließen und erneut öffnen.':!allowed?'Entfernen derzeit nicht möglich. Abschluss des laufenden Vorgangs abwarten.':'';
 status.textContent=[m.error,reason].filter(Boolean).join(' ');
 status.classList.toggle('error',!!m.error||m.stale)
}
function closeWatchRemoval(){
 const m=watchRemoval;if(!m||m.pending)return;
 watchRemoval=null;
 if($('watch-remove-dialog').open)$('watch-remove-dialog').close();
 const opener=m.opener;
 (opener?.isConnected&&!opener.disabled?opener:$('watch-add'))?.focus?.({preventScroll:true})
}
function removeWatchProfile(p){
 if(watchRemoval||$('watch-remove-dialog').open||!canRemoveWatchProfile(p)||!watchData.revision||!meshViewSafeRevision())return false;
 watchRemoval={master_id:p.master_id,client_id:p.client_id,target_id:p.target_id,name:p.name,revision:watchData.revision,scope:meshViewSafeRevision(),opener:document.activeElement,pending:false,stale:false,error:''};
 $('watch-remove-name').textContent=p.name||'Endgerät';
 refreshWatchRemoval();
 $('watch-remove-dialog').showModal();$('watch-remove-cancel').focus();
 return true
}
async function confirmWatchRemoval(){
 const m=watchRemoval;if(!m||m.pending)return false;
 refreshWatchRemoval();
 const p=watchRemovalProfile();
 if(m.stale||!canRemoveWatchProfile(p))return false;
 m.pending=true;m.error='';refreshWatchRemoval();
 let saved=false;
 try{
  saved=await watchEdit({master_id:m.master_id,client_id:m.client_id},false)===true;
  if(!saved){
   const feedback=$('watch-feedback').textContent;
   m.error=feedback.startsWith('Profiländerung nicht bestätigt:')?feedback:'Entfernung nicht bestätigt. Aktuellen Stand prüfen.'
  }
 }catch(e){m.error='Entfernung nicht bestätigt. '+(e?.message||'Aktuellen Stand prüfen.')}
 finally{
  m.pending=false;
  if(saved)closeWatchRemoval();else refreshWatchRemoval()
 }
 return saved
}
$('watch-remove-confirm').onclick=confirmWatchRemoval;
$('watch-remove-cancel').onclick=closeWatchRemoval;
$('watch-remove-x').onclick=closeWatchRemoval;
$('watch-remove-dialog').oncancel=e=>{e.preventDefault();closeWatchRemoval()};
$('watch-add').onclick=()=>{if(watchOpenLocked()||$('watch-add').disabled)return;$('watch-add-search').value='';$('watch-add-dialog').showModal();$('watch-add-x').focus?.();if(currentWatchCandidates().length){watchAddState='ready';renderWatchAdd();return}return refreshWatchCandidates()};
$('watch-add-search').oninput=renderWatchAdd;
$('watch-add-x').onclick=()=>$('watch-add-dialog').close();
$('watch-add-select').onchange=renderWatchAdd;
$('watch-add-scan').onclick=refreshWatchCandidates;
$('watch-add-cancel').onclick=()=>$('watch-add-dialog').close();
$('watch-add-continue').onclick=()=>{
 const x=watchAddState==='ready'&&currentWatchCandidates().find(x=>x.key===$('watch-add-select').value);
 if(watchOpenLocked()||!x)return;
 $('client-select').value=String(x.i);clientDetail();$('watch-add-dialog').close();openWatchEditor(null,true)
};
$('watch-rule-close').onclick=closeWatchEditor;
$('watch-rule-x').onclick=closeWatchEditor;
$('watch-rule-dialog').oncancel=e=>{e.preventDefault();closeWatchEditor()};
$('watch-reset-draft').onclick=()=>{resetWatchDraft();watchToggle();setUIFeedback('watch-selection-feedback','Entwurf verworfen; gespeicherte Vorgaben geladen.','completed')};
for(const id of ['watch-purpose','watch-band-policy','watch-ap','watch-ap-policy',...watchBands.map(x=>x[0])]){
 $(id).onchange=()=>{watchDraftDirty=true;watchToggle()}
}
function watchSelectedProfile(){
 if(watchSavedChoice)return (watchData?.rows||[]).find(x=>x.profile.master_id===watchSavedChoice.master_id&&x.profile.client_id===watchSavedChoice.client_id&&x.profile.target_id===watchSavedChoice.target_id)?.profile||null;
 const row=watchCandidateRow();
 return row&&clientSnapshot?(watchData?.rows||[]).find(x=>x.profile.master_id===clientSnapshot.master_id&&x.profile.client_id===row.id)?.profile:null;
}
function watchAPName(master,id){
 if(!id)return '—';
 const local=clientSnapshot?.master_id===master&&(clientSnapshot.ap_names?.[id]||clientSnapshot.watch_aps?.[id]);
 const live=networkWatchLatest?.master_id===master?networkWatchLatest.watch_aps?.[id]:null;
 const device=dashboardData?.master_id===master?dashboardData.devices?.find(d=>d.id===id):null;
 const alias=fmhcAPAlias(master,id,device?.model)||fmhcAPAlias(master,id,live||local);
 return (alias||local||live||'AP')+' · '+id.slice(-6);
}
function watchSnapshotFresh(){
 if(watchDialogMode&&networkWatchDraft)return !!currentNetworkWatch();
 const age=Date.now()-Date.parse(clientSnapshot?.acquired_at);
 return !!clientSnapshot&&clientRevision===meshViewSafeRevision()&&Number.isFinite(age)&&age>=0&&age<=135000
}
function recentWatchCandidate(r){return !!r&&r.watch_eligible===true&&watchSnapshotFresh()}
function watchToggle(){
 const r=watchCandidateRow(),saved=watchSavedChoice?watchSelectedProfile():null;
 const eligible=watchData?.state==='ready'&&(watchSavedChoice?!!saved&&saved.target_id===meshView.devices?.[0]?.id:r?.watch_eligible===true&&clientSnapshot?.rows?.filter(x=>x.id===r.id).length===1&&typeof managedActive==='function'&&managedActive()&&clientRevision===meshView.revision);
 const profile=eligible?watchSelectedProfile():null;
 const exactProfile=!profile||profile.target_id===meshView.devices?.[0]?.id||(!monitorActive()&&!profile.target_id);
 const fresh=!!saved||recentWatchCandidate(r);
 const scope=eligible?[meshViewSafeRevision(),saved?.master_id||clientSnapshot?.master_id,saved?'saved':clientSnapshot?.acquired_at,saved?.client_id||r?.id].join('|'):'';
 const key=eligible?[watchData.revision,scope].join('|'):'';
 if(watchDraftDirty&&key!==watchDraftKey)watchDraftConflict=true;
 if(key!==watchDraftKey&&!watchDraftConflict){
  watchDraftKey=key;watchDraftScope=scope;watchDraftRevision=watchData?.revision||'';watchDraftDirty=false;
  $('watch-purpose').value=profile?.purpose||'custom';
  $('watch-band-policy').value=profile?.band_policy||'preferred';
  $('watch-ap-policy').value=profile?.ap_policy||'preferred';
  for(const [id,band] of watchBands)$(id).checked=!!profile?.bands?.includes(band);
 }
 if(!eligible&&!watchDraftConflict){watchAPOptionsKey='';watchAPOptionsSignature='';$('watch-ap').replaceChildren();$('watch-ap').value=''}
 if(eligible&&!watchDraftConflict){
  const aps=$('watch-ap'),selected=key===watchAPOptionsKey?aps.value:profile?.preferred_ap||'';
  const options=new Map([['','Keine Vorgabe']]);
  const matching=(!saved||saved.master_id===clientSnapshot?.master_id)&&watchSnapshotFresh();
  for(const id of Object.keys(matching?clientSnapshot?.watch_aps||{}:{}).sort())options.set(id,watchAPName(clientSnapshot.master_id,id));
  for(const row of matching?clientSnapshot?.rows||[]:[]){
   if(!row.watch_eligible||!row.ap_id||options.has(row.ap_id))continue;
   options.set(row.ap_id,watchAPName(clientSnapshot.master_id,row.ap_id));
  }
  const live=networkWatchLatest;
  if(saved&&monitorActive()&&live?.state==='ready'&&live.master_id===saved.master_id&&live.profile_revision===meshViewSafeRevision()&&live.run_id===monitorState?.last_run_id&&live.watch_aps?.[saved.preferred_ap]){
   const id=saved.preferred_ap;
   if(!options.has(id))options.set(id,watchAPName(saved.master_id,id));
  }
  if(saved&&monitorActive()&&aliasData?.master_id===saved.master_id&&aliasData.profile_revision===meshViewSafeRevision()&&aliasData.snapshot_run_id===monitorState?.last_run_id){
   for(const a of aliasData.rows||[]){
    if(!a.present||!a.qualified||a.evidence!=='reported_mac'||options.has(a.id))continue;
    options.set(a.id,watchAPName(saved.master_id,a.id));
   }
  }
  // Keep the stored or user-selected ID, but only label it historical after
  // both qualified sources have been considered. Never deduplicate by suffix.
  for(const id of [profile?.preferred_ap,selected])if(id&&!options.has(id))options.set(id,aliasData?.master_id===profile?.master_id&&aliasData?.rows?.some(a=>a.id===id&&a.name&&a.present&&a.qualified&&!a.conflict)?watchAPName(profile.master_id,id)+' · bisherige Vorgabe':'Bisheriger AP · nicht erneut belegt · '+id.slice(-6));
  const signature=JSON.stringify([...options]);
  if(key!==watchAPOptionsKey||signature!==watchAPOptionsSignature){
   aps.replaceChildren();for(const [id,name] of options){const o=node('option',name);o.value=id;aps.append(o)}
   aps.value=selected;watchAPOptionsKey=key;watchAPOptionsSignature=signature;
  }
 }
 $('watch-selection-status').textContent=!eligible?'Gespeichertes Profil bearbeiten oder eindeutig zugeordnetes Endgerät aus manueller Erkennung auswählen.':(saved?saved.name+' · gespeichertes Profil (kein neuer Scan)':clientLabel(r))+' · '+(profile?'Überwachung aktiviert':'Überwachung aus');
 $('watch-profile-title').textContent=profile?'Sollvorgaben bearbeiten':'Endgerät überwachen';
 $('watch-save-hint').textContent=profile?'Änderungen werden nur lokal bewertet.':'Mit dem Speichern wird das Endgerät ins Monitoring aufgenommen.';
 const locked=ruleUILocked()||credentialUnavailable()||typeof managedActive!=='function'||!managedActive();
 const fieldsLocked=!eligible||!exactProfile||watchDraftConflict||watchPending||(!watchDialogMode&&locked);
 for(const id of ['watch-purpose','watch-ap',...watchBands.map(x=>x[0])])$(id).disabled=fieldsLocked;
 $('watch-band-policy').disabled=fieldsLocked||!watchBands.some(x=>$(x[0]).checked);
 $('watch-ap-policy').disabled=fieldsLocked||!$('watch-ap').value;
 const unchanged=!!profile&&profile.purpose===$('watch-purpose').value&&JSON.stringify((profile.bands||[]).slice().sort())===JSON.stringify(watchBands.filter(x=>$(x[0]).checked).map(x=>x[1]).sort())&&profile.band_policy===$('watch-band-policy').value&&(profile.preferred_ap||'')===$('watch-ap').value&&profile.ap_policy===$('watch-ap-policy').value;
 const networkAPValid=!networkWatchDraft||!$('watch-ap').value||!!currentNetworkWatch()?.watch_aps?.[$('watch-ap').value];
 $('watch-save').disabled=locked||fieldsLocked||!fresh||!networkAPValid||(watchDialogMode&&unchanged);
 const feedback=$('watch-selection-feedback');
 if(watchDraftConflict)feedback.textContent='Profilrevision oder Auswahl geändert. Entwurf erhalten; schließen und erneut öffnen.';
 else if(watchPending)feedback.textContent='Speicherung läuft …';
 else if(monitorActive()&&locked&&watchDialogMode)feedback.textContent='Speichern erst in der Wartephase zwischen Monitoringzyklen; Entwurf bleibt erhalten.';
 else if(!fresh&&watchDialogMode)feedback.textContent=networkWatchDraft?'Gerät derzeit nicht eindeutig im aktuellen Abruf bestätigt. Entwurf bleibt erhalten.':'Erkennung nicht mehr aktuell. Dialog schließen und erneut erkennen.';
 else if(!networkAPValid)feedback.textContent='Gewählter AP derzeit nicht eindeutig bestätigt. Andere Vorgabe wählen oder nächsten Abruf abwarten.';
 else if(watchDialogMode&&!feedback.textContent.startsWith('Profiländerung nicht bestätigt:'))feedback.textContent=unchanged?'Keine ungespeicherten Änderungen':watchDraftDirty?'Ungespeicherte Änderungen':'Bereit zum Speichern';
 for(const el of $('watch-rows').querySelectorAll('button')){
  const p=(watchData?.rows||[]).find(x=>x.profile.client_id===el.watchClient&&x.profile.master_id===el.watchMaster)?.profile;
  el.disabled=el.watchAction==='edit'?!canEditWatchProfile(p):!canRemoveWatchProfile(p)
 }
 $('watch-rule-close').disabled=watchPending;$('watch-rule-x').disabled=watchPending;
 refreshWatchRemoval();
 renderWatchAdd();
 dashboard2.refreshActions?.();
}
function renderWatch(v){
 watchData=v||null;
 if(watchSavedChoice&&!watchSelectedProfile()&&!watchDialogMode&&!watchDraftDirty){watchSavedChoice=null;resetWatchDraft()}
 dashboard2.setWatch(watchData);
 const root=$('watch-rows');root.replaceChildren();
 $('watch-status').textContent=v?.state==='blocked'?'Geschützter Endgeräteprofilspeicher blockiert. Keine Endgeräteüberwachung.':v?.state!=='ready'?'Geschützter Endgeräteprofilspeicher nicht verfügbar.':(v.rows||[]).length+' ausgewählte Endgeräte · '+(v.active?'Monitoring aktiv; letzter abgeschlossener Abruf':'Monitoring gestoppt; keine Live-Beobachtung');
 for(const row of v?.rows||[]){
  const p=row.profile,o=row.observation,known=o?.state==='observed',card=node('article',undefined,'dash-device');
  const label=p.name+' · '+(watchPurpose[p.purpose]||'Individuell')+' · '+p.client_id.slice(-6);
  card.append(node('strong',label),node('p',known?'AP: '+watchAPName(p.master_id,o.ap_id)+' · '+(o.medium==='LAN'?'LAN':o.band||'Band unbekannt'):'Zuordnung unbekannt – kein Offline-Nachweis.','muted'));
  card.append(node('p','Band: '+(watchMatch[row.band_match]||'Unbekannt')+' · AP: '+(watchMatch[row.ap_match]||'Unbekannt')+' · '+(p.bands?.length?p.bands.join(' / '):'keine Bandvorgabe')+(p.preferred_ap?' · Soll-AP: '+watchAPName(p.master_id,p.preferred_ap):'')));
  card.append(node('p',p.purpose==='gaming'?'Latenz, Jitter und Verlust passiv nicht gemessen.':p.purpose==='streaming'?'Aktivität und Nutzdatendurchsatz nicht qualifiziert.':'Keine automatische Qualitätsschwelle.','muted'));
  card.append(node('p',(row.acquired_at?'Abruf '+new Date(row.acquired_at).toLocaleString('de-DE')+(v.active?' · letzter Zyklus':' · historisch'):'Kein qualifizierter Abruf')+' · '+(o?.fields?.length||0)+' gemeldete Kennzahlen · Qualität nicht bewertet.','muted'));
  if(known&&o.fields?.length)card.append(table(['Kennzahl','Richtung','Wert'],o.fields.map(f=>[clientMetricLabel(f,o),clientDirections[f.direction]||'—',clientValue(f)])));
  const edit=node('button','Profil bearbeiten','secondary');edit.type='button';edit.onclick=()=>openWatchEditor(p);
  const disable=node('button','Überwachung deaktivieren','secondary');disable.type='button';disable.onclick=()=>removeWatchProfile(p);
  for(const [b,action] of [[edit,'edit'],[disable,'remove']]){b.watchAction=action;b.watchClient=p.client_id;b.watchMaster=p.master_id}
  card.append(edit,disable);root.append(card);
 }
 watchToggle();
}
async function watchEdit(identity,enabled){
 if(watchData?.state!=='ready')return false;
 const r=watchCandidateRow(),saved=watchSavedChoice&&watchSelectedProfile();
 const editing=saved&&saved.master_id===identity.master_id&&saved.client_id===identity.client_id&&saved.target_id===meshView.devices?.[0]?.id;
 if(ruleUILocked()||!meshViewSafeRevision()||enabled&&editing&&!canEditWatchProfile(saved))return false;
 if(!enabled&&!canRemoveWatchProfile((watchData.rows||[]).find(x=>x.profile.master_id===identity.master_id&&x.profile.client_id===identity.client_id)?.profile))return false;
 if(enabled&&(watchDraftConflict||watchDraftRevision!==watchData.revision))return false;
 if(enabled&&!editing&&(!recentWatchCandidate(r)||clientSnapshot?.master_id!==identity.master_id||r.id!==identity.client_id))return false;
 const net=enabled&&!editing&&networkWatchDraft?currentNetworkWatch():null;
 if(enabled&&!editing&&networkWatchDraft&&(!net||($('watch-ap').value&&!net.watch_aps?.[$('watch-ap').value])))return false;
 const req={confirmed:true,revision:enabled?watchDraftRevision:watchData.revision,profile_revision:meshView.revision,...(enabled&&!editing?{enrollment_at:net?.acquired_at||clientSnapshot.acquired_at,...(net?{network_session_id:networkWatchDraft.session}:{})}:{}),identity,enabled,purpose:$('watch-purpose').value,bands:watchBands.filter(x=>$(x[0]).checked).map(x=>x[1]),band_policy:$('watch-band-policy').value,preferred_ap:$('watch-ap').value,ap_policy:$('watch-ap-policy').value};
 watchPending=true;const at=++epoch;setBusy(true);
 try{
  const v=await(await request('/api/clients/watch','POST',req)).json();
  if(at!==epoch||stopped)return;
  const matches=(v.rows||[]).filter(x=>x.profile.master_id===identity.master_id&&x.profile.client_id===identity.client_id),confirmed=matches[0]?.profile;
  if(v.state!=='ready'||(enabled?matches.length!==1||confirmed.target_id!==meshView.devices?.[0]?.id||confirmed.purpose!==req.purpose||confirmed.band_policy!==req.band_policy||confirmed.ap_policy!==req.ap_policy||(confirmed.preferred_ap||'')!==req.preferred_ap||JSON.stringify((confirmed.bands||[]).slice().sort())!==JSON.stringify(req.bands.slice().sort()):matches.length!==0))throw Error('Speicherbestätigung fehlt');
  resetWatchDraft();renderWatch(v);
  for(const id of ['watch-feedback','watch-selection-feedback','watch-dashboard-feedback'])setUIFeedback(id,enabled?'Überwachungsprofil gespeichert.':'Überwachung deaktiviert.','success');
  if(watchDialogMode){watchPending=false;closeWatchEditor()}
  return true;
 }catch(e){if(at===epoch&&!stopped){for(const id of ['watch-feedback','watch-selection-feedback','watch-dashboard-feedback'])setUIFeedback(id,'Profiländerung nicht bestätigt: '+e.message)}return false}
 finally{watchPending=false;setBusy(false)}
}
$('watch-save').onclick=()=>{if($('watch-save').disabled)return;if(watchSavedChoice){return watchEdit({master_id:watchSavedChoice.master_id,client_id:watchSavedChoice.client_id},true)}const r=watchCandidateRow();if(r&&clientSnapshot)watchEdit({master_id:clientSnapshot.master_id,client_id:r.id},true)};

function ad01Ready(r){return r?.query_ready===true&&r.test_ready===true&&r.medium==='WLAN'}
function ad01Toggle(locked){
 $('ad01-start').disabled=locked||!ad01Ready(clientSelected());
 $('ad01-cancel').disabled=!ad01Pending||!ad01ID||ad01CancelPending||stopped;
 $('ad01-export').disabled=locked||!ad01Result;
}
function ad01Clear(){
 ad01ID='';ad01Result=null;$('ad01-result').replaceChildren();$('ad01-status').textContent='Noch kein Test.';$('ad01-progress').value=0;
}
const ad01Reasons={time_budget:'Zeitbudget erreicht',read_budget:'Abfragebudget erreicht',mesh_read_failed:'Mesh-Abruf fehlgeschlagen',mesh_unqualified:'Mesh-Daten nicht qualifiziert',master_identity_changed:'Master-Identität geändert oder mehrdeutig',client_selection_changed_or_unqualified:'Endgerät/AP/Band-Zuordnung geändert oder unklar',client_address_unqualified:'Private Zieladresse nicht eindeutig',association_or_address_changed:'Zuordnung oder Zieladresse geändert',acquisition_time_unqualified:'Abrufzeit nicht qualifiziert',echo_not_qualified:'Echo technisch nicht qualifiziert',cancelled:'Benutzerabbruch'};
const ad01Outcomes={echo_reply:'Gültige Echo-Antwort',timeout:'Timeout',icmp_error:'ICMP-Fehler',technical_error:'Technischer Fehler',unavailable:'Nicht verfügbar',cancelled:'Abgebrochen'};
function ad01Number(x){return typeof x==='number'&&Number.isFinite(x)}
function ad01Median(xs){if(!xs.length)return null;const a=[...xs].sort((a,b)=>a-b),i=Math.floor(a.length/2);return a.length%2?a[i]:(a[i-1]+a[i])/2}
function ad01Stats(pairs,key){
 const valid=pairs.filter(p=>ad01Number(p.before?.metrics?.[key])&&ad01Number(p.after?.metrics?.[key]));
 const b=valid.map(p=>p.before.metrics[key]),a=valid.map(p=>p.after.metrics[key]),d=a.map((v,i)=>v-b[i]);
 return {count:valid.length,before:ad01Median(b),after:ad01Median(a),delta:ad01Median(d),min:b.length?Math.min(...b,...a):null,max:b.length?Math.max(...b,...a):null}
}

function ad01SeriesStats(r,key){
 const pairs=Array.isArray(r.pairs)?r.pairs:[],pre=Array.isArray(r.pre)?r.pre:[],post=Array.isArray(r.post)?r.post:[],paired=ad01Stats(pairs,key);
 const value=s=>s?.metrics?.[key],valid=v=>ad01Number(v)&&v>=0;
 const preValues=pre.map(value).filter(valid),postValues=post.map(value).filter(valid);
 const baseline=pre.length===2&&preValues.length===2?ad01Median(preValues):null;
 const end=post.length===2&&postValues.length===2?ad01Median(postValues):null;
 const series=[...pairs.flatMap(p=>[{phase:p.sequence+' vorher',sample:p.before},{phase:p.sequence+' nachher',sample:p.after}]),...post.map((sample,i)=>({phase:'Nachlauf '+(i+1),sample}))];
 const above=x=>baseline!==null&&valid(value(x.sample))&&value(x.sample)>baseline;
 const first=series.find(above),start=Date.parse(r.started_at),firstAt=Date.parse(first?.sample?.acquired_at);
 const firstElapsed=first&&Number.isFinite(start)&&Number.isFinite(firstAt)&&firstAt>=start?(firstAt-start)/1000:null;
 const tail=[];
 for(let i=series.length-1;i>=0&&above(series[i]);i--)tail.unshift(series[i]);
 const tailValues=tail.map(x=>value(x.sample)),tailStart=Date.parse(tail[0]?.sample?.acquired_at),tailEnd=Date.parse(tail.at(-1)?.sample?.acquired_at);
 const tailSpan=tail.length&&Number.isFinite(tailStart)&&Number.isFinite(tailEnd)&&tailEnd>=tailStart?(tailEnd-tailStart)/1000:null;
 const positive=pairs.filter(p=>valid(value(p.before))&&valid(value(p.after))&&value(p.after)>value(p.before)).length;
 const negative=pairs.filter(p=>valid(value(p.before))&&valid(value(p.after))&&value(p.after)<value(p.before)).length;
 const complete=r.state==='complete'&&r.completed_pairs===10&&pairs.length===10&&pairs.every((p,i)=>p.sequence===i+1&&valid(value(p.before))&&valid(value(p.after)))&&baseline!==null&&end!==null;
 const verdict=complete?(first||positive>0?'PHY-Anstieg beobachtet':'kein Anstieg beobachtet'):'nicht eindeutig bewertbar';
 return {paired,baseline,end,baselineCount:preValues.length,endCount:postValues.length,delta:baseline!==null&&end!==null?end-baseline:null,firstPhase:first?.phase??null,firstElapsed,tailCount:tail.length,tailMin:tailValues.length?Math.min(...tailValues):null,tailMax:tailValues.length?Math.max(...tailValues):null,tailSpan,positive,negative,verdict};
}
function ad01Seconds(v){return ad01Number(v)?v.toLocaleString('de-DE',{minimumFractionDigits:2,maximumFractionDigits:2})+' s':'—'}
function ad01PHY(v){return ad01Number(v)?(v/1000).toLocaleString('de-DE',{maximumFractionDigits:3})+' Mbit/s':'—'}
function ad01Metric(v){return ad01Number(v)?String(v):'—'}
function ad01Chart(pairs,key,label){
 const root=node('div');root.append(node('h4',label));
 const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');
 svg.setAttribute('viewBox','0 0 640 160');svg.setAttribute('width','100%');svg.setAttribute('role','img');svg.setAttribute('aria-label',label+' · Vorher/Nachher in Mbit/s');
 const el=(tag,attrs,text)=>{const n=document.createElementNS('http://www.w3.org/2000/svg',tag);for(const [k,v] of Object.entries(attrs))n.setAttribute(k,String(v));if(text!=null)n.textContent=text;svg.append(n);return n};
 const vals=pairs.flatMap(p=>[p.before?.metrics?.[key],p.after?.metrics?.[key]]).filter(ad01Number);
 if(!vals.length){root.append(node('p','Keine qualifizierten PHY-Werte.','muted'));return root}
 const max=Math.max(1000,...vals),x=i=>52+i*60,y=v=>132-v/max*108;
 el('line',{x1:42,y1:132,x2:610,y2:132,stroke:'currentColor','stroke-opacity':0.35});
 el('text',{x:4,y:18,fill:'currentColor','font-size':11},(max/1000).toLocaleString('de-DE')+' Mbit/s');
 el('text',{x:12,y:132,fill:'currentColor','font-size':10},'0');
 for(let i=0;i<10;i++)el('text',{x:x(i),y:151,fill:'currentColor','font-size':10,'text-anchor':'middle'},i+1);
 for(const [phase,color] of [['before','#3979c5'],['after','#16a085']]){
  let last=null;
  for(let i=0;i<10;i++){const p=pairs.find(p=>p.sequence===i+1),v=p?.[phase]?.metrics?.[key];if(!ad01Number(v)){last=null;continue}const point=[x(i),y(v)];if(last)el('line',{x1:last[0],y1:last[1],x2:point[0],y2:point[1],stroke:color,'stroke-width':2});el('circle',{cx:point[0],cy:point[1],r:3,fill:color});last=point}
 }
 root.append(svg,node('p','Blau: vorher · Grün: nachher. Fehlende Werte bilden Lücken.','muted'));return root
}
function ad01Render(r){
 ad01Result=r;const root=$('ad01-result');root.replaceChildren();
 const pairs=Array.isArray(r.pairs)?r.pairs:[],echoes=pairs.filter(p=>p.echo),valid=echoes.filter(p=>p.echo.outcome==='echo_reply'&&ad01Number(p.echo.rtt_ms)),eligible=echoes.filter(p=>['echo_reply','timeout','icmp_error'].includes(p.echo.outcome)),timeouts=echoes.filter(p=>p.echo.outcome==='timeout').length,icmp=echoes.filter(p=>p.echo.outcome==='icmp_error').length;
 const initial=eligible.findIndex(p=>p.echo.outcome==='echo_reply'),first=valid[0],firstStart=echoes[0]?.echo_started_at,delay=first&&firstStart?Date.parse(first.echo_ended_at)-Date.parse(firstStart):null,rt=valid.map(p=>p.echo.rtt_ms);
 root.append(node('p','Testlauf '+r.run_id+' · Endgerät '+(r.scope?.id||'').slice(-6)+' · '+(r.scope?.band||'')+' · '+r.completed_pairs+'/10 Paare · '+r.mesh_reads+' Mesh-Abrufe · '+r.echo_calls+' Echo-Aufrufe.'));
 root.append(table(['ICMP-Evidenz','Wert'],[['Gültige Antworten / qualifizierte Echo-Versuche',valid.length+'/'+eligible.length],['Antwortquote',eligible.length?(100*valid.length/eligible.length).toLocaleString('de-DE',{maximumFractionDigits:1})+' %':'—'],['Timeouts',timeouts],['ICMP-Fehler',icmp],['Andere / technische Aufrufe',echoes.length-eligible.length],['Initiale erfolglose qualifizierte Versuche',initial<0?eligible.length:initial],['Zeit bis erste gültige Antwort',ad01Number(delay)&&delay>=0?delay+' ms':'—'],['RTT Median / Min / Max',rt.length?ad01Median(rt)+' / '+Math.min(...rt)+' / '+Math.max(...rt)+' ms':'—']]));
 for(const [key,label] of [['ap_to_client_kbit_s','AP → Endgerät'],['client_to_ap_kbit_s','Endgerät → AP']]){
  const a=ad01SeriesStats(r,key),s=a.paired;
  root.append(ad01Chart(pairs,key,label),node('p',a.verdict+' · '+s.count+'/10 vergleichbare Paare'));
  root.append(table(['PHY-Auswertung je Richtung','Wert'],[
   ['Passiver Vorlauf · Median ('+a.baselineCount+'/2 Werte)',ad01PHY(a.baseline)],
   ['Passiver Nachlauf · Median ('+a.endCount+'/2 Werte)',ad01PHY(a.end)],
   ['Differenz Nachlauf − Vorlauf',ad01PHY(a.delta)],
   ['Gepaarte Mediane vorher / nachher',ad01PHY(s.before)+' / '+ad01PHY(s.after)],
   ['Median gepaarter Differenzen',ad01PHY(s.delta)],
   ['Paare mit Anstieg / Rückgang / unverändert',a.positive+' / '+a.negative+' / '+(s.count-a.positive-a.negative)],
   ['Spanne der vergleichbaren Paarwerte',ad01PHY(s.min)+' – '+ad01PHY(s.max)],
   ['Erste beobachtete Stichprobe über Vorlauf-Median',a.firstPhase===null?'—':a.firstPhase+' · '+ad01Seconds(a.firstElapsed)+' ab Messbeginn'],
   ['Letzte aufeinanderfolgende Stichproben über Vorlauf-Median',a.baseline===null?'—':String(a.tailCount)],
   ['Spanne dieser letzten Stichproben',ad01PHY(a.tailMin)+' – '+ad01PHY(a.tailMax)],
   ['Zeitspanne zwischen diesen Abrufen',ad01Seconds(a.tailSpan)]
  ]));
  root.append(node('p','Ein Anstieg wird bei vollständigen Richtungsdaten gemeldet, wenn ein Paar ansteigt oder ein Abruf nach dem Vorlauf dessen Median überschreitet. Einzelne Änderungen sind keine Aussage zur Ursache oder Stabilität zwischen den Abrufen.','muted'));
 }
 root.append(node('p','Nur zeitlich aufeinanderfolgende Abrufe; Hersteller-Messzeit und Frische unbekannt. Keine Kausalität, kein Durchsatz- oder Health-Nachweis.','muted'));
 const detail=node('details'),body=node('div',undefined,'body');detail.append(node('summary','Rohwerte pro Runde und passive Messungen'));
 const row=(phase,s,p)=>[phase,s?.acquired_at||'—',ad01PHY(s?.metrics?.ap_to_client_kbit_s),ad01PHY(s?.metrics?.client_to_ap_kbit_s),ad01Metric(s?.metrics?.ap_to_client_rcpi_dbm)+' / '+ad01Metric(s?.metrics?.client_to_ap_rcpi_dbm),ad01Metric(s?.metrics?.ap_to_client_rsni_db)+' / '+ad01Metric(s?.metrics?.client_to_ap_rsni_db),p?.echo?(ad01Outcomes[p.echo.outcome]||p.echo.outcome)+(p.echo.rtt_ms!=null?' · '+p.echo.rtt_ms+' ms':''):'—'];
 body.append(table(['Phase','Abruf (UTC)','AP → Client','Client → AP','RCPI dBm (beide Richtungen)','RSNI dB (beide Richtungen)','Echo'],[...(r.pre||[]).map((s,i)=>row('Vorlauf '+(i+1),s)),...pairs.flatMap(p=>[row(p.sequence+' vorher',p.before,p),row(p.sequence+' nachher',p.after)]),...(r.post||[]).map((s,i)=>row('Nachlauf '+(i+1),s))]));detail.append(body);root.append(detail);
}
async function ad01Start(){
 if($('ad01-start').disabled||ad01Pending||clientPending||running||busy||monitorActive()||stopped||!token)return;
 const r=clientSelected();if(!ad01Ready(r)||!clientSnapshot||clientRevision!==meshView.revision)return;
 if(!confirm('Endgerätetest für '+clientLabel(r)+' im eigenen Netz starten? Maximal 10 kleine ICMP-Echos und 24 lesende Mesh-Abrufe; bis zu 120 Sekunden. Keine Geräteänderung.'))return;
 const selection={id:r.id,master_id:clientSnapshot.master_id,ap_id:r.ap_id,band:r.band,association_id:r.association_id},rev=meshView.revision,at=++epoch;
 ad01Clear();ad01Pending=true;clientPending=true;setBusy(true);$('ad01-status').textContent='Test wird vorbereitet …';
 try{
  let v=await(await request('/api/clients/test','POST',{confirmed:true,revision:rev,selection})).json();
  if(!/^[a-f0-9]{32}$/.test(v.id||''))throw Error('Keine gültige Testlauf-ID.');
  ad01ID=v.id;ad01Toggle(true);
  const until=Date.now()+125000;
  while(v.state==='running'||v.state==='cancelling'){
   if(stopped||at!==epoch)return;
   $('ad01-progress').value=v.completed||0;$('ad01-status').textContent=(v.state==='cancelling'?'Abbruch angefordert':'Test läuft')+' · '+(v.completed||0)+'/10 Paare';
   if(Date.now()>until)throw Error('Statuszeitlimit erreicht.');
   await new Promise(resolve=>setTimeout(resolve,500));
   v=await(await request('/api/clients/test-status','GET',undefined,ad01ID)).json();
   if(v.id!==ad01ID)throw Error('Testlauf-ID geändert.');
  }
  if(stopped||at!==epoch)return;
  if(v.profile_revision!==rev){await meshLoad();if(stopped||at!==epoch||meshView.revision!==v.profile_revision)throw Error('Profilrevision nicht bestätigt.');}
  else if(meshView.revision!==rev)throw Error('Profilrevision geändert.');
  if(!v.result||!Array.isArray(v.result.pairs)||v.result.pairs.length>10||v.result.scope?.id!==selection.id||v.result.scope?.association_id!==selection.association_id||v.result.scope?.master_id!==selection.master_id||v.result.scope?.ap_id!==selection.ap_id||v.result.scope?.band!==selection.band)throw Error('Kein qualifiziertes Testresultat.');
  $('ad01-progress').value=v.result.completed_pairs||0;
  $('ad01-status').textContent=({complete:'Abgeschlossen',cancelled:'Abgebrochen',partial:'Teilresultat',blocked:'Blockiert'})[v.result.state]||'Nicht verfügbar';
  if(v.result.reason)$('ad01-status').textContent+=' · '+(ad01Reasons[v.result.reason]||v.result.reason);
  ad01Render(v.result);
 }catch(e){if(!stopped&&at===epoch){$('ad01-status').textContent='Teststatus nicht verfügbar: '+e.message+' Der Server begrenzt den Testlauf unabhängig.';if(ad01ID)try{await request('/api/clients/test-cancel','POST',undefined,ad01ID)}catch{}}}
 finally{ad01Pending=false;ad01CancelPending=false;clientPending=false;setBusy(false)}
}
$('ad01-start').onclick=ad01Start;
$('ad01-cancel').onclick=async()=>{
 if(!ad01Pending||!ad01ID||ad01CancelPending||stopped)return;
 const id=ad01ID;ad01CancelPending=true;ad01Toggle(true);
 try{await request('/api/clients/test-cancel','POST',undefined,id);if(ad01Pending&&ad01ID===id)$('ad01-status').textContent='Abbruch angefordert …'}
 catch(e){if(ad01Pending&&ad01ID===id){$('ad01-status').textContent='Abbruch nicht bestätigt: '+e.message;ad01CancelPending=false;ad01Toggle(true)}}
};
$('ad01-export').onclick=()=>{
 if(!ad01Result||$('ad01-export').disabled)return;
 const blob=new Blob([JSON.stringify(ad01Result,null,2)],{type:'application/json'}),url=URL.createObjectURL(blob),a=node('a');
 a.href=url;a.download='fmhc-ad01-evidence.json';document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000);
};

let statusPollError='';
async function poll(){if(adminChanging||stopped||polling||startPending||monitorPending||aliasPending||manualPending||clientPending||watchPending||monitorPreferencesPending||!token)return;polling=true;const at=epoch;
 try{
  const s=await(await request('/api/status')).json();
  if(statusPollError){if($('error').textContent===statusPollError)err('');if($('managed-message')?.textContent===statusPollError)setUIFeedback('managed-message','')}statusPollError='';
  if(stopped||startPending||monitorPending||at!==epoch)return;
  const id=validRunID(s.run_id)?s.run_id:'';
  if(expectedRun&&id!==expectedRun){
   if(activeRow)activeRow.setRunFeedback('Der bestätigte Lauf ist nicht mehr der aktuelle Serverlauf.');
   activeRow=null;expectedRun='';$('start-feedback').textContent='Der Server meldet einen anderen Lauf. Ergebnisse sind diesem zugeordnet.';
  }
  // Keep the last coherent context until the new projection is published.
  currentRun=id;networkWatchLatest=s.network_devices||null;renderAliases(s.aliases);renderHistory(s.history);renderHistory2Storage(s.history_extended);renderDashboardHistoryProgress(s.history,s.history_extended);renderMonitor(s.monitor);renderMonitorPreferences(s.monitor_preferences);toggle(s.running);
  $('mesh2-monitor-state').textContent=s.monitor?s.monitor.active?'Monitoring aktiv':'Monitoring inaktiv':'Monitoringstatus unbekannt';
  const published=await syncDashboard(s.health,at,s);if(stopped||at!==epoch||startPending||monitorPending)return;
  if(published)renderHealth(s.health,dashboardData);
  const p=s.progress||{};$('counter').textContent=(p.completed||0)+' / '+(p.total||0);$('progress').max=Math.max(1,p.total||0);$('progress').value=p.completed||0;
  $('status').textContent=s.running?(p.phase==='mesh_telemetry'?'Mesh-Telemetrie läuft':p.phase==='latency_test'?'Latenzmessung läuft':p.phase==='throughput_test'?'Durchsatzmessung läuft':p.phase==='authentication_test'?'Authentifizierungstest läuft':'Lesender Test läuft'):s.result?'Lauf beendet':'Bereit';$('phase').textContent=({mesh_telemetry:'Mesh-Telemetrie',latency_test:'Latenzmessung',throughput_test:'Durchsatzmessung',authentication_test:'Authentifizierung',discovery:'Discovery',complete:'Abgeschlossen',cancelled:'Abgebrochen'})[p.phase]||(p.phase?'Status: '+p.phase:'Noch kein Lauf gestartet.');
  if(!s.running&&id&&s.result?.report?.run_id===id){
   render(s.result,s.target_diagnostics||[]);renderCollector(s.result.collector,s.result.report,false);
   if(activeRow&&expectedRun===id){activeRow.setRunFeedback('Lauf beendet ('+s.result.report.completion_status+') · '+id+' · '+ (s.result.report.throughput?.outcome||(s.result.report.run_kind==='mesh_telemetry'?'Mesh-Snapshot · '+(s.result.report.target_scope?.mesh_members||0)+' Mitglieder · '+(s.result.report.target_attempts?.[0]?.error_class||'Master-Snapshot'):s.result.report.run_kind==='latency_test'?'ICMP · '+(s.result.report.measurements?.[0]?.received??0)+' Antworten':(s.result.report.target_attempts?.[0]?.error_class?(diagnosticText[s.result.report.target_attempts[0].error_class]||s.result.report.target_attempts[0].error_class):authText(s.result.report.devices?.[0]?.auth_preflight)))));activeRow=null}
   if(typeof managedObserveState==='function')managedObserveState(s);
   if(s.monitor?.active&&s.monitor.profile_revision&&typeof managedActive==='function'&&managedActive()&&meshView.revision!==s.monitor.profile_revision){await meshLoad();if(stopped||at!==epoch)return;}
  }else{hideReport();renderCollector(null,null,false)}
  toggle(s.running);
  if(published)dashboard2.setContext({build:dashboardBuild,monitor:s.monitor,history:s.history,history_extended:s.history_extended,network:s.network_devices});
 }catch(e){if(!stopped&&at===epoch&&!startPending){if(e.httpStatus===401||e.httpStatus===403){networkWatchLatest=null;hideReport();currentRun='';historyReady=false;historyCollectReady=false;dashboard2.setContext(null);dashboard2.setTargets(null,null);renderHistory2Storage(null);renderCollector(null,null);renderAliases(null);renderMonitor(null);renderMonitorPreferences(null);renderWatch(null);renderHealth(null);clearDashboard();toggle(running)}statusPollError=e.httpStatus===503?'Server beschäftigt – Statusabruf wird wiederholt.':e.httpStatus===401?'Sitzung abgelaufen oder ungültig – bitte erneut anmelden.':'Statusabruf fehlgeschlagen – letzter angezeigter Stand möglicherweise veraltet.';err(statusPollError);if(typeof meshMsg==='function')meshMsg(statusPollError)}}finally{polling=false}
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
$('exit').onclick=async()=>{if(!confirm('Anwendung und eventuell aktiven Lauf beenden?'))return;try{await request('/api/shutdown','POST',{});stopped=true;epoch++;hideReport();renderHealth(null);clearDashboard();toggle(true);$('status').textContent='Anwendung beendet';$('phase').textContent='Dieser Browser-Tab kann geschlossen werden.'}catch(e){err(e.message)}};
$('json').onclick=()=>download('/api/export/json','fmhc-report.json');
$('telemetry-json').onclick=()=>{if(lastKind==='mesh_telemetry')return download('/api/export/telemetry','fmhc-telemetry.json')};
$('extended-json').onclick=()=>{if(lastKind==='extended_discovery')return download('/api/export/extended','fmhc-extended-discovery.json')};
$('peer-qualification-json').onclick=()=>{if(lastKind==='peer_qualification')return download('/api/export/peer-qualification','fmhc-peer-qualification.json')};

for(const id of ['monitor-interval','monitor-probe','monitor-peer-reads','monitor-peer-every','monitor-peer-workers','monitor-peer-budget','monitor-peer-ops','monitor-peer-cache'])$(id).oninput=monitorToggle;
const peerSliderDefaults={'monitor-peer-every':1,'monitor-peer-workers':2,'monitor-peer-budget':8,'monitor-peer-ops':48};
function syncPeerSliders(){
 for(const [id,def] of Object.entries(peerSliderDefaults)){
  const input=$(id),n=Number(input.value),output=$(id+'-value'),help=$(id+'-help');
  if(!output||!help)continue;
  output.textContent=n+(id==='monitor-peer-budget'?' s':'');
  help.textContent=id==='monitor-peer-workers'?(n===1?'Sequenzielle Abfragen':n+' parallele Abfragen'):id==='monitor-peer-every'?'Zusatzabfrage alle '+n+' Zyklen':id==='monitor-peer-budget'?'Maximale Zusatzzeit pro Zyklus':'Maximal '+n+' Zusatzoperationen pro Zyklus';
 }
}
for(const [id,def] of Object.entries(peerSliderDefaults)){
 const input=$(id);input.addEventListener('input',syncPeerSliders);
 const reset=$(id+'-reset');if(reset)reset.onclick=()=>{if(input.disabled)return;input.value=String(def);syncPeerSliders();monitorToggle()};
}
$('monitor-peer-reset').onclick=()=>{for(const [id,def] of Object.entries(peerSliderDefaults)){if(!$(id).disabled)$(id).value=String(def)}syncPeerSliders();monitorToggle()};
function updateReasonText(reason){
 return ({update_trust_anchor_missing:'Updatekanal noch nicht eingerichtet. Der öffentliche Prüfschlüssel fehlt.',update_channel_http_404:'Updatequelle konnte nicht zuverlässig geprüft werden (HTTP 404).',update_channel_unreachable:'Updatequelle derzeit nicht erreichbar.',update_signature_invalid:'Signatur konnte nicht verifiziert werden. Keine Installation möglich.',update_branch_invalid:'Der gewählte Branchname ist ungültig.',update_package_digest_invalid:'Paketgröße oder Prüfsumme stimmt nicht.',update_candidate_changed_or_unavailable:'Der Branch hat sich geändert. Bitte erneut nach Updates suchen.',update_monitor_drain_timeout:'Monitoring konnte nicht rechtzeitig beendet werden.',update_helper_failed:'Installation fehlgeschlagen. Updateverlauf prüfen.',update_storage_unavailable:'USB-Datenträger nicht verfügbar.',update_package_incomplete:'Versionspaket unvollständig.',update_no_versions:'In diesem Branch sind keine Versionspakete vorhanden.',update_native_memory_insufficient:'Nicht genügend Arbeitsspeicher verfügbar.'})[reason]||'Updateprüfung nicht möglich. Technischer Hinweis: '+reason;
}
function renderMonitorPreferences(v){
 const old=monitorPreferences;monitorPreferences=v||null;
 if(v?.state==='ready'&&v.revision!==old?.revision){
  $('monitor-interval').value=String(v.interval_minutes);
  $('monitor-probe').checked=v.probe===true;$('monitor-peer-reads').checked=v.peer_reads===true;
  $('monitor-peer-every').value=String(v.peer_every||1);$('monitor-peer-workers').value=String(v.peer_workers||(v.parallel_lists===false?1:2));$('monitor-peer-budget').value=String(v.peer_budget_seconds||8);$('monitor-peer-ops').value=String(v.peer_max_ops||48);$('monitor-peer-cache').checked=v.service_cache!==false;
 }
 syncPeerSliders();
 $('monitor-preferences-status').textContent=v?.state==='ready'?'Lokale Monitoring-Einstellungen geladen. Änderungen ausdrücklich speichern.':v?.state==='blocked'?'Gespeicherte Einstellungen nicht lesbar; kein automatischer Ersatz.':'Geschützter Einstellungsspeicher nicht verfügbar.';
 monitorToggle();
}
$('monitor-preferences-save').onclick=async()=>{
 if($('monitor-preferences-save').disabled)return;
 const minutes=Number($('monitor-interval').value);
 if(!Number.isInteger(minutes)||minutes<1||minutes>60){$('monitor-preferences-status').textContent='Bitte 1 bis 60 ganze Minuten wählen.';return}
 const every=Number($('monitor-peer-every').value);if(!Number.isInteger(every)||every<1||every>60){$('monitor-preferences-status').textContent='Peer-Kadenz: 1 bis 60 ganze Zyklen wählen.';return}
 const workers=Number($('monitor-peer-workers').value),budget=Number($('monitor-peer-budget').value);if(!Number.isInteger(workers)||workers<1||workers>5||!Number.isInteger(budget)||budget<8||budget>15){$('monitor-preferences-status').textContent='Peer-Worker: 1–5, Budget: 8–15 ganze Sekunden.';return}
 const at=++epoch;monitorPreferencesPending=true;setBusy(true);
 try{
  const v=await(await request('/api/monitor/preferences','POST',{confirmed:true,revision:monitorPreferences.revision,interval_minutes:minutes,probe:$('monitor-probe').checked,peer_reads:$('monitor-peer-reads').checked,peer_every:every,parallel_lists:workers>1,peer_workers:workers,peer_budget_seconds:budget,peer_max_ops:Number($('monitor-peer-ops').value)||48,service_cache:$('monitor-peer-cache').checked})).json();
  if(at!==epoch||stopped)return;
  renderMonitorPreferences(v);$('monitor-preferences-status').textContent='Geschützt gespeichert. Gilt beim nächsten bestätigten Start.';
 }catch(e){if(at===epoch&&!stopped)$('monitor-preferences-status').textContent='Speicherung nicht bestätigt: '+e.message}
 finally{monitorPreferencesPending=false;setBusy(false)}
};

async function startMonitoring(){
 if($('monitor-action').disabled||monitorActive())return;
 const minutes=Number($('monitor-interval').value);
 if(!Number.isInteger(minutes)||minutes<1||minutes>60){$('monitor-feedback').textContent='Bitte 1 bis 60 ganze Minuten wählen.';return}
 const probe=$('monitor-probe').checked,peerReads=$('monitor-peer-reads').checked===true;
 const every=Number($('monitor-peer-every').value);if(!Number.isInteger(every)||every<1||every>60){$('monitor-feedback').textContent='Peer-Kadenz: 1 bis 60 ganze Zyklen wählen.';return}
 const workers=Number($('monitor-peer-workers').value),budget=Number($('monitor-peer-budget').value);if(!Number.isInteger(workers)||workers<1||workers>5||!Number.isInteger(budget)||budget<8||budget>15){$('monitor-feedback').textContent='Peer-Worker: 1–5, Budget: 8–15 ganze Sekunden.';return}
 const at=++epoch;monitorPending=true;toggle(running);$('monitor-feedback').textContent='';
 try{const m=await(await request('/api/monitor/start','POST',{confirmed:true,revision:meshView.revision,interval_seconds:minutes*60,probe,peer_reads:peerReads,peer_every:every,parallel_lists:workers>1,peer_workers:workers,peer_budget_seconds:budget,peer_max_ops:Number($('monitor-peer-ops').value)||48,service_cache:$('monitor-peer-cache').checked})).json();if(at!==epoch||stopped)return;if(!m.active||!validRunID(m.session_id))throw Error('Keine eindeutige Startbestätigung.');expectedRun='';activeRow=null;renderMonitor(m);$('monitor-feedback').textContent=''}
 catch(e){if(at===epoch&&!stopped)$('monitor-feedback').textContent='Start nicht bestätigt: '+e.message}
 finally{if(at===epoch){monitorPending=false;toggle(running)}}
 if(!stopped&&at===epoch)await poll();
};
async function stopMonitoring(){
 if($('monitor-action').disabled||!monitorActive()||!monitorState?.session_id)return;
 const at=++epoch,id=monitorState.session_id;monitorPending=true;toggle(running);$('monitor-feedback').textContent='';
 try{const m=await(await request('/api/monitor/stop','POST',{session_id:id})).json();if(at!==epoch||stopped)return;renderMonitor(m);$('monitor-feedback').textContent=''}
 catch(e){if(at===epoch&&!stopped)$('monitor-feedback').textContent='Stop nicht bestätigt: '+e.message}
 finally{if(at===epoch){monitorPending=false;toggle(running)}}
 if(!stopped&&at===epoch)await poll();
};
$('monitor-action').onclick=()=>monitorActive()?stopMonitoring():startMonitoring();
$('history-export').onclick=async()=>{
 if(!historyReady||running||busy||startPending||stopped||!token)return;
 const at=epoch;setBusy(true);
 try{const r=await request('/api/export/history'),blob=await r.blob();if(at!==epoch||stopped||running)return;const url=URL.createObjectURL(blob),a=node('a');a.href=url;a.download='fmhc-history.json';document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000)}catch(e){err(e.message);$('history-status').textContent='Historienexport fehlgeschlagen. Speicherstatus erneut prüfen.'}finally{setBusy(false)}
};
function history2Kind(){return $('history2-kind').value||'legacy'}
function history2Window(){return $('history2-window').value||'30m'}
function history2Toggle(locked=running||busy||startPending||monitorPending||stopped||!token||monitorActive()){
 const archived=history2Kind().startsWith('archive_');const long=history2Kind()==='legacy'?historyLong:history2Long;
 const available=archived?history2ArchiveReady:history2Kind()==='legacy'?historyReady:history2Ready;
 $('history2-lock').hidden=!monitorActive();
 const busyRange=locked||history2Pending;
 $('history2-kind').disabled=busyRange;$('history2-window').disabled=busyRange;
 $('history2-archive-build').disabled=busyRange||!history2Ready||!history2ArchiveReady;
 for(const o of $('history2-window').querySelectorAll('option'))o.disabled=!archived&&!long&&['90d','180d','365d'].includes(o.value);
 $('history2-catalog').disabled=busyRange||!available;
 $('history2-series').disabled=busyRange||!available||!history2Catalog.length;
 $('history2-query').disabled=busyRange||!available||!history2Catalog.some(m=>history2Key(m)===$('history2-series').value);
 $('history2-export').disabled=busyRange||!history2Result;
 const policyLocked=busyRange||!history2Ready||!history2ArchiveReady;
 $('history2-policy-load').disabled=history2Pending||stopped||!token||!history2Ready||!history2ArchiveReady;
 for(const id of ['history2-policy-days','history2-policy-records','history2-policy-bytes']){$(id).disabled=policyLocked||!history2Policy;$(id+'-slider').disabled=$(id).disabled;}
 $('history2-policy-save').disabled=policyLocked||!history2PolicyDirty()||!history2PolicyLimits();
 if(typeof meshTab!=='undefined'&&meshTab==='settings'&&settingsCategory==='system')history2PolicyOnEntry();
}
function renderHistory2Storage(v){
 history2Long=!!v?.hot_limits;history2Ready=v?.state==='ready';history2ArchiveReady=history2Ready&&v?.archive?.state==='ready';
 const a=v?.archive;
 $('history2-archive-status').textContent=a?'Langzeitarchiv: '+a.state+' · '+a.files+(a.max_files?'/'+a.max_files:'')+' Abschnitte · '+a.runs+(a.max_runs?'/'+a.max_runs:'')+' verdichtete Läufe · '+(a.bytes/1048576).toFixed(2)+(a.max_bytes?'/'+(a.max_bytes/1048576).toFixed(0):'')+' MiB'+(a.error?' · '+a.error:''):'Langzeitarchiv nicht verfügbar.';
 if(a&&(a.error==='history_archive_limit'||a.max_files&&a.files>=a.max_files||a.max_runs&&a.runs>=a.max_runs||a.max_bytes&&a.bytes>=a.max_bytes))$('history2-archive-status').textContent+=' · Archivgrenze erreicht: keine automatische Archivlöschung. Betroffene Rohdaten werden nicht ohne Archivnachweis entfernt.';
 $('history2-storage').textContent=v?'Historie: '+(v.state==='validating'?'Validierung '+(v.startup_validated||0)+' / '+(v.startup_total||0):v.state)+' · '+v.records+' gespeicherte Läufe · '+(v.bytes/1048576).toFixed(2)+' MiB · '+v.pruned_this_process+' entfernt'+(v.hot_limits?' · 365 Tage Rohdaten · '+(v.cold_records||0)+' ausgelagert · 32 GiB gemeinsames Speicherbudget'+(v.cold_retention_error?' · Aufbewahrung: '+v.cold_retention_error:''):v.limits?' · Grenzen: '+v.limits.days+' Tage / '+v.limits.records+' Läufe / '+(v.limits.bytes/1048576).toFixed(2)+' MiB':'')+(v.last_write?' · letzter Schreibstatus: '+v.last_write:'')+(v.error?' · '+v.error:''):'Historienspeicher nicht verfügbar.';
}
function history2Key(m){return m.master_id+'|'+m.id}
function history2Label(m){
 const label=id=>dashLabel(dashboardData?.devices||[],id,m.master_id);
 const metric={peer_channel_width:'Peer-Kanalbreite',radio_channel_width:'Radio-Kanalbreite',max_data_rate_tx:'Max. PHY TX',max_data_rate_rx:'Max. PHY RX',icmp_mean_rtt:'ICMP – Zyklusmittelwert',icmp_loss:'ICMP – Zyklusverlust'}[m.metric]||m.metric;
 const scope=m.kind==='path'?'Konfiguriertes Ziel '+dashShort(m.scope_id)+' (Identität/Pfad unbestätigt)':(m.from?label(m.from):m.scope_id)+(m.to?' → '+label(m.to):'');
 return scope+' · '+metric+' · '+m.unit+(m.band?' · '+m.band:'')+(m.direction?' · '+m.direction:'')+' · Master '+dashShort(m.master_id)
}
function history2Reset(){
 if(!history2Kind().startsWith('archive_')&&!(history2Kind()==='legacy'?historyLong:history2Long)&&['90d','180d','365d'].includes(history2Window()))$('history2-window').value='30d';
 history2Catalog=[];history2Result=null;$('history2-series').replaceChildren();$('history2-buckets').replaceChildren();$('history2-points').replaceChildren();
 $('history2-status').textContent='Messreihen für den gewählten Zeitraum laden.';history2Toggle()
}
function history2Render(v){
 const fmt=t=>t?dashExactDate(t):'—';
 const val=x=>x==null?'—':String(x);
 const coverage=(v.archived?'Archiv: getrennte, unveränderliche Abschnitte · '+(v.archive_chunks||0)+' Abschnitte · Randabschnitte ausgelassen: '+(v.boundary_skipped||0)+' · ':'')+'Geprüfte Läufe: '+v.scanned+' · tatsächlicher Abrufbereich: '+fmt(v.oldest_scanned)+' – '+fmt(v.newest_scanned)+' · ungeklärte Snapshot-Lücken: '+v.unscoped_gaps+(v.truncated?' · Ergebnis begrenzt (Zeit-/Ausgabebudget), nicht vollständig':'');
 if(!v.request.series_id){
  history2Catalog=v.catalog||[];history2Result=null;
  const select=$('history2-series');select.replaceChildren();
  for(const m of history2Catalog){const o=node('option',history2Label(m));o.value=history2Key(m);select.append(o)}
  if(history2Catalog.length)select.value=history2Key(history2Catalog[0]);
  $('history2-buckets').replaceChildren();$('history2-points').replaceChildren();
  $('history2-status').textContent=history2Catalog.length+' Messreihen · '+coverage;return
 }
 history2Result=v;
 $('history2-status').textContent=(v.selected?history2Label(v.selected):'Keine belegte Reihe im Zeitraum')+' · '+coverage+' · Aggregationsintervall '+(v.bucket_seconds/60)+' Min. · nicht belegte Zeiträume werden nicht aufgefüllt.'+(v.points_truncated?' · Exaktwerte auf jüngste 200 begrenzt':'')+(v.archived?' · Keine Exaktwerte/Mediane aus verdichteten Daten; Fehlend zählt explizit fehlende Beobachtungen, nicht alle möglichen Abfragelücken.':'');
 const rows=(v.buckets||[]).map(b=>[fmt(b.start),String(b.segment),fmt(b.first)+' – '+fmt(b.last),String(b.valid),String(b.missing),val(b.min),v.archived?'Nicht gespeichert':val(b.median),val(b.max),Object.entries(b.categories||{}).map(([k,n])=>k+': '+n).join(' · ')||'—']);
 $('history2-buckets').replaceChildren(table(['UTC-Fenster','Segment','Beobachtet (UTC)','Gültig','Fehlend','Min','Median','Max','Diskrete Werte (Anzahl)'],rows));
 $('history2-points').replaceChildren(table(['Zeit (UTC)','Segment','Status','Wert','Run-ID'],(v.points||[]).map(p=>[fmt(p.at),String(p.segment),p.state,p.category||val(p.value),p.run_id])));
}
function canReadHistoryRange(kind){
 const available=kind.startsWith('archive_')?history2ArchiveReady:kind==='legacy'?historyReady:history2Ready;
 return available&&!history2Pending&&!busy&&!running&&!startPending&&!monitorPending&&!monitorActive()&&!stopped&&!!token;
}
async function requestHistoryRange(q){
 if(!canReadHistoryRange(q.kind))throw Error('Historienabfrage derzeit nicht verfügbar.');
 const at=epoch;history2Pending=true;setBusy(true);
 try{
  const v=await(await request('/api/history/range','POST',q)).json();
  if(at!==epoch||stopped)throw Error('Abfragekontext hat sich geändert.');
  if(v.schema_version!==1||v.request.kind!==q.kind||v.request.window!==q.window||(v.request.series_id||'')!==(q.series_id||'')||(v.request.master_id||'')!==(q.master_id||''))throw Error('Keine eindeutige Abfrageantwort.');
  return v
 }finally{history2Pending=false;setBusy(false)}
}
async function history2Load(selected){
 const q={kind:history2Kind(),window:history2Window()};
 if(!canReadHistoryRange(q.kind))return;
 if(selected){const m=history2Catalog.find(x=>history2Key(x)===$('history2-series').value);if(!m)return;q.master_id=m.master_id;q.series_id=m.id}
 history2Result=null;$('history2-buckets').replaceChildren();$('history2-points').replaceChildren();$('history2-status').textContent='Gespeicherte Daten werden geprüft …';
 const at=epoch;
 try{const v=await requestHistoryRange(q);if(at===epoch&&!stopped)history2Render(v)}
 catch(e){if(at===epoch&&!stopped)$('history2-status').textContent='Auswertung nicht verfügbar: '+e.message}
 finally{history2Toggle()}
}
$('history2-archive-build').onclick=async()=>{
 if($('history2-archive-build').disabled||!confirm('Vorhandene Rohdaten lokal verdichten? Keine Rohdaten werden gelöscht. Die Arbeit ist pro Aufruf begrenzt.'))return;
 history2Pending=true;setBusy(true);$('history2-archive-feedback').textContent='Archiv wird ergänzt …';
 try{const v=await(await request('/api/history/archive','POST',{confirmed:true})).json();$('history2-archive-feedback').textContent=v.added_runs+' Läufe verdichtet · '+v.remaining_raw_runs+' noch nicht archiviert'+(v.limited?' · Erneut aufrufen für weitere Daten.':' · Fertig.');history2Reset()}
 catch(e){$('history2-archive-feedback').textContent='Archivierung nicht vollständig: '+e.message}
 finally{history2Pending=false;setBusy(false);if(!stopped)await poll()}
};
function history2PolicyLimits(){
 const storageMiB=Number($('history2-policy-bytes').value),days=Number($('history2-policy-days').value),records=Number($('history2-policy-records').value);
 return [storageMiB,days,records].every(Number.isSafeInteger)&&storageMiB>=1&&storageMiB<=128&&days>=1&&days<=30&&records>=1&&records<=10000?{days,records,bytes:storageMiB*1048576}:null;
}
function history2PolicyDirty(){
 if(!history2Policy)return false;
 const n=history2Policy.next,miB=n.bytes/1048576,legacy=!Number.isSafeInteger(miB)||miB<1||miB>128;
 return $('history2-policy-days').value!==String(n.days)||$('history2-policy-records').value!==String(n.records)||$('history2-policy-bytes').value!==(legacy?'':String(miB));
}
function history2PolicyRender(v){
 history2Policy=v;
 $('history2-policy-load').hidden=true;
 const text=x=>x.days+' Tage / '+x.records+' Läufe / '+(Number.isSafeInteger(x.bytes/1048576)?(x.bytes/1048576)+' MiB':x.bytes+' Bytes');
 $('history2-policy-days').value=String(v.next.days);$('history2-policy-records').value=String(v.next.records);const storageMiB=v.next.bytes/1048576;const legacy=!Number.isSafeInteger(storageMiB)||storageMiB<1||storageMiB>128;$('history2-policy-bytes').value=legacy?'':String(storageMiB);
 syncStorageSliders();
 $('history2-policy-status').textContent='Aktiv: '+text(v.active)+' · Beim nächsten Start: '+text(v.next)+(v.restart_required?' · Neustart erforderlich.':' · Keine ausstehende Änderung.')+(legacy?' · Bisheriger Speicherwert: '+v.next.bytes+' Bytes. Bitte bei Änderung explizit einen ganzzahligen MiB-Wert wählen; nichts wurde umgerechnet oder gespeichert.':'');
}
async function history2PolicyAction(save){
 if((save?$('history2-policy-save'):$('history2-policy-load')).disabled)return;
 if(!save&&history2PolicyDirty()&&!confirm('Ungespeicherte Speichergrenzen verwerfen und neu laden?'))return;
 let body;
 if(save){
  const storageMiB=Number($('history2-policy-bytes').value);
  const limits={days:Number($('history2-policy-days').value),records:Number($('history2-policy-records').value),bytes:storageMiB*1048576};
  if(!Object.values(limits).every(Number.isSafeInteger)||limits.days<1||limits.days>30||limits.records<1||limits.records>10000||!Number.isSafeInteger(storageMiB)||storageMiB<1||storageMiB>128){$('history2-policy-status').textContent='Ungültige Aufbewahrungsgrenzen. Bitte korrigieren.';return}
  if(!confirm('Diese Aufbewahrung erst beim nächsten Start anwenden? Kleinere Grenzen können dann Rohdaten nach verifizierter Archivierung entfernen. Vorher sichern.'))return;
  body={confirmed:true,revision:history2Policy.revision,limits};
 }
 history2Pending=true;if(save)setBusy(true);else history2Toggle();const at=epoch;
 try{const v=await(await request('/api/history/policy',save?'POST':'GET',body)).json();if(at===epoch&&!stopped)history2PolicyRender(v)}
 catch(e){if(at===epoch&&!stopped){$('history2-policy-load').hidden=false;$('history2-policy-status').textContent='Speichergrenzen konnten nicht geladen oder gespeichert werden. Bitte erneut versuchen: '+e.message}}
 finally{history2Pending=false;if(save)setBusy(false);else history2Toggle()}
}
function syncStorageSliders(){
 for(const id of ['history2-policy-days','history2-policy-records','history2-policy-bytes']){
  const n=$(id),r=$(id+'-slider');r.value=n.value||r.max;r.setAttribute('aria-valuetext',n.value||'Altwert: explizite Auswahl erforderlich');
 }
}
function history2PolicyOnEntry(){if(!history2Policy&&!history2Pending&&!$('history2-policy-load').disabled&&$('history2-policy-load').hidden!==false)history2PolicyAction(false)}
for(const id of ['history2-policy-days','history2-policy-records','history2-policy-bytes']){
 $(id).oninput=()=>{syncStorageSliders();history2Toggle()};
 $(id+'-slider').oninput=()=>{$(id).value=$(id+'-slider').value;syncStorageSliders();history2Toggle()};
}
$('history2-policy-load').onclick=()=>history2PolicyAction(false);$('history2-policy-save').onclick=()=>history2PolicyAction(true);
$('history2-kind').onchange=history2Reset;$('history2-window').onchange=history2Reset;
$('history2-series').onchange=()=>{history2Result=null;$('history2-buckets').replaceChildren();$('history2-points').replaceChildren();$('history2-status').textContent='Auswertung für diese Messreihe laden.';history2Toggle()};
$('history2-catalog').onclick=()=>history2Load(false);$('history2-query').onclick=()=>history2Load(true);
$('history2-export').onclick=()=>{
 if(!history2Result||$('history2-export').disabled)return;
 const url=URL.createObjectURL(new Blob([JSON.stringify(history2Result,null,2)],{type:'application/json'})),a=node('a');
 a.href=url;a.download='fmhc-history-range.json';document.body.append(a);a.click();a.remove();setTimeout(()=>URL.revokeObjectURL(url),1000)
};
$('markdown').onclick=()=>download('/api/export/markdown','fmhc-report.md');
$('raw').onclick=()=>{if(confirm('Dieser lokale Export kann private IP- und MAC-Adressen enthalten. Nicht weitergeben oder hochladen. Fortfahren?'))download('/api/export/local','fmhc-local-private.json',{confirmed:true})};
addTarget('https://fritz.box:49443',true);
(async()=>{try{const session=await(await request('/api/session')).json();token=session.token;dashboardBuild={version:session.build_version,checkpoint:session.build_checkpoint,source_commit:session.source_commit};renderBuildVersion(session.build_version);renderServerMode(session.server_mode);renderCredentialProvider(session.credential_provider);toggle(false);await poll();if(typeof initManaged==='function')await initManaged();setInterval(poll,700);setInterval(()=>{if(!stopped)updateMapTiming()},1000)}catch(e){const message='Sitzung konnte nicht initialisiert werden. '+e.message;err(message);if(typeof meshMsg==='function')meshMsg(message);else setUIFeedback('managed-message',message)}})();