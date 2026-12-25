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
  assert.deepEqual(await read("watchQueue", "", 1), { rows: [] });
  const a = await addLater(key);
  assert.ok(a.verified);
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
  console.log(
    "Watch later: explicit add, P mapping, readback, duplicates, denied/full/unverified all passed",
  );
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
