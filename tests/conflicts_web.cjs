/* Browser + production worker: patch a real folder and resolve duplicates on-device. */
const {chromium}=require('playwright');
const fs=require('fs'),os=require('os'),path=require('path'),cp=require('child_process'),crypto=require('crypto');
const R=path.resolve(__dirname,'..'),temp=fs.mkdtempSync(path.join(os.tmpdir(),'nxt-conflicts-'));
const card=path.join(temp,'card'),data=path.join(temp,'data'),ready=path.join(data,'ready'),source=path.join(temp,'Patch');
for(const d of [path.join(card,'Downloads/Patch/sub'),path.join(card,'Downloads/Patch/data'),source,path.join(source,'sub'),data])fs.mkdirSync(d,{recursive:true});
for(const name of ['launch.sh','sub/app.elf']){
 fs.writeFileSync(path.join(source,name),Buffer.from('new patch · '+name));
 fs.writeFileSync(path.join(card,'Downloads/Patch',name),'old version',{mode:0o755});
}
fs.writeFileSync(path.join(card,'Downloads/Patch/data/preferences.json'),'keep user data');
const child=cp.spawn(path.join(R,'build/nxt-file-worker-host'),['-root',card,'-data',data,'-ready',ready,'-port','0']);
const sleep=ms=>new Promise(r=>setTimeout(r,ms));let browser;
(async()=>{
 try{
  for(let i=0;i<300&&!fs.existsSync(ready);i++)await sleep(20);
  const [port,token,lan]=fs.readFileSync(ready,'utf8').trim().split(/\s+/);
  async function native(route,body){const r=await fetch('http://127.0.0.1:'+port+route,{method:body?'POST':'GET',headers:{'X-NXT-Token':token,'Content-Type':'application/json'},body:body?JSON.stringify(body):undefined});if(!r.ok)throw Error(await r.text());return r.json()}
  async function incoming(){for(let i=0;i<300;i++){const all=(await native('/native/state')).incoming;if(all.length)return all[0];await sleep(20)}throw Error('no incoming')}
  async function conflict(){for(let i=0;i<300;i++){const c=(await native('/native/state')).conflict;if(c)return c;await sleep(20)}throw Error('no conflict')}
  await native('/native/share',{enabled:true});const state=await native('/native/state');
  browser=await chromium.launch({headless:true,...(process.env.NXT_TEST_CHROME?{executablePath:process.env.NXT_TEST_CHROME}:{}),args:['--no-sandbox']});
  const page=await browser.newPage(),errors=[];page.on('pageerror',e=>errors.push(e.message));
  await page.goto('http://127.0.0.1:'+lan);await page.locator('#pin').fill(state.pin);await page.locator('#login-form button').click();await page.locator('#app').waitFor({state:'visible'});
  await page.locator('#folder-files').setInputFiles(source);await page.locator('#upload-dest').selectOption('/Downloads');await page.locator('#send').click();
  let u=await incoming();if(!u.directory)throw Error('folder not requested');await native('/native/receive',{id:u.id,accept:true});
  let c=await conflict();await page.locator('#progress-status').filter({hasText:'Tệp đã tồn tại'}).waitFor();
  if(fs.readFileSync(path.join(card,'Downloads/Patch/launch.sh'),'utf8')!=='old version')throw Error('replaced before choice');
  await native('/native/conflict',{id:c.id,choice:'overwrite',all:true});
  await page.locator('#notice').filter({hasText:'Đã hoàn tất lượt gửi.'}).waitFor({timeout:15000});await page.waitForFunction(()=>!document.querySelector('#files').disabled);
  for(const name of ['launch.sh','sub/app.elf']){
   const a=fs.readFileSync(path.join(source,name)),b=fs.readFileSync(path.join(card,'Downloads/Patch',name));
   if(!a.equals(b)||crypto.createHash('sha256').update(a).digest('hex')!==crypto.createHash('sha256').update(b).digest('hex'))throw Error('patch bytes differ');
   if(!(fs.statSync(path.join(card,'Downloads/Patch',name)).mode&0o111))throw Error('lost executable mode');
  }
  if(fs.existsSync(path.join(card,'Downloads/Patch (2)')))throw Error('duplicated folder');
  if(fs.readFileSync(path.join(card,'Downloads/Patch/data/preferences.json'),'utf8')!=='keep user data')throw Error('user data changed');
  async function select(files){await page.locator('#files').setInputFiles(files);await page.locator('#upload-dest').selectOption('/Downloads');await page.locator('#send').click()}
  const files=['one.txt','two.txt'].map(name=>({name,mimeType:'text/plain',buffer:Buffer.from('new '+name)}));
  for(const f of files)fs.writeFileSync(path.join(card,'Downloads',f.name),'original');
  await select(files);u=await incoming();await native('/native/receive',{id:u.id,accept:true});c=await conflict();await native('/native/conflict',{id:c.id,choice:'keep',all:true});
  for(let i=0;i<300;i++){const pending=(await native('/native/state')).incoming.find(x=>x.state==='pending');if(pending){await native('/native/receive',{id:pending.id,accept:true});break}await sleep(20)}
  await page.locator('#notice').filter({hasText:'Đã hoàn tất lượt gửi.'}).waitFor({timeout:15000});await page.waitForFunction(()=>!document.querySelector('#files').disabled);
  for(const f of files){if(fs.readFileSync(path.join(card,'Downloads',f.name),'utf8')!=='original')throw Error('keep changed original');if(!fs.readFileSync(path.join(card,'Downloads',f.name.replace('.txt',' (2).txt'))).equals(f.buffer))throw Error('missing kept copy')}
  fs.writeFileSync(path.join(card,'Downloads/skip.txt'),'keep this');
  await select({name:'skip.txt',mimeType:'text/plain',buffer:Buffer.from('skip new')});u=await incoming();await native('/native/receive',{id:u.id,accept:true});c=await conflict();await native('/native/conflict',{id:c.id,choice:'skip',all:false});
  await page.locator('#notice').filter({hasText:'Đã bỏ qua 1 tệp'}).waitFor();await page.waitForFunction(()=>!document.querySelector('#files').disabled);
  if(fs.readFileSync(path.join(card,'Downloads/skip.txt'),'utf8')!=='keep this')throw Error('skip overwrote data');
  fs.writeFileSync(path.join(card,'Downloads/resume.txt'),'old resume');
  let resumedPuts=0;const countPuts=request=>{if(request.method()==='PUT')resumedPuts++};page.on('request',countPuts);
  const resumeBytes=Buffer.alloc(64*1024,0x72);
  await select({name:'resume.txt',mimeType:'text/plain',buffer:resumeBytes});u=await incoming();await native('/native/receive',{id:u.id,accept:true});c=await conflict();
  await native('/native/receive',{id:u.id,action:'pause'});await page.locator('#resume').waitFor({state:'visible'});
  if(fs.readFileSync(path.join(card,'Downloads/resume.txt'),'utf8')!=='old resume')throw Error('pause changed original');
  await native('/native/receive',{id:u.id,action:'resume'});await page.locator('#resume').click();await native('/native/conflict',{id:c.id,choice:'overwrite',all:false});
  await page.locator('#notice').filter({hasText:'Đã hoàn tất lượt gửi.'}).waitFor();await page.waitForFunction(()=>!document.querySelector('#files').disabled);
  page.off('request',countPuts);if(resumedPuts!==1||!fs.readFileSync(path.join(card,'Downloads/resume.txt')).equals(resumeBytes))throw Error('resume retransmitted bytes or lost data');
  fs.writeFileSync(path.join(card,'Downloads/cancel.txt'),'old stays');
  await select({name:'cancel.txt',mimeType:'text/plain',buffer:Buffer.alloc(1024,0x65)});u=await incoming();await native('/native/receive',{id:u.id,accept:true});c=await conflict();await native('/native/conflict',{id:c.id,choice:'cancel',all:false});
  await page.locator('#transfer').waitFor({state:'hidden'});
  if(await page.locator('#resume').isVisible())throw Error('cancel offers resume');
  if(fs.readFileSync(path.join(card,'Downloads/cancel.txt'),'utf8')!=='old stays')throw Error('cancel changed original');
  if(fs.existsSync(path.join(card,'.nxtfile/staging',u.id+'.part')))throw Error('cancel left staging data');
  if(errors.length)throw Error(errors.join('\n'));
  console.log(JSON.stringify({folder_merge_preserves_unmatched_data:true,overwrite_all_SHA256:true,executable_permissions_preserved:true,keep_both_batch:true,skip_preserves_original:true,cancel_waiting_conflict:true,pause_resume_conflict_without_retransmit:true,javascript_errors:errors},null,2));
 }finally{if(browser)await browser.close();if(child.exitCode===null){child.kill('SIGTERM');await new Promise(r=>child.once('exit',r))}fs.rmSync(temp,{recursive:true,force:true})}
})().catch(e=>{console.error(e);process.exitCode=1});
