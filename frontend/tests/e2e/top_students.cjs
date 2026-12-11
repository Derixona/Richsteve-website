// Synthetic class-teacher dashboard test: no login or live school records.
// From backend: TOP_STUDENTS_SNAPSHOT_DIR=/tmp/leaders go test ./handlers -run TestTopStudentsHook -count=1
// From root: TOP_STUDENTS_SNAPSHOT_DIR=/tmp/leaders node frontend/tests/e2e/top_students.cjs
// Optional PLAYWRIGHT_MODULE, CHROMIUM_PATH, TOP_STUDENTS_OUTPUT_DIR.
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const fs=require('node:fs'),path=require('node:path'),os=require('node:os'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'../..'),snapshots=process.env.TOP_STUDENTS_SNAPSHOT_DIR;
assert(snapshots,'Generate synthetic snapshots first');
const out=process.env.TOP_STUDENTS_OUTPUT_DIR||fs.mkdtempSync(path.join(os.tmpdir(),'top-students-'));fs.mkdirSync(out,{recursive:true});
const origin='https://top-students.example.invalid';
(async()=>{
 const browser=await chromium.launch({headless:true,...(process.env.CHROMIUM_PATH?{executablePath:process.env.CHROMIUM_PATH,args:['--no-sandbox','--disable-dev-shm-usage']}: {})});
 try{
  let state='published',failure=false,count=5,requests=0,delayTerm=0,termsFailure=false;
  const context=await browser.newContext({viewport:{width:1440,height:1000},reducedMotion:'reduce'}),page=await context.newPage(),errors=[];
  page.on('pageerror',e=>errors.push(e.message));
  await context.route('**/*',async route=>{
   const u=new URL(route.request().url());if(u.origin!==origin)return route.abort();
   if(u.pathname.startsWith('/static/')){const file=path.join(root,u.pathname);return fs.existsSync(file)?route.fulfill({contentType:{'.js':'text/javascript','.css':'text/css','.png':'image/png','.svg':'image/svg+xml'}[path.extname(file)]||'application/octet-stream',body:fs.readFileSync(file)}):route.fulfill({status:404,body:'missing'});}
   const send=(data,status=200)=>route.fulfill({status,contentType:'application/json',body:JSON.stringify(data)});
   if(u.pathname.startsWith('/__fixture/'))return route.fulfill({contentType:'text/html',body:fs.readFileSync(path.join(snapshots,u.pathname.split('/').pop()+'.html'))});
   if(u.pathname==='/api/notifications')return send({items:[],unread_count:0,latest_id:0});
   if(u.pathname==='/result/my-assignments')return send({assignments:[]});
   if(u.pathname==='/result/workflow/context')return send({classes:[{id:1,name:'Primary 4'},{id:2,name:'Primary 5'}]});
   if(u.pathname==='/result/sessions')return send([{id:10,name:'2026/2027',status:'active'},{id:9,name:'2025/2026',status:'inactive'}]);
   if(u.pathname==='/result/terms' && termsFailure)return send({error:'Terms temporarily unavailable'},503);
   if(u.pathname==='/result/terms')return send(u.searchParams.get('session_id')==='10'?[{id:101,name:'First Term',status:'active'},{id:102,name:'Second Term',status:'draft'}]:[{id:91,name:'Third Term',status:'closed'}]);
   if(u.pathname==='/result/class-top-students'){
    requests++;assert.equal(route.request().method(),'GET','rankings must not write');
    if(failure)return send({error:'Ranking service unavailable'},503);
    const term=Number(u.searchParams.get('term_id')),cls=Number(u.searchParams.get('class_id'));
    if(term===delayTerm)await new Promise(resolve=>setTimeout(resolve,600));
    return send({state,class_id:cls,session_id:Number(u.searchParams.get('session_id')),term_id:term,class_name:cls===1?'Primary 4':'Primary 5',session_name:term===91?'2025/2026':'2026/2027',term_name:term===101?'First Term':term===102?'Second Term':'Third Term',items:state==='published'?Array.from({length:count},(_,i)=>({student_id:i+1,name:[term===102?'Second Term Leader':'Ada Okoro','David Ene','Mary Adah','Grace Audu','John Oche','Paul Oche'][i]||`Pupil ${i+1}`,rank:i>=4?5:i+1,average:95-i*2,subjects:15})):[]});
   }
   return send({});
  });
  const visit=async()=>{await page.goto(origin+'/__fixture/class-teacher');await page.locator('.top-student-card').first().waitFor();await page.locator('[data-top-students]').scrollIntoViewIfNeeded();};
  for(const theme of ['light','dark'])for(const width of [1440,768,390,320]){
   state='published';count=5;failure=false;await page.setViewportSize({width,height:1000});await visit();
   await page.evaluate(t=>import('/static/js/core/theme.js').then(m=>m.setTheme(t)),theme);
   assert.equal(await page.locator('.top-student-card').count(),5);
   const compact = await page.locator('.top-student-card').first().evaluate(n => ({width:n.getBoundingClientRect().width,height:n.getBoundingClientRect().height,track:n.parentElement.clientWidth}));
   assert(compact.height < 130, `compact card height ${theme}/${width}: ${compact.height}`);
   const flat = await page.locator('.top-student-card').first().evaluate(n => ({border:getComputedStyle(n).borderTopWidth,shadow:getComputedStyle(n).boxShadow}));
   assert.equal(flat.border, '0px', 'rank cards have no border');
   assert.equal(await page.locator('.top-student-card').first().evaluate(n=>getComputedStyle(n).borderRadius),'0px','sharp rectangular corners');
   assert(compact.width > compact.height * 1.7, 'rank card is wider than it is tall');
   assert.equal(flat.shadow, 'none', 'rank cards are flat by default');
   if (width === 1440) assert(compact.width < compact.track * .26, 'four compact cards across desktop');
   if (width === 768) assert(compact.width < compact.track * .34, 'three compact cards across tablet');
   assert.equal(await page.getByRole('button',{name:/pause/i}).count(),0,'no visible pause control');
   assert.equal(await page.locator('.top-students-track img').count(),0,'initials only');
   assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),`page overflow ${theme}/${width}`);
   assert.equal(await page.locator('#portal-navigation > a').count(),5);
   const ink=await page.locator('.top-student-rank-1 .top-student-average').evaluate(n=>getComputedStyle(n).color);
   assert.equal(ink,'rgb(23, 51, 79)',`first-place average contrast ${theme}`);
   await page.screenshot({path:path.join(out,`class-leaders-${theme}-${width}.png`),fullPage:true});
   const track=page.locator('.top-students-track');const before=await track.evaluate(n=>n.scrollLeft);
   await page.getByRole('button',{name:'Next students',exact:true}).click();await page.waitForFunction(()=>document.querySelector('.top-students-track').scrollLeft>10);
   assert(await track.evaluate(n=>n.scrollLeft)>before);
   await page.getByRole('button',{name:'Previous students',exact:true}).click();
   await page.waitForFunction(()=>document.querySelector('.top-students-track').scrollLeft<5);
   await track.focus();await page.keyboard.press('ArrowRight');await page.waitForFunction(()=>document.querySelector('.top-students-track').scrollLeft>10);
   await page.waitForTimeout(500);
   assert(await page.locator('.top-students-range').textContent());
  }
  // Scoped filters, empty/unpublished/short/tied sets, errors and recovery.
  await page.setViewportSize({width:1440,height:1000});await visit();
  await page.getByLabel('Term',{exact:true}).selectOption('102');await page.getByRole('heading',{name:'Second Term Leader',exact:true}).waitFor();
  await page.getByLabel('Session',{exact:true}).selectOption('9');await page.waitForFunction(()=>document.querySelector('.top-students-context').textContent.includes('Third Term'));
  await page.getByLabel('Class',{exact:true}).selectOption('2');await page.waitForFunction(()=>document.querySelector('.top-students-context').textContent.includes('Primary 5'));
  // A slow old term cannot overwrite a newer selection.
  await page.getByLabel('Session',{exact:true}).selectOption('10');await page.waitForFunction(()=>document.querySelector('.top-students-context').textContent.includes('First Term'));
  delayTerm=102;await page.getByLabel('Term',{exact:true}).selectOption('102');await page.getByLabel('Term',{exact:true}).selectOption('101');
  await page.getByRole('heading',{name:'Ada Okoro',exact:true}).waitFor();await page.waitForTimeout(750);assert.equal(await page.getByRole('heading',{name:'Second Term Leader',exact:true}).count(),0);delayTerm=0;
  termsFailure=true;await page.getByLabel('Session',{exact:true}).selectOption('9');await page.getByRole('button',{name:'Retry terms',exact:true}).waitFor();
  assert.equal(await page.locator('.top-student-card').count(),0);termsFailure=false;await page.getByRole('button',{name:'Retry terms',exact:true}).click();await page.locator('.top-student-card').first().waitFor();
  state='submitted';await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')));await page.locator('.top-students-empty').waitFor();assert.equal(await page.locator('.top-student-card').count(),0);
  state='published';count=2;await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')));await page.locator('.top-student-card').first().waitFor();assert.equal(await page.locator('.top-student-card').count(),2);assert.equal(await page.getByRole('button',{name:'Next students',exact:true}).isVisible(),false);
  count=6;await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')));await page.waitForFunction(()=>document.querySelectorAll('.top-student-card').length===6);assert.equal(await page.locator('.top-student-rank-5').count(),2);
  failure=true;await page.evaluate(()=>document.dispatchEvent(new Event('visibilitychange')));await page.getByRole('button',{name:'Retry rankings',exact:true}).waitFor();assert.equal(await page.locator('.top-student-card').count(),0,'failure must clear old pupils');
  failure=false;await page.getByRole('button',{name:'Retry rankings',exact:true}).click();await page.locator('.top-student-card').first().waitFor();
  const prior=requests;await page.goto(origin+'/__fixture/subject-teacher');await page.waitForFunction(()=>!document.querySelector('#portal-module'));assert.equal(await page.locator('[data-top-students]').count(),0);assert.equal(requests,prior,'subject-only overview must not fetch class leaders');
  // Real browser clock controls: six-second auto advance, then hover/focus and
  // reduced motion stop movement without adding a visible Pause button.
  count=5;await page.emulateMedia({reducedMotion:'no-preference'});await visit();await page.mouse.move(0,0);
  await page.waitForFunction(()=>document.querySelector('.top-students-track').scrollLeft>10,{},{timeout:10000});
  const hoverCard=page.locator('.top-student-card').nth(1);
  await hoverCard.hover();await page.waitForTimeout(180);
  assert.equal(await hoverCard.evaluate(n=>new DOMMatrix(getComputedStyle(n).transform).m42),-4,'hover translates the flat card upward');
  await page.mouse.move(0,0);await page.waitForTimeout(180);
  assert.equal(await hoverCard.evaluate(n=>new DOMMatrix(getComputedStyle(n).transform).m42),0,'card returns when hover ends');
  await page.locator('[data-top-students]').hover();await page.waitForTimeout(700);const held=await page.locator('.top-students-range').textContent();await page.waitForTimeout(6400);assert.equal(await page.locator('.top-students-range').textContent(),held,'hover stops auto-slide');
  await page.emulateMedia({reducedMotion:'reduce'});await page.mouse.move(0,0);const reduced=await page.locator('.top-students-range').textContent();await page.waitForTimeout(6400);assert.equal(await page.locator('.top-students-range').textContent(),reduced,'reduced motion stops auto-slide');
  await hoverCard.hover();await page.waitForTimeout(180);
  assert.equal(await hoverCard.evaluate(n=>getComputedStyle(n).transform),'none','reduced motion disables hover translation');
  await page.emulateMedia({reducedMotion:'no-preference'});await page.getByLabel('Term',{exact:true}).focus();const keyboardHeld=await page.locator('.top-students-range').textContent();await page.waitForTimeout(6400);assert.equal(await page.locator('.top-students-range').textContent(),keyboardHeld,'keyboard focus stops auto-slide');
  // Lifecycle mirrors BFCache: cancel/halt on hide, restart one live poll on restore.
  await page.evaluate(()=>window.dispatchEvent(new Event('pagehide')));const hiddenRequests=requests;
  await page.evaluate(()=>{const e=new Event('pageshow');Object.defineProperty(e,'persisted',{value:true});window.dispatchEvent(e);});
  await page.waitForFunction(()=>document.querySelectorAll('.top-student-card').length===5);assert(requests>hiddenRequests);
  assert.deepEqual(errors,[]);console.log('PASS leaders: 1440/768/390/320, both themes, no pause/photo, arrows/keys, scoped filters, ties/short/unpublished/error/retry, subject-only exclusion, stale requests/term retry/BFCache, auto-slide/hover/focus/reduced motion.');console.log('Output:',out);await context.close();
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
