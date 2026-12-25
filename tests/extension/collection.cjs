// Local allowlist fixtures only. Never talk to the account service from tests.
const assert = require("node:assert/strict");
global.location = new URL("https://www.bilibili.com/video/BV0000000001/");
let posts = 0,
  views = 0,
  mid = 19,
  token = "fixture",
  concurrentRemoval = false,
  lost = false,
  lag = null,
  commit = false,
  code = 0;
global.cookieStore = {
  get: async (n) => {
    assert.equal(n, "bili_jct");
    return { value: token };
  },
};
const bv = "BV0000000001",
  key = bv + ":1",
  valid = { bvid: bv, title: "Shared film", aid: 57 };
let list = [valid, { bvid: "BV0000000002", title: "Keep", aid: 58 }];
const reply = (data) => ({ ok: true, json: async () => ({ code: 0, data }) });
global.fetch = async (url, o) => {
  const u = new URL(url);
  assert.equal(u.origin, "https://api.bilibili.com");
  if (u.pathname.endsWith("/view")) {
    views++;
    assert.equal(u.searchParams.get("bvid"), bv);
    return reply({
      bvid: bv,
      pages: [1, 2].map((page) => ({ page, part: "P" + page })),
      ugc_season: {
        title: "demo",
        sections: [
          { title: "A", episodes: [valid, valid] },
          { title: "B", episodes: [list[1], { bvid: "url" }] },
        ],
      },
    });
  }
  assert.equal(o.credentials, "include");
  if (u.pathname.endsWith("/nav")) return reply({ isLogin: true, mid });
  if (u.pathname.endsWith("/toview")) {
    if (lag) {
      const stale = lag;
      lag = null;
      return reply({ list: stale, count: stale.length });
    }
    return reply({ list, count: list.length });
  }
  assert.equal(u.pathname, "/x/v2/history/toview/del");
  assert.equal(o.method, "POST");
  assert.equal(o.redirect, "error");
  assert.deepEqual(Object.fromEntries(o.body), { aid: "57", csrf: "fixture" });
  posts++;
  if (lost) lag = list;
  if (code === 0 && commit) list = list.filter((r) => r.aid !== 57);
  if (concurrentRemoval) list = list.filter((r) => r.aid !== 58);
  if (lost) throw Error("lost POST response");
  return { ok: true, json: async () => ({ code }) };
};
require("../../ui/extension/account.js");
const { read, addLater } = global.yaoAccount;
(async () => {
  await assert.rejects(read("findSeries", "https://example.org/", 1));
  const r = await read("findSeries", key, 1);
  assert.equal(r.parts.length, 2);
  assert.equal(r.parts[1].key, bv + ":2");
  assert.deepEqual(
    r.season.map((i) => i.section),
    ["A", "B"],
  );
  assert.equal((await read("findSeries", bv + ":2", 1)).source, bv + ":2");
  assert.equal(views, 1);
  const snapshot = await read("reviewWatch", "", 1);
  assert.equal(snapshot.actor, "19");
  await assert.rejects(addLater(key, "", true), /确认/);
  await assert.rejects(addLater(key, "18", true), /变更/);
  list[0] = { ...valid, aid: "57,58" };
  await assert.rejects(addLater(key, "19", true), /编号/);
  list[0] = valid;
  assert.equal(posts, 0);
  code = -412;
  await assert.rejects(addLater(key, "19", true), /-412/);
  code = 0;
  await assert.rejects(addLater(key, "19", true), /尚未确认/);
  commit = true;
  const result = await addLater(key, "19", true);
  assert.equal(result.verified, true);
  assert.equal(result.rows.length, 1);
  assert.equal(list[0].aid, 58);
  assert(!JSON.stringify(result).includes(token));
  await addLater(key, "19", true);
  assert.equal(posts, 3);
  list.unshift(valid);
  lost = true;
  assert.deepEqual(await addLater(key, "19", true), result);
  assert.equal(posts, 4);
  lost = false;
  list.unshift(valid);
  concurrentRemoval = true;
  await assert.rejects(addLater(key, "19", true), /其他稿件同时被移除/);
  assert.equal(posts, 5);
  console.log(
    "Collection resolve, multi-P, cache, viewer mismatch, aid scope, rate denial, readback and idempotent delete passed",
  );
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
