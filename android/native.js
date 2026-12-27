// Packaged only inside the Android client. No bearer token is exposed to JavaScript.
const pendingCalls = new Map();
let seq = 0,
  joining = false,
  attempts = 0,
  retryTimer,
  failures = 0;
function nativeReply(id, status, payload) {
  const call = pendingCalls.get(id);
  if (!call) return;
  pendingCalls.delete(id);
  if (status !== 200)
    call.reject(
      Object.assign(Error(payload.trim() || "连接失败"), { code: status }),
    );
  else
    try {
      call.resolve(JSON.parse(payload));
    } catch (e) {
      call.reject(Error("电脑返回了无效数据"));
    }
}
function invoke(
  path,
  body = "{}",
  headers = {},
  binary = false,
  dest = "",
  signal,
) {
  const id = String(++seq);
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(Error("已暂停"));
      return;
    }
    pendingCalls.set(id, { resolve, reject });
    signal?.addEventListener(
      "abort",
      () => {
        YaoNative.cancel(id);
        nativeReply(id, 499, "已暂停");
      },
      { once: true },
    );
    YaoNative.send(id, path, JSON.stringify(headers), body, binary, dest);
  });
}
function nativeAPI(path, body) {
  return invoke(path, JSON.stringify(body));
}
async function nativeUpload(path, blob, headers, signal, progress) {
  if (!YaoNative.begin(blob.size)) throw Error("单块数据过大");
  for (let i = 0; i < blob.size; i += 131072) {
    const piece = blob.slice(i, i + 131072);
    const data = await new Promise((ok, fail) => {
      const reader = new FileReader();
      reader.onload = () => ok(reader.result.split(",")[1]);
      reader.onerror = () => fail(Error("文件读取失败"));
      reader.readAsDataURL(piece);
    });
    if (signal.aborted) throw Error("已暂停");
    if (!YaoNative.push(data)) throw Error("分块传输失败");
    progress(i + piece.size);
  }
  return invoke(path, "", headers, true, "", signal);
}
async function nativeDownload(path, name) {
  toast("正在保存到 Download/YaoLink");
  await invoke(path.replace(/^\//, ""), "{}", {}, false, name);
  toast("已保存到 Download/YaoLink");
}
function appBack() {
  if ($("checkBatch").open) {
    $("abortBatch").click();
    return;
  }
  if ($("powerDialog").open) {
    backControl();
    return;
  }
  if ($("side").open) $("side").close();
  else if ($("phoneSettings").open) $("phoneSettings").close();
  else if (!$("choice").hidden) cancelChoice();
  else if ($("sheet").open && selection) $("endPick").click();
  else if ($("sheet").open) dismissList();
  else if (closeSwipe()) return;
  else if (watchPick) $("finishSel").click();
  else if (place !== "start") placePage("start");
  else YaoNative.home();
}
function updateIP() {
  const ip = prompt("输入已配对电脑的新局域网 IPv4 地址", YaoNative.host());
  if (ip) YaoNative.address(ip);
}
$("tryAgain").insertAdjacentHTML(
  "afterend",
  '<button id="newIP" class="plain" hidden>手动更新电脑 IP</button>',
);
$("newIP").onclick = updateIP;
$("leave").insertAdjacentHTML(
  "beforebegin",
  '<button id="editIP" class="secondary">更新电脑 IP</button>',
);
$("editIP").onclick = updateIP;
function scanError(s, pairingFailed = true) {
  joining = false;
  $("checkCode").hidden = true;
  if (pairingFailed) {
    text("scanTitle", "配对未完成");
    text("scanHelp", "在电脑上生成新的 App 配对码，然后重新扫描。");
  }
  text("nativeError", s);
  $("scan").hidden = false;
  $("newIP").hidden = $("tryAgain").hidden = pairingFailed || !YaoNative.host();
}
function appRevoked() {
  clearTimeout(retryTimer);
  YaoNative.forget();
  ++powerEpoch;
  dismissShutdown();
  syncPower(null, false);
  if ($("powerDialog").open) $("powerDialog").close();
  clearKey();
  joining = false;
  $("checkCode").hidden = true;
  text("scanTitle", "重新配对");
  text("scanHelp", "请在电脑上重新生成 App 配对码。");
  scanError("授权已失效或已被移除", false);
}
async function disconnectApp() {
  try {
    await nativeAPI("leave", {});
  } catch (e) {
    if (
      e.code !== 401 &&
      !confirm("电脑未响应。仅清除本机地址？请在电脑端手动移除信任。")
    )
      return;
  }
  appRevoked();
  text("nativeError", "");
  text("scanTitle", "连接你的电脑");
  text("scanHelp", "在电脑管理页打开「连接设备」，开启连接并生成 App 配对码。");
}
async function enrollApp(body) {
  $("newIP").hidden = $("scan").hidden = $("tryAgain").hidden = true;
  text("nativeError", "");
  text("scanTitle", "正在验证电脑");
  text("scanHelp", YaoNative.host() + " · 加密连接");
  try {
    await invoke("enroll", body);
    startApp();
  } catch (e) {
    scanError(e.message);
  }
}
async function startApp() {
  clearTimeout(retryTimer);
  if (!YaoNative.host() || joining) return;
  joining = true;
  $("newIP").hidden = $("scan").hidden = $("tryAgain").hidden = true;
  text("scanTitle", "正在连接电脑");
  text("scanHelp", YaoNative.host());
  text("nativeError", "");
  try {
    const initial = await nativeAPI("state", {});
    key = "app";
    // A cold start can land in the last few seconds of a PC timer.
    syncPower(initial.shutdown);
    joining = false;
    failures = 0;
    text("address", YaoNative.host());
    $("checkCode").hidden = true;
    connection(true);
    poll();
  } catch (e) {
    joining = false;
    if (e.code === 401) {
      appRevoked();
      return;
    }
    if (e.code === 425) {
      text("scanTitle", "请在电脑上确认");
      text("scanHelp", "确认下方识别码一致，再点「信任这台手机」");
      $("checkCode").hidden = false;
      text("checkCode", YaoNative.identity());
      retryTimer = setTimeout(startApp, 1500);
    } else {
      text("scanTitle", "正在等待电脑");
      scanError(e.message, false);
      YaoNative.discover();
      retryTimer = setTimeout(startApp, 7000);
    }
  }
}
function foundHost() {
  text("address", YaoNative.host());
  if (!key) startApp();
  else poll();
}
function nativeOffline() {
  syncPower(powerState?.phase === "waiting" ? powerState : null, false);
  if (++failures >= 2) {
    YaoNative.discover();
    failures = 0;
  }
}
$("scan").onclick = () => {
  clearTimeout(retryTimer);
  $("checkCode").hidden = true;
  YaoNative.scan();
};
$("tryAgain").onclick = startApp;
text("securityText", "App 使用双向 TLS 1.3。解除 App 配对不影响单独设置的解锁配对。");

// The controls page is a packaged App asset and works without a server.
$("scan").insertAdjacentHTML(
  "afterend",
  '<button class="secondary" id="controlsPair">' + icon("pc") + "电脑控制</button>",
);
$("portal").querySelector('[data-place="connection"]').insertAdjacentHTML(
  "beforebegin",
  '<button id="controlsCard" class="connectCard"><i>' +
    icon("pc") + '</i><span><b>电脑控制</b><small>锁定 · 睡眠 · 关机 · 唤醒</small></span>' +
    icon("arrow") + '</button>',
);
$("side").querySelector('[data-place="connection"]').insertAdjacentHTML(
  "beforebegin",
  '<button id="controlsMenu">' + icon("pc") + '电脑控制</button>',
);
for (const id of ["controlsPair", "controlsCard", "controlsMenu"])
  $(id).onclick = () => {
    $("side").close();
    $("phoneSettings").close();
    openControls();
  };

// Power lives only in the installed app. Do not add a generic Web command for it.
const powerSVG =
  '<svg width="22" height="22" fill="none" stroke="currentColor" stroke-linecap="round" stroke-width="1.8" viewBox="0 0 24 24"><path d="M12 3v9M6.8 5.6a9 9 0 1 0 10.4 0"/></svg>';
const controlIcon = path => '<svg aria-hidden="true" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="' + path + '"/></svg>';
$("controlsCard").insertAdjacentHTML("beforebegin",
  '<button class="connectCard" id="powerCard" hidden>' + powerSVG +
  '<span id="powerCaption"></span><small>查看倒计时</small></button>');
const moonIcon = controlIcon("M20.8 14.1A9 9 0 0 1 9.9 3.2a9 9 0 1 0 10.9 10.9Z");
const sunIcon = controlIcon("M17 12a5 5 0 1 1-10 0 5 5 0 1 1 10 0ZM12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.4 1.4m11.2 11.2L19 19M5 19l1.4-1.4M17.6 6.4 19 5");
const clockIcon = controlIcon("M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0ZM12 7v5l3 2");
document.body.insertAdjacentHTML("beforeend", `<dialog id="powerDialog" class="controlPage" aria-labelledby="controlTitle">
<div class="controlBar">
  <button id="powerClose" class="plain" aria-label="返回">${icon("left")}</button>
  <h2 id="controlTitle">电脑控制</h2>
  <button id="unlockSetup" class="plain" hidden></button>
</div>
<section id="controlMain">
  <div id="controlContext">
    <div id="timerPane" hidden>
      <div class="line apart"><strong id="seconds"></strong><button class="primary" id="abortJob">取消关机</button></div>
      <p id="timerHint"></p>
    </div>
    <div class="line apart remoteHeading"><span id="remoteTarget">电脑操作</span><small id="controlHost"></small><span class="tag" id="remoteLink"></span></div>
  </div>
  <div id="controlKeys">
    <button id="lockPC">${controlIcon("M7 10V7a5 5 0 0 1 10 0v3M6 10h12q2 0 2 2v7q0 2-2 2H6q-2 0-2-2v-7q0-2 2-2ZM12 14v3")}锁定<small id="lockTip"></small></button>
    <button id="sleepPC">${moonIcon}睡眠<small id="sleepTip"></small></button>
    <button id="shutdownPC" aria-haspopup="dialog" aria-controls="shutdownTime">${powerSVG}关机<small id="shutdownTip"></small></button>
    <button id="wakePC">${sunIcon}唤醒<small id="wakeTip"></small></button>
  </div>
  <div id="controlFeedback">
    <p id="sessionNotice" role="status"></p>
    <p id="remoteHelp"></p>
    <button id="cancelSession" class="secondary" hidden>取消操作</button>
  </div>
</section></dialog>
<dialog id="shutdownTime" aria-labelledby="shutdownTitle" aria-describedby="shutdownTarget">
  <div class="line apart">
    <h2 id="shutdownTitle">选择关机时间</h2>
    <button class="plain" id="dismissShutdown" aria-label="取消" autofocus>${icon("close")}</button>
  </div>
  <p id="shutdownTarget"></p>
  <button id="after30">${clockIcon}<span>30 秒后关机<small id="delayTip"></small></span></button>
  <button id="rightNow">${powerSVG}<span>立即关机<small>验证后立即执行，无法撤销</small></span></button>
</dialog>`);
let powerState = null, desktopPower = null, connectedPC = false, bootState = 0;
let currentSession = "", terminalID = "", cancelling = false, selectedHost = "";
let noticeTimeout, guardTimeout, shutdownGuard = false, bootTarget = "";
// A state poll started before a submission, cancellation or resume must not
// replace the PC's newer answer or bring back a cancelled countdown.
let powerEpoch = 0;
const legacyGrant = s => s && s.canShutdown === undefined && s.canSession === undefined &&
  s.action === undefined && s.canSchedule === undefined && s.scheduled === undefined;
function refreshControls() {
  if (!$("powerDialog").open) return;
  bootState = typeof YaoNative.unlockState === "function" ? YaoNative.unlockState() : 0;
  bootTarget = bootState === 2 && YaoNative.unlockTarget?.() || "";
  const label = ["", "配对", "管理配对", "继续配对"][bootState];
  const setup = $("unlockSetup");
  setup.hidden = !label;
  if (label && setup.textContent !== label) {
    setup.innerHTML = icon(bootState === 1 ? "scan" : "sliders") + label;
    setup.setAttribute("aria-label", label + "，用于唤醒与解锁");
  }
  renderControls();
}
function renderControls() {
  if (!$("powerDialog").open) return;
  const host = YaoNative.host(), s = desktopPower, live = connectedPC && !!key && !!host;
  const wait = powerState?.phase === "waiting";
  const sessionOK = live && s?.canSession === true;
  const shutdownOK = live && (s?.canShutdown === true || legacyGrant(s));
  const pending = !!currentSession, busy = pending || wait || s?.phase === "sending"
    || powerState?.phase === "accepted";
  const target = (live && s?.host ? s.host + " · " : "") + host;
  const otherPC = !!(host && bootTarget && target.toLowerCase() !== bootTarget.toLowerCase() &&
    ((live && s?.host) || !bootTarget.endsWith(" · " + host)));
  const missingTarget = bootState === 2 && !bootTarget;
  text("remoteLink", live ? "已连接" : host ? "离线" : bootTarget ? "解锁已配对" : "未配对");
  $("remoteLink").classList.toggle("on", live);
  // Keep the target visible even when the ordinary App connection is offline.
  const computer = (live && s?.host) || (otherPC ? host : bootTarget.split(" · ")[0]) || host;
  text("controlHost", computer || "");
  $("controlHost").title = (otherPC || wait ? target : bootTarget || target) || "";
  const denied = !live || (!sessionOK && !shutdownOK) ? "" : legacyGrant(s) ? "需升级" : "未授权";
  text("lockTip", sessionOK ? "" : denied);
  text("sleepTip", sessionOK ? "" : denied);
  text("shutdownTip", shutdownOK ? "" : denied);
  text("wakeTip", otherPC ? "解锁目标不同" : missingTarget ? "请检查配对" :
    ["需 Android 11+", host ? "未配对" : "", "", "待验证"][bootState]);
  // A missing pairing allows a tap for guidance only. Offline and denied
  // devices retain their pairing and must not be asked to enrol again.
  $("lockPC").disabled = $("sleepPC").disabled = busy || (!!host && !sessionOK);
  $("shutdownPC").disabled = busy || (!!host && !shutdownOK);
  $("wakePC").disabled = ![1, 2, 3].includes(bootState) || otherPC || missingTarget || busy;
  $("unlockSetup").disabled = busy;
  $("cancelSession").hidden = !pending;
  $("timerPane").hidden = !wait;
  $("abortJob").disabled = cancelling || !live || !wait;
  if (wait) {
    text("seconds", live ? powerState.left + " 秒后关机" : "关机状态待确认");
    text("timerHint", !live ? "连接已断开，电脑可能仍会关机。请重新连接或在电脑上取消。" :
      powerState.scheduled ? "电脑正在计时。切到后台后仍会按时关机。" : "旧版关机请求可能因断开连接而取消。");
  }
  if ($("shutdownTime").open) {
    if (!shutdownOK || busy || selectedHost !== target) dismissShutdown();
    else {
      $("after30").disabled = shutdownGuard || s.canSchedule !== true;
      $("rightNow").disabled = shutdownGuard;
      text("delayTip", s.canSchedule === true ? "可在倒计时内取消，切到后台仍会关机" : "请先更新电脑端以使用定时关机");
    }
  }
  let help = "";
  if (wait) help = "";
  else if (otherPC) help = "解锁配对指向另一台电脑（" + bootTarget + "），请在「管理配对」中核对。";
  else if (missingTarget) help = "请在「管理配对」中核对解锁电脑。";
  else if (!host) help = "锁定、睡眠和关机请在首页扫描 App 配对码。";
  else if (!live) help = bootState === 2 && !otherPC ? "电脑离线时，可在同一家庭网络内尝试唤醒。" : "请确认电脑已开机，手机与电脑在同一局域网。";
  else if (!sessionOK && !shutdownOK) help = "在电脑端「电脑控制」中按需开启「锁定与睡眠」和「远程关机」。";
  else if (legacyGrant(s)) help = "请更新电脑端以使用锁定和睡眠。";
  else if (!sessionOK || !shutdownOK)
    help = "请在电脑端「电脑控制」中开启" + (!sessionOK ? "「锁定与睡眠」" : "「远程关机」") + "。";
  if (!busy && (bootState === 1 || bootState === 3)) {
    const setupHint = bootState === 1 ? "唤醒前，点右上角「配对」扫描解锁专用码。"
      : "点右上角「继续配对」完成指纹验证。";
    help = [setupHint, help].filter(Boolean).join("\n");
  }
  text("remoteHelp", help);
}
function noticeSession(message, warn = false) {
  clearTimeout(noticeTimeout);
  text("sessionNotice", message);
  $("sessionNotice").classList.toggle("warn", warn);
  if (message) {
    const notice = $("sessionNotice");
    if ($("powerDialog").open && !$("shutdownTime").open && powerState?.phase !== "waiting"
        && notice.getBoundingClientRect().bottom > innerHeight) {
      notice.scrollIntoView({block:"nearest"});
    }
    noticeTimeout = setTimeout(() => text("sessionNotice", ""), warn ? 8000 : 4000);
  }
}
function controlResult(outcome) {
  const message = {
    unlocked: "已解锁", already: "已进入桌面",
    cancelled: "已取消", timeout: "电脑未就绪，请查看电脑屏幕和网络。",
    unconfirmed: "未确认解锁，请先查看电脑屏幕。", error: "操作未完成，请重试。",
    paired: "解锁配对成功", removed: "已移除解锁配对", unpaired: "请在两端核对解锁配对。",
    offline: "请连接电脑所在的 Wi-Fi，确认手机与电脑在同一子网。",
    address: "手机地址或网关与配对时不同，请检查家庭 Wi-Fi 的地址分配。",
    changed: "网络已切换，请在 Wi-Fi 稳定后重试。",
    wifivpn: "未找到可用的 Wi-Fi。请连接家庭 Wi-Fi，并确认 VPN 允许 YaoLink 直连。",
    vpn: "请在 VPN 中允许局域网访问，或将 YaoLink 设为分应用直连。",
    vpndenied: "系统禁止直连。请检查 VPN 分应用设置和本地网络权限。",
    networkdenied: "无法使用 Wi-Fi 直连，请检查本地网络权限。",
    biometric: "指纹验证未通过，请重试。",
    disabled: "请在电脑端开启「允许指纹登录」。", busy: "电脑正忙，请稍后重试。",
  }[outcome];
  refreshControls();
  if (typeof message === "string") noticeSession(message, message.endsWith("。"));
}
function openControls() {
  if (!$("powerDialog").open) $("powerDialog").showModal();
  if (!currentSession) noticeSession("");
  refreshControls();
  $("powerDialog").scrollTop = 0;
}
function stopSession() {
  if (currentSession) YaoNative.stopSessionRequest(currentSession);
}
function dismissShutdown() {
  clearTimeout(guardTimeout);
  shutdownGuard = false;
  selectedHost = "";
  if ($("shutdownTime").open) $("shutdownTime").close();
}
function backControl() {
  if ($("shutdownTime").open) dismissShutdown();
  else $("powerDialog").close();
}
$("wakePC").onclick = () => {
  // A change between drawing and tapping must not turn a hint into a login.
  const previous = bootState, target = bootTarget;
  refreshControls();
  if ($("wakePC").disabled || !$("powerDialog").open) return;
  if (previous !== bootState || target !== bootTarget)
    return noticeSession("配对信息已变化，请核对后再点一次。", true);
  if (bootState === 1)
    return noticeSession("请先点右上角「配对」，扫描电脑「开机与解锁」中的解锁专用码。");
  if (bootState === 3)
    return noticeSession("配对尚未完成，请点右上角「继续配对」验证指纹。");
  if (bootState !== 2) return;
  noticeSession("");
  YaoNative.unlockScreen();
};
$("unlockSetup").onclick = () => {
  refreshControls();
  if (!$("powerDialog").open || $("unlockSetup").hidden || $("unlockSetup").disabled) return;
  noticeSession("");
  YaoNative.unlockSetup();
};
$("cancelSession").onclick = stopSession;
$("powerClose").onclick = backControl;
$("powerDialog").onclose = () => { dismissShutdown(); stopSession(); };
$("powerCard").onclick = openControls;
function needsAppPairing(action) {
  if (YaoNative.host()) return false;
  noticeSession("使用" + action + "前，请返回首页扫描电脑「连接设备」中的 App 配对码。");
  return true;
}
$("shutdownPC").onclick = () => {
  if (needsAppPairing("关机")) return;
  if (!connectedPC || !powerState || currentSession || $("shutdownPC").disabled) return;
  noticeSession("");
  const ip = YaoNative.host();
  selectedHost = (desktopPower?.host ? desktopPower.host + " · " : "") + ip;
  text("shutdownTarget", selectedHost);
  // Opening the sheet never prepares a ticket. Avoid accidental double taps.
  shutdownGuard = true;
  $("shutdownTime").showModal();
  renderControls();
  guardTimeout = setTimeout(() => { shutdownGuard = false; renderControls(); }, 350);
};
$("dismissShutdown").onclick = dismissShutdown;
$("shutdownTime").oncancel = e => { e.preventDefault(); dismissShutdown(); };
$("shutdownTime").onclick = e => {
  if (e.target !== $("shutdownTime")) return;
  const r = e.target.getBoundingClientRect();
  if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) dismissShutdown();
};
async function requestSession(action, delay = 0) {
  const shutdown = action === "shutdown";
  if (!shutdown && needsAppPairing(action === "lock" ? "锁定" : "睡眠")) return;
  if (!connectedPC || !key || currentSession || (shutdown ? !powerState || shutdownGuard : desktopPower?.canSession !== true)) return;
  const ip = YaoNative.host(), pc = desktopPower?.host;
  if (!ip) return;
  if (shutdown) {
    if (!$("shutdownTime").open || selectedHost !== ((pc ? pc + " · " : "") + ip)
        || $("shutdownPC").disabled || (delay === 30 && desktopPower.canSchedule !== true)) return;
    dismissShutdown();
  }
  const id = currentSession = String(++seq);
  noticeSession("");
  renderControls();
  try {
    const result = await new Promise((resolve, reject) => {
      pendingCalls.set(id, {resolve, reject});
      if (action === "lock") YaoNative.requestLock(id, ip);
      else if (action === "sleep") YaoNative.requestSleep(id, ip);
      else YaoNative.requestShutdown(id, ip, delay);
    });
    if ((result.action !== action && !(shutdown && legacyGrant(result))) || ip !== YaoNative.host()
        || pc !== result.host || (shutdown && result.delay !== delay)
        || (delay === 30 && (result.scheduled !== true || result.phase !== "waiting")))
      throw Error("请核对电脑上的操作结果。");
    if (shutdown) {
      ++powerEpoch;
      syncPower(result);
    }
    if (result.phase === "sending")
      noticeSession(({lock:"锁定", sleep:"睡眠", shutdown:"关机"})[action] + "请求已送达");
  } catch (e) { noticeSession(e.message, true); }
  finally {
    pendingCalls.delete(id);
    currentSession = "";
    renderControls();
  }
}
$("lockPC").onclick = () => requestSession("lock");
$("sleepPC").onclick = () => requestSession("sleep");
$("after30").onclick = () => requestSession("shutdown", 30);
$("rightNow").onclick = () => requestSession("shutdown", 0);
function syncPower(s, connected = true) {
  const lastJob = powerState;
  connectedPC = connected;
  desktopPower = s;
  const terminal = s?.id && ["cancelled", "accepted", "error"].includes(s.phase);
  if (terminal && terminalID !== s.id) {
    terminalID = s.id;
    const message = s.phase === "cancelled" && s.action === "shutdown" ? "已取消关机" : s.note;
    if (message && $("powerDialog").open) noticeSession(message, s.phase === "error");
    else if (message && s.phase !== "accepted") toast(message);
  }
  if (s && !legacyGrant(s)) {
    if (s.canShutdown !== true) s = null;
    else if (s.action && s.action !== "shutdown")
      s = { host: s.host, canShutdown: true, canSchedule:s.canSchedule, action: "", phase: "", id: "" };
  }
  powerState = s;
  const waiting = s?.phase === "waiting";
  $("powerCard").hidden = !waiting;
  text("powerCaption", waiting && connected ? s.left + " 秒后关机" : "关机状态待确认");
  renderControls();
  if (waiting && lastJob?.id !== s.id && $("powerDialog").open) $("powerDialog").scrollTop = 0;
}
$("abortJob").onclick = async () => {
  const id = powerState?.id;
  if (!connectedPC || !id || cancelling || powerState.phase !== "waiting") return;
  cancelling = true;
  renderControls();
  try {
    const result = await nativeAPI("power/cancel", { Action: "shutdown", ID: id });
    if (result.id !== id || result.phase !== "cancelled" || result.host !== powerState?.host ||
        (result.action !== "shutdown" && !legacyGrant(result))) throw Error();
    ++powerEpoch;
    if (id === powerState?.id) syncPower(result);
  } catch (e) {
    noticeSession("未能确认取消结果，请查看电脑。", true);
    syncNow();
  } finally {
    cancelling = false;
    renderControls();
  }
};
async function resumeComputerControls() {
  const host = YaoNative.host();
  if (!host) return;
  const generation = ++powerEpoch;
  if (!key) {
    if (!joining) startApp();
    return;
  }
  if (!working || powerState?.phase !== "waiting") {
    syncNow();
    return;
  }
  // Do not wait behind a stale network request if the user returns to
  // cancel a shutdown. This path can query state, never submit a command.
  const id = powerState.id;
  try {
    const fresh = await nativeAPI("state", {});
    if (generation === powerEpoch && host === YaoNative.host() &&
        powerState?.id === id && powerState.phase === "waiting") {
      ++powerEpoch;
      syncPower(fresh.shutdown);
    }
  } catch (_) {
    if (generation === powerEpoch) syncNow();
  }
}

// Only the App adds this gesture. Web browsers keep their normal navigation.
// Stop on horizontal swipes and gestures beginning inside a nested scroller.
(() => {
  document.documentElement.style.overscrollBehaviorY = "contain";
  const hint = document.createElement("div"),
    label = document.createElement("span"),
    threshold = 78;
  hint.id = "pullHint";
  hint.hidden = true;
  hint.setAttribute("role", "status");
  hint.innerHTML = icon("refresh");
  hint.append(label);
  document.body.append(hint);
  let start = null,
    ready = false;
  function resetPull() {
    hint.hidden = true;
    start = null;
    ready = false;
  }
  const eligible = () =>
    key &&
    !selecting &&
    !watchPick &&
    !lib?.busy &&
    !$("reloadLib").disabled &&
    window.scrollY <= 0 &&
    !document.querySelector("dialog[open]");
  document.addEventListener(
    "touchstart",
    (event) => {
      resetPull();
      if (
        !eligible() ||
        event.touches.length !== 1 ||
        event.target.closest(
          "input,textarea,select,[contenteditable],#transport,header",
        )
      )
        return;
      for (let p = event.target; p && p !== document.body; p = p.parentElement)
        if (
          p.scrollTop > 0 ||
          (p.scrollHeight > p.clientHeight &&
            ["auto", "scroll"].includes(getComputedStyle(p).overflowY))
        )
          return;
      const touch = event.touches[0];
      start = { x: touch.clientX, y: touch.clientY, view: requestID };
    },
    { passive: true },
  );
  document.addEventListener(
    "touchmove",
    (event) => {
      if (!start) return;
      if (start.view !== requestID || !eligible() || event.touches.length !== 1)
        return resetPull();
      const t = event.touches[0],
        dy = t.clientY - start.y,
        dx = Math.abs(t.clientX - start.x);
      if (dy < -5 || (dx > 10 && dx > dy)) return resetPull();
      if (dy < 9) {
        ready = false;
        hint.hidden = true;
        return;
      }
      if (event.cancelable) event.preventDefault();
      hint.hidden = false;
      ready = dy >= threshold;
      hint.firstElementChild.style.transform =
        "rotate(" + Math.min(270, dy * 3) + "deg)";
      label.textContent =
        (ready ? "松开" : "下拉") + $("reloadLabel").textContent;
    },
    { passive: false },
  );
  document.addEventListener("touchcancel", resetPull);
  document.addEventListener(
    "touchend",
    (event) => {
      const fire =
        ready &&
        start &&
        start.view === requestID &&
        !event.touches.length &&
        eligible();
      resetPull();
      if (fire) {
        if (event.cancelable) event.preventDefault();
        refreshCurrent();
      }
    },
    { passive: false },
  );
})();
