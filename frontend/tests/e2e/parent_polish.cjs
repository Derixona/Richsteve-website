// Network-isolated parent layout / role-bell / page-lifecycle regression.
// First generate synthetic templates from backend/:
// DASHBOARD_THEME_SNAPSHOT_DIR=/tmp/parent-polish go test ./handlers -run TestDashboardThemeTemplates -count=1
// Then from project root:
// DASHBOARD_THEME_SNAPSHOT_DIR=/tmp/parent-polish node frontend/tests/e2e/parent_polish.cjs
// Optional PLAYWRIGHT_MODULE, CHROMIUM_PATH, PARENT_POLISH_OUTPUT_DIR.
const {chromium}=require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const fs=require('node:fs'),path=require('node:path'),os=require('node:os'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'../..'),snapshots=process.env.DASHBOARD_THEME_SNAPSHOT_DIR;
assert(snapshots,'Generate synthetic template snapshots first');
const out=process.env.PARENT_POLISH_OUTPUT_DIR || fs.mkdtempSync(path.join(os.tmpdir(),'parent-polish-'));
fs.mkdirSync(out,{recursive:true});
const origin='https://parent-polish.example.invalid';
const bellHTML='<!doctype html><html><head><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="stylesheet" href="/static/css/styles.css"><link rel="stylesheet" href="/static/css/dashboard-theme.css"></head><body><div class="portal"><main class="workspace"><div id="bell"></div></main></div></body></html>';
const attendance={student_id:11,month:'December 2026',month_param:'2026-12',prev_month:'2026-11',next_month:'2027-01',overall_rate:85,days_present:17,days_absent:3,current_streak:2,best_streak:6,month_summary:{present:17,absent:3,streak:2},days:Array.from({length:35},(_,i)=>({day_number:i%31+1,date:`2026-12-${String(i%31+1).padStart(2,'0')}`,is_current_month:i<31,morning:i===2?'absent':'present',closing:'present',daily_status:i===2?'absent':i===1?'present':'not_recorded'}))};
(async()=>{
 const browser=await chromium.launch({headless:true,...(process.env.CHROMIUM_PATH?{executablePath:process.env.CHROMIUM_PATH,args:['--no-sandbox','--disable-dev-shm-usage']}: {})});
 try{
  const context=await browser.newContext({viewport:{width:1440,height:1000},reducedMotion:'reduce'}),page=await context.newPage(),errors=[];
  page.on('pageerror',e=>errors.push(e.message));
  await context.route('**/*',route=>{
   const u=new URL(route.request().url());if(u.origin!==origin)return route.abort();
   if(u.pathname.startsWith('/static/')){const file=path.join(root,u.pathname);return fs.existsSync(file)?route.fulfill({contentType:{'.js':'text/javascript','.css':'text/css','.png':'image/png','.svg':'image/svg+xml'}[path.extname(file)] || 'application/octet-stream',body:fs.readFileSync(file)}):route.fulfill({status:404,body:'not found'});}
   if(u.pathname.startsWith('/__parent/'))return route.fulfill({contentType:'text/html',body:fs.readFileSync(path.join(snapshots,u.pathname.split('/').pop()+'.html'))});
   if(u.pathname==='/__bell')return route.fulfill({contentType:'text/html',body:bellHTML});
   const data=u.pathname==='/parent/child-attendance'?attendance:u.pathname==='/api/notifications'?{items:[],unread_count:0,latest_id:0}:{};
   return route.fulfill({contentType:'application/json',body:JSON.stringify(data)});
  });
  for(const name of ['parent-overview','parent-learning'])for(const theme of ['light','dark'])for(const width of [1440,768,390,320]){
   await page.setViewportSize({width,height:1000});await page.goto(origin+'/__parent/'+name);
   await page.waitForFunction(()=>!document.querySelector('#portal-module'));
   await page.evaluate(t=>import('/static/js/core/theme.js').then(m=>m.setTheme(t)),theme);
   if(name==='parent-learning')await page.waitForSelector('.cal-day-number');else await page.waitForSelector('.parent-attendance-metrics');
   assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),`${name}/${theme}/${width} overflow`);
   assert.equal(await page.locator('#portal-navigation > a').count(),5);
   assert.equal(await page.locator('.family-child-form select option').count(),2);
   if(name==='parent-overview'){
    assert.equal(await page.locator('.workspace h1').count(),1);
    assert.equal(await page.locator('.workspace h1').textContent(),'Welcome, Sample Parent');
    assert.equal(await page.locator('.parent-overview-label').textContent(),'Overview');
    assert.equal(await page.locator('.parent-glance-label').textContent(),'YOUR CHILDREN AT A GLANCE');
    assert.equal(await page.locator('.parent-child-input button').evaluate(n=>getComputedStyle(n).minHeight),'42px');
    if(width===1440){const box=await page.locator('.parent-fee-card').boundingBox();assert(box.height<380,'compact fee card');}
   }else{
    const sizes=await page.locator('.cal-day-cell').evaluateAll(ns=>ns.map(n=>n.getBoundingClientRect().height));
    assert(sizes.every(h=>h>=44 && h<=47),'calendar days compact but tappable');
    if(width===1440){const box=await page.locator('.attendance-calendar-panel').boundingBox();assert(box.height<520,'calendar must not grow into a huge square');}
    if(width===320){
     await page.locator('.day-present').first().click();await page.locator('.attendance-day-modal').waitFor();
     assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'attendance dialog phone overflow');
     await page.getByRole('button',{name:'Close',exact:true}).click();
    }
   }
   if(width===1440 || width===390)await page.screenshot({path:path.join(out,`${name}-${theme}-${width}.png`),fullPage:true});
  }
  for(const [role,event,action,scope] of [['parent','publish','View results',"Your children's results"],['teacher','return','Make corrections','Your class results'],['admin','submit','Review results','Result reviews'],['staff','submit','Review results','Result reviews']]){
   await page.setViewportSize({width:390,height:900});await page.goto(origin+'/__bell');
   await page.evaluate(async({role,event})=>{
    const item={id:7,event,title:'Sample result update',message:role==='parent'?"Sample Child · JSS 1 · First Term · 2026/2027. Your child's results are ready. Fee-clearance rules apply.":'Sample role-specific result update.',created_at:'2026-12-07T10:00:00Z',unread:true,href:role==='parent'?'/parent/result?child_id=11':`${role==='admin'?'/admin/results':role==='staff'?'/admin-staff/result-entry':'/teacher/score-entry'}?class_id=1&session_id=1&term_id=1`};
    window.fixture={mode:'ignore-abort',gets:0,aborts:0,unread:1,item};
    const realFetch=window.fetch;
    window.fetch=(url,options={})=>{
     if(url==='/api/notifications'){
      fixture.gets++;
      if(fixture.mode==='ignore-abort')return new Promise(resolve=>{fixture.oldResolve=resolve;options.signal?.addEventListener('abort',()=>fixture.aborts++);});
      if(fixture.mode==='error')return Promise.resolve(new Response(JSON.stringify({error:'Temporarily unavailable'}),{status:503,headers:{'Content-Type':'application/json'}}));
      return Promise.resolve(new Response(JSON.stringify({items:[{...item,unread:!!fixture.unread}],unread_count:fixture.unread,latest_id:7}),{headers:{'Content-Type':'application/json'}}));
     }
     if(String(url).startsWith('/api/notifications/') && options.method==='POST'){fixture.unread=0;return Promise.resolve(new Response('{}',{headers:{'Content-Type':'application/json'}}));}
     return realFetch(url,options);
    };
    const {mountNotificationBell}=await import('/static/js/portal/notification-bell.js');mountNotificationBell(document.querySelector('#bell'),role);
   },{role,event});
   await page.waitForFunction(()=>fixture.gets===1);
   await page.evaluate(()=>window.dispatchEvent(new PageTransitionEvent('pagehide')));
   assert.equal(await page.evaluate(()=>fixture.aborts),1,'pagehide aborts the outstanding read');
   await page.evaluate(()=>{fixture.mode='success';window.dispatchEvent(new PageTransitionEvent('pageshow',{persisted:true}));});
   await page.getByRole('button',{name:'Notifications, 1 unread',exact:true}).waitFor();
   await page.evaluate(()=>fixture.oldResolve(new Response(JSON.stringify({items:[],unread_count:99,latest_id:99}),{headers:{'Content-Type':'application/json'}})));
   await page.getByRole('button',{name:'Notifications, 1 unread',exact:true}).click();
   await page.getByRole('button',{name:action,exact:true}).waitFor();
   assert((await page.locator('.notification-heading').textContent()).includes(scope));
   assert.equal(await page.locator('.notification-error').count(),0,'canceled/stale reads must not produce a failure');
   await page.getByRole('button',{name:'Close notifications'}).click();
   await page.evaluate(()=>fixture.mode='error');
   await page.getByRole('button',{name:'Notifications, 1 unread',exact:true}).click();
   await page.locator('.notification-error').waitFor();
   await page.evaluate(()=>fixture.mode='success');await page.getByRole('button',{name:'Retry',exact:true}).click();
   await page.waitForFunction(()=>!document.querySelector('.notification-error'));
   await page.getByRole('button',{name:'Mark read',exact:true}).click();
   await page.getByRole('button',{name:'Notifications, 0 unread',exact:true}).waitFor();
   await page.screenshot({path:path.join(out,`bell-${role}.png`)});
   console.log(`PASS ${role} bell: role scope/action, pagehide abort, BFCache restart, stale-read guard, real failure/retry, mark read`);
  }
  assert.deepEqual(errors,[]);console.log('PASS compact parent overview/learning: both themes, 1440/768/390/320px, five main links, retained child selector and tappable calendar.');console.log('Output:',out);await context.close();
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
