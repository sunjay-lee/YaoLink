// Synthetic fixtures. No Bilibili account or network needed.
const assert = require("node:assert/strict");
global.location = new URL("https://www.bilibili.com/video/BV0000000001/");
const raw = {
  bvid: "BV0000000001",
  pic: "https://i0.hdslb.com/bfs/demo/1.jpg",
  owner: { name: "demo" },
  title: "Example",
  stat: { view: 43 },
  duration: 81,
};
let calls = 0;
global.fetch = async (url, opts) => {
  const u = new URL(url);
  assert.equal(u.origin, "https://api.bilibili.com");
  assert.equal(opts.method, "GET");
  const history = u.pathname.endsWith("/history/cursor");
  assert.equal(opts.credentials, history ? "include" : "omit");
  const q = u.searchParams;
  let data;
  if (history) {
    const row = {
      history: { business: "archive", bvid: raw.bvid, page: 3, part: "Third" },
      title: "test",
      cover: raw.pic,
      duration: 81,
      progress: 39,
      author_mid: "private",
      is_finish: 1,
    };
    if (q.has("max")) {
      assert.equal(q.get("max"), "180");
      assert.equal(q.get("view_at"), "4321");
      data = { list: [{ ...row, progress: -1 }] };
    } else
      data = {
        list: [
          row,
          { history: { business: "article" } },
          { ...row, history: { business: "archive", bvid: "invalid" } },
        ],
        cursor: { max: 180, business: "archive", view_at: 4321 },
      };
  } else if (u.pathname.endsWith("/popular")) {
    assert.equal(q.get("pn"), "2");
    data = { list: [raw], no_more: true };
  } else {
    assert.equal(q.get("rid"), "3");
    calls++;
    data = { list: Array(22).fill(raw) };
  }
  return { ok: true, json: async () => ({ code: 0, data }) };
};
require("../../ui/extension/account.js");
async function run() {
  const { read } = global.yaoAccount;
  const first = await read("history", "", 1);
  assert.equal(first.rows.length, 1);
  assert.equal(first.rows[0].key, raw.bvid + ":3");
  assert.equal(first.rows[0].progress, 39);
  assert.equal(first.rows[0].done, false);
  assert.doesNotMatch(JSON.stringify(first), /private|author_mid|view_at/);
  const last = await read("history", first.next, 2);
  assert.equal(last.rows[0].done, true);
  assert.equal(last.more, false);
  await assert.rejects(read("history", "badcursor", 2), /更新/);
  const pop = await read("popular", "", 2);
  assert.equal(pop.rows[0].views, 43);
  assert.equal(pop.more, false);
  const board = await read("ranking", "3", 1);
  assert.equal(board.rows.length, 20);
  assert.equal(board.more, true);
  const page = await read("ranking", "3", 2);
  assert.equal(page.rows[0].rank, 21);
  assert.equal(calls, 1);
  await assert.rejects(read("ranking", "999", 1), /分区/);
  console.log("History mapping, paging and discovery tests passed");
}
run().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
