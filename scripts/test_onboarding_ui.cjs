'use strict';
// State/handler contract on a minimal synthetic DOM. Not a real browser test.
const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');
const source=fs.readFileSync('internal/webui/assets/app.js','utf8');
class Element {
 constructor(tag){this.tagName=tag;this.children=[];this.handlers={};this.checked=false;this.disabled=false;this._value='';this.parent=null;this.classList={add(){},remove(){}}}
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
$('confirm').checked=true;toggle(false);check(!$('start').disabled,'confirmed run ready');setBusy(true);check($('start').disabled,'busy prevents discovery');setBusy(false);
check(!currentConfig().targets[1].fingerprint,'no observation trust propagation');
const authCfg=authTestConfig(slave);
check(authCfg.auth_only&&authCfg.targets.length===1&&authCfg.targets[0].endpoint===slave.getTarget().endpoint&&!authCfg.probe&&authCfg.measurement_context.source_target===0,'targeted auth mode scope');
check(authText({outcome:'auth_digest_rejected',initial_http_status:401,final_http_status:401,retry_attempted:true,scheme:'digest',algorithm:'SHA-256',qop:'auth'}).includes('401 → 401'),'auth diagnostic display');
check(authText({outcome:'read_without_challenge'}).includes('nicht geprüft'),'public read not mislabeled authenticated');
`,context);
assert.equal(elements.get('targets').children.length,3);
console.log('FMHC_ONBOARDING_UI_STATE=PASS (synthetic DOM, no real browser)');
