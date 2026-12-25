"""Offline phone feedback regressions using only synthetic player and account replies."""
from pathlib import Path

base = Path(__file__).with_name("refresh_ui.py").read_text(encoding="utf-8")
exec(compile(base.split("with sync_playwright() as pw:")[0], "refresh_ui_fixture", "exec"))

stub += """
const original = respond;
window.phase = "";
window.rejectAction = "";
window.snapshots = [];
let destination;
respond = (path, body) => {
  if (path === "state" && phase) {
    const data = original(path, body);
    snapshots.push(phase);
    if (destination.NativeWatch) data.moving = {[tab.ID]:true};
    data.tabs = phase === "gap" ? [] :
      [{...tab, Ready:false, Title:"", Cover:"", Time:0, Duration:0}];
    return data;
  }
  if (path === "cmd") {
    const action = JSON.parse(body).Action;
    if (action === rejectAction) {
      calls.push(action);
      throw Error("模拟请求被拒绝");
    }
    if (action === "next" || action === "prev") {
      calls.push(action);
      const next = action === "next";
      destination = {
        NativeWatch:next, Title: next ? "下一条" : "上一集",
        Media: next ? items[0].key : "BV0000000001:1",
        Cover:items[next ? 0 : 1].image, Time:next ? 0 : 772
      };
      phase = "gap";
      return next ? {opened:destination.Media} : {target:destination.Media};
    }
  }
  return original(path, body);
};
window.completeStep = () => {Object.assign(tab, destination); phase = ""};
"""


def check_feedback(app):
    p = page_for(app)
    p.click("#biliCard")
    p.wait_for_selector("#cover:visible")
    p.evaluate("""() => {
        window.alertsSeen = [];
        for (const id of ["toast", "part"]) {
            const node = document.getElementById(id);
            new MutationObserver(records => {
                for (const record of records) for (const n of record.addedNodes)
                    if (n.textContent.trim()) alertsSeen.push(n.textContent);
            }).observe(node, {childList:true, subtree:true});
        }
    }""")
    visible = """() => [
        document.getElementById("title").textContent,
        document.getElementById("cover").src,
        document.getElementById("cover").hidden,
        document.getElementById("seek").value,
        document.getElementById("elapsed").textContent
    ]"""
    for action, title in (("next", "下一条"), ("prev", "上一集")):
        # Native list navigation uses "opened", episode picks use "target".
        if action == "prev":
            p.evaluate("tab.NativeWatch = false")
            p.wait_for_selector("[data-act=prev][aria-label='上一集']")
        before = p.evaluate(visible)
        p.evaluate("snapshots.length = 0")
        button = p.locator(f"[data-act={action}]")
        button.evaluate("b => { b.click(); b.click() }")
        p.wait_for_function("snapshots.includes('gap') && !working")
        assert p.evaluate(visible) == before
        p.evaluate("phase = 'loading'")
        p.wait_for_function("snapshots.includes('loading') && !working")
        assert p.evaluate(visible) == before
        assert p.evaluate("a => calls.filter(x=>x===a).length", action) == 1
        p.evaluate("completeStep()")
        p.wait_for_selector(f"#title:has-text('{title}')")
        p.wait_for_selector("#cover:visible")
        p.wait_for_selector("[data-act=next]:enabled")
        assert not p.evaluate("alertsSeen"), p.evaluate("alertsSeen")

    p.click("#discoverBtn")
    first = p.locator(".quickAdd").first
    first.evaluate("b => { b.click(); b.click() }")
    p.wait_for_selector(".quickAdd[aria-label='已加入稍后再看']")
    assert first.is_disabled() and first.text_content() == "✓"
    assert p.evaluate("calls.filter(x=>x==='addLater').length") == 1
    assert not p.evaluate("alertsSeen"), p.evaluate("alertsSeen")

    p.evaluate("rejectAction = 'addLater'")
    second = p.locator(".quickAdd").nth(1)
    second.click()
    p.wait_for_selector("#toast:has-text('模拟请求被拒绝')")
    assert second.is_enabled() and second.text_content() != "✓"
    assert p.evaluate("alertsSeen") == ["模拟请求被拒绝"]
    p.click("#homeBtn")
    p.evaluate("rejectAction = 'next'")
    p.click("[data-act=next]")
    p.wait_for_function("alertsSeen.length >= 2")
    assert p.evaluate("alertsSeen") == ["模拟请求被拒绝"] * 2
    assert p.is_visible("#toast") and p.is_enabled("[data-act=next]")
    print("APK" if app else "Web", "quiet transitions, cover retention, duplicate guards and errors OK")
    p.close()


with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM"))
    errors = []
    try:
        for app in (True, False):
            check_feedback(app)
    finally:
        browser.close()
        assert not errors, errors
