// No network or DOM. Run the packaged worker with a simulated extension API.
const assert = require("node:assert/strict"),
  vm = require("node:vm"),
  fs = require("node:fs"),
  path = require("node:path");
let removeTab;
const event = { addListener() {} },
  opened = [],
  requests = [];
const area = {
  get: async () => ({}),
  set: async () => {},
  remove: async () => {},
};
const sandbox = vm.createContext({
  URL,
  URLSearchParams,
  AbortSignal,
  setTimeout,
  location: new URL(
    "chrome-extension://aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/worker.js",
  ),
  crypto: require("node:crypto").webcrypto,
  chrome: {
    runtime: { onStartup: event, onInstalled: event, onMessage: event },
    action: { onClicked: event },
    alarms: { onAlarm: event },
    storage: { session: area },
    tabs: {
      onRemoved: { addListener(fn) { removeTab = fn; } },
      create: async (opt) => {
        opened.push(opt);
        return { id: 7 };
      },
    },
  },
  importScripts: (file) => load(file),
  fetch: async (url, opts) => {
    const u = new URL(url);
    if (u.origin === "http://127.0.0.1:39821") return new Promise(() => {});
    requests.push([u.origin, opts.credentials]);
    const data = {
      "/x/web-interface/nav": { mid: 11, isLogin: true },
      "/x/v3/fav/folder/created/list-all": {
        list: [{ id: 42, title: "Test" }],
      },
      "/x/v3/fav/resource/list": {
        medias: [{ type: 2, title: "test", bvid: "BV0000000001" }],
      },
    }[u.pathname];
    return { ok: true, json: async () => ({ code: 0, data }) };
  },
});
function load(file) {
  return vm.runInContext(
    fs.readFileSync(path.join(__dirname, "../../ui/extension", file), "utf8"),
    sandbox,
  );
}
load("worker.js");
(async () => {
  // Only explicit closure of a registered, non-standby media tab ends
  // its temporary session. Unrelated tab IDs must not be sent.
  vm.runInContext("active.add(11); active.add(13); slot=13", sandbox);
  removeTab(11);
  removeTab(11);
  removeTab(13);
  removeTab(15);
  assert.equal(vm.runInContext("Array.from(closed).join(',')",sandbox), "11");
  const read = sandbox.standby;
  const folder = await read({ Action: "folders" });
  assert.equal(folder.data.folders[0].id, "42");
  const result = await read({ Action: "favorites", Item: "42", Value: 1 });
  assert.equal(requests.length, 3);
  for (const r of requests)
    assert.deepEqual(r, ["https://api.bilibili.com", "include"]);
  assert.equal(opened.length, 0);
  await assert.rejects(read({ Action: "jump", Item: "https://example.org/" }));
  assert.equal(opened.length, 0);
  await read({ Action: "jump", Item: result.data.rows[0].key });
  assert.equal(opened.length, 1);
  assert.equal(
    opened[0].url,
    "https://www.bilibili.com/video/BV0000000001/?p=1",
  );
  const native = {Action:"jump", Item:"BV0000000001:1", NativeWatch:true, WatchOID:"901"};
  for (const bad of ["1&x=2","-1","https://example.org/","1/"]) {
    await assert.rejects(read({...native,WatchOID:bad}));
  }
  assert.equal(opened.length, 1);
  await read(native);
  assert.equal(opened[1].url,"https://www.bilibili.com/list/watchlater?oid=901&bvid=BV0000000001");
  console.log(
    "Worker without DOM: profile, favorites, direct play and invalid destination OK",
  );
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
