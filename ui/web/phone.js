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
  watchQueue: "Later",
};

const allowedLib = (k) => enhanced() && !!features[permission[k]];
const queuePage = (type) => type === "watchQueue";
const canAdd = () => allowedLib("watchQueue") && features.LaterWrite;
const canRemove = () => allowedLib("watchQueue") && features.ManageLater;
let collectionContext = null,
  selection = null,
  watchPick = null,
  revealed = null,
  gesture = null,
  lastDeleteTap = null,
  swallowTap = false;
$("playAll").onclick = () => {
  if (
    !queuePage(lib?.type) ||
    !lib.rows?.length ||
    lib.busy ||
    lib.failed ||
    $("watchQuery").value.trim() ||
    selecting ||
    watchPick
  )
    return;
  playCard(lib.rows[0], "watchQueue");
};
const feeds = {
  control: [],
  discover: ["recommend", "popular", "ranking", "search"],
  mine: ["history", "folders", "updates"],
  queue: ["watchQueue"],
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
  text("liveTitle", "媒体遥控");
  text("liveState", enhanced() ? "发现视频 · 播放与选集" : "播放、音量与全屏");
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
  $("sideQueue").hidden = !allowedLib("watchQueue");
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

  $("queueBtn").hidden = !allowedLib("watchQueue");
  const src = source(),
    count = src?.WatchKnown ? src.WatchCount : src?.WatchTotal;
  text("queueName", count || "");
  $("queueName").hidden = !count || !allowedLib("watchQueue");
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
    { discover: "发现", mine: "我的", queue: "稍后再看" }[page],
  );
  $("queueControls").hidden = true;
  $("rankArea").hidden = true;
  const types = feeds[page].filter(allowedLib);
  for (const b of document.querySelectorAll("[data-feed]"))
    b.hidden = !types.includes(b.dataset.feed);

  activeSource = source()?.ID || "";
  const missing = !activeSource;
  $("retrySource").hidden = !missing || !types.length;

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
              ? "尚未连接浏览器扩展。请保持电脑浏览器运行，并在「媒体设置」导出、重新加载 3.1.5 扩展。"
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
    loadLib("watchQueue");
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
// Keep the last rendered frame during a hand-off. Commands still use the live tab.
const stepping = new Set();
let paintedId = "",
  followTimer,
  pollAgain = false;
const inTransition = (id) =>
  !!id && (stepping.has(id) || changing?.id === id || !!moving[id]);
function markTransition() {
  const busy = inTransition(selected || "system");
  $("now").setAttribute("aria-busy", String(busy));
  for (const b of document.querySelectorAll(
    "#transport [data-act=prev],#transport [data-act=next]",
  ))
    b.disabled = busy;
}
function syncNow() {
  if (working) pollAgain = true;
  else poll();
}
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
  paintedId = "";
  stepping.clear();
  clearTimeout(followTimer);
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
  markTransition();
  if (
    inTransition(selected) &&
    !current()?.Ready &&
    paintedId === selected &&
    route === "control"
  )
    return;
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

  const queued = !!v?.NativeWatch && allowedLib("watchQueue");
  $("transport").hidden = $("toggle").hidden = !web && !features.System;
  paintedId = v?.ID || "";
  const cover = $("cover");
  const url =
    features.Covers &&
    /^https:\/\/([a-z0-9-]+\.)+(hdslb\.com|biliimg\.com)\/bfs\//i.test(v?.Cover)
      ? v.Cover
      : "";
  if ((cover.dataset.src || "") !== url) {
    cover.dataset.src = url;
    cover.hidden = true;
    if (url) {
      cover.onload = () => {
        if (cover.dataset.src === url) cover.hidden = false;
      };
      cover.onerror = () => {
        cover.hidden = true;
      };
      cover.src = url;
    } else cover.removeAttribute("src");
  }
  if (
    queuePage(lib?.type) &&
    !sheet.open &&
    !watchPick &&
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
      "watchQueue",
      lib.page,
      null,
      source().WatchKnown ? "watchView" : "watchQueue",
    );
  }
  $("transport").classList.toggle("sys", !web);
  for (const b of document.querySelectorAll("[data-act]")) {
    if (["next", "prev"].includes(b.dataset.act)) {
      b.hidden = !features.PrevNext || (web && !bili);
      const previous = b.dataset.act === "prev";
      const label = queued
        ? previous
          ? "稍后再看上一条"
          : "稍后再看下一条"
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
  $("part").hidden = !subtitle;
  text("part", subtitle);
  if (
    !collectionContext &&
    !selecting &&
    !inTransition(selected) &&
    $("sheet").open &&
    listData &&
    v?.Media !== listData.source
  ) {
    closeList();
    toast("视频已变化，请重新打开列表");
  }
  text(
    "site",
    web
      ? (queued
          ? "稍后再看" +
            (v.WatchIndex && v.WatchTotal
              ? " " + v.WatchIndex + "/" + v.WatchTotal
              : "")
          : v.Site) +
          " · " +
          (v.Paused ? "已暂停" : "播放中")
      : "Windows",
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
  const pollEpoch = nativeApp ? powerEpoch : 0;
  working = true;
  try {
    const d = await api("state", {}, key);
    if (key !== before) return;
    if (JSON.stringify(features) !== JSON.stringify(d.features)) {
      if (sheet.open || route !== "control") closeList();
      paintedId = "";
      features = d.features;
    }
    myDevice = d.self;
    text(
      "channelName",
      (nativeApp ? "App · " : "Web · ") + d.self.ID.slice(-4).toUpperCase(),
    );
    if (nativeApp && pollEpoch === powerEpoch) syncPower(d.shutdown);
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
    if ((stepping.has(selected) || moving[selected]) && !current()) {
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
      ...(enhanced()
        ? standbyTabs.map((x, i) => [
            "新建 B 站播放页" + (standbyTabs.length > 1 ? " " + (i + 1) : ""),
            x.ID,
          ])
        : []),
      ...(features.System ? [["Windows 系统媒体键", "system"]] : []),
    ];
    $("playerChoice").hidden = list.length <= 1;
    if (target.dataset.list !== JSON.stringify(list)) {
      target.replaceChildren(...list.map(([t, id]) => new Option(t, id)));
      target.dataset.list = JSON.stringify(list);
    }
    target.value =
      preferred ||
      selected ||
      (features.System ? "system" : list[0]?.[1] || "");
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
      if (nativeApp && pollEpoch === powerEpoch) nativeOffline();
    }
  } finally {
    working = false;
    markTransition();
    clearTimeout(followTimer);
    if (pollAgain) {
      pollAgain = false;
      queueMicrotask(poll);
    } else if (online && key && !document.hidden && inTransition(selected)) {
      followTimer = setTimeout(poll, 240);
    }
  }
}
async function send(Action, Value = 0) {
  if (!online) {
    toast("等待重新连接");
    return;
  }
  const step = ["prev", "next"].includes(Action);
  const ID = selected || "system";
  if (step && inTransition(ID)) return;
  if (step) {
    stepping.add(ID);
    markTransition();
  }
  const full = Action === "fullscreen";
  if (full) {
    $("full").disabled = true;
    if (changing) changing.full = false;
  }
  try {
    const result = await api("cmd", { ID, Action, Value }, key);
    if (
      step &&
      key &&
      (!selected || selected === ID) &&
      (result?.opened || (current()?.NativeWatch && !result?.target))
    ) {
      selected = preferred = ID;
      moving[ID] = true;
    }
    if (result?.target && ID === selected) track(ID, result);
    if (ID !== "system") syncNow();
  } catch (e) {
    if (!(step && e.code === 409 && e.message === "正在切换视频，请稍候"))
      toast(message(e));
    if (e.code === 401) nativeApp ? appRevoked() : clearKey();
  } finally {
    if (step) {
      stepping.delete(ID);
      markTransition();
    }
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
$("remote").onclick = (e) => {
  const b = e.target.closest("button[data-act]");
  if (b) send(b.dataset.act, Number(b.dataset.n || 0));
};
target.onchange = () => {
  changing = null;
  closeList();

  const idle = standbyTabs.find((t) => t.ID === target.value);
  if (idle) {
    preferred = idle.ID;
    navigate("discover");
    toast("选择视频后将在电脑新建播放页");
    return;
  }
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
  markTransition();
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
      syncNow();
    }
  }
}
const sheet = $("sheet");
function closeList() {
  resetSwipe();
  collectionContext = null;
  selection = null;

  watchPick = null;
  $("watchQuery").value = "";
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
    !s.startsWith("正在") &&
    $("listStatus").getBoundingClientRect().bottom < 70
  )
    toast(s);
}
async function openList(related = null) {
  if (!features.Lists || selecting) return;
  if (inTransition(related?.id || selected)) return;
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
    show = group.length >= 2;
  const canManage = features.Series && (canAdd() || canRemove());
  $("seriesBar").hidden = !show || !!selection;
  $("groupTools").hidden = !selection;
  $("sheetTarget").hidden = !show;
  if (!show) return;
  text("groupPlay", kind === "parts" ? "从 P1 播放" : "播放合集");
  $("groupPlus").hidden = !canManage || !canAdd();
  $("pickRows").hidden = !canManage;
  $("plusSel").hidden = !canAdd();
  $("minusSel").hidden = !canRemove();
  text("groupPlus", $("query").value.trim() ? "＋ 匹配项" : "＋ 稍后再看");
  text(
    "seriesLabel",
    selection
      ? "稍后再看 · 已选 " + selection.size + " 项，分 P 按整稿操作"
      : "连播顺序由电脑上的 B 站播放器控制",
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

$("groupPlay").onclick = () => choose(listData[kind][0]);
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
    fragment.append(canAdd() ? withOptions(row, r, "playlist") : row);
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
async function choose(row) {
  if (selecting || !listData) return;
  const id = listPlayer(),
    source = listData.source;
  if (inTransition(id)) return;
  if (!collectionContext && source !== current()?.Media) {
    dismissList();
    toast("视频已变化，请重新打开列表");
    return;
  }
  selecting = true;
  const before = requestID;
  $("rows").classList.add("locked");
  try {
    const payload =
      collectionContext || (current()?.NativeWatch && enhanced())
        ? { ID: id, Action: "openItem", Origin: "playlist", Item: row.key }
        : { ID: id, Action: "pick", Source: source, Item: row.key };
    const r = await api("cmd", payload, key);
    if (r?.opened && key) {
      selected = preferred = id;
    }
    if (id === selected && r?.opened && key) {
      if (before === requestID) closeList();
      moving[id] = true;
      markTransition();
      syncNow();
    } else if (id === selected && r?.target && key) {
      track(id, r);
      if (before === requestID) closeList();
      syncNow();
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
    if (watchPick) {
      toast("请先取消多选再刷新，避免丢失选择");
      return;
    }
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
    else if (!online) toast("等待重新连接");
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
function cancelChoice() {
  $("choices").replaceChildren();
  $("choice").hidden = true;
  $("paging").hidden =
    sheet.open || lib?.type === "recommend" || !(lib?.more || lib?.page > 1);
  if (lib) lib.chosen = false;
}
$("cancelChoice").onclick = cancelChoice;
function withOptions(row, r, origin) {
  const wrap = el("div", "rowMore"),
    btn = el("button", "options");
  btn.setAttribute("aria-label", "更多操作 · " + r.title);
  btn.innerHTML = icon("more");
  btn.onclick = () => optionsFor(r, origin);
  wrap.append(row);

  if (!queuePage(origin) && canAdd()) {
    const quick = el("button", "quickAdd", "＋");
    quick.dataset.kind = "addLater";
    quick.setAttribute("aria-label", "加入稍后再看");
    quick.title = "加入稍后再看";
    quick.onclick = async () => {
      if (selecting || quick.disabled) return;
      quick.disabled = true;
      quick.setAttribute("aria-busy", "true");
      if (await addWatch(r, origin)) {
        quick.textContent = "✓";
        quick.title = "已加入稍后再看";
        quick.setAttribute("aria-label", quick.title);
      } else quick.disabled = false;
      quick.removeAttribute("aria-busy");
    };
    const tools = el("div", "cardActions");
    tools.append(quick, btn);
    wrap.append(tools);
  } else wrap.append(btn);
  if (queuePage(origin) && canRemove() && !lib.failed) return swipeRow(wrap, r);
  return wrap;
}
function optionsFor(r, origin) {
  if (lib?.failed && queuePage(origin)) return toast("请先刷新列表");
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

  if (features.Lists && origin !== "playlist")
    add("查看合集 / 分 P", () => openList({ id: lib.id, row: r, origin }));
  if (queuePage(origin) && canRemove())
    add("从稍后再看移除", () => removeWatch([r]));
}
async function playCard(r, origin, action) {
  if (selecting || !lib?.id || !allowedLib(origin)) return;
  const watch = queuePage(origin);
  if (watch && lib.failed) return toast("列表尚未核对，请先刷新");
  const id = lib.id;
  if (inTransition(id)) return;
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
      selected = id;
      preferred = id;
      moving[id] = true;
      closeList();
      draw();
      syncNow();
    }
  } catch (e) {
    showStatus(message(e));
  } finally {
    selecting = false;
  }
}

async function addWatch(r, origin) {
  if (selecting || !canAdd()) return false;
  const view = requestID;
  selecting = true;
  try {
    const d = await api(
      "cmd",
      {
        ID: origin === "playlist" ? listPlayer() : lib?.id,
        Action: "addLater",
        Item: r.key,
        Origin: origin,
      },
      key,
    );
    if (view !== requestID) return false;
    if (!d?.verified)
      throw Object.assign(
        Error("添加结果尚未确认，请稍后查看列表，勿重复提交"),
        { code: 409 },
      );
    syncNow();
    return true;
  } catch (e) {
    if (view === requestID) (sheet.open ? showStatus : toast)(message(e));
    return false;
  } finally {
    selecting = false;
  }
}
async function loadLib(type, page = 1, folder = null, command = type) {
  if (!allowedLib(type) || !source() || route === "control") return;
  const sameWatch =
    queuePage(type) && lib?.type === type && lib.id === source().ID;

  if (!sameWatch) $("watchQuery").value = "";
  watchPick = null;
  $("removeTools").hidden = true;
  const oldScroll = window.scrollY;
  const oldPage = sameWatch ? lib.page : 1;
  const anchor = sameWatch ? lib.display?.[0]?.key : source().Media;
  resetSwipe();
  startFeed(type);

  if (queuePage(type)) {
    $("queueActions").hidden = false;
    $("manageQ").hidden = true;
    $("playAll").hidden = !!$("watchQuery").value.trim();
    $("playAll").disabled = true;
    $("watchQuery").disabled = true;
    text("syncHint", "正在同步 B 站列表…");
  }
  if (page === 1) cursors = [];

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
        watchQueue: "稍后再看",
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
      const rows = watchFilter(d.rows || []);
      const index = rows.findIndex(
        (r) => anchor && r.key.split(":")[0] === anchor.split(":")[0],
      );
      lib.page = index >= 0 ? Math.floor(index / 20) + 1 : oldPage;
      watchMetadata(d);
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

      if (queuePage(type)) text("syncHint", "未能同步，请刷新后再试");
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
      $("reloadLib").disabled = false;
    }
  }
}
function watchMetadata(d) {
  lib.stamp = d.synced ? new Date(d.synced * 1000) : new Date();
  const currentSource = source();
  if (currentSource?.ID === lib.id) {
    currentSource.WatchKnown = true;
    currentSource.WatchCount = d.rows?.length || 0;
    currentSource.QueueRevision = d.revision;
    paintPage();
  }
}
function renderLibrary(d) {
  resetSwipe();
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
    type === "folders"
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

  const visible = queuePage(type) ? watchFilter(rows) : rows;
  if (queuePage(type)) {
    $("manageQ").hidden =
      !!watchPick || !rows.length || !canRemove() || !!lib.failed;
    $("watchQuery").disabled = !!lib.failed || !rows.length;
    const filtering = !!$("watchQuery").value.trim();
    $("playAll").hidden = filtering;
    $("playAll").disabled = !rows.length || !!watchPick || !!lib.failed;
    $("queueActions").hidden = !!watchPick;
    $("removeTools").hidden = !watchPick;
    const stamp = lib.stamp?.toLocaleTimeString("zh-CN", {
      hour: "2-digit",
      minute: "2-digit",
      hour12: false,
    });
    text(
      "syncHint",
      lib.failed
        ? "列表未同步，请刷新后再试"
        : filtering && !watchPick
          ? "筛选只影响显示，点播后仍按 B 站列表播放"
          : canRemove()
            ? ""
            : "可在电脑「播放与稍后再看」中开启移除权限",
    );
    text(
      "libInfo",
      ($("watchQuery").value.trim() ? "匹配 " + visible.length + " / " : "") +
        rows.length +
        " 条" +
        (stamp ? " · " + stamp + " 同步" : ""),
    );
  }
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
  if (watchPick) paintRemove();
  displayRows.forEach((r, i) => {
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
      el("small", "", r.author || "哔哩哔哩"),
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
      queuePage(type) && !source()?.NativeWatch ? "" : source()?.Media;
    if (
      r.key === activeKey ||
      (type === "watchQueue" &&
        activeKey &&
        r.key.split(":")[0] === activeKey.split(":")[0])
    )
      b.setAttribute("aria-current", "true");
    b.append(pic, meta);
    if (queuePage(type) && watchPick) {
      selectButton(b, r, watchPick, paintRemove);
      box.append(b);
      return;
    }
    b.onclick = () => playCard(r, type);
    box.append(
      features.Lists ||
        (queuePage(type) ? canRemove() : canAdd()) ||
        (type === "history" && features.Resume)
        ? withOptions(b, r, type)
        : b,
    );
  });

  if (rows.length && !visible.length)
    showStatus("没有匹配的稿件，请换个关键词");
  if (!rows.length)
    showStatus(
      type === "watchQueue"
        ? "稍后再看暂无可播放的视频。"
        : type === "updates"
          ? d.more
            ? "这页没有可播放的普通视频，可继续翻页。"
            : "暂时没有更多可播放的视频。"
          : type === "search"
            ? "没有找到匹配的视频，请换个关键词"
            : "本页暂无可播放的普通视频",
    );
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

function watchFilter(rows) {
  const q = $("watchQuery").value.trim().toLowerCase();
  return !q
    ? rows
    : rows.filter((r) =>
        [r.title, r.author, r.key.split(":")[0]].some((v) =>
          v?.toLowerCase().includes(q),
        ),
      );
}
$("watchQuery").oninput = () => {
  if (!queuePage(lib?.type) || !lib.data || lib.busy || lib.failed || selecting)
    return;
  cancelChoice();
  lib.page = 1;
  renderLibrary(lib.data);
};
function paintRemove() {
  const all =
    lib.display.length && lib.display.every((r) => watchPick.has(r.key));
  text("selectPage", all ? "取消本页" : "全选本页");
  $("selectPage").disabled = !lib.display.length;
  text(
    "removeSel",
    watchPick.size ? "移除 (" + watchPick.size + ")" : "移除所选",
  );
  $("removeSel").disabled = !watchPick.size || !canRemove();
}
function canManage() {
  return (
    queuePage(lib?.type) &&
    lib.data &&
    !lib.failed &&
    !lib.busy &&
    !selecting &&
    !watchPick &&
    !sheet.open &&
    canRemove() &&
    lib.id === source()?.ID
  );
}
function enterSelection(first) {
  if (!canManage()) return;
  cancelChoice();
  watchPick = new Set(first ? [first.key] : []);
  renderLibrary(lib.data);
}
$("manageQ").onclick = () => enterSelection();

// A drag only exposes an action. Only a separate click can modify the account.
function swipeRow(wrap, row) {
  const item = el("div", "swipeItem"),
    del = el("button", "deleteOne", "删除");
  item._watchRow = row;
  del.setAttribute("aria-label", "从稍后再看删除 · " + row.title);
  del.disabled = true;
  del.onclick = () => deleteOne(item, del);
  item.append(wrap, del);
  return item;
}
function closeSwipe() {
  if (!revealed) return false;
  const item = revealed;
  revealed = null;
  item.classList.remove("revealed");
  item.querySelector(".deleteOne").disabled = true;
  return true;
}
function resetSwipe() {
  if (gesture) {
    clearTimeout(gesture.timer);
    gesture.item.classList.remove("dragging");
    gesture.item.style.removeProperty("--shift");
    gesture = null;
  }
  return closeSwipe();
}
// Long presses rebuild the list. A synthetic click after release may target
// the newly created checkbox, so consume it until the next real pointer down.
document.addEventListener(
  "click",
  (e) => {
    if (!e.detail || !e.target.closest("#rows")) return;
    // A quick second tap can land on the next video's play/more button.
    const repeat =
      lastDeleteTap &&
      performance.now() - lastDeleteTap.time < 380 &&
      Math.hypot(lastDeleteTap.x - e.clientX, lastDeleteTap.y - e.clientY) < 26;
    if (swallowTap || repeat) {
      e.preventDefault();
      e.stopImmediatePropagation();
      swallowTap = false;
    } else if (e.target.closest(".deleteOne")) {
      lastDeleteTap = { x: e.clientX, y: e.clientY, time: performance.now() };
    }
  },
  true,
);
document.addEventListener(
  "pointerdown",
  (e) => {
    swallowTap = false;
    if (gesture || !e.isPrimary || e.button !== 0) {
      if (gesture) {
        resetSwipe();
        swallowTap = true;
      }
      return;
    }
    const item = e.target.closest(".swipeItem");
    if (revealed && revealed !== item) {
      closeSwipe();
      if (item) swallowTap = true;
    }
    if (!item || !canManage() || e.target.closest(".options")) return;
    const g = (gesture = {
      item,
      id: e.pointerId,
      x: e.clientX,
      y: e.clientY,
      open: item === revealed,
      action: e.target.closest(".deleteOne"),
    });
    if (!g.open)
      g.timer = setTimeout(() => {
        if (
          gesture !== g ||
          !item.isConnected ||
          document.hidden ||
          !canManage()
        )
          return;
        swallowTap = true;
        resetSwipe();
        enterSelection(item._watchRow);
      }, 480);
  },
  true,
);
document.addEventListener(
  "pointermove",
  (e) => {
    const g = gesture;
    if (!g || g.id !== e.pointerId) return;
    const dx = e.clientX - g.x,
      dy = e.clientY - g.y;
    if (!g.dragging) {
      if (Math.hypot(dx, dy) < 9) return;
      clearTimeout(g.timer);
      swallowTap = true;
      if (Math.abs(dx) <= Math.abs(dy) * 1.3 || (!g.open && dx > 0)) {
        resetSwipe();
        return;
      }
      g.dragging = true;
      g.item.classList.add("dragging");
      if (
        g.item.hasPointerCapture(e.pointerId) === false &&
        g.item.isConnected
      ) {
        try {
          g.item.setPointerCapture(e.pointerId);
        } catch {}
      }
    }
    const x = Math.min(0, Math.max(-80, dx - (g.open ? 80 : 0)));
    g.item.style.setProperty("--shift", x + "px");
  },
  true,
);
document.addEventListener(
  "pointerup",
  (e) => {
    const g = gesture;
    if (!g || e.pointerId !== g.id) return;
    const open = g.dragging && e.clientX - g.x < (g.open ? 36 : -36);
    if (
      !g.dragging &&
      g.open &&
      g.action &&
      e.target.closest(".deleteOne") === g.action
    ) {
      gesture = null;
      // Some mobile browsers suppress the generated click after a horizontal drag.
      // Require a separate tap starting AND ending on the already exposed button.
      if (e.pointerType === "touch") {
        swallowTap = true;
        if (
          document.elementFromPoint(e.clientX, e.clientY) === g.action &&
          Math.hypot(g.x - e.clientX, g.y - e.clientY) < 9
        ) {
          lastDeleteTap = {
            x: e.clientX,
            y: e.clientY,
            time: performance.now(),
          };
          deleteOne(g.item, g.action);
        }
      }
      return;
    }
    if (g.open || g.dragging) swallowTap = true;
    resetSwipe();
    if (open && g.item.isConnected && canManage()) {
      revealed = g.item;
      revealed.classList.add("revealed");
      revealed.querySelector(".deleteOne").disabled = false;
    }
  },
  true,
);
document.addEventListener("pointercancel", resetSwipe, true);
window.addEventListener("scroll", resetSwipe, { passive: true });
window.addEventListener("blur", resetSwipe);
document.addEventListener("visibilitychange", resetSwipe);
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") resetSwipe();
});
$("rows").addEventListener("contextmenu", (e) => {
  if (e.target.closest(".swipeItem") || (swallowTap && watchPick))
    e.preventDefault();
});

function afterRemoval(ID, snapshot) {
  watchPick = null;
  if (
    lib.id === ID &&
    source()?.ID === ID &&
    Array.isArray(snapshot?.rows) &&
    !(lib.revision > snapshot.revision)
  ) {
    watchMetadata(snapshot);
    renderLibrary(snapshot);
  } else loadLib("watchQueue", lib.page);
}
// Use exactly the same scoped, expiring desktop ticket as a confirmed batch.
// The one-item shortcut never widens its scope or replays a timed-out write.
async function deleteOne(item, button) {
  if (
    revealed !== item ||
    !item.isConnected ||
    !key ||
    !canManage() ||
    button.disabled
  )
    return;
  const row = item._watchRow,
    ID = lib.id,
    version = requestID,
    owner = key,
    revision = lib.revision;
  if (!lib.display.includes(row)) return;
  const active = () =>
    key === owner &&
    requestID === version &&
    lib?.id === ID &&
    source()?.ID === ID &&
    canRemove();
  button.disabled = true;
  button.setAttribute("aria-busy", "true");
  selecting = true;
  let ticket;
  try {
    const plan = await api(
      "cmd",
      {
        ID,
        Action: "previewBatch",
        Mode: "drop",
        Origin: "watchQueue",
        Keys: [row.key],
        Revision: revision,
      },
      owner,
    );
    ticket = plan?.ticket;
    if (!active() || !item.isConnected) return;
    if (
      !ticket ||
      plan.total !== 1 ||
      plan.keys?.length !== 1 ||
      plan.keys[0] !== row.key ||
      lib.revision !== revision ||
      source()?.QueueRevision > revision
    )
      throw Object.assign(Error("列表已变化，未删除该视频"), { code: 409 });
    const result = await api(
      "cmd",
      { ID, Action: "batchStep", Ticket: ticket, Item: row.key },
      owner,
    );
    if (!result?.verified)
      throw Object.assign(
        Error("删除结果尚未确认，请稍后查看列表，勿重复提交"),
        { code: 409 },
      );
    ticket = null;
    if (active()) afterRemoval(ID, result.watch);
  } catch (e) {
    if (active()) toast(message(e));
  } finally {
    if (ticket && key === owner)
      api("cmd", { ID, Action: "cancelBatch", Ticket: ticket }, owner).catch(
        () => {},
      );
    button.removeAttribute("aria-busy");
    resetSwipe();
    selecting = false;
    syncNow();
  }
}
$("finishSel").onclick = () => {
  watchPick = null;
  renderLibrary(lib.data);
};
$("selectPage").onclick = () => {
  const all = lib.display.every((r) => watchPick.has(r.key));
  for (const r of lib.display)
    all ? watchPick.delete(r.key) : watchPick.add(r.key);
  renderLibrary(lib.data);
};
$("removeSel").onclick = () =>
  removeWatch(lib.rows.filter((r) => watchPick.has(r.key)));
function removeWatch(rows) {
  if (
    !canRemove() ||
    !queuePage(lib?.type) ||
    lib.failed ||
    lib.busy ||
    !rows.length
  )
    return;
  review({
    ID: lib.id,
    rows,
    drop: true,
    scope: "将从 B 站账号的稍后再看移除下列稿件，其他设备也会同步。",
    request: {
      Origin: "watchQueue",
      Keys: rows.map((r) => r.key),
      Revision: lib.revision,
    },
  });
}
$("groupPlus").onclick = $("plusSel").onclick = () => startCollection(false);
$("minusSel").onclick = () => startCollection(true);
function startCollection(drop) {
  if (
    !listData ||
    selecting ||
    !features.Series ||
    (drop ? !canRemove() : !canAdd())
  )
    return;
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

  review({ ID, rows, drop, request });
}
async function review({ ID, rows, drop, request, scope }) {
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
    attempted = false,
    writing = false,
    done = 0,
    closed = false;
  const stillHere = () => !closed && key === owner && version === requestID;
  function cancelTicket() {
    if (ticket && key === owner)
      call("cancelBatch", { Ticket: ticket }).catch(() => {});
    ticket = null;
  }
  function finish(snapshot = null) {
    if (closed) return;
    closed = true;
    cancelTicket();
    selecting = false;
    dialog.close();

    if (
      attempted &&
      version === requestID &&
      queuePage(lib?.type) &&
      key === owner &&
      !sheet.open
    ) {
      afterRemoval(ID, snapshot);
    }
    syncNow();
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
  text("batchScope", "B 站账号  /  稍后再看");
  text("checkTitle", drop ? "移出稍后再看？" : "加入稍后再看？");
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
      if (!r) throw Object.assign(Error("核对失败，请刷新列表"), { code: 409 });
      return { ...r, key: k };
    });
    const n = rows.length;
    const skipped = plan.total - n;
    text(
      "batchStatus",
      skipped ? "选中 " + plan.total + " 个稿件 · 跳过 " + skipped + " 个" : "",
    );
    if (!n)
      return settled(
        drop ? "没有可移除的项目" : "稿件已全部加入",
        "未作任何更改。",
      );
    text("checkTitle", (drop ? "移除 " : "加入 ") + n + " 个稿件？");
    const list = document.createDocumentFragment();
    for (const row of rows) {
      const li = el("li", "", row.title);
      li.append(el("small", "", row.key.split(":")[0]));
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
      attempted = true;
      writing = true;
      ok.disabled = true;
      ok.hidden = n > 1;
      stop.disabled = n === 1;
      if (n > 1) text("abortBatch", "停止后续");
      else text("okBatch", drop ? "移除中" : "加入中");
      progress.hidden = n === 1;
      try {
        for (const row of rows) {
          if (aborted || !stillHere()) break;
          if (n > 1)
            text(
              "batchStatus",
              (drop ? "移除 " : "加入 ") + (done + 1) + " / " + n,
            );
          const r = await call("batchStep", { Ticket: ticket, Item: row.key });
          if (!r?.verified)
            throw Object.assign(
              Error("结果尚未确认，请稍后查看列表，勿重复提交"),
              { code: 409 },
            );
          progress.value = ++done;
          if (done === n) {
            ticket = null;
            return finish(r.watch);
          }
          const wait = Number.isInteger(r.waitMs)
            ? Math.max(0, Math.min(1050, r.waitMs))
            : 1050;
          if (wait && !aborted)
            await new Promise((resolve) => setTimeout(resolve, wait));
        }
        settled(
          "已停止 · 已核对 " + done + " / " + n,
          "已完成的操作会保留。再次提交会重新核对剩余项。",
        );
      } catch (e) {
        settled("已暂停 · 已核对 " + done + " / " + n, message(e));
      }
    };
  } catch (e) {
    if (!closed) settled("未能核对范围", message(e));
  }
}
