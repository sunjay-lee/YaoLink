"""Real loopback server and player scripts. All site traffic stays in a local fixture."""
from pathlib import Path
loader = Path(__file__).with_name("loopback_probe.py").read_text(encoding="utf-8")
exec(compile(loader.split("def test(b):")[0],"loopback_fixture","exec"))

def test(b):
    a = b.new_page(viewport={"width":1200,"height":920})
    m = b.new_page(viewport={"width":390,"height":810},has_touch=True,is_mobile=True)
    v = b.new_page()
    errors=[]
    for page in (a,m,v):
        page.route("**/*",local_only)
        page.on("pageerror",lambda exc:errors.append(str(exc)))
        page.set_default_timeout(18000)
    try:
        a.goto("http://127.0.0.1:39825/")
        a.on("dialog",lambda d:d.accept())
        a.click("#start")
        a.wait_for_selector("#invite:enabled")
        a.check("#compat")
        a.click("#webMode")
        a.wait_for_selector("#qr")
        code=a.inner_text("#code").replace(" ","")
        a.click("[data-panel=media]")
        a.click("#proSet")
        a.wait_for_selector("#allowLater:checked:enabled")
        assert not a.is_checked("#allowLaterWrite")
        m.goto("http://127.0.0.2:39825/#"+code)
        m.wait_for_selector("#remote")
        v.goto("https://www.bilibili.com/video/BV0000099901/")
        v.wait_for_function('document.querySelector("video").duration>0')
        v.expose_function("relay",relay)
        v.evaluate(transport)
        v.evaluate("""()=>{
          const v=document.querySelector("video");
          window.events=[];document.addEventListener("fullscreenchange",()=>events.push(!!document.fullscreenElement));
          const list=document.createElement("div");list.className="video-pod__list";
          for(const row of rows.slice(0,43)){
            const card=document.createElement("div");card.className="video-pod__item";
            card.dataset.key=row.bvid;
            card.onclick=()=>{
              history.pushState(null,"","/video/"+row.bvid+"/");
              document.querySelector("h1").textContent=row.title;
              v.load();v.play();
            };
            list.appendChild(card);
          }
          document.body.append(list);
        }""")
        for name in ("metadata","playlist","account","worker","player"):
            v.add_script_tag(path=source/"ui/extension"/(name+".js"))
        v.evaluate("document.querySelector('.bpx-player-container').requestFullscreen()")
        v.wait_for_function("events.length===1")
        m.click("#biliCard")
        m.wait_for_selector("#seek")
        def ready(number,mode):
            m.wait_for_function("""([number,mode])=>{const tab=current();return tab?.Ready &&
              tab.Title==='Video '+number && tab.QueueMode===mode && tab.QueueActive &&
              tab.Full && !moving[tab.ID]}""",arg=[number,mode])
            assert v.evaluate("events")==[True]
        def library(n,first):
            m.wait_for_function("""([n,first])=>{const cards=document.querySelectorAll('#rows .epname');
              return cards.length===n && cards[0]?.textContent==='Video '+first && !lib.busy}""",arg=[n,first])
        def mine():
            m.click("#mineBtn")
            m.click("#laterBtn")
            library(20,1001)
            m.click("#nextPage")
            library(20,1021)
        def step(direction,number,mode):
            m.click(f"[data-act={direction}]")
            ready(number,mode)
        mine()
        # [1022, 1021, 1024] deliberately disagrees with the account order.
        for i,n in enumerate([1,0,3],1):
            m.locator(".quickAdd").nth(n).click()
            m.wait_for_function("n=>!selecting && document.getElementById('listStatus').innerText.includes('共 '+n+' 条')",arg=i)
        m.click("#queueBtn")
        library(3,1022)
        m.click("#playAll")
        ready(1022,"temp")
        step("next",1021,"temp")
        m.click("#queueBtn")
        library(3,1022)
        m.wait_for_selector("#playedTemp:has-text('本次已播 2')")
        assert m.locator("#rows .episode[aria-current=true]").inner_text().find("Video 1021")>=0
        m.click("#playedTemp")
        library(2,1021)
        m.click("#reloadLib")
        library(2,1021)
        assert m.is_hidden("#clearQ") and m.is_hidden("#playAll")
        m.locator("#rows .episode").nth(1).click()
        ready(1022,"temp")
        step("next",1021,"temp")
        print("Played history retained, refreshed, replayed and continued in original order")
        mine()
        assert m.evaluate("current().QueueMode")== "temp"
        m.locator("#rows .episode").first.click()
        ready(1021,"account")
        assert m.evaluate("localStorage.yaoAddTo")=="account"
        step("prev",1020,"account")
        step("next",1021,"account")
        step("next",1022,"account")
        print("Mine page 2, identical key in two queues, across-page previous/next OK")
        m.click("#queueBtn")
        m.wait_for_selector("#useAccount[aria-pressed=true]")
        library(20,1021)
        m.click("#useLocal")
        library(3,1022)
        assert m.evaluate("current().QueueMode")=="account"
        assert not m.locator("#rows .episode[aria-current=true]").count()
        m.click("#followSwitch")
        m.locator("#rows .episode").nth(1).click()
        ready(1021,"temp")
        assert m.evaluate("localStorage.yaoAddTo")=="account"
        step("next",1024,"temp")
        m.click("#queueBtn")
        library(3,1022)
        m.wait_for_selector("#playedTemp:has-text('本次已播 3')")
        m.click("#playAll")
        ready(1022,"temp")
        assert v.evaluate("posts")==0
        assert v.evaluate("events")==[True]
        assert not errors,errors
        print("Fixed add target independent of actual transport, end-of-list restart OK")
        print("Zero simulated account writes, one fullscreen entry, zero exits")
    finally:
        v.evaluate("async()=>{window.stopping=true; await window.pendingReply}")
        for page in (m,a,v):
            page.goto("about:blank")
            page.unroute_all(behavior="wait")
            page.close()

if __name__=="__main__":
    setup=loader[loader.index("with tempfile.TemporaryDirectory() as folder:"):]
    exec(compile(setup,"loopback_runner","exec"))
