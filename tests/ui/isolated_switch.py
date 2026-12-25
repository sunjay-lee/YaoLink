"""Run the extension's DOM bridge in different Chromium worlds. No external I/O."""
import json
import os
from pathlib import Path
from playwright.sync_api import sync_playwright

EXT = Path(__file__).resolve().parents[2] / "ui/extension"
A, B, C = ("BV%010d" % n for n in range(1, 4))
HTML = """
<div class="bpx-player-container"><video muted></video>
  <button class="bpx-player-ctrl-prev">Previous</button>
  <button class="bpx-player-ctrl-next">Next</button>
</div>
<div class="recommend-list-v1"><div class="rec-list"></div></div>
<script>
const box = document.querySelector(".bpx-player-container");
const v = document.querySelector("video");
const canvas = document.createElement("canvas");
const events = [];
document.addEventListener("fullscreenchange", () => events.push(!!document.fullscreenElement));
const log = [];
function load() {
  canvas.getContext("2d").fillRect(0, 0, 80, 50);
  v.srcObject = canvas.captureStream(5);
  v.play();
}
load();
</script>
"""


def run(extension, message):
    return extension("sendFixture(" + json.dumps(message) + ")")


with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM") or None)
    page = browser.new_page()
    page.set_default_timeout(8500)
    docs = []

    def local(route):
        if route.request.resource_type == "document":
            docs.append(route.request.url)
            route.fulfill(content_type="text/html", body=HTML)
        else:
            route.abort()

    page.route("**/*", local)
    cdp = page.context.new_cdp_session(page)

    def start(url):
        page.goto("https://www.bilibili.com" + url)
        if url.startswith("/video/"):
            page.add_script_tag(path=EXT / "metadata.js")
        frame = cdp.send("Page.getFrameTree")["frameTree"]["frame"]["id"]
        world = cdp.send("Page.createIsolatedWorld", {
            "frameId": frame, "worldName": "isolated-player-test",
        })["executionContextId"]

        def isolated(expr):
            result = cdp.send("Runtime.evaluate", {
                "expression": expr, "contextId": world,
                "awaitPromise": True, "returnByValue": True,
            })
            assert not result.get("exceptionDetails"), result
            return result["result"].get("value")

        isolated("""window.chrome = {runtime: {
            sendMessage: async () => {},
            onMessage: {addListener: f => window.sendFixture = m =>
                new Promise(resolve => f(m, {}, resolve))}
        }};void 0""")
        for name in ("account", "playlist", "player"):
            isolated((EXT / (name + ".js")).read_text("utf-8"))
        page.evaluate("box.requestFullscreen()")
        page.wait_for_function("events.length === 1 && v.readyState > 0")
        assert page.evaluate("!window.yaoPlaylist && !window.sendFixture")
        return isolated

    def ready(ext, key):
        # Poll the actual extension snapshot rather than just the address.
        status = ext("""(async () => {
          for (let i=0; i<80; i++) {
            const s=await sendFixture({Action:'read'});
            if (s?.Ready && s.Media === %s) return s;
            await new Promise(r => setTimeout(r,75));
          }
          throw Error("no ready acknowledgement");
        })()""" % json.dumps(key + ":1"))
        assert status["Full"] and page.evaluate("events.join()==='true' && document.fullscreenElement===box")
        return status

    ext = start("/video/" + A + "/")
    page.evaluate("""() => {
        let bvid=location.pathname.split('/')[2];
        window.player={getManifest:()=>({bvid})};
        window.addEventListener("popstate", e=>{
            log.push(e.isTrusted);
            bvid=location.pathname.split('/')[2];
            load();
        });
    }""")
    assert ext("typeof window.player") == "undefined"
    for src, target in ((A, B), (B, C), (C, B), (B, A)):
        reply = run(ext, {"Action": "jump", "Source": src+":1", "Item": target+":1"})
        assert reply["data"]["opened"] == target+":1"
        assert not ready(ext, target)["NativeWatch"]
    assert len(docs) == 1 and page.evaluate("log") == [False, False, True, True]
    print("Isolated world: new ordinary BV twice, revisit twice, one fullscreen document")

    ext = start("/list/watchlater?oid=1&bvid=" + A)
    page.evaluate("""([a,b])=>{
        document.body.insertAdjacentHTML("beforeend",
            '<div class="action-list-header"><span class="list-count">1/2</span></div>' +
            '<div class="action-list-item-wrap"><i class="siglep-active"></i></div>');
        const marker=document.querySelector(".action-list-item-wrap");
        marker.dataset.key=a;
        for (const [op,target,index] of [["next",b,2],["prev",a,1]]) {
            box.querySelector(".bpx-player-ctrl-"+op).onclick=()=>{
                log.push(op);
                marker.dataset.key=target;
                document.querySelector(".list-count").textContent=index+"/2";
                setTimeout(()=>{
                    history.pushState(null,"","/list/watchlater?oid="+index+"&bvid="+target);
                    load();
                },500);
            };
        }
    }""", [A,B])
    assert ready(ext, A)["WatchIndex"] == 1
    for op, src, target, index in (("next", A, B, 2), ("prev", B, A, 1)):
        message = {"Action": op, "Source": src+":1", "NativeWatch": True}
        assert not run(ext, message).get("error")
        assert not run(ext, {"Action":"read"})["Ready"]
        assert run(ext, message).get("error"), "double command was accepted"
        report = ready(ext, target)
        assert report["NativeWatch"] and report["WatchIndex"] == index
    assert len(docs) == 2 and page.evaluate("log") == ["next", "prev"]
    print("Isolated world: delayed native next + previous, duplicate presses rejected, no fullscreen exits")
    browser.close()
