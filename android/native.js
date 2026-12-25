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
    $("powerDialog").close();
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
    await nativeAPI("state", {});
    key = "app";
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
text("securityText", "App 使用双向 TLS 1.3。已信任的电脑会自动重连。");

// Power lives only in the installed app. Do not add a generic Web command for it.
const powerSVG =
  '<svg width="22" height="22" fill="none" stroke="currentColor" stroke-linecap="round" stroke-width="1.8" viewBox="0 0 24 24"><path d="M12 3v9M6.8 5.6a9 9 0 1 0 10.4 0"/></svg>';
$("side")
  .querySelector("nav")
  .insertAdjacentHTML(
    "beforeend",
    '<button id="powerMenu">' + powerSVG + "远程关机</button>",
  );
$("portal").insertAdjacentHTML(
  "beforeend",
  '<button class="connectCard" id="powerCard" hidden>' +
    powerSVG +
    '<span id="powerCaption">远程关机</span><small>需确认</small></button>',
);
document.body.insertAdjacentHTML(
  "beforeend",
  `<dialog id="powerDialog">
<div class="line apart"><h2>远程关机</h2><button id="powerClose" class="plain" aria-label="关闭">${icon("close")}</button></div>
<div class="powerPC">${icon("pc")}<div><strong id="powerHost"></strong><small id="powerIP"></small></div></div>
<div id="timing"><p>选择关机时间</p>
<button id="after30" class="timePick"><b>30 秒后关机</b><small>倒计时内可撤销</small>${icon("arrow")}</button>
<button id="rightNow" class="timePick"><b>立即关机</b><small>确认后无法撤销</small>${icon("arrow")}</button></div>
<div id="verifying" hidden><h3 id="powerTitle"></h3><p id="powerWarning"></p>
<button id="doShutdown">验证并确认关机</button><button class="secondary" id="powerBack">返回</button></div>
<div id="timerPane" hidden><strong id="seconds"></strong><p>请保持 App 在前台并联网。长时间断开连接会取消关机。</p><button class="primary" id="abortJob">取消关机</button></div>
<p id="powerMsg" role="status"></p><small>仅限授权设备 · 不强制关闭应用</small></dialog>`,
);
let powerState = null,
  prepared = null,
  authenticating = false,
  beatBusy = false,
  terminalID = "";
function syncPower(s) {
  const prior = powerState;
  powerState = s;
  const waiting = s?.phase === "waiting";
  $("powerCard").hidden = !s;
  text("powerCaption", waiting ? "取消关机 · " + s.left + " 秒" : "远程关机");
  text("powerHost", s?.host || "当前电脑");
  text("powerIP", YaoNative.host());
  if (!s) {
    prepared = null;
    text("powerMsg", "请在电脑「连接设备」中，为此手机勾选「允许远程关机」。");
  } else if (!prior) text("powerMsg", "");
  if (waiting || s?.phase === "sending" || s?.phase === "accepted")
    prepared = null;
  if (
    s &&
    ["cancelled", "accepted", "error"].includes(s.phase) &&
    terminalID !== s.id
  ) {
    terminalID = s.id;
    prepared = null;
    text("powerMsg", s.note);
    if (!$("powerDialog").open) toast(s.note);
  }
  if (waiting) text("powerMsg", "");
  if (s?.phase === "sending")
    text("powerMsg", "请求已提交，等待 Windows 响应。若电脑离线，结果未知。");
  text("seconds", waiting ? s.left + " 秒" : "");
  $("timerPane").hidden = !waiting;
  $("timing").hidden =
    !s || waiting || !!prepared || ["accepted", "sending"].includes(s.phase);
  $("verifying").hidden = !prepared;
}
function openPower() {
  $("side").close();
  $("powerDialog").showModal();
  syncPower(powerState);
  $("powerClose").focus();
}
$("powerCard").onclick = $("powerMenu").onclick = openPower;
$("powerClose").onclick = () => $("powerDialog").close();
$("powerDialog").onclose = () => {
  if (!authenticating) prepared = null;
};
async function selectTiming(delay) {
  if (!powerState || authenticating) return;
  $("after30").disabled = $("rightNow").disabled = true;
  try {
    const s = await nativeAPI("power/prepare", { Delay: delay });
    if (!$("powerDialog").open) return;
    prepared = s;
    text("powerTitle", delay ? "确认 30 秒后关机？" : "确认立即关机？");
    text(
      "powerWarning",
      "请保存文档，关机将中断播放并清空临时分享。" +
        (delay
          ? "验证后开始倒计时，手机和电脑均可取消。"
          : "验证后立即提交给 Windows，无法撤销。"),
    );
    text("powerMsg", "");
    syncPower(s);
    $("powerBack").focus();
    $("doShutdown").disabled = true;
    setTimeout(() => {
      if (!authenticating) $("doShutdown").disabled = false;
    }, 800);
  } catch (e) {
    text("powerMsg", e.message);
  } finally {
    $("after30").disabled = $("rightNow").disabled = false;
  }
}
$("after30").onclick = () => selectTiming(30);
$("rightNow").onclick = () => selectTiming(0);
async function cancelJob() {
  const current = prepared || powerState;
  if (!current?.id) return;
  prepared = null;
  try {
    syncPower(await nativeAPI("power/cancel", { ID: current.id }));
  } catch (e) {
    text("powerMsg", "未能确认取消结果，请查看电脑。" + e.message);
  }
}
$("abortJob").onclick = $("powerBack").onclick = cancelJob;
$("doShutdown").onclick = async () => {
  if (!prepared || authenticating) return;
  const job = prepared;
  authenticating = true;
  $("doShutdown").disabled = $("powerBack").disabled = true;
  try {
    const state = await new Promise((resolve, reject) => {
      const id = String(++seq);
      pendingCalls.set(id, { resolve, reject });
      YaoNative.verifyShutdown(id, job.id, job.delay, job.host);
    });
    prepared = null;
    syncPower(state);
  } catch (e) {
    prepared = null;
    syncPower(powerState);
    text(
      "powerMsg",
      e.code === 503 ? "连接已中断，关机结果未知。请检查电脑。" : e.message,
    );
  } finally {
    authenticating = false;
    $("doShutdown").disabled = $("powerBack").disabled = false;
  }
};
setInterval(async () => {
  if (document.hidden || beatBusy || powerState?.phase !== "waiting") return;
  beatBusy = true;
  try {
    const result = await nativeAPI("power/beat", { ID: powerState.id });
    if (result.id === powerState?.id) syncPower(result);
  } catch (e) {
    text("powerMsg", "暂时失去连接，关机状态待确认。");
  } finally {
    beatBusy = false;
  }
}, 1500);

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
