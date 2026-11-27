/* Real browser and worker through a TCP forwarding fixture. No physical USB claim. */
const {chromium}=require('playwright');
const fs=require('fs'),os=require('os'),path=require('path'),cp=require('child_process'),net=require('net'),crypto=require('crypto');
const R=path.resolve(__dirname,'..'),sleep=ms=>new Promise(r=>setTimeout(r,ms));
(async()=>{
 const temp=fs.mkdtempSync(path.join(os.tmpdir(),'nxt-usb-web-')),card=path.join(temp,'card'),data=path.join(temp,'data'),ready=path.join(data,'ready');
 fs.mkdirSync(path.join(card,'Downloads'),{recursive:true});fs.mkdirSync(data);fs.mkdirSync(path.join(R,'build/previews'),{recursive:true});
 // Read-only transport capability fixture: a test process named adbd. It never
 // configures a gadget, accesses USB hardware, or executes commands on a device.
 const adb=cp.spawn('python3',['-c','import ctypes,time;ctypes.CDLL(None).prctl(15,b"adbd",0,0,0);print("ready",flush=True);time.sleep(120)']);
 await new Promise((resolve,reject)=>{adb.stdout.once('data',resolve);adb.once('error',reject)});
 const worker=cp.spawn(path.join(R,'build/nxt-file-worker-host'),['-root',card,'-data',data,'-ready',ready,'-port','0']);
 let browser,proxy;const sockets=new Set();
 try {
  for(let i=0;i<200&&!fs.existsSync(ready);i++)await sleep(25);
  const [port,token,lan]=fs.readFileSync(ready,'utf8').trim().split(/\s+/);
  async function native(route,body){const r=await fetch('http://127.0.0.1:'+port+route,{method:body?'POST':'GET',headers:{'X-NXT-Token':token,'Content-Type':'application/json'},body:body?JSON.stringify(body):undefined});if(!r.ok)throw Error(await r.text());return r.json()}
  if(!(await native('/native/wired')).available)throw Error('ADB fixture not detected');
  await native('/native/share',{enabled:true,mode:'usb'});const state=await native('/native/state');if(!state.usb_only)throw Error('USB mode not selected');
  proxy=net.createServer(socket=>{const upstream=net.connect(Number(lan),'127.0.0.1');for(const s of [socket,upstream]){sockets.add(s);s.on('close',()=>sockets.delete(s));s.on('error',()=>{socket.destroy();upstream.destroy()})}socket.pipe(upstream).pipe(socket)});
  await new Promise(r=>proxy.listen(0,'127.0.0.1',r));const address='http://127.0.0.1:'+proxy.address().port;
  browser=await chromium.launch({headless:true,...(process.env.NXT_TEST_CHROME?{executablePath:process.env.NXT_TEST_CHROME}:{}),args:['--no-sandbox']});
  const page=await browser.newPage();page.setDefaultTimeout(45000);const errors=[],chunks=[];page.on('pageerror',e=>errors.push(e.message));
  await page.goto(address);await page.locator('#login').waitFor({state:'visible'});await page.locator('#pin').fill(state.pin);await page.locator('#login-form button').click();await page.locator('#app').waitFor({state:'visible'});if(!(await page.locator('header .tag').textContent()).includes('USB'))throw Error('USB page not labeled');
  await page.route('**/api/uploads/*',async route=>{const req=route.request();if(req.method()==='PUT')chunks.push(req.postDataBuffer().length);await route.continue()});
  const payload=Buffer.alloc(40*1024*1024,0x6e),expected=crypto.createHash('sha256').update(payload).digest('hex');
  await page.locator('#files').setInputFiles({name:'USB-large.bin',mimeType:'application/octet-stream',buffer:payload});await page.locator('#upload-dest').selectOption('/Downloads');await page.locator('#send').click();
  let incoming;for(let i=0;i<200;i++){incoming=(await native('/native/state')).incoming[0];if(incoming)break;await sleep(25)}if(!incoming)throw Error('no on-device approval');
  await native('/native/receive',{id:incoming.id,accept:true});await page.locator('#notice').filter({hasText:'Đã hoàn tất lượt gửi.'}).waitFor({state:'visible'});
  const got=crypto.createHash('sha256').update(fs.readFileSync(path.join(card,'Downloads/USB-large.bin'))).digest('hex');if(got!==expected)throw Error('forwarded bytes differ');
  if(chunks[0]!==1024*1024||!chunks.some(n=>n>8*1024*1024)||chunks.some(n=>n>32*1024*1024))throw Error('adaptive window not exercised: '+chunks);
  await page.screenshot({path:path.join(R,'build/previews/usb-browser.png'),fullPage:true});if(errors.length)throw Error(errors.join('\n'));
  await native('/native/share',{enabled:false,mode:'usb'});const stopped=await fetch(address+'/api/state');if(stopped.status!==403)throw Error('USB access remained enabled');
  console.log(JSON.stringify({transport:'TCP forwarding fixture for the ADB browser path',physical_usb_tested:false,PIN_required:true,device_approval:true,transfer_40MiB_SHA256:true,adaptive_chunks:chunks,disable_closes_access:true,javascript_errors:errors},null,2));
 }finally{
  if(browser)await browser.close();for(const s of sockets)s.destroy();if(proxy)await new Promise(r=>proxy.close(r));worker.kill('SIGTERM');adb.kill('SIGTERM');await new Promise(r=>worker.once('exit',r));fs.rmSync(temp,{recursive:true,force:true});
 }
})().catch(e=>{console.error(e);process.exitCode=1});
