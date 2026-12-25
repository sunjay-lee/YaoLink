const assert = require("node:assert/strict");
global.location = new URL("https://www.bilibili.com/video/BV0000000001/");
const raw = {
  bvid: "BV0000000001",
  pic: "//i0.hdslb.com/bfs/example.jpg",
  title: '新<em class="keyword">镜头</em> &amp; 灯光',
  duration: "62:15",
  author: "测试",
  type: "video",
  play: 100,
};
const word = "摄影 & 构图";
global.fetch = async (url, o) => {
  const u = new URL(url);
  assert.equal(o.method, "GET");
  assert.equal(o.credentials, "include");
  assert.equal(u.origin, "https://api.bilibili.com");
  let data;
  if (u.pathname.endsWith("search/type")) {
    assert.equal(u.searchParams.get("keyword"), word);
    assert.equal(u.searchParams.get("page"), "2");
    data = {
      numPages: 3,
      result: [raw, raw, { ...raw, type: "live", bvid: "BV0000000002" }],
    };
  } else {
    assert.equal(u.searchParams.get("fresh_idx"), "2");
    data = {
      item: [
        { ...raw, type: null, duration: 123, goto: "av" },
        { ...raw, type: null, goto: "live", bvid: "BV0000000003" },
      ],
    };
  }
  return { ok: true, json: async () => ({ code: 0, data }) };
};
require("../../ui/extension/account.js");
async function run() {
  const { read } = global.yaoAccount;
  const a = await read("search", word, 2);
  assert.equal(a.rows.length, 1);
  assert.equal(a.rows[0].title, "新镜头 & 灯光");
  assert.equal(a.rows[0].seconds, 3735);
  assert.match(a.rows[0].image, /^https:\/\/i0.hdslb.com\//);
  assert.equal(a.more, true);
  const r = await read("recommend", "", 2);
  assert.equal(r.rows.length, 1);
  assert.equal(r.rows[0].seconds, 123);
  await assert.rejects(read("search", " ", 1), /关键词/);
  console.log("Search, recommendations, credentials, paging and filtering OK");
}
run().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
