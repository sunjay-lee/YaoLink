"""Real loopback server and player scripts. All site traffic stays in a local fixture."""
from pathlib import Path
loader = Path(__file__).with_name("loopback_probe.py").read_text(encoding="utf-8")
exec(compile(loader.split("def test(b):")[0],"loopback_fixture","exec"))

def test(b):
    a = b.new_page(viewport={"width":1200,"height":920})
    m = b.new_page(viewport={"width":390,"height":810},has_touch=True,is_mobile=True)
    v = b.new_page()
    errors=[]
    docs=[]
    # Each document loads the real content scripts. The fixture worker lives
    # in-page, so restore its browser-session identifier after a real reload.
    def video_route(r):
        if r.request.resource_type=="document" and r.request.url.startswith(
                ("https://www.bilibili.com/video/BV", "https://www.bilibili.com/list/watchlater?")):
            docs.append(r.request.url)
            return r.fulfill(content_type="text/html", body=
                '<h1 class="video-title">Test</h1><div class="bpx-player-container">'
                '<video muted src="/test.webm" preload="auto"></video></div>')
        return local_only(r)

    for page in (a,m,v):
        page.route("**/*", video_route if page==v else local_only)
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
        v.expose_function("relay",relay)
        def attach():
            v.wait_for_function('document.querySelector("video").duration>0')
            v.evaluate(transport)
            v.evaluate("""()=>{
              const v=document.querySelector("video");
              const box=v.parentElement;
              window.events=[];window.moves=[];
              document.addEventListener("fullscreenchange",()=>events.push(!!document.fullscreenElement));
              const title=i=>document.querySelector("h1").textContent="Video "+i;
              if (location.pathname==="/list/watchlater") {
                const url = new URL(location.href);
                let at=+url.searchParams.get("oid");
                const row=i=>rows.find(r=>r.aid===i);
                if (row(at)?.bvid!==url.searchParams.get("bvid"))throw Error("bad locator");
                title(at);
                box.insertAdjacentHTML("beforeend",'<button class="bpx-player-ctrl-prev">P</button><button class="bpx-player-ctrl-next">N</button>');
                document.body.insertAdjacentHTML("beforeend",'<div class="action-list-header"><span class="list-count"></span></div><div class="action-list-content"></div>');
                function highlight(){
                  document.querySelector(".list-count").textContent=(at-1000)+"/593";
                  document.querySelector(".action-list-content").innerHTML='<div class="action-list-item-wrap" data-key="'+row(at).bvid+'"><div class="siglep-active"></div></div>';
                }
                highlight();
                const go=(op,to)=>{
                  moves.push(op);
                  at=to;highlight();
                  setTimeout(()=>{
                    history.pushState(null,"","/list/watchlater?oid="+at+"&bvid="+row(at).bvid);
                    title(at);v.load();v.play()
                  },650);
                };
                box.querySelector(".bpx-player-ctrl-prev").onclick=()=>go("prev",at-1);
                // Deliberately skip a row to distinguish a real player step
                // from YaoLink emulating the account snapshot.
                box.querySelector(".bpx-player-ctrl-next").onclick=()=>go("next",at===1021?1023:at+1);
                v.onended=()=>go("site",at+1);
              } else {
                const list=document.createElement("div");list.className="video-pod__list";
                for(const row of rows.slice(0,43)){
                  const card=document.createElement("div");card.className="video-pod__item";
                  card.dataset.key=row.bvid;
                  if(location.pathname.includes(row.bvid)) title(row.aid);
                  card.onclick=()=>{
                    history.pushState(null,"","/video/"+row.bvid+"/");
                    title(row.aid);v.load();v.play();
                  };
                  list.appendChild(card);
                }
                document.body.append(list);
              }
            }""")
            for name in ("metadata","playlist","account","worker","player"):
                v.add_script_tag(path=source/"ui/extension"/(name+".js"))
                if name=="worker":
                    v.evaluate('client="mockprofile0000000000000"')
            v.evaluate("document.querySelector('.bpx-player-container').requestFullscreen()")
            v.wait_for_function("events.length===1")
        attach()
        m.click("#biliCard")
        m.wait_for_selector("#seek")
        def ready(number,mode):
            m.wait_for_function("""([number,mode])=>{const tab=current();return tab?.Ready &&
              tab.Title==='Video '+number && tab.NativeWatch===(mode==="account") &&
              tab.Full && !moving[tab.ID]}""",arg=[number,mode])
            assert v.evaluate("events")==[True]
        def library(n,first):
            m.wait_for_function("""([n,first])=>{const cards=document.querySelectorAll('#rows .epname');
              return cards.length===n && cards[0]?.textContent==='Video '+first && !lib.busy}""",arg=[n,first])
        def step(direction,number,mode):
            m.click(f"[data-act={direction}]")
            ready(number,mode)
        m.click("#queueBtn")
        library(20,1001)
        m.click("#nextPage")
        library(20,1021)
        assert not m.locator("#useLocal,#useAccount,#followSwitch,#addTarget,#laterBtn").count()
        m.locator("#rows .episode").first.click()
        v.wait_for_url("**/list/watchlater?oid=1021&bvid=BV0000001021")
        attach()
        ready(1021,"account")
        step("prev",1020,"account")
        step("next",1021,"account")
        step("next",1023,"account")
        assert v.evaluate("moves")==["prev","next","next"]
        assert "23/593" in m.inner_text("#site")
        v.evaluate("()=>{let v=document.querySelector('video');v.currentTime=v.duration-.2;v.play()}")
        ready(1024,"account")
        assert v.evaluate("moves")==["prev","next","next","site"]
        assert len(docs)==2 and v.evaluate("posts")==0
        print("Account page 2, selected BV re-entered via native URL. Player chose 1023; only site advanced to 1024. No exits inside list.")
        m.click("#queueBtn")
        library(20,1021)
        assert "Video 1024" in m.locator("#rows .episode[aria-current=true]").inner_text()
        m.click("#reloadLib")
        library(20,1021)
        assert m.evaluate("current().NativeWatch")
        assert v.evaluate("posts")==0 and v.evaluate("events")==[True]
        assert not errors,errors
        assert len(docs)==2,docs
        print("Native transport with no account writes. Only the initial transition opened a new document.")
    finally:
        v.evaluate("async()=>{window.stopping=true; await window.pendingReply}")
        for page in (m,a,v):
            page.goto("about:blank")
            page.unroute_all(behavior="wait")
            page.close()

if __name__=="__main__":
    setup=loader[loader.index("with tempfile.TemporaryDirectory() as folder:"):]
    exec(compile(setup,"loopback_runner","exec"))
