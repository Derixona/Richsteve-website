// Local synthetic component regression: never signs in, uploads real files or uses credentials.
// BASE=http://localhost:3003 node frontend/tests/e2e/student_upload_policy.cjs
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),os=require('node:os');
const base=process.env.BASE||'http://localhost:3003';assert(['localhost','127.0.0.1','[::1]'].includes(new URL(base).hostname));
const out=process.env.UPLOAD_POLICY_OUTPUT_DIR||fs.mkdtempSync(path.join(os.tmpdir(),'student-upload-policy-'));fs.mkdirSync(out,{recursive:true});
(async()=>{const browser=await chromium.launch({headless:true,...(process.env.CHROMIUM_PATH?{executablePath:process.env.CHROMIUM_PATH,args:['--no-sandbox']}: {})});try{
 const p=await browser.newPage({viewport:{width:1100,height:850}}),errors=[],writes=[];p.on('pageerror',e=>errors.push(e.message));p.setDefaultTimeout(8000);
 await p.route('**/*',route=>{
  const u=new URL(route.request().url());if(u.origin!==new URL(base).origin)return route.abort();
  if(u.pathname==='/__student-upload-policy')return route.fulfill({contentType:'text/html',body:'<!doctype html><html><head><meta name="viewport" content="width=device-width, initial-scale=1"><link rel="stylesheet" href="/static/css/styles.css"><link rel="stylesheet" href="/static/css/dashboard-theme.css"></head><body class="portal"><main class="workspace"><div class="stack" id="test-host"></div></main></body></html>'});
  const send=data=>route.fulfill({contentType:'application/json',body:JSON.stringify(data)});
  if(u.pathname==='/classes')return send([{id:1,name:'Primary 4'}]);
  if(u.pathname==='/academic/sessions')return send([{id:1,name:'2026/2027'}]);
  if(route.request().method()!=='GET')writes.push(u.pathname);
  return route.continue();
 });
 await p.goto(base+'/__student-upload-policy');
 await p.evaluate(async()=>{const m=await import('/static/js/portal/account-forms.js');document.querySelector('#test-host').append(m.AvatarForm({Role:'student'}))});
 assert.equal(await p.locator('input[type=file]').count(),0);await p.getByText(/No photograph or file is required/).waitFor();
 await p.evaluate(async()=>{const m=await import('/static/js/portal/account-setup.js');m.openAccountSetup({Role:'student',NeedsPhoto:true,NeedsPassword:true},{logout:()=>{window.logoutCalled=true}})});
 await p.getByRole('dialog',{name:'Student portal not active'}).waitFor();assert.equal(await p.locator('dialog input').count(),0);await p.getByRole('button',{name:'Log out',exact:true}).click();assert(await p.evaluate(()=>window.logoutCalled));await p.getByRole('button',{name:'Close dialog'}).click();
 for(const role of ['teacher','parent','admin','staff']){
  await p.evaluate(async role=>{const m=await import('/static/js/portal/account-forms.js');document.querySelector('#test-host').replaceChildren(m.AvatarForm({Role:role}))},role);
  assert.equal(await p.locator('input[type=file][name=avatar]').count(),1);assert.equal(await p.getByRole('button',{name:'Upload Avatar'}).count(),1);
 }
 await p.evaluate(async()=>{document.querySelector('#test-host').innerHTML='<form id="registration-form"><input type="file" name="avatar"><input type="file" name="academic_result"></form>';const m=await import('/static/js/public/registration.js');m.init()});
 assert.equal(await p.locator('input[type=file]').count(),0);await p.getByRole('link',{name:'Register a parent account'}).waitFor();
 await p.evaluate(async()=>{const m=await import('/static/js/portal/office.js');m.mountPendingRegistrations(document.querySelector('#test-host'))});
 await p.getByText(/Student self-registration review is retired/).waitFor();assert.equal(await p.locator('input[type=file]').count(),0);assert.equal(await p.getByRole('button',{name:/approve/i}).count(),0);
 await p.evaluate(async()=>{document.querySelector('#test-host').replaceChildren();const m=await import('/static/js/portal/family-office.js');m.openStudentRecordImport(()=>{})});
 await p.getByRole('dialog',{name:'Add / import student records'}).waitFor();const file=p.locator('input[type=file]');assert.equal(await file.count(),1);assert.equal(await file.getAttribute('accept'),'.csv,text/csv');assert.equal(await p.locator('input[name=avatar]').count(),0);await p.getByText(/Do not add passport, image, document or file-link columns/).waitFor();
 for(const theme of ['light','dark']){await p.evaluate(async t=>(await import('/static/js/core/theme.js')).setTheme(t),theme);await p.screenshot({path:path.join(out,'records-only-import-'+theme+'.png')})}
 for(const width of [768,390,320]){await p.setViewportSize({width,height:850});assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'overflow at '+width)}
 assert.deepEqual(writes,[]);assert.deepEqual(errors,[]);console.log('PASS: no student avatar/settings/onboarding or retired application upload controls; other roles keep avatar forms; office import offers CSV only, correct supported columns and no photo requirement; both themes and responsive widths; no write requests. Output: '+out);
 }finally{await browser.close()}})().catch(e=>{console.error(e);process.exitCode=1});
