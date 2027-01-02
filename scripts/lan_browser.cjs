'use strict';
// Actual FMHC executable and Chromium with cookie-based HTTP authentication.
const assert=require('node:assert/strict');
const fs=require('node:fs/promises');
const {spawn,spawnSync}=require('node:child_process');
const net=require('node:net');
const http=require('node:http');
const os=require('node:os');
const path=require('node:path');
const {setTimeout:delay}=require('node:timers/promises');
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
function probe(url){
 return new Promise((resolve,reject)=>{
  const req=http.get(url,{agent:false,timeout:2000},res=>{
   res.resume();res.on('end',()=>resolve({status:res.statusCode}));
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
  let password='Synthetic test password';
  const port=await freePort();
  await fs.writeFile(path.join(root,'fmhc.ini'),'[Server]\nLocalhostOnly='+(!lan)+'\nPort='+port+'\n');
  const cli=(...args)=>spawnSync(bin,[...args,'--data-dir',data],{encoding:'utf8',timeout:15000,input:''});
  assert.notEqual(cli('--no-browser').status,0,'uninitialized server must fail closed');
  assert.notEqual(cli('--init-lan','--password','').status,0,'empty parameter');
  assert.notEqual(cli('--init-lan').status,0,'noninteractive missing password');
  assert.equal(cli('--init-lan','--password',password).status,0,'offline setup failed');
  assert.notEqual(cli('--init-lan','--password',password).status,0,'init must not overwrite');
  const lanIP=Object.values(os.networkInterfaces()).flat().find(x=>x.family==='IPv4'&&!x.internal&&/^(10\.|192\.168\.|172\.(1[6-9]|2[0-9]|3[01])\.)/.test(x.address))?.address;
  const base='http://'+(lan&&lanIP?lanIP:'127.0.0.1')+':'+port;
  server=spawn(bin,['--no-browser','--data-dir',data],{stdio:['ignore','ignore','pipe']});
  server.stderr.on('data',chunk=>{serverError=(serverError+chunk.toString()).slice(-2000)});
  const first=await until(async()=>{
   if(server.exitCode!==null)throw Error('FMHC '+(lan?'LAN':'loopback')+' server exited: '+serverError);
   try{return await probe(base+'/')}catch{return null}
  },'FMHC startup');
  assert.equal(first.status,200,'anonymous login document');
  assert.equal((await probe(base+'/api/status')).status,401,'anonymous status boundary');
  assert.notEqual(cli('--reset-password','--password',password).status,0,'running process must block recovery');
  const args=['--headless','--no-sandbox','--disable-dev-shm-usage','--no-first-run','--no-default-browser-check','--no-proxy-server','--remote-debugging-port=0','--user-data-dir='+profile];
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
  let id=0;
  const pending=new Map(),statuses=new Map();
  function send(method,params={}){
   const current=++id;
   return new Promise((resolve,reject)=>{pending.set(current,{resolve,reject});ws.send(JSON.stringify({id:current,method,params}))});
  }
  ws.addEventListener('message',event=>{
   const m=JSON.parse(event.data);
   if(m.id){const p=pending.get(m.id);pending.delete(m.id);if(p){if(m.error)p.reject(Error(m.error.message));else p.resolve(m.result)};return}
   const p=m.params;
   if(m.method==='Network.requestWillBeSent'&&p.redirectResponse?.url===base+'/login')statuses.set('/login',p.redirectResponse.status);
   if(m.method==='Network.responseReceived'&&(p.response.url.startsWith(base+'/api/')||p.response.url===base+'/login')){
    const name=new URL(p.response.url).pathname;
    statuses.set(name,p.response.status);
   }
  });
  await send('Network.enable');
  await send('Page.enable');
  await send('Page.navigate',{url:base+'/'});
  const evaluate=async expression=>(await send('Runtime.evaluate',{expression,returnByValue:true})).result?.value;
  async function login(){
   await until(async()=>await evaluate("document.readyState==='complete' && !!document.getElementById('login-password')"),'Login page');
   assert.equal(await evaluate("document.querySelector('input[name=username][autocomplete=username]')?.value"),"fmhc");
   assert.equal(await evaluate("!!document.querySelector('.signin img') && document.querySelectorAll('#login-form input:not([type=hidden])').length===2 && document.querySelector('#login-form input[name=csrf][type=hidden]').value.length===64 && document.getElementById('login-form').method==='post' && new URL(document.getElementById('login-form').action).pathname==='/login' && document.getElementById('login-password').name==='password' && document.getElementById('login-password').autocomplete==='current-password' && document.getElementById('login-password').placeholder==='Passwort eingeben'"),true);
   await evaluate("document.getElementById('login-password').focus();true");
   await send('Input.insertText',{text:password});
   assert.equal(await evaluate("document.getElementById('login-password').value.length"),password.length,'real browser password input');
   const point=await evaluate("(()=>{const b=document.getElementById('login-submit');b.scrollIntoView({block:'center'});const r=b.getBoundingClientRect();return {x:r.x+r.width/2,y:r.y+r.height/2}})()");
   await send('Input.dispatchMouseEvent',{type:'mousePressed',...point,button:'left',clickCount:1});
   await send('Input.dispatchMouseEvent',{type:'mouseReleased',...point,button:'left',clickCount:1});
   try{await until(async()=>{
    const message=await evaluate("document.getElementById('managed-message')?.textContent||''");
    if(message?.includes('Sitzung konnte nicht initialisiert werden'))throw Error(message);
    return ['/api/session','/api/managed','/api/status'].every(p=>statuses.get(p)===200)&&message&&!message.includes('Lokale Einrichtung wird geladen');
   },'Authenticated UI startup')}catch(e){const diagnostic=await evaluate("({path:location.pathname,loginStatus:document.getElementById('login-status')?.textContent||'',submitDisabled:document.getElementById('login-submit')?.disabled,ready:document.readyState})");throw Error(e.message+' '+JSON.stringify({diagnostic,statuses:[...statuses]}))}
  }
  await until(async()=>await evaluate("document.readyState==='complete' && !!document.getElementById('login-password')"),'Login layout');
  for(const [width,height,mobile] of [[1280,800,false],[390,844,true],[390,340,true]]){
   await send('Emulation.setDeviceMetricsOverride',{width,height,mobile,deviceScaleFactor:1});
   await until(async()=>await evaluate("innerWidth==="+width+" && innerHeight==="+height),'Login viewport');
   const fits="document.documentElement.scrollWidth<=innerWidth && document.documentElement.scrollHeight<=innerHeight && document.querySelector('#login-submit').getBoundingClientRect().bottom<=innerHeight";
   try{await until(async()=>await evaluate(fits),'Login fits viewport '+width+'x'+height,3000)}catch(e){const metrics=await evaluate("JSON.stringify({w:innerWidth,h:innerHeight,sw:document.documentElement.scrollWidth,sh:document.documentElement.scrollHeight,main:document.querySelector('main').getBoundingClientRect().toJSON(),panel:document.querySelector('.auth-panel').getBoundingClientRect().toJSON(),submit:document.querySelector('#login-submit').getBoundingClientRect().toJSON(),visual:visualViewport.height,layout:getComputedStyle(document.querySelector('main')).minHeight})");throw Error(e.message+' '+metrics)}
   if(mobile)assert.equal(await evaluate("document.querySelector('.auth-panel').getBoundingClientRect().top<=20 && document.activeElement.id!=='login-password'"),true,'Mobile login compact, no autofocus');
  }
  await send('Emulation.clearDeviceMetricsOverride');
  await login();
  assert.equal(statuses.get('/login'),303);
  assert.equal(await evaluate("document.cookie.includes('fmhc_session')"),false,'HttpOnly');
  console.log('FMHC_BROWSER_'+(lan?'LAN_HTTP_SESSION':'LOCALHOST_HTTP_SESSION')+'=PASS');
  // Same browser reload retains the session; no certificate/Basic Auth dialog.
  statuses.clear();
  await send('Page.reload');
  await until(async()=>statuses.get('/api/session')===200&&statuses.get('/api/status')===200,'Session reload');
  // Actual write through browser transport; no device operation occurs on an empty profile.
  const mutation=await send('Runtime.evaluate',{expression:"request('/api/monitor/stop','POST',{}).then(()=>200,e=>e.httpStatus)",awaitPromise:true,returnByValue:true});
  assert.notEqual(mutation.result.value,403,'authorized browser mutation');
  assert.notEqual(mutation.result.value,401,'authorized browser mutation');
  // Exercise browser-generated privacy-suppressed Origin as well.
  const privacyMutation=await send('Runtime.evaluate',{expression:"fetch('/api/monitor/stop',{method:'POST',mode:'same-origin',credentials:'same-origin',referrerPolicy:'no-referrer',headers:{'X-FMHC-Token':token,'Content-Type':'application/json'},body:'{}'}).then(r=>r.status)",awaitPromise:true,returnByValue:true});
  assert.notEqual(privacyMutation.result.value,403,'privacy-policy browser mutation');
  assert.notEqual(privacyMutation.result.value,401,'privacy-policy browser mutation');
  await evaluate("meshNav('settings');true");
  assert.equal(await evaluate("document.getElementById('admin-security').hidden"),false);
  const next='y';
  await evaluate("document.getElementById('admin-password-current').value="+JSON.stringify(password)+";document.getElementById('admin-password-new').value="+JSON.stringify(next)+";document.getElementById('admin-password-repeat').value="+JSON.stringify(next)+";document.getElementById('admin-password-repeat').dispatchEvent(new Event('input'));document.getElementById('admin-password-save').click();true");
  await until(async()=>await evaluate("document.getElementById('admin-password-relogin')?.hidden===false"),'Password change UI');
  assert.equal(statuses.get('/api/admin/password'),200);
  password=next;statuses.clear();
  await evaluate("document.getElementById('admin-password-relogin').click();true");
  await login();
  await evaluate("document.getElementById('auth-logout').click();true");
  await until(async()=>await evaluate("!!document.querySelector('.fmhc-confirm[open]')"),'Logout confirmation');
  await evaluate("document.querySelector('.fmhc-confirm .mesh2-reconnect-footer button:last-child').click();true");
  await until(async()=>await evaluate("!!document.getElementById('login-password')"),'Logout');
  assert.equal(statuses.get('/api/logout'),200);
  console.log('FMHC_BROWSER_ADMIN_PASSWORD_CHANGE=PASS');
  await stop(server);
  assert.equal(cli('--reset-password','--password','Synthetic reset password').status,0,'offline reset');
 }finally{
  if(ws)ws.close();
  await stop(browser);await stop(server);await fs.rm(root,{recursive:true,force:true,maxRetries:10,retryDelay:200});
 }
}
(async()=>{await run(false);await run(true)})().catch(e=>{console.error(e.message);process.exitCode=1});
