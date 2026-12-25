// Exercise account parsing in the same isolated environment as the worker.
const assert = require("node:assert/strict");
global.location = new URL("https://www.bilibili.com/video/BV0000000001/");
let deny = false,
  calls = 0;
function post(index, when, uid = 42) {
  return {
    type: "DYNAMIC_TYPE_AV",
    modules: {
      module_author: { name: "测试 UP", mid: uid, pub_ts: when },
      module_dynamic: {
        major: {
          archive: {
            title: "新视频 " + index,
            bvid: "BV" + String(index).padStart(10, "0"),
            cover: "https://i0.hdslb.com/bfs/thumb.jpg",
            duration_text: "03:09",
          },
        },
      },
    },
    text: "private text that must not be sent",
  };
}
const result = (data, code = 0) => ({
  ok: true,
  json: async () => ({ code, data }),
});
global.fetch = async (url, opts) => {
  calls++;
  const u = new URL(url),
    q = u.searchParams;
  assert.equal(u.origin, "https://api.bilibili.com");
  assert.equal(opts.credentials, "include");
  assert.equal(opts.method, "GET");
  if (deny) return result(null, -101);
  if (u.pathname.endsWith("/feed/all")) {
    assert.equal(q.get("type"), "video");
    if (q.has("offset")) {
      assert.equal(q.get("offset"), "older-private");
      return result({ items: [post(3, 8)], has_more: false });
    }
    return result({
      items: [
        post(1, 12),
        post(2, 15),
        post(1, 12),
        { ...post(3, 16), orig: post(3, 16) },
        { type: "DYNAMIC_TYPE_WORD" },
        { type: "DYNAMIC_TYPE_LIVE_RCMD" },
      ],
      has_more: true,
      offset: "older-private",
    });
  }
  throw Error("Unexpected endpoint");
};
require("../../ui/extension/account.js");
(async () => {
  const read = yaoAccount.read;
  const u = await read("updates", "", 1);
  assert.deepEqual(
    u.rows.map((x) => x.key),
    ["BV0000000002:1", "BV0000000001:1"],
  );
  assert.equal(u.rows[0].seconds, 189);
  assert.equal(u.rows[0].author, "测试 UP");
  assert.equal("mid" in u.rows[0], false);
  assert.match(u.rows[0].image, /hdslb.com/);
  assert.doesNotMatch(JSON.stringify(u), /private/);
  assert.match(u.next, /^[a-f0-9]{32}$/);
  assert.equal((await read("updates", u.next, 2)).more, false);
  const reads = calls;
  await assert.rejects(read("space", "42", 1), /不支持的来源/);
  await assert.rejects(read("updates", u.next, 3), /过期/);
  assert.equal(calls, reads);
  deny = true;
  await assert.rejects(read("updates", "", 1), /登录/);
  console.log(
    "Updates only, author labels, filtering, pagination, retired operation and account errors OK",
  );
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
