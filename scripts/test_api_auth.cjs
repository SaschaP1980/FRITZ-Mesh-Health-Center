'use strict';
// Test the actual shared transport and bootstrap functions, isolated from the DOM.
const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');
const source=fs.readFileSync('internal/webui/assets/app.js','utf8');
const transport=source.slice(source.indexOf('async function request('),source.indexOf('\nfunction table(',source.indexOf('async function request(')));
const bootstrap=source.slice(source.lastIndexOf('(async()=>{try{const session='));
assert.ok(transport.startsWith('async function request(')&&bootstrap.startsWith('(async()=>'));
(async()=>{
 const calls=[],errors=[],managed=[];
 const ctx=vm.createContext({token:'fixture-token',fetch:async(path,options)=>{calls.push({path,options});return {ok:true,status:200}},
  err:message=>errors.push(message),meshMsg:message=>managed.push(message)});
 vm.runInContext(transport,ctx);
 await vm.runInContext("request('/api/session')",ctx);
 await vm.runInContext("request('/api/managed/edit','POST',{confirmed:true},'fixture-run')",ctx);
 for(const {options} of calls){
  assert.equal(options.credentials,'same-origin','FMHC-53 keep browser session cookie for same-origin APIs');
  assert.equal(options.mode,'same-origin','FMHC-53 prevent cross-origin API transport');
  assert.equal(options.cache,'no-store');
  assert.equal(options.referrerPolicy,'same-origin');
  assert.equal(options.headers['X-FMHC-Token'],'fixture-token');
 }
 assert.equal(calls[1].options.headers['X-FMHC-Run-ID'],'fixture-run');
 assert.equal(calls[1].options.headers['Content-Type'],'application/json');
 assert.equal(calls[1].options.body,'{"confirmed":true}');
 ctx.fetch=async()=>({ok:false,status:401});
 await vm.runInContext(bootstrap,ctx);
 assert.equal(errors.length,1);
 assert.equal(managed.length,1,'FMHC-53 startup failure must replace visible loading message');
 assert.match(managed[0],/HTTP 401/);
 assert.equal(managed[0],errors[0]);
 console.log('FMHC_API_AUTH_TRANSPORT=PASS');
})().catch(e=>{console.error(e);process.exitCode=1});
