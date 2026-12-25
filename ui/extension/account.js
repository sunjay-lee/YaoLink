// Shared by the isolated Bilibili content script and the packaged extension worker.
// The opt-in account write path uses only the first-party CSRF field. Session credentials stay in the browser.
(() => {
  if (
    (!(
      location.protocol === "chrome-extension:" &&
      typeof importScripts === "function"
    ) &&
      location.origin !== "https://www.bilibili.com") ||
    globalThis.yaoAccount
  )
    return;
  const text = (v, n = 160) =>
    String(v ?? "")
      .trim()
      .slice(0, n);
  const size = 20;
  let allowedFolders = new Set();
  function thumbnail(value) {
    try {
      const url = new URL(value, "https://www.bilibili.com/");
      if (
        !/^https?:$/.test(url.protocol) ||
        !/^([a-z0-9-]+\.)+(hdslb\.com|biliimg\.com)$/.test(url.hostname) ||
        !url.pathname.startsWith("/bfs/") ||
        url.pathname.length > 300
      )
        return "";
      return (
        "https://" +
        url.hostname +
        url.pathname.split("@")[0] +
        "@240w_135h_1c.webp"
      );
    } catch {
      return "";
    }
  }
  class TransientRead extends Error {}
  const temporaryStatus = (status) =>
    [408, 500, 502, 503, 504].includes(status);
  async function get(path, params, signal, personal = true) {
    const u = new URL(path, "https://api.bilibili.com");
    u.search = new URLSearchParams(params);
    let r, j;
    try {
      r = await fetch(u.href, {
        method: "GET",
        mode: "cors",
        credentials: personal ? "include" : "omit",
        cache: "no-store",
        redirect: "error",
        signal,
      });
      if (r.ok || temporaryStatus(r.status)) j = await r.json();
    } catch {
      throw new TransientRead("读取超时或网络受限，请在电脑上检查 B 站页面");
    }
    if (
      !r.ok &&
      temporaryStatus(r.status) &&
      (!j?.code || !Number.isInteger(j.code))
    )
      throw new TransientRead("B 站暂时无法提供列表，请稍后重试");
    if (j?.code === -101)
      throw Error(
        "请确认加载扩展的浏览器已登录 B 站。若已登录，请检查扩展站点权限或刷新 B 站页面。",
      );
    if (!j || j.code !== 0) {
      const code = j?.code ?? r.status;
      throw Error("B 站暂时无法提供列表（" + code + "），请稍后重试");
    }
    return j.data || {};
  }
  function card(r) {
    const bv = r.bvid || r.bv_id;
    if (
      !/^BV[a-zA-Z0-9]{10}$/.test(bv) ||
      (r.type && Number(r.type) !== 2) ||
      Number(r.attr) === 9 ||
      r.state < 0 ||
      r.title === "已失效视频"
    )
      return null;
    return {
      key: bv + ":1",
      title: text(r.title) || bv,
      author: text(r.upper?.name || r.owner?.name, 60),
      image: thumbnail(r.cover || r.pic),
      seconds: Math.max(0, Math.trunc(Number(r.duration) || 0)),
    };
  }
  // Cursor values stay in the current tab. Phones get an opaque page handle.
  const pages = new Map();
  const ranks = new Set([
    "0",
    "1",
    "3",
    "4",
    "5",
    "36",
    "188",
    "160",
    "181",
    "129",
  ]);
  const number = (v) => (Number.isSafeInteger(+v) && +v > 0 ? +v : 0);
  function historyCard(r) {
    const h = r.history || {};
    if (h.business !== "archive") return null;
    const v = card({
      bvid: h.bvid,
      title: r.title,
      cover: r.cover,
      duration: r.duration,
      owner: { name: r.author_name },
    });
    if (!v) return null;
    const page = number(h.page) || 1;
    if (page > 99999) return null;
    const done =
      +r.progress === -1 || (v.seconds > 0 && +r.progress >= v.seconds);
    return {
      ...v,
      key: h.bvid + ":" + page,
      part: text(h.part, 90),
      page,
      done,
      progress: done ? 0 : number(r.progress),
      viewed: number(r.view_at),
    };
  }
  async function historyPage(item, page, signal) {
    const cursor = page === 1 ? {} : pages.get(item);
    if (!cursor) throw Error("历史记录已更新，请从第一页重试");
    const d = await get(
      "/x/web-interface/history/cursor",
      { type: "archive", ps: size, ...cursor },
      signal,
    );
    const raw = d.list || [],
      rows = raw.map(historyCard).filter(Boolean);
    let next = "";
    const c = d.cursor;
    if (
      raw.length &&
      number(c?.view_at) &&
      c.business === "archive" &&
      number(c.max) &&
      (cursor.max !== +c.max || cursor.view_at !== +c.view_at)
    ) {
      next = crypto.randomUUID().replaceAll("-", "");
      if (pages.size >= 256) pages.delete(pages.keys().next().value);
      pages.set(next, {
        max: +c.max,
        view_at: +c.view_at,
        business: "archive",
      });
    }
    return { rows, next, more: !!next, page };
  }
  function discoverCard(r) {
    const v = card(r);
    return v && { ...v, views: number(r.stat?.view) };
  }
  let board = null;
  async function discovery(action, item, page, signal) {
    if (action === "popular") {
      const d = await get(
        "/x/web-interface/popular",
        { pn: page, ps: size },
        signal,
        false,
      );
      const raw = d.list || [];
      return {
        rows: raw.map(discoverCard).filter(Boolean),
        page,
        more: !!raw.length && !(d.no_more ?? raw.length < size),
      };
    }
    if (!ranks.has(item) || page > 5) throw Error("请选择有效的排行榜分区");
    let b = board;
    if (!b || b.rid !== item || page === 1 || Date.now() - b.time > 120000) {
      const d = await get(
        "/x/web-interface/ranking/v2",
        { rid: item, type: "all" },
        signal,
        false,
      );
      const all = (d.list || [])
        .slice(0, 100)
        .map((r, i) => {
          const v = discoverCard(r);
          return v && { ...v, rank: i + 1 };
        })
        .filter(Boolean);
      board = b = { time: Date.now(), rid: item, all };
    }
    return {
      rows: b.all.slice((page - 1) * size, page * size),
      page,
      more: b.all.length > page * size,
      total: b.all.length,
    };
  }
  function plainTitle(value) {
    return text(
      String(value ?? "")
        .replace(/<[^>]*>/g, "")
        .replace(
          /&(?:amp|quot|lt|gt|#39|nbsp);/g,
          (s) =>
            ({
              "&amp;": "&",
              "&quot;": '"',
              "&lt;": "<",
              "&gt;": ">",
              "&#39;": "'",
              "&nbsp;": " ",
            })[s],
        ),
    );
  }
  function searchCard(raw) {
    if (raw.type !== "video" || raw.is_ad || raw.ad_info) return null;
    const times = String(raw.duration || 0).split(":");
    const duration =
      times.length <= 3 && times.every((s) => /^\d+$/.test(s))
        ? times.reduce((n, s) => n * 60 + Number(s), 0)
        : 0;
    const row = card({
      bvid: raw.bvid,
      title: plainTitle(raw.title),
      duration,
      pic: raw.pic,
      owner: { name: raw.author },
    });
    return row && { ...row, views: number(raw.play) };
  }
  function unique(rows) {
    const seen = new Set();
    return rows
      .filter((v) => v && !seen.has(v.key) && seen.add(v.key))
      .slice(0, 20);
  }
  async function explore(action, item, page, signal) {
    if (action === "search") {
      const keyword = String(item || "").trim();
      if (!keyword || [...keyword].length > 80 || page > 50)
        throw Error("请输入 1 至 80 个字的关键词");
      const d = await get(
        "/x/web-interface/wbi/search/type",
        { search_type: "video", keyword, page },
        signal,
      );
      const list = d.result || [];
      const rows = unique(list.map(searchCard));
      return {
        rows,
        page,
        more:
          page < 50 &&
          (d.numPages != null ? page < Number(d.numPages) : list.length >= 20),
        total: number(d.numResults),
      };
    }
    const d = await get(
      "/x/web-interface/wbi/index/top/feed/rcmd",
      {
        ps: 20,
        fresh_type: page === 1 ? 3 : 4,
        fresh_idx: page,
        fresh_idx_1h: page,
      },
      signal,
    );
    const rows = unique(
      (d.item || [])
        .filter((r) => r.goto === "av" && !r.ad_info && !r.is_ad)
        .map(discoverCard),
    );
    if (!rows.length) throw Error("暂无可播放的首页推荐，请稍后再试");
    return { rows, page, more: false };
  }
  // Only plain video cards cross the LAN. Browser cursors, text posts, reposts
  // and account credentials stay in the extension.
  const timelines = new Map();
  function durationSeconds(value) {
    const fields = String(value || 0).split(":");
    return fields.length <= 3 && fields.every((s) => /^\d+$/.test(s))
      ? fields.reduce((n, x) => n * 60 + Number(x), 0)
      : 0;
  }
  function postCard(post) {
    if (!post || post.orig || (post.type && post.type !== "DYNAMIC_TYPE_AV"))
      return null;
    const author = post.modules?.module_author;
    const clip = post.modules?.module_dynamic?.major?.archive;
    if (!clip || !/^[1-9][0-9]{0,19}$/.test(String(author?.mid ?? "")))
      return null;
    const v = card({
      bvid: clip.bvid,
      title: plainTitle(clip.title),
      owner: { name: author.name },
      cover: clip.cover,
      duration: durationSeconds(clip.duration_text),
    });
    return v && { ...v, published: number(author.pub_ts) };
  }
  async function timeline(item, page, signal) {
    const state = page === 1 ? { offset: "", page: 1 } : timelines.get(item);
    if (!state || state.page !== page)
      throw Error("分页信息已过期，请刷新列表");
    const params = { type: "video", platform: "web" };
    if (state.offset) params.offset = state.offset;
    const d = await get("/x/polymer/web-dynamic/v1/feed/all", params, signal);
    if (!Array.isArray(d.items))
      throw Error("动态列表暂不可用，请检查电脑端的 B 站登录状态");
    // Handle small overlaps at the boundary, without sharing state between cursors.
    const seen = new Set(state.previousKeys || []);
    const rows = d.items
      .map(postCard)
      .filter((v) => v && !seen.has(v.key) && seen.add(v.key))
      .sort((a, b) => b.published - a.published);
    const offset = text(d.offset || "", 128);
    let next = "";
    if (d.has_more && offset && offset !== state.offset && page < 10000) {
      next = crypto.randomUUID().replaceAll("-", "");
      if (timelines.size >= 256)
        timelines.delete(timelines.keys().next().value);
      timelines.set(next, {
        offset,
        page: page + 1,
        previousKeys: [...seen].slice(-80),
      });
    }
    return { rows, next, more: !!next, page };
  }
  function oid(value) {
    return (typeof value === "string" || Number.isSafeInteger(value)) &&
      /^[1-9][0-9]{0,18}$/.test(String(value))
      ? String(value)
      : "";
  }
  // The desktop authorizes the BV against the account snapshot. Only a
  // numeric aid and the selected BV may be passed to the first-party page.
  async function watchAddress(key, id) {
    if (!/^BV[A-Za-z0-9]{10}:1$/.test(key) || (id && !oid(id)))
      throw Error("稍后再看稿件编号无效，请刷新");
    const bvid = key.split(":")[0];
    let aid = oid(id);
    if (!aid) {
      const info = await get(
        "/x/web-interface/view",
        { bvid },
        AbortSignal.timeout(1750),
        false,
      );
      if (info.bvid === bvid) aid = oid(info.aid);
    }
    if (!aid) throw Error("无法定位稍后再看稿件，请刷新列表");
    return (
      "https://www.bilibili.com/list/watchlater?oid=" + aid + "&bvid=" + bvid
    );
  }
  async function watchRows(signal, lookup) {
    const d = await get("/x/v2/history/toview", {}, signal);
    if (!Array.isArray(d.list) && !(d.count === 0 && d.list == null))
      throw new TransientRead("稍后再看响应格式异常");
    if (
      d.has_more === true ||
      d.has_more === 1 ||
      Number(d.count) > (d.list?.length || 0)
    )
      throw new TransientRead("稍后再看返回不完整，请稍后重试");
    const seen = new Set();
    const rows = [];
    for (const entry of d.list || []) {
      if (!entry) continue;
      const aid = oid(entry.aid);
      if (lookup && aid) {
        const bv = entry.bvid || entry.bv_id;
        if (lookup.has(bv) && lookup.get(bv) !== aid)
          throw Error("稿件编号不一致，请刷新");
        lookup.set(bv, aid);
      }
      const row = card(entry);
      if (!row || seen.has(row.key)) continue;
      seen.add(row.key);
      if (aid) row.oid = aid;
      rows.push(row);
    }
    return rows;
  }
  // Invoked explicitly by a paired remote, after the desktop checks the
  // write grant and catalog. Only the site's CSRF field is needed here.
  // It never crosses the extension messaging or LAN boundary.
  async function viewer(signal) {
    const me = await get("/x/web-interface/nav", {}, signal);
    if (!me.isLogin || !/^[1-9][0-9]{0,18}$/.test(String(me.mid)))
      throw Error("请先在电脑登录 B 站");
    return String(me.mid);
  }
  // Keep permanent errors (including rejection, rate limiting and login
  // changes) visible even if the other concurrent read had a network error.
  function unavailable(error) {
    if (error instanceof TransientRead) return null;
    throw error;
  }
  async function addLater(key, actor = "", drop = false) {
    if (
      location.origin !== "https://www.bilibili.com" ||
      !/^BV[A-Za-z0-9]{10}:[1-9][0-9]{0,4}$/.test(key)
    )
      throw Error("当前页面不能添加此视频");
    const bvid = key.split(":")[0];
    const budget = 6100;
    const deadline = performance.now() + budget;
    const signal = AbortSignal.timeout(budget);
    const remaining = () => Math.floor(deadline - performance.now());
    if (!globalThis.cookieStore)
      throw Error("请更新电脑 Edge 或 Chrome 后重试");
    let timeout = "核对账号超时，未提交操作";
    // Cookie Store and backoff timers do not take an AbortSignal.
    const expired = new Promise((resolve) => {
      signal.addEventListener("abort", resolve, { once: true });
    });
    const csrf = async () => {
      const cookie = await Promise.race([
        cookieStore.get("bili_jct").catch(() => null),
        expired,
      ]);
      if (signal.aborted || remaining() <= 0) throw Error(timeout);
      return cookie;
    };
    const token = await csrf();
    if (!token?.value) throw Error("请在电脑浏览器登录 B 站后重试");
    const contains = (rows) => rows.some((r) => r.key === bvid + ":1");
    if (drop && !actor) throw Error("请先确认要移除的稿件");
    const ids = new Map();
    async function checkViewer() {
      const identity = await viewer(signal);
      if (actor && actor !== identity)
        throw Error("登录账号已变更，请核对原账号");
      return identity;
    }
    const [old, identity] = await Promise.all([
      watchRows(signal, ids),
      checkViewer(),
    ]);
    actor = identity;
    async function checkSession() {
      const current = await csrf();
      if (current?.value !== token.value) throw Error("登录状态变化，已停止");
    }
    await checkSession();
    if (contains(old) !== drop) return { rows: old, actor, verified: true };
    if (
      drop &&
      (!ids.has(bvid) ||
        [...ids.values()].filter((id) => id === ids.get(bvid)).length !== 1)
    )
      throw Error("无法确认稿件编号，未执行移除");
    // Reserve time for verification even if the single POST loses its reply.
    const writeBudget = Math.min(2600, remaining() - 1200);
    if (signal.aborted || writeBudget < 500) throw Error(timeout);
    let result, response;
    timeout =
      (drop ? "移除" : "添加") +
      "结果尚未确认，请稍后查看「稍后再看」，勿重复提交";
    const writeSignal = AbortSignal.timeout(writeBudget);
    try {
      response = await fetch(
        "https://api.bilibili.com/x/v2/history/toview/" +
          (drop ? "del" : "add"),
        {
          method: "POST",
          credentials: "include",
          cache: "no-store",
          redirect: "error",
          body: new URLSearchParams(
            drop
              ? { aid: ids.get(bvid), csrf: token.value }
              : { bvid, csrf: token.value },
          ),
          signal: writeSignal,
        },
      );
      if (response.ok || temporaryStatus(response.status))
        result = await response.json();
    } catch {}
    if (response && !response.ok && !temporaryStatus(response.status))
      throw Error("B 站未接受操作（HTTP " + response.status + "）");
    if (Number.isInteger(result?.code) && result.code !== 0) {
      if (result.code === 90001) throw Error("B 站稍后再看已满");
      if ([-101, -111].includes(result.code))
        throw Error("请在电脑重新登录 B 站");
      throw Error("B 站未接受操作（" + result.code + "）");
    }
    // Unknown write result or delayed visibility: only GETs may be repeated.
    for (const delay of [0, 180, 460]) {
      if (remaining() <= delay) break;
      if (delay)
        await Promise.race([
          new Promise((resolve) => setTimeout(resolve, delay)),
          expired,
        ]);
      if (signal.aborted || remaining() <= 0) break;
      const [rows, current] = await Promise.all([
        watchRows(signal).catch(unavailable),
        checkViewer().catch(unavailable),
      ]);
      await checkSession();
      if (!rows) continue;
      const kept = new Set(rows.map((r) => r.key));
      if (old.some((r) => r.key !== bvid + ":1" && !kept.has(r.key)))
        throw Error("检测到其他稿件同时被移除，已停止后续操作，请核对列表");
      if (current && contains(rows) !== drop)
        return { rows, actor, verified: true };
    }
    throw Error(timeout);
  }
  // Fetch only on demand. This also works in the standby worker, without navigating.
  const catalogs = new Map();
  async function collection(key, signal) {
    if (!/^BV[a-zA-Z0-9]{10}:[1-9][0-9]{0,4}$/.test(key))
      throw Error("稿件无效");
    const bvid = key.split(":")[0];
    const cached = catalogs.get(bvid);
    if (cached && Date.now() - cached.at < 60000)
      return { ...cached.list, source: key };
    const d = await get("/x/web-interface/view", { bvid }, signal, false);
    if (d.bvid !== bvid) throw Error("稿件已变化，请刷新");
    const s = d.ugc_season,
      parts = [],
      season = [];
    function add(arr, b, p, title, cover, seconds, section = "") {
      const id = b + ":" + p;
      if (
        !/^BV[A-Za-z0-9]{10}:[1-9][0-9]{0,4}$/.test(id) ||
        arr.some((r) => r.key === id)
      )
        return;
      if (arr.length >= 2000) throw Error("超过 2000 条，请在电脑查看");
      arr.push({
        key: id,
        title: text(title) || id,
        image: thumbnail(cover),
        seconds: number(seconds),
        section: text(section, 70),
      });
    }
    if (Array.isArray(d.pages) && d.pages.length > 1)
      for (const part of d.pages)
        add(
          parts,
          bvid,
          part.page,
          part.part,
          part.first_frame || d.pic,
          part.duration,
        );
    for (const sec of s?.sections || [])
      for (const ep of sec.episodes || []) {
        const a = ep.arc || {},
          p = ep.page || {};
        add(
          season,
          ep.bvid || a.bvid,
          p.page || 1,
          ep.title || a.title || p.part,
          a.pic || p.first_frame || s.cover,
          p.duration || a.duration,
          sec.title,
        );
      }
    if (parts.length < 2 && season.length < 2)
      throw Error("该视频没有可加入的合集或分 P");
    const list = {
      source: key,
      name: text(s?.title || d.title, 90),
      parts,
      season,
    };
    if (catalogs.size >= 10) catalogs.delete(catalogs.keys().next().value);
    catalogs.set(bvid, { at: Date.now(), list });
    return list;
  }
  async function read(action, item, page) {
    const signal = AbortSignal.timeout(5300);
    if (action === "findSeries") return collection(item, signal);
    if (action === "reviewWatch" || action === "watchQueue") {
      const [actor, rows] = await Promise.all([
        viewer(signal),
        watchRows(signal),
      ]);
      return { actor, rows };
    }
    if (action === "folders") {
      allowedFolders.clear();
      const me = await get("/x/web-interface/nav", {}, signal);
      if (!me.isLogin || !me.mid) throw Error("请先在电脑当前浏览器登录 B 站");
      const d = await get(
        "/x/v3/fav/folder/created/list-all",
        { up_mid: me.mid },
        signal,
      );
      const folders = (d.list || [])
        .filter((f) => /^\d+$/.test(String(f.id)))
        .map((f) => ({
          id: String(f.id),
          title: text(f.title),
          count: Number(f.media_count || 0),
        }));
      allowedFolders = new Set(folders.map((f) => f.id));
      return { folders };
    }
    if (!Number.isSafeInteger(page) || page < 1 || page > 10000)
      throw Error("页码无效");
    if (action === "search" || action === "recommend")
      return explore(action, item, page, signal);
    if (action === "updates") return timeline(item, page, signal);
    if (action === "history") return historyPage(item, page, signal);
    if (action === "popular" || action === "ranking")
      return discovery(action, item, page, signal);
    if (action === "favorites") {
      if (!allowedFolders.has(item))
        throw Error("收藏夹已变化，请返回目录重新打开");
      const d = await get(
        "/x/v3/fav/resource/list",
        {
          media_id: item,
          pn: page,
          ps: size,
          order: "mtime",
          type: 0,
          tid: 0,
          platform: "web",
        },
        signal,
      );
      const raw = d.medias || [];
      const total = Number(d.info?.media_count || 0);
      return {
        rows: raw.map(card).filter(Boolean),
        page,
        more: Boolean(d.has_more ?? page * size < total),
        total,
      };
    }
    if (action === "later") {
      const d = await get("/x/v2/history/toview", {}, signal);
      const all = (d.list || []).filter(Boolean).map(card).filter(Boolean);
      return {
        rows: all.slice((page - 1) * size, page * size),
        page,
        more: all.length > page * size,
        total: all.length,
      };
    }
    throw Error("不支持的来源");
  }
  globalThis.yaoAccount = {
    read,
    addLater,
    watchAddress,
    feeds: true,
    explore: true,
  };
})();
