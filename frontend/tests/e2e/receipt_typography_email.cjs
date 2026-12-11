// Synthetic, network-isolated typography and email-compose regression.
// From project root: node frontend/tests/e2e/receipt_typography_email.cjs
// Optional: PLAYWRIGHT_MODULE, CHROMIUM_PATH, TYPOGRAPHY_TEST_OUTPUT_DIR.
// No login, real records or actual email delivery is used.
const {chromium}=require(process.env.PLAYWRIGHT_MODULE || 'playwright');
const fs=require('node:fs'),path=require('node:path'),os=require('node:os'),assert=require('node:assert/strict');
const root=path.resolve(__dirname,'../..');
const out=process.env.TYPOGRAPHY_TEST_OUTPUT_DIR || fs.mkdtempSync(path.join(os.tmpdir(),'receipt-typography-'));
fs.mkdirSync(out,{recursive:true});
const origin='https://typography.example.invalid';
const {execFileSync}=require('node:child_process');
const payment={id:1,student_name:'Sample Child With A Long Family Name',student_reg_number:'RCCU/2026/0001',student_class:'Primary 4',paid_by:'Sample Parent',fee_type:'Tuition and development levy',amount_paid:60500,fee_amount:60000,charge_amount:500,payment_status:'success',approval_status:'approved',payment_reference:'SCHOOL-TRANSACTION-'+ '0123456789'.repeat(8),payment_method:'Paystack Online Checkout',date_paid:'2026-12-07T10:00:00Z',academic_session:'2026/2027',term:'First Term',approved_by:'School Bursary',approved_at:'2026-12-07T11:00:00Z'};
const documentHTML=`<!doctype html><html><head><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="stylesheet" href="/static/css/styles.css"><link rel="stylesheet" href="/static/css/dashboard-theme.css"></head><body><div class="portal"><main class="workspace"><div class="stack" id="test-root"></div></main></div></body></html>`;
(async()=>{
 const browser=await chromium.launch({headless:true,...(process.env.CHROMIUM_PATH?{executablePath:process.env.CHROMIUM_PATH,args:['--no-sandbox','--disable-dev-shm-usage']}: {})});
 try{
  const context=await browser.newContext({viewport:{width:1440,height:1000},reducedMotion:'reduce'});
  const page=await context.newPage(),requests=[],errors=[];
  page.on('pageerror',e=>errors.push(e.message));
  await context.route('**/*',async route=>{
   const u=new URL(route.request().url());
   if(u.origin!==origin)return route.abort();
   if(u.pathname.startsWith('/static/')){
    const file=path.join(root,u.pathname),type={'.js':'text/javascript','.css':'text/css','.png':'image/png','.svg':'image/svg+xml'}[path.extname(file)] || 'application/octet-stream';
    return fs.existsSync(file)?route.fulfill({contentType:type,body:fs.readFileSync(file)}):route.fulfill({status:404,body:'not found'});
   }
   if(['/parent/all','/teacher/all','/email/send','/student/all'].includes(u.pathname)){
    requests.push({path:u.pathname,body:route.request().postDataJSON()});
    assert.notEqual(u.pathname,'/student/all','Compose must never load student recipients');
    return route.fulfill({contentType:'application/json',body:JSON.stringify(u.pathname==='/email/send'?{message:'Fixture only'}:[{email:'contact@example.invalid'},{email:'contact@example.invalid'},{email:''}])});
   }
   return route.fulfill({contentType:'text/html',body:documentHTML});
  });
  for(const theme of ['light','dark'])for(const width of [1440,768,390,320]){
   await page.setViewportSize({width,height:1000});await page.goto(origin+'/receipt');
   await page.evaluate(async({theme,payment})=>{
    document.documentElement.dataset.theme=theme;
    const {OfficialPaymentReceipt}=await import('/static/js/portal/receipt.js');
    const {Modal}=await import('/static/js/core/ui.js');
    const modal=Modal({title:'Official Payment Receipt',children:[OfficialPaymentReceipt({payment})]});
    window.testModal=modal;
   },{theme,payment});
   assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),`page overflow ${theme}/${width}`);
   assert(await page.locator('dialog').evaluate(n=>n.scrollWidth<=n.clientWidth+1),`dialog overflow ${theme}/${width}`);
   assert(await page.locator('.receipt-border-frame').evaluate(n=>n.scrollWidth<=n.clientWidth+1),`receipt overflow ${theme}/${width}`);
   assert(await page.locator('.code-font').evaluate(n=>n.scrollWidth<=n.clientWidth+1),'reference wraps');
   assert.equal(await page.locator('.code-font').textContent(),payment.payment_reference,'reference is not truncated');
   assert.equal(await page.locator('.receipt-footer-section').evaluate(n=>getComputedStyle(n).backgroundColor),'rgb(255, 255, 255)');
   assert.equal(await page.locator('.receipt-footer-section').evaluate(n=>getComputedStyle(n).paddingBottom),'0px');
   assert.equal(await page.locator('.receipt-school-name').evaluate(n=>getComputedStyle(n).fontSize),width<=600?'18px':'20.8px');
   assert.equal(await page.locator('.notice-para').evaluate(n=>getComputedStyle(n).fontSize),'14px');
   assert.equal(await page.locator('.receipt-title-bar h2').evaluate(n=>getComputedStyle(n).color),'rgb(254, 214, 91)');
   if(width===320)assert(await page.locator('.receipt-table-section').evaluate(n=>n.scrollWidth>n.clientWidth),'table scrolls instead of tiny text');
   await page.screenshot({path:path.join(out,`receipt-${theme}-${width}.png`),fullPage:true});
   if(width===1440){
    await page.emulateMedia({media:'print'});
    assert.equal(await page.locator('.receipt-footer-section').evaluate(n=>getComputedStyle(n).display),'flex','print keeps receipt proof/approval');
    assert.equal(await page.locator('.receipt-screen-toolbar').evaluate(n=>getComputedStyle(n).display),'none');
    const pdf=path.join(out,`receipt-${theme}.pdf`);
    await page.pdf({path:pdf,format:'A4',preferCSSPageSize:true,printBackground:true});
    // Optional Poppler checks catch visible-in-CSS but clipped-in-PDF footers.
    try {
     const info=execFileSync('pdfinfo',[pdf],{encoding:'utf8'});
     assert.equal(Number(info.match(/Pages:\s+(\d+)/)[1]),1,'two fee lines fit one A4 page');
     const text=execFileSync('pdftotext',[pdf,'-'],{encoding:'utf8'});
     for(const expected of ['Approved By:','School Bursary','Date Approved:','Authorized Bursary','Official Financial Record'])assert(text.includes(expected),`PDF retains ${expected}`);
    }catch(error){if(error.code!=='ENOENT')throw error;}
    await page.emulateMedia({media:'screen'});
   }
   console.log(`PASS receipt ${theme}/${width}: reference, footer, readable sizes, overflow, table scroll`);
  }
  // Shared paper-preview and nested public-card typography stay readable.
  for(const theme of ['light','dark']){
   await page.setViewportSize({width:1440,height:1000});await page.goto(origin+'/shared-text');
   await page.evaluate(async theme=>{
    document.documentElement.dataset.theme=theme;
    const {el}=await import('/static/js/core/dom.js');
    const {OfficialResultSheet}=await import('/static/js/portal/result-sheet.js');
    document.body.append(el('section',{class:'public-content-card'},el('article',{class:'card navy'},el('h3',null,'School enrolment'),el('p',null,'Contact the school office.'))));
    document.querySelector('#test-root').append(OfficialResultSheet({studentName:'Sample Child',regNumber:'TEST-001',studentClass:'Primary 4',session:'2026/2027',term:'First Term',results:[{subject:'Mathematics',ca_score:20,exam_score:60,total_score:80}],showActions:false}));
   },theme);
   assert.equal(await page.locator('.public-content-card h3').evaluate(n=>getComputedStyle(n).color),'rgb(255, 255, 255)');
   assert.equal(await page.locator('.official-result-sheet .school-name').evaluate(n=>getComputedStyle(n).fontSize),'20px');
   assert.equal(await page.locator('.official-result-sheet .meta-label').first().evaluate(n=>getComputedStyle(n).fontSize),'12px');
   assert.equal(await page.locator('.sheet-scores-table tbody td').first().evaluate(n=>getComputedStyle(n).fontSize),'13px');
   await page.emulateMedia({media:'print'});
   assert.notEqual(await page.locator('.sheet-scores-table tbody td').first().evaluate(n=>getComputedStyle(n).fontSize),'13px','screen enlargement must not override A4 table sizing');
   await page.emulateMedia({media:'screen'});
   console.log(`PASS shared text ${theme}: public navy-card heading and report-preview legibility, unchanged print sizing`);
  }
  // Preserve approval gates, even when a caller directly invokes the renderer.
  await page.goto(origin+'/gates');
  for(const statuses of [{payment_status:'pending',approval_status:'approved'},{payment_status:'success',approval_status:'pending'}]){
   await page.evaluate(async payment=>{const {OfficialPaymentReceipt}=await import('/static/js/portal/receipt.js');document.querySelector('#test-root').replaceChildren(OfficialPaymentReceipt({payment}));},{...payment,...statuses});
   assert.equal(await page.locator('.receipt-border-frame').count(),0);assert.equal(await page.locator('.receipt-unapproved-notice').count(),1);
  }
  for(const theme of ['light','dark'])for(const width of [1440,390,320]){
   await page.setViewportSize({width,height:1000});await page.goto(origin+'/compose');
   await page.evaluate(async theme=>{document.documentElement.dataset.theme=theme;const {mountEmails}=await import('/static/js/portal/messages.js');mountEmails(document.querySelector('#test-root'));},theme);
   assert.deepEqual(await page.locator('select option').evaluateAll(ns=>ns.map(n=>n.value)),['','parent','teacher','individual']);
   assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),`compose overflow ${theme}/${width}`);
   for(const audience of ['parent','teacher','individual']){
    await page.getByLabel('Audience *').selectOption(audience);
    if(audience==='individual')await page.getByLabel('Recipient email *').fill('outside@example.invalid');
    await page.getByLabel('Subject *').fill('Test school update');await page.getByLabel('Message *').fill('Synthetic test only. No mail is sent.');
    await page.getByRole('button',{name:'Review message',exact:true}).click();
    await page.getByRole('button',{name:'Send email now',exact:true}).click();
    await page.getByText('Processed 1 of 1 · 1 sent',{exact:true}).waitFor();
    const sent=requests.filter(r=>r.path==='/email/send').at(-1);assert.equal(sent.body.audience,audience);
    assert.equal(sent.body.to,audience==='individual'?'outside@example.invalid':'contact@example.invalid');
    await page.getByRole('button',{name:'Close',exact:true}).click();
   }
   // Inject a removed audience to prove the UI refuses it before fetching.
   const before=requests.length;
   await page.locator('select').evaluate(n=>{n.add(new Option('Students','student'));n.value='student';});
   await page.getByRole('button',{name:'Review message',exact:true}).click();
   await page.getByText('Choose Parents, Teachers or Individual.',{exact:true}).waitFor();
   assert.equal(requests.length,before);
   console.log(`PASS compose ${theme}/${width}: allowed audiences, deduped review/send, request audience, tamper refusal`);
  }
  assert.deepEqual(errors,[]);await context.close();console.log('Output:',out);
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
