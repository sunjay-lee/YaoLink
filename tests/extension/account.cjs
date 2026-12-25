// Run locally with Node 20+. No network access or real accounts.
const assert = require("node:assert/strict");
global.location = new URL("https://www.bilibili.com/video/BV0000000001/");
let logged = false;
const good = {
  bvid: "BV0000000001",
  pic: "http://i0.hdslb.com/bfs/test.jpg?private",
  title: "video",
  owner: { name: "u" },
  private: "sensitive",
  duration: 11,
};
global.fetch = async (url, opt) => {
  const u = new URL(url);
  assert.equal(u.origin, "https://api.bilibili.com");
  assert.equal(opt.credentials, "include");
  assert.equal(opt.method, "GET");
  const data = {
    "/x/web-interface/nav": { isLogin: true, mid: 315, token: "sensitive" },
    "/x/v3/fav/folder/created/list-all": {
      list: [{ id: 56, title: "folder", media_count: 24, mid: 315 }],
    },
    "/x/v3/fav/resource/list": {
      medias: [
        { ...good, type: 2 },
        { ...good, type: 12 },
        { ...good, attr: 9 },
        { ...good, bvid: "bad" },
      ],
      has_more: true,
    },
    "/x/v2/history/toview": {
      list: [
        ...Array(20).fill(good),
        { ...good, pic: "https://example.com/bfs/1.png" },
      ],
    },
  }[u.pathname];
  assert.ok(data);
  return {
    ok: true,
    json: async () => (logged ? { code: 0, data } : { code: -101 }),
  };
};
require("../../ui/extension/account.js");
async function run() {
  const { read } = global.yaoAccount;
  for (const name of ["folders", "later"])
    await assert.rejects(read(name, "", 1), /登录/);
  logged = true;
  await assert.rejects(read("favorites", "56", 1), /目录/);
  const f = await read("folders");
  assert.deepEqual(f.folders, [{ id: "56", title: "folder", count: 24 }]);
  await assert.rejects(read("favorites", "99", 1), /目录/);
  const v = await read("favorites", "56", 1);
  assert.ok(v.more);
  assert.equal(v.rows.length, 1);
  assert.match(v.rows[0].image, /^https:\/\/i0.hdslb.com\/bfs\//);
  assert.doesNotMatch(JSON.stringify(v), /sensitive|private/);
  const l = await read("later", "", 2);
  assert.equal(l.rows.length, 1);
  assert.equal(l.rows[0].image, "");
  assert.equal(l.more, false);
  logged = false;
  await assert.rejects(read("folders"), /登录/);
  await assert.rejects(read("favorites", "56", 1), /目录/);
  console.log("Account tests passed");
}
run().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
