'use strict';
// Actual FMHC executable + a fresh Chromium profile. Only the initial document
// challenge receives credentials via CDP; API/asset requests must reuse browser auth.
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const {spawn,spawnSync}=require('node:child_process');
const net=require('node:net');
const http=require('node:http');
const https=require('node:https');
const os=require('node:os');
const path=require('node:path');
const {setTimeout:delay}=require('node:timers/promises');
const {createHash,X509Certificate}=require('node:crypto');
const executable=path.resolve(process.argv[2]||'');
const chrome=['google-chrome','chromium','chromium-browser'].find(n=>spawnSync('which',[n],{stdio:'ignore'}).status===0);
assert.ok(chrome,'Chromium required');
assert.equal(typeof WebSocket,'function','Node WebSocket required');
async function until(fn,label,ms=20000){
 const deadline=Date.now()+ms;
 while(Date.now()<deadline){const result=await fn();if(result)return result;await delay(100)}
 throw Error(label+' timed out');
}
async function freePort(){
 const listener=net.createServer();
 await new Promise((resolve,reject)=>listener.once('error',reject).listen(0,'127.0.0.1',resolve));
 const port=listener.address().port;
 await new Promise(resolve=>listener.close(resolve));
 return port;
}
function probe(url,ca){
 return new Promise((resolve,reject)=>{
  const client=ca?https:http;
  const req=client.get(url,{ca,agent:false,timeout:2000},res=>{
   const cert=ca?res.socket.getPeerCertificate():null;
   const pin=cert?createHash('sha256').update(new X509Certificate(cert.raw).publicKey.export({type:'spki',format:'der'})).digest('base64'):null;
   res.resume();res.on('end',()=>resolve({status:res.statusCode,pin}));
  });
  req.on('error',reject);req.on('timeout',()=>req.destroy(Error('probe timeout')));
 });
}
async function stop(child){
 if(!child||child.exitCode!==null||child.signalCode!==null)return;
 child.kill('SIGTERM');
 await Promise.race([new Promise(resolve=>child.once('exit',resolve)),delay(3000)]);
 if(child.exitCode===null&&child.signalCode===null){child.kill('SIGKILL');await new Promise(resolve=>child.once('exit',resolve))}
}
async function run(lan){
 const root=await fs.mkdtemp(path.join(os.tmpdir(),'fmhc-browser-'));
 let server,browser,ws,serverError='';
 try{
  const bin=path.join(root,'fmhc'),data=path.join(root,'data'),profile=path.join(root,'chrome');
  await fs.copyFile(executable,bin);await fs.chmod(bin,0o700);
  let password,ca;
  if(lan){
   const init=spawnSync(bin,['--init-lan','--data-dir',data],{encoding:'utf8',timeout:15000});
   assert.equal(init.status,0,'offline LAN setup failed');
   password=init.stdout.match(/Einmaliges Passwort [^:\n]+:\s*([a-f0-9]{48})/)?.[1];
   const cert=init.stdout.match(/Oeffentliches CA-Zertifikat zur Vertrauensinstallation:\s*([^\r\n]+)/)?.[1];
   assert.ok(password&&cert,'offline LAN setup output invalid');
   ca=await fs.readFile(cert.trim());
  }
  const port=await freePort();
  await fs.writeFile(path.join(root,'fmhc.ini'),'[Server]\nLocalhostOnly='+(!lan)+'\nPort='+port+'\n');
  const base=(lan?'https':'http')+'://127.0.0.1:'+port;
  server=spawn(bin,['--no-browser','--data-dir',data],{stdio:['ignore','ignore','pipe']});
  server.stderr.on('data',chunk=>{serverError=(serverError+chunk.toString()).slice(-2000)});
  const first=await until(async()=>{
   if(server.exitCode!==null)throw Error('FMHC '+(lan?'LAN':'loopback')+' server exited: '+serverError);
   try{return await probe(base+'/',ca)}catch{return null}
  },'FMHC startup');
  assert.equal(first.status,lan?401:200,'anonymous document boundary');
  // Node independently verified the generated CA and hostname above. Chromium
  // gets an exception only for this test server's exact leaf SPKI, not all TLS.
  const args=['--headless','--no-sandbox','--disable-dev-shm-usage','--no-first-run','--no-default-browser-check','--no-proxy-server','--remote-debugging-port=0','--user-data-dir='+profile];
  if(lan)args.push('--ignore-certificate-errors-spki-list='+first.pin);
  browser=spawn(chrome,[...args,'about:blank'],{stdio:'ignore'});
  const debugPort=await until(async()=>{
   if(browser.exitCode!==null)throw Error('Chromium exited');
   try{return (await fs.readFile(path.join(profile,'DevToolsActivePort'),'utf8')).split('\n')[0]}catch{return null}
  },'Chromium startup');
  const target=await until(async()=>{
   try{return (await (await fetch('http://127.0.0.1:'+debugPort+'/json/list')).json()).find(x=>x.type==='page')}catch{return null}
  },'Chromium target');
  ws=new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((resolve,reject)=>{ws.addEventListener('open',resolve,{once:true});ws.addEventListener('error',reject,{once:true})});
  let id=0,authCount=0,protocolError,allowReauth=false;
  const pending=new Map(),statuses=new Map();
  function send(method,params={}){
   const current=++id;
   return new Promise((resolve,reject)=>{pending.set(current,{resolve,reject});ws.send(JSON.stringify({id:current,method,params}))});
  }
  function background(p){p.catch(e=>{protocolError=e})}
  ws.addEventListener('message',event=>{
   const m=JSON.parse(event.data);
   if(m.id){const p=pending.get(m.id);pending.delete(m.id);if(p){if(m.error)p.reject(Error(m.error.message));else p.resolve(m.result)};return}
   const p=m.params;
   if(m.method==='Fetch.requestPaused')background(send('Fetch.continueRequest',{requestId:p.requestId}));
   if(m.method==='Fetch.authRequired'){
    const initial=lan&&p.resourceType==='Document'&&p.request.url===base+'/'&&(authCount===0||(allowReauth&&authCount===1));
    if(initial)authCount++;
    background(send('Fetch.continueWithAuth',{requestId:p.requestId,authChallengeResponse:initial?{response:'ProvideCredentials',username:'admin',password}:{response:'CancelAuth'}}));
   }
   if(m.method==='Network.responseReceived'&&p.response.url.startsWith(base+'/api/')){
    const name=new URL(p.response.url).pathname;
    statuses.set(name,p.response.status);
   }
  });
  await send('Network.enable');
  await send('Page.enable');
  if(lan)await send('Fetch.enable',{handleAuthRequests:true});
  await send('Page.navigate',{url:base+'/'});
  const result=await until(async()=>{
   if(protocolError)throw protocolError;
   const x=await send('Runtime.evaluate',{expression:"document.getElementById('managed-message')?.textContent||''",returnByValue:true});
   const message=x.result?.value||'';
   if(statuses.get('/api/session')===401)throw Error('Browser API session returned 401 after document login');
   if(message.includes('Sitzung konnte nicht initialisiert werden'))throw Error('Browser startup failed: '+message);
   if(['/api/session','/api/managed','/api/status'].every(p=>statuses.get(p)===200)&&message&&!message.includes('Lokale Einrichtung wird geladen'))return message;
   return null;
  },'Authenticated UI startup');
  assert.equal(authCount,lan?1:0,'unexpected login challenge count');
  assert.ok(result,'managed setup status resolved');
  console.log('FMHC_BROWSER_'+(lan?'LAN_HTTPS_BASIC_AUTH':'LOCALHOST_HTTP')+'=PASS');
  const evaluate=async expression=>(await send('Runtime.evaluate',{expression,returnByValue:true})).result?.value;
  if(!lan){
   assert.equal(await evaluate("document.getElementById('admin-security').hidden"),true,'local mode has no administrator rotation UI');
  }else{
   assert.equal(await evaluate("document.getElementById('admin-initial-notice').hidden"),false,'initial-password prompt visible');
   const next='Synthetic browser passphrase 01';
   await evaluate("document.getElementById('admin-initial-open').click();document.getElementById('admin-password-current').value="+JSON.stringify(password)+";document.getElementById('admin-password-new').value="+JSON.stringify(next)+";document.getElementById('admin-password-repeat').value="+JSON.stringify(next)+";document.getElementById('admin-password-save').click();true");
   await until(async()=>await evaluate("!document.getElementById('admin-password-relogin').hidden"),'Password change UI');
   assert.equal(statuses.get('/api/admin/password'),200,'password change API');
   assert.equal(await evaluate("['admin-password-current','admin-password-new','admin-password-repeat'].every(id=>!document.getElementById(id).value)"),true,'password inputs cleared');
   password=next;allowReauth=true;statuses.clear();
   await evaluate("document.getElementById('admin-password-relogin').click();true");
   await until(async()=>statuses.get('/api/session')===200&&statuses.get('/api/managed')===200&&statuses.get('/api/status')===200&&await evaluate("document.getElementById('admin-initial-notice')?.hidden===true"),'Browser reauthentication after password change');
   assert.equal(authCount,2,'new document authentication');
   console.log('FMHC_BROWSER_ADMIN_PASSWORD_CHANGE=PASS');
  }
 }finally{
  if(ws)ws.close();
  await stop(browser);await stop(server);await fs.rm(root,{recursive:true,force:true,maxRetries:10,retryDelay:200});
 }
}
(async()=>{await run(false);await run(true)})().catch(e=>{console.error(e.message);process.exitCode=1});
