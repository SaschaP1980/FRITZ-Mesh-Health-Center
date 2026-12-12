'use strict';
// State/handler contract on a minimal synthetic DOM. Not a real browser test.
const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');
const source=fs.readFileSync('internal/webui/assets/app.js','utf8');
class Element {
 constructor(tag){this.tagName=tag;this.textContent='';this.children=[];this.handlers={};this.checked=false;this.disabled=false;this._value='';this.parent=null;this.classes=new Set();this.classList={add:x=>this.classes.add(x),remove:x=>this.classes.delete(x),contains:x=>this.classes.has(x)}}
 append(...nodes){for(const n of nodes){n.parent=this;this.children.push(n)}}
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
}
const elements=new Map();
const doc={createElement:tag=>new Element(tag),getElementById:id=>{if(!elements.has(id))elements.set(id,new Element(id.startsWith('vantage-')?'select':'div'));return elements.get(id)}};
const context=vm.createContext({document:doc,URL,confirm:()=>true,fetch:()=>new Promise(()=>{}),console,setTimeout(){},setInterval(){}});
vm.runInContext(source+`
token='test-token';toggle(false);
const check=(condition,message)=>{if(!condition)throw Error(message)};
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
`,context);
assert.equal(elements.get('targets').children.length,3);
assert.doesNotMatch(fs.readFileSync('internal/webui/assets/index.html','utf8'), /id="confirm"/);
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
 console.log('FMHC_ONBOARDING_UI_STATE=PASS (synthetic DOM, no real browser)');
})().catch(e=>{console.error(e);process.exitCode=1});
