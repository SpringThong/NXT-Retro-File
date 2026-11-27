/* Real browser/worker regression: pending cancel, mid-transfer pause/resume,
 * cancellation during an in-flight upload, then a clean new transfer. */
const {chromium}=require('playwright');
const fs=require('fs'),os=require('os'),path=require('path'),cp=require('child_process');
const R=path.resolve(__dirname,'..'),temp=fs.mkdtempSync(path.join(os.tmpdir(),'nxt-controls-'));
const card=path.join(temp,'card'),data=path.join(temp,'data'),ready=path.join(data,'ready');
for(const d of ['Downloads','Music','Books','Movies'])fs.mkdirSync(path.join(card,d),{recursive:true});
fs.mkdirSync(data);
const worker=cp.spawn(path.join(R,'build/nxt-file-worker-host'),['-root',card,'-data',data,'-ready',ready,'-port','0']);
const sleep=ms=>new Promise(r=>setTimeout(r,ms));
let browser;
(async()=>{
 try{
  for(let i=0;i<200&&!fs.existsSync(ready);i++)await sleep(20);
  const [port,token,lan]=fs.readFileSync(ready,'utf8').trim().split(/\s+/);
  async function native(route,body){
   const r=await fetch('http://127.0.0.1:'+port+route,{method:body?'POST':'GET',headers:{'X-NXT-Token':token,'Content-Type':'application/json'},body:body?JSON.stringify(body):undefined});
   if(!r.ok)throw Error(await r.text());return r.json();
  }
  async function incoming(){for(let i=0;i<200;i++){const state=await native('/native/state');if(state.incoming.length)return state.incoming[0];await sleep(20)}throw Error('no incoming upload')}
  await native('/native/share',{enabled:true});const state=await native('/native/state');
  browser=await chromium.launch({headless:true,...(process.env.NXT_TEST_CHROME?{executablePath:process.env.NXT_TEST_CHROME}:{}),args:['--no-sandbox']});
  const page=await browser.newPage(),errors=[];page.on('pageerror',e=>errors.push(e.message));
  await page.goto('http://127.0.0.1:'+lan);await page.locator('#pin').fill(state.pin);await page.locator('#login-form button').click();await page.locator('#app').waitFor({state:'visible'});
  async function select(name,buffer){await page.locator('#files').setInputFiles({name,mimeType:'application/octet-stream',buffer});await page.locator('#upload-dest').selectOption('/Downloads');await page.locator('#send').click()}
  async function canceled(id){
   await page.locator('#transfer').waitFor({state:'hidden'});
   if(await page.locator('#resume').isVisible())throw Error('canceled upload offers resume');
   if((await native('/native/state')).incoming.some(u=>u.id===id))throw Error('canceled upload still listed');
   if(fs.existsSync(path.join(card,'.nxtfile/staging',id+'.part')))throw Error('partial bytes retained');
   await page.waitForFunction(()=>!document.querySelector('#files').disabled);
  }
  await select('pending.bin',Buffer.from('pending'));
  let u=await incoming();await native('/native/receive',{id:u.id,action:'cancel'});await canceled(u.id);
  const payload=Buffer.alloc(9*1024*1024,0x6e);
  let held,release;
  const hold=new Promise(r=>held=r),gate=new Promise(r=>release=r);
  await page.route('**/api/uploads/*',async route=>{
   if(route.request().method()==='PUT'&&Number(new URL(route.request().url()).searchParams.get('offset'))>0){held();await gate}
   await route.continue();
  });
  await select('resumed.bin',payload);u=await incoming();await native('/native/receive',{id:u.id,accept:true});
  await Promise.race([hold,sleep(10000).then(()=>{throw Error('second chunk did not start')})]);
  await native('/native/receive',{id:u.id,action:'pause'});release();
  await page.locator('#resume').waitFor({state:'visible'});
  if(!(await page.locator('#progress-status').textContent()).includes('Đã tạm dừng'))throw Error('pause not explained');
  await native('/native/receive',{id:u.id,action:'resume'});await page.locator('#resume').click();
  await page.locator('#notice').filter({hasText:'Đã hoàn tất lượt gửi.'}).waitFor({state:'visible'});
  if(!fs.readFileSync(path.join(card,'Downloads/resumed.bin')).equals(payload))throw Error('resumed bytes differ');
  await page.waitForFunction(()=>!document.querySelector('#files').disabled);await page.unroute('**/api/uploads/*');
  let cancelHeld,cancelRelease;
  const cancelHold=new Promise(r=>cancelHeld=r),cancelGate=new Promise(r=>cancelRelease=r);
  await page.route('**/api/uploads/*',async route=>{if(route.request().method()==='PUT'){cancelHeld();await cancelGate}await route.continue()});
  await select('canceled.bin',Buffer.alloc(1024*1024,0x74));u=await incoming();await native('/native/receive',{id:u.id,accept:true});
  await Promise.race([cancelHold,sleep(10000).then(()=>{throw Error('cancel upload did not start')})]);
  await native('/native/receive',{id:u.id,action:'pause'});await native('/native/receive',{id:u.id,action:'cancel'});cancelRelease();await canceled(u.id);
  if(fs.existsSync(path.join(card,'Downloads/canceled.bin')))throw Error('canceled destination exists');
  await page.unroute('**/api/uploads/*');
  await select('after-cancel.bin',Buffer.from('new transfer'));u=await incoming();await native('/native/receive',{id:u.id,accept:true});
  await page.locator('#notice').filter({hasText:'Đã hoàn tất lượt gửi.'}).waitFor({state:'visible'});
  if(fs.readFileSync(path.join(card,'Downloads/after-cancel.bin'),'utf8')!=='new transfer')throw Error('next transfer failed');
  if(errors.length)throw Error(errors.join('\n'));
  console.log(JSON.stringify({pending_cancel:'passed',pause_resume_preserves_bytes:'passed',cancel_while_paused_and_in_flight:'passed',canceled_controls_cleared:'passed',next_transfer:'passed',javascript_errors:errors},null,2));
 }finally{
  if(browser)await browser.close();worker.kill('SIGTERM');await new Promise(r=>worker.once('exit',r));fs.rmSync(temp,{recursive:true,force:true});
 }
})().catch(e=>{console.error(e);process.exitCode=1});
