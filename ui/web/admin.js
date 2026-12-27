const paneInfo = {
  connect: ["连接设备", "选择电脑网卡，开启连接后用手机扫码配对。"],
  media: ["媒体设置", "为手机选择可用的播放功能和内容来源。"],
  transfer: ["文件互传", "选择 App 或 Web 连接，分别授权文件和剪贴板。"],
  control: ["电脑控制", "勾选手机可以执行的操作。开机与解锁需要单独配对。"],
  app: ["应用设置", "设置开机自启动和托盘行为。"],
};
function switchPane(id) {
  if (!Object.hasOwn(paneInfo, id)) id = "connect";
  for (const name of Object.keys(paneInfo))
    $("pane-" + name).hidden = id !== name;
  for (const b of document.querySelectorAll("[data-panel]"))
    b.setAttribute("aria-pressed", String(b.dataset.panel === id));
  $("heading").textContent = paneInfo[id][0];
  $("subhead").textContent = paneInfo[id][1];
  if (id === "transfer") transfer.refresh();
  if (id === "app") getStart();
  if (id === "control") refreshAddon();
  window.scrollTo(0, 0);
}
for (const b of document.querySelectorAll("[data-panel],[data-goto]"))
  b.onclick = () => {
    location.hash = b.dataset.panel || b.dataset.goto;
  };
window.addEventListener("hashchange", () => {
  switchPane(location.hash.slice(1));
  if (data.pending && location.hash === "#connect" && !tabWeb)
    $("approval").scrollIntoView({ block: "center" });
  checkPairAlert();
});
let confirmingStartup = false;
let currentEngine = {}, openingAddon = false, readingAddon = false, readGeneration = 0;
const loginButton = op => document.querySelector('[data-task="' + op + '"]');
function showEngine(info) {
  currentEngine = info;
  const s = info.State, enabled = !!info.Enabled, absent = s === "absent";
  const installed = s === "running" || s === "stopped", patch = installed && info.NeedsUpdate;
  const ready = s === "running" && !patch;
  const paired = installed && (enabled || info.Pairing === "paired");
  const pending = installed && !paired && info.Pairing === "pending";
  const legacy = installed && !paired && !pending && info.Pairing !== "unpaired";
  const nic = $("loginNic"), choices = Array.isArray(info.Networks) ? info.Networks : [];
  if (nic.dataset.items !== JSON.stringify(choices)) {
    const prior = nic.value || data.ip;
    nic.replaceChildren(...choices.map(n => new Option(n, n.split(" ")[0])));
    if (choices.some(n => n.split(" ")[0] === prior)) nic.value = prior;
    nic.dataset.items = JSON.stringify(choices);
  }
  $("wireChoice").hidden = choices.length < 2 || !(absent || (ready && (paired || pending)));
  nic.disabled = openingAddon;
  const state = { absent: "未安装", running: "已安装", stopped: "已停止",
    changing: "正在更改", unavailable: "仅支持 Windows" }[s] || "无法读取组件状态";
  $("addonStatus").textContent = patch ? "有可用更新" :
      absent && !nic.value ? "安装前请连接家庭有线网络" : state;
  $("retryEngine").hidden = s !== "unknown";
  loginButton("install").hidden = !absent;
  loginButton("update").hidden = !patch && s !== "stopped";
  loginButton("update").textContent = patch ? "更新组件" : "启动组件";
  loginButton("uninstall").hidden = !installed;
  $("pairState").textContent = !installed ? (absent ? "请先安装组件" : "暂不可用") :
    paired ? (!nic.value && ready ? "已配对 · 更换手机需连接有线网络" : "已配对") :
    pending ? "请在手机上完成验证" : legacy ? "请确认原有配对" : "未配对";
  const pair = loginButton("pair"), renew = loginButton("renew");
  pair.hidden = paired;
  pair.textContent = pending ? "继续配对" : legacy ? "确认配对" : "配对手机";
  pair.className = ready ? "primary" : "secondary";
  renew.hidden = !(paired || pending);
  for (const b of $("loginPanel").querySelectorAll("[data-task]")) {
    b.disabled = openingAddon || b.hidden || (b === pair && !ready) ||
      (b === renew && !ready) || (["install", "renew"].includes(b.dataset.task) && !nic.value);
  }
  const toggle = $("allowLogin");
  toggle.checked = installed && enabled;
  toggle.disabled = openingAddon || !installed || (!enabled && (!paired || !ready));
  $("loginHint").textContent = enabled && installed ? "关闭后会清除登录凭据，保留配对" :
    !paired ? "配对后可启用" : "启用时需在本机验证 Windows 密码";
}
async function refreshAddon(force = false) {
  if (openingAddon || stopped || (!force && (readingAddon || document.hidden || $("pane-control").hidden))) return;
  const generation = ++readGeneration;
  readingAddon = true;
  try {
    const info = await api("unlockStatus");
    if (generation === readGeneration) showEngine(info);
  } catch (_) {
    if (generation === readGeneration) showEngine({State:"unknown"});
  } finally {
    if (generation === readGeneration) readingAddon = false;
  }
}
async function runLoginAction(op) {
  if (openingAddon || stopped) return;
  const ip = op === "install" || op === "renew" ? $("loginNic").value : "";
  if ((op === "install" || op === "renew") && !ip) return;
  ++readGeneration; // Discard any in-flight read from before Windows confirmation.
  openingAddon = true;
  $("loginError").hidden = true;
  showEngine(currentEngine);
  try {
    await api("unlockAction", {Action:op, IP:ip});
  } catch (e) {
    // Cancelling a native prompt simply restores the actual settings.
    if (!(e.code && /^已取消/.test(e.message))) {
      $("loginError").textContent = e.code ? e.message : "未收到操作结果，请确认组件状态。";
      $("loginError").hidden = false;
    }
  } finally {
    openingAddon = false;
    await refreshAddon(true);
  }
}
for (const button of $("loginPanel").querySelectorAll("[data-task]"))
  button.onclick = () => {
    if (!button.disabled && !button.hidden) runLoginAction(button.dataset.task);
  };
$("allowLogin").onchange = () => {
  const enable = $("allowLogin").checked;
  $("allowLogin").checked = !!currentEngine.Enabled;
  if (!$("allowLogin").disabled) runLoginAction(enable ? "enable" : "disable");
};
$("retryEngine").onclick = () => refreshAddon(true);
window.addEventListener("focus", () => refreshAddon());
document.addEventListener("visibilitychange", () => refreshAddon());
setInterval(refreshAddon, 5000);
async function getStart() {
  if (confirmingStartup) return;
  try {
    const on = await api("startup");
    $("toggleStart").textContent = on ? "已开启 · 关闭" : "开启";
    $("toggleStart").classList.toggle("chosen", on);
    $("toggleStart").disabled = false;
  } catch (e) {
    $("toggleStart").textContent = "不可用";
    $("toggleStart").disabled = true;
  }
}
$("toggleStart").onclick = async () => {
  if (confirmingStartup) return;
  confirmingStartup = true;
  $("toggleStart").disabled = true;
  $("toggleStart").textContent = "等待确认";
  $("startupPending").hidden = false;
  try {
    await api("startupToggle");
  } catch (e) {
    toast(message(e));
  } finally {
    confirmingStartup = false;
    $("startupPending").hidden = true;
    await getStart();
  }
};
$("restartApp").onclick = async () => {
  if (!confirm("重启 YaoLink 并清空 Web 配对及临时分享？已保存的文件会保留。"))
    return;
  try {
    await api("restart");
    stopped = true;
    document.querySelector("main").textContent =
      "YaoLink 正在重启，请使用新打开的管理页。";
  } catch (e) {
    toast(message(e));
  }
};
// A pending pairing should remain discoverable without switching the page
// or approving anything on the user's behalf.
function checkPairAlert() {
  if (stopped || !$("approval")) return;
  const area = $("approval").getBoundingClientRect();
  $("pairAlert").hidden =
    !data.pending ||
    (area.height > 0 && area.top >= 0 && area.bottom <= innerHeight);
}
$("pairAlert").onclick = () => {
  if (!data.pending || stopped) return;
  tabWeb = false;
  if (location.hash !== "#connect") location.hash = "connect";
  switchPane("connect");
  render(data);
  requestAnimationFrame(() =>
    $("approval").scrollIntoView({ block: "center" }),
  );
};
window.addEventListener("scroll", checkPairAlert, { passive: true });
window.addEventListener("resize", checkPairAlert);
let tabWeb = false;
$("appMode").onclick = () => {
  tabWeb = false;
  render(data);
};
$("webMode").onclick = () => {
  tabWeb = true;
  render(data);
};
$("invite").onclick = $("refreshAppCode").onclick = () => update("invite");
// Encode at 8 physical pixels per module, then pick a whole number of device pixels for display.
function sizeAppQR() {
  const img = $("appQR");
  const limit = Math.min(265, $("appScan").clientWidth);
  if (!limit || !img.naturalWidth) return;
  const modules = img.naturalWidth / 8;
  const dpr = window.devicePixelRatio || 1;
  const dots = Math.max(1, Math.floor((limit * dpr) / modules));
  img.style.width = Math.min(limit, (dots * modules) / dpr) + "px";
}
$("appQR").onload = sizeAppQR;
new ResizeObserver(sizeAppQR).observe($("appScan"));
for (const id of ["approve", "reject"])
  $(id).onclick = () => update(id, { ID: data.verify });
for (const id of ["autoLAN", "compat", "browserAtLogin"])
  $(id).onchange = () => {
    const on = $(id).checked;
    if (
      on &&
      (id === "compat" || (id === "autoLAN" && data.web)) &&
      !confirm(
        "Web 兼容模式使用明文 HTTP，开启后将与加密 App 同时监听。请只在可信网络使用。继续？",
      )
    ) {
      $(id).checked = false;
      return;
    }
    if (
      !on &&
      id === "compat" &&
      !confirm("关闭 Web 将断开浏览器手机会话和下载码。App 仍可使用。继续？")
    ) {
      $(id).checked = true;
      return;
    }
    $(id).disabled = true;
    update(id, { Enabled: on });
  };
let data = {},
  stopped = false,
  busy = false;
function powerGrants(dev) {
  const grants = document.createElement("div");
  grants.className = "controlGrants";
  for (const [key, field, title, prompt] of [
    ["allowSession", "Session", "锁定与睡眠", "在验证后锁定电脑或让电脑睡眠？也允许在桌面已解锁时请求亮屏。"],
    ["allowShutdown", "Power", "远程关机", "在验证后立即或 30 秒后关闭电脑？定时关机在手机离线后仍会执行。"],
  ]) {
    const box = document.createElement("label");
    const check = document.createElement("input");
    check.type = "checkbox";
    check.checked = !!dev[field];
    check.dataset.grant = field;
    check.setAttribute("aria-label", (dev.Name || "Android 手机") + " " + dev.ID.slice(-4) + " " + title);
    box.className = "allowPower";
    check.onchange = () => {
      if (check.checked && !confirm("允许「" + (dev.Name || "Android 手机") + "」" + prompt)) {
        check.checked = false;
        return;
      }
      check.disabled = true;
      $("controlDevices").dataset.list = "";
      update(key, { ID: dev.ID, Enabled: check.checked });
    };
    box.append(check, title);
    grants.append(box);
  }
  return grants;
}
function controlRows(devices, shut) {
  const target = $("controlDevices");
  $("ctrlCountdown").hidden = shut.phase !== "waiting";
  $("ctrlCountdownNote").textContent = (shut.device || "手机") + " 请求关机 · " + shut.left + " 秒";
  $("ctrlCancel").onclick = () => update("cancelShutdown", {ID:shut.id});
  const apps = devices.filter(d => d.App);
  if (target.dataset.list === JSON.stringify(apps)) return;
  target.dataset.list = JSON.stringify(apps);
  target.replaceChildren();
  $("noPhones").hidden = apps.length > 0;
  for (const d of apps) {
    const row = document.createElement("div"), title = document.createElement("div"),
          sub = document.createElement("small"), logo = document.createElement("i");
    row.className = "controlDevice";
    logo.innerHTML = icon("phone");
    title.textContent = d.Name || "Android 手机";
    sub.textContent = (d.inactive ? "未连接" : "已连接") + " · " + d.ID.slice(-4).toUpperCase();
    title.append(sub);
    row.append(logo, title, powerGrants(d));
    target.append(row);
  }
}
function render(d) {
  const changed =
    data.ip !== d.ip || JSON.stringify(data.nets) !== JSON.stringify(d.nets);
  data = d;
  $("path").textContent = d.extError || d.extPath || "";
  if (!saving) showSettings(d.features);
  transfer.desktop(d, () => update());
  if (changed) {
    const old = $("nets").value;
    $("nets").replaceChildren(
      ...d.nets.map((n) => new Option(n.Name + "  ·  " + n.IP, n.IP)),
    );
    if (d.ip) $("nets").value = d.ip;
    else if (d.nets.some((n) => n.IP === d.savedIP))
      $("nets").value = d.savedIP;
    else if (d.nets.some((n) => n.IP === old)) $("nets").value = old;
    if (!d.nets.length) $("nets").add(new Option("未检测到私有 IPv4 网卡", ""));
  }
  $("nets").disabled = !!d.ip;
  $("start").disabled = !d.nets.length && !d.ip;
  $("start").textContent = d.ip ? "停止连接" : "开启连接";
  $("status").textContent = d.ip ? "已开启局域网连接" : "尚未开启";
  $("status").classList.toggle("on", !!d.ip);
  $("linked").textContent = d.ready
    ? "3.1.5 · 已连接"
    : d.online
      ? "请更新扩展"
      : "未连接";
  $("bridgeInfo").textContent = d.ready
    ? d.count
      ? "已连接 · " + d.count + " 个播放器"
      : d.features.Standby && d.features.Advanced
        ? "扩展已就绪 · 可从手机直接点播"
        : "扩展已就绪 · 等待视频页面"
    : d.online
      ? "检测到旧版扩展，请重新导出并加载 3.1.5。"
      : "浏览器尚未连接。使用 B 站控制前，请安装或启用 3.1.5 扩展。";
  $("linked").classList.toggle("on", d.ready);
  $("autoLAN").checked = d.auto;
  $("autoLAN").disabled = !d.auto && (!d.ip || !d.canAuto);
  $("browserAtLogin").checked = !!d.launch;
  $("browserAtLogin").disabled = false;
  $("compat").checked = d.web;
  $("compat").disabled = false;
  $("tip").textContent =
    d.notice ||
    (!d.ip
      ? "请选择手机所在的家庭网络。开启连接后可记住网卡。"
      : d.web
        ? "App 加密通信 · Web 使用明文 HTTP，仅限可信网络。"
        : "仅开放 App 加密连接。Web 手机访问和下载码已关闭。");
  $("waiting").hidden = !!d.ip;
  if (!d.web || d.webActive === false) tabWeb = false;
  $("webMode").disabled = !d.web || d.webActive === false;
  $("connectModes").hidden = !d.ip;
  $("appMode").setAttribute("aria-pressed", String(!tabWeb));
  $("webMode").setAttribute("aria-pressed", String(tabWeb));
  $("active").hidden = !d.ip || !tabWeb;
  $("appConnect").hidden = !d.ip || tabWeb;
  $("appOffer").hidden = !!(d.appQR || d.pending);
  $("appScan").hidden = !d.appQR;
  $("approval").hidden = !d.pending;
  if (d.appQR && $("appQR").src !== d.appQR) $("appQR").src = d.appQR;
  $("life").textContent = (d.appTTL || 0) + " 秒后过期";
  $("appName").textContent = d.pending || "";
  $("verify").textContent = (d.verify || "").toUpperCase();
  requestAnimationFrame(checkPairAlert);
  if (d.ip) {
    $("addr").textContent = "http://" + d.ip + ":" + d.port + "/";
    $("qr").hidden = !d.qr;
    if (d.qr && $("qr").src !== d.qr) $("qr").src = d.qr;
    $("code").textContent = d.code
      ? d.code.slice(0, 4) + " " + d.code.slice(4)
      : "已锁定";
    $("ttl").textContent = d.code
      ? Math.floor(d.ttl / 60) + " 分 " + (d.ttl % 60) + " 秒后更新"
      : "请更换配对码";
  }
  const shut = d.shutdown || {};
  const devices = [
    ...d.devices,
    ...(d.offline || []).map((x) => ({ ...x, inactive: true })),
  ];
  controlRows(devices,shut);
  $("number").textContent = devices.length + " 项";
  const ips = d.devices.map((item) => item.IP).filter(Boolean);
  $("sharedIP").hidden = new Set(ips).size === ips.length;
  if ($("devices").dataset.list !== JSON.stringify(devices)) {
    $("devices").dataset.list = JSON.stringify(devices);
    $("devices").replaceChildren();
    if (!devices.length) $("devices").textContent = "暂无已配对的手机";
    devices.forEach((dev) => {
      const row = document.createElement("div");
      row.className = "line apart";
      const info = document.createElement("div"),
        detail = document.createElement("small");
      const channel = document.createElement("b");
      channel.className = dev.App ? "where secureChannel" : "where webChannel";
      channel.textContent = dev.App ? "App" : "Web";
      info.append(channel, dev.App ? dev.Name || "Android 手机" : "手机浏览器");
      detail.textContent =
        (dev.App ? "长期配对 · " : "临时配对 · ") +
        (dev.inactive ? "未连接" : dev.IP) +
        " · " +
        dev.ID.slice(-4).toUpperCase();
      info.append(detail);
      row.append(info);
      const b = document.createElement("button");
      b.textContent = "移除";
      b.className = "plain";
      b.onclick = () => {
        if (
          confirm(
            "移除 " +
              channel.textContent +
              " · " +
              dev.ID.slice(-4).toUpperCase() +
              " 及其权限？" + (dev.App ? "如需撤销指纹登录，请在「电脑控制」中单独关闭。" : ""),
          )
        )
          update("remove", { ID: dev.ID });
      };
      row.append(b);
      $("devices").append(row);
    });
  }
}
async function update(path = "status", body = {}) {
  if (stopped) return;
  if (busy) {
    if (path !== "status") setTimeout(() => update(path, body), 180);
    return;
  }
  busy = true;
  try {
    render(await api(path, body));
  } catch (e) {
    $("status").textContent = "连接失败";
    $("status").classList.remove("on");
    toast(e.code ? e.message : "服务已断开，请重新打开YaoLink");
  } finally {
    busy = false;
  }
}
$("start").onclick = () => {
  if (
    !data.ip ||
    !data.auto ||
    confirm("停止遥控和互传将关闭自动恢复。独立的登录服务不受影响。仍要继续？")
  )
    update("start", { IP: data.ip ? "" : $("nets").value });
};
$("rotate").onclick = () => update("rotate");
$("exp").onclick = async () => {
  try {
    $("path").textContent = await api("export");
  } catch (e) {
    toast(message(e));
  }
};
$("quit").onclick = async () => {
  if (!confirm("退出 YaoLink 并断开遥控和互传？暂存内容将清除。独立安装的登录服务不受影响。"))
    return;
  stopped = true;
  try {
    await api("quit");
    document.querySelector("main").textContent =
      "YaoLink已退出，可以关闭此页。";
  } catch (e) {
    stopped = false;
    toast(message(e));
  }
};
const groups = [
  [
    "内容来源",
    {
      Advanced: "允许手机切换多功能版",
      Standby: "无视频时允许手机点播",
      Search: "视频搜索",
      Recommend: "首页推荐与换一批",
      Popular: "综合热门",
      Ranking: "排行榜",
      History: "历史记录",
      Resume: "按历史进度续播",
      Favorites: "我的收藏夹",
      Later: "稍后再看",
      Updates: "关注动态 · 视频",
    },
  ],
  [
    "播放与稍后再看",
    {
      LaterWrite: "添加到 B 站稍后再看",
      ManageLater: "从稍后再看移除（单条和批量）",
      Lists: "分 P 与合集选集",
      Series: "合集与分 P 批量管理",
      Covers: "视频缩略图",
      Fullscreen: "原生全屏",
      Restore: "切换后恢复全屏",
    },
  ],
  [
    "通用控制",
    {
      PrevNext: "上一集与下一集",
      Danmu: "弹幕开关",
      Rate: "播放倍速",
      Seek: "进度与快进快退",
      Volume: "音量和静音",
      System: "Windows 系统媒体键",
    },
  ],
  ["局域网互传", { Files: "文件互传", Clipboard: "剪贴板互传" }],
];
let saving = false;
const checks = {};
for (const [title, items] of groups) {
  const box = document.createElement("section");
  const head = document.createElement("h3");
  head.textContent = title;
  box.append(head);
  for (const [k, label] of Object.entries(items)) {
    const row = document.createElement("label");
    const c = document.createElement("input");
    c.type = "checkbox";
    c.id = "allow" + k;
    c.disabled = true;
    checks[k] = c;
    row.append(label, c);
    box.append(row);
    c.onchange = () => saveFeatures({ ...data.features, [k]: c.checked });
  }
  if (items.Files) {
    head.remove();
    $("moduleSettings").append(box);
  } else {
    const b = document.createElement("button");
    b.textContent = title;
    b.onclick = () => {
      for (const x of $("settings").children) x.hidden = x !== box;
      for (const x of $("prefNav").children)
        x.setAttribute("aria-pressed", String(x === b));
    };
    $("prefNav").append(b);
    $("settings").append(box);
  }
}
$("prefNav").firstElementChild.click();
switchPane(location.hash.slice(1));
function showSettings(f) {
  if (!f) return;
  for (const [k, c] of Object.entries(checks)) {
    c.checked = !!f[k];
    c.disabled =
      saving ||
      ([
        "Standby",
        "Search",
        "Recommend",
        "Favorites",
        "Updates",
        "Later",
        "Popular",
        "Ranking",
        "History",
        "Resume",
      ].includes(k) &&
        !f.Advanced) ||
      (k === "Resume" && !f.History) ||
      (["LaterWrite", "ManageLater"].includes(k) && !(f.Advanced && f.Later)) ||
      (k === "Series" && !(f.Lists && f.Advanced)) ||
      (k === "Restore" && !f.Fullscreen);
  }
  $("simpleSet").disabled = $("proSet").disabled = saving;
}
async function saveFeatures(f) {
  if (saving || !data.features) return;
  if (!f.Advanced || !f.Later) f.LaterWrite = false;
  if (!f.Advanced || !f.Later) f.ManageLater = false;
  if (
    f.ManageLater &&
    !data.features.ManageLater &&
    !confirm(
      "允许已配对的 App 和 Web 从此电脑当前登录的 B 站稍后再看中移除选中的稿件？手机左滑后点「删除」可直接移除单条，多选时需确认清单。结果会同步到账号其他设备。",
    )
  ) {
    showSettings(data.features);
    return;
  }
  if (
    f.LaterWrite &&
    !data.features.LaterWrite &&
    !confirm(
      "允许配对的 App 和 Web 通过当前电脑浏览器，把视频添加到登录账号的稍后再看？其他 B 站设备也能看到。不会移除或清空账号列表。",
    )
  ) {
    showSettings(data.features);
    return;
  }

  if (
    ((data.features.Files && !f.Files) ||
      (data.features.Clipboard && !f.Clipboard)) &&
    !confirm("关闭互传会清除该类型的暂存内容和设备授权。确认关闭？")
  ) {
    showSettings(data.features);
    return;
  }
  saving = true;
  showSettings(f);
  while (busy) await new Promise((resolve) => setTimeout(resolve, 40));
  busy = true;
  try {
    const d = await api("features", { Features: f });
    render(d);
    $("saveNote").textContent = "已保存 · 所有已配对手机将在下次同步时生效";
  } catch (e) {
    $("saveNote").textContent = message(e);
    toast(message(e));
  } finally {
    saving = false;
    busy = false;
    showSettings(data.features);
  }
}
$("simpleSet").onclick = () =>
  saveFeatures({
    ...data.features,
    Advanced: false,
    Search: false,
    Recommend: false,

    History: false,
    Resume: false,
    Popular: false,
    Ranking: false,
    Updates: false,
    Favorites: false,
    Later: false,
  });
$("proSet").onclick = () => {
  if (
    confirm(
      "允许所有已配对手机浏览当前浏览器的历史记录、收藏夹、稍后再看和关注动态，并开放搜索和推荐等媒体功能？文件与剪贴板授权不变。",
    )
  )
    saveFeatures({
      ...data.features,
      ...Object.fromEntries(
        Object.keys(checks)
          .filter(
            (k) =>
              !["Files", "Clipboard", "LaterWrite", "ManageLater"].includes(k),
          )
          .map((k) => [k, true]),
      ),
    });
};
update();
setInterval(() => {
  if (!document.hidden) update();
}, 2000);
document.addEventListener("visibilitychange", () => {
  if (!document.hidden) update();
});
