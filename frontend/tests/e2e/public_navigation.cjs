// Public header scroll regression. Synthetic exact-template pages, no live requests.
// From backend, first mkdir -p /tmp/public-nav, then:
// PUBLIC_COPY_PREVIEW_DIR=/tmp/public-nav go test ./handlers -run TestPublicParentCallsToActionMatchTheirDestination -count=1
// From root: PUBLIC_COPY_PREVIEW_DIR=/tmp/public-nav node frontend/tests/e2e/public_navigation.cjs
// Optional PLAYWRIGHT_MODULE, CHROMIUM_PATH, PUBLIC_NAV_OUTPUT_DIR.
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const fs=require('node:fs'),path=require('node:path'),os=require('node:os'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'../..'),snapshots=process.env.PUBLIC_COPY_PREVIEW_DIR;
assert(snapshots,'Generate public snapshots first');
const out=process.env.PUBLIC_NAV_OUTPUT_DIR||fs.mkdtempSync(path.join(os.tmpdir(),'public-nav-'));fs.mkdirSync(out,{recursive:true});
const origin='https://public-nav.example.invalid';
(async()=>{
 const browser=await chromium.launch({headless:true,...(process.env.CHROMIUM_PATH?{executablePath:process.env.CHROMIUM_PATH,args:['--no-sandbox','--disable-dev-shm-usage']}: {})});
 try{
  const ctx=await browser.newContext({viewport:{width:1440,height:900},reducedMotion:'reduce'}),page=await ctx.newPage(),errors=[];
  page.on('pageerror',e=>errors.push(e.message));
  await ctx.route('**/*',route=>{
   const u=new URL(route.request().url());if(u.origin!==origin)return route.abort();
   if(u.pathname.startsWith('/static/')){
    const file=path.join(root,u.pathname);return fs.existsSync(file)?route.fulfill({contentType:{'.js':'text/javascript','.css':'text/css','.png':'image/png','.jpg':'image/jpeg','.svg':'image/svg+xml'}[path.extname(file)]||'application/octet-stream',body:fs.readFileSync(file)}):route.fulfill({status:404,body:'missing'});
   }
   const file=path.join(snapshots,u.pathname.split('/').pop()+'.html');
   // Only the shared public entry behaviours run. Page-specific gallery/login/
   // signup scripts are outside this navigation regression.
   return fs.existsSync(file)?route.fulfill({contentType:'text/html',body:fs.readFileSync(file,'utf8').replace(/data-page="[^"]*"/,'data-page="public-nav-fixture"')}):route.fulfill({status:404,body:'unknown fixture'});
  });
  const names=fs.readdirSync(snapshots).filter(f=>f.endsWith('.html')).map(f=>f.slice(0,-5));
  let cases=0;
  for(const name of names)for(const theme of ['light','dark'])for(const width of name==='home'?[1440,900,768,390,320]:[1440,390]){
   await page.setViewportSize({width,height:900});await page.goto(origin+'/fixture/'+name);
   await page.evaluate(theme=>{
    document.documentElement.dataset.theme=theme;
    const main=document.querySelector('#main');
    const spacer=document.createElement('div');spacer.style.height='2400px';spacer.setAttribute('aria-hidden','true');
    const anchor=document.createElement('h2');anchor.id='nav-scroll-test';anchor.textContent='Scroll target';
    main.append(spacer,anchor);window.scrollTo(0,0);
   },theme);
   await page.locator('#navigation').waitFor({state:'attached'});
   const header=page.locator('.site-header'),initial=await header.boundingBox();
   assert(Math.abs(initial.y)<1,`${name}/${width}: initial top`);
   assert(await page.locator('#main').evaluate(n=>n.getBoundingClientRect().top)>=initial.height-1,'header retains its original space above content');
   for(const y of [100,800,2000]){
    await page.evaluate(y=>window.scrollTo(0,y),y);await page.waitForFunction(()=>scrollY>0);
    const scrolled=await header.boundingBox();assert(Math.abs(scrolled.y)<1,`${name}/${theme}/${width}: header moved at ${y}`);
    assert.equal(scrolled.height,initial.height,'header height must not shrink on scroll');assert.equal(scrolled.x,initial.x,'horizontal position stable');
   }
   assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),`page overflow ${name}/${theme}/${width}`);
   if(width<=900){
    const toggle=page.getByRole('button',{name:'Open navigation menu'});await toggle.click();
    await page.getByRole('link',{name:'Create Parent Account',exact:true}).first().waitFor({state:'visible'});
    await page.waitForTimeout(250);
    const menu=await page.locator('#navigation').boundingBox(),fixed=await header.boundingBox();
    assert(Math.abs(menu.y-(fixed.y+fixed.height))<2,'mobile menu stays below pinned header');
    assert(await page.locator('#navigation').evaluate(n=>n.scrollHeight>=n.clientHeight),'mobile menu remains scrollable when needed');
    await page.keyboard.press('Escape');assert.equal(await toggle.getAttribute('aria-expanded'),'false');
    await toggle.click();await page.locator('.mobile-nav-backdrop').click({position:{x:5,y:700}});assert.equal(await toggle.getAttribute('aria-expanded'),'false');
   }
   await page.evaluate(()=>document.querySelector('#nav-scroll-test').scrollIntoView());
   assert(await page.locator('#nav-scroll-test').evaluate(n=>n.getBoundingClientRect().top)>=initial.height-1,'anchor target is not hidden under navigation');
   if(name==='home'&&[1440,390].includes(width))await page.screenshot({path:path.join(out,`pinned-${theme}-${width}.png`)});
   await page.emulateMedia({media:'print'});assert.equal(await header.evaluate(n=>getComputedStyle(n).display),'none','public header stays hidden in print');await page.emulateMedia({media:null});
   cases++;
  }
  assert.deepEqual(errors,[]);console.log(`PASS ${names.length} public templates / ${cases} theme-width cases: top position and dimensions stable, content spacing, mobile menu/Escape/backdrop, anchor clearance, no overflow, header hidden in print.`);console.log('Output:',out);
 }finally{await browser.close();}
})().catch(error=>{console.error(error);process.exitCode=1});
