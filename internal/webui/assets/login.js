'use strict';
const input=document.getElementById('login-password'),toggle=document.getElementById('login-toggle'),submit=document.getElementById('login-submit'),status=document.getElementById('login-status');
// Safari may keep the layout viewport tall while its keyboard covers the
// visual viewport. Keep the form at the top without preventing normal scrolling.
function fitLoginViewport(){const v=window.visualViewport;if(v&&v.scale===1)document.body.style.setProperty('--login-height',Math.floor(Math.min(v.height,window.innerHeight))+'px');else document.body.style.removeProperty('--login-height')}
window.visualViewport?.addEventListener('resize',fitLoginViewport);
window.addEventListener('resize',fitLoginViewport);fitLoginViewport();
toggle.onclick=()=>{const show=input.type==='password';input.type=show?'text':'password';toggle.setAttribute('aria-pressed',String(show));toggle.setAttribute('aria-label',show?'Passwort verbergen':'Passwort anzeigen')};
let pending=false,deadline=0,countdown;
function wait(seconds){
 deadline=Date.now()+seconds*1000;
 clearInterval(countdown);
 function tick(){
  const remaining=Math.max(0,Math.ceil((deadline-Date.now())/1000));
  submit.disabled=remaining>0;
  if(remaining)status.textContent='Erneuter Versuch in '+remaining+' s.';
  else{clearInterval(countdown);status.textContent='Du kannst dich erneut anmelden.'}
 }
 tick();countdown=setInterval(tick,200);
}
document.getElementById('login-form').onsubmit=async event=>{
 event.preventDefault();
 if(pending||Date.now()<deadline)return;
 pending=true;submit.disabled=true;
 try{
  const response=await fetch('/api/login',{method:'POST',headers:{'Content-Type':'application/json','X-FMHC-Login':'1'},body:JSON.stringify({password:input.value}),credentials:'same-origin',mode:'same-origin',referrerPolicy:'same-origin',cache:'no-store'});
  if(response.ok){location.replace('/');return}
  input.value='';
  if(response.status===401||response.status===429){
   const seconds=Number(response.headers.get('Retry-After'))||1;
   wait(seconds);
   return;
  }
  status.textContent='Anmeldung nicht möglich (HTTP '+response.status+').';
 }catch{input.value='';status.textContent='Server nicht erreichbar. Erneut versuchen.'}
 finally{pending=false;if(Date.now()>=deadline)submit.disabled=false}
};
