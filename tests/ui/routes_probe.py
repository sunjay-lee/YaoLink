"""Local-only tests for release content scripts. All URL requests are intercepted."""
import fnmatch, os, json, sys
from pathlib import Path
from playwright.sync_api import sync_playwright

ext=Path(__file__).resolve().parents[2]/"ui/extension"
manifest=json.loads((ext/"manifest.json").read_text(encoding="utf-8"))
fixture=Path(sys.argv[1]).resolve()
body="""<html><meta charset="utf-8"><h1 class="video-title">synthetic</h1>
<div class="bpx-player-container"><video muted preload="auto" src="/test.webm"></video></div></html>"""
def route(r):
    if r.request.resource_type=="document":
        return r.fulfill(body=body,content_type="text/html")
    if r.request.url.endswith("test.webm"):
        return r.fulfill(path=fixture,content_type="video/webm",status=206,headers={'Accept-Ranges':'bytes','Content-Range':'bytes 0-%d/%d'%(fixture.stat().st_size-1,fixture.stat().st_size)})
    r.abort()

with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path=os.getenv("CHROMIUM"))
    errors=[]
    for path in ["/video/BV0000099901/","/video/BV0000099901/?p=2","/en/video/BV0000099901/","/list/watchlater/?bvid=BV0000099901&oid=1"]:
        page=browser.new_page()
        page.on("pageerror",lambda e:errors.append(str(e)))
        page.route("**/*",route)
        page.set_default_timeout(5000)
        page.goto("https://www.bilibili.com"+path)
        page.wait_for_function('document.querySelector("video").duration>0')
        page.evaluate("""()=>{window.chrome={runtime:{onMessage:{addListener:f=>window.bridge=f},sendMessage:async m=>{}}};
         window.read=()=>new Promise(resolve=>window.bridge({Action:"read"},{},resolve));}""")
        matched=[f for group in manifest["content_scripts"] if any(fnmatch.fnmatchcase(page.url,m) for m in group['matches']) for f in group['js']]
        for name in matched:
            page.add_script_tag(path=ext/name)
        if "player.js" not in matched:
            page.add_script_tag(path=ext/'playlist.js')
            print(path,"no automatic injection; isolated parser",repr(page.evaluate("yaoPlaylist.media()")))
        else:
            before=page.evaluate('read()')
            page.evaluate("""()=>{const v=document.querySelector('video');v.currentTime=v.duration-.45;return v.play()}""")
            page.wait_for_function('document.querySelector("video").ended')
            after=page.evaluate('read()')
            print(path,"actual video ended",page.evaluate("document.querySelector('video').ended"), "Media",repr(before.get("Media")), "LibraryCap",before.get("LibraryCap"),"EndID",bool(after.get('EndID')),"EndMedia",repr(after.get("EndMedia")))
            if path.startswith('/video/'):
                assert after.get('EndID') and after['EndMedia']==before['Media']
        page.close()
    assert not errors,errors
    browser.close()
