// Optional real-browser companion to TestAuditDatabaseUserJourneys.
const {chromium}=require(process.env.RCCU_PLAYWRIGHT_MODULE || 'playwright');
const fs=require('fs');
(async()=>{
 const config=JSON.parse(process.env.RCCU_BROWSER_FIXTURE);
 const browser=await chromium.launch({executablePath:process.env.RCCU_CHROME_PATH||'/opt/google/chrome/chrome',headless:true,args:['--no-sandbox','--disable-dev-shm-usage']});
 const out='/tmp/rccu-audit-browser';fs.mkdirSync(out,{recursive:true});
 try {
  for(const width of [1440,390]) {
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
    const token=await page.evaluate(()=>localStorage.getItem('token')||sessionStorage.getItem('token'));
    await page.locator('#logoutBtn').evaluate(el=>el.click());
    await page.waitForURL('**/login');
    const denied=await context.request.get(config.base+account.dashboard,{headers:{Authorization:'Bearer '+token}});
    if(denied.status()!==401)throw Error('logout failed to invalidate '+account.role);

    console.log('PASS '+width+'px '+account.role+' login/dashboard/pages/logout');
    await context.close();
   }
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
   await choose(office.page,'/admin-staff/result-entry');
   await office.page.locator('.workflow-student').filter({hasText:'Audit Student'}).click();
   await office.page.getByLabel('Principal’s remark',{exact:true}).fill('Historical correction approved by the Principal.');
   await office.page.getByRole('button',{name:'Save Principal’s remark',exact:true}).click();
   await office.page.getByText('Principal’s remark saved to the school server',{exact:true}).waitFor();
   await office.page.getByRole('button',{name:'Approve & publish',exact:true}).click();
   await office.page.getByRole('button',{name:'I approve — publish',exact:true}).click();
   await office.page.getByText('Published to linked parents',{exact:true}).waitFor();
   const visible=await parent.context.request.get(config.base+'/result/child-results?child_id='+scope.student_id);
   if(visible.status()!==200||!(await visible.text()).includes('Historical correction approved'))throw Error('republished historical report missing');
   await office.page.screenshot({path:out+'/historical-review-republished-390.png'});
   for(const x of [office,parent,teacher])await x.context.close();
   console.log('PASS 390px historical promoted cohort: safe replay, office withdrawal, parent visibility, teacher correction and Principal republication');
  }
 } finally {await browser.close()}
})().catch(e=>{console.error(e.message);process.exit(1)});
