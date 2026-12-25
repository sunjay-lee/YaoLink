// One standby player per browser profile. Its ID stays stable when the
// first requested video opens. Only known result keys can be opened.
const nativeWorker = typeof importScripts === "function";
if (nativeWorker) importScripts("account.js");
let slot = null;
const catalog = new Set([
  "search",
  "recommend",
  "popular",
  "ranking",
  "updates",
  "folders",
  "favorites",
  "later",
  "watchQueue",
  "reviewWatch",
  "findSeries",
  "history",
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
    return r?.result || { error: "请刷新稍后再看，确认操作结果" };
  } catch {
    return { error: "未确认操作结果，请检查扩展权限并刷新稍后再看" };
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
    url: address(cmd.Item),
    active: true,
  });
  slot = tab.id;
  active.add(slot);
  await chrome.storage.session.set({ slot }).catch(() => {});
  return { data: { opened: cmd.Item, full: false } };
}
let client = crypto.randomUUID().replaceAll("-", "").slice(0, 24);
const active = new Set();
let running = false;
chrome.runtime.onMessage.addListener((m, sender) => {
  if (m === "ready" && sender.tab && sender.frameId === 0) {
    active.add(sender.tab.id);
    if (!running) wake();
  }
});
chrome.tabs.onRemoved.addListener((id) => {
  active.delete(id);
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
        : [
              "folders",
              "favorites",
              "later",
              "watchQueue",
              "reviewWatch",
              "findSeries",
              "history",
              "recommend",
              "search",
              "popular",
              "ranking",
              "updates",
            ].includes(action.Action)
          ? 5900
          : ["playlist", "prev", "next"].includes(action.Action)
            ? 2550
            : action.Action === "confirmFull"
              ? 1600
              : 850,
    ).then(() => {
      throw Error("timeout");
    }),
  ]);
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
      const r = await fetch("http://127.0.0.1:39821/bridge", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Yao": "1" },
        body: JSON.stringify({ client, tabs, version: "3.1.0", ...ack }),
        signal: AbortSignal.timeout(4500),
        redirect: "error",
        credentials: "omit",
      });
      if (!r.ok) throw Error("本机管理端不可用");
      const { cmd, key } = await r.json();
      ack = {};
      if (cmd) {
        const id = cmd.ID === "bili" ? slot : Number(cmd.ID);
        try {
          const cold = cmd.ID === "bili" && empty;
          if (!cold && !active.has(id)) throw Error();
          let result = cold ? await standby(cmd) : await ask(id, cmd);
          if (cmd.Action === "fullscreen" && cmd.Value === 1 && result?.ready) {
            try {
              const response = await fetch("http://127.0.0.1:39821/bridge", {
                method: "POST",
                headers: { "Content-Type": "application/json", "X-Yao": "1" },
                body: JSON.stringify({ client, trigger: key }),
                signal: AbortSignal.timeout(900),
                redirect: "error",
                credentials: "omit",
              });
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
              ? "操作结果未知，请先刷新稍后再看"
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
