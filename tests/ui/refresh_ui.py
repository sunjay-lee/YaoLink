"""Exercise the APK's own assets and Web page separately. No OS action or external service."""
import mimetypes
import os
import sys
import zipfile
from pathlib import Path

from playwright.sync_api import sync_playwright

web = Path(__file__).resolve().parents[2] / 'ui/web'
apk = zipfile.ZipFile(sys.argv[1])
output = os.getenv("YAOLINK_PREVIEW")
url = 'https://appassets.androidplatform.net/'
stub = """
window.calls = [];
window.failing = false;
window.enabled = false;
const features = Object.fromEntries(
  "Files Clipboard Advanced Standby Favorites Lists Series Search Recommend Popular Ranking Queue Fullscreen Volume Seek Rate PrevNext Danmu Auto Covers History System Later Updates LaterDelete LaterWrite".split(' ').map(k=>[k,true]));
const items = Array.from({length:20}, (_, i)=>({
  key:"BV"+String(i+2).padStart(10,"0")+":1", seconds:369+i*99,
  title:["沿着山脊，走进冬日的第一场雪","城市漫游 · 入夜的江岸","用长曝光记录星轨","跨过峡谷的列车","一面湖的四季","风从林间穿过","山里的第一杯手冲咖啡","飞鸟与日落"][i%8],
  author:["山野笔记","漫游手记","光与影","铁路散步"][i%4],
  views:134600-i*3753, rank:i+1, mid:String(i%4+42),
  image:"https://i0.hdslb.com/bfs/demo/"+(i%6)+".jpg"
}));
const device = {ID:"c1a51123",Name:"手机",Files:true,Clipboard:true,IP:"192.168.50.23"};
const tab = window.tab = {ID:"demo/1", Site:"哔哩哔哩", Media:"BV0000000001:1", Title:"山野漫游 · 雪中的森林",
  Paused:false, Duration:2106,Time:772,Volume:.62,Rate:1,Ready:true,CanFull:true,ListCap:true,
  LibraryCap:true,ExploreCap:true,FeedCap:true,Count:3,QueueActive:true,QueuePrev:true,QueueRevision:7};
function respond(path,body) {
  if (path==="status") return {ip:"192.168.50.10",auto:true,port:"39821",canAuto:true,web:true,
    nets:[{IP:"192.168.50.10",Name:"以太网"}],features,ready:true,count:2,
    devices:[{...device,Name:"Android 手机",App:true},{...device,Name:"手机浏览器",ID:"2a472345",App:false}]};
  if (path==="startupToggle") return enabled=true;
  if (path==="startup") return enabled;
  if (path==="state") return {online:true,shutdown:{phase:""},features,self:device,tabs:[tab]};
  if (path==="cmd") {
    if(JSON.parse(body).Action==="space")throw Error("Unexpected removed action")
    const a = JSON.parse(body).Action;
    calls.push(a);
    if(a==="updates"){
      const page=JSON.parse(body).Value;
      const rows=items.map((v,i)=>({...v,rank:0,published:1798088400-3600*i,views:0}));
      return {rows,more:page<2,next:"a".repeat(32)};
    }
    const bodyObj=JSON.parse(body);
    if(["playWatch","playQueued"].includes(a)){tab.QueueMode=a==="playWatch"?"account":"temp";tab.Media=bodyObj.Item;return {opened:bodyObj.Item};}
    if(a==="watchQueue" || a==="watchView"){
      tab.WatchKnown=true;
      tab.WatchCount=25;tab.QueueRevision=12;
      return {rows:[...items,...items.slice(0,5).map((x,i)=>({...x,key:"BV00000000"+(24+i)+":1"}))].map(x=>({...x,rank:0})),revision:12,auto:true};
    }
    if(a==="addLater")return {verified:true};
    if(a==="enqueue")return {count:4};
    if(a==="useTemp"){tab.QueueMode="temp";tab.Count=3;tab.QueueRevision=7;}
    if(a==="queue"||a==="useTemp")return {rows:items.slice(0,3),previous:1,active:true,revision:tab.QueueRevision,auto:true};
    if(a==="playlist"||a==="findSeries")return {parts:[],season:[{...items[1],title:tab.Title,key:tab.Media},...items],source:tab.Media,name:"山野漫游 · 旅行影像集"};
    if(a==="seriesStart"){tab.Count=20;tab.QueueMode="temp";tab.Media=bodyObj.Start;return {opened:bodyObj.Item};}

    if(["prev","next"].includes(a))return {opened:"BV0000000002:1"};
    if(failing)throw Error("模拟网络中断");
    return {rows:items,more:true};
  }
  return [];
}
window.fetch=async(path,opts)=>{
  if (path==="/startupToggle") await new Promise(resolve => window.release=resolve);
  try {return new Response(JSON.stringify(respond(path.slice(1),opts.body)))}
  catch(e){return new Response(e.message,{status:409})}
};
"""
native = """
window.YaoNative={host:()=>"192.168.50.10",discover:()=>{},send:(id,path,h,body)=>{
  setTimeout(()=>{try{nativeReply(id,200,JSON.stringify(respond(path,body)))}
  catch(e){nativeReply(id,409,e.message)}},20);
}};
"""

def page_for(app=False, desktop=False):
    def serve(route):
        name = route.request.url.split("/")[-1].split("?")[0]
        if route.request.url.startswith("https://i0.hdslb.com/bfs/demo/"):
            i = int(name[0])
            sky, hill, sun = [("#cab99a","#617976","#f4e6b9"),("#f6a581","#414d6e","#fff5dc"),
                ("#547799","#1a303e","#c8ffef"),("#adc6c7","#676a4c","#fffcce"),
                ("#dbb999","#9a6354","#fff3d3"),("#83958e","#194d4a","#c9f2b1")][i]
            # Local image fixtures, no user assets or external requests.
            thumb = f"""<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 180">
              <rect width="320" height="180" fill="{sky}"/>
              <circle cx="{205-i*21}" cy="{61+(i%3)*9}" r="{26+i}" fill="{sun}"/>
              <path fill="{hill}" opacity=".55" d="M0 116 L{72+i*13} 48 L230 107 L320 55 V180 H0Z"/>
              <path fill="{hill}" d="M0 98 L{148-i*12} 137 L{253-i*13} 81 L320 119 V180 H0Z"/>
              <path fill="#102b36" opacity=".5" d="M0 161 Q180 124 320 154 V180 H0Z"/>
              </svg>"""
            return route.fulfill(body=thumb, content_type="image/svg+xml")
        if name not in ("phone.html","admin.html","admin.js","icons.js","link.js",
                        "phone.js","native.js","ui.css","logo.svg"):
            return route.abort()
        data = apk.read("assets/" + name) if app else (web / name).read_bytes()
        route.fulfill(body=data, content_type=mimetypes.guess_type(name)[0])
    page = browser.new_page(viewport={"width":1350,"height":820} if desktop else {"width":390,"height":804},
                            device_scale_factor=1.5, is_mobile=not desktop, has_touch=not desktop)
    page.set_default_timeout(3500)
    page.route("**/*", serve)
    page.on('pageerror', lambda e: errors.append(str(e)))
    page.add_init_script(stub + (native if app else "localStorage.yao='test';"))
    page.goto(url + ("admin.html#app" if desktop else "phone.html"))
    if app:
        page.evaluate("startApp()")
    return page

def capture(page, name):
    if output:
        page.screenshot(path=Path(output) / (name+".png"))

def drag(page, dy, snap=False):
    client = page.context.new_cdp_session(page)
    def touch(kind, y):
        client.send("Input.dispatchTouchEvent", {"type":kind,
                    "touchPoints":[] if y is None else [{"x":221,"y":y}]})
    touch("touchStart", 350)
    for step in range(1, 9):
        touch("touchMove", 350+dy*step/8)
    if snap:
        assert page.is_visible("#pullHint") and "松开" in page.inner_text("#pullHint")
        capture(page, "pull")
    touch("touchEnd", None)
    client.detach()
    page.wait_for_timeout(180)

def test_phone(app):
    p = page_for(app)
    p.click("#biliCard")
    p.wait_for_selector("#queueStatus")
    assert p.get_attribute("[data-act=prev]","aria-label")=="队列上一条"
    if app:
        capture(p,"controller")
    for act in ("next","prev"):
        p.click("[data-act="+act+"]")
        p.wait_for_timeout(120)
    assert p.evaluate("calls.slice(-2)")==["next","prev"]
    p.click("#queueStatus")
    assert p.locator("#rows .episode").nth(2).is_visible() or p.wait_for_selector("#rows .episode")
    p.click("#homeBtn")
    p.click("#now")
    p.wait_for_selector("#refreshList:enabled")
    p.click("#refreshList")
    p.wait_for_timeout(120)
    assert p.evaluate("calls.slice(-2)")==["playlist","playlist"]
    p.wait_for_selector("#seriesButton")
    assert p.inner_text("#seriesButton")=="从本集连播"
    p.wait_for_timeout(240)
    if app:capture(p,"series")
    p.click("#seriesButton")
    p.wait_for_selector("#queueStatus:has-text('待播 20')")
    assert p.evaluate("calls.at(-1)==='seriesStart' && tab.QueueMode==='temp'")
    p.click("#queueStatus")
    p.wait_for_selector("#playAll:enabled")
    assert p.get_attribute('#useLocal','aria-pressed')=='true'
    p.click("#discoverBtn")
    p.click("#rankBtn")
    p.wait_for_selector("#rows .episode")
    assert p.locator("#rows .episode").count()==20
    for w in (320,360,390,430,490,800,390):
        p.set_viewport_size({"width":w, "height":804})
        for fraction in (0,.5,1):
            p.evaluate("f=>scrollTo(0,(document.documentElement.scrollHeight-innerHeight)*f)",fraction)
            p.wait_for_timeout(40)
            assert p.evaluate("""()=>{
                const b = document.getElementById('reloadLib'), d=b.getBoundingClientRect();
                return document.body.scrollWidth<=innerWidth && d.top>=0 && d.bottom<=70 &&
                  b.contains(document.elementFromPoint(d.x+d.width/2,d.y+d.height/2));
            }"""), (app,w,fraction)
    assert p.evaluate("scrollY")>1000
    if not app:
        capture(p,"web")
        assert not p.locator("#pullHint").count()
    count = lambda: p.evaluate("calls.filter(x=>x==='ranking').length")
    drag(p,125)
    assert count()==1
    p.click("#reloadLib")
    p.wait_for_timeout(150)
    assert count()==2 and p.evaluate("scrollY")==0
    if app:
        drag(p,28)
        assert count()==2
        drag(p,134,True)
        assert count()==3 and not p.is_visible("#pullHint")
    p.evaluate("window.failing=true")
    p.click("#reloadLib")
    p.wait_for_selector("#listStatus:has-text('保留上次列表')")
    assert p.locator("#rows .episode").count()==20
    p.evaluate("window.failing=false")
    p.click("#reloadLib")
    p.wait_for_selector("#listStatus",state="hidden")
    assert p.is_enabled("#reloadLib")
    p.click("#mineBtn")
    p.click("#updatesBtn")
    p.wait_for_selector(".dateMeta")
    p.wait_for_timeout(200)
    assert p.evaluate("document.querySelector('#rows img').naturalWidth>0")
    if app: capture(p,"updates")
    assert p.locator("#spaceBtn,#creatorUID,#spaceForm,#creatorBack,.openAuthor,[data-feed=space]").count()==0
    assert p.locator("#dock button").all_inner_texts()[0:3]==["遥控","发现","我的"]
    assert "山野笔记" in p.locator("#rows .epinfo small").first.inner_text()
    p.wait_for_selector("#nextPage")
    p.click("#nextPage")
    p.wait_for_selector("#pageNo:has-text('第 2 页')")
    p.click("#prevPage")
    p.wait_for_selector("#pageNo:has-text('第 1 页')")
    for width in (320, 365, 390, 395, 432):
        p.set_viewport_size({"width":width,"height":804})
        assert p.evaluate("document.documentElement.scrollWidth<=innerWidth")
    p.locator(".options").first.click()
    assert p.get_by_text("加入临时队列",exact=True).is_visible()
    assert p.get_by_text("查看 UP 主空间",exact=True).count()==0
    assert p.evaluate("!calls.includes('space')")
    p.get_by_text("加入临时队列",exact=True).click()
    p.wait_for_selector("#listStatus:has-text('已加入临时队列')")
    assert p.evaluate("calls.filter(x=>x==='enqueue').length===1")
    p.set_viewport_size({"width":390,"height":804})
    p.click("#queueBtn")
    p.wait_for_selector("#playAll:enabled")
    p.click("#useAccount")
    p.wait_for_selector("#nextPage")
    assert p.is_hidden("#clearQ") and p.locator(".episode").count()==20
    p.wait_for_timeout(240)
    if app:capture(p,"watch")
    p.click("#nextPage")
    assert p.locator(".episode").count()==5
    p.click("#playAll")
    p.wait_for_selector("#seek")
    assert p.evaluate("calls.at(-1)==='playWatch' && tab.Media==='BV0000000002:1'")
    p.wait_for_timeout(200)
    p.click("#mineBtn")
    p.click("#updatesBtn")
    p.wait_for_selector(".quickAdd")
    assert "稍后再看" in p.locator(".quickAdd").first.get_attribute("aria-label")
    p.locator(".quickAdd").first.click()
    p.wait_for_selector("#listStatus:has-text('已同步')")
    assert p.evaluate("calls.filter(x=>x==='addLater').length===1")
    p.click("#queueBtn")
    p.wait_for_selector("#nextPage")
    p.locator(".episode").nth(2).click()
    p.wait_for_selector("#seek")
    assert p.evaluate("calls.at(-1)==='playWatch' && tab.Media==='BV0000000004:1'")
    p.wait_for_timeout(180)
    p.click("#queueBtn")
    p.wait_for_selector("#useLocal:enabled")
    p.click("#useLocal")
    p.wait_for_selector("#clearQ")
    p.click("#playAll")
    p.wait_for_selector("#seek")
    assert p.evaluate("calls.at(-1)==='playQueued'&&localStorage.yaoAddTo==='temp'")
    print("Play all, play from selected row, account add, paging and switching back OK")
    print("Updates, author labels, queue actions, original navigation, paging and removed controls OK")
    print(("APK" if app else "Web"),"refresh positions, navigation, playlist, queue buttons and retry OK")
    p.close()

with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM"))
    errors = []
    try:
        test_phone(True)
        test_phone(False)
        pc = page_for(desktop=True)
        assert pc.locator("#allowSpace").count()==0 and pc.locator("#allowUpdates").count()==1
        pc.click("#toggleStart")
        pc.wait_for_selector("#startupPending")
        assert pc.is_disabled("#toggleStart")
        assert pc.inner_text("#toggleStart") == "等待确认"
        capture(pc,"pc")
        pc.evaluate("release()")
        pc.wait_for_selector("#toggleStart:enabled:has-text('已开启')")
        assert not pc.is_visible("#startupPending")
        print("PC pending, duplicate prevention, confirmation result OK (mock)")
    finally:
        browser.close()
        assert not errors, errors
