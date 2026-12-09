// Optional real-browser companion to TestAuditDatabaseUserJourneys.
const {chromium}=require(process.env.RCCU_PLAYWRIGHT_MODULE || 'playwright');
const fs=require('fs');
(async()=>{
 const config=JSON.parse(process.env.RCCU_BROWSER_FIXTURE);
 const browser=await chromium.launch({executablePath:process.env.RCCU_CHROME_PATH||'/opt/google/chrome/chrome',headless:true,args:['--no-sandbox','--disable-dev-shm-usage']});
 const out='/tmp/rccu-audit-browser';fs.mkdirSync(out,{recursive:true});
 try {
  for(const width of [1440,390,320]) {
   for(const account of config.accounts) {
    const context=await browser.newContext({viewport:{width,height:900},reducedMotion:'reduce'});
    await context.route('**/*',route=>new URL(route.request().url()).origin===config.base?route.continue():route.abort());
    const page=await context.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message));
    await page.goto(config.base+'/login');
    if(await page.locator('#skipAnimation').isVisible())await page.locator('#skipAnimation').click();
    await page.locator('#identifier').fill(account.id);
    await page.locator('#password').fill(account.password);
    await page.getByRole('button',{name:'Secure Login',exact:true}).click();
    await page.waitForURL('**'+account.dashboard);
    for(const path of [account.dashboard,...account.pages]) {
     await page.goto(config.base+path);await page.waitForLoadState('networkidle');
     if(await page.getByRole('button',{name:'Done for now',exact:true}).isVisible())await page.getByRole('button',{name:'Done for now',exact:true}).click();
     if(new URL(page.url()).pathname!==path)throw Error('unexpected redirect from '+path);
     if(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth+2))throw Error('horizontal overflow '+path+' '+width+' '+JSON.stringify(await page.evaluate(()=>Array.from(document.querySelectorAll('body *')).filter(e=>e.getBoundingClientRect().right>innerWidth+2).slice(-8).map(e=>({tag:e.tagName,cls:e.className,width:e.getBoundingClientRect().width})))) );
     if(path==='/student/payment'||path==='/admin/fees')await page.getByText('<img data-audit-xss src=x onerror=alert(1)>',{exact:true}).waitFor();
     if(await page.locator('img[data-audit-xss]').count())throw Error('stored HTML injection '+path);
     await page.screenshot({path:out+'/'+account.role+'-'+path.split('/').pop()+'-'+width+'.png'});
    }
    if(errors.length)throw Error(account.role+': '+errors.join('; '));

    // Role-secure schedule workspace, same shell at desktop and narrow widths.
    const schedulePath=account.dashboard+'?view=schedule';
    await page.goto(config.base+schedulePath);await page.waitForLoadState('networkidle');
    await page.getByRole('heading',{name:'Timetable & calendar',exact:true}).waitFor();
    await page.getByRole('heading',{name:'Weekly timetable',exact:true}).waitFor();
    if(await page.locator('#portal-navigation > a').count()>5)throw Error('too many primary items');
    if(!await page.locator('#portal-navigation > a[aria-current="page"]').count())throw Error('schedule nav not active');
    if(!['admin','staff'].includes(account.role)&&await page.getByRole('button',{name:'Save draft',exact:true}).count())throw Error('read-only role got edit tools');
    if(account.role==='teacher') {
     await page.goto(config.base+'/teacher/dashboard?view=classroom');
     await page.locator('.roster-table').waitFor();
     await page.getByRole('cell',{name:'Audit Student',exact:true}).waitFor();
     await page.screenshot({path:out+'/teacher-roster-'+width+'.png'});
     await page.goto(config.base+schedulePath);await page.getByRole('heading',{name:'Weekly timetable',exact:true}).waitFor();
    }
    if(account.role==='subject-teacher') {
     const text=await page.locator('.workspace-tools').innerText();
     if(text.includes('Class attendance')||text.includes('My class'))throw Error('subject teacher got class tools');
    }
    if(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth+2))throw Error('schedule overflow '+account.role+' '+width);
    for(const theme of ['light','dark']) {
     if(await page.evaluate(()=>document.documentElement.dataset.theme)!==theme)await page.locator('#theme-toggle').click();
     await page.screenshot({path:out+'/'+account.role+'-timetable-'+theme+'-'+width+'.png'});
    }
    await page.getByRole('button',{name:'School calendar',exact:true}).click();
    await page.getByRole('heading',{name:'School calendar',exact:true}).waitFor();
    await page.screenshot({path:out+'/'+account.role+'-calendar-'+width+'.png'});

    if(account.role==='admin'&&width===1440) {
     let releaseNavigation, sawNavigation, reported;
     const gate=new Promise(r=>releaseNavigation=r), started=new Promise(r=>sawNavigation=r), reportedLabel=new Promise(r=>reported=r);
     await page.exposeFunction('__recordNavigationFeedback',text=>reported(text));
     await page.locator('#portal-navigation a').filter({hasText:'People'}).evaluate(a=>a.addEventListener('click',()=>window.__recordNavigationFeedback(document.querySelector('.portal-activity').hidden?'hidden':document.querySelector('.portal-activity').textContent),{once:true}));
     await context.route('**/admin/dashboard?view=people',async route=>{sawNavigation();await gate;await route.continue()});
     const click=page.locator('#portal-navigation a').filter({hasText:'People'}).click({noWaitAfter:true});
     await started;if(await reportedLabel!=='Opening page…')throw Error('navigation had no immediate feedback');
     releaseNavigation();await click;await page.waitForURL('**/admin/dashboard?view=people');await page.waitForLoadState('networkidle');
     await context.unroute('**/admin/dashboard?view=people');
     if(!await page.getByRole('heading',{name:'Everything for People',exact:true}).count())throw Error('normal secure navigation lost');
    }

    // The same shell works in every active role, at narrow widths and in both themes.
    await page.waitForFunction(()=>document.querySelector('.notification-toggle')?.getAttribute('aria-label')?.includes(' unread'));
    const inboxResponse=await context.request.get(config.base+'/api/notifications');
    if(inboxResponse.status()!==200)throw Error('inbox unavailable for '+account.role);
    const inbox=await inboxResponse.json();
    const bell=page.locator('.notification-toggle');
    if(await bell.getAttribute('aria-label')!==`Notifications, ${inbox.unread_count} unread`)throw Error('incorrect unread count '+account.role);
    await bell.click();await page.locator('.notification-panel').waitFor({state:'visible'});
    if(inbox.unread_count && width===1440) {
     await page.getByRole('button',{name:'Mark all read',exact:true}).click();
     await page.waitForFunction(()=>document.querySelector('.notification-toggle').getAttribute('aria-label')==='Notifications, 0 unread');
     const persisted=await context.request.get(config.base+'/api/notifications');
     if((await persisted.json()).unread_count!==0)throw Error('read state did not persist '+account.role);
    }
    for(const theme of ['light','dark']) {
     if(await page.evaluate(()=>document.documentElement.dataset.theme)!==theme)await page.locator('#theme-toggle').click();
     if(!await page.locator('.notification-panel').isVisible())await bell.click();
     await page.locator('.notification-panel').waitFor({state:'visible'});
     if(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth+2))throw Error('bell causes overflow '+account.role+' '+width+' '+theme);
     const bounds=await page.locator('.notification-panel').boundingBox();
     if(bounds.x<0||bounds.x+bounds.width>width+1)throw Error('notification dropdown offscreen');
     await page.screenshot({path:out+'/'+account.role+'-bell-'+theme+'-'+width+'.png'});
    }
    await page.keyboard.press('Escape');
    if(await page.locator('.notification-panel').isVisible()||!await bell.evaluate(e=>e===document.activeElement))throw Error('bell Escape/focus failed');

    if(account.role==='admin'&&width===1440) {
     await context.route('**/api/notifications',route=>route.fulfill({status:503,contentType:'application/json',body:'{"error":"Synthetic temporary failure"}'}));
     await bell.click();await page.getByText(/Notifications could not refresh/).waitFor();
     await context.unroute('**/api/notifications');
     await page.locator('.notification-panel').getByRole('button',{name:'Retry',exact:true}).click();
     await page.getByText(/Notifications could not refresh/).waitFor({state:'hidden'});
     await page.keyboard.press('Escape');
    }
    const token=await page.evaluate(()=>localStorage.getItem('token')||sessionStorage.getItem('token'));
    await page.locator('#logoutBtn').evaluate(el=>el.click());
    await page.waitForURL('**/login');
    const denied=await context.request.get(config.base+account.dashboard,{headers:{Authorization:'Bearer '+token}});
    if(denied.status()!==401)throw Error('logout failed to invalidate '+account.role);

    console.log('PASS '+width+'px '+account.role+' login/dashboard/pages/logout');
    await context.close();
   }
  }

  // Office draft/edit/publish and reader scope through real UI and router.
  {
   const login=async role=>{
    const a=config.accounts.find(x=>x.role===role),context=await browser.newContext({viewport:{width:1440,height:1000},reducedMotion:'reduce'});
    await context.route('**/*',r=>new URL(r.request().url()).origin===config.base?r.continue():r.abort());
    const page=await context.newPage();page.on('pageerror',e=>{throw e});
    await page.goto(config.base+'/login');if(await page.locator('#skipAnimation').isVisible())await page.locator('#skipAnimation').click();
    await page.locator('#identifier').fill(a.id);await page.locator('#password').fill(a.password);await page.getByRole('button',{name:'Secure Login',exact:true}).click();await page.waitForURL('**'+a.dashboard);
    await page.goto(config.base+a.dashboard+'?view=schedule');await page.getByRole('heading',{name:'Weekly timetable',exact:true}).waitFor();
    return {context,page};
   };
   const office=await login('staff'), p=office.page;
   const initial=await office.context.request.get(config.base+'/api/schedules');if(initial.status()!==200)throw Error('schedule GET failed');const state=await initial.json();
   await p.getByRole('button',{name:'Copy another term',exact:true}).click();
   await p.getByRole('dialog').getByRole('button',{name:'Cancel',exact:true}).click();
   await p.getByRole('button',{name:'Copy another term',exact:true}).click();
   await p.getByRole('dialog').getByRole('button',{name:'Copy into draft',exact:true}).click();
   await p.getByText('Copied into your unsaved draft. Review teaching assignments, breaks and all calendar dates before saving and publishing.',{exact:true}).waitFor();
   await p.getByRole('button',{name:'Add lesson',exact:true}).click();
   await p.getByLabel('Start time',{exact:true}).fill('08:00');await p.getByLabel('End time',{exact:true}).fill('08:40');
   await p.getByRole('button',{name:'Add to draft',exact:true}).click();
   await p.getByRole('button',{name:'Add break',exact:true}).click();await p.getByLabel('Start time',{exact:true}).fill('12:00');await p.getByLabel('End time',{exact:true}).fill('12:20');await p.getByRole('button',{name:'Add to draft',exact:true}).click();
   let releaseSave, sawSave, releaseRefresh, sawRefresh, posts=0;
   const saveGate=new Promise(r=>releaseSave=r), saveStarted=new Promise(r=>sawSave=r), refreshGate=new Promise(r=>releaseRefresh=r), refreshStarted=new Promise(r=>sawRefresh=r);
   await office.context.route('**/api/schedules?*',async route=>{if(route.request().method()==='POST'){posts++;sawSave();await saveGate}else{sawRefresh();await refreshGate}await route.continue()});
   await p.getByRole('button',{name:'Save draft',exact:true}).click();await saveStarted;
   await p.locator('.portal-activity').waitFor({state:'visible'});
   await p.getByText('Saving draft…',{exact:true}).waitFor();
   if(await p.getByText('Draft saved. The live schedule has not changed.',{exact:true}).count())throw Error('early success before server confirmation');
   await p.getByRole('button',{name:'Save draft',exact:true}).evaluate(b=>b.click());
   if(posts!==1)throw Error('duplicate write while saving');
   releaseSave();await refreshStarted;
   await p.getByText('Updating schedule… The previous view remains visible and read-only.',{exact:true}).waitFor();
   if(!await p.locator('.schedule-table').isVisible())throw Error('current timetable disappeared while refreshing');
   if(!await p.locator('.portal-view-updating').evaluate(n=>n.inert&&n.getAttribute('aria-busy')==='true'))throw Error('previous view was editable while refreshing');
   releaseRefresh();await p.getByText('Draft saved. The live schedule has not changed.',{exact:true}).waitFor();
   if(await p.locator('.portal-view-updating').count()||await p.locator('.portal-update-note').count())throw Error('refresh did not release the previous view');
   await p.locator('.portal-activity').waitFor({state:'hidden'});await office.context.unroute('**/api/schedules?*');

   await p.emulateMedia({reducedMotion:'no-preference'});
   const motion=await p.evaluate(()=>{
    [...document.querySelectorAll('.schedule-tabs button')].find(b=>b.textContent==='School calendar').click();
    return document.getAnimations().some(a=>a.effect?.getTiming().duration===100);
   });
   if(!motion)throw Error('local tab slide did not start immediately');
   await p.emulateMedia({reducedMotion:'reduce'});
   const reduced=await p.evaluate(()=>{[...document.querySelectorAll('.schedule-tabs button')].find(b=>b.textContent==='Timetable').click();return getComputedStyle(document.querySelector('.workspace')).animationName});
   if(reduced!=='none')throw Error('reduced motion ignored');
   await p.getByRole('button',{name:'School calendar',exact:true}).click();
   for(const [title,audience] of [['School open day','everyone'],['Internal office meeting','office'],['Teachers briefing','teachers']]) {
    await p.getByRole('button',{name:'Add calendar event',exact:true}).click();
    await p.getByLabel('Event title',{exact:true}).fill(title);await p.getByLabel('Start date',{exact:true}).fill('2026-12-10');await p.getByLabel('End date',{exact:true}).fill('2026-12-10');await p.getByLabel('Audience',{exact:true}).selectOption(audience);await p.getByRole('button',{name:'Add to draft',exact:true}).click();
   }
   await office.context.route('**/api/schedules?*',route=>route.request().method()==='POST'?route.fulfill({status:503,contentType:'application/json',body:'{"error":"Synthetic save outage"}'}):route.continue());
   await p.getByRole('button',{name:'Save draft',exact:true}).click();await p.getByRole('alert').filter({hasText:'Synthetic save outage'}).waitFor();
   await p.getByText('Unsaved changes',{exact:true}).waitFor();await p.locator('.portal-activity').waitFor({state:'hidden'});
   if(await p.getByText('Draft saved. The live schedule has not changed.',{exact:true}).count())throw Error('failed save reported success');
   await office.context.unroute('**/api/schedules?*');
   await p.getByRole('button',{name:'Save draft',exact:true}).click();await p.getByText('Draft saved. The live schedule has not changed.',{exact:true}).waitFor();
   const parent=await login('parent');
   const privateResponse=await parent.context.request.get(config.base+'/api/schedules?draft=true');const privateState=await privateResponse.json();if(privateState.document.lessons.length||privateState.document.events.length)throw Error('parent saw draft');
   await p.getByRole('button',{name:'Publish saved draft',exact:true}).click();await p.getByRole('dialog').getByRole('button',{name:'Publish',exact:true}).click();await p.getByText('Timetable and calendar published.',{exact:true}).waitFor();
   for(const width of [1440,390,320]) {
    await parent.page.setViewportSize({width,height:900});await parent.page.reload();await parent.page.getByRole('heading',{name:'Weekly timetable',exact:true}).waitFor();await parent.page.locator('.schedule-table').waitFor();
    if(await parent.page.evaluate(()=>document.documentElement.scrollWidth>innerWidth+2))throw Error('published timetable overflow '+width);
    await parent.page.screenshot({path:out+'/parent-published-timetable-'+width+'.png'});
   }
   await parent.page.getByRole('button',{name:'School calendar',exact:true}).click();await parent.page.getByText('School open day',{exact:true}).waitFor();
   if(await parent.page.getByText('Internal office meeting',{exact:true}).count()||await parent.page.getByText('Teachers briefing',{exact:true}).count())throw Error('parent saw private calendar events');
   const teacher=await login('teacher');await teacher.page.locator('.schedule-table').waitFor();await teacher.page.getByRole('button',{name:'School calendar',exact:true}).click();await teacher.page.getByText('Teachers briefing',{exact:true}).waitFor();
   if(await teacher.page.getByText('Internal office meeting',{exact:true}).count())throw Error('teacher saw office event');
   const tamper=await parent.context.request.post(config.base+'/api/schedules',{data:{action:'withdraw',revision:3}});if(tamper.status()!==403)throw Error('parent schedule write allowed');
   const wrongChild=await parent.context.request.get(config.base+'/api/schedules?child_id=999999');if(wrongChild.status()!==403)throw Error('other child timetable exposed');
   await p.getByRole('button',{name:'Timetable',exact:true}).click();await p.screenshot({path:out+'/staff-published-timetable-1440.png'});
   await office.context.route('**/api/schedules?*',r=>r.fulfill({status:503,contentType:'application/json',body:'{"error":"Synthetic schedule outage"}'}));
   await p.reload();await p.getByRole('alert').filter({hasText:'Synthetic schedule outage'}).waitFor();
   await office.context.unroute('**/api/schedules?*');await p.getByRole('button',{name:'Retry',exact:true}).click();await p.locator('.schedule-table').waitFor();
   const publishedState=await (await office.context.request.get(config.base+'/api/schedules')).json();
   const stale=await office.context.request.post(config.base+'/api/schedules',{data:{action:'publish',revision:0}});if(stale.status()!==409)throw Error('stale schedule overwrote publication');
   await p.getByRole('button',{name:'Withdraw publication',exact:true}).click();await p.getByRole('dialog').getByRole('button',{name:'Withdraw',exact:true}).click();await p.getByText('Publication withdrawn. Draft retained.',{exact:true}).waitFor();
   const withdrawn=await (await parent.context.request.get(config.base+'/api/schedules')).json();if(withdrawn.published||withdrawn.document.lessons.length)throw Error('withdrawal not immediate');
   for(const x of [office,parent,teacher])await x.context.close();
   console.log('PASS immediate navigation/write feedback, failed-save recovery, no early success/duplicate save, 100ms slide/reduced-motion and retained read-only refresh view; schedule UI: staff draft/lesson/break/calendar/save/publish, parent and teacher audience scope, write/IDOR/version denial, mobile live table, withdrawal');
  }

  // A moved pupil remains reviewable through the real UI, including withdrawal,
  // explicit correction return, teacher re-submission and office republication.
  if(config.scope) {
   const scope=config.scope;
   const login=async role=>{
    const account=config.accounts.find(a=>a.role===role),context=await browser.newContext({viewport:{width:390,height:900},reducedMotion:'reduce'});
    await context.route('**/*',r=>new URL(r.request().url()).origin===config.base?r.continue():r.abort());
    const page=await context.newPage();page.on('pageerror',e=>{throw e});
    await page.goto(config.base+'/login');
    await page.locator('#identifier').fill(account.id);await page.locator('#password').fill(account.password);
    await page.getByRole('button',{name:'Secure Login',exact:true}).click();await page.waitForURL('**'+account.dashboard);
    if(await page.getByRole('button',{name:'Done for now',exact:true}).isVisible())await page.getByRole('button',{name:'Done for now',exact:true}).click();
    return {page,context};
   };
   const choose=async(page,path)=>{
    await page.goto(config.base+path);
    await page.locator('.workflow-filters select').nth(0).selectOption(String(scope.class_id));
    await page.locator('.workflow-filters select').nth(1).selectOption(String(scope.session_id));
    await page.locator('.workflow-filters select').nth(2).selectOption(String(scope.term_id));
    await page.locator('.workflow-student').filter({hasText:'Audit Student'}).waitFor();
    const contrast=await page.evaluate(()=>{
     const rgb=s=>s.match(/[\d.]+/g).slice(0,3).map(Number);
     const luminance=values=>values.map(v=>{v/=255;return v<=.04045?v/12.92:((v+.055)/1.055)**2.4}).reduce((sum,v,i)=>sum+v*[.2126,.7152,.0722][i],0);
     const background=luminance([23,62,102]);
     return [...document.querySelectorAll('.workflow-hero h2,.workflow-hero p')].map(e=>({text:e.textContent,ratio:(luminance(rgb(getComputedStyle(e).color))+.05)/(background+.05)}));
    });
    if(contrast.some(e=>e.ratio<4.5))throw Error('result hero contrast '+JSON.stringify(contrast));

   };
   const post=async(context,path,body)=>{const response=await context.request.post(config.base+path,{data:body});if(response.status()!==200)throw Error(path+' '+response.status()+' '+await response.text());return response.json()};
   const office=await login('staff');
   await post(office.context,'/promotion/promote',{student_ids:[scope.student_id],academic_session_id:scope.destination_session_id,expected_class:'Primary 1'});
   const replay=await post(office.context,'/promotion/promote',{student_ids:[scope.student_id],academic_session_id:scope.destination_session_id,expected_class:'Primary 1'});
   if(replay.promoted_count!==0)throw Error('browser promotion replay advanced twice');
   await choose(office.page,'/admin-staff/result-entry');
   await office.page.getByRole('button',{name:'Unpublish results',exact:true}).click();
   await office.page.getByRole('button',{name:'Unpublish results now',exact:true}).click();
   await office.page.getByRole('button',{name:'Return for corrections',exact:true}).waitFor();
   const parent=await login('parent');
   const hidden=await parent.context.request.get(config.base+'/result/child-results?child_id='+scope.student_id);
   if(hidden.status()!==200||(await hidden.text()).includes('"grade"'))throw Error('withdrawn historical marks still visible');
   await office.page.getByRole('button',{name:'Return for corrections',exact:true}).click();
   await office.page.getByLabel('Tell the class teacher what to correct').fill('Please correct the individual comment.');
   await office.page.getByRole('button',{name:'Return class',exact:true}).click();
   await office.page.getByText('Returned for corrections',{exact:true}).waitFor();
   const teacher=await login('teacher');await choose(teacher.page,'/teacher/score-entry');
   await teacher.page.locator('.workflow-student').filter({hasText:'Audit Student'}).click();
   await teacher.page.getByLabel('Individual class teacher’s remark').fill('Historical correction verified in the browser.');
   await teacher.page.getByRole('button',{name:'Save student draft',exact:true}).click();
   await teacher.page.getByText('Saved to the school server · private draft',{exact:true}).waitFor();
   await teacher.page.getByRole('button',{name:'Submit class for review',exact:true}).click();
   await teacher.page.getByRole('button',{name:'Submit for review',exact:true}).click();
   await teacher.page.getByText('Awaiting office review',{exact:true}).waitFor();
   await office.page.reload();
   await office.page.locator('.notification-toggle').click();
   await office.page.locator('.notification-panel .notification-item').first().getByRole('button',{name:'Open results',exact:true}).click();
   await office.page.waitForURL('**/admin-staff/result-entry?class_id='+scope.class_id+'&session_id='+scope.session_id+'&term_id='+scope.term_id);
   await office.page.locator('.workflow-student').filter({hasText:'Audit Student'}).waitFor();
   const linkedScope=await office.page.locator('.workflow-filters select').evaluateAll(nodes=>nodes.map(n=>Number(n.value)));
   if(JSON.stringify(linkedScope)!==JSON.stringify([scope.class_id,scope.session_id,scope.term_id]))throw Error('notification did not select historical review scope');
   await office.page.locator('.workflow-student').filter({hasText:'Audit Student'}).click();
   await office.page.getByLabel('Principal’s remark',{exact:true}).fill('Historical correction approved by the Principal.');
   await office.page.getByRole('button',{name:'Save Principal’s remark',exact:true}).click();
   await office.page.getByText('Principal’s remark saved to the school server',{exact:true}).waitFor();

   await choose(teacher.page,'/teacher/score-entry');
   await teacher.page.locator('.workflow-student').filter({hasText:'Audit Student'}).click();
   const readonly=teacher.page.getByRole('region',{name:'Principal’s review — read-only'});
   await readonly.getByText('Historical correction approved by the Principal.',{exact:true}).waitFor();
   if(await readonly.locator('textarea,input,button,form').count())throw Error('teacher Principal review has editable controls');
   const teacherTamper=await teacher.context.request.post(config.base+'/result/workflow/principal-remark',{data:{class_id:scope.class_id,session_id:scope.session_id,term_id:scope.term_id,student_id:scope.student_id,remark:'tamper'}});
   if(teacherTamper.status()!==403)throw Error('teacher could change Principal review');
   await readonly.screenshot({path:out+'/teacher-principal-readonly-390.png'});
   await office.page.getByRole('button',{name:'Approve & publish',exact:true}).click();
   await office.page.getByRole('button',{name:'I approve — publish',exact:true}).click();
   await office.page.getByText('Published to linked parents',{exact:true}).waitFor();
   const visible=await parent.context.request.get(config.base+'/result/child-results?child_id='+scope.student_id);
   if(visible.status()!==200||!(await visible.text()).includes('Historical correction approved'))throw Error('republished historical report missing');

   // A different user's action produces an unread parent notification (no email needed).
   await parent.page.reload();
   await parent.page.waitForFunction(()=>document.querySelector('.notification-toggle')?.getAttribute('aria-label')?.includes('1 unread'));
   await parent.page.locator('.notification-toggle').click();
   await parent.page.locator('.notification-panel').getByRole('button',{name:'Open results',exact:true}).click();
   await parent.page.waitForURL('**/parent/result?child_id='+scope.student_id);
   const parentRead=await parent.context.request.get(config.base+'/api/notifications');
   if((await parentRead.json()).unread_count!==0)throw Error('opening result did not acknowledge the parent notice');
   await office.page.screenshot({path:out+'/historical-review-republished-390.png'});
   // One passport-free renderer is used by office, teacher and parent reports,
   // including print/PDF. Historical avatar records must not become report images.
   const admin=await login('admin');
   await choose(admin.page,'/admin/results');await admin.page.locator('.workflow-student').filter({hasText:'Audit Student'}).click();
   await office.page.locator('.workflow-student').filter({hasText:'Audit Student'}).click();
   await choose(teacher.page,'/teacher/score-entry');await teacher.page.locator('.workflow-student').filter({hasText:'Audit Student'}).click();
   for(const [label,actor] of [['admin',admin],['staff',office],['teacher',teacher],['parent',parent]]) {
    const p=actor.page;await p.setViewportSize({width:1280,height:1100});
    await p.getByRole('button',{name:'Preview report card',exact:true}).click();
    const report=p.locator('dialog[open] .official-result-sheet');await report.waitFor();
    for(const theme of ['light','dark']) {
     await p.evaluate(theme=>import('/static/js/core/theme.js').then(m=>m.setTheme(theme)),theme);
     const images=await report.locator('img').evaluateAll(ns=>ns.map(n=>n.getAttribute('src')));
     if(images.length!==1||!images[0].endsWith('/Rcculogo.png'))throw Error('passport or missing crest in '+label+' '+theme);
     if(await report.locator('.sheet-photo-box,.student-photo-img,.student-photo-placeholder').count())throw Error('reserved passport box remains');
     const metadata=await report.locator('.sheet-meta-section').innerText();
     if(!metadata.includes('Audit Student')||!metadata.includes('AUDIT-STUDENT')||!metadata.includes('2026/2027'))throw Error('student identity missing from '+label+' report');
     const gridFills=await report.locator('.sheet-meta-section').evaluate(n=>{const g=n.querySelector('.sheet-meta-grid');const s=getComputedStyle(n);return Math.abs(g.getBoundingClientRect().width-(n.clientWidth-parseFloat(s.paddingLeft)-parseFloat(s.paddingRight)))<2});
     if(!gridFills)throw Error('metadata leaves an unused passport column');
     await p.emulateMedia({media:'print'});
     if(await p.locator('.official-result-sheet:visible').count()!==1)throw Error('duplicate printed report '+label);
     if(await report.locator('img').count()!==1)throw Error('passport in printed report');
     await p.pdf({path:out+'/'+label+'-passport-free-'+theme+'.pdf',format:'A4',preferCSSPageSize:true,printBackground:true});
     await p.emulateMedia({media:'screen'});
    }
    await report.screenshot({path:out+'/'+label+'-passport-free-preview.png'});
    await p.getByRole('button',{name:'Close preview',exact:true}).click();
    if(label==='parent') {
     await p.emulateMedia({media:'print'});
     if(await p.locator('.official-result-sheet:visible').count()!==1||await p.locator('.official-result-sheet img').count()!==1)throw Error('direct parent print contains passport or duplicates');
     await p.pdf({path:out+'/parent-passport-free-direct.pdf',format:'A4',preferCSSPageSize:true,printBackground:true});await p.emulateMedia({media:'screen'});
    }
   }
   await admin.context.close();
   console.log('PASS passport-free reports: admin, staff, class teacher and parent; both themes; full-width identity; one crest only; preview and direct print/PDF');

   for(const x of [office,parent,teacher])await x.context.close();
   console.log('PASS 390px historical promoted cohort: safe replay, office withdrawal, parent visibility, teacher correction and Principal republication');
  }
 } finally {await browser.close()}
})().catch(e=>{console.error(e.message);process.exit(1)});
