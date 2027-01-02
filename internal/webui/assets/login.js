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
const retry=Number(status.dataset.retry)||0;if(retry>0)wait(retry);
document.getElementById('login-form').onsubmit=event=>{
 if(pending||Date.now()<deadline){event.preventDefault();return}
 pending=true;
 // Preserve a password input for the browser's credential submission heuristic.
 input.type='password';
 submit.disabled=true;
};
// A restored page must permit a fresh login after logout/back navigation.
window.addEventListener('pageshow',event=>{if(event.persisted){pending=false;if(Date.now()>=deadline)submit.disabled=false}});
