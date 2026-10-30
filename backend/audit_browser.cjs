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
    await page.locator('#loginButton').click();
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
 } finally {await browser.close()}
})().catch(e=>{console.error(e.message);process.exit(1)});
