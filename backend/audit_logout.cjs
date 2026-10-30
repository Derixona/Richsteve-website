const fs=require('fs'),vm=require('vm'),assert=require('assert');
const template=fs.readFileSync('../frontend/templates/dashboard-layout.html','utf8');
const marker=template.indexOf('.getElementById("logoutBtn")');
const start=template.lastIndexOf('document',marker);
const script=template.slice(start,template.indexOf('const layoutToken',marker));
(async()=>{
 for(const outcome of ['server failure','network failure','success']) {
  let callback;const storage={token:'audit-session',role:'student'};
  const store={getItem:k=>storage[k],removeItem:k=>delete storage[k]};
  const window={location:{href:'/student/dashboard'}};
  vm.runInNewContext(script,{document:{getElementById:()=>({addEventListener:(_,fn)=>callback=fn})},localStorage:store,sessionStorage:store,window,showToast:()=>{},fetch:async()=>{if(outcome==='network failure')throw Error('offline');return {ok:outcome==='success'}}});
  await callback({preventDefault(){}});
  if(outcome==='success'){assert.equal(window.location.href,'/login');assert.equal(storage.token,undefined)}
  else {assert.equal(window.location.href,'/student/dashboard',outcome+' falsely redirected as logged out');assert.equal(storage.token,'audit-session',outcome+' discarded ability to retry revocation')}
 }
 console.log('PASS logout success, server failure, network failure');
})().catch(e=>{console.error(e.message);process.exit(1)});
