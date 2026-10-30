// Real-browser tests for the real Go router and disposable PostgreSQL schema.
// The Go audit harness intercepts all outgoing mail and payment provider calls.
const {chromium}=require(process.env.RCCU_PLAYWRIGHT_MODULE || 'playwright');
const fs=require('node:fs');const assert=require('node:assert/strict');
const inventory={
 admin:['dashboard','registration','students','pending-students','parents','teachers','classes','academic-sessions','fees','payments','results','attendance','attendance-history','promotion','graduated-students','emails','feedback','settings'],
 staff:['dashboard','pending-students','add-parent','result-entry','attendance-history','classes','promotion','graduated-students','settings'],
 teacher:['dashboard','score-entry','settings'],student:['dashboard','result','payment','payment-history','timetable','settings'],parent:['dashboard','children','result','news']
};
(async()=>{const config=JSON.parse(process.env.RCCU_BROWSER_FIXTURE);const browser=await chromium.launch({executablePath:process.env.RCCU_CHROME_PATH||'/opt/google/chrome/chrome',headless:true,args:['--no-sandbox','--disable-dev-shm-usage']});const out='/tmp/rccu-react-browser';fs.mkdirSync(out,{recursive:true});
 try{for(const width of (process.env.RCCU_REACT_WIDTHS || '1440,768,390').split(',').map(Number)){
  const context=await browser.newContext({viewport:{width,height:1000},reducedMotion:'reduce'});
  await context.route('**/*',route=>new URL(route.request().url()).origin===config.base?route.continue():route.abort());
  const page=await context.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message));page.on('console',msg=>{if(msg.type()==='error'&&!msg.text().startsWith('Failed to load resource'))errors.push(msg.text());});page.on('response',response=>{if(new URL(response.url()).origin===config.base&&response.status()>=400)errors.push(`${response.status()} ${new URL(response.url()).pathname}`);});
  const closeSetup=async()=>{const done=page.getByRole('button',{name:'Done for now',exact:true});if(await done.isVisible())await done.click();};
  async function visit(path){await page.goto(config.base+path);await page.locator('#root h1').first().waitFor();await closeSetup();await page.waitForLoadState('networkidle');assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth+2),false,`overflow ${path} ${width}`);await page.screenshot({path:out+`/${path.slice(1).replaceAll('/','-')||'home'}-${width}.png`,fullPage:true});}
  for(const path of ['/','/gallery','/register','/feedback','/login'])await visit(path);
  if(width===390){await page.getByRole('button',{name:'Menu',exact:true}).click();await page.getByRole('navigation',{name:'Main navigation'}).getByRole('link',{name:'Gallery',exact:true}).click();await page.getByRole('heading',{name:'Life at Richsteve'}).waitFor();}
  if(width===1440){
   await visit('/register');await page.getByLabel('Full name *').fill('React Browser Applicant');await page.getByLabel('Email address *').fill('react-applicant@example.invalid');await page.getByLabel('Class *').selectOption({label:'Primary 1'});await page.getByRole('button',{name:'Submit registration'}).click();await page.getByRole('heading',{name:'Application submitted'}).waitFor();
   await visit('/feedback');await page.getByLabel('Your Feedback *').fill('React browser fixture feedback for the school.');await page.waitForTimeout(3100);await page.getByRole('button',{name:'Give Feedback',exact:true}).click();await page.getByRole('heading',{name:'Thank you',exact:true}).waitFor();
  }
  for(const account of config.accounts){
   await page.goto(config.base+'/login');await page.getByLabel('Email, ID or username').fill(account.id);await page.getByLabel('Password',{exact:true}).fill(account.password);await page.getByRole('button',{name:'Secure Login',exact:true}).click();await page.waitForURL('**'+account.dashboard);await page.locator('#root h1').first().waitFor();await closeSetup();
   const prefix=account.role==='staff'?'admin-staff':account.role;
   for(const route of inventory[account.role])await visit(`/${prefix}/${route}`);
   if(account.role==='teacher'){
    await visit(account.dashboard);await page.getByRole('heading',{name:'My assignments',exact:true}).waitFor();await page.getByRole('link',{name:'Score Entry',exact:true}).last().click();await page.waitForLoadState('networkidle');assert.notEqual(await page.getByLabel('Assigned class',{exact:true}).inputValue(),'');assert.notEqual(await page.getByLabel('Assigned subject',{exact:true}).inputValue(),'');
   }
   if(width===1440){
    for(const [role,paths]of Object.entries(inventory)){if(role===account.role)continue;const prefix=role==='staff'?'admin-staff':role;for(const route of paths){const response=await context.request.get(config.base+`/${prefix}/${route}`);assert.equal(response.status(),403,`${account.role} must not read ${prefix}/${route}`);}}
    if(account.role==='admin'){
     await visit('/admin/classes');await page.getByRole('button',{name:/^View students/}).first().click();await page.getByRole('heading',{name:/active students/}).waitFor();
     await visit('/admin/pending-students');const row=page.getByRole('row').filter({hasText:'React Browser Applicant'});await row.getByRole('button',{name:'Reject',exact:true}).click();await page.getByRole('button',{name:'Reject application',exact:true}).click();await page.waitForFunction(()=>!document.body.textContent.includes('React Browser Applicant'));
     await visit('/admin/students');await page.getByLabel('Filter by class',{exact:true}).selectOption({label:'Primary 1'});const downloadPromise=page.waitForEvent('download');await page.getByRole('button',{name:'Export CSV',exact:true}).click();const download=await downloadPromise;assert.equal(download.suggestedFilename(),'rccu-students.csv');const csv=fs.readFileSync(await download.path(),'utf8');assert.ok(csv.includes('Audit Student'));assert.ok(csv.includes('Primary 1'));
     await visit('/admin/parents');await page.getByRole('button',{name:'View details',exact:true}).first().click();await page.getByRole('heading',{name:'Linked children',exact:true}).waitFor();await page.getByRole('button',{name:'Close dialog',exact:true}).click();
     await page.getByRole('link',{name:'Register account',exact:true}).click();await page.getByRole('heading',{name:'Add a parent',exact:true}).waitFor();assert.equal(await page.getByLabel('Account type',{exact:true}).inputValue(),'parent');
     await visit('/admin/teachers');await page.getByRole('button',{name:'View details',exact:true}).first().click();await page.getByRole('heading',{name:'Teaching assignments',exact:true}).waitFor();await page.getByRole('button',{name:'Close dialog',exact:true}).click();
     await visit('/admin/feedback');await page.getByRole('button',{name:'View feedback',exact:true}).first().click();await page.getByLabel('Internal notes').fill('Reviewed in the disposable browser test.');await page.getByRole('button',{name:'Save review',exact:true}).click();await page.getByText('Status and internal notes saved.',{exact:false}).waitFor();await page.getByRole('button',{name:'Close dialog',exact:true}).click();
     await visit('/admin/emails');await page.getByLabel('Audience').selectOption('individual');await page.getByLabel('Recipient email').fill('react-mail@example.invalid');await page.getByLabel('Subject').fill('Disposable test email');await page.getByLabel('Message *').fill('Captured by the local audit transport.');await page.getByRole('button',{name:'Review message',exact:true}).click();await page.getByRole('button',{name:'Send email now',exact:true}).click();await page.getByRole('cell',{name:'Sent',exact:true}).waitFor();await page.getByRole('button',{name:'Close',exact:true}).click();
    }
    if(account.role==='teacher'){
     await visit('/teacher/score-entry');await page.getByLabel('Assigned class',{exact:true}).selectOption({label:'Primary 1'});await page.getByLabel('Assigned subject',{exact:true}).selectOption({label:'Mathematics'});await page.waitForLoadState('networkidle');await page.getByText('Published results · editing is locked.',{exact:false}).waitFor();assert.equal(await page.getByRole('button',{name:'Save All',exact:true}).isDisabled(),true);
     await page.getByLabel('Term',{exact:true}).selectOption({label:'Second Term'});await page.waitForLoadState('networkidle');const ca=page.getByLabel('CA for Audit Student',{exact:true}),exam=page.getByLabel('Exam for Audit Student',{exact:true});assert.equal(await ca.inputValue(),'');assert.equal(await exam.inputValue(),'');await ca.fill('31');await exam.fill('0');await page.getByRole('button',{name:'Save All',exact:true}).click();await page.getByRole('alert').filter({hasText:'Enter CA'}).waitFor();await ca.fill('0');await page.getByRole('button',{name:'Save All',exact:true}).click();await page.getByText('1 row saved successfully.',{exact:true}).waitFor();
     await visit('/teacher/score-entry');await page.getByLabel('Assigned class',{exact:true}).selectOption({label:'Primary 1'});await page.getByLabel('Assigned subject',{exact:true}).selectOption({label:'Mathematics'});await page.getByLabel('Term',{exact:true}).selectOption({label:'Second Term'});await page.waitForLoadState('networkidle');assert.equal(await page.getByLabel('CA for Audit Student',{exact:true}).inputValue(),'0');assert.equal(await page.getByLabel('Exam for Audit Student',{exact:true}).inputValue(),'0');

    }
    if(account.role==='student'||account.role==='parent'){
     await visit(`/${prefix}/result`);await page.getByRole('button',{name:'Print Result',exact:true}).waitFor();await page.emulateMedia({media:'print'});assert.equal(await page.locator('.print-result').isVisible(),true);await page.screenshot({path:out+`/${prefix}-print.png`,fullPage:true});await page.emulateMedia({media:'screen'});
    }
    if(account.role!=='parent'){
     await visit(`/${prefix}/settings`);await page.getByLabel('Current password *',{exact:true}).fill(account.password);await page.getByLabel('New password *',{exact:true}).fill('react-test-password');await page.getByLabel('Confirm new password *',{exact:true}).fill('react-test-password');await page.getByRole('button',{name:'Update Password',exact:true}).click();await page.getByRole('status').waitFor();await page.getByLabel('Current password *',{exact:true}).fill('react-test-password');await page.getByLabel('New password *',{exact:true}).fill(account.password);await page.getByLabel('Confirm new password *',{exact:true}).fill(account.password);await page.getByRole('button',{name:'Update Password',exact:true}).click();await page.waitForLoadState('networkidle');
    }
   }
   if(width===390 && account.role==='admin'){
    await visit('/admin/results');await page.getByLabel('Academic session',{exact:true}).selectOption({label:'2026/2027'});await page.getByLabel('Term',{exact:true}).selectOption({label:'First Term'});await page.getByLabel('Class',{exact:true}).selectOption({label:'Primary 1'});await page.getByRole('button',{name:'Check completion',exact:true}).click();await page.getByText('Ready to publish',{exact:true}).waitFor();await page.getByRole('button',{name:'View result',exact:true}).click();await page.getByLabel('Admin’s term remark',{exact:true}).fill('Reviewed through the React mobile interface.');await page.getByRole('button',{name:'Save remark',exact:true}).click();await page.getByText('Term remark saved.',{exact:true}).waitFor();await page.getByRole('button',{name:'Close dialog',exact:true}).click();
    await visit('/admin/dashboard');await page.getByRole('checkbox').first().check();await page.waitForLoadState('networkidle');assert.equal(await page.getByRole('checkbox').first().isChecked(),true);await visit('/admin/attendance-history');await page.getByRole('cell',{name:'present',exact:true}).first().waitFor();
   }
   await visit(account.dashboard);if(width<=980){assert.equal(await page.locator('.sidebar').evaluate(el=>el.inert),true);await page.getByRole('button',{name:'Menu',exact:true}).click();await page.keyboard.press('Escape');assert.equal(await page.locator('.sidebar').evaluate(el=>el.inert),true);await page.getByRole('button',{name:'Menu',exact:true}).click();}await page.locator('#logoutBtn').click();await page.waitForURL('**/login');const denied=await context.request.get(config.base+account.dashboard);assert.equal(denied.status(),401,'logout invalidates session');
   console.log(`PASS ${width}px ${account.role}: ${inventory[account.role].length} native pages, login/logout`);
  }
  assert.deepEqual(errors,[]);await context.close();console.log(`PASS ${width}px public pages and console runtime checks`);
 }
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
