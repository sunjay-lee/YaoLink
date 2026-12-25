"""Play the native collection flow against a local synthetic five-episode fixture.
All Bilibili URLs are intercepted in a clean browser. Run on Linux with a silent test clip.
"""
from pathlib import Path
loader=Path(__file__).with_name("loopback_probe.py").read_text(encoding="utf-8")
exec(compile(loader.split("def test(b):")[0],"loopback_fixture","exec"))
def test(b):
    a=b.new_page(viewport={"width":1150,"height":880})
    m=b.new_page(viewport={"width":390,"height":810},has_touch=True,is_mobile=True)
    v=b.new_page()
    errors=[]
    for p in [a,m,v]:
        p.route("**/*",local_only)
        p.on("pageerror",lambda e:errors.append(str(e)))
        p.set_default_timeout(16000)
    a.goto("http://127.0.0.1:39825/")
    a.on("dialog",lambda d:d.accept())
    a.click('#start')
    a.wait_for_selector('#invite:enabled')
    a.check('#compat')
    a.click('#webMode')
    a.wait_for_selector('#qr')
    code=a.inner_text('#code').replace(' ','')
    m.goto("http://127.0.0.2:39825/#"+code)
    m.wait_for_selector("#remote")
    v.goto("https://www.bilibili.com/video/BV0000099901/")
    v.wait_for_function('document.querySelector("video").duration>0')
    v.expose_function('relay',relay)
    v.evaluate(transport)
    v.evaluate("""()=>{
      const bvid="BV0000099901", video=document.querySelector('video');
      const episodes=Array.from({length:5},(_,i)=>({
        bvid:i===2?bvid:"BV"+String(i+1).padStart(10,"0"),title:"第"+(i+1)+"集",page:{page:1}
      }));
      window.__INITIAL_STATE__={videoData:{bvid,ugc_season:{title:"合成合集",sections:[{episodes}]}}};
      window.changes=[];
      const group=document.createElement("div");
      group.className="video-pod__list section";
      episodes.forEach((ep,i)=>{
        const e=document.createElement("div");e.className="video-pod__item";e.dataset.key=ep.bvid;
        e.onclick=()=>{window.__INITIAL_STATE__.videoData.bvid=ep.bvid;history.pushState(null,"","/video/"+ep.bvid+"/");window.changes.push(i+1);
          video.load();video.play()};
        group.append(e);
      });
      document.body.append(group);video.currentTime=12;
      // The site alone owns autoplay. A second jump here would duplicate a change.
      video.onended=()=>{const at=episodes.findIndex(ep=>location.pathname.includes(ep.bvid));
        if(at>=0 && at<4)group.children[at+1].click()};
    }""")
    for name in ['metadata','playlist','account','worker','player']:
        v.add_script_tag(path=source/'ui/extension'/(name+'.js'))
    m.click('#biliCard');m.wait_for_selector('#seek')
    m.click("#now");m.wait_for_selector("#groupPlay")
    m.click("#groupPlay")
    m.wait_for_selector("#sheet",state="hidden")
    def verify(order):
        v.wait_for_function("n=>changes.length>=n",arg=len(order))
        v.wait_for_timeout(1900)
        assert v.evaluate("changes")==order
    verify([1])
    m.click("#now")
    m.locator("#rows .episode").nth(2).click()
    assert v.is_visible("video")
    verify([1,3])
    v.evaluate("changes.length=0")
    m.click("[data-act=next]");verify([4])
    m.click("[data-act=prev]");verify([4,3])
    print("Transport next + previous returned to 3")
    m.goto("about:blank")
    m.unroute_all(behavior="wait")
    m.close()
    for order in [[4,3,4],[4,3,4,5]]:
        v.evaluate("()=>{const v=document.querySelector('video');v.currentTime=v.duration-.25;return v.play()}")
        verify(order)
    v.evaluate("()=>{const v=document.querySelector('video');v.currentTime=v.duration-.25;return v.play()}")
    v.wait_for_timeout(2800)
    assert v.evaluate("changes")==[4,3,4,5]
    assert not errors,errors
    print("Controller closed, 3 -> 4 -> 5 from real video ended events. Stopped at end.")
    v.evaluate("async()=>{window.stopping=true; await window.pendingReply}")
    for page in (a,v):
        page.goto("about:blank")
        page.unroute_all(behavior="wait")
        page.close()
if __name__=="__main__":
    setup=loader[loader.index("with tempfile.TemporaryDirectory() as folder:"):]
    exec(compile(setup,"loopback_runner","exec"))
