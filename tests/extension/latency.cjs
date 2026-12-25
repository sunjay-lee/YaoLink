// Exercise the packaged worker with deferred reads, synthetic local messages
// and a fake clock. No test code opens a socket, tab or user profile.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const path = require("node:path");
const worker = fs.readFileSync(
  path.join(__dirname, "../../ui/extension/worker.js"),
  "utf8",
);
const drain = () => new Promise((resolve) => setImmediate(resolve));
function pending() {
  let resolve, reject;
  const promise = new Promise((r, e) => {
    resolve = r;
    reject = e;
  });
  return { promise, resolve, reject };
}
function create(cold = false) {
  const event = { addListener() {} };
  const polls = [],
    results = [],
    calls = [],
    timers = [];
  const client = "0123456789abcdef01234567";
  function run(action) {
    const p = pending();
    calls.push({ action, ...p });
    return p.promise;
  }
  let failResponse = false;
  vm.runInNewContext(worker, {
    chrome: {
      alarms: { onAlarm: event },
      action: { onClicked: event },
      storage: {
        session: { get: async () => ({ client, slot: cold ? null : 7 }) },
      },
      runtime: { onMessage: event, onStartup: event, onInstalled: event },
      tabs: {
        onRemoved: event,
        sendMessage: async (id, cmd) => {
          if (id !== 7) throw Error("wrong tab");
          return cmd.Action === "read" ? { Site: "哔哩哔哩" } : run(cmd.Action);
        },
      },
    },
    AbortSignal,
    crypto: require("node:crypto").webcrypto,
    importScripts() {},
    yaoAccount: { read: run },
    setTimeout(fn, ms) {
      timers.push({ fn, ms });
    },
    fetch: async (url, opt) => {
      if (
        url !== "http://127.0.0.1:39821/bridge" ||
        opt.credentials !== "omit" ||
        opt.redirect !== "error"
      )
        throw Error("unexpected request");
      const msg = JSON.parse(opt.body);
      if (msg.resultOnly) {
        results.push(msg);
        if (failResponse) {
          failResponse = false;
          throw Error("offline");
        }
        return { ok: true };
      }
      const p = pending();
      polls.push({ msg, ...p });
      return p.promise;
    },
  });
  async function send(action, key, enabled = true) {
    await drain();
    assert.equal(polls.length, 1, "worker did not return to the command poll");
    const poll = polls.shift();
    assert.equal(poll.msg.client, client);
    const reply = { cmd: { ID: "bili", Action: action }, key };
    if (enabled) reply.resultOnly = true;
    poll.resolve({ ok: true, json: async () => reply });
    await drain();
    return poll.msg;
  }
  return {
    client,
    calls,
    polls,
    results,
    send,
    timers,
    failOnce() {
      failResponse = true;
    },
  };
}
(async () => {
  const x = create();
  await x.send("popular", "slow");
  await x.send("ranking", "first");
  await x.send("updates", "canceled");
  await x.send("history", "queued");
  await x.send("jump", "move");
  assert.deepEqual(
    x.calls.map((c) => c.action),
    ["popular", "ranking", "jump"],
  );
  assert.equal(x.results.length, 1);
  assert.equal(x.results[0].key, "canceled");
  assert.match(x.results[0].error, /替换/);
  x.calls[2].resolve({ data: { opened: "BV0000000001:1" } });
  await drain();
  assert.equal(x.polls[0].msg.key, "move");
  assert.equal(x.polls[0].msg.data.opened, "BV0000000001:1");
  x.calls[1].resolve({ data: { rows: [] } });
  await drain();
  assert.equal(x.calls[3].action, "history");
  x.calls[3].reject(Error("navigated"));
  await drain();
  assert.ok(x.results[2].error);
  x.calls[0].resolve({ data: { rows: [1, 2] } });
  await drain();
  assert.deepEqual(
    x.results.map((m) => m.key),
    ["canceled", "first", "queued", "slow"],
  );
  assert.deepEqual(x.results[3], {
    client: x.client,
    resultOnly: true,
    key: "slow",
    data: { rows: [1, 2] },
    error: "",
  });
  for (const msg of x.results) {
    for (const field of ["tabs", "closed", "trigger", "version"])
      assert.ok(!(field in msg));
  }
  assert.equal(x.polls.length, 1, "result callback must not open another poll");

  // Folder listing and favorites share an authorization cache. A different
  // channel can run concurrently while favorites waits for folders.
  const f = create(true);
  await f.send("folders", "dir");
  await f.send("favorites", "list");
  await f.send("search", "search");
  assert.deepEqual(
    f.calls.map((c) => c.action),
    ["folders", "search"],
  );
  f.calls[0].resolve({ folders: [] });
  await drain();
  assert.equal(f.calls[2].action, "favorites");
  await f.send("recommend", "late");
  f.timers.filter((t) => t.ms === 350).forEach((t) => t.fn());
  await drain();
  assert.equal(f.results[1].key, "late");
  assert.match(f.results[1].error, /繁忙/);
  f.failOnce();
  f.calls[1].resolve({ rows: [] });
  await drain();
  f.calls[2].resolve({ rows: [] });
  await drain();
  await f.send("recommend", "again");
  assert.deepEqual(
    f.calls.map((c) => c.action),
    ["folders", "search", "favorites", "recommend"],
  );
  assert.deepEqual(
    f.results.map((m) => m.key),
    ["dir", "late", "search", "list"],
  );

  // Old desktops must receive feed results in-band. Even a spurious
  // resultOnly flag cannot release writes or account checks out of order.
  const serial = create();
  for (const action of [
    "search",
    "reviewWatch",
    "watchQueue",
    "addLater",
    "dropLater",
    "findSeries",
    "playlist",
    "toggle",
  ]) {
    await serial.send(action, action, action !== "search");
    assert.equal(serial.polls.length, 0);
    const task = serial.calls.at(-1);
    assert.equal(task.action, action);
    task.resolve({ data: { ok: true } });
    await drain();
    assert.equal(serial.polls[0].msg.key, action);
    assert.equal(serial.results.length, 0);
  }
  console.log(
    "Deferred browser feeds, immediate jump, folder serialization, bounded queue, lost reply and legacy bridge passed",
  );
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
