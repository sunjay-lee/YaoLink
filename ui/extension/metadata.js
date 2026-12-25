// This main-world adapter has no extension privileges. Exchange only public
// playlist data and validated video identifiers, never a caller-supplied URL.
(() => {
  // A URL change alone must never count as a successful player switch.
  // Reply with one bit only. Do not expose the manifest or playback URLs.
  document.addEventListener("yao:playing-bv", (event) => {
    try {
      if (
        typeof event.detail === "string" &&
        /^BV[A-Za-z0-9]{10}$/.test(event.detail) &&
        window.player?.getManifest?.()?.bvid === event.detail
      )
        event.preventDefault();
    } catch {}
  });
  // The site's router is optional. Only try an ordinary, same-site video
  // route supported by the current page. The isolated side verifies playback.
  document.addEventListener("yao:switch-video", (event) => {
    try {
      const m =
        typeof event.detail === "string" &&
        /^(BV[A-Za-z0-9]{10}):([1-9][0-9]{0,4})$/.exec(event.detail);
      const source = /^\/(?:en\/)?video\/(BV[A-Za-z0-9]{10})\/?$/.exec(
        location.pathname,
      );
      if (!m || !source) return;
      const app = document.getElementById("app");
      const router =
        app?.__vue__?.$router ||
        app?.__vue_app__?.config?.globalProperties?.$router;
      const path =
        (location.pathname.startsWith("/en/") ? "/en" : "") +
        "/video/" +
        m[1] +
        "/?p=" +
        m[2];
      if (router?.resolve && router.push && router.mode !== "hash") {
        const resolved = router.resolve(path);
        const target = resolved?.route || resolved;
        const current = router.currentRoute?.value || router.currentRoute;
        if (
          target?.matched?.length &&
          target.matched.at(-1) === current?.matched?.at(-1) &&
          target.path?.replace(/\/$/, "") === path.split("/?")[0] &&
          String(target.query?.p || 1) === m[2]
        ) {
          const result = router.push(path);
          if (result !== false) {
            event.preventDefault();
            Promise.resolve(result).catch(() => {});
            return;
          }
        }
      }
      const player = window.player;
      if (
        m[2] === "1" &&
        typeof player?.changeVideo === "function" &&
        typeof player.getManifest === "function" &&
        player.getManifest()?.bvid === source[1]
      ) {
        const result = player.changeVideo({ bvid: m[1] });
        if (result !== false) {
          event.preventDefault();
          Promise.resolve(result).catch(() => {});
        }
      }
    } catch {}
  });
  const page = (p) => ({
    page: p.page,
    cid: p.cid,
    part: p.part,
    duration: p.duration,
    first_frame: p.first_frame,
  });
  document.addEventListener("yao:read-list", () => {
    try {
      const d = window.__INITIAL_STATE__?.videoData;
      if (!d?.bvid) return;
      const s = d.ugc_season;
      const info = {
        bvid: d.bvid,
        pic: d.pic,
        pages: d.pages?.map(page),
        ugc_season: s && {
          title: s.title,
          cover: s.cover,
          sections: s.sections?.map((sec) => ({
            title: sec.title,
            episodes: sec.episodes?.map((e) => ({
              bvid: e.bvid,
              title: e.title,
              page: e.page && page(e.page),
              arc: {
                pic: e.arc?.pic,
                duration: e.arc?.duration,
                title: e.arc?.title,
              },
            })),
          })),
        },
      };
      document.dispatchEvent(
        new CustomEvent("yao:public-list", { detail: JSON.stringify(info) }),
      );
    } catch {}
  });
})();
