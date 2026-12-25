"""Offline Chromium integration for YaoLink 3.1.0; uses loopback and an empty temporary profile only."""
import os,sys,subprocess,tempfile,shutil,json,urllib.request,time,socket
from pathlib import Path
from playwright.sync_api import sync_playwright
source=Path(__file__).resolve().parents[1]
film=Path(sys.argv[1]).resolve()
if sys.platform!="linux":raise SystemExit("Use Linux for this test")
def write_test_copy(tmp):
    copy=tmp/"source"
    shutil.copytree(source,copy,ignore=shutil.ignore_patterns(".git","dist","*.exe","*.apk"))
    main=copy/"main.go"
    code=main.read_text()
    start=code.index("func networks()")
    end=code.index("func (h *hub) rotate()",start)
    code=code[:start]+'''func networks() []network {
        _, sn, _ := net.ParseCIDR("127.0.0.0/8")
        return []network{{"127.0.0.2","Loopback",sn}}
    }
''' +code[end:]
    code=code.replace('|| !ip.IsPrivate()', '|| !ip.IsLoopback()').replace('h.announce(n)','').replace('39821','39825')
    main.write_text(code)
    secure=copy/"secure.go"
    secure.write_text(secure.read_text().replace('39822','39826'))
    subprocess.run(['go','build','-buildvcs=false','-mod=vendor','-o',str(tmp/'probe'),'.'],cwd=copy,check=True)
def local_only(r):
    if r.request.url.startswith(("http://127.0.0.1:39825/","http://127.0.0.2:39825/")):
        return r.continue_()
    if r.request.url.endswith('/test.webm'):
        n=film.stat().st_size
        return r.fulfill(path=film,content_type='video/webm',status=206,headers={'Accept-Ranges':'bytes','Content-Range':f'bytes 0-{n-1}/{n}'})
    if r.request.url=="https://www.bilibili.com/video/BV0000099901/":
        return r.fulfill(content_type="text/html",body='<h1 class="video-title">Test</h1><div class="bpx-player-container"><video muted src="/test.webm" preload="auto"></video></div>')
    if r.request.resource_type=="image":
        return r.fulfill(content_type="image/svg+xml",body='<svg xmlns="http://www.w3.org/2000/svg" width="80" height="45"><rect width="80" height="45" fill="green"/></svg>')
    r.abort()
def relay(body):
    req=urllib.request.Request('http://127.0.0.1:39825/bridge',data=body.encode(),headers={'Origin':'chrome-extension://test','X-Yao':'1','Content-Type':'application/json'})
    with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(req,timeout=4) as r:
        return r.read().decode()
transport="""async()=>{
    let w,p;
    window.chrome={runtime:{onMessage:{addListener:f=>{if(!w)w=f;else p=f}},sendMessage:async m=>w(m,{tab:{id:7},frameId:0})},
    tabs:{onRemoved:{addListener:()=>{}},sendMessage:(id,msg)=>new Promise(resolve=>p(msg,{},resolve))},action:{onClicked:{addListener:()=>{}}}};
    window.posts=0;window.fail=false;window.pages=0;
    const bv=i=>"BV"+String(i).padStart(10,"0");
    const card=i=>({aid:i,bvid:bv(i),title:"Video "+i,cover:"https://i0.hdslb.com/bfs/demo/1.jpg",duration:70,owner:{name:"demo"}})
    const post=i=>({type:"DYNAMIC_TYPE_AV",modules:{module_author:{name:"demo",mid:1,pub_ts:1700000000-i},module_dynamic:{major:{archive:{...card(i),duration_text:"01:10"}}}}})
    const rows=window.rows=Array.from({length:593},(_,i)=>card(1001+i));
    const reply=data=>({ok:true,json:async()=>({code:0,data})})
    await cookieStore.set("bili_jct","test-only")
    window.fetch=async(url,opts)=>{
        const u=new URL(url)
        if(u.hostname==="127.0.0.1"){
            if (window.stopping) throw Error("fixture closing")
            window.pendingReply=relay(opts.body)
            const r=await window.pendingReply
            return {ok:true,json:async()=>JSON.parse(r)}
        }
        if(u.pathname.endsWith("/feed/all")){
            window.pages++
            if(window.fail) throw Error("fixture offline")
            let second=u.searchParams.has("offset")
            return reply({items:Array.from({length:second?20:15},(_,i)=>post(i+(second?16:1))),has_more:!second,offset:second?"":"opaque-2"})
        }
        if(u.pathname.endsWith("/nav"))return reply({mid:window.viewer||99,isLogin:true})
        if(u.pathname.endsWith("/x/web-interface/view")){
            const bvid=u.searchParams.get("bvid");
            const episodes=[1,2,3,4].map(i=>({...card(i),page:{page:1}}));
            return reply({bvid,ugc_season:{title:"Synthetic course",sections:[{title:"Test",episodes}]}})
        }
        if(u.pathname.endsWith("/toview/del")){
            if(opts.method!=="POST"||opts.body.get("csrf")!=="test-only"||[...opts.body.keys()].join()!=="aid,csrf")throw Error("bad delete request");
            const i=rows.findIndex(x=>x.aid===Number(opts.body.get('aid')));
            if(i<0)throw Error("unlisted item");
            window.posts++;rows.splice(i,1);return reply({})
        }
        if(u.pathname.endsWith("/toview/add")){
            if(opts.method!=="POST"||opts.body.get("csrf")!=="test-only")throw Error("bad request")
            window.posts++;rows.unshift(card(Number(opts.body.get('bvid').slice(2))));return reply({})
        }
        if(u.pathname.endsWith("/toview"))return reply({count:rows.length,list:rows})
        if(u.pathname.endsWith("/history/cursor"))return reply({list:[],cursor:{}})
        throw Error("unmapped fixture")
    }
}"""
def test(b):
    a=b.new_page(viewport={"width":1150,"height":880})
    m=b.new_page(viewport={"width":390,"height":810},has_touch=True,is_mobile=True)
    v=b.new_page()
    errors=[]
    for page in (a,m,v):
        page.route("**/*",local_only)
        page.on("pageerror",lambda e:errors.append(str(e)))
        page.set_default_timeout(18000)
    a.goto("http://127.0.0.1:39825/")
    a.on("dialog",lambda d:d.accept())
    a.click('#start')
    a.wait_for_selector('#invite:enabled')
    a.check('#compat')
    a.click('#webMode')
    a.wait_for_selector('#qr')
    code=a.inner_text('#code').replace(' ','')
    a.click('[data-panel=media]')
    a.click("#proSet")
    a.wait_for_selector("#allowFavorites:checked:enabled")
    a.get_by_role("button",name="队列与播放器").click()
    a.check("#allowLaterWrite");a.wait_for_selector("#allowLaterWrite:checked:enabled")
    assert not a.is_checked("#allowLaterDelete")
    a.check("#allowLaterDelete");a.wait_for_selector("#allowLaterDelete:checked:enabled")
    m.goto("http://127.0.0.2:39825/#"+code)
    m.wait_for_selector("#remote")
    v.goto("https://www.bilibili.com/video/BV0000099901/")
    v.wait_for_function('document.querySelector("video").duration>0')
    v.expose_function('relay',relay)
    v.evaluate(transport)
    for name in ['metadata','playlist','account','worker','player']:
        v.add_script_tag(path=source/'extension'/(name+'.js'))
    m.click('#biliCard');m.wait_for_selector('#seek')
    m.click("#queueBtn");m.click("#useAccount")
    def rows(n,label):
        m.wait_for_function("a=>document.querySelectorAll('#rows .episode').length===a[0]&&document.querySelector('#rows .episode').innerText.includes(a[1])",arg=[n,label])
    rows(20,"Video 1001")
    assert "593" in m.inner_text("#libInfo")
    print("Initial 593 account records, correct first page")
    m.click('#mineBtn');m.click('#updatesBtn')
    rows(15,"Video 1")
    m.click("#nextPage");rows(20,"Video 16")
    assert m.is_disabled("#nextPage")
    m.click("#prevPage");rows(15,"Video 1")
    print("Feed 15 + 20, previous, next and last page via browser + Go")
    v.evaluate("window.fail=true")
    m.click("#reloadLib");m.wait_for_selector("#listStatus:has-text('已保留')")
    assert m.locator('#rows .episode').count()==15
    v.evaluate("window.fail=false")
    m.click("#reloadLib");m.wait_for_selector(".quickAdd")
    m.wait_for_selector('#reloadLib:enabled')
    print("Transient feed error retained same-page cache and retry succeeded")
    assert m.get_attribute("#toTemp","aria-pressed")=="true"
    m.click("#toWatch")
    m.locator(".quickAdd").first.click()
    m.wait_for_selector("#listStatus:has-text('已同步')")
    m.locator(".quickAdd").first.click()
    m.wait_for_timeout(1300)
    assert v.evaluate("[posts, rows.length]")==[1,594]
    m.click("#queueBtn");rows(20,"Video 1")
    assert "594" in m.inner_text("#libInfo")
    assert m.locator('#rows .epname').first.inner_text()=='Video 1'
    print("Two attempts to add the same feed item, one mock write, 593 -> 594")
    v.evaluate("rows.shift()")
    m.click("#reloadLib");rows(20,"Video 1001")
    assert "593" in m.inner_text("#libInfo")
    print("External removal + phone refresh -> 593, original head restored")
    m.click("#useLocal");m.wait_for_selector('#useAccount:enabled')
    m.click("#mineBtn");m.click("#updatesBtn");rows(15,"Video 1")
    m.click("#toTemp")
    m.locator(".quickAdd").first.click();m.wait_for_selector("#listStatus:has-text('已加入')")
    m.click("#queueBtn");rows(1,"Video 1")
    assert v.evaluate("posts")==1
    print("Switched to temporary queue and added one item without account write")
    def collection():
        m.locator(".options").first.click()
        m.get_by_text("查看合集 / 分 P",exact=True).click()
        m.wait_for_selector("#groupPlus")
    collection()
    m.click("#groupPlus");m.wait_for_selector("#listStatus:has-text('新增 3 条')")
    m.click("#groupPlus");m.wait_for_selector("#listStatus:has-text('新增 0 条')")
    m.click("#dismiss");m.wait_for_selector(".queueGroup")
    assert m.locator("#rows .episode").count()==4
    m.locator(".queueGroup button").first.click()
    assert m.locator("#rows .episode").count()==1
    m.locator(".queueGroup button").last.click()
    assert m.locator("#checkNames li").count()==3
    m.click("#abortBatch");m.wait_for_selector(".queueGroup button[aria-expanded=false]")
    m.locator(".queueGroup button").first.click();rows(4,"Video 1")
    m.locator(".queueGroup button").last.click()
    m.click("#okBatch");rows(1,"Video 1")
    print("Group duplicates, collapse, cancel, batch remove and preserve prior item passed")
    collection()
    m.click("#pickRows");m.click("#selectGroup")
    m.click("#minusSel");m.wait_for_selector("#okBatch")
    assert m.locator("#checkNames li").count()==1
    m.click("#abortBatch");m.click("#swapDest")
    m.click("#plusSel");m.wait_for_selector("#okBatch")
    assert m.locator("#checkNames li").count()==4 and v.evaluate("posts")==1
    m.click("#abortBatch")
    assert v.evaluate("posts")==1
    m.click("#plusSel");m.wait_for_selector("#okBatch")
    v.evaluate("viewer=101")
    m.click("#okBatch")
    m.wait_for_selector("#batchStatus:has-text('账号已变更')")
    assert v.evaluate("posts")==1
    v.evaluate("viewer=99");m.click("#abortBatch")
    m.click("#plusSel");m.click("#okBatch")
    m.wait_for_selector("#checkTitle:has-text('已同步 4')")
    assert v.evaluate("rows.slice(0,4).map(x=>x.aid)")==[1,2,3,4]
    m.click("#abortBatch")
    print("Canceled account preview, blocked account change, confirmed add in original order")
    m.click("#minusSel");m.wait_for_selector("#okBatch")
    # Stop strictly after readback 1. Awaiting the Python relay can cost an
    # entire bridge polling period, so observe the real progress element here.
    m.evaluate("""()=>{ const progress=document.querySelector("#batchProgress");
       const obs=new MutationObserver(()=>{if(progress.value===1){
          obs.disconnect();document.querySelector("#abortBatch").click()
       }});obs.observe(progress,{attributes:true,attributeFilter:["value"]}); }""")
    m.click("#okBatch")
    m.wait_for_selector("#checkTitle:has-text('已停止')")
    assert v.evaluate("rows.length")==596
    m.click("#abortBatch")
    m.click("#minusSel");m.wait_for_selector("#okBatch")
    assert m.locator("#checkNames li").count()==3
    m.click("#okBatch")
    m.wait_for_selector("#checkTitle:has-text('已同步 3')")
    assert v.evaluate("[posts,rows.length,rows[0].aid]")==[9,593,1001]
    print("Stop after 1 of 4, re-preview exactly 3, verified removal, original 593 restored")
    m.click("#abortBatch");m.click("#dismiss")
    m.wait_for_selector("#manageQ")
    m.click("#manageQ");m.click("#selectPage");m.click("#removeSel")
    m.click("#okBatch")
    m.wait_for_selector("#listStatus:has-text('队列为空')")
    print("Temporary selection removed final item without changing mock account")
    assert not errors,errors
    print("No page exceptions")
    v.evaluate("async()=>{window.stopping=true; await window.pendingReply}")
    for page in (m,a,v):
        page.goto("about:blank")
        page.unroute_all(behavior="wait")
        page.close()
with tempfile.TemporaryDirectory() as folder:
    tmp=Path(folder)
    write_test_copy(tmp)
    for ip,port in [('127.0.0.1',39825),('127.0.0.2',39825),('127.0.0.2',39826)]:
        with socket.socket() as s:
            if not s.connect_ex((ip,port)): raise RuntimeError('Loopback port in use')
    server=subprocess.Popen([str(tmp/'probe')],cwd=tmp,env={**os.environ,'XDG_CONFIG_HOME':str(tmp/'config'),'HOME':str(tmp)})
    try:
        with sync_playwright() as pw:
            b=pw.chromium.launch(executable_path=os.getenv("CHROMIUM"))
            try:
                assert server.poll() is None
                try:test(b)
                except Exception:
                    for ctx in b.contexts:
                        for p in ctx.pages:
                            if p.url.startswith("http://127.0.0.2"):print(p.locator('body').inner_text()[-480:])
                    raise
            finally:b.close()
    finally:
        if server.poll() is None:server.terminate()
        server.wait(timeout=5)
