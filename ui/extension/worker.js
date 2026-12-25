// One standby player per browser profile. Its ID stays stable when the
// first requested video opens. Only known result keys can be opened.
const nativeWorker = typeof importScripts === "function";
if (nativeWorker) importScripts("account.js");
let slot = null;
const browseActions = new Set([
  "search",
  "recommend",
  "popular",
  "ranking",
  "updates",
  "folders",
  "favorites",
  "history",
]);
const catalog = new Set([
  ...browseActions,
  "later",
  "watchQueue",
  "reviewWatch",
  "findSeries",
]);
function address(key) {
  const match = /^(BV[A-Za-z0-9]{10}):([1-9][0-9]{0,4})$/.exec(key);
  if (!match) throw Error("无效的视频编号");
  return "https://www.bilibili.com/video/" + match[1] + "/?p=" + match[2];
}
// The worker has no access to document cookies. Use an isolated script on
// the first-party site and return only the verified, filtered video list.
// Do not inject into arbitrary origins or request the cookies permission.
async function addFromStandby(cmd) {
  let created = null,
    marker = "";
  try {
    const tabs = await chrome.tabs.query({ url: "https://www.bilibili.com/*" });
    let tab = tabs.find((t) => !t.discarded && t.status === "complete");
    if (!tab) {
      marker = "https://www.bilibili.com/#yaolink-" + crypto.randomUUID();
      created = await chrome.tabs.create({ url: marker, active: false });
      const end = Date.now() + 2400;
      do {
        await sleep(140);
        tab = await chrome.tabs.get(created.id);
        if (tab.url === marker && tab.status === "complete") break;
      } while (Date.now() < end);
      if (tab?.url !== marker || tab.status !== "complete")
        return { error: "请在电脑浏览器打开 B 站首页并确认已登录" };
    }
    const target = { tabId: tab.id, frameIds: [0] };
    await chrome.scripting.executeScript({ target, files: ["account.js"] });
    const [r] = await chrome.scripting.executeScript({
      target,
      args: [cmd.Item, cmd.Actor || "", cmd.Action === "dropLater"],
      func: async (key, actor, drop) => {
        if (
          location.origin !== "https://www.bilibili.com" ||
          !globalThis.yaoAccount?.addLater
        )
          return { error: "请刷新电脑 B 站页面" };
        try {
          return {
            data: await globalThis.yaoAccount.addLater(key, actor, drop),
          };
        } catch (e) {
          return { error: e.message };
        }
      },
    });
    return r?.result || { error: "结果尚未确认，请稍后查看列表，勿重复提交" };
  } catch {
    return { error: "结果尚未确认，请稍后查看列表，勿重复提交" };
  } finally {
    if (created) {
      const now = await chrome.tabs.get(created.id).catch(() => null);
      if (now && !now.active && now.url === marker)
        await chrome.tabs.remove(created.id).catch(() => {});
    }
  }
}

async function standby(cmd) {
  if (["addLater", "dropLater"].includes(cmd.Action))
    return addFromStandby(cmd);
  if (catalog.has(cmd.Action)) {
    try {
      return {
        data: await globalThis.yaoAccount.read(cmd.Action, cmd.Item, cmd.Value),
      };
    } catch (e) {
      return { error: e.message };
    }
  }
  if (cmd.Action !== "jump" || cmd.Source)
    return { error: "请等待目标视频加载后重试" };
  const tab = await chrome.tabs.create({
    url: cmd.NativeWatch
      ? await globalThis.yaoAccount.watchAddress(cmd.Item, cmd.WatchOID)
      : address(cmd.Item),
    active: true,
  });
  slot = tab.id;
  active.add(slot);
  await chrome.storage.session.set({ slot }).catch(() => {});
  return { data: { opened: cmd.Item, full: false } };
}
let client = crypto.randomUUID().replaceAll("-", "").slice(0, 24);
const active = new Set();
// Only send IDs for previously registered media tabs, never unrelated tabs.
// The standby player uses a logical slot that survives closing its video.
const closed = new Set();
let running = false;
chrome.runtime.onMessage.addListener((m, sender) => {
  if (m === "ready" && sender.tab && sender.frameId === 0) {
    active.add(sender.tab.id);
    if (!running) wake();
  }
});
chrome.tabs.onRemoved.addListener((id) => {
  if (active.delete(id) && id !== slot) closed.add(id);
  if (id === slot) {
    slot = null;
    chrome.storage.session.remove("slot").catch(() => {});
  }
});
chrome.action.onClicked.addListener(async (tab) => {
  try {
    await chrome.scripting.executeScript({
      target: { tabId: tab.id },
      files: ["account.js", "playlist.js", "player.js"],
    });
    await chrome.action.setBadgeText({ tabId: tab.id, text: "ON" });
  } catch {
    chrome.action.setBadgeText({ tabId: tab.id, text: "×" }).catch(() => {});
  }
});
const sleep = (ms) => new Promise((done) => setTimeout(done, ms));
async function ask(id, action) {
  return Promise.race([
    chrome.tabs.sendMessage(id, action, { frameId: 0 }),
    sleep(
      ["addLater", "dropLater"].includes(action.Action)
        ? 6700
        : catalog.has(action.Action)
          ? 5900
          : ["playlist", "prev", "next", "jump"].includes(action.Action)
            ? 2550
            : action.Action === "confirmFull"
              ? 1600
              : 850,
    ).then(() => {
      throw Error("timeout");
    }),
  ]);
}
async function postBridge(payload, timeout = 4500) {
  return fetch("http://127.0.0.1:39821/bridge", {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-Yao": "1" },
    body: JSON.stringify(payload),
    signal: AbortSignal.timeout(timeout),
    redirect: "error",
    credentials: "omit",
  });
}
// Only feeds opt into detached replies. Older bridges would dequeue a new
// command on an acknowledgement, so the desktop must explicitly opt in.
const busyFeeds = new Set();
let waitingFeed = null;
function feedReply(job, result) {
  return postBridge({
    client: job.client,
    resultOnly: true,
    key: job.key,
    data: result?.data,
    error: result?.error || (result?.data ? "" : "未能读取列表，请稍后再试"),
  }).catch(() => {}); // Never replay a lost acknowledgement or stall controls.
}
async function readFeed(job) {
  const { lane, cold, id, cmd } = job;
  busyFeeds.add(lane);
  let result;
  try {
    if (cold) result = await standby(cmd);
    else if (active.has(id)) result = await ask(id, cmd);
  } catch {
    // Navigation can close the message port before a read returns.
  }
  await feedReply(job, result);
  busyFeeds.delete(lane);
  if (waitingFeed && !busyFeeds.has(waitingFeed.lane)) {
    const next = waitingFeed;
    waitingFeed = null;
    void readFeed(next);
  }
}
function browse(client, key, cmd, id, cold) {
  // Two independent feeds may overlap. Keep a single writer for each cache,
  // especially the shared folder allowlist used by folders and favorites.
  const lane = cmd.Action === "favorites" ? "folders" : cmd.Action;
  const job = { client, key, cmd, id, cold, lane };
  if (busyFeeds.size < 2 && !busyFeeds.has(lane)) {
    void readFeed(job);
    return;
  }
  // One short slot absorbs rapid tab changes within the bridge reply budget.
  if (waitingFeed) void feedReply(waitingFeed, { error: "列表请求已被替换" });
  waitingFeed = job;
  setTimeout(() => {
    if (waitingFeed !== job) return;
    waitingFeed = null;
    void feedReply(job, { error: "列表加载繁忙，请稍后再试" });
  }, 350);
}
async function wake() {
  if (running) return;
  running = true;
  try {
    if (nativeWorker) {
      const saved = await chrome.storage.session.get(["client", "slot"]);
      if (saved.client) client = saved.client;
      else await chrome.storage.session.set({ client });
      if (Number.isInteger(saved.slot)) {
        slot = saved.slot;
        active.add(slot);
      }
    }
    await loop();
  } finally {
    running = false;
  }
}
async function loop() {
  let ack = {};
  while (nativeWorker || active.size || ack.key) {
    try {
      const tabs = [];
      await Promise.all(
        [...active].slice(0, 100).map(async (id) => {
          try {
            const s = await ask(id, { Action: "read" });
            if (s?.Site)
              tabs.push({
                ...s,
                ID: id === slot && s.Site === "哔哩哔哩" ? "bili" : String(id),
              });
          } catch {
            active.delete(id);
          }
        }),
      );
      const empty = nativeWorker && !tabs.some((t) => t.ID === "bili");
      if (empty)
        tabs.push({
          ID: "bili",
          Standby: true,
          Site: "哔哩哔哩",
          Title: "B 站 · 手机点播",
          Paused: true,
          LibraryCap: true,
          FeedCap: true,
          ExploreCap: true,
        });
      const removed = [...closed].slice(0, 100);
      const r = await postBridge({
        client,
        tabs,
        version: "3.1.5",
        ...ack,
        ...(removed.length ? { closed: removed } : {}),
      });
      if (!r.ok) throw Error("本机管理端不可用");
      const { cmd, key, resultOnly } = await r.json();
      for (const id of removed) closed.delete(id);
      ack = {};
      if (cmd) {
        const id = cmd.ID === "bili" ? slot : Number(cmd.ID);
        try {
          const cold = cmd.ID === "bili" && empty;
          if (!cold && !active.has(id)) throw Error();
          if (resultOnly === true && browseActions.has(cmd.Action)) {
            browse(client, key, cmd, id, cold);
            continue;
          }
          let result = cold ? await standby(cmd) : await ask(id, cmd);
          if (cmd.Action === "fullscreen" && cmd.Value === 1 && result?.ready) {
            try {
              const response = await postBridge({ client, trigger: key }, 900);
              if (!response.ok) throw Error();
              const status = await response.json();
              if (status.error) {
                await ask(id, { Action: "cancelFull" });
                result = status;
              } else {
                result = await ask(id, { Action: "confirmFull" });
              }
            } catch {
              await ask(id, { Action: "cancelFull" }).catch(() => {});
              result = { error: "全屏请求超时，请确认电脑端和扩展均已更新" };
            }
          }
          ack = { key, error: result?.error || "", data: result?.data };
        } catch {
          ack = {
            key,
            error: ["addLater", "dropLater"].includes(cmd.Action)
              ? "结果尚未确认，请稍后查看列表，勿重复提交"
              : "标签页未响应，请刷新电脑上的视频页",
          };
        }
      }
    } catch {
      await sleep(2600);
    }
  }
}
if (nativeWorker) {
  chrome.alarms.onAlarm.addListener((a) => {
    if (a.name === "yao-poll") wake();
  });
  const boot = () => {
    chrome.alarms.create("yao-poll", { periodInMinutes: 0.5 });
    wake();
  };
  chrome.runtime.onStartup.addListener(boot);
  chrome.runtime.onInstalled.addListener(boot);
  wake();
}
