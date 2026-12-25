const nativeApp = !!window.YaoNative;
let place = "start",
  myDevice = {};
let features = {},
  rich = localStorage.yaoMode !== "simple",
  lib = null,
  moving = {},
  lastNotice = "";
const enhanced = () => features.Advanced && rich;
let searchTerm = "",
  batch = 0;
const permission = {
  updates: "Updates",
  search: "Search",
  recommend: "Recommend",
  history: "History",
  popular: "Popular",
  ranking: "Ranking",
  folders: "Favorites",
  favorites: "Favorites",
  later: "Later",
  queue: "Queue",
  watchQueue: "Later",
};
const allowedLib = (k) =>
  enhanced() &&
  !!features[permission[k]] &&
  (k !== "watchQueue" || features.Queue);
const queuePage = (type) => type === "queue" || type === "watchQueue";
let destination = localStorage.yaoAddTo === "account" ? "account" : "temp";
let followQueue = localStorage.yaoFollow !== "off";
let viewing = ""; // Browsing does not change the active transport or the default add target.
let collectionContext = null,
  selection = null,
  tempPick = null;
let folded = new Set(),
  playedOnly = false;
function accountTarget() {
  return allowedLib("watchQueue") && destination === "account";
}
function setTarget(account, manual = true) {
  if (account && !allowedLib("watchQueue")) return;
  destination = account ? "account" : "temp";
  localStorage.yaoAddTo = destination;
  paintTarget();
  if (manual)
    toast("默认加入" + (account ? "稍后再看" : "临时队列") + "，不会切换播放");
}
function followPlayback(account) {
  if (followQueue) setTarget(account, false);
}
function paintTarget() {
  const t = source(),
    account = accountTarget();
  $("addTarget").hidden = !allowedLib("watchQueue") || !key;
  $("followPref").hidden = !allowedLib("watchQueue");
  $("autoQueue").checked = followQueue;
  $("followSwitch").setAttribute("aria-pressed", String(followQueue));
  $("toTemp").setAttribute("aria-pressed", String(!account));
  $("toWatch").setAttribute("aria-pressed", String(!!account));
  for (const [name, mode] of [
    ["toTemp", "temp"],
    ["toWatch", "account"],
  ]) {
    const on = t?.QueueActive && (t.QueueMode || "temp") === mode;
    $(name).classList.toggle("audible", !!on);
    $(name).title = (on ? "正在播放 · " : "") + "点击更改添加目标";
  }
  text(
    "tempN",
    t?.TempCount ?? (t?.QueueMode === "account" ? "" : (t?.Count ?? "")),
  );
  text(
    "watchN",
    t?.WatchKnown ? t.WatchCount : t?.QueueMode === "account" ? t.Count : "",
  );
  for (const btn of $("rows").querySelectorAll(".quickAdd")) {
    const wanted = account;
    if (btn.dataset.kind !== (wanted ? "addLater" : "enqueue"))
      applyDestination(btn, wanted);
  }
  if (listData) seriesBar();
}
function setFollow(on) {
  followQueue = on;
  localStorage.yaoFollow = on ? "on" : "off";
  paintTarget();
  toast(on ? "下次从队列点播时自动跟随" : "已固定添加目标");
}
$("toTemp").onclick = () => setTarget(false);
$("toWatch").onclick = () => setTarget(true);
$("followSwitch").onclick = () => setFollow(!followQueue);
$("autoQueue").onchange = (e) => setFollow(e.target.checked);
function markSource(account) {
  $("useLocal").setAttribute("aria-pressed", String(!account));
  $("useAccount").setAttribute("aria-pressed", String(account));
}
$("useLocal").onclick = () => loadLib("queue");
$("useAccount").onclick = () => loadLib("watchQueue");
$("playAll").onclick = () => {
  if (
    !queuePage(lib?.type) ||
    !lib.rows?.length ||
    !features.Auto ||
    lib.busy ||
    selecting
  )
    return;
  playCard(lib.rows[0], lib.type);
};
const feeds = {
  control: [],
  discover: ["recommend", "popular", "ranking", "search"],
  mine: ["history", "folders", "later", "updates"],
  queue: ["queue"],
};
let standbyTabs = [],
  extensionOnline = false,
  preferred = "",
  activeSource = "";
const sources = () => [...tabs.filter((t) => t.LibraryCap), ...standbyTabs];
function source() {
  const all = sources();
  return (
    all.find((t) => t.ID === preferred) ||
    all.find((t) => t.ID === selected) ||
    all.find((t) => !t.Standby && !t.Paused) ||
    all[0]
  );
}
function drawSource() {
  const opts = sources();
  const rows = opts.map((t, i) => [
    (t.Standby ? "新建 B 站播放页" : t.Title) +
      (opts.length > 1 ? "  ·  " + (i + 1) : ""),
    t.ID,
  ]);
  const picker = $("dest");
  if (picker.dataset.ids !== JSON.stringify(rows)) {
    picker.replaceChildren(...rows.map(([label, id]) => new Option(label, id)));
    picker.dataset.ids = JSON.stringify(rows);
  }
  picker.value = source()?.ID || "";
  $("browsePick").hidden =
    !rows.length || (!source()?.Standby && rows.length <= 1);
}
let route = "control",
  cursors = [];
function mountList(inline) {
  const area = $("inlineList");
  if (inline) {
    area.append(
      ...["libTools", "listStatus", "rows", "paging", "choice"].map($),
    );
  } else if (area.childElementCount) {
    document.querySelector(".sheetTop").append($("libTools"), $("listStatus"));
    $("sheet").append($("rows"), $("paging"), $("choice"));
  }
}
function drawPortal() {
  const v = current();
  const ready = !!source();
  text("liveTitle", v?.Title || (ready ? "今天看点什么？" : "媒体遥控"));
  text(
    "liveState",
    v
      ? (v.Paused ? "已暂停" : "播放中") +
          " · " +
          time(v.Time) +
          " / " +
          time(v.Duration)
      : ready
        ? "从手机直接点播"
        : "Windows 系统媒体键",
  );
  text("hostLabel", nativeApp ? YaoNative.host() : location.hostname);
  text(
    "fileInfo",
    myDevice.Files
      ? !transfer.sendingFile()
        ? "发送与下载"
        : "正在传输"
      : "查看授权方式",
  );
  text("clipInfo", myDevice.Clipboard ? "文字与图片" : "查看授权方式");
  $("mode").hidden = !features.Advanced || !key || place !== "media";
  $("portalShortcuts").hidden = !enhanced();
  $("sideMine").hidden = $("sideDiscover").hidden = !enhanced();
  $("sideQueue").hidden = !allowedLib("queue");
  $("remote").classList.toggle("hasDock", place === "media" && enhanced());
}
function placePage(next, record = true) {
  if (!key) return;
  $("side").close();
  if (next === "connection") {
    $("phoneSettings").showModal();
    return;
  }
  if (
    !["start", "files", "clips", "media", "discover", "mine", "queue"].includes(
      next,
    )
  )
    next = "start";
  const previous = place;
  place = ["discover", "mine", "queue"].includes(next) ? "media" : next;
  if (record && previous === "start" && place !== "start")
    history.pushState({ section: true }, "", location.pathname);
  else if (record && place === "start" && history.state?.section)
    history.back();
  $("portal").hidden = place !== "start";
  $("mediaView").hidden = place !== "media";
  if (place === "files" || place === "clips") transfer.show(place);
  else transfer.hide();
  navigate(place === "media" && next !== "media" ? next : "control");
  drawPortal();
  window.scrollTo(0, 0);
}
function openMenu() {
  if (place === "media") $("biliMenu").open = true;
  for (const b of $("side").querySelectorAll("[data-place]"))
    b.setAttribute(
      "aria-pressed",
      String(
        b.dataset.place ===
          (place === "media" && route !== "control" ? route : place),
      ),
    );
  $("side").showModal();
  $("menuBtn").setAttribute("aria-expanded", "true");
}
$("menuBtn").onclick = openMenu;
$("sideClose").onclick = () => $("side").close();
$("side").onclose = () => $("menuBtn").setAttribute("aria-expanded", "false");
$("side").onclick = (e) => {
  if (
    e.target === $("side") &&
    e.clientX > $("side").getBoundingClientRect().right
  )
    $("side").close();
};
for (const b of document.querySelectorAll("[data-place]"))
  b.onclick = () => placePage(b.dataset.place);
window.addEventListener("popstate", () => {
  if (key) placePage("start", false);
});
function paintPage() {
  const remote = route === "control";
  $("controller").hidden = !remote;
  $("browse").hidden = remote;
  $("dock").hidden = !enhanced() || !key;
  drawPortal();
  for (const b of document.querySelectorAll("[data-view]")) {
    if (b.dataset.view === route) b.setAttribute("aria-current", "page");
    else b.removeAttribute("aria-current");
  }
  $("playerChoice").hidden = !remote;
  $("queueBtn").hidden = !features.Queue;
  paintTarget();
  const count = source()?.Count || 0;
  text("queueName", count);
  $("queueName").hidden = !count || !features.Queue;
}
function navigate(page) {
  $("toast").hidden = true;
  if (!enhanced() || !key || !feeds[page]) page = "control";
  closeList();
  route = page;
  paintPage();
  window.scrollTo(0, 0);
  if (page === "control") return;
  text(
    "pageTitle",
    { discover: "发现", mine: "我的", queue: "播放队列" }[page],
  );
  $("queueControls").hidden = true;
  $("rankArea").hidden = true;
  const types = feeds[page].filter(allowedLib);
  for (const b of document.querySelectorAll("[data-feed]"))
    b.hidden = !types.includes(b.dataset.feed);
  drawSource();
  activeSource = source()?.ID || "";
  const missing = !activeSource;
  $("retrySource").hidden = !missing || !types.length;
  $("browsePick").hidden ||= !types.length;
  $("searchBox").hidden = missing || !types.includes("search");
  $("libraryBar").hidden =
    missing || !types.some((k) => k !== "search") || page === "queue";
  $("noSource").hidden = !!types.length && !missing;
  if (!types.length || missing) {
    text(
      "noSource",
      !types.length
        ? "此页功能未开放。请在电脑「媒体设置」的「内容来源」中勾选所需项目。"
        : "" +
            (!extensionOnline
              ? "尚未连接浏览器扩展。请保持电脑浏览器运行，并在「媒体设置」导出、重新加载 3.1.1 扩展。"
              : !features.Standby
                ? "电脑已关闭「无视频时允许手机点播」。请开启该项，或选择已接入的 B 站播放器。"
                : "浏览器已连接，但扩展未报告浏览能力。请在电脑管理页检查版本，重新加载扩展并刷新已有的 B 站页面。") +
            "",
    );
    return;
  }
  mountList(true);
  if (page === "queue") {
    $("queueControls").hidden = false;
    $("queueSources").hidden = !allowedLib("watchQueue");
    const active = source()?.QueueActive
      ? source().QueueMode
      : viewing || destination;
    loadLib(
      allowedLib("watchQueue") && active === "account" ? "watchQueue" : "queue",
    );
    return;
  }
  if (types[0] === "search") {
    showStatus("输入关键词，点击搜索。");
    return;
  }
  loadLib(types[0]);
}
function startFeed(type) {
  const active = type === "favorites" ? "folders" : type;
  for (const b of document.querySelectorAll("[data-feed]"))
    b.setAttribute("aria-pressed", String(b.dataset.feed === active));
  $("rankArea").hidden = type !== "ranking";
  window.scrollTo(0, 0);
}
const formatCount = (n) =>
  n >= 100000000
    ? (n / 100000000).toFixed(1) + "亿"
    : n >= 10000
      ? (n / 10000).toFixed(1) + "万"
      : String(n);
function dateLabel(seconds) {
  if (!seconds) return "";
  const date = new Date(seconds * 1000);
  return date.getMonth() + 1 + "月" + date.getDate() + "日";
}
function canResume(r) {
  return (
    features.History &&
    features.Resume &&
    r.progress > 0 &&
    r.progress < r.seconds
  );
}
let changing = null,
  listData = null,
  kind = "parts",
  requestID = 0,
  selecting = false;
let key = nativeApp ? "" : localStorage.yao || "",
  selected = "",
  tabs = [],
  drag = "",
  online = false,
  working = false;
const target = $("target");
const text = (id, s) => {
  const node = $(id),
    next = String(s ?? "");
  if (node.textContent !== next) node.textContent = next;
};
const time = (n) => {
  n = Math.floor(n || 0);
  return (
    (n >= 3600 ? Math.floor(n / 3600) + ":" : "") +
    String(Math.floor(n / 60) % 60).padStart(2, "0") +
    ":" +
    String(n % 60).padStart(2, "0")
  );
};
const bar = (el, value) => {
  el.value = value;
  el.style.setProperty("--fill", (100 * value) / (Number(el.max) || 1) + "%");
};
const current = () => tabs.find((s) => s.ID === selected);
function connection(ok) {
  online = ok;
  text(
    "link",
    key
      ? ok
        ? nativeApp
          ? "加密连接"
          : "已连接"
        : "重新连接中"
      : "等待配对",
  );
  $("link").classList.toggle("on", ok);
  $("remote").hidden = !key;
  $("pair").hidden = nativeApp || !!key;
  $("nativePair").hidden = !nativeApp || !!key;
  $("menuBtn").hidden = !key;
  $("reloadLib").hidden = !key;
  $("link").disabled = !key;
  $("mode").hidden = !key || !features.Advanced || place !== "media";
}
function clearKey() {
  placePage("start", false);
  $("side").close();
  changing = null;
  features = {};
  moving = {};
  closeList();
  key = selected = "";
  tabs = [];
  standbyTabs = [];
  extensionOnline = false;
  preferred = activeSource = "";
  $("phoneSettings").close();
  transfer.reset();
  localStorage.removeItem("yao");
  $("pin").value = "";
  connection(false);
}
function draw() {
  const v = current(),
    web = !!v,
    bili = v?.Site === "哔哩哔哩";
  const listable = bili && features.Lists && !!v.Media && !!v.ListCap;
  $("link").disabled = !key;
  text(
    "bridgeStatus",
    !extensionOnline
      ? "未连接"
      : standbyTabs.length || tabs.some((t) => t.ID.endsWith("/bili"))
        ? "已连接 · 可直接点播"
        : tabs.some((t) => t.LibraryCap)
          ? "已连接 · 可浏览"
          : "已连接 · 请检查扩展版本与权限",
  );
  $("goDiscover").hidden = !feeds.discover.some(allowedLib);
  $("startBrowse").hidden = web || !source() || $("goDiscover").hidden;
  $("timeline").hidden = !web || !features.Seek;
  $("webControls").hidden = !web;
  text("mode", enhanced() ? "多功能版" : "简洁版");
  if (route !== "control") {
    if (activeSource !== (source()?.ID || "") && !selecting) {
      navigate(route);
      return;
    }
    drawSource();
  }
  paintPage();
  $("volBar").hidden =
    $("sysVolume").hidden =
    $("sysVolume").nextElementSibling.hidden =
      !features.Volume;
  $("speeds").hidden = $("rateLabel").hidden = !features.Rate;
  if (v?.Notice && v.Notice !== lastNotice) toast(v.Notice);
  lastNotice = v?.Notice || "";
  if (!web && source()?.Notice && !moving[source().ID])
    text("hint", source().Notice);
  $("sysControls").hidden = web || !features.System;
  const q = queueTarget();
  const queued = !!q;
  $("transport").hidden = !web && !features.System && !queued;
  $("toggle").hidden = !web && !features.System;
  $("queueStatus").hidden = !queued || !enhanced();
  if (q?.QueueMode === "account")
    text("queueStatus", "稍后再看 · " + q.Count + " 条  ›");
  else if (q)
    text(
      "queueStatus",
      (q.QueueActive ? "队列播放" : "播放队列") +
        " · 待播 " +
        (q.QueuePending ?? q.Count ?? 0) +
        " 条  ›",
    );
  if (
    queuePage(lib?.type) &&
    !sheet.open &&
    !tempPick &&
    lib.rows &&
    source()?.QueueRevision !== undefined &&
    lib.revision < source().QueueRevision &&
    !moving[source().ID] &&
    !lib.busy &&
    !selecting &&
    !lib.chosen &&
    !lib.failed
  ) {
    loadLib(
      lib.type,
      1,
      null,
      lib.type === "watchQueue"
        ? source()?.WatchKnown
          ? "watchView"
          : "watchQueue"
        : "queue",
    );
  }
  $("transport").classList.toggle("sys", !web);
  for (const b of document.querySelectorAll("[data-act]")) {
    if (["next", "prev"].includes(b.dataset.act)) {
      b.hidden = !features.PrevNext || (web && !bili);
      const previous = b.dataset.act === "prev";
      const label = queued
        ? previous
          ? "队列上一条"
          : "队列下一条"
        : previous
          ? "上一集"
          : "下一集";
      b.title = label;
      b.setAttribute("aria-label", label);
    }
    if (b.dataset.act === "skip") b.hidden = !web || !features.Seek;
    if (b.dataset.act === "danmu") b.hidden = !bili || !features.Danmu;
    if (b.dataset.act === "rate")
      b.classList.toggle("chosen", +b.dataset.n === v?.Rate);
    if (b.dataset.act === "fullscreen") {
      b.hidden = !features.Fullscreen;
      b.classList.toggle("chosen", !!v?.Full);
      b.setAttribute("aria-pressed", String(!!v?.Full));
      text("fullLabel", v?.Full ? "退出全屏" : "全屏");
      b.dataset.n = v?.Full ? "0" : "1";
    }
  }
  text(
    "title",
    v?.Title || (features.System ? "系统媒体控制" : "等待网页播放器"),
  );
  $("openList").hidden = !listable;
  $("now").classList.toggle("pickable", listable);
  $("now").tabIndex = listable ? 0 : -1;
  if (listable) {
    $("now").setAttribute("role", "button");
    $("now").setAttribute("aria-haspopup", "dialog");
  } else {
    $("now").removeAttribute("role");
    $("now").removeAttribute("aria-haspopup");
  }
  const subtitle =
    bili && v.PartTitle && v.PartTitle !== v.Title ? v.PartTitle : "";
  $("part").hidden = !subtitle && !changing && !moving[selected];
  text("part", changing || moving[selected] ? "正在切换…" : subtitle);
  if (
    !collectionContext &&
    $("sheet").open &&
    listData &&
    v?.Media !== listData.source
  ) {
    closeList();
    toast("视频已变化，请重新打开列表");
  }
  text(
    "site",
    web ? v.Site + "  /  " + (v.Paused ? "已暂停" : "播放中") : "WINDOWS",
  );
  $("toggle").innerHTML = web
    ? icon(v.Paused ? "play" : "pause")
    : icon("play") + icon("pause");
  if (!web) return;
  $("mute").innerHTML = icon(v.Muted ? "mute" : "volume");
  if (drag !== "seek") {
    $("seek").max = v.Duration || 1;
    $("seek").disabled = !v.Duration;
    bar($("seek"), v.Duration ? v.Time : 0);
    text("elapsed", time(v.Time));
    text("duration", v.Duration ? time(v.Duration) : "直播");
  }
  if (drag !== "volume") {
    let p = v.Muted ? 0 : Math.round(v.Volume * 100);
    bar($("volume"), p);
    text("level", p + "%");
  }
}
async function poll() {
  if (!key || working || document.hidden) return;
  const before = key;
  working = true;
  try {
    const d = await api("state", {}, key);
    if (key !== before) return;
    if (JSON.stringify(features) !== JSON.stringify(d.features)) {
      if (sheet.open || route !== "control") closeList();
      features = d.features;
    }
    myDevice = d.self;
    text(
      "channelName",
      (nativeApp ? "App · " : "Web · ") + d.self.ID.slice(-4).toUpperCase(),
    );
    if (nativeApp) syncPower(d.shutdown);
    transfer.mobile(d, key);
    moving = d.moving || {};
    tabs = d.tabs;
    extensionOnline = d.online;
    standbyTabs = d.standby || [];
    if (
      preferred &&
      !sources().some((t) => t.ID === preferred) &&
      !moving[preferred]
    )
      preferred = "";
    if (!features.System && selected === "system") selected = "";
    drawPortal();
    if (selected && moving[selected] && !current()) {
      text("part", "正在载入视频…");
      $("part").hidden = false;
      connection(true);
      return;
    }
    if (!selected)
      selected = tabs.find((x) => !x.Paused)?.ID || tabs[0]?.ID || "";
    if (selecting && !current()) return;
    if (changing && changing.id === selected) {
      if (Date.now() > changing.deadline) {
        changing = null;
        toast("未能确认切换结果，请检查电脑播放页");
      } else if (!current()) {
        connection(true);
        text("part", "正在等待新视频…");
        $("part").hidden = false;
        return;
      } else if (
        current().Media === changing.target &&
        current().Ready &&
        !changing.finishing
      ) {
        changing.finishing = true;
        finishChange(changing, current());
      }
    }
    if (selected && selected !== "system" && !current()) {
      selected = tabs.find((t) => !t.Paused)?.ID || tabs[0]?.ID || "";
      if (!standbyTabs.length) toast("原视频已断开，请检查电脑端页面");
    }
    const list = [
      ...tabs.map((x) => [x.Title, x.ID]),
      ...(features.System
        ? [["Windows 系统媒体键", "system"]]
        : tabs.length
          ? []
          : [["请打开网页视频", ""]]),
    ];
    if (target.dataset.list !== JSON.stringify(list)) {
      target.replaceChildren(...list.map(([t, id]) => new Option(t, id)));
      target.dataset.list = JSON.stringify(list);
    }
    target.value = selected || (features.System ? "system" : "");
    text(
      "hint",
      tabs.length
        ? "系统按键会发送给 Windows 当前的媒体应用。切换顶部播放器，可精确控制网页。"
        : source()
          ? "B 站已就绪，直接点选视频即可在电脑上播放。"
          : "使用系统媒体键时，响应取决于播放器。要控制 B 站进度和倍速，请在电脑端加载扩展，并刷新视频页。",
    );
    connection(true);
    draw();
  } catch (e) {
    if (e.code === 401) {
      if (nativeApp) {
        appRevoked();
        return;
      }
      clearKey();
      text("error", "配对已失效，请查看电脑上的新配对码");
    } else {
      connection(false);
      if (nativeApp) nativeOffline();
    }
  } finally {
    working = false;
  }
}
// The destination for transport keys always follows the selected player.
// Only fall back to a waiting Bilibili tab if no player is selected.
function queueTarget() {
  const t = selected ? current() : source();
  return features.Queue &&
    t?.LibraryCap &&
    !t.QueuePaused &&
    (t.QueueActive || t.Count)
    ? t
    : null;
}
$("queueStatus").onclick = () => {
  viewing = queueTarget()?.QueueMode || "temp";
  if (queueTarget()) preferred = queueTarget().ID;
  navigate("queue");
};
async function send(Action, Value = 0) {
  if (!online) {
    toast("等待重新连接");
    return;
  }
  const step = ["prev", "next"].includes(Action);
  const ID = selected || (step && queueTarget()?.ID) || "system";
  if (step && (moving[ID] || changing)) {
    toast("正在切换视频，请稍候");
    return;
  }
  const full = Action === "fullscreen";
  if (full) {
    $("full").disabled = true;
    if (changing) changing.full = false;
  }
  try {
    const result = await api("cmd", { ID, Action, Value }, key);
    if (step && result?.opened && key && (!selected || selected === ID)) {
      selected = preferred = ID;
      moving[ID] = true;
    }
    if (result?.target && ID === selected) track(ID, result);
    if (ID === "system") toast("已发送系统媒体键");
    else poll();
  } catch (e) {
    toast(message(e));
    if (e.code === 401) nativeApp ? appRevoked() : clearKey();
  } finally {
    if (full) $("full").disabled = false;
  }
}
async function pair(code) {
  const b = $("form").querySelector("button");
  b.disabled = true;
  text("error", "");
  try {
    const r = await api("pair", { Code: code });
    key = r.token;
    localStorage.yao = key;
    connection(true);
    await poll();
  } catch (e) {
    text("error", message(e));
  } finally {
    b.disabled = false;
  }
}
for (const speed of [0.5, 1, 1.25, 1.5, 2, 3]) {
  const b = document.createElement("button");
  b.dataset.act = "rate";
  b.dataset.n = speed;
  b.textContent = speed + "×";
  $("speeds").append(b);
}
document.querySelector(".wave").innerHTML = [14, 23, 35, 18, 31, 44, 28, 15, 23]
  .map((n) => '<b style="height:' + n + 'px"></b>')
  .join("");
$("remote").onclick = (e) => {
  const b = e.target.closest("button[data-act]");
  if (b) send(b.dataset.act, Number(b.dataset.n || 0));
};
target.onchange = () => {
  changing = null;
  closeList();
  selected = target.value;
  preferred = "";
  draw();
};
for (const id of ["seek", "volume"]) {
  const s = $(id);
  s.oninput = () => {
    drag = id;
    bar(s, +s.value);
    if (id === "seek") text("elapsed", time(s.value));
    else text("level", s.value + "%");
  };
  s.onchange = () => {
    drag = "";
    send(id, id === "seek" ? +s.value : s.value / 100);
  };
  s.onpointercancel = () => (drag = "");
}
$("form").onsubmit = (e) => {
  e.preventDefault();
  pair($("pin").value);
};
$("leave").onclick = async () => {
  if (
    confirm(
      nativeApp
        ? "解除 App 配对？Web 端不受影响。"
        : "解除当前浏览器配对？App 不受影响。",
    )
  ) {
    if (nativeApp) {
      $("phoneSettings").close();
      await disconnectApp();
      return;
    }
    try {
      await api("leave", {}, key);
    } catch {}
    clearKey();
  }
};
text("address", nativeApp ? YaoNative.host() : location.host);
$("link").onclick = () => {
  if (key) $("phoneSettings").showModal();
};
$("backPhone").onclick = () => $("phoneSettings").close();
$("retrySource").onclick = async () => {
  const old = route;
  await poll();
  if (old === route && !source()) navigate(old);
};
$("dest").onchange = () => {
  preferred = $("dest").value;
  navigate(route);
};
$("goDiscover").onclick = () => navigate("discover");
const code = location.hash.slice(1);
if (code) history.replaceState(null, "", location.pathname);
connection(false);
if (/^\d{8}$/.test(code)) {
  $("pin").value = code;
  pair(code);
} else poll();
setInterval(poll, 1050);
document.addEventListener("visibilitychange", poll);
window.addEventListener("hashchange", () => {
  const pin = location.hash.slice(1);
  history.replaceState(null, "", location.pathname);
  transfer.checkCode(pin);
  if (/^\d{8}$/.test(pin) && !key) {
    $("pin").value = pin;
    pair(pin);
  }
});

function track(id, r) {
  changing = { ...r, id, deadline: Date.now() + 20000 };
  text("part", "正在切换…");
  $("part").hidden = false;
}
async function finishChange(task, v) {
  const same = () =>
    task === changing &&
    selected === task.id &&
    current()?.Media === task.target &&
    !!key &&
    Date.now() < task.deadline;
  try {
    if (!same()) return;
    let playFailed = false;
    if (v.Paused) {
      try {
        await api(
          "cmd",
          { ID: task.id, Action: "play", Source: task.target },
          key,
        );
      } catch {
        playFailed = true;
      }
    }
    if (
      same() &&
      features.Restore &&
      features.Fullscreen &&
      task.full &&
      !current().Full
    ) {
      await api(
        "cmd",
        { ID: task.id, Action: "fullscreen", Value: 1, Source: task.target },
        key,
      );
    }
    if (same() && playFailed) toast("已切集，如未自动播放请点播放键");
  } catch (e) {
    if (same()) toast("已切集 · " + message(e));
  } finally {
    if (changing === task) {
      changing = null;
      poll();
    }
  }
}
const sheet = $("sheet");
function closeList() {
  collectionContext = null;
  selection = null;
  tempPick = null;
  $("removeTools").hidden = true;
  $("groupTools").hidden = true;
  $("sheetTarget").hidden = true;

  const returnTop = route !== "control";
  route = "control";
  mountList(false);
  paintPage();
  if (returnTop) window.scrollTo(0, 0);
  cursors = [];
  searchTerm = "";
  $("keyword").value = "";
  lib = null;
  $("queueControls").hidden = true;
  text("reloadLabel", "刷新");
  $("reloadLib").disabled = $("refreshList").disabled = false;
  $("libTools").hidden = $("paging").hidden = $("choice").hidden = true;
  $("choices").replaceChildren();
  text("choiceTitle", "");
  text("libInfo", "");
  text("sheetTitle", "播放列表");
  text("listStatus", "");
  clearTimeout(timer);
  ++requestID;
  if (sheet.open) sheet.close();
  listData = null;
  document.body.classList.remove("inSheet");
  $("rows").replaceChildren();
}
function showStatus(s) {
  text("listStatus", s);
  $("listStatus").hidden = !s;
  if (
    route !== "control" &&
    s &&
    $("listStatus").getBoundingClientRect().bottom < 70
  )
    toast(s);
}
async function openList(related = null) {
  if (!features.Lists || selecting) return;
  if (changing || moving[related?.id || selected] || moving[selected])
    return toast("请等待视频切换完成");
  const v = related?.id
    ? sources().find((t) => t.ID === related.id)
    : current();
  if (!v || v.Site !== "哔哩哔哩" || sheet.open) return;
  if (related?.id) {
    collectionContext = {
      ...related,
      scroll: related.scroll ?? window.scrollY,
    };
    mountList(false);
    $("libTools").hidden = $("paging").hidden = $("choice").hidden = true;
  }
  const id = ++requestID;
  $("query").value = "";
  $("rows").replaceChildren();
  $("seriesBar").hidden = $("sections").hidden = $("filter").hidden = true;
  text("sheetTitle", "播放列表");
  showStatus("正在读取电脑上的选集…");
  sheet.showModal();
  $("refreshList").disabled = true;
  document.body.classList.add("inSheet");
  try {
    const data = await api(
      "cmd",
      related?.id
        ? {
            ID: v.ID,
            Action: "findSeries",
            Item: related.row.key,
            Origin: related.origin,
          }
        : { ID: v.ID, Action: "playlist" },
      key,
    );
    if (id !== requestID || !sheet.open) return;
    if (
      !data?.source ||
      (related?.id
        ? data.source !== related.row.key
        : v.ID !== selected || current()?.Media !== data.source)
    )
      throw Object.assign(Error("视频已变化，请重新打开"), { code: 409 });
    listData = data;
    $("sections").hidden = false;
    for (const k of ["parts", "season"]) {
      $(k).hidden = !data[k].length;
      text(k, (k === "parts" ? "分 P" : "合集") + " " + data[k].length);
    }
    showGroup(data.season.length ? "season" : "parts");
  } catch (e) {
    if (id === requestID) showStatus(message(e));
  } finally {
    if (id === requestID) $("refreshList").disabled = false;
  }
}
function listPlayer() {
  return collectionContext?.id || selected;
}
function dismissList() {
  if (!collectionContext) return closeList();
  const back = collectionContext;
  collectionContext = null;
  listData = null;
  selection = null;
  ++requestID;
  clearTimeout(timer);
  sheet.close();
  document.body.classList.remove("inSheet");
  $("groupTools").hidden =
    $("sheetTarget").hidden =
    $("seriesBar").hidden =
      true;
  $("choice").hidden = true;
  $("libTools").hidden = false;
  mountList(true);
  if (lib?.data) {
    lib.chosen = false;
    renderLibrary(lib.data);
  }
  requestAnimationFrame(() => window.scrollTo(0, back.scroll));
}
function seriesBar() {
  const group = listData?.[kind] || [],
    on = group.some((r) => r.key === listData.source);
  const show = !!(features.Series && allowedLib("queue") && group.length >= 2);
  $("seriesBar").hidden = !show || !!selection;
  $("groupTools").hidden = !show || !selection;
  $("sheetTarget").hidden = !show;
  if (!show) return;
  const label = accountTarget() ? "稍后再看" : "临时队列";
  $("seriesButton").hidden = !features.Auto || !on;
  $("groupPlay").hidden = !features.Auto;
  const filtered = !!$("query").value.trim();
  text("groupPlus", filtered ? "＋ 匹配" : "＋ 全部");
  $("groupPlus").setAttribute(
    "aria-label",
    (filtered ? "将匹配项" : "全部") + "加入" + label,
  );
  $("groupPlus").title = $("groupPlus").getAttribute("aria-label");
  text("swapDest", label + (allowedLib("watchQueue") ? " ⇄" : ""));
  $("swapDest").disabled = !allowedLib("watchQueue");
  text(
    "seriesLabel",
    selection
      ? "已选 " +
          selection.size +
          " / " +
          group.length +
          " · 移除仅影响所选队列"
      : "连播使用临时队列 · 管理可多选",
  );
  if (selection) {
    const match = collectionMatches(),
      all = match.length && match.every((row) => selection.has(row.key));
    text(
      "selectGroup",
      all ? "取消全选" : $("query").value.trim() ? "选匹配" : "全选",
    );
    $("selectGroup").disabled = !match.length;
  }
  $("minusSel").disabled = $("plusSel").disabled = !selection?.size;
}
$("seriesButton").onclick = () =>
  choose(
    listData[kind].find((x) => x.key === listData.source) || listData[kind][0],
    true,
  );
$("groupPlay").onclick = () => choose(listData[kind][0], true);
$("swapDest").onclick = () => setTarget(!accountTarget(), false);
$("pickRows").onclick = () => {
  selection = new Set();
  seriesBar();
  drawRows();
};
$("endPick").onclick = () => {
  selection = null;
  seriesBar();
  drawRows();
};
function matchesRow(r, i, query) {
  const label = (kind === "parts" ? "P" : "") + (i + 1);
  return (
    !query ||
    (label + " " + (r.section || "") + " " + r.title)
      .toLowerCase()
      .includes(query)
  );
}
function collectionMatches() {
  const query = $("query").value.trim().toLowerCase();
  return listData[kind].filter((r, i) => matchesRow(r, i, query));
}
$("selectGroup").onclick = () => {
  const visible = collectionMatches(),
    remove = visible.every((x) => selection.has(x.key));
  for (const r of visible)
    remove ? selection.delete(r.key) : selection.add(r.key);
  seriesBar();
  drawRows();
};
function showGroup(k) {
  selection = null;
  kind = k;
  $("query").value = "";
  for (const t of ["parts", "season"]) {
    $(t).classList.toggle("current", t === k);
    $(t).setAttribute("aria-pressed", String(t === k));
  }
  text("sheetTitle", kind === "season" ? listData.name : "播放列表");
  $("filter").hidden = listData[k].length <= 6;
  seriesBar();
  drawRows(true);
}
function el(tag, name, t) {
  const e = document.createElement(tag);
  e.className = name;
  if (t !== undefined) e.textContent = t;
  return e;
}
function drawRows(locate = false) {
  if (!listData) return;
  const group = listData[kind],
    query = $("query").value.trim().toLowerCase();
  const fragment = document.createDocumentFragment();
  let lastSection = "",
    active = null,
    count = 0;
  let activeIndex = group.findIndex((r) => r.key === listData.source);
  if (activeIndex < 0 && kind === "season")
    activeIndex = group.findIndex(
      (r) => r.key.split(":")[0] === listData.source.split(":")[0],
    );
  $("locate").hidden = activeIndex < 0;
  group.forEach((r, i) => {
    const number = (kind === "parts" ? "P" : "") + (i + 1);
    if (!matchesRow(r, i, query)) return;
    ++count;
    if (r.section && r.section !== lastSection) {
      fragment.append(el("h3", "sectionName", r.section));
      lastSection = r.section;
    }
    const row = el("button", "episode");
    const picture = el("span", "thumb");
    picture.append(el("span", "placeholder", number));
    if (
      features.Covers &&
      r.image &&
      /^https:\/\/([a-z0-9-]+\.)+(hdslb\.com|biliimg\.com)\/bfs\//i.test(
        r.image,
      )
    ) {
      const img = el("img", "");
      img.loading = "lazy";
      img.decoding = "async";
      img.alt = "";
      img.referrerPolicy = "no-referrer";
      img.onerror = () => {
        img.remove();
      };
      img.src = r.image;
      picture.append(img);
    }
    if (r.seconds > 0) picture.append(el("span", "duration", time(r.seconds)));
    const meta = el("span", "epinfo");
    meta.append(el("span", "epname", r.title));
    const on = i === activeIndex;
    const label = kind === "parts" ? number : "第 " + number + " 集";
    meta.append(
      el(
        "small",
        "",
        label +
          (on ? (collectionContext ? "  ·  所选视频" : "  ·  当前播放") : ""),
      ),
    );
    row.append(picture, meta);
    if (on) {
      row.setAttribute("aria-current", "true");
      active = row;
      const c = el("i", "");
      c.innerHTML = icon("volume");
      row.append(c);
    }
    if (selection) {
      selectButton(row, r, selection, seriesBar);
      fragment.append(row);
      return;
    }
    row.onclick = () => choose(r);
    fragment.append(
      allowedLib("queue") ? withOptions(row, r, "playlist") : row,
    );
  });
  seriesBar();
  showStatus(count ? "" : "没有匹配的集数");
  $("rows").replaceChildren(fragment);
  $("rows").scrollTop = 0;
  if (locate && active)
    requestAnimationFrame(() => {
      if (active.isConnected) active.scrollIntoView({ block: "center" });
    });
}
async function choose(row, startSeries = false) {
  if (selecting || !listData) return;
  const id = listPlayer(),
    source = listData.source;
  if (!collectionContext && source !== current()?.Media) {
    dismissList();
    toast("视频已变化，请重新打开列表");
    return;
  }
  selecting = true;
  const before = requestID;
  $("rows").classList.add("locked");
  try {
    const payload = startSeries
      ? {
          ID: id,
          Action: "seriesStart",
          Origin: kind,
          Item: source,
          Start: row.key,
        }
      : collectionContext
        ? { ID: id, Action: "openItem", Origin: "playlist", Item: row.key }
        : { ID: id, Action: "pick", Source: source, Item: row.key };
    const r = await api("cmd", payload, key);
    if (r?.opened && key) {
      selected = preferred = id;
      if (startSeries) {
        followPlayback(false);
        viewing = "temp";
      }
    }
    if (id === selected && r?.opened && key) {
      if (before === requestID) closeList();
      moving[id] = true;
      poll();
    } else if (id === selected && r?.target && key) {
      track(id, r);
      if (before === requestID) closeList();
      poll();
    }
  } catch (e) {
    if (before === requestID) showStatus(message(e));
  } finally {
    selecting = false;
    $("rows").classList.remove("locked");
  }
}
$("now").onclick = () => openList();
$("now").onkeydown = (e) => {
  if (e.key === "Enter" || e.key === " ") {
    e.preventDefault();
    openList();
  }
};
$("dismiss").onclick = dismissList;
sheet.oncancel = (e) => {
  e.preventDefault();
  dismissList();
};
sheet.onclick = (e) => {
  if (e.target === sheet && e.clientY < sheet.getBoundingClientRect().top)
    dismissList();
};
$("parts").onclick = () => showGroup("parts");
$("season").onclick = () => showGroup("season");
$("locate").onclick = () => {
  $("query").value = "";
  drawRows(true);
};
let timer;
$("query").oninput = () => {
  clearTimeout(timer);
  timer = setTimeout(() => drawRows(false), 110);
};
let startY = null;
const topBar = document.querySelector(".sheetTop");
topBar.addEventListener(
  "touchstart",
  (e) => {
    startY = e.target.closest("input,button") ? null : e.touches[0]?.clientY;
  },
  { passive: true },
);
topBar.addEventListener(
  "touchend",
  (e) => {
    if (startY != null && e.changedTouches[0].clientY - startY > 65)
      dismissList();
    startY = null;
  },
  { passive: true },
);

$("mode").onclick = () => {
  if (!features.Advanced) return;
  closeList();
  rich = !rich;
  localStorage.yaoMode = rich ? "rich" : "simple";
  draw();
};
for (const b of document.querySelectorAll("[data-view]"))
  b.onclick = () => navigate(b.dataset.view);
for (const b of document.querySelectorAll("[data-feed]"))
  b.onclick = () => loadLib(b.dataset.feed);
$("searchBox").onsubmit = (e) => {
  e.preventDefault();
  const q = $("keyword").value.trim();
  if (!q) {
    $("keyword").focus();
    toast("请输入视频关键词");
    return;
  }
  searchTerm = q;
  $("keyword").blur();
  loadLib("search");
};
$("rankArea").onchange = () => loadLib("ranking");
$("foldersBack").onclick = () => loadLib("folders");
// Refresh data, not the WebView. Pairing, downloads and drafts remain intact.
async function refreshCurrent() {
  if (
    !key ||
    selecting ||
    lib?.busy ||
    $("reloadLib").disabled ||
    $("checkBatch").open
  )
    return;
  if (sheet.open) {
    if (!$("refreshList").disabled && !changing && !moving[selected]) {
      const ctx = collectionContext;
      dismissList();
      await openList(ctx);
    }
    return;
  }
  if (place === "media" && route !== "control" && lib) {
    await loadLib(
      lib.type,
      ["watchQueue", "history", "ranking", "updates"].includes(lib.type)
        ? 1
        : lib.page,
      lib.folder,
    );
    return;
  }
  const view = requestID,
    page = place;
  $("reloadLib").disabled = true;
  try {
    await poll();
    if (view !== requestID || page !== place || !key) return;
    if (place === "files" || place === "clips") {
      const refreshed = await transfer.refresh();
      if (view !== requestID) return;
      if (!refreshed) {
        toast(
          refreshed === false ? "刷新失败，请检查连接" : "请检查授权或稍后刷新",
        );
        return;
      }
    }
    if (view !== requestID) return;
    if (place === "media" && route !== "control" && !lib) navigate(route);
    else if (online) toast("已刷新");
    else toast("等待重新连接");
  } finally {
    if (view === requestID) $("reloadLib").disabled = false;
  }
}
$("reloadLib").onclick = $("refreshList").onclick = refreshCurrent;
function flipPage(dir) {
  if (!lib || lib.busy) return;
  if (queuePage(lib.type)) {
    lib.page += dir;
    renderLibrary(lib.data);
    window.scrollTo(0, 0);
  } else loadLib(lib.type, lib.page + dir, lib.folder);
}
$("prevPage").onclick = () => flipPage(-1);
$("nextPage").onclick = () => flipPage(1);
$("clearQ").onclick = async () => {
  if (!confirm("清空临时队列和本次已播记录？不会中断当前视频或改动稍后再看。"))
    return;
  await queueAction("clear");
};
function cancelChoice() {
  $("choices").replaceChildren();
  $("choice").hidden = true;
  $("paging").hidden =
    sheet.open || lib?.type === "recommend" || !(lib?.more || lib?.page > 1);
  if (lib) lib.chosen = false;
}
$("cancelChoice").onclick = cancelChoice;
function applyDestination(btn, account) {
  btn.dataset.kind = account ? "addLater" : "enqueue";
  const label = account ? "稍后再看" : "临时队列";
  btn.textContent = "＋";
  btn.setAttribute("aria-label", "加入" + label);
  btn.title =
    account && !features.LaterWrite ? "请在电脑端开启添加权限" : "加入" + label;
}
function withOptions(row, r, origin) {
  const wrap = el("div", "rowMore"),
    btn = el("button", "options");
  btn.setAttribute("aria-label", "更多操作 · " + r.title);
  btn.innerHTML = icon("more");
  btn.onclick = () => optionsFor(r, origin);
  wrap.append(row);
  if (!queuePage(origin) && allowedLib("queue")) {
    const quick = el("button", "quickAdd");
    quick.dataset.origin = origin;
    applyDestination(quick, accountTarget());
    bindPlus(quick, async (account) => {
      if (origin === "later" && lib?.failed) return toast("请先刷新稍后再看");
      if (account && origin === "later") {
        showStatus("已在稍后再看中");
        return;
      }
      if (account && !features.LaterWrite) {
        showStatus("请先在电脑「队列与播放器」允许添加到稍后再看");
        return;
      }
      await queueAction(account ? "addLater" : "enqueue", r, origin);
    });
    const tools = el("div", "cardActions");
    tools.append(quick, btn);
    wrap.append(tools);
  } else wrap.append(btn);
  return wrap;
}
function optionsFor(r, origin) {
  if (lib?.failed && (queuePage(origin) || origin === "later"))
    return toast("请先刷新列表");
  if (lib) lib.chosen = true;
  $("choice").hidden = false;
  $("paging").hidden = true;
  text("choiceTitle", r.title);
  const box = $("choices");
  box.replaceChildren();
  const add = (label, fn) => {
    const b = el("button", "", label);
    b.onclick = () => {
      cancelChoice();
      fn();
    };
    box.append(b);
  };
  if (origin === "history" && features.Resume) {
    if (canResume(r)) add("继续播放", () => playCard(r, origin, "resumeItem"));
    add("从头播放", () => playCard(r, origin, "restartItem"));
  } else
    add("立即播放", () =>
      origin === "playlist" ? choose(r) : playCard(r, origin),
    );
  if (features.Lists && origin !== "playlist" && allowedLib("queue"))
    add("查看合集 / 分 P", () => openList({ id: lib.id, row: r, origin }));
  if (origin === "queue") {
    if (!playedOnly) {
      add("下移", () => queueAction("moveDown", r, origin));
      add("上移", () => queueAction("moveUp", r, origin));
    }
    add("移除", () => queueAction("removeItem", r, origin));
    if (features.LaterWrite && allowedLib("watchQueue"))
      add("加入稍后再看", () => queueAction("addLater", r, origin));
  } else if (allowedLib("queue")) {
    const account = source()?.QueueMode === "account";
    if (origin !== "watchQueue")
      add(account ? "下一条临时插播" : "下一条播放", () =>
        queueAction("insert", r, origin),
      );
    add("加入临时队列", () => queueAction("enqueue", r, origin));
    if (
      !["later", "watchQueue"].includes(origin) &&
      features.LaterWrite &&
      allowedLib("watchQueue")
    )
      add("加入稍后再看", () => queueAction("addLater", r, origin));
  }
}
async function playCard(r, origin, action) {
  if (selecting || !lib?.id || !allowedLib(origin)) return;
  const watch =
    origin === "watchQueue" || (origin === "later" && allowedLib("watchQueue"));
  if ((watch || queuePage(origin)) && lib.failed)
    return toast("列表尚未核对，请先刷新");
  const id = lib.id;
  if (moving[id]) {
    toast("正在打开视频，请稍候");
    return;
  }
  selecting = true;
  try {
    await api(
      "cmd",
      {
        ID: id,
        Action:
          action ||
          (watch
            ? "playWatch"
            : origin === "queue"
              ? "playQueued"
              : origin === "history" && features.Resume
                ? canResume(r)
                  ? "resumeItem"
                  : "restartItem"
                : "openItem"),
        Item: r.key,
        Origin: origin,
      },
      key,
    );
    if (key) {
      if (watch || origin === "queue") {
        viewing = watch ? "account" : "temp";
        followPlayback(watch);
      }
      selected = id;
      preferred = id;
      moving[id] = true;
      if (!current()) toast("正在电脑浏览器打开视频…");
      closeList();
      draw();
      poll();
    }
  } catch (e) {
    showStatus(message(e));
  } finally {
    selecting = false;
  }
}
async function queueAction(action, r = {}, origin = "queue") {
  if (selecting || !allowedLib("queue")) return;
  const view = requestID;
  selecting = true;
  try {
    const d = await api(
      "cmd",
      {
        ID: origin === "playlist" ? listPlayer() : lib?.id,
        Action: action,
        Item: r.key || "",
        Origin: origin,
      },
      key,
    );
    if (view !== requestID) return;
    if (action === "addLater") {
      if (!d?.verified)
        throw Object.assign(Error("未确认添加结果，请刷新稍后再看"), {
          code: 409,
        });
      showStatus("已同步到 B 站稍后再看");
    } else if (d.duplicate) showStatus("已在临时队列中");
    else if (lib?.type === "queue" && origin === "queue") renderLibrary(d);
    else if (d.inserted) showStatus("已设为下一条临时插播，账号顺序不变");
    else {
      showStatus(
        (action === "insert" ? "已设为下一条" : "已加入临时队列") +
          " · 共 " +
          d.count +
          " 条",
      );
    }
    poll();
  } catch (e) {
    if (view === requestID)
      showStatus(
        action === "addLater" && (!e.code || e.code >= 500)
          ? "添加结果未知，请刷新稍后再看后核对"
          : message(e),
      );
  } finally {
    selecting = false;
  }
}
async function loadLib(type, page = 1, folder = null, command = type) {
  if (!allowedLib(type) || !source() || route === "control") return;
  const sameWatch =
    queuePage(type) && lib?.type === type && lib.id === source().ID;
  if (!sameWatch) {
    folded.clear();
    playedOnly = false;
  }
  if (tempPick) {
    tempPick = null;
    $("removeTools").hidden = true;
  }
  const oldScroll = window.scrollY;
  const oldPage = sameWatch ? lib.page : 1;
  const anchor = sameWatch ? lib.display?.[0]?.key : source().Media;
  startFeed(type);
  if (queuePage(type)) {
    markSource(type === "watchQueue");
    $("tempFilters").hidden = true;
    $("queueActions").hidden = false;
    $("manageQ").hidden = true;
    $("playAll").disabled = true;
    $("useAccount").disabled = $("useLocal").disabled = true;
    text("orderHelp", "正在读取…");
    text("syncHint", type === "watchQueue" ? "正在同步 B 站账号列表…" : "");
  }
  if (page === 1) cursors = [];

  if (changing || moving[source().ID]) {
    navigate("control");
    toast("正在切换视频，请稍候");
    return;
  }
  const id = source().ID,
    view = ++requestID;
  const filter =
    type === "ranking"
      ? $("rankArea").value
      : type === "search"
        ? searchTerm
        : "";
  const priorData =
    lib?.id === id &&
    lib.type === type &&
    lib.filter === filter &&
    lib.folder?.id === folder?.id &&
    (type === "recommend" || sameWatch || lib.page === page)
      ? lib.data
      : null;
  const priorStamp = priorData ? lib?.stamp : null;
  const old = type === "recommend" ? priorData?.rows : null;
  if (type === "recommend") {
    page = batch = (batch % 9999) + 1;
  }
  lib = { id, type, page, folder, filter, busy: true, stamp: priorStamp };
  text("reloadLabel", type === "recommend" ? "换一批" : "刷新");
  $("reloadLib").disabled = true;
  if (type === "search") text("libInfo", "搜索 " + searchTerm);

  $("sections").hidden =
    $("filter").hidden =
    $("choice").hidden =
    $("paging").hidden =
      true;
  $("rows").replaceChildren();
  $("libTools").hidden = false;
  $("foldersBack").hidden = type !== "favorites";
  $("clearQ").hidden = true;
  text("libInfo", "");
  text(
    "sheetTitle",
    folder?.title ||
      {
        updates: "关注动态",
        popular: "热门",
        ranking: "排行榜",
        history: "历史记录",
        folders: "我的收藏夹",
        later: "稍后再看",
        queue: "播放队列",
      }[type],
  );
  showStatus("正在读取…");
  const arg =
    type === "search"
      ? searchTerm
      : type === "ranking"
        ? $("rankArea").value
        : ["history", "updates"].includes(type)
          ? page === 1
            ? folder?.id || ""
            : cursors[page] || ""
          : folder?.id || "";
  if (folder) text("libInfo", folder.title);

  try {
    const d = await api(
      "cmd",
      { ID: id, Action: command, Item: arg, Value: page },
      key,
    );
    if (view !== requestID || !lib || !allowedLib(type)) return;
    if (queuePage(type)) {
      if (type === "watchQueue") {
        lib.stamp = d.synced ? new Date(d.synced * 1000) : new Date();
      }
      const rows = type === "queue" ? queueRows(d.rows || []) : d.rows || [];
      const index = rows.findIndex((r) => r.key === anchor);
      lib.page =
        index >= 0
          ? Math.floor(index / 20) + 1
          : Math.max(1, Math.min(oldPage, Math.ceil(rows.length / 20)));
      const which = type === "watchQueue" ? "account" : "temp";
      viewing = which;
      const currentSource = source();
      if (currentSource && currentSource.ID === id) {
        if (which === "account") {
          currentSource.WatchKnown = true;
          currentSource.WatchCount = d.rows?.length || 0;
        } else currentSource.TempCount = d.rows?.length || 0;
        if ((currentSource.QueueMode || "temp") === which)
          currentSource.Count = d.rows?.length || 0;
        currentSource.QueueRevision = d.revision;
        paintPage();
      }
    }
    if (old?.length) {
      const prior = new Set(old.map((r) => r.key));
      const fresh = d.rows.filter((r) => !prior.has(r.key));
      if (!fresh.length) {
        renderLibrary({ rows: old });
        showStatus("暂时没有新推荐，保留上一批");
        return;
      }
      d.rows = fresh;
    }
    renderLibrary(d);
    if (sameWatch)
      requestAnimationFrame(() => {
        if (view === requestID) window.scrollTo(0, oldScroll);
      });
  } catch (e) {
    if (view === requestID) {
      lib.failed = true;
      // Do not show rows from another category, player or account section.
      const cached =
        priorData &&
        ![401, 403].includes(e.code) &&
        !/登录|账号已|授权|配对|撤销|权限|功能已|已关闭/.test(e.message || "");
      if (queuePage(type)) {
        text("orderHelp", "未完成");
        text("syncHint", "队列未更新，请重试或切回临时队列。");
        markSource(type === "watchQueue");
      }
      if (cached) {
        if (sameWatch) lib.page = oldPage;
        renderLibrary(priorData);
        if (queuePage(type)) $("playAll").disabled = true;
      }
      showStatus(message(e) + (cached ? " · 已保留上次列表" : ""));
    }
  } finally {
    if (view === requestID && lib) {
      lib.busy = false;
      $("useAccount").disabled = $("useLocal").disabled = false;
      $("reloadLib").disabled = false;
    }
  }
}
function renderLibrary(d) {
  const { type } = lib;
  let page = lib.page;
  const rows = d.rows || [],
    folders = d.folders || [];
  lib.rows = rows;
  lib.revision = d.revision;
  lib.data = d;
  lib.more = !!d.more;
  if (["history", "updates"].includes(type)) cursors[page + 1] = d.next;
  const box = $("rows");
  box.replaceChildren();
  box.scrollTop = 0;
  showStatus("");
  text(
    "libInfo",
    type === "queue"
      ? rows.length + " 条 · " + (d.auto ? "自动接播" : "手动播放")
      : type === "folders"
        ? folders.length + " 个收藏夹"
        : type === "history"
          ? features.Resume
            ? "点视频继续播放"
            : "未开启按进度续播"
          : type === "favorites"
            ? lib.folder.title + " · " + (d.total || rows.length) + " 条"
            : type === "popular"
              ? "综合热门 · 第 " + page + " 页"
              : d.total
                ? "共 " + d.total + " 条"
                : "",
  );
  if (!rows.some((r) => r.played)) playedOnly = false;
  $("clearQ").hidden =
    type !== "queue" || playedOnly || (!rows.length && !d.active);
  if (queuePage(type)) {
    const account = type === "watchQueue";
    const played = account ? 0 : rows.filter((r) => r.played).length;
    $("tempFilters").hidden = !played || !!tempPick;
    text("allTemp", "全部 " + rows.length);
    text("playedTemp", "本次已播 " + played);
    $("allTemp").setAttribute("aria-pressed", String(!playedOnly));
    $("playedTemp").setAttribute("aria-pressed", String(playedOnly));
    $("manageQ").hidden = account || playedOnly || !rows.length || !!tempPick;
    $("queueActions").hidden = playedOnly;
    $("playAll").disabled = !rows.length || !features.Auto || !!tempPick;
    $("clearQ").hidden ||= !!tempPick;
    $("removeTools").hidden = !tempPick;

    $("useAccount").textContent =
      "稍后再看" +
      (source()?.QueueActive && source()?.QueueMode === "account" ? " ▶" : "");
    $("useLocal").textContent =
      "临时队列" +
      (source()?.QueueActive && source()?.QueueMode !== "account" ? " ▶" : "");
    markSource(account);
    text(
      "orderHelp",
      features.Auto ? "点任一条，从该条顺播" : "电脑已关闭自动接播",
    );
    text(
      "syncHint",
      account
        ? d.insert
          ? "下一条临时插播 · " + d.insert
          : features.LaterWrite
            ? "按账号顺序播放，播完保留。刷新可同步变动。"
            : "只读 · 可在电脑「队列与播放器」开启添加权限。"
        : playedOnly
          ? "仅记录本次队列。" +
            (features.Auto ? "回看时按原队列顺序接播。" : "")
          : "播过的条目会保留，点按可回看。清空或会话结束后移除。",
    );
    if (playedOnly) text("libInfo", played + " 条 · 按最近播放排序");
    if (account)
      text(
        "libInfo",
        rows.length +
          " 条 · B 站账号" +
          (lib.stamp
            ? " · " +
              lib.stamp.toLocaleTimeString("zh-CN", {
                hour: "2-digit",
                minute: "2-digit",
                hour12: false,
              }) +
              " 同步"
            : ""),
      );
  }
  if (type === "later" && allowedLib("watchQueue"))
    text(
      "libInfo",
      features.Auto
        ? "点播后按稍后再看顺序接播"
        : "上、下一条按稍后再看顺序切换",
    );
  if (type === "updates") text("libInfo", "关注动态 · 最新视频");
  if (type === "recommend")
    text("libInfo", "首页推荐 · " + rows.length + " 条");
  if (type === "search")
    text("libInfo", "“" + searchTerm + "” · 第 " + page + " 页");
  $("paging").hidden = type === "recommend" || !(page > 1 || d.more);
  $("prevPage").disabled = page <= 1;
  $("nextPage").disabled = !d.more;
  text("pageNo", "第 " + page + " 页");
  if (type === "folders") {
    for (const f of folders) {
      const b = el("button", "folder"),
        ic = el("i", "");
      ic.innerHTML = icon("favorites");
      b.append(ic, el("span", "", f.title), el("small", "", String(f.count)));
      b.onclick = () => loadLib("favorites", 1, f);
      box.append(b);
    }
    if (!folders.length) showStatus("此账号暂无自建收藏夹");
    return;
  }
  const visible = type === "queue" ? queueRows(rows) : rows;
  if (queuePage(type)) {
    page = lib.page = Math.max(
      1,
      Math.min(page, Math.ceil(visible.length / 20)),
    );
    lib.more = visible.length > page * 20;
    $("paging").hidden = !(page > 1 || lib.more);
    $("prevPage").disabled = page <= 1;
    $("nextPage").disabled = !lib.more;
    text(
      "pageNo",
      "第 " +
        page +
        " / " +
        Math.max(1, Math.ceil(visible.length / 20)) +
        " 页",
    );
  }
  const displayRows = queuePage(type)
    ? visible.slice((page - 1) * 20, page * 20)
    : rows;
  lib.display = displayRows;
  if (tempPick) paintRemove();
  displayRows.forEach((r, i) => {
    if (type === "queue" && r.group && !tempPick && !playedOnly) {
      if (displayRows[i - 1]?.group !== r.group)
        box.append(groupHeader(r, rows));
      if (folded.has(r.group)) return;
    }
    const b = el("button", "episode");
    const pic = el("span", "thumb");
    pic.append(el("span", "placeholder", String((page - 1) * 20 + i + 1)));
    if (
      features.Covers &&
      /^https:\/\/([a-z0-9-]+\.)+(hdslb\.com|biliimg\.com)\/bfs\//i.test(
        r.image,
      )
    ) {
      const im = el("img", "");
      im.alt = "";
      im.loading = "lazy";
      im.referrerPolicy = "no-referrer";
      im.onerror = () => im.remove();
      im.src = r.image;
      pic.append(im);
    }
    if (r.seconds > 0) pic.append(el("span", "duration", time(r.seconds)));
    if (r.rank)
      pic.append(el("span", r.rank <= 3 ? "rankNum lead" : "rankNum", r.rank));
    if (type === "history" && r.seconds && (r.done || r.progress)) {
      const line = el("span", "watched");
      line.style.width =
        (r.done ? 100 : Math.min(100, (100 * r.progress) / r.seconds)) + "%";
      pic.append(line);
    }
    const meta = el("span", "epinfo");
    meta.append(
      el("span", "epname", r.title),
      el(
        "small",
        "",
        type === "queue"
          ? [
              r.key === d.current ? "当前" : r.played ? "已播" : "",
              r.key === d.next ? "下一条" : "",
              "第 " + (rows.indexOf(r) + 1) + " 条",
              r.author,
            ]
              .filter(Boolean)
              .join(" · ")
          : r.author || "哔哩哔哩",
      ),
    );
    if (type === "history") {
      const label = r.done
        ? "已看完"
        : r.progress
          ? "看到 " + time(r.progress)
          : "未记录进度";
      meta.append(
        el(
          "small",
          "resumeLabel",
          [r.page > 1 ? "P" + r.page : "", label, dateLabel(r.viewed)]
            .filter(Boolean)
            .join(" · "),
        ),
      );
      if (r.part && r.title !== r.part && r.page > 1)
        meta.querySelector(".epname").textContent =
          "P" + r.page + " · " + r.part + "｜" + r.title;
    } else if (r.views)
      meta.querySelector("small").textContent +=
        " · " + formatCount(r.views) + " 播放";
    if (r.published) {
      const dt = new Date(r.published * 1000);
      const hour = dt.toLocaleTimeString("zh-CN", {
        hour: "2-digit",
        minute: "2-digit",
        hour12: false,
      });
      meta.append(el("small", "dateMeta", dateLabel(r.published) + " " + hour));
    }
    const activeKey =
      type === "queue"
        ? d.current
        : type === "watchQueue"
          ? d.active
            ? source()?.Media
            : ""
          : source()?.Media;
    if (r.key === activeKey) b.setAttribute("aria-current", "true");
    b.append(pic, meta);
    if (type === "queue" && tempPick) {
      selectButton(b, r, tempPick, paintRemove);
      box.append(b);
      return;
    }
    b.onclick = () => playCard(r, type);
    box.append(
      allowedLib("queue") || (type === "history" && features.Resume)
        ? withOptions(b, r, type)
        : b,
    );
  });
  if (!rows.length)
    showStatus(
      type === "watchQueue"
        ? "稍后再看暂无可播放的视频。"
        : type === "queue"
          ? "队列为空。在收藏夹、稍后再看或分集列表中点「＋」添加视频。"
          : type === "updates"
            ? d.more
              ? "这页没有可播放的普通视频，可继续翻页。"
              : "暂时没有更多可播放的视频。"
            : type === "search"
              ? "没有找到匹配的视频，请换个关键词"
              : "本页暂无可播放的普通视频",
    );
}

// Holding + changes only this action. Capture the target at press time.
function bindPlus(btn, run) {
  let down,
    ignore = 0;
  const launch = async (account) => {
    if (selecting || btn.disabled) return;
    btn.disabled = true;
    try {
      await run(account);
    } catch (e) {
      showStatus(message(e));
    } finally {
      btn.disabled = false;
    }
  };
  btn.oncontextmenu = (e) => e.preventDefault();
  btn.onpointerdown = (e) => {
    if (!e.isPrimary || e.button !== 0) return;
    ignore = 0;
    down = {
      x: e.clientX,
      y: e.clientY,
      start: performance.now(),
      account: !!accountTarget(),
    };
  };
  btn.onpointermove = (e) => {
    if (down && Math.hypot(e.clientX - down.x, e.clientY - down.y) > 12) {
      down = null;
      ignore = performance.now() + 1000;
    }
  };
  btn.onpointercancel = btn.onpointerleave = () => {
    down = null;
  };
  btn.onpointerup = () => {
    if (
      down &&
      performance.now() - down.start >= 500 &&
      allowedLib("watchQueue")
    ) {
      ignore = performance.now() + 1000;
      launch(!down.account);
    }
    down = null;
  };
  btn.onclick = (e) => {
    if (e.detail && performance.now() < ignore) return;
    launch(!!accountTarget());
  };
}
function selectButton(b, r, set, on) {
  const check = el("span", "tick");
  check.setAttribute("aria-hidden", "true");
  b.append(check);
  function paint() {
    const on = set.has(r.key);
    b.setAttribute("aria-pressed", String(on));
    b.classList.toggle("picked", on);
    check.textContent = on ? "✓" : "";
  }
  paint();
  b.onclick = () => {
    if (selecting) return;
    set.has(r.key) ? set.delete(r.key) : set.add(r.key);
    paint();
    on();
  };
}
function filterTemp(played) {
  if (lib?.type !== "queue" || !lib.data || lib.busy || tempPick || selecting)
    return;
  playedOnly = played;
  const index = played
    ? 0
    : queueRows(lib.rows).findIndex((r) => r.key === lib.data.current);
  lib.page = Math.floor(Math.max(0, index) / 20) + 1;
  renderLibrary(lib.data);
  window.scrollTo(0, 0);
}
$("allTemp").onclick = () => filterTemp(false);
$("playedTemp").onclick = () => filterTemp(true);
function queueRows(rows) {
  if (playedOnly)
    return rows.filter((r) => r.played).sort((a, b) => b.played - a.played);
  if (!folded.size || tempPick) return rows;
  const seen = new Set();
  return rows.filter((r) => {
    if (!folded.has(r.group)) return true;
    if (seen.has(r.group)) return false;
    seen.add(r.group);
    return true;
  });
}
function groupHeader(row, rows) {
  const section = el("div", "queueGroup"),
    group = row.group,
    items = rows.filter((x) => x.group === group);
  const toggle = el("button", ""),
    remove = el("button", "plain", "整组移除");
  toggle.setAttribute("aria-expanded", String(!folded.has(group)));
  toggle.append(
    el("span", "", folded.has(group) ? "▸" : "▾"),
    el("strong", "", row.groupName || "合集"),
    el("span", "", items.length + " 条"),
  );
  toggle.onclick = () => {
    folded.has(group) ? folded.delete(group) : folded.add(group);
    renderLibrary(lib.data);
  };
  remove.onclick = () =>
    review({
      ID: lib.id,
      rows: items,
      revision: lib.revision,
      drop: true,
      scope: "移除这一批的所有条目，含已播项。单独加入的同名视频会保留。",
    });
  section.append(toggle, remove);
  return section;
}
function paintRemove() {
  const all = lib?.display?.every((x) => tempPick?.has(x.key));
  text("selectPage", all ? "取消本页" : "全选本页");
  text(
    "removeSel",
    "移除所选" + (tempPick?.size ? " (" + tempPick.size + ")" : ""),
  );
  $("removeSel").disabled = !tempPick?.size;
}
$("manageQ").onclick = () => {
  tempPick = new Set();
  folded.clear();
  renderLibrary(lib.data);
};
$("finishSel").onclick = () => {
  tempPick = null;
  renderLibrary(lib.data);
  poll();
};
$("selectPage").onclick = () => {
  const all = lib.display.every((x) => tempPick.has(x.key));
  for (const x of lib.display)
    all ? tempPick.delete(x.key) : tempPick.add(x.key);
  renderLibrary(lib.data);
};
$("removeSel").onclick = () =>
  review({
    ID: lib.id,
    rows: lib.rows.filter((r) => tempPick.has(r.key)),
    revision: lib.revision,
    drop: true,
    scope: "只移除勾选的条目及其已播记录，当前视频继续播放。",
  });
bindPlus($("groupPlus"), (account) => startCollection(false, account));
$("plusSel").onclick = () => startCollection(false, accountTarget());
$("minusSel").onclick = () => startCollection(true, accountTarget());
async function startCollection(drop, account) {
  if (!listData || selecting || !allowedLib("queue")) return;
  const ID = listPlayer(),
    rows = selection
      ? listData[kind].filter((r) => selection.has(r.key))
      : collectionMatches();
  if (!rows.length) {
    showStatus("没有可加入的项目");
    return;
  }
  const request = {
    ID,
    Origin: kind,
    Item: listData.source,
    Keys: rows.map((r) => r.key),
  };
  if (account) {
    if (drop ? !features.LaterDelete : !features.LaterWrite) {
      showStatus(
        "请在电脑「队列与播放器」中允许" +
          (drop ? "从稍后再看移除" : "添加到稍后再看"),
      );
      return;
    }
    return review({ ID, rows, drop, account, request });
  }
  if (drop)
    return review({
      ID,
      rows,
      drop,
      request,
      scope:
        "按合集匹配全部条目，含已播和单独加入的同一集。当前播放和 B 站账号不受影响。",
    });
  const before = requestID;
  selecting = true;
  try {
    const r = await api("cmd", { ...request, Action: "groupAdd" }, key);
    if (before === requestID)
      showStatus("临时队列新增 " + r.added + " 条，跳过 " + r.skipped + " 条");
    poll();
  } catch (e) {
    if (before === requestID) showStatus(message(e));
  } finally {
    selecting = false;
  }
}

// Never infer write success from a click. Only server-verified changes count.
async function review({
  ID,
  rows,
  drop,
  account = false,
  revision,
  request,
  scope,
}) {
  if (!rows.length || selecting || !key) return;
  const dialog = $("checkBatch"),
    ok = $("okBatch"),
    stop = $("abortBatch"),
    progress = $("batchProgress"),
    names = $("checkNames");
  if (dialog.open) return;
  const owner = key,
    version = requestID;
  const call = (Action, fields = {}) =>
    api("cmd", { ID, Action, ...fields }, owner);
  let ticket,
    aborted = false,
    writing = false,
    done = 0,
    closed = false;
  const stillHere = () => !closed && key === owner && version === requestID;
  function cancelTicket() {
    if (ticket && key === owner)
      call("cancelBatch", { Ticket: ticket }).catch(() => {});
    ticket = null;
  }
  function finish() {
    if (closed) return;
    closed = true;
    cancelTicket();
    selecting = false;
    dialog.close();
    if (
      writing &&
      version === requestID &&
      !sheet.open &&
      lib?.type === "queue" &&
      key === owner
    ) {
      tempPick = null;
      loadLib("queue", lib.page);
    }
    poll();
  }
  stop.onclick = () => {
    aborted = true;
    if (writing) {
      stop.disabled = true;
      text("batchStatus", "停止后续操作，等待当前请求返回…");
    } else finish();
  };
  dialog.oncancel = (e) => {
    e.preventDefault();
    stop.click();
  };
  dialog.classList.toggle("danger", drop);
  text(
    "batchScope",
    account ? "B 站账号  /  稍后再看" : "当前播放器  /  临时队列",
  );
  text("checkTitle", "正在核对范围…");
  text(
    "checkDetails",
    scope ||
      (drop
        ? "将同步移除账号中匹配的稿件，含此前单独加入的稿件。分 P 按整稿计算。"
        : "将同步到 B 站其他设备。分 P 按整稿计算，跳过已有稿件。"),
  );
  names.replaceChildren();
  names.hidden = true;
  text("batchStatus", "");
  text("abortBatch", "取消");
  stop.disabled = false;
  ok.hidden = true;
  ok.disabled = true;
  ok.onclick = null;
  progress.hidden = true;
  progress.value = 0;
  selecting = true;
  dialog.showModal();
  function settled(title, details) {
    text("checkTitle", title);
    text("batchStatus", details);
    writing = false;
    ok.hidden = true;
    stop.disabled = false;
    text("abortBatch", "关闭");
    cancelTicket();
    poll();
  }
  try {
    if (account) {
      const plan = await call("previewBatch", {
        ...request,
        Mode: drop ? "drop" : "add",
      });
      ticket = plan.ticket;
      if (!stillHere()) {
        cancelTicket();
        return finish();
      }
      const byBV = new Map(rows.map((r) => [r.key.split(":")[0], r]));
      rows = plan.keys.map((k) => {
        const r = byBV.get(k.split(":")[0]);
        if (!r)
          throw Object.assign(Error("核对失败，请重开合集"), { code: 409 });
        return { ...r, key: k };
      });
      text(
        "batchStatus",
        "选中 " +
          plan.total +
          " 个不同稿件 · 跳过 " +
          (plan.total - rows.length) +
          " 个",
      );
    } else if (request) {
      const q = await call("queue"),
        wanted = new Set(request.Keys);
      if (!stillHere()) return finish();
      revision = q.revision;
      rows = (q.rows || []).filter((x) => wanted.has(x.key));
    }
    const n = rows.length;
    if (!n)
      return settled(
        drop ? "没有可移除的项目" : "稿件已全部加入",
        "未作任何更改。",
      );
    text(
      "checkTitle",
      (drop ? "移除 " : "加入 ") +
        n +
        (account ? " 个稿件？" : " 个队列条目？"),
    );
    const list = document.createDocumentFragment();
    for (const row of rows) {
      const li = el("li", "", row.title);
      if (account) li.append(el("small", "", row.key.split(":")[0]));
      list.append(li);
    }
    names.append(list);
    names.hidden = false;
    names.scrollTop = 0;
    progress.max = n;
    ok.hidden = false;
    ok.disabled = false;
    text("okBatch", drop ? "确认移除" : "确认加入");
    ok.onclick = async () => {
      if (writing || closed) return;
      if (!stillHere()) return finish();
      writing = true;
      ok.disabled = true;
      ok.hidden = true;
      stop.disabled = !account;
      text("abortBatch", account ? "停止后续" : "正在移除…");
      progress.hidden = !account;
      try {
        if (!account) {
          const r = await call("removeMany", {
            Keys: rows.map((r) => r.key),
            Revision: revision,
          });
          finish();
          if (sheet.open) showStatus("已从临时队列移除 " + r.removed + " 条");
          else toast("已移除 " + r.removed + " 条");
          return;
        }
        for (const row of rows) {
          if (aborted || !stillHere()) break;
          text(
            "batchStatus",
            "已核对 " + done + " / " + n + " · 正在" + (drop ? "移除" : "加入"),
          );
          const r = await call("batchStep", { Ticket: ticket, Item: row.key });
          if (!r?.verified)
            throw Object.assign(Error("未收到账号回读"), { code: 409 });
          progress.value = ++done;
          if (done < n && !aborted)
            await new Promise((resolve) => setTimeout(resolve, 1050));
        }
        settled(
          done === n
            ? "已同步 " + done + " 个稿件"
            : "已停止 · 已核对 " + done + " / " + n,
          done === n
            ? "已逐条回读稍后再看。"
            : "已完成的操作会保留。再次提交会重新核对剩余项。",
        );
      } catch (e) {
        settled(
          account ? "已暂停 · 已核对 " + done + " / " + n : "未完成移除",
          message(e) + (account ? "。请刷新核对，已完成项不会回滚。" : ""),
        );
      }
    };
  } catch (e) {
    if (!closed) settled("未能核对范围", message(e));
  }
}
