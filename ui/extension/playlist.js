(() => {
  if (globalThis.yaoPlaylist || location.hostname !== "www.bilibili.com")
    return;
  const valid = (b) => typeof b === "string" && /^BV[A-Za-z0-9]{10}$/.test(b);
  const txt = (s, n = 160) =>
    String(s || "")
      .trim()
      .slice(0, n);
  function route(href = location.href) {
    try {
      const u = new URL(href, location.href),
        b = /^\/list\/watchlater\/?$/.test(u.pathname)
          ? u.searchParams.get("bvid")
          : u.pathname.match(
              /^\/(?:en\/)?video\/(BV[A-Za-z0-9]{10})(?:\/|$)/,
            )?.[1];
      const p = Number(u.searchParams.get("p") || 1);
      if (
        u.origin !== "https://www.bilibili.com" ||
        !valid(b) ||
        !Number.isSafeInteger(p) ||
        p < 1 ||
        p > 99999
      )
        return "";
      return b + ":" + p;
    } catch {
      return "";
    }
  }
  function picture(...sources) {
    for (const s of sources) {
      if (typeof s !== "string" || !s) continue;
      try {
        const u = new URL(s, location.href);
        if (
          !/^https?:$/.test(u.protocol) ||
          !/^([a-z0-9-]+\.)+(hdslb\.com|biliimg\.com)$/.test(u.hostname) ||
          !u.pathname.startsWith("/bfs/") ||
          u.pathname.length > 300
        )
          continue;
        return (
          "https://" +
          u.hostname +
          u.pathname.split("@")[0] +
          "@240w_135h_1c.webp"
        );
      } catch {}
    }
    return "";
  }
  function pageData(b) {
    let result;
    function read(e) {
      try {
        if (typeof e.detail === "string" && e.detail.length < 5000000) {
          const d = JSON.parse(e.detail);
          if (d.bvid === b) result = d;
        }
      } catch {}
    }
    document.addEventListener("yao:public-list", read, { once: true });
    document.dispatchEvent(new Event("yao:read-list"));
    document.removeEventListener("yao:public-list", read);
    return result;
  }
  const nodes = () => [
    ...document.querySelectorAll(
      ".video-pod__list .video-pod__item,#multi_page .list-box li,.video-episode-card",
    ),
  ];
  const caption = (n) =>
    txt(
      n.querySelector(".title-txt,.part,.title,.video-episode-card__info-title")
        ?.textContent || n.getAttribute("title"),
    );
  const seconds = (s) =>
    String(s || "")
      .split(":")
      .reduce((a, b) => 60 * a + (Number(b) || 0), 0);
  let cache = null,
    switching = null,
    lastMedia = "",
    since = 0;
  function groupData(d, b) {
    const parts = [],
      season = [],
      s = d?.ugc_season;
    const add = (rows, id, page, title, duration, img, section, cid) => {
      if (
        !valid(id) ||
        !Number.isInteger(page) ||
        page < 1 ||
        page > 99999 ||
        rows.length >= 2000
      )
        return;
      const key = id + ":" + page;
      if (rows.some((x) => x.key === key)) return;
      rows.push({
        key,
        title: txt(title) || "第 " + (rows.length + 1) + " 集",
        seconds: Math.max(0, Math.trunc(+duration || 0)),
        image: img,
        section: txt(section, 70),
        cid: txt(cid, 24),
      });
    };
    if (Array.isArray(d?.pages) && d.pages.length > 1) {
      for (const [i, p] of d.pages.entries())
        add(
          parts,
          b,
          Number(p.page || i + 1),
          p.part,
          p.duration,
          picture(p.first_frame, d.pic),
          "",
          p.cid,
        );
    }
    if (Array.isArray(s?.sections))
      for (const sec of s.sections) {
        if (!Array.isArray(sec.episodes)) continue;
        for (const e of sec.episodes) {
          const a = e.arc || {},
            p = e.page || {};
          add(
            season,
            e.bvid || a.bvid,
            Number(p.page || 1),
            e.title || a.title || p.part,
            a.duration || p.duration,
            picture(a.pic, p.first_frame, s.cover),
            s.sections.length > 1 ? sec.title : "",
            p.cid,
          );
        }
      }
    const dom = nodes();
    const fallback = picture(
      d?.pic,
      document.querySelector('meta[property="og:image"]')?.content,
    );
    let index = 0;
    const needParts = !parts.length,
      needSeason = !season.length;
    for (const n of dom) {
      const key = n.dataset.key,
        link = route(n.querySelector("a[href]")?.href || "about:blank");
      const id = link.split(":")[0];
      const dur = seconds(n.querySelector(".duration,.length")?.textContent);
      const img = n.querySelector("img");
      const multi = n.closest(".multip,#multi_page");
      if (multi && needParts) {
        ++index;
        add(
          parts,
          b,
          Number(link.split(":")[1] || index),
          caption(n),
          dur,
          picture(img?.src, img?.dataset.src, fallback),
          "",
          key,
        );
      } else if (!multi && needSeason && valid(valid(key) ? key : id)) {
        add(
          season,
          valid(key) ? key : id,
          Number(link.split(":")[1] || 1),
          caption(n),
          dur,
          picture(img?.src, img?.dataset.src),
          "",
          "",
        );
      }
    }
    return {
      parts: parts.length > 1 ? parts : [],
      season,
      name: txt(
        s?.title ||
          document.querySelector(".video-pod__header .title")?.textContent ||
          "合集",
        90,
      ),
    };
  }
  async function list() {
    const source = route(),
      b = source.split(":")[0];
    if (!b) throw Error("请在电脑打开带 BV 号的 B 站普通视频页");
    if (cache?.source === source && Date.now() - cache.at < 45000) return cache;
    let d = pageData(b);
    if (!d) {
      try {
        const r = await fetch(
          "https://api.bilibili.com/x/web-interface/view?bvid=" + b,
          { credentials: "omit", signal: AbortSignal.timeout(1450) },
        );
        const j = await r.json();
        if (j.code === 0 && j.data?.bvid === b) d = j.data;
      } catch {}
    }
    let groups;
    try {
      groups = groupData(d, b);
    } catch {
      groups = groupData(null, b);
    }
    if (route() !== source) throw Error("当前视频已变化，请重新打开列表");
    if (!groups.parts.length && !groups.season.length)
      throw Error(
        d
          ? "当前视频没有可选的分 P 或合集"
          : "未找到分 P 或合集，请刷新电脑视频页后再试",
      );
    return (cache = { source, ...groups, at: Date.now() });
  }
  // A route can change before the video. Wait for evidence from the player
  // as well as the expected BV + part. A failed attempt gets one navigation.
  function stopSwitch() {
    if (!switching) return;
    clearTimeout(switching.timer);
    switching = null;
  }
  window.addEventListener("pagehide", stopSwitch);
  window.addEventListener("popstate", stopSwitch);
  for (const type of ["pointerdown", "keydown"])
    window.addEventListener(
      type,
      (e) => {
        if (e.isTrusted && e.code !== "F24") stopSwitch();
      },
      true,
    );
  document.addEventListener(
    "loadedmetadata",
    (e) => {
      if (switching && e.target instanceof HTMLVideoElement)
        switching.loaded = e.target;
    },
    true,
  );
  function switched(v) {
    const s = switching;
    if (!s) return true;
    const key = route();
    if (key !== s.source && key !== s.key) {
      stopSwitch();
      return true;
    }
    if (key !== s.key || !v) return false;
    if (
      v === s.video &&
      s.loaded !== v &&
      v.currentSrc === s.src &&
      v.srcObject === s.stream
    )
      return false;
    stopSwitch();
    return true;
  }
  function control(x, isPart) {
    const [b, p] = x.key.split(":");
    const all = nodes();
    let node = all.find((n) =>
      isPart
        ? x.cid && x.cid === n.dataset.key
        : p === "1" && n.dataset.key === b,
    );
    if (!node)
      node = all.find((n) => {
        const link = n.querySelector("a[href]");
        return link && route(link.href) === x.key;
      });
    if (!node && isPart) {
      const row = all.filter((n) => n.closest(".multip,#multi_page"))[+p - 1];
      if (row && x.title && caption(row) === x.title) node = row;
    }
    // Limit link matching to the player's own lists and related videos.
    // Never click arbitrary links in comments, ads or descriptions.
    if (!node)
      node = [
        ...document.querySelectorAll(
          ".bpx-player-ctrl-playlist a[href],.watch-later-list a[href]," +
            ".video-pod__list a[href],#reco_list .video-page-card-small a[href]",
        ),
      ].find((a) => route(a.href) === x.key);
    const el =
      node?.querySelector(
        ".single-p .simple-base-item,.normal-base-item,.clickitem,a[href]",
      ) || node;
    if (!el) return;
    const anchor = el.closest("a[href]");
    if (
      anchor &&
      (route(anchor.href) !== x.key ||
        (anchor.target && anchor.target !== "_self") ||
        anchor.hasAttribute("download"))
    )
      return;
    return el;
  }
  function navigate(x, isPart, source, video) {
    if (
      route() !== source ||
      x.key === source ||
      !/^BV[A-Za-z0-9]{10}:[1-9][0-9]{0,4}$/.test(x.key)
    )
      return;
    stopSwitch();
    const [b, p] = x.key.split(":");
    const url = "https://www.bilibili.com/video/" + b + "/?p=" + p;
    const player =
      video ||
      (() =>
        document.querySelector(".bpx-player-container video") ||
        document.querySelector("video"));
    const v = player();
    const s = {
      source,
      key: x.key,
      video: v,
      src: v?.currentSrc,
      stream: v?.srcObject,
    };
    switching = s;
    const fallback = () => {
      if (s !== switching || switched(player())) return;
      stopSwitch();
      location.assign(url);
    };
    const el = control(x, isPart);
    try {
      if (el) {
        // Let the page's handler run, but don't let an ordinary anchor
        // silently cause a second, full-page navigation after an SPA switch.
        const anchor = el.closest("a[href]");
        const cancel = (e) => {
          if (anchor.contains(e.target)) e.preventDefault();
        };
        if (anchor) window.addEventListener("click", cancel);
        try {
          el.click();
        } finally {
          if (anchor) window.removeEventListener("click", cancel);
        }
      } else if (
        !source ||
        document.dispatchEvent(
          new CustomEvent("yao:switch-video", {
            detail: x.key,
            cancelable: true,
          }),
        )
      ) {
        fallback();
        return;
      }
    } catch {
      fallback();
      return;
    }
    if (s === switching) s.timer = setTimeout(fallback, 4500);
  }
  function pick(item, source, full) {
    if (!cache || cache.source !== source || route() !== source)
      throw Error("播放列表已变化，请重新打开");
    const part = cache.parts.find((x) => x.key === item),
      x = part || cache.season.find((x) => x.key === item);
    if (!x) throw Error("此条目不在当前播放列表中");
    if (item !== source) setTimeout(() => navigate(x, !!part, source), 90);
    return { target: item, source, full, title: x.title };
  }
  async function step(dir, full) {
    if (!route()) return;
    let group;
    try {
      group = await list();
    } catch {
      return;
    }
    const selectable = [group.parts, group.season].find((rows) =>
      rows.some((r) => r.key === group.source),
    );
    if (!selectable) return;
    const idx = selectable.findIndex((x) => x.key === group.source);
    const item = selectable[idx + dir];
    if (item) return pick(item.key, group.source, full);
    if (!group.parts.length || !group.season.length)
      throw Error(dir > 0 ? "已是最后一集" : "已是第一集");
  }
  function state(v) {
    const m = route();
    const settled = switched(v);
    if (m !== lastMedia) {
      since = performance.now();
      lastMedia = m;
    }
    const active = document.querySelector(
      ".video-pod__list.multip .video-pod__item.active,#multi_page .list-box li.on,.video-pod__list.section .simple-base-item.active",
    );
    const sub =
      cache?.parts.find((x) => x.key === m) ||
      cache?.season.find((x) => x.key === m);
    return {
      ListCap: true,
      Media: m,
      PartTitle: sub?.title || (active ? caption(active) : ""),
      Ready: settled && v.readyState >= 1 && performance.now() - since >= 700,
    };
  }
  function advance(key, source, video) {
    if (route() !== source || key === source) return;
    const part = key.split(":")[0] === source.split(":")[0];
    let item = (part ? cache?.parts : cache?.season)?.find(
      (x) => x.key === key,
    );
    if (part && !item) {
      // A queue jump need not have opened the title sheet first.
      const data = pageData(key.split(":")[0]);
      const row =
        Array.isArray(data?.pages) &&
        data.pages.find((p) => Number(p?.page) === +key.split(":")[1]);
      if (row) item = { key, cid: txt(row.cid), title: txt(row.part) };
    }
    navigate(item || { key }, part, source, video);
  }
  globalThis.yaoPlaylist = { media: route, list, pick, step, state, advance };
})();
