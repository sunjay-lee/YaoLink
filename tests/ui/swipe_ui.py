"""Offline APK/Web touch checks. All list data, commands and images come from local fixtures."""
from pathlib import Path

# Reuse the same simulated account and APK asset router as the batch tests.
source = Path(__file__).with_name("batch_ui.py").read_text(encoding="utf-8")
exec(compile(source.split("\nwith sync_playwright() as pw:")[0], "batch_fixture", "exec"))
stub += """
const accountReply = respond;
window.probe = {plans:[], steps:[], mode:"", dialogs:0};
respond = (path, body) => {
  if (path === "cmd") {
    const cmd = JSON.parse(body);
    if (cmd.Action === "previewBatch") {
      probe.plans.push(cmd);
      const plan = accountReply(path, body);
      if (probe.mode === "wrong") plan.keys = [saved[1].key];
      return plan;
    }
    if (cmd.Action === "batchStep") {
      probe.steps.push(cmd);
      if (probe.mode === "fail") throw Error("模拟拒绝移除");
    }
  }
  return accountReply(path, body);
};
"""

ROW = "#rows .episode"
DELETE = "#rows .swipeItem button.deleteOne"
FIRST = "BV0000000002:1"


def gesture(page, *, index=0, dx=0, dy=0, hold=0):
    """Use browser-generated scrolling and clicks, including the click after touchend."""
    item = page.locator(ROW).nth(index)
    item.scroll_into_view_if_needed()
    rect = item.bounding_box()
    x = rect["x"] + rect["width"] * 0.56
    y = rect["y"] + rect["height"] / 2
    cdp = page.context.new_cdp_session(page)

    def dispatch(kind, points):
        cdp.send("Input.dispatchTouchEvent", {"type": kind, "touchPoints": points})

    try:
        dispatch("touchStart", [{"x": x, "y": y}])
        if dx or dy:
            for i in range(1, 7):
                dispatch("touchMove", [{"x": x + dx*i/6, "y": y + dy*i/6}])
        if hold:
            page.wait_for_timeout(hold)
        dispatch("touchEnd", [])
    finally:
        cdp.detach()
    page.wait_for_timeout(250)  # settle the reveal animation and native bridge replies


def exposed(page):
    # A covered delete button can have a nonempty layout box even with the row closed.
    return page.evaluate("""() => Array.from(document.querySelectorAll("#rows .deleteOne"))
        .map((b, i) => {
            const r = b.getBoundingClientRect();
            const top = document.elementFromPoint(r.x + r.width/2, r.y + r.height/2);
            return !b.disabled && r.width && r.height && b.contains(top) ? i : -1;
        }).filter(i => i >= 0)""")


def open_first(p):
    gesture(p, dx=-98)
    assert exposed(p) == [0]
    assert not p.evaluate("calls.includes('playWatch')")
    assert not p.is_visible("#pullHint")


def exercise(app):
    p = page_for(app)
    p.click("#biliCard")
    p.click("#queueBtn")
    p.wait_for_selector("#rows .swipeItem > .rowMore .episode")
    p.evaluate("""() => {
        new MutationObserver(records => {probe.dialogs += records.length})
            .observe(document.getElementById("checkBatch"), {attributes:true, attributeFilter:["open"]});
    }""")
    initial_reads = p.evaluate("reads.slice()")
    open_first(p)
    if app: capture(p,"swipe")
    gesture(p, dx=100)
    assert not exposed(p)
    open_first(p)
    gesture(p, index=1, dx=-100)
    assert exposed(p) == [1]
    # Keep touching well past the long-press threshold after an upward scroll.
    gesture(p, index=2, dx=6, dy=-124, hold=600)
    assert p.evaluate("scrollY > 0") and not exposed(p)
    assert not p.is_visible("#removeSel")
    assert not p.evaluate("calls.includes('playWatch') || probe.plans.length || writes.length")
    assert p.evaluate("reads") == initial_reads
    p.evaluate("scrollTo(0,0)")
    p.wait_for_function("scrollY === 0")

    gesture(p, hold=650)
    p.wait_for_selector("#removeSel:enabled")
    assert p.locator("#rows .episode.picked").count() == 1
    assert p.locator(ROW).first.get_attribute("aria-pressed") == "true"
    assert not p.evaluate("calls.includes('playWatch')")
    p.locator(ROW).nth(1).tap()
    if app: capture(p,"selection")
    p.tap("#removeSel")
    p.wait_for_selector("#okBatch")
    assert p.evaluate("preview.Keys") == [FIRST, "BV0000000003:1"]
    assert not p.evaluate("writes")
    p.tap("#abortBatch")
    p.tap("#finishSel")
    p.wait_for_selector("#manageQ")
    assert not p.evaluate("writes")
    p.evaluate("probe.dialogs = 0; probe.plans = []")

    open_first(p)
    # Two taps at the same coordinates must not delete the following item.
    delete = p.locator(DELETE).first
    box = delete.bounding_box()
    x, y = box["x"] + box["width"]/2, box["y"] + box["height"]/2
    p.touchscreen.tap(x, y)
    p.touchscreen.tap(x, y)
    p.wait_for_selector("#libInfo:has-text('24 条')")
    p.wait_for_timeout(250)
    assert p.evaluate("writes") == [FIRST]
    assert p.evaluate("probe.plans.map(x=>[x.Origin,x.Mode,x.Keys])") == [["watchQueue", "drop", [FIRST]]]
    assert p.evaluate("probe.steps.map(x=>x.Item)") == [FIRST]
    assert p.evaluate("reads") == initial_reads
    assert not p.evaluate("calls.includes('playWatch') || probe.dialogs")
    assert not p.is_visible("#choice")

    for mode in ("wrong", "fail"):
        p.evaluate("m => {probe.mode = m; probe.plans = []; probe.steps = []}", mode)
        if not exposed(p):
            open_first(p)
        p.locator(DELETE).first.tap()
        p.wait_for_function("probe.plans.length && !selecting")
        p.wait_for_timeout(200)
        assert p.evaluate("probe.steps.length") == (0 if mode == "wrong" else 1)
        assert p.evaluate("writes") == [FIRST]
        assert "24 条" in p.inner_text("#libInfo")
        assert not p.evaluate("calls.includes('playWatch') || probe.dialogs")

    p.evaluate("allowDelete = false; probe.mode = ''; probe.plans = []; poll()")
    p.wait_for_selector("#now")
    p.tap("#queueBtn")
    p.wait_for_selector(ROW)
    assert not p.is_visible("#manageQ")
    gesture(p, dx=-100)
    assert not exposed(p) and not p.evaluate("probe.plans.length")
    assert not p.evaluate("calls.includes('playWatch')")
    p.locator(ROW).first.tap()
    p.wait_for_selector("#now")
    assert p.evaluate("calls.filter(x=>x==='playWatch').length") == 1
    assert p.evaluate("writes") == [FIRST]
    print("APK" if app else "Web", "swipe, close, scrolling, long press, confirmation, direct delete and guards OK")
    p.close()


with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.getenv("CHROMIUM"))
    errors = []
    try:
        for app in (True, False):
            exercise(app)
    finally:
        browser.close()
        assert not errors, errors
