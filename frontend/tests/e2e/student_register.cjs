// Credential-free, synthetic student-register browser regression.
// From backend: STUDENT_REGISTER_SNAPSHOT_DIR=/tmp/student-register go test ./handlers -run TestStudentRegisterTemplates -count=1
// From root: BASE=http://localhost:3000 STUDENT_REGISTER_SNAPSHOT_DIR=/tmp/student-register node frontend/tests/e2e/student_register.cjs
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict'),os=require('node:os');
const base=process.env.BASE||'http://localhost:3000',snapshots=process.env.STUDENT_REGISTER_SNAPSHOT_DIR;
assert(['localhost','127.0.0.1','[::1]'].includes(new URL(base).hostname));assert(snapshots);
const out=process.env.REGISTER_OUTPUT_DIR||fs.mkdtempSync(path.join(os.tmpdir(),'student-register-'));fs.mkdirSync(out,{recursive:true});
const names=['Ada Okoro','Ben Audu','Chika James','David Peter','Esther John','Favour Musa','Grace James','Helen Udo'];
const students=Array.from({length:31},(_,i)=>({id:i+11,full_name:names[i]||`Sample Student ${String(i+1).padStart(2,'0')}`,reg_number:`DEMO/2026/${String(i+1).padStart(5,'0')}`,class:i%2?'JSS 1':'Primary 4',session:'2026/2027',status:'active',email:'',phone_number:''}));
const parents=[{id:101,full_name:'Grace Okoro',email:'grace@example.invalid',phone_number:'08012345678',status:'active'},{id:102,full_name:'David Audu',email:'david@example.invalid',phone_number:'08087654321',status:'active'},{id:103,full_name:'Inactive Sample',email:'',phone_number:'',status:'inactive'}];
let links={101:null,102:[{id:11,verification_status:'pending_verification'}]},posts=[],failParents=false,failChildren=false,failWrite=false;
(async()=>{const b=await chromium.launch({headless:true,...(process.env.CHROMIUM_PATH?{executablePath:process.env.CHROMIUM_PATH,args:['--no-sandbox']}: {})});try{
 const ctx=await b.newContext({viewport:{width:1440,height:1050},reducedMotion:'reduce'}),p=await ctx.newPage(),errors=[];p.on('pageerror',e=>errors.push(e.message));
 await p.route('**/*',route=>{
  const u=new URL(route.request().url());if(u.origin!==new URL(base).origin)return route.abort();
  if(u.pathname.startsWith('/__register/'))return route.fulfill({contentType:'text/html',body:fs.readFileSync(path.join(snapshots,u.pathname.split('/').pop()+'.html'),'utf8')});
  const send=(d,status=200)=>route.fulfill({status,contentType:'application/json',body:JSON.stringify(d)});
  if(u.pathname==='/student/all')return send(students);
  if(u.pathname==='/parent/all')return failParents?send({error:'Parent directory unavailable'},500):send(parents);
  const m=u.pathname.match(/^\/parent\/(\d+)\/children$/);if(m)return failChildren?send({error:'Relationship check unavailable'},500):send(links[Number(m[1])]??null);
  if(['/parent/link-child','/parent/verify-link'].includes(u.pathname)){
   const q=route.request().postDataJSON();posts.push({path:u.pathname,...q});if(failWrite)return send({error:'The link request could not be confirmed'},500);
   links[q.parent_id]=[...(links[q.parent_id]||[]).filter(c=>c.id!==q.student_id),{id:q.student_id,verification_status:'verified'}];return send({message:u.pathname.endsWith('verify-link')?'Relationship verified.':'Child linked successfully'});
  }
  if(u.pathname==='/promotion/history')return send({student:{...students.find(s=>s.id===Number(u.searchParams.get('student_id'))),avatar_path:'/forbidden-passport.png',academic_result_on_file:true},parents:[],history:[],results:[{subject:'Hidden result',total_score:90,grade:'A'}]});
  return route.continue();
 });
 async function go(name){await p.goto(base+'/__register/'+name);await p.getByRole('table',{name:'All active students',exact:true}).waitFor();assert.equal(await p.locator('#portal-navigation > a').count(),5);assert.equal(await p.locator('.student-card').count(),0)}
 async function open(){await p.getByRole('button',{name:'Link parent to Ada Okoro',exact:true}).click();await p.getByRole('dialog',{name:'Link parent to student',exact:true}).waitFor()}
 async function pick(name){await p.getByRole('radio',{name:new RegExp(name)}).check();await p.getByText('Parent: '+name,{exact:true}).waitFor()}
 const confirm=()=>p.getByRole('checkbox',{name:/I have checked this parent/});
 await go('admin-students');assert.equal(await p.locator('table tbody tr').count(),25);await p.getByRole('button',{name:'Next',exact:true}).click();assert.equal(await p.locator('table tbody tr').count(),6);await p.getByRole('button',{name:'Previous',exact:true}).click();
 const search=p.getByRole('searchbox',{name:'Search directory',exact:true});await search.fill('00031');assert.equal(await p.locator('table tbody tr').count(),1);await search.fill('');
 await p.getByLabel('Filter by class',{exact:true}).selectOption('JSS 1');assert.equal(await p.locator('table tbody tr').count(),15);await p.getByLabel('Filter by class',{exact:true}).selectOption('');
 for(const theme of ['dark','light']){await p.evaluate(t=>import('/static/js/core/theme.js').then(m=>m.setTheme(t)),theme);await p.screenshot({path:path.join(out,'admin-student-list-'+theme+'.png')})}
 for(const width of [768,390,320]){await p.setViewportSize({width,height:900});assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'Page overflows at '+width);if(width===390)await p.screenshot({path:path.join(out,'student-list-mobile.png')})}await p.setViewportSize({width:1440,height:1050});
 await open();await p.getByText('2 matching active parent accounts',{exact:true}).waitFor();assert.equal(posts.length,0);assert(await p.getByRole('button',{name:'Confirm & link parent',exact:true}).isDisabled());assert.equal(await p.getByText('Inactive Sample',{exact:true}).count(),0);
 await p.getByRole('searchbox',{name:'Find an existing parent'}).fill('0801234');assert.equal(await p.getByRole('radio').count(),1);await pick('Grace Okoro');assert(await p.getByRole('button',{name:'Confirm & link parent',exact:true}).isDisabled());
 for(const theme of ['light','dark']){await p.evaluate(t=>import('/static/js/core/theme.js').then(m=>m.setTheme(t)),theme);await p.screenshot({path:path.join(out,'link-parent-dialog-'+theme+'.png')})}
 await p.setViewportSize({width:390,height:900});assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));await p.screenshot({path:path.join(out,'link-parent-mobile.png')});await p.setViewportSize({width:1440,height:1050});
 await confirm().check();await p.getByRole('button',{name:'Confirm & link parent',exact:true}).click();await p.getByText('Grace Okoro is now linked and verified for Ada Okoro.',{exact:true}).first().waitFor();assert.deepEqual(posts[0],{path:'/parent/link-child',parent_id:101,student_id:11});await p.getByRole('button',{name:'Done',exact:true}).click();
 await open();await pick('Grace Okoro');await p.getByText('Already linked and verified. No new link is needed.',{exact:true}).waitFor();assert(await p.getByRole('button',{name:'Confirm & link parent',exact:true}).isDisabled());await p.getByRole('button',{name:'Cancel',exact:true}).click();assert.equal(posts.length,1);
 await go('staff-students');await open();await pick('David Audu');await p.getByText('This relationship exists but is not yet verified. Confirmation will verify it and grant access.',{exact:true}).waitFor();await confirm().check();await p.getByRole('button',{name:'Confirm & verify relationship',exact:true}).click();await p.getByRole('button',{name:'Done',exact:true}).click();assert.deepEqual(posts[1],{path:'/parent/verify-link',parent_id:102,student_id:11});await p.screenshot({path:path.join(out,'staff-student-list-dark.png')});
 // Errors must not silently grant a link or leave a confirmation button enabled.
 failParents=true;await open();await p.getByRole('button',{name:'Retry parent list',exact:true}).waitFor();assert(await p.getByRole('button',{name:'Confirm & link parent',exact:true}).isDisabled());failParents=false;await p.getByRole('button',{name:'Retry parent list',exact:true}).click();await p.getByRole('radio',{name:/Grace Okoro/}).waitFor();
 failChildren=true;await p.getByRole('radio',{name:/Grace Okoro/}).check();await p.getByRole('button',{name:'Retry relationship check',exact:true}).waitFor();assert(await p.getByRole('button',{name:'Confirm & link parent',exact:true}).isDisabled());failChildren=false;await p.getByRole('button',{name:'Cancel',exact:true}).click();
 links[101]=[];await open();await pick('Grace Okoro');await confirm().check();failWrite=true;await p.getByRole('button',{name:'Confirm & link parent',exact:true}).click();await p.getByRole('button',{name:'Recheck relationship',exact:true}).waitFor();assert(await p.getByRole('button',{name:'Confirm & link parent',exact:true}).isDisabled());failWrite=false;await p.getByRole('button',{name:'Recheck relationship',exact:true}).click();await p.getByText('Parent: Grace Okoro',{exact:true}).waitFor();assert.equal(await confirm().isChecked(),false);await p.getByRole('button',{name:'Cancel',exact:true}).click();
 await p.getByRole('button',{name:'View details for Ada Okoro',exact:true}).click();await p.getByRole('dialog',{name:'Ada Okoro',exact:true}).first().waitFor();await p.getByRole('heading',{name:'Ada Okoro',exact:true}).first().waitFor();assert.equal(await p.locator('dialog img').count(),0);assert.equal(await p.getByText('Admission Documents & Verification',{exact:true}).count(),0);assert.equal(await p.getByText('Published Results',{exact:true}).count(),0);assert.equal(await p.getByText('Hidden result',{exact:true}).count(),0);await p.screenshot({path:path.join(out,'student-details-clean.png')});await p.getByRole('button',{name:'Close dialog',exact:true}).click();
 await search.fill('not-a-student');await p.getByRole('heading',{name:'No matching students',exact:true}).waitFor();
 assert.deepEqual(errors,[]);console.log('PASS: admin/staff lists; 25-row pagination; search/class filters; no profile cards; explicit parent selection/identity confirmation; correct IDs; already-linked refusal; existing pending-link verification; failure/retry and recheck; details; both themes; 768/390/320px; five main links.');console.log('Output:',out);
 }finally{await b.close()}})().catch(e=>{console.error(e);process.exitCode=1});
