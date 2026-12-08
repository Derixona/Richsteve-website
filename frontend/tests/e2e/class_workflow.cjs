// Synthetic exact-template browser test. No sign-in, real children or credentials.
// CLASS_WORKFLOW_SNAPSHOT_DIR=/tmp/class-workflow go test ./handlers -run TestClassWorkflowTemplates -count=1 (from backend)
// BASE=http://localhost:3000 CLASS_WORKFLOW_SNAPSHOT_DIR=/tmp/class-workflow node frontend/tests/e2e/class_workflow.cjs
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||'playwright');
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict'),os=require('node:os');
const base=process.env.BASE||'http://localhost:3000',snapshots=process.env.CLASS_WORKFLOW_SNAPSHOT_DIR;
assert(['localhost','127.0.0.1','[::1]'].includes(new URL(base).hostname));assert(snapshots,'Generate template snapshots first');
const out=process.env.WORKFLOW_OUTPUT_DIR||fs.mkdtempSync(path.join(os.tmpdir(),'class-workflow-'));fs.mkdirSync(out,{recursive:true});
let state={status:'draft',version:0,review_note:''},saved={},principal={},writes=0;
const students=[{student_id:11,full_name:'Ada Okoro',reg_number:'DEMO-001'},{student_id:12,full_name:'Ben Audu',reg_number:'DEMO-002'}];
const subjects=['English Language','Mathematics','Basic Science','Social Studies','Civic Education','Creative Arts'];
(async()=>{const browser=await chromium.launch({headless:true,...(process.env.CHROMIUM_PATH?{executablePath:process.env.CHROMIUM_PATH,args:['--no-sandbox']}: {})});try{
 const ctx=await browser.newContext({viewport:{width:1440,height:1000},reducedMotion:'reduce'}),p=await ctx.newPage(),errors=[];p.on('pageerror',e=>errors.push(e.message));
 await p.route('**/*',route=>{
  const u=new URL(route.request().url());if(u.origin!==new URL(base).origin)return route.abort();
  if(u.pathname.startsWith('/__workflow/')){const name=u.pathname.split('/').pop();assert(/^[a-z-]+$/.test(name));return route.fulfill({contentType:'text/html',body:fs.readFileSync(path.join(snapshots,name+'.html'),'utf8')})}
  const send=(data,status=200)=>route.fulfill({status,contentType:'application/json',body:JSON.stringify(data)});
  const post=route.request().method()==='POST';let q=post?route.request().postDataJSON():null;
  if(u.pathname==='/result/workflow/context')return send({classes:[{id:1,name:'Primary 4'}]});
  if(u.pathname==='/result/sessions')return send([{id:2,name:'2026/2027',status:'active'}]);
  if(u.pathname==='/result/terms')return send([{id:3,name:'First Term',status:'active'}]);
  if(u.pathname==='/result/workflow/roster')return send({state,subjects_expected:subjects.length,principal_remarks_complete:Object.keys(principal).length,students:students.map(s=>({...s,principal_remark_ready:!!principal[s.student_id],subjects_expected:subjects.length,subjects_entered:saved[s.student_id]?subjects.length:0}))});
  if(u.pathname==='/result/workflow/principal-remark'){assert.equal(state.status,'submitted');assert.equal(q.version,state.version);assert(q.remark.trim());principal[q.student_id]=q.remark;state.version++;return send({message:'Principal’s remark saved for office review',version:state.version,admin_remark:q.remark})}
  if(u.pathname==='/result/workflow/student'){
   if(post){assert.equal(state.status==='draft'||state.status==='returned',true);assert.equal(q.version,state.version);for(const m of q.marks){assert(m.ca_score>=0&&m.ca_score<=30);assert(m.exam_score>=0&&m.exam_score<=70)};saved[q.student_id]=q;delete principal[q.student_id];state.version++;writes++;return send({message:'Student result saved as a private draft',version:state.version})}
   const id=Number(u.searchParams.get('student_id')),s=students.find(s=>s.student_id===id),v=saved[id];
   return send({state,teacher_remark:v?.teacher_remark||'',result:{...s,admin_remark:principal[id]||'',class:'Primary 4',session:'2026/2027',term:'First Term',class_size:2,subjects:subjects.map((subject,i)=>({subject,ca_score:v?.marks[i].ca_score||0,exam_score:v?.marks[i].exam_score||0,total_score:v?(v.marks[i].ca_score+v.marks[i].exam_score):0,entered:!!v,grade:'A',remark:'Excellent'}))}})
  }
  if(u.pathname==='/result/workflow/transition'){
   assert.equal(q.version,state.version);state.version++;state.status={submit:'submitted',return:'returned',publish:'published',unpublish:'submitted'}[q.action];state.review_note=q.note||'';return send({message:'Class results '+state.status,status:state.status})
  }
  if(u.pathname==='/result/my-assignments')return send({assignments:[{class_id:1,class_name:'Primary 4',subject_name:'Mathematics'}]});
  if(u.pathname==='/teacher/own-attendance')return send({dates:['2026-12-07','2026-12-04']});
  if(u.pathname==='/classes')return send([{id:1,name:'Primary 4'}]);
  return route.continue();
 });
 async function go(name){await p.goto(base+'/__workflow/'+name);await p.waitForFunction(()=>!document.querySelector('#portal-module'));assert.equal(await p.locator('#portal-navigation > a').count(),5)}
 async function choose(name){await p.getByRole('button',{name:new RegExp(name)}).click();await p.getByRole('heading',{name,exact:true}).waitFor()}
 async function widths(name){for(const width of [768,390,320]){await p.setViewportSize({width,height:900});assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),`${name} overflow at ${width}`);if(width===390)await p.screenshot({path:path.join(out,name+'-mobile.png'),fullPage:true})}await p.setViewportSize({width:1440,height:1000})}
 await go('class-teacher');await choose('Ada Okoro');
 const ca=p.getByRole('textbox',{name:'English Language CA out of 30'}),exam=p.getByRole('textbox',{name:'English Language exam out of 70'});
 await ca.fill('31');assert.equal(await ca.inputValue(),'');await ca.fill('30');await ca.fill('31');assert.equal(await ca.inputValue(),'30');await ca.fill('-1');assert.equal(await ca.inputValue(),'30');await ca.fill('abc');assert.equal(await ca.inputValue(),'30');await exam.fill('70');await exam.fill('71');assert.equal(await exam.inputValue(),'70');
 // Switching student must ask before discarding unsaved values.
 await p.getByRole('button',{name:/Ben Audu/}).click();await p.getByRole('button',{name:'Keep editing',exact:true}).click();assert.equal(await ca.inputValue(),'30');assert.equal(writes,0);
 for(const name of ['Ada Okoro','Ben Audu']){
  if(name==='Ben Audu')await choose(name);
  for(const subject of subjects){await p.getByRole('textbox',{name:`${subject} CA out of 30`,exact:true}).fill('25');await p.getByRole('textbox',{name:`${subject} exam out of 70`,exact:true}).fill('60')}
  await p.getByRole('textbox',{name:'Individual class teacher’s remark'}).fill(name==='Ada Okoro'?'A thoughtful learner who reads with growing confidence. Keep practising your number work.':'Good progress in class participation. Continue reading daily and checking written work.');
  if(name==='Ada Okoro'){
   for(const theme of ['dark','light']){await p.evaluate(t=>import('/static/js/core/theme.js').then(m=>m.setTheme(t)),theme);await p.screenshot({path:path.join(out,'teacher-draft-'+theme+'.png'),fullPage:true})}await widths('teacher-draft');
  }
  await p.getByRole('button',{name:'Save student draft',exact:true}).click();await p.getByText('Saved to the school server · private draft',{exact:true}).waitFor();
 }
 assert.equal(writes,2);await p.getByRole('button',{name:'Submit class for review',exact:true}).click();await p.getByRole('button',{name:'Submit for review',exact:true}).click();await p.getByText('Awaiting office review',{exact:true}).waitFor();
 await choose('Ada Okoro');assert.equal(await p.getByRole('textbox',{name:'Individual class teacher’s remark'}).isDisabled(),true);assert.equal(await p.getByRole('button',{name:'Approve & publish',exact:true}).count(),0);
 await go('office-review');await choose('Ada Okoro');assert.equal(await p.getByRole('textbox',{name:'English Language CA out of 30'}).isDisabled(),true);
 for(const theme of ['dark','light']){await p.evaluate(t=>import('/static/js/core/theme.js').then(m=>m.setTheme(t)),theme);await p.screenshot({path:path.join(out,'office-review-'+theme+'.png'),fullPage:true})}await widths('office-review');
 await p.getByRole('button',{name:'Preview report card',exact:true}).click();await p.waitForSelector('.official-result-sheet');await p.emulateMedia({media:'print'});await p.pdf({path:path.join(out,'review-report.pdf'),format:'A4',preferCSSPageSize:true,printBackground:true});await p.emulateMedia({media:'screen'});await p.getByRole('button',{name:'Close preview',exact:true}).click();
 await p.getByRole('button',{name:'Return for corrections',exact:true}).click();await p.getByRole('textbox',{name:'Tell the class teacher what to correct'}).fill('Please add a more specific learning target.');await p.getByRole('button',{name:'Return class',exact:true}).click();await p.getByText('Returned for corrections',{exact:true}).waitFor();
 await go('class-teacher');await choose('Ada Okoro');assert.equal(await p.getByRole('textbox',{name:'Individual class teacher’s remark'}).isEnabled(),true);await p.getByRole('button',{name:'Submit class for review',exact:true}).click();await p.getByRole('button',{name:'Submit for review',exact:true}).click();await p.getByText('Awaiting office review',{exact:true}).waitFor();
 await go('admin-review');assert(await p.getByRole('button',{name:'Approve & publish',exact:true}).isDisabled());
 for(const name of ['Ada Okoro','Ben Audu']){await choose(name);await p.getByRole('textbox',{name:'Principal’s remark',exact:true}).fill('A pleasing term. Keep building strong study habits and aim for steady progress.');await p.getByRole('button',{name:'Save Principal’s remark',exact:true}).click();await p.getByText('Principal’s remark saved to the school server',{exact:true}).waitFor()}
 for(const theme of ['dark','light']){await p.evaluate(t=>import('/static/js/core/theme.js').then(m=>m.setTheme(t)),theme);await p.screenshot({path:path.join(out,'principal-review-'+theme+'.png'),fullPage:true})}
 await p.getByRole('button',{name:'Preview report card',exact:true}).click();await p.getByText('Principal’s Remark:',{exact:true}).waitFor();await p.emulateMedia({media:'print'});await p.pdf({path:path.join(out,'principal-report.pdf'),format:'A4',preferCSSPageSize:true,printBackground:true});await p.emulateMedia({media:'screen'});await p.getByRole('button',{name:'Close preview',exact:true}).click();
 await p.getByRole('button',{name:'Approve & publish',exact:true}).click();await p.getByRole('button',{name:'I approve — publish',exact:true}).click();await p.getByText('Published to linked parents',{exact:true}).waitFor();assert.equal(state.status,'published');await p.screenshot({path:path.join(out,'published-confirmation.png'),fullPage:true});
 await choose('Ada Okoro');assert(await p.getByRole('textbox',{name:'Principal’s remark',exact:true}).isDisabled());await p.getByRole('button',{name:'Unpublish results',exact:true}).click();await p.getByRole('button',{name:'Unpublish results now',exact:true}).click();await p.getByText('Awaiting office review',{exact:true}).waitFor();assert.equal(state.status,'submitted');
 await go('class-teacher');await choose('Ada Okoro');assert(await p.getByRole('textbox',{name:'Individual class teacher’s remark'}).isDisabled());assert.equal(await p.getByRole('button',{name:'Unpublish results',exact:true}).count(),0);
 await go('office-review');await choose('Ada Okoro');assert(await p.getByRole('textbox',{name:'Principal’s remark',exact:true}).isEnabled());await p.screenshot({path:path.join(out,'unpublished-office-review.png'),fullPage:true});await p.getByRole('button',{name:'Approve & publish',exact:true}).click();await p.getByRole('button',{name:'I approve — publish',exact:true}).click();await p.getByText('Published to linked parents',{exact:true}).waitFor();
 for(const name of ['subject-teacher','subject-bookmark']){await go(name);await p.getByRole('heading',{name:'Assigned subjects',exact:true}).first().waitFor();assert.equal(await p.locator('#portal-navigation a').filter({hasText:'Results'}).count(),0);assert.equal(await p.getByRole('button',{name:'Save student draft',exact:true}).count(),0)}
 await p.screenshot({path:path.join(out,'subject-teacher.png'),fullPage:true});await widths('subject-teacher');
 await go('own-attendance');await p.getByRole('heading',{name:'My attendance',exact:true}).first().waitFor();assert.equal(await p.locator('input[type=checkbox]').count(),0);await p.getByText('2026-12-07',{exact:true}).waitFor();
 await go('teacher-onboarding');await p.getByRole('heading',{name:'Teacher onboarding',exact:true}).first().waitFor();assert.equal(await p.getByText('Review pending applications →',{exact:true}).count(),0);assert.equal(await p.locator('select[name=employee_role] option').count(),2);assert.equal(await p.locator('select[name=employee_role]').evaluate(s=>[...s.options].some(o=>o.value==='Admin Staff')),false);
 assert.deepEqual(errors,[]);console.log('PASS: immediate input bounds; unsaved guard; student drafts; submit/return/resubmit/Principal remarks/office consent/publication/unpublication/republish; read-only subject teacher; own attendance; onboarding; both themes; 768/390/320px; report PDF; five main links.');console.log('Output:',out);
 }finally{await browser.close()}})().catch(e=>{console.error(e);process.exitCode=1});
