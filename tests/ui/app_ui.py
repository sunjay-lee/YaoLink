"""Smoke-test the actual APK assets with a simulated Java bridge. No network or OS commands."""
import os
from playwright.sync_api import sync_playwright
from pathlib import Path
import zipfile,base64,json,mimetypes,sys
repo = Path(__file__).resolve().parents[2]
z = zipfile.ZipFile(sys.argv[1] if len(sys.argv) > 1 else repo / "android/YaoLink.apk")
root = repo / "ui/web"
logo=base64.b64encode(z.read('assets/logo.svg')).decode()
def mock(route):
 req=route.request
 path=req.url.split('.net/')[-1].split('?')[0]
 if path in ['phone.html','phone.js','link.js','ui.css','logo.svg','icons.js','native.js']:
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
 m.add_init_script('''window.power={phase:"",host:"TestPC",id:"",note:"",left:0};window.paired=false;window.deviceReady=false;window.Emitted=[]; window.YaoNative={
 verifyShutdown:(id,job,delay,pc)=>{window.power.phase=delay===30?"waiting":"sending";window.power.left=30;nativeReply(id,200,JSON.stringify(window.power))},
 host:()=>paired?'192.168.1.42':'',identity:()=>'37E18A52',discover:()=>{},home:()=>{},scan:()=>enrollApp('{}'),
 send:(id,path,headers,body,bin,dest)=>{
 Emitted.push([path,headers,bin,dest]);
 let val=true,status=200;
 if(path==='enroll')paired=true;
 if(path==='state'){
 if(!deviceReady)status=425;
 val={shutdown:window.power,online:true,features:Object.fromEntries("Files Clipboard Advanced Standby Favorites Lists Search Recommend Popular Ranking Queue Fullscreen Volume Seek Rate PrevNext Danmu Auto Covers History System Later".split(" ").map(k=>[k,true])),self:{ID:"a610627c",Files:true,Clipboard:true},tabs:[{ID:"p/1",Site:"哔哩哔哩",Media:"BV0000000001:1",Title:"山野漫游 · 雪中的森林",Paused:false,Duration:2106,Time:772,Volume:.62,Rate:1,Ready:true,CanFull:true,ListCap:true,LibraryCap:true,ExploreCap:true,FeedCap:true}]}}
 if(path==='power/prepare'){window.power.phase='prepared';window.power.id=crypto.randomUUID().replaceAll('-','')+'a'.repeat(16);window.power.delay=JSON.parse(body).Delay;val=window.power}
 if(path==='power/cancel'){window.power.phase='cancelled';window.power.note="手机已取消关机";val=window.power}
 if(path==='power/beat')val=window.power;
 if(path.startsWith('link/list'))val=[{Kind:'file',FromPC:true,Created:1756000000,ID:'abc',Size:4200000,Mode:'direct',Name:'旅行相册.zip',Count:0,Expected:0}];
 if(path.startsWith('link/offset'))val={offset:0,done:false};
 if(path.startsWith('link/chunk'))val={done:true,offset:window.bsize};
 if(path.startsWith('link/url')) val='/fetch/'+'a'.repeat(48);
 setTimeout(()=>nativeReply(id,status,JSON.stringify(val)),20);
 },begin:(n)=>{window.bsize=n;return true},push:()=>true
 };''')
 m.goto('https://appassets.androidplatform.net/phone.html')
 def shot(name):
  m.wait_for_timeout(270)
 shot('a30pair')
 print('boot',err,m.locator('body').inner_text()[:90])
 m.click('#scan');m.wait_for_selector('#checkCode');shot('a30confirm');m.evaluate('window.deviceReady=true')
 m.wait_for_selector('#portal');m.get_by_text('山野漫游 · 雪中的森林',exact=True).first.wait_for();shot('a30home')
 m.click('#powerCard');shot("a30choose");m.click("#rightNow");m.wait_for_selector('#doShutdown');m.wait_for_timeout(880);shot('a30now');m.click("#powerBack")
 m.click('#after30');m.wait_for_timeout(910);m.click('#doShutdown');m.wait_for_selector('#seconds');shot("a30count");m.click("#abortJob");m.get_by_text("手机已取消关机",exact=True).first.wait_for();m.click('#powerClose')
 print("App UI immediately + back, delayed + Android authentication mock + cancel OK")
 m.click('#menuBtn');m.click('#biliMenu summary');shot('a30menu')
 m.click('#mediaTab');m.wait_for_selector('#seek');shot('a30remote')
 m.click('#menuBtn');m.click('#xTab');m.wait_for_selector('#fileBlock');m.get_by_text("旅行相册.zip",exact=True).wait_for()
 m.set_input_files('#files',dict(name='file.bin',mimeType='application/octet-stream',buffer=b'var'*200000));m.wait_for_selector('#progRow',state='hidden')
 m.get_by_text("下载",exact=True).first.click();m.wait_for_timeout(300)
 calls=m.evaluate("Emitted.map(v=>v[0])")
 assert any('chunk' in v for v in calls) and any('fetch' in v for v in calls),calls
 m.click('#menuBtn');m.click('#side [data-place=clips]');m.fill('#draft','test');m.click('#sendClip');m.wait_for_timeout(220);assert m.evaluate('Emitted.some(v=>v[0].includes("kind=text"))')
 print('App UI navigation, pairing, file upload, save, clipboard with mocked native bridge OK',err)
 a=b.new_page(viewport={'width':1366,'height':885},device_scale_factor=1.3);a.route('**/*',mock);a.on('pageerror',lambda e:err.append(str(e)))
 a.goto('https://appassets.androidplatform.net/admin.html');a.wait_for_timeout(500)
 print('Errors',err);assert not err
