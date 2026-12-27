"""Smoke-test the actual APK assets with a simulated Java bridge. No network or OS commands."""
import os
import time
from playwright.sync_api import sync_playwright
from pathlib import Path
import zipfile,mimetypes,sys
repo = Path(__file__).resolve().parents[2]
z = zipfile.ZipFile(sys.argv[1] if len(sys.argv) > 1 else repo / "android/YaoLink.apk")
root = repo / "ui/web"
def mock(route):
 req=route.request
 path=req.url.split('.net/')[-1].split('?')[0]
 if path in ['phone.html','phone.js','link.js','ui.css','controls.css','logo.svg','icons.js','native.js']:
  route.fulfill(body=z.read('assets/'+path),content_type=mimetypes.guess_type(path)[0],headers={'Content-Security-Policy':"default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data: https://*.hdslb.com https://*.biliimg.com; base-uri 'none'; form-action 'none'; frame-src 'none'"})
 elif path in ['admin.html','admin.js']:
  route.fulfill(body=(root/path).read_bytes(),content_type=mimetypes.guess_type(path)[0])
 elif path=='status' or path=='startup':
  route.fulfill(json=dict(ip='192.168.1.42',auto=True,port='39821',canAuto=True,web=True,nets=[{'IP':'192.168.1.42','Name':'以太网'}],features={k:True for k in ['Files','Clipboard','Favorites','Advanced','Queue','Standby']},ready=True,count=1,devices=[dict(Name='Android 手机',App=True,Power=True,ID='aa38be57c1',IP='192.168.1.43',Files=True,Clipboard=True)]))
 elif path=='storage/dir':route.fulfill(json='D:/Downloads')
 else:route.fulfill(json=[])
with sync_playwright() as pw:
 b=pw.chromium.launch(executable_path=os.getenv('CHROMIUM'))
 err=[]
 m=b.new_page(viewport={'width':390,'height':795},device_scale_factor=2,is_mobile=True,has_touch=True)
 for p in [m]:
  p.set_default_timeout(4300);p.on('pageerror',lambda e:err.append(str(e)));p.route('**/*',mock)
 m.add_init_script('''window.power={phase:"",host:"客厅电脑",id:"",note:"",left:0,action:"",canSession:true,canShutdown:false};
 window.paired=false;window.deviceReady=false;window.Emitted=[];
 window.controlCalls=[];window.powerCalls=[];window.authCalls=[];window.mediaCalls=[];
 window.networkError=0;window.wrongAction=false;window.cancelled=new Set();
 window.mockUnlock=1;window.hold=false;window.sessionCalls=[];
 function requestSessionMock(action,id,ip){
   if(!power?.canSession||ip!==YaoNative.host()||networkError) throw Error("Invalid session request");
   sessionCalls.push({action,id,ip});
   if(!hold) setTimeout(()=>nativeReply(id,200,JSON.stringify({...power,action,phase:"sending"})),20);
 }
 window.YaoNative={
 unlockState:()=>mockUnlock,unlockTarget:()=>"客厅电脑 · 192.168.1.42",unlockSetup:()=>controlCalls.push("setup"),
 unlockScreen:()=>controlCalls.push("boot"),
 requestLock:(id,ip)=>requestSessionMock("lock",id,ip),requestSleep:(id,ip)=>requestSessionMock("sleep",id,ip),
 stopSessionRequest:id=>nativeReply(id,409,"已取消操作。"),
 forget:()=>{window.paired=false},cancel:id=>cancelled.add(id),
 requestShutdown:(id,ip,delay)=>{
 if(ip!==YaoNative.host() || ![0,30].includes(delay) || power.canShutdown===false || networkError)
   throw Error("Unbound shutdown");
 if(wrongAction){nativeReply(id,409,"未能核对电脑、操作或时间，请重新发起。");return}
 authCalls.push({ip,delay,pc:power.host});
 if(hold){nativeReply(id,403,"未通过验证，未提交操作。");return}
 window.power.id=crypto.randomUUID().replaceAll('-','')+'a'.repeat(16);
 window.power.delay=delay;
 if(delay===30 && power.canSchedule!==true) throw Error("Timer unsupported");
 if(power.canSchedule)window.power.scheduled=delay===30;
 if(power.canShutdown===true)window.power.action='shutdown';
 window.power.phase=delay===30?"waiting":"sending";
 window.power.left=delay;
 nativeReply(id,200,JSON.stringify(window.power))},
 host:()=>paired?'192.168.1.42':'',identity:()=>'37E18A52',discover:()=>{},home:()=>{},scan:()=>enrollApp('{}'),
 send:(id,path,headers,body,bin,dest)=>{
 Emitted.push([path,headers,bin,dest]);
 let val=true,status=200;
 if(path==='enroll')paired=true;
 if(path==='state'){
 status=networkError || (deviceReady?200:425);
 val={shutdown:window.power,online:true,features:Object.fromEntries("Files Clipboard Advanced Standby Favorites Lists Search Recommend Popular Ranking Fullscreen Volume Seek Rate PrevNext Danmu Covers History System Later".split(" ").map(k=>[k,true])),self:{ID:"a610627c",Files:true,Clipboard:true},tabs:[{ID:"p/1",Site:"哔哩哔哩",Media:"BV0000000001:1",Title:"山野漫游 · 雪中的森林",Paused:false,Duration:2106,Time:772,Volume:.62,Rate:1,Ready:true,CanFull:true,ListCap:true,LibraryCap:true,ExploreCap:true,FeedCap:true}]}}
 if(path==="cmd")mediaCalls.push(JSON.parse(body));
 if(path.startsWith('power/')){
   const req=JSON.parse(body);
   powerCalls.push([path,req]);
   if(req.Action!=="shutdown" || power.canShutdown===false)throw Error("Unexpected power action");
   if(path==='power/cancel'||path==='power/beat'){
     if(req.ID!==power.id)throw Error("Mismatched ticket");
     if(path==='power/cancel'){window.power.phase='cancelled';window.power.note="手机已取消关机"}
     val=window.power;
   }else throw Error("Unexpected direct power confirmation");
 }
 if(path.startsWith('link/list'))val=[{Kind:'file',FromPC:true,Created:1756000000,ID:'abc',Size:4200000,Mode:'direct',Name:'旅行相册.zip',Count:0,Expected:0}];
 if(path.startsWith('link/offset'))val={offset:0,done:false};
 if(path.startsWith('link/chunk'))val={done:true,offset:window.bsize};
 if(path.startsWith('link/url')) val='/fetch/'+'a'.repeat(48);
 const payload=status===200?JSON.stringify(val):status===503?"N01 · 未连上电脑，请确认同一网络、电脑 IP 和端口 39822":"需要配对";
 const delay=path==="state" && window.delayState?window.delayState:20;
 if(path==="state")window.delayState=0;
 setTimeout(()=>{if(!cancelled.has(id))nativeReply(id,status,payload)},delay);
 },begin:(n)=>{window.bsize=n;return true},push:()=>true
 };''')
 m.goto('https://appassets.androidplatform.net/phone.html')
 def until(expression):
  # Playwright's wait_for_function retries through eval, which the APK CSP
  # intentionally blocks. Poll through Playwright without weakening the CSP.
  deadline = time.monotonic() + 5
  while not m.evaluate(expression):
   assert time.monotonic() < deadline, (expression, err)
   m.wait_for_timeout(40)

 def shot(name):
  output=os.getenv("YAOLINK_PREVIEW")
  if output:
   Path(output).mkdir(parents=True,exist_ok=True)
   m.evaluate("document.fonts.ready")
   m.wait_for_timeout(150)
   m.screenshot(path=Path(output)/(name+".png"))

 def controls(selector, session=False, shutdown=False):
  m.click(selector)
  m.wait_for_selector("#controlMain")
  assert not m.locator("#side[open], #phoneSettings[open]").count()
  assert not m.locator("#shutdownPage,#refreshControl,#doShutdown,#controlsSettings").count()
  assert not m.locator("#wakeOnly,#bootNow,#loginBlock,#bootTitle,#bootStatus").count()
  assert not m.is_visible("#shutdownTime")
  assert not m.is_visible("#after30") and not m.is_visible("#rightNow")
  assert m.locator("#controlKeys > button").count()==4
  assert m.eval_on_selector_all("#controlKeys > button","bs=>bs.map(b=>b.id)")==["lockPC","sleepPC","shutdownPC","wakePC"]
  assert m.eval_on_selector_all("#controlKeys > button","bs=>bs.map(b=>b.firstChild.nextSibling.textContent)")==["锁定","睡眠","关机","唤醒"]
  assert m.locator("#controlKeys > button > svg").count()==4
  assert m.evaluate("""()=>{const [a,b,c,d]=[...$('controlKeys').children].map(el=>el.getBoundingClientRect());
   return a.left===c.left && b.left===d.left && a.top===b.top && c.top===d.top && a.right<b.left && a.bottom<c.top}""")
  for k in ("lockPC","sleepPC","shutdownPC","wakePC"):
   assert m.is_visible("#"+k), k
  needs_app = not m.evaluate("YaoNative.host()")
  assert m.is_enabled("#lockPC")== (session or needs_app)
  assert m.is_enabled("#sleepPC")== (session or needs_app)
  assert m.is_enabled("#shutdownPC")== (shutdown or needs_app)
  assert m.is_visible("#unlockSetup")==m.evaluate("mockUnlock!==0")
  assert m.evaluate("document.body.scrollWidth <= innerWidth && $('powerDialog').scrollWidth <= innerWidth")
  assert m.evaluate("getComputedStyle($('controlKeys')).display==='grid'")

 def key_layout():
  return m.evaluate("""()=>{
   const r=$('controlKeys').getBoundingClientRect(), bar=$('powerDialog').querySelector('.controlBar').getBoundingClientRect();
   const visible=[...$('controlKeys').children].every(b=>{
     const q=b.getBoundingClientRect();return q.top>=bar.bottom && q.bottom<=innerHeight && q.left>=0 && q.right<=innerWidth &&
       b.contains(document.elementFromPoint(q.left+q.width/2,q.top+q.height/2));
   });
   return {center:(r.top+r.bottom)/2,visible,wide:$('powerDialog').scrollWidth>innerWidth};
  }""")
 sizes = [(320,480),(360,640),(375,812),(390,844),(412,915),(430,932),(844,390),(640,320),(390,795)]

 controls("#controlsPair")
 assert "App 配对码" in m.inner_text("#remoteHelp") and "右上角「配对」" in m.inner_text("#remoteHelp")
 assert m.inner_text("#unlockSetup")=="配对" and m.is_enabled("#wakePC")
 for width,height in sizes:
  m.set_viewport_size({"width":width,"height":height})
  m.evaluate("$('powerDialog').scrollTop=0")
  layout=key_layout()
  assert layout["visible"] and not layout["wide"]
  assert m.evaluate("""()=>{const el=$('unlockSetup'),r=el.getBoundingClientRect();
   return r.width>=44 && r.height>=44 && r.right<=innerWidth && r.left>$('controlTitle').getBoundingClientRect().right &&
    el.contains(document.elementFromPoint(r.left+r.width/2,r.top+r.height/2));}""")
  if height>width: assert .53 <= layout["center"]/height <= .60
  if width==320: shot("phone-setup-small")
 shot("phone-setup")
 for button,action in (("lockPC","锁定"),("sleepPC","睡眠"),("shutdownPC","关机"),("wakePC","唤醒")):
  m.click("#"+button)
  hint=m.inner_text("#sessionNotice")
  if button=="wakePC":
   assert "右上角「配对」" in hint and "解锁专用码" in hint
   shot("phone-wake-help")
  else:
   assert action in hint and "首页" in hint and "App 配对码" in hint
   if button=="lockPC": shot("phone-lock-help")
  assert not m.is_visible("#shutdownTime")
  assert m.evaluate("!controlCalls.length && !sessionCalls.length && !powerCalls.length && !authCalls.length && !Emitted.length && !paired")
 m.click("#unlockSetup")
 assert m.evaluate("controlCalls")==["setup"]
 m.evaluate("window.mockUnlock=0;refreshControls()")
 assert not m.is_enabled("#wakePC") and not m.is_visible("#unlockSetup")
 assert "Android 11" in m.inner_text("#wakeTip")
 m.evaluate("window.mockUnlock=3;refreshControls()")
 assert m.inner_text("#unlockSetup")=="继续配对"
 m.click("#wakePC")
 assert m.evaluate("controlCalls")==["setup"] and "继续配对" in m.inner_text("#sessionNotice")
 m.click("#unlockSetup")
 assert m.evaluate("controlCalls")==["setup","setup"]
 print("Unpaired controls only show matching hints. Setup and pending verification use the top right action.")
 m.evaluate("window.mockUnlock=2")
 m.click("#wakePC")
 assert m.evaluate("controlCalls")==["setup","setup"] and "已变化" in m.inner_text("#sessionNotice")
 m.click("#powerClose")
 m.evaluate("()=>{window.mockUnlock=2;window.paired=true;window.networkError=503;return startApp()}")
 m.wait_for_selector("#tryAgain")
 controls("#controlsPair")
 assert "离线" in m.inner_text("#remoteLink")
 assert m.inner_text("#unlockSetup")=="管理配对"
 shot("phone-offline")
 assert m.inner_text("#controlHost")=="客厅电脑"
 assert m.is_enabled("#wakePC")
 m.click("#wakePC")
 m.evaluate("controlResult('already')")
 assert m.inner_text("#sessionNotice")=="已进入桌面"
 m.click("#wakePC")
 assert not m.inner_text("#sessionNotice")
 m.evaluate("controlResult('unconfirmed')")
 assert "请先查看电脑屏幕" in m.inner_text("#sessionNotice")
 m.set_viewport_size({"width":320,"height":480})
 assert m.evaluate("$('sessionNotice').getBoundingClientRect().bottom<=innerHeight")
 for outcome,hint in (("vpn","分应用直连"),("vpndenied","分应用设置"),("networkdenied","本地网络权限"),
                      ("offline","同一子网"),("wifivpn","家庭 Wi-Fi"),("changed","已切换"),("address","地址分配")):
  m.evaluate("outcome => controlResult(outcome)",outcome)
  assert hint in m.inner_text("#sessionNotice")
  assert m.evaluate("""()=>{const n=$('sessionNotice'),r=n.getBoundingClientRect();
   return r.bottom<=innerHeight && r.top>=$('controlKeys').getBoundingClientRect().bottom
    && n.scrollWidth<=n.clientWidth && n.classList.contains('warn')}""")
  if outcome=="vpn": shot("phone-vpn")
 m.set_viewport_size({"width":390,"height":795})
 m.evaluate("controlResult('unlocked')")
 assert m.inner_text("#sessionNotice")=="已解锁"
 m.click("#unlockSetup")
 assert m.evaluate("controlCalls")==["setup","setup","boot","boot","setup"]
 m.click("#powerClose")
 m.evaluate("window.networkError=0")
 m.click("#scan")
 m.wait_for_selector("#checkCode")
 controls("#controlsPair")
 m.click("#powerClose")
 m.evaluate("()=>{window.deviceReady=true;return startApp()}")
 m.wait_for_selector("#portal")
 m.get_by_text("媒体遥控",exact=True).first.wait_for()
 assert not m.is_visible("#powerCard")
 shot("phone-home")
 controls("#controlsCard", session=True)
 m.evaluate("window.mockUnlock=1;refreshControls()")
 assert m.inner_text("#unlockSetup")=="配对"
 assert m.is_enabled("#lockPC") and m.is_enabled("#sleepPC") and not m.is_enabled("#shutdownPC")
 before=m.evaluate("controlCalls.slice()")
 m.click("#wakePC")
 assert m.evaluate("controlCalls")==before and "解锁专用码" in m.inner_text("#sessionNotice")
 m.evaluate("window.mockUnlock=2;refreshControls();noticeSession('')")
 assert "远程关机" in m.inner_text("#remoteHelp")
 assert m.evaluate("powerCalls.length===0 && authCalls.length===0 && sessionCalls.length===0")
 m.click("#lockPC")
 until("document.querySelector('#sessionNotice').textContent.includes('锁定请求已送达')")
 m.click("#sleepPC")
 until("document.querySelector('#sessionNotice').textContent.includes('睡眠请求已送达')")
 assert m.evaluate("sessionCalls.map(x=>x.action)")==["lock","sleep"]
 assert m.evaluate("powerCalls.length===0 && authCalls.length===0")
 m.evaluate("window.hold=true");m.click("#lockPC");m.click("#cancelSession")
 until("document.querySelector('#sessionNotice').textContent.includes('已取消')")
 m.click("#powerClose")
 m.evaluate("()=>{window.power=null;return poll()}")
 until("desktopPower===null")
 m.click("#menuBtn")
 controls("#controlsMenu")
 assert "锁定与睡眠" in m.inner_text("#remoteHelp")
 shot("phone-permissions")
 m.evaluate("()=>{window.power={host:'客厅电脑',phase:'',canSession:true,canShutdown:true,canSchedule:true,action:''};return poll()}")
 m.wait_for_selector("#lockPC:enabled")
 m.wait_for_selector("#shutdownPC:enabled")
 for width,height in sizes:
  m.set_viewport_size({"width":width,"height":height})
  m.evaluate("$('powerDialog').scrollTop=0")
  layout=key_layout()
  print("Controls",width,height,layout)
  assert layout["visible"] and not layout["wide"]
  if height>width:
   assert .53 <= layout["center"]/height <= .60
   m.evaluate("controlResult('vpn')")
   assert abs(key_layout()["center"]-layout["center"])<1
   m.evaluate("noticeSession('')")
  if (width,height) in [(320,480),(430,932),(844,390)]: shot("control-"+str(width))
 m.evaluate("document.querySelectorAll('#controlKeys button').forEach(b=>b.style.fontSize='22px')")
 assert key_layout()["visible"]
 m.evaluate("document.querySelectorAll('#controlKeys button').forEach(b=>b.style.fontSize='')")
 assert m.inner_text("#remoteTarget")=="电脑操作"
 m.evaluate("YaoNative.unlockTarget=()=>'书房电脑 · 192.168.1.4';refreshControls()")
 assert "书房电脑" in m.inner_text("#remoteHelp") and "客厅电脑" in m.inner_text("#controlHost")
 assert not m.is_enabled("#wakePC") and m.is_enabled("#unlockSetup")
 m.evaluate("YaoNative.unlockTarget=()=>'';refreshControls()")
 assert not m.is_enabled("#wakePC") and "请检查配对" in m.inner_text("#wakeTip")
 m.evaluate("YaoNative.unlockTarget=()=>'客厅电脑 · 192.168.1.42';refreshControls()")
 assert m.is_enabled("#wakePC")
 key_center=key_layout()["center"]
 shot("phone-controls")
 m.click("#shutdownPC")
 m.wait_for_selector("#shutdownTime[open]")
 assert m.is_disabled("#rightNow") and m.is_disabled("#after30")
 m.wait_for_selector("#after30:enabled")
 shot("phone-timing")
 assert m.evaluate("authCalls.length===0")
 for w,h in [(320,568),(844,390),(390,795)]:
  m.set_viewport_size({"width":w,"height":h})
  assert m.evaluate("$('shutdownTime').scrollWidth<=$('shutdownTime').clientWidth && $('rightNow').getBoundingClientRect().bottom<=innerHeight")
 m.evaluate("appBack()")
 assert m.is_visible("#powerDialog") and not m.is_visible("#shutdownTime")
 m.click("#shutdownPC")
 m.click("#dismissShutdown")
 assert m.evaluate("authCalls.length===0")
 m.click("#shutdownPC")
 m.evaluate("()=>{power.canShutdown=false;return poll()}")
 until("!$('shutdownTime').open")
 assert m.evaluate("authCalls.length===0")
 m.click("#powerClose")
 m.evaluate("()=>{window.networkError=503;return poll()}")
 until("document.getElementById('link').textContent==='重新连接中'")
 controls("#controlsCard")
 m.click("#powerClose")
 print("Unified App controls, offline navigation, denied / session-only / both grants, lock, sleep and cancellation OK")

 # A legacy 3.1.5 server has no explicit capabilities. It still supports
 # shutdown, including returning from the immediate-shutdown confirmation.
 m.evaluate("""()=>{
   window.networkError=0;
   window.power={phase:"",host:"客厅电脑",id:"",note:"",left:0};
   return poll();
 }""")
 until("powerState?.host==='客厅电脑'")
 controls("#controlsCard", shutdown=True)
 assert "更新电脑端" in m.inner_text("#remoteHelp")
 m.click("#shutdownPC")
 m.wait_for_selector("#rightNow:enabled")
 assert m.is_disabled("#after30") and "更新电脑端" in m.inner_text("#delayTip")
 m.click("#rightNow")
 until("authCalls.length===1 && authCalls[0].delay===0 && !power.phase")
 assert "未通过验证" in m.inner_text("#sessionNotice")
 m.evaluate("window.hold=false")
 assert m.evaluate("!powerCalls.length")

 # A completed session action must not block shutdown or masquerade as one.
 m.evaluate("""()=>{
   window.power={phase:"accepted",host:"客厅电脑",id:"b".repeat(48),note:"已锁定",left:0,
                 action:"lock",canSession:true,canShutdown:true,canSchedule:true};
   return poll();
 }""")
 until("powerState?.canShutdown===true && powerState.phase===''")
 m.evaluate("window.wrongAction=true")
 m.click("#shutdownPC")
 m.click("#after30")
 m.get_by_text("未能核对电脑、操作或时间，请重新发起。",exact=True).wait_for()
 assert not m.is_visible("#doShutdown")
 assert m.evaluate("authCalls.length===1")
 m.evaluate("window.wrongAction=false;power.host='客厅电脑';syncPower(power)")
 m.click("#shutdownPC")
 m.click("#after30")
 m.wait_for_selector("#seconds")
 assert m.inner_text("#seconds")=="30 秒后关机"
 assert m.evaluate("document.getElementById('seconds').offsetHeight < 40")
 assert "后台" in m.inner_text("#timerHint")
 assert m.evaluate("authCalls.length===2 && authCalls[1].delay===30 && authCalls[1].pc==='客厅电脑'")
 assert m.is_disabled("#wakePC") and m.is_disabled("#shutdownPC")
 assert abs(key_layout()["center"]-key_center)<1
 shot("phone-countdown")
 # While backgrounded, no phone activity should drive the timer. On resume
 # the PC's actual remaining time wins over the previously displayed value.
 m.evaluate("""()=>{
    Object.defineProperty(document,'hidden',{value:true,configurable:true});
    document.dispatchEvent(new Event("visibilitychange"));
 }""")
 until("!working")
 m.wait_for_timeout(1700)
 assert m.evaluate("powerCalls.length===0")
 m.evaluate("""()=>{
    power.left=17;
    delete document.hidden;
    resumeComputerControls();
 }""")
 until("$('seconds').textContent==='17 秒后关机'")
 assert m.evaluate("authCalls.length===2 && powerCalls.length===0")
 m.click("#powerClose")
 assert m.is_visible("#powerCard") and "17 秒" in m.inner_text("#powerCaption")
 m.click("#powerCard")
 # Losing the connection must not be presented as a successful cancellation.
 m.evaluate("window.networkError=503;resumeComputerControls()")
 until("!connectedPC")
 assert m.is_disabled("#abortJob") and "断开" in m.inner_text("#timerHint")
 # A very slow prior read must not hold up foreground cancellation.
 until("!working")
 m.evaluate("""()=>{
   window.networkError=0;power.left=14;window.delayState=1300;poll();
   power.left=9;resumeComputerControls();
 }""")
 until("$('seconds').textContent==='9 秒后关机'")
 assert m.evaluate("working")
 assert m.is_enabled("#abortJob") and m.evaluate("authCalls.length===2")
 m.click("#abortJob")
 m.get_by_text("已取消关机",exact=True).first.wait_for()
 m.wait_for_selector("#shutdownPC:enabled")
 until("!working")
 assert not m.is_visible("#timerPane") and not m.is_visible("#powerCard")
 assert m.evaluate("powerCalls.length===1 && powerCalls[0][0]==='power/cancel' && powerCalls[0][1].ID===power.id")
 m.click("#shutdownPC")
 m.click("#rightNow")
 until("power.phase==='sending' && authCalls.length===3 && authCalls[2].delay===0")
 assert m.evaluate("powerCalls.every(([path])=>path==='power/cancel')")
 m.click("#powerClose")
 print("Smart wake and target match, old host guard, timer sheet, resume, disconnect, reconnect, cancel, no heartbeat and immediate OK")

 m.click("#menuBtn");m.click("#biliMenu summary")
 m.click("#mediaTab");m.wait_for_selector("#seek")
 m.click("#transport [data-act=next]")
 until("mediaCalls.some(v=>v.Action==='next' && v.ID==='p/1')")
 m.click("#menuBtn");m.click("#xTab");m.wait_for_selector("#fileBlock")
 m.get_by_text("旅行相册.zip",exact=True).wait_for()
 m.set_input_files("#files",dict(name="file.bin",mimeType="application/octet-stream",buffer=b"var"*200000))
 until("Emitted.some(v=>v[0].startsWith('link/chunk'))")
 m.wait_for_selector("#progRow",state="hidden")
 m.get_by_text("下载",exact=True).first.click()
 until("Emitted.some(v=>v[0].startsWith('fetch/'))")
 m.click("#menuBtn");m.click("#side [data-place=clips]");m.fill("#draft","test");m.click("#sendClip")
 until("Emitted.some(v=>v[0].includes('kind=text'))")
 print("App navigation, pairing, media command, file upload, save and clipboard OK")

 # Revocation only removes the App pairing. Independent unlock setup stays reachable.
 m.evaluate("()=>{window.networkError=401;return poll()}")
 m.wait_for_selector("#nativePair")
 assert not m.is_visible("#powerCard")
 controls("#controlsPair")
 assert m.evaluate("!paired && authCalls.length===3")
 assert m.inner_text("#unlockSetup")=="管理配对"
 before=m.evaluate("controlCalls.slice()")
 m.click("#shutdownPC")
 assert "App 配对码" in m.inner_text("#sessionNotice") and not m.is_visible("#shutdownTime")
 m.click("#wakePC")
 assert m.evaluate("controlCalls")==before+["boot"] and m.evaluate("authCalls.length===3")
 print("Control panel after App pairing revocation OK")
 # Recreate the full document with no saved timer and a previously paired
 # device. It should discover and cancel the PC job without any new approval.
 m.reload()
 m.evaluate("""()=>{
   window.paired=true;window.deviceReady=true;window.mockUnlock=2;
   window.power={host:'客厅电脑',id:'e'.repeat(48),action:'shutdown',phase:'waiting',
     delay:30,scheduled:true,left:8,canShutdown:true,canSchedule:true,canSession:true};
   return startApp();
 }""")
 m.wait_for_selector("#powerCard")
 m.click("#powerCard")
 assert "8 秒" in m.inner_text("#seconds")
 m.click("#abortJob")
 until("power.phase==='cancelled' && !$('timerPane').offsetHeight")
 assert m.evaluate("!authCalls.length && powerCalls.length===1 && powerCalls[0][1].ID===power.id")
 print("Cold start found the existing PC timer and cancelled by original ID")
 a=b.new_page(viewport={'width':1366,'height':885},device_scale_factor=1.3);a.route('**/*',mock);a.on('pageerror',lambda e:err.append(str(e)))
 a.goto('https://appassets.androidplatform.net/admin.html');a.wait_for_timeout(500)
 print('Errors',err);assert not err
