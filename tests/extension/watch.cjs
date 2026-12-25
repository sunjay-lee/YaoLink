const assert = require("node:assert/strict");
global.location = new URL("https://www.bilibili.com/video/BV0000000001/");
const secret = "fixture-csrf-only";
global.cookieStore = {
  get: async (n) => {
    assert.equal(n, "bili_jct");
    return { value: secret };
  },
};
const bvid = "BV0000000002",
  key = bvid + ":3";
let count = 0,
  list = [],
  code = 0,
  commit = true;
global.fetch = async (url, init) => {
  assert.equal(init.credentials, "include");
  if (String(url).endsWith("/nav"))
    return {
      ok: true,
      json: async () => ({ code: 0, data: { isLogin: true, mid: 42 } }),
    };
  const path = "https://api.bilibili.com/x/v2/history/toview";
  if (init.method === "GET") {
    assert.equal(url, path);
    return { ok: true, json: async () => ({ code: 0, data: { list } }) };
  }
  assert.equal(init.method, "POST");
  assert.equal(url, path + "/add");
  assert.equal(init.redirect, "error");
  assert.deepEqual(Object.fromEntries(init.body), { bvid, csrf: secret });
  count++;
  if (commit && code === 0)
    list = [
      { bvid, title: "A" },
      { bvid, title: "B" },
    ];
  return { ok: true, json: async () => ({ code }) };
};
require("../../ui/extension/account.js");
const { read, addLater } = global.yaoAccount;
(async () => {
  await assert.rejects(addLater("https://example.org/"), /不能添加/);
  assert.deepEqual(await read("watchQueue", "", 1), { actor: "42", rows: [] });
  const a = await addLater(key);
  assert.ok(a.verified);
  assert.equal(a.actor, "42");
  assert.equal(a.rows.length, 1);
  assert.equal(a.rows[0].key, bvid + ":1");
  assert.ok(!JSON.stringify(a).includes(secret));
  assert.deepEqual(await addLater(key), a);
  assert.equal(count, 1);
  list = [];
  code = 90001;
  await assert.rejects(addLater(key), /已满/);
  code = -101;
  await assert.rejects(addLater(key), /登录/);
  code = 0;
  commit = false;
  await assert.rejects(addLater(key), /尚未确认/);
  global.cookieStore.get = async () => null;
  await assert.rejects(addLater(key), /登录/);
  assert.equal(count, 4);

  // Exercise the two concurrent read pairs and ensure recovery never writes twice.
  async function verify(scenario, error, expectedReads) {
    let posts = 0,
      reads = 0,
      viewers = 0,
      active = 0;
    const events = [];
    global.cookieStore.get = async () => ({
      value: scenario === "rotated" && reads ? "replacement" : secret,
    });
    global.fetch = async (url, init) => {
      const path = new URL(url).pathname;
      if (init.method === "POST") {
        posts++;
        events.push("post");
        assert.equal(path, "/x/v2/history/toview/add");
        if (scenario === "lost") throw Error("lost response");
        if (scenario === "blocked") return { ok: false, status: 429 };
        return { ok: true, json: async () => ({ code: 0 }) };
      }
      const nav = path.endsWith("/nav");
      if (nav) viewers++;
      else reads++;
      events.push(++active);
      await Promise.resolve();
      active--;
      const response = (data) => ({
        ok: true,
        json: async () => ({ code: 0, data }),
      });
      if (nav) {
        if (posts && scenario === "denied")
          return { ok: true, json: async () => ({ code: -412 }) };
        return response({
          isLogin: true,
          mid: posts && scenario === "switched" ? 99 : 42,
        });
      }
      if (
        posts &&
        (scenario === "denied" || (scenario === "offline" && reads === 2))
      )
        throw Error("network unavailable");
      const visible =
        posts && scenario !== "never" && !(scenario === "late" && reads === 2);
      return response({ list: visible ? [{ bvid, title: "A" }] : [] });
    };
    if (error) await assert.rejects(addLater(key), error);
    else assert.deepEqual(await addLater(key), a);
    assert.equal(posts, scenario === "rotated" ? 0 : 1);
    assert.equal(reads, expectedReads);
    assert.equal(viewers, reads);
    assert.deepEqual(
      events.filter((x) => x !== "post"),
      Array.from({ length: reads }, () => [1, 2]).flat(),
    );
  }
  await verify("lost", null, 2);
  await verify("late", null, 3);
  await verify("offline", null, 3);
  await verify("denied", /-412/, 2);
  await verify("switched", /账号已变更/, 2);
  await verify("rotated", /登录状态变化/, 1);
  await verify("blocked", /429/, 1);
  await verify(
    "never",
    (e) => e.message.includes("尚未确认") && !e.message.includes("刷新"),
    4,
  );
  console.log(
    "Watch later: add, P mapping, parallel reads, lost reply, delayed visibility, bounded verification, session changes and denials passed",
  );
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
