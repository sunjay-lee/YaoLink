"""Exercise the real Chromium fullscreen element with an offline Bilibili fixture."""
import os
from pathlib import Path
from playwright.sync_api import sync_playwright

ext = Path(__file__).resolve().parents[2]/"ui/extension"
A, B, C = ("BV%010d" % n for n in range(1, 4))
root = "https://www.bilibili.com/video/"
html = f"""
<div class="bpx-player-container"><video muted></video></div>
<div class="video-pod__list section">
  <div class="video-pod__item" data-key="{B}"><span class="clickitem">B</span></div>
</div>
<script>
const box = document.querySelector('.bpx-player-container');
const v = document.querySelector('video');
const canvas = document.createElement('canvas');
function load() {{
  canvas.getContext('2d').fillRect(0,0,10,10);
  v.srcObject=canvas.captureStream(5); v.play();
}}
load();
window.events=[];
document.addEventListener('fullscreenchange',()=>events.push(!!document.fullscreenElement));
window.clicks=0;
document.querySelector('.clickitem').onclick=()=>{{
  clicks++; history.pushState(null, '', '/video/{B}/'); load();
}};
</script>
"""

with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM"))
    page = browser.new_page()
    requests = []
    def serve(route):
        if route.request.resource_type == 'document':
            requests.append(route.request.url)
            return route.fulfill(content_type="text/html",body=html)
        route.abort()
    page.route("**/*", serve)
    def start():
        page.goto(root+A+"/")
        page.evaluate("""()=>{window.chrome={runtime:{sendMessage:async()=>{},
          onMessage:{addListener:f=>window.cmd=m=>new Promise(resolve=>f(m,{},resolve))}}}}""")
        for name in ("metadata","playlist","player"):
            page.add_script_tag(path=ext/(name+".js"))
        page.evaluate("box.requestFullscreen()")
        page.wait_for_function("events.length===1 && v.readyState>0")
        requests.clear()
    def jump(src,dest):
        result=page.evaluate("([Source,Item])=>cmd({Action:'jump',Item,Source,Value:1})",[src,dest])
        assert result["data"]==dict(full=True,opened=dest),result
    start()
    jump(A+":1",B+":1")
    page.wait_for_timeout(1100)
    assert not requests, ("regular queue reloaded the document",requests)
    assert page.evaluate("clicks===1 && document.fullscreenElement===box && events.join()==='true'")
    print("Temporary queue used the season control, one fullscreen entry and no exits")
    # The target is not in the page's catalog. A registered video route
    # should be used without ever navigating the top-level document.
    page.evaluate("""()=>{
      const app=document.createElement("div");
      app.id="app";document.body.append(app);
      const matched=[{}];
      app.__vue__={$router:{
        currentRoute:{matched},
        resolve(path){return {matched,path:path.split('?')[0],query:{p:path.split('=')[1]}}},
        push(path){history.pushState(null,'',path);setTimeout(load,1600)}
      }};
    }""")
    jump(B+":1",C+":1")
    page.wait_for_function("yaoPlaylist.media().startsWith('BV0000000003')")
    page.wait_for_timeout(850)
    assert not page.evaluate("yaoPlaylist.state(v).Ready"), "URL alone must not confirm playback"
    page.wait_for_function("yaoPlaylist.state(v).Ready")
    assert not requests and page.evaluate("document.fullscreenElement===box && events.join()==='true'")
    print("Different BV through site router, URL before source did not commit the move")
    page.evaluate("""()=>{document.getElementById('app').remove();
      window.__INITIAL_STATE__={videoData:{bvid:"BV0000000003",
        pages:[{page:1, cid:31},{page:2,cid:32}]}};
      const div=document.createElement("div");div.className="video-pod__list multip";
      div.innerHTML='<div class="video-pod__item" data-key="32"></div>';
      document.body.append(div);
      div.firstChild.onclick=()=>{history.pushState(null,'','?p=2');load()};
    }""")
    jump(C+":1",C+":2")
    page.wait_for_function("yaoPlaylist.media().endsWith(':2') && yaoPlaylist.state(v).Ready")
    assert not requests and page.evaluate("document.fullscreenElement===box && events.join()==='true'")
    print("Part lookup by cid without opening the playlist preserved the same fullscreen element")
    # No-op site handler. A later user navigation must win over any fallback.
    page.evaluate("""()=>document.querySelector('.clickitem').onclick=()=>clicks++""")
    jump(C+":2",B+":1")
    page.wait_for_function("clicks===2")
    page.evaluate("history.pushState(null,'','/video/BV0000000001/')")
    page.wait_for_timeout(5000)
    assert not requests and page.evaluate("yaoPlaylist.media()")==A+":1"
    print("Stale timeout left a different selection alone")
    page.evaluate("""()=>{document.querySelector('.clickitem').onclick=()=>{
        history.pushState(null,"","/video/BV0000000002/")}}""")
    jump(A+":1",B+":1")
    page.wait_for_timeout(5300)
    assert requests==[root+B+"/?p=1"],requests
    print("An address-only fake switch triggered one fallback")
    start()
    page.evaluate("""()=>{document.querySelector('.clickitem').outerHTML=
       '<a href="/video/BV0000000002/" target="_blank">B</a>'}""")
    jump(A+":1",B+":1")
    page.wait_for_timeout(550)
    assert requests==[root+B+"/?p=1"] and len(page.context.pages)==1,requests
    print("No safe control or router: one same-tab fallback, no popup")
    browser.close()
